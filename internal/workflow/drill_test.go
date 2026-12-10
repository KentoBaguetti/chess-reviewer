package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
	"chesslab/internal/engine/stockfish"
)

const drillFEN = "7k/8/5K2/8/8/8/8/5Q2 w - - 0 1"

type drillEngine struct{}

func (drillEngine) Probe(context.Context) (string, error) { return "Drill fixture", nil }

func (drillEngine) Search(_ context.Context, request engine.Request) (engine.Result, error) {
	if request.InitialFEN != drillFEN || !request.Interactive {
		return engine.Result{}, errors.New("unexpected drill search context")
	}
	var moves []string
	mate := 2
	switch {
	case slices.Equal(request.SearchMoves, []string{"f1g1"}):
		moves = []string{"f1g1", "h8h7", "g1g7"}
	case slices.Equal(request.SearchMoves, []string{"f1h3"}):
		moves, mate = []string{"f1h3", "h8g8", "h3g2", "g8h7", "g2g7"}, 3
	default:
		return engine.Result{}, errors.New("unexpected drill move")
	}
	return engine.Result{Name: "Drill fixture", BestMove: moves[0],
		Lines: []engine.Line{{Rank: 1, Depth: request.Depth, Moves: moves, Score: engine.Score{Mate: &mate}}}}, nil
}

func drillJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func drillPrompt(t *testing.T, app practiceTestApp, name string) string {
	t.Helper()
	pgn := "[White \"Exercise White\"]\n[Black \"Exercise Black\"]\n[SetUp \"1\"]\n[FEN \"" +
		drillFEN + "\"]\n[Result \"1-0\"]\n\n1. Qg2 Kh7 2. Qg7# 1-0"
	payload := drillJSON(t, map[string]string{"pgn": pgn, "playerColor": "white"})
	imported := decodeResponse[importResult](t, send(app.handler, "POST", "/imports/pgn", payload, ""), 200)
	mate := 2
	profile := analysis.DefaultProfile()
	evidence := analysis.Evidence{GameID: imported.GameID, InitialFEN: drillFEN, FEN: drillFEN, Side: "white",
		Engine: name, Profile: profile,
		Better: engine.Line{Rank: 1, Depth: profile.VerifyDepth, Moves: []string{"f1g2", "h8h7", "g2g7"}, Score: engine.Score{Mate: &mate}},
		Played: engine.Line{Moves: []string{"f1g2", "h8h7"}}, GameLine: []string{"f1g2", "h8h7"}}
	if err := app.store.SaveAnalysis(context.Background(), imported.GameID, "test-drill", "white", []byte(`{}`),
		[]AnalysisMoment{{FEN: drillFEN, Side: "white", Evidence: drillJSON(t, evidence)}}); err != nil {
		t.Fatal(err)
	}
	review := decodeResponse[Review](t, send(app.handler, "GET", "/games/"+imported.GameID+"/review", nil, ""), 200)
	return review.Moments[0].PromptID
}

