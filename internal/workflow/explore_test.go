package workflow

import (
	"context"
	"os"
	"testing"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
	"chesslab/internal/engine/stockfish"
	"chesslab/internal/game"
	"chesslab/internal/jobs"
)

const explorePath = "/review/explore"

type exploreEngine struct {
	openingEngine
	reply string
}

func (e *exploreEngine) Search(ctx context.Context, req engine.Request) (engine.Result, error) {
	result, err := e.openingEngine.Search(ctx, req)
	if err == nil && len(req.SearchMoves) > 0 {
		line := &result.Lines[0]
		line.Moves = append(line.Moves, e.reply)
	}
	return result, err
}

func TestExploreMove(t *testing.T) {
	opponent := &exploreEngine{reply: "e4e5"}
	handler := practiceAppWithEngine(t, t.TempDir(), nil, opponent).handler
	body := func(move string) []byte { return drillJSON(t, map[string]string{"fen": afterE4, "move": move}) }
	illegal := decodeResponse[jobs.Failure](t, send(handler, "POST", explorePath, body("e7e4"), ""), 400)
	if illegal.Code != "illegal_move" || len(opponent.requests) != 0 {
		t.Fatalf("illegal move reached engine or returned wrong error: %+v", illegal)
	}
	res := decodeResponse[analysis.MoveEvaluation](t, send(handler, "POST", explorePath, body("f7f6"), ""), 200)
	if res.SAN != "f6" || res.Score != .3 || res.BestScore != .5 || res.Best != "e7e5" || res.BestSAN != "e5" ||
		res.Reply != "e4e5" || res.ReplySAN != "e5" || res.Outcome != "" || res.FEN != "rnbqkbnr/ppppp1pp/5p2/8/4P3/8/PPPP1PPP/RNBQKBNR w KQkq - 0 2" {
		t.Fatalf("expected Black scores and verified White reply, got %+v", res)
	}
	opponent.reply = "e4e7"
	fail := decodeResponse[jobs.Failure](t, send(handler, "POST", explorePath, body("f7f6"), ""), 503)
	if fail.Code != "review_engine_unavailable" || !fail.Retryable {
		t.Fatalf("invalid engine line returned %+v", fail)
	}
	noEngine := newPracticeTestApp(t, t.TempDir(), nil).handler
	fail = decodeResponse[jobs.Failure](t, send(noEngine, "POST", explorePath, body("e7e5"), ""), 503)
	if fail.Code != "review_engine_unavailable" || !fail.Retryable {
		t.Fatalf("missing engine returned %+v", fail)
	}
}

func TestExploreNative(t *testing.T) {
	path := os.Getenv("CHESSLAB_STOCKFISH")
	if path == "" {
		t.Skip("set CHESSLAB_STOCKFISH for native exploration")
	}
	opponent := stockfish.New(path)
	defer opponent.Close()
	handler := practiceAppWithEngine(t, t.TempDir(), nil, opponent).handler
	explore := func(fen, move string) analysis.MoveEvaluation {
		body := drillJSON(t, map[string]string{"fen": fen, "move": move})
		return decodeResponse[analysis.MoveEvaluation](t, send(handler, "POST", explorePath, body, ""), 200)
	}
	first := explore(game.StartFEN, "e2e4")
	if first.Reply == "" || first.ReplySAN == "" || first.FEN != afterE4 {
		t.Fatalf("missing engine reply: %+v", first)
	}
	if next := explore(first.FEN, first.Reply); next.SAN != first.ReplySAN {
		t.Fatalf("cannot continue returned reply: %+v", next)
	}
	mate := explore("6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1", "e1e8")
	if mate.Outcome != "1-0" || mate.Score != 1 || mate.SAN != "Re8#" || mate.Reply != "" || mate.ReplySAN != "" {
		t.Fatalf("unexpected checkmate: %+v", mate)
	}
}
