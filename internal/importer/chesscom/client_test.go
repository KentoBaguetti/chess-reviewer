package chesscom

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"chesslab/internal/game"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
)

const archivePath = "/pub/player/demo/games/"

func TestRefreshRateLimitedArchiveAndDuplicatePGN(t *testing.T) {
	var february []archiveGame
	for id := 2; id <= 12; id++ {
		february = append(february, fixtureGame(id, time.February))
	}
	blitz := fixtureGame(13, time.February)
	blitz.TimeClass = "blitz"
	february = append(february, blitz)
	january := []archiveGame{fixtureGame(1, time.January)}
	var fetched []string
	requestCount := 0
	client, store := fixtureClient(t, func(request *http.Request) *http.Response {
		path := request.URL.Path
		fetched = append(fetched, path)
		if request.Header.Get("User-Agent") == "" {
			t.Error("missing application User-Agent")
		}
		switch path {
		case archivePath + "archives":
			return jsonResponse(t, map[string]any{"archives": []string{
				BaseURL + archivePath + "2026/01", BaseURL + archivePath + "2026/02",
				"https://untrusted.test" + archivePath + "2026/03",
			}})
		case archivePath + "2026/02":
			requestCount++
			if requestCount == 1 {
				response := httpResponse(http.StatusTooManyRequests, "")
				response.Header.Set("Retry-After", "1")
				return response
			}
			return jsonResponse(t, map[string]any{"games": february})
		case archivePath + "2026/01":
			return jsonResponse(t, map[string]any{"games": january})
		default:
			t.Errorf("unexpected fixture request: %s", request.URL)
			return httpResponse(404, "")
		}
	})
	var waits []time.Duration
	client.wait = func(_ context.Context, duration time.Duration) error {
		waits = append(waits, duration)
		return nil
	}

	initialGame, err := game.ParsePGN(fixtureGame(12, time.February).PGN, nil)
	if err != nil {
		t.Fatal(err)
	}
	existing, _, err := store.AddGame(t.Context(), initialGame)
	if err != nil {
		t.Fatal(err)
	}
	var counts jobs.Counts
	remember := func(_ context.Context, _, _ int, _ string, current *jobs.Counts) error {
		counts = *current
		return nil
	}
	err = client.refresh(t.Context(), Request{Username: "Demo"}, remember)
	if err != nil {
		t.Fatal(err)
	}
	if counts != (jobs.Counts{Imported: 9, Existing: 1, Skipped: 1}) {
		t.Fatalf("latest counts: %+v", counts)
	}
	if !reflect.DeepEqual(waits, []time.Duration{time.Second}) {
		t.Fatalf("incorrect rate-limit backoff: %v", waits)
	}
	if !reflect.DeepEqual(fetched, []string{archivePath + "archives", archivePath + "2026/02", archivePath + "2026/02"}) {
		t.Fatalf("archive processing order: %v", fetched)
	}
	archived, err := store.GetGame(t.Context(), existing.ID)
	if err != nil || archived.Source != "chesscom" || archived.Rated == nil || !*archived.Rated ||
		archived.PlayerColor == nil || *archived.PlayerColor != "black" ||
		archived.TimeControl == nil || *archived.TimeControl != "600+5" {
		t.Fatalf("PGN and archive did not merge: %+v, %v", archived, err)
	}

	if err := client.refresh(t.Context(), Request{Username: "Demo", Older: true}, remember); err != nil {
		t.Fatal(err)
	}
	if counts != (jobs.Counts{Imported: 2, Existing: 10, Skipped: 1}) || fetched[len(fetched)-1] != archivePath+"2026/01" {
		t.Fatalf("older import counts or requests: %+v, %v", counts, fetched)
	}
}

func TestRefreshRetainsPartialSuccess(t *testing.T) {
	client, store := fixtureClient(t, func(request *http.Request) *http.Response {
		switch request.URL.Path {
		case archivePath + "archives":
			return jsonResponse(t, map[string]any{"archives": []string{
				BaseURL + archivePath + "2026/01", BaseURL + archivePath + "2026/02",
			}})
		case archivePath + "2026/02":
			return jsonResponse(t, map[string]any{"games": []archiveGame{fixtureGame(1, time.February)}})
		case archivePath + "2026/01":
			return httpResponse(http.StatusBadGateway, "")
		default:
			t.Errorf("unexpected fixture request: %s", request.URL)
			return httpResponse(404, "")
		}
	})
	client.wait = func(context.Context, time.Duration) error { return nil }
	var counts jobs.Counts
	err := client.refresh(t.Context(), Request{Username: "Demo"}, func(_ context.Context, _, _ int, _ string, current *jobs.Counts) error {
		counts = *current
		return nil
	})
	var failure *jobs.Failure
	if !errors.As(err, &failure) || !failure.Retryable || counts.Imported != 1 || counts.Failed != 1 {
		t.Fatalf("partial response got counts %+v and error %v", counts, err)
	}
	if _, total, err := store.ListGames(t.Context(), 10, 0, sqlite.GameFilter{}); err != nil || total != 1 {
		t.Fatalf("partial result lost: total %d, error %v", total, err)
	}
}

func TestRefreshUnknownEmptyAndCancellation(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		code   string
	}{
		{"unknown", http.StatusNotFound, "", "unknown_username"},
		{"empty", http.StatusOK, `{"archives":[]}`, ""},
		{"cancel", http.StatusTooManyRequests, "", "cancel"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			client, _ := fixtureClient(t, func(*http.Request) *http.Response {
				return httpResponse(test.status, test.body)
			})
			client.wait = func(ctx context.Context, _ time.Duration) error {
				cancel()
				return ctx.Err()
			}
			err := client.refresh(ctx, Request{Username: "Demo"}, func(context.Context, int, int, string, *jobs.Counts) error {
				return nil
			})
			switch test.code {
			case "":
				if err != nil {
					t.Fatal(err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("unexpected cancellation result: %v", err)
				}
			default:
				var failure *jobs.Failure
				if !errors.As(err, &failure) || failure.Code != test.code {
					t.Fatalf("wanted %s, got %v", test.code, err)
				}
			}
		})
	}
}

func fixtureGame(id int, month time.Month) archiveGame {
	ended := time.Date(2026, month, id, 3, 4, 5, 0, time.UTC)
	return archiveGame{
		URL:         fmt.Sprintf("https://www.chess.com/game/live/%d", id),
		PGN:         fmt.Sprintf("[White \"Opponent\"]\n[Black \"Demo\"]\n[UTCDate \"%s\"]\n[UTCTime \"02:03:04\"]\n[Result \"0-1\"]\n1. f3 e5 2. g4 Qh4# 0-1", ended.Format("2006.01.02")),
		Rules:       "chess",
		Rated:       true,
		TimeClass:   "rapid",
		TimeControl: "600+5",
		EndTime:     ended.Unix(),
		White:       Player{Username: "Opponent", Rating: 1100},
		Black:       Player{Username: "Demo", Rating: 1200},
	}
}

type fixtureTransport func(request *http.Request) *http.Response

func (f fixtureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request), nil
}

func fixtureClient(t *testing.T, fixture fixtureTransport) (*Client, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	client, err := New(&http.Client{Transport: fixture}, BaseURL, store)
	if err != nil {
		t.Fatal(err)
	}
	return client, store
}

func jsonResponse(t *testing.T, payload any) *http.Response {
	t.Helper()
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return httpResponse(http.StatusOK, string(encoded))
}

func httpResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
