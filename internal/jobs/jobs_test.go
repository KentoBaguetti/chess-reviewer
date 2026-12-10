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
