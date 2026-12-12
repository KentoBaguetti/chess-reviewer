package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"chesslab/internal/api"
	"chesslab/internal/jobs"
)

func TestPreviewAndExportIndependentOfWriter(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	b := NewBackup(app.store, app.sql, t.TempDir())
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	writer, err := app.sql.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	if _, err := writer.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES('uncommitted','x')"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := b.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range snapshot.Data["settings"] {
		if row[0] == "uncommitted" {
			t.Fatal("read dirty data")
		}
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	first, err := b.Preview(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Preview(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Rollback(); err != nil {
		t.Fatal(err)
	}
	pause := func(context.Context) (func(), error) { return func() {}, nil }
	if _, err = b.Restore(ctx, first.Token, append(raw, ' '), pause); !errors.Is(err, ErrConflict) {
		t.Fatalf("accepted modified backup: %v", err)
	}
	if _, err = b.Restore(ctx, first.Token, raw, pause); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{first.Token, second.Token} {
		if _, err = b.Restore(ctx, token, raw, pause); !errors.Is(err, ErrConflict) {
			t.Fatalf("token survived restore: %v", err)
		}
	}
}

func TestInvalidRestoreDoesNotWaitForMutation(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	manager := jobs.NewManager(app.sql.DB())
	server := api.New(app.sql, manager, api.Config{})
	h := NewHTTP(app.store, app.sql, manager, nil)
	h.Register(server.Mux)
	handler := h.Handler(server)
	h.backup.gate.RLock()
	defer h.backup.gate.RUnlock()
	done := make(chan int, 1)
	go func() { done <- send(handler, http.MethodPost, "/restore", []byte("{}"), "bad").Code }()
	select {
	case status := <-done:
		if status != 409 {
			t.Fatalf("got %d", status)
		}
	case <-time.After(time.Second):
		t.Fatal("invalid restore waited on an active mutation")
	}
}
