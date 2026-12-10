package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"chesslab/internal/game"
)

func TestStoreMigrationAndForeignKeys(t *testing.T) {
	ctx := context.Background()
	directory := t.TempDir()
	invalidDirectory := filepath.Join(directory, "a-file")
	if err := os.WriteFile(invalidDirectory, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if store, err := Open(ctx, invalidDirectory); err == nil {
		store.Close()
		t.Fatal("accepted data path that was a file")
	}
	store, err := Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, 2, "CREATE TABLE later (id INTEGER); INVALID SQL"); err == nil {
		t.Fatal("accepted malformed migration")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(ctx, directory)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Migrate(ctx, 2, "CREATE TABLE later (id INTEGER);"); err != nil {
		t.Fatalf("migration was partially written: %v", err)
	}
	if err := store.Migrate(ctx, 2, "THIS MUST NOT RUN"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().ExecContext(ctx, `
		INSERT INTO jobs (id, kind, job_key, game_id, state, input_json, created_at, updated_at)
		VALUES ('j', 'analysis', 'k', 'missing', 'queued', '{}', '', '')`); err == nil {
		t.Fatal("inserted job with missing game")
	}
}

func TestDuplicateImportIsAtomic(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	g, err := game.ParsePGN(`[White "A"]
[Black "B"]
[Result "1-0"]
1. e4 e5 1-0`, nil)
	if err != nil {
		t.Fatal(err)
	}

	const submissions = 16
	type response struct {
		id       string
		existing bool
		err      error
	}
	results := make(chan response, submissions)
	var pending sync.WaitGroup
	pending.Add(submissions)
	for range submissions {
		go func() {
			defer pending.Done()
			saved, existing, err := store.AddGame(ctx, g)
			results <- response{saved.ID, existing, err}
		}()
	}
	pending.Wait()
	close(results)

	var id string
	inserted := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if !result.existing {
			inserted++
		}
		if id == "" {
			id = result.id
		}
		if result.id != id {
			t.Fatalf("duplicate import produced %s and %s", id, result.id)
		}
	}
	if inserted != 1 || id == "" {
		t.Fatalf("inserted %d games", inserted)
	}
}

func TestMismatchedPlatformGameIDIsConflict(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for index, moves := range []string{"1. e4 1-0", "1. d4 1-0"} {
		g, err := game.ParsePGN("[Link \"https://www.chess.com/game/live/123\"]\n"+moves, nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = store.AddGame(ctx, g)
		if index == 0 && err != nil || index == 1 && !errors.Is(err, ErrConflict) {
			t.Fatalf("import %d: %v", index+1, err)
		}
	}
}

func TestSQLiteCancellationLeavesConnectionUsable(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	deadline, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	var value int
	err = store.DB().QueryRowContext(deadline, `
		WITH RECURSIVE numbers(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM numbers WHERE n < 100000000)
		SELECT count(*) FROM numbers`).Scan(&value)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("query did not stop on deadline: value %d, error %v", value, err)
	}
	if err := store.DB().QueryRowContext(ctx, "SELECT 7").Scan(&value); err != nil || value != 7 {
		t.Fatalf("connection did not recover: value %d, error %v", value, err)
	}
}
