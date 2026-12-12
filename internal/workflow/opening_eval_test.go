package workflow

import (
	"context"
	"errors"
	"math"
	"os"
	"slices"
	"testing"

	"chesslab/internal/engine"
	"chesslab/internal/engine/stockfish"
	"chesslab/internal/game"
	"chesslab/internal/jobs"
)

const afterE4 = "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1"

type openingEngine struct {
	playEngine
}

func (e *openingEngine) Probe(context.Context) (string, error) { return "fixture", nil }
func (e *openingEngine) Search(_ context.Context, req engine.Request) (engine.Result, error) {
	e.requests = append(e.requests, req)
	if req.InitialFEN != afterE4 || !req.Interactive {
		return engine.Result{}, errors.New("wrong search root or priority")
	}
	if req.Elo > 0 {
		switch {
		case len(req.Moves) == 0:
			return engine.Result{BestMove: "e7e5"}, nil
		case slices.Equal(req.Moves, []string{"e7e5", "g1f3"}):
			return engine.Result{BestMove: "b8c6"}, nil
		default:
			return engine.Result{}, errors.New("unexpected play history")
		}
	}
	move, score := "e7e5", &engine.WDL{Wins: 300, Draws: 400, Losses: 300}
	if len(req.SearchMoves) > 0 {
		move, score = req.SearchMoves[0], &engine.WDL{Wins: 150, Draws: 300, Losses: 550}
	}
	return engine.Result{
		Name: "fixture", BestMove: move,
		Lines: []engine.Line{{Rank: 1, Depth: req.Depth, Moves: []string{move}, Score: engine.Score{WDL: score}}},
	}, nil
}

func TestEvaluateOpening(t *testing.T) {
	opponent := &openingEngine{}
	handler := practiceAppWithEngine(t, t.TempDir(), nil, opponent).handler
	const path = "/openings/evaluate"
	body := func(fen, move string) []byte { return drillJSON(t, map[string]string{"fen": fen, "move": move}) }
	for _, tc := range []struct {
		fen, move, code string
	}{
		{afterE4, "e7e4", "illegal_move"},
		{afterE4, "e2e4", "illegal_move"},
		{"invalid", "e7e5", "invalid_fen"},
		{"7k/8/8/8/8/4P3/8/4K3 w - d6 0 1", "e3e4", "invalid_fen"},
		{"7k/8/8/8/8/4P3/8/4K3 w KQ - 0 1", "e3e4", "invalid_fen"},
	} {
		failure := decodeResponse[jobs.Failure](t, send(handler, "POST", path, body(tc.fen, tc.move), ""), 400)
		if failure.Code != tc.code {
			t.Errorf("got %s, want %s", failure.Code, tc.code)
		}
	}
	if len(opponent.requests) > 0 {
		t.Fatal("invalid positions reached engine")
	}
	best := decodeResponse[openingEvaluation](t, send(handler, "POST", path, body(afterE4, "e7e5"), ""), 200)
	if best.Loss != 0 || best.SAN != "e5" || len(opponent.requests) != 1 {
		t.Fatalf("best move should reuse primary score: %+v", best)
	}
	other := decodeResponse[openingEvaluation](t, send(handler, "POST", path, body(afterE4, "f7f6"), ""), 200)
	if math.Abs(other.Loss-.2) > 1e-9 || other.SAN != "f6" || other.FEN != "rnbqkbnr/ppppp1pp/5p2/8/4P3/8/PPPP1PPP/RNBQKBNR w KQkq - 0 2" {
		t.Fatalf("expected loss from Black's perspective, got %+v", other)
	}
	if len(opponent.requests) != 3 || opponent.requests[1].Depth != opponent.requests[2].Depth {
		t.Fatal("compare at equal depth")
	}
	noEngine := newPracticeTestApp(t, t.TempDir(), nil).handler
	fail := decodeResponse[jobs.Failure](t, send(noEngine, "POST", path, body(afterE4, "e7e5"), ""), 503)
	if fail.Code != "opening_engine_unavailable" || !fail.Retryable {
		t.Fatalf("expected retryable failure, got %+v", fail)
	}
}

