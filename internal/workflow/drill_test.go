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
	"chesslab/internal/progress"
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

func TestUndoContinuesFromThePriorDecisionAndKeepsSchedulingConsistent(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	app := practiceAppWithEngine(t, t.TempDir(), func() time.Time { return now }, drillEngine{})
	handler := app.handler
	decodeResponse[map[string]any](t, send(handler, "PATCH", "/settings", []byte(`{"timezone":"UTC"}`), ""), 200)
	prompt := drillPrompt(t, app, "Drill fixture")
	root := "/prompts/" + prompt
	start := func(key, occurrence string) DrillView {
		t.Helper()
		return decodeResponse[DrillView](t, send(handler, "POST", root+"/drills", drillJSON(t,
			DrillStart{RequestID: key, Mode: "scheduled", DueOccurrenceID: occurrence}), ""), 200)
	}
	step := func(view DrillView, input DrillStep) DrillView {
		t.Helper()
		input.Version = view.Version
		return decodeResponse[DrillView](t, send(handler, "POST", root+"/drills/"+view.ID+"/steps", drillJSON(t, input), ""), 200)
	}
	move := func(view DrillView, key, move, occurrence string) DrillView {
		t.Helper()
		return step(view, DrillStep{RequestID: key, Action: "move", Move: move, DueOccurrenceID: occurrence})
	}
	accuracy := func() progress.Accuracy {
		t.Helper()
		return decodeResponse[progress.Report](t, send(handler, "GET", "/progress/rapid", nil, ""), 200).FirstTry
	}

	decodeResponse[Feedback](t, send(handler, "POST", root+"/attempts",
		drillJSON(t, Submission{RequestID: "review", Mode: "review", Action: "move", Move: "f1g2"}), ""), 200)
	decodeResponse[Exercise](t, send(handler, "POST", "/exercises", drillJSON(t, map[string]string{"momentId": prompt}), ""), 200)
	now = now.AddDate(0, 0, 1)
	occurrence := onlyDue(t, handler).OccurrenceID
	drill := start("due-one", occurrence)
	first := move(drill, "one-first", "f1g1", occurrence)
	miss := move(first, "one-miss", "g1g6", occurrence)
	if miss.Feedback == nil || miss.Feedback.Verdict != "incorrect" || len(miss.Line) != 3 {
		t.Fatalf("expected second move to miss the mate: %+v", miss)
	}
	if _, err := app.sql.DB().ExecContext(context.Background(), `UPDATE lab_attempts
		SET response=json_remove(response,'$.drill.id','$.drill.version') WHERE id=?`, miss.Feedback.AttemptID); err != nil {
		t.Fatal(err)
	}
	oldFeedback := decodeResponse[Feedback](t, send(handler, "GET",
		root+"/attempts/"+miss.Feedback.AttemptID+"/feedback?dueOccurrenceId="+occurrence, nil, ""), 200)
	if oldFeedback.Drill == nil || oldFeedback.Drill.ID != miss.ID || oldFeedback.Drill.Version != miss.Version {
		t.Fatalf("previously saved feedback must retain a working undo reference: %+v", oldFeedback)
	}
	undo := DrillStep{RequestID: "undo-miss", Action: "undo", DueOccurrenceID: occurrence}
	retry := step(miss, undo)
	if retry.ID == miss.ID || retry.FEN != first.FEN || len(retry.Line) != 2 || retry.Feedback != nil {
		t.Fatalf("undo lost the earlier moves or used the graded run: %+v", retry)
	}
	if repeated := step(miss, undo); repeated.ID != retry.ID || repeated.Version != retry.Version {
		t.Fatalf("repeated undo created a second retry: %+v", repeated)
	}
	solvedRetry := move(retry, "retry-solve", "g1g7", "")
	if solvedRetry.Feedback == nil || solvedRetry.Feedback.Verdict != "correct" || solvedRetry.Feedback.NextDueDate != nil ||
		accuracy() != (progress.Accuracy{Correct: 0, Total: 1}) {
		t.Fatalf("extra practice changed the schedule or accuracy: %+v", solvedRetry)
	}

	now = now.AddDate(0, 0, 1)
	occurrence = onlyDue(t, handler).OccurrenceID
	second := start("due-two", occurrence)
	second = move(second, "two-first", "f1g1", occurrence)
	second = move(second, "two-finish", "g1g7", occurrence)
	if second.Feedback == nil || accuracy() != (progress.Accuracy{Correct: 1, Total: 2}) {
		t.Fatalf("clean attempt should count as a first-try solve: %+v", second)
	}
	now = now.AddDate(0, 0, 1)
	occurrence = onlyDue(t, handler).OccurrenceID
	third := start("due-three", occurrence)
	third = move(third, "three-first", "f1g1", occurrence)
	rewind := DrillStep{RequestID: "undo-practice", Action: "undo", DueOccurrenceID: occurrence}
	rewound := step(third, rewind)
	if rewound.ID != third.ID || len(rewound.Line) != 0 || rewound.FEN != drillFEN || rewound.UndoCount != 1 ||
		onlyDue(t, handler).OccurrenceID != occurrence {
		t.Fatalf("active undo did not restore the current exercise: %+v", rewound)
	}
	if repeated := step(third, rewind); repeated.Version != rewound.Version || repeated.UndoCount != 1 {
		t.Fatalf("repeated undo changed the drill again: %+v", repeated)
	}
	rewound = move(rewound, "three-redo", "f1g1", occurrence)
	assisted := move(rewound, "three-finish", "g1g7", occurrence)
	if assisted.Feedback == nil || assisted.Feedback.Verdict != "correct" || assisted.Feedback.NextDueDate == nil ||
		*assisted.Feedback.NextDueDate != "2026-12-14" || accuracy() != (progress.Accuracy{Correct: 1, Total: 3}) {
		t.Fatalf("solving with an undo should reset the date and count as assisted: %+v", assisted)
	}

	now = now.AddDate(0, 0, 1)
	occurrence = onlyDue(t, handler).OccurrenceID
	fourth := start("due-four", occurrence)
	fourth = move(fourth, "four-first", "f1g1", occurrence)
	move(fourth, "four-finish", "g1g7", occurrence)
	now = now.AddDate(0, 0, 1)
	occurrence = onlyDue(t, handler).OccurrenceID
	fifth := start("due-five", occurrence)
	fifth = move(fifth, "five-first", "f1g1", occurrence)
	step(fifth, DrillStep{RequestID: "undo-before-switch", Action: "undo", DueOccurrenceID: occurrence})
	single := decodeResponse[Feedback](t, send(handler, "POST", root+"/attempts", drillJSON(t,
		Submission{RequestID: "finish-in-single-move", Mode: "scheduled", Action: "move", Move: "f1g2", DueOccurrenceID: occurrence}), ""), 200)
	if single.Verdict != "correct" || !single.Assisted || single.Drill != nil || single.NextDueDate == nil ||
		*single.NextDueDate != "2026-12-16" || accuracy() != (progress.Accuracy{Correct: 2, Total: 5}) {
		t.Fatalf("switching to single move lost undo assistance: %+v", single)
	}
}

