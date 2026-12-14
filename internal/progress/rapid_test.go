package progress

import (
	"reflect"
	"testing"
	"time"
)

func TestRapidUsesDisjointWindowsAndReviewedDenominators(t *testing.T) {
	rated := true
	rating := 1234
	newGame := func(id string, day int) Game {
		playedAt := time.Date(2026, time.December, day, 0, 0, 0, 0, time.UTC)
		return Game{ID: id, Source: "chesscom", TimeClass: "rapid", Rated: &rated, PlayedAt: &playedAt}
	}

	oldest := newGame("oldest", 1)
	oldest.Reviewed, oldest.Themes, oldest.Rating = true, []string{"missed tactics"}, &rating
	old := newGame("old", 2)
	old.Themes = []string{"missed tactics"}
	quiet := newGame("quiet", 3)
	quiet.Reviewed = true
	recent := newGame("recent", 4)
	recent.Reviewed, recent.Themes, recent.Rating = true, []string{"hung material", "hung material"}, &rating
	blitz := newGame("blitz", 5)
	blitz.TimeClass = "blitz"
	unknown := newGame("unknown", 6)
	unknown.Rated = nil
	accuracy := Accuracy{Correct: 2, Total: 3}

	report := Rapid([]Game{recent, old, quiet, unknown, blitz, oldest}, 2, accuracy, "")
	wantRecent := Window{GameIDs: []string{"recent", "quiet"}, GameCount: 2, ReviewedCount: 2, MissingRatingCount: 1,
		Themes: []ThemeCount{{Theme: "hung material", GameCount: 1, GameIDs: []string{"recent"}}}}
	wantPrevious := Window{GameIDs: []string{"old", "oldest"}, GameCount: 2, ReviewedCount: 1, MissingRatingCount: 1,
		Themes: []ThemeCount{{Theme: "missed tactics", GameCount: 1, GameIDs: []string{"oldest"}}}}
	if !reflect.DeepEqual(report.Recent, wantRecent) || !reflect.DeepEqual(report.Previous, wantPrevious) {
		t.Fatalf("wrong windows: %+v", report)
	}
	if len(report.Ratings) != 2 || report.Ratings[0].GameID != "oldest" || report.Ratings[1].GameID != "recent" {
		t.Fatalf("wrong rating series: %+v", report.Ratings)
	}
	if report.FirstTry != accuracy || report.ExcludedMetadataCount != 1 {
		t.Fatalf("wrong coverage: %+v", report)
	}
}

func TestRapidPilotKeepsFirstFollowUpGames(t *testing.T) {
	rated := true
	var games []Game
	for day, id := range []string{"a", "b", "c", "d", "e"} {
		at := time.Date(2026, 12, day+1, 0, 0, 0, 0, time.UTC)
		games = append(games, Game{ID: id, PlayedAt: &at, Source: "chesscom", Rated: &rated, TimeClass: "rapid", Reviewed: id != "d", Themes: []string{"fork"}})
	}
	partial := Rapid(games[:3], 2, Accuracy{}, "b").Pilot
	if partial == nil || partial.FollowUp.GameCount != 1 {
		t.Fatalf("partial pilot: %+v", partial)
	}
	report := Rapid(games, 2, Accuracy{}, "b")
	pilot := report.Pilot
	if pilot == nil || !reflect.DeepEqual(pilot.Baseline.GameIDs, []string{"b", "a"}) ||
		!reflect.DeepEqual(pilot.FollowUp.GameIDs, []string{"d", "c"}) || pilot.FollowUp.ReviewedCount != 1 ||
		pilot.FollowUp.Themes[0].GameCount != 1 || report.Recent.GameIDs[0] != "e" {
		t.Fatalf("unexpected pilot: %+v", pilot)
	}
	if Rapid(games, 2, Accuracy{}, "missing").Pilot != nil {
		t.Fatal("missing baseline should have no pilot")
	}
}
