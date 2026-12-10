package workflow

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"

	"chesslab/internal/engine"
	"chesslab/internal/engine/stockfish"
)

const playPGN = `[White "Player"]
[Black "Opponent"]
[WhiteElo "1500"]
[BlackElo "1540"]
[Result "1-0"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 1-0`

type playEngine struct {
	savedEvidenceEngine
	requests []engine.Request
}

func (e *playEngine) RatingRange(context.Context) (engine.RatingRange, error) {
	return engine.RatingRange{Min: 1320, Max: 3190}, nil
}

func (e *playEngine) Search(_ context.Context, request engine.Request) (engine.Result, error) {
	e.requests = append(e.requests, request)
	switch {
	case slices.Equal(request.Moves, []string{"e2e4"}):
		return engine.Result{BestMove: "e7e5"}, nil
	case slices.Equal(request.Moves, []string{"e2e4", "e7e5", "g1f3"}):
		return engine.Result{BestMove: "b8c6"}, nil
	default:
		return engine.Result{}, errors.New("unexpected position")
	}
}

func importPlayGame(t *testing.T, app practiceTestApp) string {
	t.Helper()
	return decodeResponse[importResult](t, send(app.handler, "POST", "/imports/pgn",
		drillJSON(t, map[string]string{"pgn": playPGN, "playerColor": "white"}), ""), 200).GameID
}

func TestPlayFromPlyUsesFixedRatingAndSurvivesRestart(t *testing.T) {
	dir := t.TempDir()
	opponent := &playEngine{}
	app := practiceAppWithEngine(t, dir, nil, opponent)
	gameID := importPlayGame(t, app)
	start := drillJSON(t, PlayStart{RequestID: "play-start", GameID: gameID, Ply: 1})
	round := decodeResponse[PlayView](t, send(app.handler, "POST", "/play", start, ""), 200)
	if round.PlayerRating != 1500 || round.EngineRating < 1950 || round.EngineRating > 2400 ||
		round.EngineRating != round.TargetRating || len(round.Line) != 1 ||
		round.Line[0].UCI != "e7e5" || round.Line[0].Ply != 2 {
		t.Fatalf("unexpected opening reply or rating: %+v", round)
	}
	same := decodeResponse[PlayView](t, send(app.handler, "POST", "/play", start, ""), 200)
	if same.ID != round.ID || same.EngineRating != round.EngineRating || len(opponent.requests) != 1 {
		t.Fatalf("start retry changed the game: %+v", same)
	}
	if err := app.sql.Close(); err != nil {
		t.Fatal(err)
	}
	handler := practiceAppWithEngine(t, dir, nil, opponent).handler
	path := "/play/" + round.ID
	reopened := decodeResponse[PlayView](t, send(handler, "GET", path, nil, ""), 200)
	if reopened.FEN != round.FEN || reopened.EngineRating != round.EngineRating {
		t.Fatalf("restart changed the position or difficulty: %+v", reopened)
	}
	illegal := drillJSON(t, PlayTurn{RequestID: "bad-move", Action: "move", Move: "g1g3"})
	if result := send(handler, "POST", path+"/turns", illegal, ""); result.Code != 400 {
		t.Fatalf("illegal move returned %d: %s", result.Code, result.Body)
	}
	input := drillJSON(t, PlayTurn{RequestID: "next-move", Action: "move", Move: "g1f3"})
	next := decodeResponse[PlayView](t, send(handler, "POST", path+"/turns", input, ""), 200)
	replay := decodeResponse[PlayView](t, send(handler, "POST", path+"/turns", input, ""), 200)
	if next.Version != 1 || next.FEN != replay.FEN || len(next.Line) != 3 || next.Line[2].SAN != "Nc6" ||
		len(opponent.requests) != 2 || opponent.requests[1].Elo != round.EngineRating {
		t.Fatalf("expected one reply at the same rating: %+v", next)
	}
	resigned := decodeResponse[PlayView](t, send(handler, "POST", path+"/turns",
		drillJSON(t, PlayTurn{RequestID: "resign", Version: 1, Action: "resign"}), ""), 200)
	if resigned.Result != "0-1" || resigned.EndReason != "resignation" {
		t.Fatalf("resignation should finish the play-out: %+v", resigned)
	}
	if due := decodeResponse[list[DuePrompt]](t, send(handler, "GET", "/practice/due", nil, ""), 200); len(due.Items) != 0 {
		t.Fatalf("play-out should never create scheduled practice: %+v", due)
	}
}

