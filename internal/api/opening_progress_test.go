package api

import (
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOpeningReviewIntervals(t *testing.T) {
	zone, err := time.LoadLocation("America/Vancouver")
	if err != nil {
		t.Fatal(err)
	}
	// The first interval crosses the spring clock change. AddDate keeps
	// the review on March 9 even when practice was just before midnight.
	now := time.Date(2026, time.March, 6, 23, 30, 0, 0, zone)
	card := openingCard{}
	for i, due := range []string{"2026-03-09", "2026-03-16", "2026-03-30", "2026-04-29", "2026-05-29"} {
		card = card.review(now, "correct")
		want := openingCard{Last: now.Format(time.DateOnly), Due: due, Streak: min(i+1, 4)}
		if card != want {
			t.Fatalf("review %d: got %+v, want %+v", i+1, card, want)
		}
		for _, grade := range []string{"correct", "hint", "miss"} {
			if repeat := card.review(now, grade); repeat != card {
				t.Fatalf("same-day %s changed first result: %+v", grade, repeat)
			}
		}
		if early := card.review(now.AddDate(0, 0, 1), "correct"); early != card {
			t.Fatalf("early success advanced the schedule: %+v", early)
		}
		now, err = time.ParseInLocation(time.DateOnly, due, zone)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpeningReviewRecovery(t *testing.T) {
	now := time.Date(2026, time.December, 31, 12, 0, 0, 0, time.UTC)
	start := openingCard{Last: "2026-12-24", Due: "2026-12-31", Streak: 2, Misses: 1}
	miss := start.review(now, "miss")
	if miss != (openingCard{Last: "2026-12-31", Due: "2026-12-31", Misses: 2}) {
		t.Fatalf("miss should stay due for today's session: %+v", miss)
	}
	if repeat := miss.review(now, "miss"); repeat != miss {
		t.Fatalf("repeated miss counted twice: %+v", repeat)
	}
	for _, grade := range []string{"correct", "hint"} {
		recovered := miss.review(now, grade)
		if recovered != (openingCard{Last: "2026-12-31", Due: "2027-01-01", Misses: 2}) {
			t.Fatalf("after miss and %s, want another recall tomorrow: %+v", grade, recovered)
		}
		if again := recovered.review(now, "correct"); again != recovered {
			t.Fatalf("extra recall after recovery earned credit: %+v", again)
		}
		next := recovered.review(now.AddDate(0, 0, 1), "correct")
		if next.Streak != 1 || next.Due != "2027-01-04" || next.Misses != 2 {
			t.Fatalf("next unassisted recall should restart intervals: %+v", next)
		}
	}
	if hint := start.review(now, "hint"); hint != (openingCard{Last: "2026-12-31", Due: "2027-01-01", Misses: 1}) {
		t.Fatalf("hint should reset the streak without another miss: %+v", hint)
	}
}

const openingProgressPath = "/openings/progress"

func TestOpeningProgressPersistenceAndTimezone(t *testing.T) {
	dir := t.TempDir()
	server, closeServer := openTestServer(t, dir)
	defer func() { closeServer() }()
	profile := func(body string) openingProgress {
		t.Helper()
		method := http.MethodGet
		if body != "" {
			method = http.MethodPost
		}
		var result openingProgress
		decodeResponse(t, request(t, server, method, openingProgressPath, body, "localhost", "", 200), &result)
		return result
	}
	// These zones always have different local dates. Check the configured
	// default first, then the persisted player preference after reopening.
	const west, east = "Pacific/Pago_Pago", "Pacific/Kiritimati"
	server.config.DefaultTimezone = west
	checkDay := func(zone string) openingProgress {
		t.Helper()
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		before := time.Now().In(loc).Format(time.DateOnly)
		result := profile("")
		after := time.Now().In(loc).Format(time.DateOnly)
		if result.Today != before && result.Today != after {
			t.Fatalf("%s returned %s, want %s or %s", zone, result.Today, before, after)
		}
		return result
	}
	empty := checkDay(west)
	if empty.Cards == nil || empty.Choices == nil || len(empty.Cards)+len(empty.Choices) != 0 {
		t.Fatalf("empty profile should have initialized maps: %+v", empty)
	}
	request(t, server, http.MethodPatch, "/settings", `{"timezone":"Pacific/Kiritimati"}`, "localhost", "", 200)
	first := profile(`{"key":"london/1","grade":"correct"}`)
	today, err := time.Parse(time.DateOnly, first.Today)
	if err != nil {
		t.Fatal(err)
	}
	if first.Cards["london/1"] != (openingCard{Last: first.Today, Due: today.AddDate(0, 0, 3).Format(time.DateOnly), Streak: 1}) {
		t.Fatalf("first result: %+v", first)
	}
	profile(`{"key":"sicilian/2","grade":"hint"}`)
	profile(`{"key":"london","choice":"secondary"}`)
	profile(`{"key":"london","choice":"primary"}`)
	profile(`{"key":"sicilian","choice":"secondary"}`)
	saved := profile(`{"key":"caro-kann","choice":"off"}`)
	closeServer()
	server, closeServer = openTestServer(t, dir)
	reopened := checkDay(east)
	if reopened.Today == empty.Today || len(reopened.Cards) != 2 || !maps.Equal(saved.Cards, reopened.Cards) ||
		!maps.Equal(reopened.Choices, map[string]string{"london": "primary", "sicilian": "secondary", "caro-kann": "off"}) {
		t.Fatalf("reopening lost preferences, cards or timezone: %+v", reopened)
	}
}

func TestOpeningProgressInvalidPayloads(t *testing.T) {
	server, closeServer := openTestServer(t, t.TempDir())
	defer closeServer()
	for _, body := range []string{
		`{}`, `null`, `{"key":"a"}`, `{"key":"","grade":"correct"}`,
		`{"key":"x","grade":"unknown"}`, `{"key":"x","choice":"invalid"}`,
		`{"key":"x","grade":"miss","choice":"off"}`,
		`{"key":"x","grade":"correct","streak":4}`,
		`{"key":"x","choice":1}`, `{"key":"x","grade":"hint"}{}`,
		`{"key":"` + strings.Repeat("x", 257) + `","choice":"primary"}`,
	} {
		request(t, server, http.MethodPost, openingProgressPath, body, "localhost", "", 400)
	}
	var result openingProgress
	decodeResponse(t, request(t, server, http.MethodGet, openingProgressPath, "", "localhost", "", 200), &result)
	if len(result.Cards)+len(result.Choices) != 0 {
		t.Fatalf("invalid requests mutated opening progress: %+v", result)
	}
}
