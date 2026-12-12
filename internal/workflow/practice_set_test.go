package workflow

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
	"chesslab/internal/game"
	"chesslab/internal/progress"
)

func TestPersonalizedPracticeSetChoosesARecurringTheme(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	handler := app.handler
	getSet := func() PracticeSet {
		return decodeResponse[PracticeSet](t, send(handler, "GET", "/practice/set", nil, ""), 200)
	}
	if empty := getSet(); empty.Items == nil || len(empty.Items) != 0 || empty.Focus != nil {
		t.Fatalf("unexpected set for a fresh profile: %+v", empty)
	}

	add := func(fixture, date, theme string, earlierAnalysis bool) []ReviewMoment {
		t.Helper()
		imported := decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", importBody(t, fixture), ""), 200)
		path := "/games/" + imported.GameID
		source := decodeResponse[game.Game](t, send(handler, "GET", path, nil, ""), 200)
		if _, err := app.sql.DB().ExecContext(t.Context(), "UPDATE games SET played_at=? WHERE id=?", date, source.ID); err != nil {
			t.Fatal(err)
		}
		evidence := drillJSON(t, analysis.Evidence{Better: engine.Line{Moves: []string{source.Moves[0].UCI}}})
		moments := []AnalysisMoment{{FEN: source.InitialFEN, Side: "white", Evidence: evidence}}
		// The same board with a different clock must count as one position.
		changedClock := strings.Join(strings.Fields(source.InitialFEN)[:4], " ") + " 4 12"
		moments = append(moments, AnalysisMoment{Ply: 2, FEN: changedClock, Side: "white", Evidence: evidence})
		if earlierAnalysis {
			if err := app.store.SaveAnalysis(t.Context(), source.ID, "old", "white", []byte(`{}`), moments); err != nil {
				t.Fatal(err)
			}
		}
		if err := app.store.SaveAnalysis(t.Context(), source.ID, "current", "white", []byte(`{}`), moments); err != nil {
			t.Fatal(err)
		}
		review := decodeResponse[Review](t, send(handler, "GET", path+"/review", nil, ""), 200)
		for _, moment := range review.Moments {
			decodeResponse[ReviewMoment](t, send(handler, "PATCH", "/moments/"+moment.ID,
				drillJSON(t, map[string]string{"theme": theme}), ""), 200)
		}
		return review.Moments
	}
	older := add("forced-mate.pgn", "2026-12-01T00:00:00Z", "Spotting threats", true)
	if oneGame := getSet(); oneGame.Focus != nil || len(oneGame.Items) != 1 {
		t.Fatalf("one game should supply one distinct board and no recurring focus: %+v", oneGame)
	}
	recent := add("alternatives.pgn", "2026-12-02T00:00:00Z", "spotting threats", false)
	other := add("promotion.pgn", "2026-12-03T00:00:00Z", "Promotion", false)
	decodeResponse[ReviewMoment](t, send(handler, "PATCH", "/moments/"+other[0].ID, []byte(`{"useful":false}`), ""), 200)
	set := getSet()
	if set.Focus == nil || !strings.EqualFold(*set.Focus, "spotting threats") || set.FocusGames != 2 {
		t.Fatalf("focus should be supported by two games: %+v", set)
	}
	var got []string
	for _, item := range set.Items {
		got = append(got, item.PromptID)
	}
	if want := []string{recent[0].ID, older[0].ID, other[1].ID}; !slices.Equal(got, want) {
		t.Fatalf("practice positions = %v, want %v", got, want)
	}
}

func TestPersonalizedPracticeCanPlayAndSaveWithoutAffectingTheSchedule(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	app := practiceAppWithEngine(t, t.TempDir(), func() time.Time { return now }, drillEngine{})
	handler := app.handler
	decodeResponse[map[string]any](t, send(handler, "PATCH", "/settings", []byte(`{"timezone":"UTC"}`), ""), 200)
	promptID := drillPrompt(t, app, "Personalized fixture")
	set := decodeResponse[PracticeSet](t, send(handler, "GET", "/practice/set", nil, ""), 200)
	if len(set.Items) != 1 || set.Items[0].PromptID != promptID || set.Items[0].Theme == nil || *set.Items[0].Theme != "Missed mating chances" {
		t.Fatalf("the set should include the analyzed position with its engine theme: %+v", set)
	}
	path := "/prompts/" + promptID
	assertBlind(t, handler, path)
	view := decodeResponse[DrillView](t, send(handler, "POST", path+"/drills",
		drillJSON(t, DrillStart{RequestID: "recommended-drill", Mode: "retry"}), ""), 200)
	if view.Goal.Kind != "mate" || view.Feedback != nil {
		t.Fatalf("unexpected drill start: %+v", view)
	}
	feedback := decodeResponse[Feedback](t, send(handler, "POST", path+"/attempts", drillJSON(t,
		Submission{RequestID: "recommended-move", Mode: "retry", Action: "move", Move: "f1g2"}), ""), 200)
	if feedback.Verdict != "correct" || feedback.DueOccurrenceID != nil || feedback.NextDueDate != nil {
		t.Fatalf("unexpected extra-practice feedback: %+v", feedback)
	}
	review := decodeResponse[Review](t, send(handler, "GET", "/games/"+feedback.SourceGameID+"/review", nil, ""), 200)
	report := decodeResponse[progress.Report](t, send(handler, "GET", "/progress/rapid", nil, ""), 200)
	if review.Moments[0].Addressed || report.FirstTry.Total != 0 {
		t.Fatalf("extra practice changed review or first-try progress: %+v / %+v", review, report.FirstTry)
	}
	bank := decodeResponse[list[SavedExercise]](t, send(handler, "GET", "/exercises", nil, ""), 200)
	if len(bank.Items) != 0 {
		t.Fatalf("playing auto-saved exercises: %+v", bank)
	}
	payload := drillJSON(t, map[string]string{"momentId": promptID})
	saved := decodeResponse[Exercise](t, send(handler, "POST", "/exercises", payload, ""), http.StatusOK)
	if saved.DueDate != "2026-12-11" || saved != decodeResponse[Exercise](t, send(handler, "POST", "/exercises", payload, ""), 200) {
		t.Fatalf("saving the position should put it on tomorrow's schedule once: %+v", saved)
	}
}

