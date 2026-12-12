package stockfish

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"chesslab/internal/engine"
)

// The test executable doubles as a UCI subprocess. This exercises the same
// pipes, scanner, cancellation and subprocess ownership as native Stockfish.
func init() {
	if os.Getenv("CHESSLAB_TEST_UCI") != "1" {
		return
	}
	runTestUCI()
	os.Exit(0)
}

func runTestUCI() {
	scanner := bufio.NewScanner(os.Stdin)
	position := ""
	waiting := false
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "uci":
			fmt.Println("id name Test Stockfish")
			fmt.Println("option name UCI_Elo type spin default 1500 min 1320 max 3190")
			fmt.Println("uciok")
		case line == "isready":
			fmt.Println("readyok")
		case strings.HasPrefix(line, "position "):
			position = line
		case strings.HasPrefix(line, "go "):
			switch {
			case strings.HasSuffix(position, "moves e2e4 d7d5"):
				waiting = true
				_ = os.WriteFile(os.Getenv("CHESSLAB_TEST_UCI_ACTIVE"), []byte("searching"), 0o600)
			case strings.HasSuffix(line, " searchmoves d2d4"):
				fmt.Println("info depth 12 multipv 1 score cp 12 wdl 100 800 100 pv d2d4 d7d5")
				fmt.Println("bestmove d2d4")
			case strings.HasSuffix(position, "moves e2e4"):
				fmt.Println("info depth 12 multipv 1 score cp -52 upperbound wdl 50 800 150 pv c7c5")
				fmt.Println("bestmove c7c5")
			case strings.HasSuffix(line, " searchmoves e1d1"):
				fmt.Println("info depth 12 multipv 1 score cp 0 wdl 0 1000 0 pv e1d1 g7g6")
				fmt.Println("bestmove e1d1")
			case strings.HasSuffix(position, "moves e1d1 g7g6"):
				fmt.Println("info depth 12 multipv 1 score cp 0 wdl 0 1000 0 pv d1d8")
				fmt.Println("bestmove d1d8")
			case strings.HasSuffix(position, "moves e1d1"):
				fmt.Println("info depth 12 multipv 1 score cp 0 wdl 0 1000 0 pv g7g6")
				fmt.Println("bestmove g7g6")
			case strings.Contains(position, "6k1/5ppp"):
				fmt.Println("info depth 12 multipv 1 score mate 1 wdl 1000 0 0 pv e1e8")
				fmt.Println("bestmove e1e8")
			default:
				fmt.Println("info depth 12 multipv 1 score cp 31 wdl 160 790 50 pv e2e4 c7c5")
				fmt.Println("info depth 12 multipv 2 score cp 26 wdl 155 790 55 pv d2d4 d7d5")
				fmt.Println("bestmove e2e4")
			}
		case line == "stop" && waiting:
			fmt.Println("info depth 12 multipv 1 score cp 999 wdl 900 100 0 pv e4d5")
			fmt.Println("bestmove e4d5")
			waiting = false
		}
	}
}

func testWorker(t *testing.T) *Worker {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHESSLAB_TEST_UCI", "1")
	worker := New(executable)
	t.Cleanup(func() { _ = worker.Close() })
	return worker
}