func TestDrillResumesAndGradesOnlyOncePerOccurrence(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	app := practiceAppWithEngine(t, dir, clock, drillEngine{})
	handler := app.handler
	decodeResponse[map[string]any](t, send(handler, "PATCH", "/settings", []byte(`{"timezone":"UTC"}`), ""), 200)
	prompt := drillPrompt(t, app, "Drill fixture")
	root := "/prompts/" + prompt
	assertBlind(t, handler, root)
	options := decodeResponse[Prompt](t, send(handler, "GET", root, nil, ""), 200)
	if !slices.Contains(options.Actions, "play_out") {
		t.Fatal("multi-move prompt must advertise play out")
	}
	start := func(request, mode, occurrence string) DrillView {
		return decodeResponse[DrillView](t, send(handler, "POST", root+"/drills",
			drillJSON(t, DrillStart{RequestID: request, Mode: mode, DueOccurrenceID: occurrence}), ""), 200)
	}
	path := func(drill DrillView) string { return root + "/drills/" + drill.ID + "/steps" }
	play := func(drill DrillView, request, move, occurrence string) *DrillView {
		result := decodeResponse[DrillView](t, send(handler, "POST", path(drill), drillJSON(t,
			DrillStep{RequestID: request, Version: drill.Version, Action: "move", Move: move, DueOccurrenceID: occurrence}), ""), 200)
		return &result
	}
	review := start("review-start", "review", "")
	if review.Goal.Kind != "mate" || review.Goal.Moves != 2 || len(review.Line) != 0 || review.Feedback != nil {
		t.Fatalf("start exposed moves or reported the wrong goal: %+v", review)
	}
	illegal := DrillStep{RequestID: "illegal", Version: 0, Action: "move", Move: "f1e3"}
	if result := send(handler, "POST", path(review), drillJSON(t, illegal), ""); result.Code != 400 {
		t.Fatalf("illegal move returned %d: %s", result.Code, result.Body)
	}
	first := play(review, "first", "f1g1", "")
	if len(first.Line) != 2 || first.Line[1].UCI != "h8h7" || first.Feedback != nil {
		t.Fatalf("expected an engine reply and another turn: %+v", first)
	}
	if duplicate := play(review, "first", "f1g1", ""); duplicate.FEN != first.FEN || duplicate.Version != first.Version {
		t.Fatalf("duplicate step changed the drill: %+v", duplicate)
	}
	if err := app.sql.Close(); err != nil {
		t.Fatal(err)
	}
	app = practiceAppWithEngine(t, dir, clock, drillEngine{})
	handler = app.handler
	resumed := start("reopen", "review", "")
	if resumed.ID != first.ID || resumed.FEN != first.FEN {
		t.Fatalf("drill did not resume after restart: %+v", resumed)
	}
	backup := send(handler, "GET", "/backup", nil, "").Body.Bytes()
	handler = practiceAppWithEngine(t, t.TempDir(), clock, drillEngine{}).handler
	preview := decodeResponse[RestorePreview](t, send(handler, "POST", "/restore/preview", backup, ""), 200)
	decodeResponse[map[string]any](t, send(handler, "POST", "/restore", backup, preview.Token), 200)
	if restored := start("restore-resume", "review", ""); restored.ID != resumed.ID || restored.FEN != resumed.FEN {
		t.Fatalf("backup did not preserve the active drill: %+v", restored)
	}
	finished := play(resumed, "finish-review", "g1g7", "")
	if finished.Feedback == nil || finished.Feedback.Verdict != "correct" || finished.Feedback.Drill == nil ||
		len(finished.Feedback.Drill.Line) != 3 {
		t.Fatalf("checkmate did not finish the exercise: %+v", finished)
	}
	exercise := decodeResponse[Exercise](t, send(handler, "POST", "/exercises",
		drillJSON(t, map[string]string{"momentId": prompt}), ""), 200)
	now = now.AddDate(0, 0, 1)
	due := onlyDue(t, handler)
	if due.ExerciseID != exercise.ID {
		t.Fatalf("saved incorrect exercise: %+v", due)
	}
	scheduled := start("due-start", "scheduled", due.OccurrenceID)
	if scheduled.ID == review.ID || scheduled.Feedback != nil || len(scheduled.Line) != 0 {
		t.Fatalf("new occurrence reused prior answers: %+v", scheduled)
	}
	wrongOccurrence := DrillStep{RequestID: "wrong", Action: "move", Move: "f1g1", DueOccurrenceID: "old"}
	if result := send(handler, "POST", path(scheduled), drillJSON(t, wrongOccurrence), ""); result.Code != 404 {
		t.Fatalf("wrong occurrence returned %d: %s", result.Code, result.Body)
	}
	afterReply := play(scheduled, "due-first", "f1g1", due.OccurrenceID)
	if onlyDue(t, handler) != due {
		t.Fatal("an intermediate move changed the schedule")
	}
	scheduledEnd := play(*afterReply, "due-finish", "g1g7", due.OccurrenceID)
	repeated := play(*afterReply, "due-finish", "g1g7", due.OccurrenceID)
	if scheduledEnd.Feedback == nil || repeated.Feedback == nil ||
		scheduledEnd.Feedback.AttemptID != repeated.Feedback.AttemptID ||
		scheduledEnd.Feedback.NextDueDate == nil || *scheduledEnd.Feedback.NextDueDate != "2026-12-12" {
		t.Fatalf("replayed completion changed scheduling: %+v / %+v", scheduledEnd, repeated)
	}
	now = now.AddDate(0, 0, 1)
	next := onlyDue(t, handler)
	failure := start("next-start", "scheduled", next.OccurrenceID)
	missed := play(failure, "slow-mate", "f1h3", next.OccurrenceID)
	if missed.Feedback == nil || missed.Feedback.Verdict != "incorrect" || len(missed.Line) != 1 ||
		missed.Feedback.NextDueDate == nil || *missed.Feedback.NextDueDate != "2026-12-13" {
		t.Fatalf("missing the goal should end the drill and reset the date: %+v", missed)
	}
}

func TestNativeStockfishPlaysDrillReply(t *testing.T) {
	path := os.Getenv("CHESSLAB_STOCKFISH")
	if path == "" {
		t.Skip("set CHESSLAB_STOCKFISH for the native drill check")
	}
	worker := stockfish.New(path)
	defer worker.Close()
	app := practiceAppWithEngine(t, t.TempDir(), nil, worker)
	name, err := worker.Probe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	prompt := drillPrompt(t, app, name)
	root := "/prompts/" + prompt + "/drills"
	start := decodeResponse[DrillView](t, send(app.handler, "POST", root,
		drillJSON(t, DrillStart{RequestID: "native-start", Mode: "review"}), ""), 200)
	path = root + "/" + start.ID + "/steps"
	next := decodeResponse[DrillView](t, send(app.handler, "POST", path,
		drillJSON(t, DrillStep{RequestID: "native-first", Action: "move", Move: "f1g1"}), ""), 200)
	if len(next.Line) != 2 || next.Line[1].UCI != "h8h7" || next.Feedback != nil {
		t.Fatalf("native engine did not reply to the sound alternative: %+v", next)
	}
	final := decodeResponse[DrillView](t, send(app.handler, "POST", path,
		drillJSON(t, DrillStep{RequestID: "native-last", Version: next.Version, Action: "move", Move: "g1g7"}), ""), 200)
	if final.Feedback == nil || final.Feedback.Verdict != "correct" || final.Line[2].SAN != "Qg7#" {
		t.Fatalf("native drill did not finish with checkmate: %+v", final)
	}
}
