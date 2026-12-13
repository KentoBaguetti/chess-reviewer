package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/api"
	"chesslab/internal/engine"
	"chesslab/internal/game"
	"chesslab/internal/jobs"
	"chesslab/internal/progress"
	"chesslab/internal/storage/sqlite"
)

type savedEvidenceEngine struct{}

func (savedEvidenceEngine) Probe(context.Context) (string, error) {
	return "", errors.New("engine unavailable")
}

func (savedEvidenceEngine) Search(context.Context, engine.Request) (engine.Result, error) {
	return engine.Result{}, errors.New("engine unavailable")
}

type practiceTestApp struct {
	sql     *sqlite.Store
	store   *Store
	handler http.Handler
}

func newPracticeTestApp(t *testing.T, dir string, now func() time.Time) practiceTestApp {
	t.Helper()
	return practiceAppWithEngine(t, dir, now, savedEvidenceEngine{})
}

func practiceAppWithEngine(t *testing.T, dir string, now func() time.Time, engine analysis.Engine) practiceTestApp {
	t.Helper()
	ctx := context.Background()
	db, err := sqlite.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store := NewStore(db.DB(), now)
	if err := store.Migrate(ctx, db.Migrate); err != nil {
		t.Fatal(err)
	}
	manager := jobs.NewManager(db.DB())
	router := api.New(db, manager, api.Config{Version: "test"})
	workflow := NewHTTP(store, db, manager, NewAnalysisJobs(store, db, engine))
	workflow.Register(router.Mux)
	return practiceTestApp{db, store, workflow.Handler(router)}
}

func send(handler http.Handler, method, path string, body []byte, restoreToken string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "http://127.0.0.1:8787/api/v1"+path, bytes.NewReader(body))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if restoreToken != "" {
		request.Header.Set("X-Restore-Token", restoreToken)
	}
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, request)
	return result
}