func TestOpeningContinuationRestoreAndUndo(t *testing.T) {
	opponent := &openingEngine{}
	handler := practiceAppWithEngine(t, t.TempDir(), nil, opponent).handler
	input := PlayStart{RequestID: "opening-start", FEN: afterE4, PlayerColor: "white"}
	failure := decodeResponse[jobs.Failure](t, send(handler, "POST", "/play", drillJSON(t, input), ""), 400)
	if failure.Code != "player_rating_required" {
		t.Fatalf("expected rating prompt: %+v", failure)
	}
	input.Rating = 1500
	input.PromptID = "conflict"
	decodeResponse[jobs.Failure](t, send(handler, "POST", "/play", drillJSON(t, input), ""), 400)
	input.PromptID = ""
	start := drillJSON(t, input)
	first := decodeResponse[PlayView](t, send(handler, "POST", "/play", start, ""), 200)
	if first.GameID != "" || first.StartPly != 0 || first.OpeningFEN != afterE4 ||
		len(first.Line) != 1 || first.Line[0].SAN != "e5" || first.PlayerColor != "white" {
		t.Fatalf("opening lost its initial reply: %+v", first)
	}
	path := "/play/" + first.ID
	turn := func(input PlayTurn, status int) PlayView {
		return decodeResponse[PlayView](t, send(handler, "POST", path+"/turns", drillJSON(t, input), ""), status)
	}
	turn(PlayTurn{RequestID: "too-early", Action: "undo"}, 409)
	second := turn(PlayTurn{RequestID: "second", Action: "move", Move: "g1f3"}, 200)
	if len(second.Line) != 3 || second.Line[2].SAN != "Nc6" {
		t.Fatalf("expected player move and reply: %+v", second)
	}
	backup := send(handler, "GET", "/backup", nil, "")
	data := decodeResponse[Snapshot](t, backup, 200)
	if len(data.Data["games"]) != 0 || len(data.Data["lab_play_games"]) != 1 {
		t.Fatal("opening polluted game library or was not backed up")
	}
	handler = practiceAppWithEngine(t, t.TempDir(), nil, opponent).handler
	preview := decodeResponse[RestorePreview](t, send(handler, "POST", "/restore/preview", backup.Body.Bytes(), ""), 200)
	decodeResponse[map[string]any](t, send(handler, "POST", "/restore", backup.Body.Bytes(), preview.Token), 200)
	undo := PlayTurn{RequestID: "undo", Action: "undo", Version: second.Version}
	for range 2 {
		restored := turn(undo, 200)
		if restored.Version != 2 || restored.FEN != first.FEN || restored.EngineRating != first.EngineRating ||
			len(restored.Line) != 1 || restored.OpeningFEN != afterE4 {
			t.Fatalf("undo should keep the initial engine reply: %+v", restored)
		}
	}
	same := decodeResponse[PlayView](t, send(handler, "POST", "/play", start, ""), 200)
	if same.ID != first.ID || same.Version != 2 || len(opponent.requests) != 2 {
		t.Fatal("replay unexpectedly created a new continuation")
	}
	input.PlayerColor = "black"
	decodeResponse[jobs.Failure](t, send(handler, "POST", "/play", drillJSON(t, input), ""), 409)
	input.RequestID = "new-side"
	black := decodeResponse[PlayView](t, send(handler, "POST", "/play", drillJSON(t, input), ""), 200)
	if len(black.Line) != 0 || black.FEN != afterE4 || black.PlayerColor != "black" {
		t.Fatalf("unexpected engine move on player's turn: %+v", black)
	}
}

func TestOpeningNativeEvaluation(t *testing.T) {
	path := os.Getenv("CHESSLAB_STOCKFISH")
	if path == "" {
		t.Skip("set CHESSLAB_STOCKFISH for native opening evaluation")
	}
	opponent := stockfish.New(path)
	defer opponent.Close()
	handler := practiceAppWithEngine(t, t.TempDir(), nil, opponent).handler
	body := drillJSON(t, map[string]string{"fen": game.StartFEN, "move": "a2a3"})
	result := decodeResponse[openingEvaluation](t, send(handler, "POST", "/openings/evaluate", body, ""), 200)
	start := drillJSON(t, PlayStart{RequestID: "new-game", FEN: result.FEN, PlayerColor: "white", Rating: 1700})
	play := decodeResponse[PlayView](t, send(handler, "POST", "/play", start, ""), 200)
	if play.OpeningFEN != result.FEN || len(play.Line) != 1 || play.Line[0].SAN == "" {
		t.Fatalf("native play did not start from the evaluated position: %+v", play)
	}
	if result.SAN != "a3" || result.Loss < 0 || result.Loss > 1 {
		t.Fatalf("unexpected opening review: %+v", result)
	}
}

func TestOpeningUpgradeKeepsExistingPlay(t *testing.T) {
	app := practiceAppWithEngine(t, t.TempDir(), nil, &playEngine{})
	gameID := importPlayGame(t, app)
	ctx := context.Background()
	db := app.sql.DB()
	// Set up an existing continuation under the original non-null schema.
	if _, err := db.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version=7; DROP TABLE lab_play_games;"+playSchema); err != nil {
		t.Fatal(err)
	}
	start := drillJSON(t, PlayStart{RequestID: "existing", GameID: gameID, Ply: 1})
	original := decodeResponse[PlayView](t, send(app.handler, "POST", "/play", start, ""), 200)
	if err := app.store.Migrate(ctx, app.sql.Migrate); err != nil {
		t.Fatal(err)
	}
	replay := decodeResponse[PlayView](t, send(app.handler, "POST", "/play", start, ""), 200)
	if replay.ID != original.ID || replay.FEN != original.FEN || replay.GameID != gameID {
		t.Fatalf("continuation changed during upgrade: %+v", replay)
	}
	if _, err := db.ExecContext(ctx, "DELETE FROM games WHERE id=?", gameID); err != nil {
		t.Fatal(err)
	}
	decodeResponse[jobs.Failure](t, send(app.handler, "GET", "/play/"+replay.ID, nil, ""), 404)
}