func TestCompletedUndoRecoveryAndRequestReplay(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	app := practiceAppWithEngine(t, t.TempDir(), clock, drillEngine{})
	handler := app.handler
	decodeResponse[map[string]any](t, send(handler, "PATCH", "/settings", []byte(`{"timezone":"UTC"}`), ""), 200)
	prompt := drillPrompt(t, app, "Drill fixture")
	root := "/prompts/" + prompt
	start := func(input DrillStart) DrillView {
		t.Helper()
		return decodeResponse[DrillView](t, send(handler, "POST", root+"/drills", drillJSON(t, input), ""), 200)
	}
	move := func(view DrillView, input DrillStep) DrillView {
		t.Helper()
		input.Version, input.Action = view.Version, "move"
		return decodeResponse[DrillView](t, send(handler, "POST", root+"/drills/"+view.ID+"/steps", drillJSON(t, input), ""), 200)
	}
	decodeResponse[Feedback](t, send(handler, "POST", root+"/attempts",
		drillJSON(t, Submission{RequestID: "review-before-retry", Mode: "review", Action: "move", Move: "f1g2"}), ""), 200)
	decodeResponse[Exercise](t, send(handler, "POST", "/exercises", drillJSON(t, map[string]string{"momentId": prompt}), ""), 200)
	openRetry := start(DrillStart{RequestID: "unrelated-retry", Mode: "retry"})
	openRetry = move(openRetry, DrillStep{RequestID: "unrelated-first", Move: "f1g1"})
	now = now.AddDate(0, 0, 1)
	occurrence := onlyDue(t, handler).OccurrenceID
	due := start(DrillStart{RequestID: "due", Mode: "scheduled", DueOccurrenceID: occurrence})
	dueFirst := move(due, DrillStep{RequestID: "due-first", Move: "f1g1", DueOccurrenceID: occurrence})
	done := move(dueFirst, DrillStep{RequestID: "due-miss", Move: "g1g6", DueOccurrenceID: occurrence})
	undoPath := root + "/drills/" + done.ID + "/steps"
	undo := DrillStep{RequestID: "rewind-one", Version: done.Version, Action: "undo", DueOccurrenceID: occurrence}
	conflict := decodeResponse[struct {
		Code    string `json:"code"`
		RetryID string `json:"retryId"`
	}](t, send(handler, "POST", undoPath, drillJSON(t, undo), ""), 409)
	if conflict.Code != "retry_in_progress" || conflict.RetryID != openRetry.ID {
		t.Fatalf("missing recovery target for blocking retry: %+v", conflict)
	}
	resumed := start(DrillStart{RequestID: "resume-retry", Mode: "retry", ResumeRetryID: conflict.RetryID})
	if resumed.ID != openRetry.ID || resumed.FEN != openRetry.FEN {
		t.Fatalf("expected resuming the open retry: %+v", resumed)
	}
	move(resumed, DrillStep{RequestID: "finish-existing", Move: "g1g7"})
	blocking := start(DrillStart{RequestID: "another-retry", Mode: "retry"})
	undo.DiscardRetryID = conflict.RetryID
	response := send(handler, "POST", undoPath, drillJSON(t, undo), "")
	if response.Code != 409 {
		t.Fatalf("discard must not replace a newer retry: %d %s", response.Code, response.Body)
	}
	undo.DiscardRetryID = blocking.ID
	rewound := decodeResponse[DrillView](t, send(handler, "POST", undoPath, drillJSON(t, undo), ""), 200)
	if rewound.ID == blocking.ID || rewound.FEN != dueFirst.FEN || len(rewound.Line) != 2 {
		t.Fatalf("discard did not return to the scheduled drill's previous decision: %+v", rewound)
	}
	discarded := send(handler, "POST", root+"/drills/"+blocking.ID+"/steps",
		drillJSON(t, DrillStep{RequestID: "discarded-run", Action: "move", Move: "f1g1"}), "")
	if discarded.Code != 409 {
		t.Fatalf("discarded retry still accepts moves: %d %s", discarded.Code, discarded.Body)
	}

	undo.RequestID, undo.DiscardRetryID = "rewind-two", ""
	alias := drillJSON(t, undo)
	same := decodeResponse[DrillView](t, send(handler, "POST", undoPath, alias, ""), 200)
	if same.ID != rewound.ID {
		t.Fatalf("second undo should share the rewound retry: %+v", same)
	}
	finished := move(same, DrillStep{RequestID: "finish-rewound", Move: "g1g7"})
	backup := send(handler, "GET", "/backup", nil, "").Body.Bytes()
	restored := practiceAppWithEngine(t, t.TempDir(), clock, drillEngine{})
	handler = restored.handler
	preview := decodeResponse[RestorePreview](t, send(handler, "POST", "/restore/preview", backup, ""), 200)
	decodeResponse[map[string]any](t, send(handler, "POST", "/restore", backup, preview.Token), 200)
	replayed := decodeResponse[DrillView](t, send(handler, "POST", undoPath, alias, ""), 200)
	if replayed.ID != same.ID || replayed.Feedback == nil || replayed.Feedback.AttemptID != finished.Feedback.AttemptID {
		t.Fatalf("request replay after completion and restore created a new retry: %+v", replayed)
	}
	undo.DiscardRetryID = blocking.ID
	if changed := send(handler, "POST", undoPath, drillJSON(t, undo), ""); changed.Code != 409 {
		t.Fatalf("a replay with changed parameters passed: %d %s", changed.Code, changed.Body)
	}

	undo.RequestID, undo.DiscardRetryID = "lost-rewind-response", ""
	lost := drillJSON(t, undo)
	accepted := decodeResponse[DrillView](t, send(handler, "POST", undoPath, lost, ""), 200)
	// Model another tab discarding this retry before the first response arrives.
	if _, err := restored.sql.DB().ExecContext(context.Background(), "UPDATE lab_drills SET active=0 WHERE id=?", accepted.ID); err != nil {
		t.Fatal(err)
	}
	if rejected := send(handler, "POST", undoPath, lost, ""); rejected.Code != 409 {
		t.Fatalf("replay reopened the discarded retry: %d %s", rejected.Code, rejected.Body)
	}
}