func TestPracticeSetDistinguishesOnlyLegalEnPassant(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	handler := app.handler
	imported := decodeResponse[importResult](t, send(handler, "POST", "/imports/pgn", importBody(t, "white.pgn"), ""), 200)
	const pinned = "4r2k/8/8/3pP3/8/8/8/4K3 w - "
	const unpinned = "7k/8/8/3pP3/8/8/8/4K3 w - "
	evidence := drillJSON(t, analysis.Evidence{Better: engine.Line{Moves: []string{"e1d1"}}})
	moments := []AnalysisMoment{
		{Ply: 0, FEN: pinned + "d6 0 1", Side: "white", Evidence: evidence},
		{Ply: 2, FEN: pinned + "- 0 1", Side: "white", Evidence: evidence},
		{Ply: 4, FEN: unpinned + "d6 0 1", Side: "white", Evidence: evidence},
		{Ply: 6, FEN: unpinned + "- 0 1", Side: "white", Evidence: evidence},
	}
	if err := app.store.SaveAnalysis(t.Context(), imported.GameID, "en-passant", "white", []byte(`{}`), moments); err != nil {
		t.Fatal(err)
	}
	review := decodeResponse[Review](t, send(handler, "GET", "/games/"+imported.GameID+"/review", nil, ""), 200)
	set := decodeResponse[PracticeSet](t, send(handler, "GET", "/practice/set", nil, ""), 200)
	var got []string
	for _, item := range set.Items {
		got = append(got, item.PromptID)
	}
	want := []string{review.Moments[0].PromptID, review.Moments[2].PromptID, review.Moments[3].PromptID}
	if !slices.Equal(got, want) {
		t.Fatalf("practice positions = %v, want one pinned and two unpinned positions %v", got, want)
	}
}

func TestDailyProfileUsesExistingEvidenceAndLocalDay(t *testing.T) {
	now := time.Date(2026, 12, 11, 7, 59, 0, 0, time.UTC)
	app := practiceAppWithEngine(t, t.TempDir(), func() time.Time { return now }, drillEngine{})
	h := app.handler
	decodeResponse[map[string]any](t, send(h, "PATCH", "/settings", []byte(`{"timezone":"Etc/GMT+8"}`), ""), 200)
	id := drillPrompt(t, app, "Daily plan")
	get := func() PracticeSet {
		return decodeResponse[PracticeSet](t, send(h, "GET", "/practice/set", nil, ""), 200)
	}
	set := get()
	if set.Profile.Games != 1 || len(set.Profile.Rows) != 1 || set.Profile.Rows[0].Misses != 1 || len(set.Daily.Items) != 1 || set.Daily.Date != "2026-12-10" {
		t.Fatal(set)
	}
	feedback := decodeResponse[Feedback](t, send(h, "POST", "/prompts/"+id+"/attempts", drillJSON(t, Submission{RequestID: "daily", Mode: "retry", Action: "move", Move: "f1g2"}), ""), 200)
	if feedback.Classification == nil || !feedback.Classification.Miss {
		t.Fatal(feedback)
	}
	if set = get(); set.Daily.Completed != 1 || len(set.Daily.Items) != 0 || set.Profile.Rows[0].Attempts != 0 {
		t.Fatal(set)
	}
	now = now.Add(2 * time.Minute)
	if set = get(); set.Daily.Completed != 0 || len(set.Daily.Items) != 1 {
		t.Fatal(set)
	}
	decodeResponse[ReviewMoment](t, send(h, "PATCH", "/moments/"+id, []byte(`{"theme":"King safety"}`), ""), 200)
	if set = get(); len(set.Profile.Rows) != 1 || set.Profile.Rows[0].Theme != "King safety" {
		t.Fatal(set)
	}
	decodeResponse[Exercise](t, send(h, "POST", "/exercises", drillJSON(t, map[string]string{"momentId": id}), ""), 200)
	now = now.AddDate(0, 0, 1)
	if set = get(); len(set.Daily.Items) != 0 || set.Daily.Completed != 0 {
		t.Fatal(set)
	}
}
