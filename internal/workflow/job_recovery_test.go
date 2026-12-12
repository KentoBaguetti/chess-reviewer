package workflow

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"chesslab/internal/jobs"
)

func TestRestoreRecoversUnsupportedAndRegisteredJobs(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	m := jobs.NewManager(app.sql.DB())
	b := NewHTTP(app.store, app.sql, m, nil).backup
	m.Register("analysis", func(context.Context, jobs.Job, *jobs.Reporter) error { return nil })
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	snapshot, err := b.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"retired", "analysis"} {
		for _, state := range []string{"queued", "running"} {
			id := kind + state
			snapshot.Data["jobs"] = append(snapshot.Data["jobs"], []any{id, kind, id, nil, state, 0, 0, state, nil, nil, "{}", nil, "2026-12-10", "2026-12-10"})
		}
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := b.Preview(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Restore(ctx, preview.Token, raw, m.Pause); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"analysisqueued", "analysisrunning", "retiredqueued", "retiredrunning"} {
		for {
			j, err := m.Get(ctx, id)
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			if j.State != "queued" && j.State != "running" {
				if j.Kind == "analysis" && j.State != "completed" {
					t.Fatalf("registered job: %+v", j)
				}
				if j.Kind == "retired" && (j.State != "failed" || j.Error == nil || j.Error.Code != "unsupported_job" || j.Error.Retryable) {
					t.Fatalf("unsupported job: %+v", j)
				}
				break
			}
			select {
			case <-ctx.Done():
				t.Fatalf("%s stayed %s", id, j.State)
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
}