func decodeResponse[T any](t *testing.T, result *httptest.ResponseRecorder, status int) T {
	t.Helper()
	var value T
	if result.Code != status {
		t.Fatalf("HTTP %d, want %d: %s", result.Code, status, result.Body.String())
	}
	if err := json.Unmarshal(result.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

type importResult struct {
	GameID   string `json:"gameId"`
	Existing bool   `json:"existing"`
}

func importBody(t *testing.T, path string) []byte {
	t.Helper()
	pgn, err := os.ReadFile(filepath.Join("../../api/fixtures", path))
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"pgn": string(pgn), "playerColor": "white"})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestM1ImportReplayAndReopen(t *testing.T) {
	dir := t.TempDir()
	first := newPracticeTestApp(t, dir, nil)
	handler := first.handler
	pgn := importBody(t, "white.pgn")
	imported := decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", pgn, ""), 200)
	for _, sample := range []string{"black.pgn", "quiet.pgn", "forced-mate.pgn", "alternatives.pgn", "promotion.pgn"} {
		decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", importBody(t, sample), ""), 200)
	}
	black := decodeResponse[map[string]any](t, send(handler, "PATCH", "/games/"+imported.GameID,
		[]byte(`{"playerColor":"black"}`), ""), 200)
	if black["playerColor"] != "black" || black["timeControl"] != "600+5" || black["initialFen"] == "" || len(black["moves"].([]any)) != 9 {
		t.Fatalf("replay state missing or incorrect: %+v", black)
	}
	if err := first.sql.Close(); err != nil {
		t.Fatal(err)
	}
	handler = newPracticeTestApp(t, dir, nil).handler
	detail := decodeResponse[map[string]any](t, send(handler, "GET", "/games/"+imported.GameID, nil, ""), 200)
	if detail["playerColor"] != "black" || detail["id"] != imported.GameID {
		t.Fatalf("persisted game changed: %+v", detail)
	}
	again := decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", pgn, ""), 200)
	if !again.Existing || again.GameID != imported.GameID {
		t.Fatalf("repeat import created a duplicate: %+v", again)
	}
}

func TestReviewPracticeAndRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	app := newPracticeTestApp(t, dir, clock)
	handler := app.handler
	tz := []byte(`{"timezone":"UTC"}`)
	decodeResponse[map[string]any](t, send(handler, "PATCH", "/settings", tz, ""), 200)
	imported := decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", importBody(t, "forced-mate.pgn"), ""), 200)
	gameID := imported.GameID
	_, err := app.sql.DB().ExecContext(ctx, `UPDATE games SET source='chesscom',rated=1,time_class='rapid',
		white_rating=1234,played_at='2026-12-10T09:00:00Z' WHERE id=?`, gameID)
	if err != nil {
		t.Fatal(err)
	}
	fen := "6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1"
	mate := 1
	evidence := analysis.Evidence{GameID: gameID, FEN: fen, InitialFEN: fen, Side: "white",
		Better: engine.Line{Score: engine.Score{Mate: &mate}, Moves: []string{"e1e8"}},
		Played: engine.Line{Moves: []string{"e1d1", "g7g6"}}, GameLine: []string{"e1d1", "g7g6"}}
	rawEvidence, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.store.SaveAnalysis(ctx, gameID, "test-revision", "white", []byte(`{}`),
		[]AnalysisMoment{{FEN: fen, Side: "white", Evidence: rawEvidence}}); err != nil {
		t.Fatal(err)
	}
	reviewPath := "/games/" + gameID + "/review"
	review := decodeResponse[Review](t, send(handler, "GET", reviewPath, nil, ""), 200)
	if len(review.Moments) != 1 || review.Moments[0].Addressed {
		t.Fatalf("unexpected initial review: %+v", review)
	}
	id := review.Moments[0].ID
	promptPath := "/prompts/" + id
	assertBlind(t, handler, promptPath)
	if result := send(handler, "POST", reviewPath+"/complete", nil, ""); result.Code != 409 {
		t.Fatalf("unfinished review completed: %s", result.Body)
	}
	attemptPath := promptPath + "/attempts"
	if result := send(handler, "POST", attemptPath, []byte(`{"requestId":"invalid","mode":"review","action":"move","move":"e1d2"}`), ""); result.Code != 400 {
		t.Fatalf("illegal move accepted: %s", result.Body)
	}
	reviewFeedback := decodeResponse[Feedback](t, send(handler, "POST", attemptPath,
		[]byte(`{"requestId":"review","mode":"review","action":"move","move":"e1e8"}`), ""), 200)
	if reviewFeedback.Verdict != "correct" || reviewFeedback.NextDueDate != nil || reviewFeedback.ReplySource != "game" {
		t.Fatalf("unexpected review feedback: %+v", reviewFeedback)
	}
	decodeResponse[ReviewMoment](t, send(handler, "PATCH", "/moments/"+id, []byte(`{"theme":"missed tactics","useful":true}`), ""), 200)
	completed := decodeResponse[Review](t, send(handler, "POST", reviewPath+"/complete", nil, ""), 200)
	if !completed.Complete {
		t.Fatal("review was not completed")
	}
	save, _ := json.Marshal(map[string]string{"momentId": id})
	exercise := decodeResponse[Exercise](t, send(handler, "POST", "/exercises", save, ""), 200)
	again := decodeResponse[Exercise](t, send(handler, "POST", "/exercises", save, ""), 200)
	if exercise != again || exercise.DueDate != "2026-12-11" {
		t.Fatalf("expected idempotent save for tomorrow: %+v / %+v", exercise, again)
	}
	if got := decodeResponse[list[DuePrompt]](t, send(handler, "GET", "/practice/due", nil, ""), 200); len(got.Items) != 0 {
		t.Fatalf("practice before due date: %+v", got)
	}
	saved := decodeResponse[list[SavedExercise]](t, send(handler, "GET", "/exercises", nil, ""), 200)
	if len(saved.Items) != 1 || saved.Items[0].Exercise != exercise || saved.Items[0].GameID != gameID {
		t.Fatalf("newly saved exercise is missing from the bank: %+v", saved)
	}
	if err := app.sql.Close(); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	app = newPracticeTestApp(t, dir, clock)
	handler = app.handler
	reopened := decodeResponse[list[SavedExercise]](t, send(handler, "GET", "/exercises", nil, ""), 200)
	if len(reopened.Items) != 1 || reopened.Items[0] != saved.Items[0] {
		t.Fatalf("saved exercise did not survive restart: %+v", reopened)
	}
	due := onlyDue(t, handler)
	assertBlind(t, handler, promptPath)
	assertNoFeedback(t, handler, attemptPath, reviewFeedback.AttemptID, due.OccurrenceID)

	solve, _ := json.Marshal(Submission{RequestID: "solve", Mode: "scheduled", Action: "move", Move: "e1e8", DueOccurrenceID: due.OccurrenceID})
	miss, _ := json.Marshal(Submission{RequestID: "miss", Mode: "scheduled", Action: "reveal", DueOccurrenceID: due.OccurrenceID})
	// Two tabs retry the same successful submission in parallel.
	results := make([]*httptest.ResponseRecorder, 2)
	var wait sync.WaitGroup
	for i := range results {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[i] = send(handler, "POST", attemptPath, solve, "")
		}()
	}
	wait.Wait()
	feedback := decodeResponse[Feedback](t, results[0], 200)
	retry := decodeResponse[Feedback](t, results[1], 200)
	if feedback.AttemptID != retry.AttemptID || feedback.NextDueDate == nil || *feedback.NextDueDate != "2026-12-12" {
		t.Fatalf("unexpected attempt results: %+v / %+v", feedback, retry)
	}
	if result := send(handler, "POST", attemptPath, miss, ""); result.Code != 409 {
		t.Fatalf("stale occurrence could schedule again: %s", result.Body)
	}
	if err := app.sql.Close(); err != nil {
		t.Fatal(err)
	}
	app = newPracticeTestApp(t, dir, clock)
	handler = app.handler
	if got := decodeResponse[list[DuePrompt]](t, send(handler, "GET", "/practice/due", nil, ""), 200); len(got.Items) != 0 {
		t.Fatalf("solved occurrence returned after restart: %+v", got)
	}
	rescheduled := decodeResponse[list[SavedExercise]](t, send(handler, "GET", "/exercises", nil, ""), 200)
	if len(rescheduled.Items) != 1 || rescheduled.Items[0].ID != exercise.ID || rescheduled.Items[0].DueDate != *feedback.NextDueDate {
		t.Fatalf("next due date did not survive restart: %+v", rescheduled)
	}
	now = now.AddDate(0, 0, 1)
	second := onlyDue(t, handler)
	if second.OccurrenceID == due.OccurrenceID {
		t.Fatal("occurrence IDs were reused")
	}
	assertBlind(t, handler, promptPath)
	assertNoFeedback(t, handler, attemptPath, feedback.AttemptID, second.OccurrenceID)
	reveal, _ := json.Marshal(Submission{RequestID: "reveal", Mode: "scheduled", Action: "reveal", DueOccurrenceID: second.OccurrenceID})
	missFeedback := decodeResponse[Feedback](t, send(handler, "POST", attemptPath, reveal, ""), 200)
	if missFeedback.Verdict != "revealed" || missFeedback.NextDueDate == nil || *missFeedback.NextDueDate != "2026-12-13" {
		t.Fatalf("reveal must reset scheduling: %+v", missFeedback)
	}
	now = now.AddDate(0, 0, 1)
	third := onlyDue(t, handler)
	originalReport := send(handler, "GET", "/progress/rapid", nil, "")
	report := decodeResponse[progress.Report](t, originalReport, 200)
	if report.FirstTry.Correct != 1 || report.FirstTry.Total != 2 || report.Recent.ReviewedCount != 1 ||
		len(report.Recent.Themes) != 1 || report.Recent.Themes[0].Theme != "missed tactics" {
		t.Fatalf("unexpected report: %+v", report)
	}

	snapshotResponse := send(handler, "GET", "/backup", nil, "")
	legacy := decodeResponse[Snapshot](t, snapshotResponse, 200)
	snapshot := append([]byte{}, snapshotResponse.Body.Bytes()...)
	newDir := t.TempDir()
	fresh := newPracticeTestApp(t, newDir, clock).handler
	if invalid := send(fresh, "POST", "/restore/preview", []byte(`{"version":1,"data":{}}`), ""); invalid.Code != 400 {
		t.Fatalf("malformed backup accepted: %s", invalid.Body)
	}
	legacy.Version = 2
	delete(legacy.Data, "lab_drill_undo_requests")
	decodeResponse[RestorePreview](t, send(fresh, "POST", "/restore/preview", drillJSON(t, legacy), ""), 200)
	legacy.Version = 1
	delete(legacy.Data, "lab_drills")
	decodeResponse[RestorePreview](t, send(fresh, "POST", "/restore/preview", drillJSON(t, legacy), ""), 200)
	preview := decodeResponse[RestorePreview](t, send(fresh, "POST", "/restore/preview", snapshot, ""), 200)
	if preview.Counts["attempts"] != 3 || preview.Counts["exercises"] != 1 {
		t.Fatalf("wrong restore preview: %+v", preview)
	}
	if result := send(fresh, "POST", "/restore", append(append([]byte{}, snapshot...), '\n'), preview.Token); result.Code != 409 {
		t.Fatalf("restore accepted bytes not previewed: %s", result.Body)
	}
	decodeResponse[map[string]any](t, send(fresh, "POST", "/restore", snapshot, preview.Token), 200)
	if restored := onlyDue(t, fresh); restored != third {
		t.Fatalf("due queue changed after restoring: %+v / %+v", restored, third)
	}
	restoredReview := decodeResponse[Review](t, send(fresh, "GET", reviewPath, nil, ""), 200)
	if !restoredReview.Complete || restoredReview.Moments[0].AttemptID == nil ||
		*restoredReview.Moments[0].AttemptID != reviewFeedback.AttemptID {
		t.Fatalf("review history changed after restoring: %+v", restoredReview)
	}
	restoredReport := send(fresh, "GET", "/progress/rapid", nil, "")
	if restoredReport.Code != 200 || restoredReport.Body.String() != originalReport.Body.String() {
		t.Fatalf("report changed after restoring: %s", restoredReport.Body)
	}
	if files, err := os.ReadDir(filepath.Join(newDir, "restore-recovery")); err != nil || len(files) != 1 {
		t.Fatalf("missing pre-restore copy: %v, %v", files, err)
	}

	// Older analyses still have verified improvements. Adding a new analysis
	// revision must neither carry them into its summary nor retire their drills.
	summary := decodeResponse[ReviewSummary](t, send(handler, "GET", reviewPath+"/summary", nil, ""), 200)
	if !summary.Legacy || summary.Accuracy.Total != 0 || len(summary.Strengths) != 0 || len(summary.Improvements) != 1 {
		t.Fatalf("legacy summary: %+v", summary)
	}
	profile := decodeResponse[PracticeSet](t, send(handler, "GET", "/practice/set", nil, ""), 200).Profile
	if len(profile.Rows) != 1 || profile.Rows[0].Theme != "missed tactics" {
		t.Fatalf("confirmed theme missing before reanalysis: %+v", profile)
	}
	if err := app.store.SaveAnalysis(ctx, gameID, "new-revision", "white", []byte(`{"summary":{"accuracy":{"within":1,"total":2}}}`), nil); err != nil {
		t.Fatal(err)
	}
	summary = decodeResponse[ReviewSummary](t, send(handler, "GET", reviewPath+"/summary", nil, ""), 200)
	if summary.Legacy || summary.Accuracy.Total != 2 || len(summary.Improvements) != 0 || onlyDue(t, handler) != third {
		t.Fatalf("reanalysis changed the schedule or leaked old evidence: %+v", summary)
	}
	// Active reports follow the new review. Scheduled practice retains its history.
	after := decodeResponse[progress.Report](t, send(handler, "GET", "/progress/rapid", nil, ""), 200)
	profile = decodeResponse[PracticeSet](t, send(handler, "GET", "/practice/set", nil, ""), 200).Profile
	if after.Recent.ReviewedCount != 0 || len(after.Recent.Themes) != 0 || len(profile.Rows) != 0 ||
		after.FirstTry != report.FirstTry {
		t.Fatalf("unexpected reports after reanalysis: rapid=%+v profile=%+v", after, profile)
	}
	assertBlind(t, handler, promptPath)
	assertNoFeedback(t, handler, attemptPath, missFeedback.AttemptID, third.OccurrenceID)
}