func TestSaveWithoutAnswerAndPlayFromPracticePosition(t *testing.T) {
	app := practiceAppWithEngine(t, t.TempDir(), nil, &playEngine{})
	prompt := drillPrompt(t, app, "Drill fixture")
	save := drillJSON(t, map[string]string{"momentId": prompt})
	exercise := decodeResponse[Exercise](t, send(app.handler, "POST", "/exercises", save, ""), 200)
	repeated := decodeResponse[Exercise](t, send(app.handler, "POST", "/exercises", save, ""), 200)
	if exercise != repeated {
		t.Fatalf("saving an unanswered position should reuse the exercise: %+v", repeated)
	}
	saved := decodeResponse[list[SavedExercise]](t, send(app.handler, "GET", "/exercises", nil, ""), 200)
	review := decodeResponse[Review](t, send(app.handler, "GET", "/games/"+saved.Items[0].GameID+"/review", nil, ""), 200)
	if review.Moments[0].Addressed || review.Moments[0].AttemptID != nil {
		t.Fatalf("saving answered or revealed the prompt: %+v", review)
	}
	decodeResponse[DrillView](t, send(app.handler, "POST", "/prompts/"+prompt+"/drills",
		drillJSON(t, DrillStart{RequestID: "extra-practice", Mode: "retry"}), ""), 200)
	input := PlayStart{RequestID: "from-prompt", PromptID: prompt}
	if result := send(app.handler, "POST", "/play", drillJSON(t, input), ""); result.Code != 400 {
		t.Fatalf("missing rating returned %d: %s", result.Code, result.Body)
	}
	input.Rating = 600
	play := decodeResponse[PlayView](t, send(app.handler, "POST", "/play", drillJSON(t, input), ""), 200)
	if play.FEN != drillFEN || play.GameID != saved.Items[0].GameID || play.PlayerRating != 600 ||
		play.TargetRating < 780 || play.TargetRating > 960 || play.EngineRating != 1320 {
		t.Fatalf("practice position and out-of-range target should be visible: %+v", play)
	}
}

func TestNativeStockfishRatedPlayLeavesAnalysisAtFullStrength(t *testing.T) {
	path := os.Getenv("CHESSLAB_STOCKFISH")
	if path == "" {
		t.Skip("set CHESSLAB_STOCKFISH for native game play")
	}
	opponent := stockfish.New(path)
	defer opponent.Close()
	app := practiceAppWithEngine(t, t.TempDir(), nil, opponent)
	gameID := importPlayGame(t, app)
	play := decodeResponse[PlayView](t, send(app.handler, "POST", "/play",
		drillJSON(t, PlayStart{RequestID: "native-play", GameID: gameID}), ""), 200)
	next := decodeResponse[PlayView](t, send(app.handler, "POST", "/play/"+play.ID+"/turns",
		drillJSON(t, PlayTurn{RequestID: "native-e4", Action: "move", Move: "e2e4"}), ""), 200)
	if len(next.Line) != 2 || next.Line[1].SAN == "" || next.EngineRating != play.EngineRating {
		t.Fatalf("native opponent did not play a legal reply at the selected rating: %+v", next)
	}
	full, err := opponent.Search(context.Background(), engine.Request{Depth: 8, MultiPV: 3})
	if err != nil || len(full.Lines) < 2 || full.Lines[0].Moves[0] != full.BestMove || full.Lines[0].Score.WDL == nil {
		t.Fatalf("analysis did not return to full-strength scoring: %+v, %v", full, err)
	}
}