func TestSearchReportsMultiPVWDLRestrictedMovesAndMate(t *testing.T) {
	worker := testWorker(t)
	ctx := context.Background()
	if name, err := worker.Probe(ctx); name != "Test Stockfish" || err != nil {
		t.Fatalf("probe = %q, %v", name, err)
	}

	result, err := worker.Search(ctx, engine.Request{Depth: 12, MultiPV: 2})
	if err != nil || result.BestMove != "e2e4" || len(result.Lines) != 2 {
		t.Fatalf("search = %+v, %v", result, err)
	}
	best := result.Lines[0]
	if best.Score.WDL == nil || best.Score.WDL.Wins != 160 ||
		!slices.Equal(best.Moves, []string{"e2e4", "c7c5"}) {
		t.Fatalf("best = %+v", best)
	}

	result, err = worker.Search(ctx, engine.Request{Depth: 12, SearchMoves: []string{"d2d4"}})
	if err != nil || result.BestMove != "d2d4" || len(result.Lines) != 1 {
		t.Fatalf("restricted search = %+v, %v", result, err)
	}

	result, err = worker.Search(ctx, engine.Request{Depth: 12, Moves: []string{"e2e4"}})
	if err != nil {
		t.Fatal(err)
	}
	black := result.Lines[0].Score
	if result.BestMove != "c7c5" || black.Bound != engine.UpperBound || *black.Centipawns != -52 {
		t.Fatalf("Black search = %+v", result)
	}

	result, err = worker.Search(ctx, engine.Request{
		Depth: 12, InitialFEN: "6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	mate := result.Lines[0].Score.Mate
	if result.BestMove != "e1e8" || mate == nil || *mate != 1 {
		t.Fatalf("mate search = %+v", result)
	}
}

func TestCancellationDrainsBeforeTheNextSearch(t *testing.T) {
	worker := testWorker(t)
	marker := filepath.Join(t.TempDir(), "active")
	t.Setenv("CHESSLAB_TEST_UCI_ACTIVE", marker)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	errs := make(chan error, 1)
	go func() {
		_, err := worker.Search(ctx, engine.Request{Depth: 12, Moves: []string{"e2e4", "d7d5"}})
		errs <- err
	}()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("test subprocess did not acknowledge search")
		case <-ticker.C:
		}
	}
	probe, stop := context.WithTimeout(ctx, 500*time.Millisecond)
	defer stop()
	if name, err := worker.Probe(probe); err != nil || name != "Test Stockfish" {
		t.Fatalf("busy probe: %q %v", name, err)
	}
	if ratings, err := worker.RatingRange(probe); err != nil || ratings.Min != 1320 || ratings.Max != 3190 {
		t.Fatalf("busy ratings: %+v %v", ratings, err)
	}
	cancel()
	if err := <-errs; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled search error = %v", err)
	}

	next, cancelNext := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelNext()
	result, err := worker.Search(next, engine.Request{Depth: 12, SearchMoves: []string{"d2d4"}})
	if err != nil || result.BestMove != "d2d4" {
		t.Fatalf("search after cancellation = %+v, %v", result, err)
	}
}

func TestNativeStockfish(t *testing.T) {
	path := os.Getenv("CHESSLAB_STOCKFISH")
	if path == "" {
		t.Skip("set CHESSLAB_STOCKFISH to run the native engine check")
	}
	worker := New(path)
	defer worker.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	name, err := worker.Probe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("UCI engine: %s", name)
	for _, history := range [][]string{nil, {"e2e4"}} {
		result, err := worker.Search(ctx, engine.Request{Depth: 8, MultiPV: 3, Moves: history})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Lines) < 2 || result.Lines[0].Score.WDL == nil {
			t.Fatalf("expected multiple native lines with WDL, got %+v", result)
		}
	}
	for _, fixture := range []struct {
		fen  string
		move string
	}{
		{"6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1", "e1e8"},
		{"4r1k1/5ppp/8/8/8/8/5PPP/6K1 b - - 0 1", "e8e1"},
	} {
		result, err := worker.Search(ctx, engine.Request{
			InitialFEN: fixture.fen, Depth: 8, SearchMoves: []string{fixture.move},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Lines) != 1 || result.BestMove != fixture.move ||
			result.Lines[0].Score.Mate == nil || *result.Lines[0].Score.Mate != 1 ||
			!slices.Equal(result.Lines[0].Moves, []string{fixture.move}) {
			t.Errorf("native restricted mate search = %+v", result)
		}
	}
}

func TestWorkerReplacesExitedProcess(t *testing.T) {
	w := testWorker(t)
	if _, err := w.Probe(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	old := w.current
	w.mu.Unlock()
	if err := old.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-old.scanDone:
	case <-time.After(3 * time.Second):
		t.Fatal("reader did not stop")
	}
	if _, err := w.Probe(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.mu.Lock()
	next := w.current
	w.mu.Unlock()
	if next == old {
		t.Fatal("stale process reused")
	}
	w.Close()
	select {
	case <-next.scanDone:
	default:
		t.Fatal("reader still active")
	}
	if _, err := w.Probe(t.Context()); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
}

func TestHandshakeAnswersQueuedProbesBeforeSearch(t *testing.T) {
	w := &Worker{ctx: t.Context(), wakeup: make(chan struct{}, 1)}
	search := &call{ctx: t.Context(), request: &engine.Request{Interactive: true}}
	probe := &call{ctx: t.Context(), reply: make(chan response, 1)}
	for _, c := range []*call{search, probe} {
		if err := w.enqueue(c); err != nil {
			t.Fatal(err)
		}
	}
	w.publish(&process{name: "ready", scanDone: make(chan struct{})})
	select {
	case got := <-probe.reply:
		if got.result.Name != "ready" {
			t.Fatal(got)
		}
	default:
		t.Fatal("probe still queued behind search")
	}
	if len(w.interactive) != 1 || w.interactive[0] != search {
		t.Fatal("handshake dropped search")
	}
}
