package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"chesslab/internal/storage/sqlite"
)

func TestExplicitCancellationResumesCheckpoint(t *testing.T) {
	store := openJobsStore(t)
	manager := NewManager(store.DB())
	firstRun := make(chan struct{}, 1)
	manager.Register("analysis", func(ctx context.Context, job Job, reporter *Reporter) error {
		if len(job.Checkpoint) == 0 {
			if err := reporter.Checkpoint(ctx, json.RawMessage(`{"ply":2}`)); err != nil {
				return err
			}
			firstRun <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		}
		if string(job.Checkpoint) != `{"ply":2}` {
			t.Errorf("incorrect checkpoint: %s", job.Checkpoint)
		}
		return reporter.Update(ctx, 2, 2, "verified", nil)
	})
	ctx := startManager(t, manager)
	job, err := manager.Submit(ctx, "analysis", "g:profile", nil, json.RawMessage(`{}`), true)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstRun:
	case <-ctx.Done():
		t.Fatal("first job did not run")
	}
	cancelled, err := manager.Cancel(ctx, job.ID)
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("cancel: %+v, %v", cancelled, err)
	}
	resubmitted, err := manager.Submit(ctx, "analysis", "g:profile", nil, json.RawMessage(`{}`), true)
	if err != nil || resubmitted.ID != job.ID || len(resubmitted.Checkpoint) == 0 {
		t.Fatalf("resume: %+v, %v", resubmitted, err)
	}
	expected := waitForState(t, ctx, manager, job.ID, "completed")
	if expected.Completed != 2 || expected.Total != 2 {
		t.Fatalf("progress was not preserved: %+v", expected)
	}
}

func TestPauseStopsRunnerBeforeRestore(t *testing.T) {
	store := openJobsStore(t)
	manager := NewManager(store.DB())
	started := make(chan struct{}, 1)
	manager.Register("analysis", func(ctx context.Context, job Job, reporter *Reporter) error {
		if len(job.Checkpoint) != 0 {
			return nil
		}
		if err := reporter.Checkpoint(ctx, json.RawMessage(`true`)); err != nil {
			return err
		}
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})
	ctx := startManager(t, manager)
	job, err := manager.Submit(ctx, "analysis", "pause", nil, json.RawMessage(`{}`), true)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("job did not run")
	}
	resume, err := manager.Pause(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Pause(ctx); !errors.Is(err, sqlite.ErrConflict) {
		t.Fatalf("parallel pause: %v", err)
	}
	queued, err := manager.Get(ctx, job.ID)
	if err != nil || queued.State != "queued" || string(queued.Checkpoint) != "true" {
		t.Fatalf("paused job: %+v, %v", queued, err)
	}
	resume()
	waitForState(t, ctx, manager, job.ID, "completed")
}

func TestRecoverAfterShutdown(t *testing.T) {
	directory := t.TempDir()
	ctx := t.Context()
	store, err := sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(store.DB())
	started := make(chan struct{}, 1)
	manager.Register("analysis", func(ctx context.Context, job Job, reporter *Reporter) error {
		if err := reporter.Checkpoint(ctx, json.RawMessage(`[2,4]`)); err != nil {
			return err
		}
		started <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})
	if err := manager.Start(ctx); err != nil {
		t.Fatal(err)
	}
	job, err := manager.Submit(ctx, "analysis", "recovery", nil, json.RawMessage(`{}`), true)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start")
	}
	if err := manager.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = sqlite.Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	resumed := NewManager(store.DB())
	resumed.Register("analysis", func(ctx context.Context, job Job, reporter *Reporter) error {
		if string(job.Checkpoint) != "[2,4]" {
			t.Errorf("unexpected recovered checkpoint: %s", job.Checkpoint)
		}
		return nil
	})
	testCtx := startManager(t, resumed)
	waitForState(t, testCtx, resumed, job.ID, "completed")
}