func TestDueQueueOverdueFirstAtLocalMidnight(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 3, 12, 0, 0, 0, zone).UTC()
	app := newPracticeTestApp(t, t.TempDir(), func() time.Time { return now })
	handler := app.handler
	decodeResponse[map[string]any](t, send(handler, "PATCH", "/settings", []byte(`{"timezone":"America/Santiago"}`), ""), 200)
	imported := decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", importBody(t, "white.pgn"), ""), 200)
	gamePath := "/games/" + imported.GameID
	record := decodeResponse[game.Game](t, send(handler, "GET", gamePath, nil, ""), 200)
	// Due queue entries only need the positions. Grader evidence is not read here.
	if err := app.store.SaveAnalysis(t.Context(), record.ID, "due-order", "white", []byte(`{}`), []AnalysisMoment{
		{Ply: 0, FEN: record.InitialFEN, Side: "white", Evidence: []byte(`{}`)},
		{Ply: 2, FEN: record.Moves[1].FEN, Side: "white", Evidence: []byte(`{}`)},
		{Ply: 4, FEN: record.Moves[3].FEN, Side: "white", Evidence: []byte(`{}`)},
	}); err != nil {
		t.Fatal(err)
	}
	review := decodeResponse[Review](t, send(handler, "GET", gamePath+"/review", nil, ""), 200)
	save := func(moment ReviewMoment) Exercise {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"momentId": moment.ID})
		return decodeResponse[Exercise](t, send(handler, "POST", "/exercises", body, ""), 200)
	}
	overdue := save(review.Moments[0])
	now = time.Date(2026, 9, 5, 0, 30, 0, 0, zone).UTC()
	tomorrow := save(review.Moments[1])
	now = time.Date(2026, 9, 5, 23, 59, 0, 0, zone).UTC()
	if due := onlyDue(t, handler); due.ExerciseID != overdue.ID {
		t.Fatalf("unexpected exercise before the local day changes: %+v", due)
	}
	now = now.Add(time.Minute)
	future := save(review.Moments[2])
	due := decodeResponse[list[DuePrompt]](t, send(handler, "GET", "/practice/due", nil, ""), 200)
	if len(due.Items) != 2 || due.Items[0].ExerciseID != overdue.ID || due.Items[1].ExerciseID != tomorrow.ID || future.DueDate != "2026-09-07" {
		t.Fatalf("want overdue %s, then today's %s, with %s excluded: %+v", overdue.ID, tomorrow.ID, future.ID, due)
	}
}

func assertBlind(t *testing.T, handler http.Handler, path string) {
	t.Helper()
	prompt := decodeResponse[map[string]any](t, send(handler, "GET", path, nil, ""), 200)
	for _, field := range []string{"id", "fen", "side", "actions"} {
		if prompt[field] == nil {
			t.Fatalf("blind response lacks %s", field)
		}
	}
	if len(prompt) != 4 {
		t.Fatalf("blind response exposes extra fields: %+v", prompt)
	}
}

func assertNoFeedback(t *testing.T, handler http.Handler, path, attempt, occurrence string) {
	t.Helper()
	response := send(handler, "GET", path+"/"+attempt+"/feedback?dueOccurrenceId="+occurrence, nil, "")
	if response.Code != 404 {
		t.Fatalf("previous feedback leaked into a new occurrence: %s", response.Body)
	}
}

func onlyDue(t *testing.T, handler http.Handler) DuePrompt {
	t.Helper()
	value := decodeResponse[list[DuePrompt]](t, send(handler, "GET", "/practice/due", nil, ""), 200)
	if len(value.Items) != 1 {
		t.Fatalf("expected one due occurrence: %+v", value)
	}
	return value.Items[0]
}