func openJobsStore(t *testing.T) *sqlite.Store {
	t.Helper()
	store, err := sqlite.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func startManager(t *testing.T, manager *Manager) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	if err := manager.Start(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		closeCtx, closeCancel := context.WithTimeout(context.Background(), time.Second)
		defer closeCancel()
		if err := manager.Close(closeCtx); err != nil {
			t.Error(err)
		}
	})
	return ctx
}

func waitForState(t *testing.T, ctx context.Context, manager *Manager, id, state string) Job {
	t.Helper()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for {
		got, err := manager.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if got.State == state {
			return got
		}
		select {
		case <-ctx.Done():
			t.Fatalf("job %s still in state %s, expected %s", id, got.State, state)
		case <-tick.C:
		}
	}
}

func TestKindsOverlapAndPauseDrainsAll(t *testing.T) {
	m := NewManager(openJobsStore(t).DB())
	started := make(chan string, 3)
	for _, kind := range []string{"chesscom", "analysis"} {
		m.Register(kind, func(ctx context.Context, j Job, _ *Reporter) error {
			started <- j.Kind
			<-ctx.Done()
			if j.Kind == "chesscom" {
				return nil
			} // completed as pause arrived
			return ctx.Err()
		})
	}
	ctx := startManager(t, m)
	submit := func(kind, key string) Job {
		j, err := m.Submit(ctx, kind, key, nil, json.RawMessage("{}"), false)
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	expect := func(kind string) {
		select {
		case got := <-started:
			if got != kind {
				t.Fatalf("started %s before %s", got, kind)
			}
		case <-ctx.Done():
			t.Fatalf("%s blocked", kind)
		}
	}
	a := submit("analysis", "a")
	expect("analysis")
	b := submit("analysis", "b")
	c := submit("chesscom", "c")
	expect("chesscom")
	resume, err := m.Pause(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{a.ID: "queued", b.ID: "queued", c.ID: "completed"} {
		got, err := m.Get(ctx, id)
		if err != nil || got.State != want {
			t.Fatalf("paused %s: %+v %v", want, got, err)
		}
	}
	resume()
	expect("analysis")
	if _, err := m.Cancel(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	expect("analysis")
}

func TestCloseWhileClaimWaitsForDatabase(t *testing.T) {
	db := openJobsStore(t).DB()
	m := NewManager(db)
	m.Register("analysis", func(context.Context, Job, *Reporter) error { return nil })
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Start the claim loop after recording the baseline so even the first
	// attempt is observable. Manager.Start would first need the database.
	before := db.Stats().WaitCount
	workerCtx, stop := context.WithCancel(ctx)
	m.cancel = stop
	defer stop()
	go func() {
		defer close(m.done)
		m.worker(workerCtx, m.wake["analysis"], queuedJobs+" AND kind = ?", "analysis")
	}()
	for db.Stats().WaitCount == before {
		select {
		case <-ctx.Done():
			t.Fatal("worker did not attempt claim")
		case <-time.After(time.Millisecond):
		}
	}
	done := make(chan error, 1)
	go func() { done <- m.Close(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("close blocked by database wait")
	}
}

func TestStartupFailsUnsupportedJobsWithoutRunners(t *testing.T) {
	db := openJobsStore(t).DB()
	for _, state := range []string{"queued", "running", "completed", "cancelled"} {
		_, err := db.ExecContext(t.Context(), `INSERT INTO jobs
  (id,kind,job_key,state,input_json,created_at,updated_at)
  VALUES (?, 'retired', ?, ?, '{}', '2026-12-10','2026-12-10')`, state, state, state)
		if err != nil {
			t.Fatal(err)
		}
	}
	m := NewManager(db)
	ctx := startManager(t, m)
	for _, id := range []string{"queued", "running"} {
		j := waitForState(t, ctx, m, id, "failed")
		if j.Error == nil || j.Error.Code != "unsupported_job" || j.Error.Retryable {
			t.Fatalf("%s: %+v", id, j.Error)
		}
	}
	for _, state := range []string{"completed", "cancelled"} {
		waitForState(t, ctx, m, state, state)
	}
}
