package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"chesslab/internal/game"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
)

func TestPGNReplayAfterRestart(t *testing.T) {
	const pgn = "[Date \"2026.01.05\"]\n[White \"Demo White\"]\n[Black \"Demo Black\"]\n[Result \"0-1\"]\n\n1. f3 e5 2. g4 Qh4# 0-1"
	dir := t.TempDir()
	server, close := openTestServer(t, dir)
	call := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return request(t, server, method, path, body, "127.0.0.1:5173", "http://127.0.0.1:5173", status)
	}

	var status statusResponse
	decodeResponse(t, call(http.MethodGet, "/status", "", 200), &status)
	if status.Username != nil || status.Timezone != "Local" {
		t.Fatalf("unexpected initial status %+v", status)
	}

	input, _ := json.Marshal(map[string]string{"pgn": pgn, "playerColor": "white"})
	var imported struct {
		GameID   string `json:"gameId"`
		Existing bool   `json:"existing"`
	}
	decodeResponse(t, call(http.MethodPost, "/imports/pgn", string(input), 200), &imported)
	if imported.Existing || imported.GameID == "" {
		t.Fatalf("unexpected import: %+v", imported)
	}
	id := imported.GameID
	var replay game.Game
	decodeResponse(t, call(http.MethodGet, "/games/"+id, "", 200), &replay)
	if replay.PlayerColor == nil || *replay.PlayerColor != "white" || replay.PGN != pgn ||
		replay.InitialFEN != game.StartFEN || len(replay.Moves) != 4 || replay.Moves[3].SAN != "Qh4#" {
		t.Fatalf("unexpected replay: %+v", replay)
	}
	close()

	server, close = openTestServer(t, dir)
	defer close()
	decodeResponse(t, call(http.MethodPost, "/imports/pgn", string(input), 200), &imported)
	if !imported.Existing || imported.GameID != id {
		t.Fatalf("unexpected repeat import: %+v", imported)
	}
	decodeResponse(t, call(http.MethodPatch, "/games/"+id, `{"playerColor":"black"}`, 200), &replay)
	if replay.PlayerColor == nil || *replay.PlayerColor != "black" {
		t.Fatalf("player color did not update: %+v", replay)
	}
	var listing struct {
		Items []game.Summary `json:"items"`
		Total int            `json:"total"`
		Limit int            `json:"limit"`
	}
	decodeResponse(t, call(http.MethodGet, "/games?source=pgn&reviewStatus=unreviewed", "", 200), &listing)
	if listing.Total != 1 || listing.Limit != 20 || len(listing.Items) != 1 || listing.Items[0].ID != id {
		t.Fatalf("unexpected library: %+v", listing)
	}
	for query, want := range map[string]int{
		"playerColor=black&result=win&from=2026-01-05&to=2026-01-05&reviewStatus=unreviewed": 1,
		"playerColor=white": 0, "result=loss": 0, "result=draw": 0, "from=2026-01-06": 0, "to=2026-01-04": 0,
	} {
		decodeResponse(t, call("GET", "/games?"+query, "", 200), &listing)
		if listing.Total != want || len(listing.Items) != want {
			t.Errorf("%s: %+v", query, listing)
		}
	}
	for _, q := range []string{"result=bad", "playerColor=x", "from=bad", "from=2026-01-02&to=2026-01-01"} {
		call("GET", "/games?"+q, "", 400)
	}
	decodeResponse(t, call(http.MethodGet, "/games?source=chesscom", "", 200), &listing)
	if listing.Items == nil || len(listing.Items) != 0 || listing.Total != 0 {
		t.Fatalf("unexpected filtered library: %+v", listing)
	}
	call(http.MethodPost, "/imports/pgn", `{"pgn":"1. e4 *"}`, 400)
	call(http.MethodGet, "/games/not-present", "", 404)
}

func TestMutationsRequireSameLoopbackOrigin(t *testing.T) {
	server, done := openTestServer(t, t.TempDir())
	defer done()
	const settings = `{"timezone":"America/Vancouver","username":"Demo"}`
	request(t, server, http.MethodPatch, "/settings", settings, "127.0.0.1:5173", "https://example.com", 403)
	request(t, server, http.MethodPatch, "/settings", settings, "example.com", "http://example.com", 403)
	allowed := request(t, server, http.MethodPatch, "/settings", settings, "127.0.0.1:5173", "http://127.0.0.1:5173", 200)
	var status statusResponse
	decodeResponse(t, allowed, &status)
	if status.Username == nil || *status.Username != "Demo" || status.Timezone != "America/Vancouver" {
		t.Fatalf("settings not stored: %+v", status)
	}
	unset := request(t, server, http.MethodPatch, "/settings", `{"username":null}`, "127.0.0.1:8787", "", 200)
	decodeResponse(t, unset, &status)
	if status.Username != nil || status.Timezone != "America/Vancouver" {
		t.Fatalf("nullable username did not clear: %+v", status)
	}
}

func request(t *testing.T, handler http.Handler, method, path, body, host, origin string, status int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, Prefix+path, strings.NewReader(body))
	req.Host = host
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != status {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, recorder.Code, status, recorder.Body)
	}
	return recorder
}

func decodeResponse(t *testing.T, response *httptest.ResponseRecorder, target any) {
	t.Helper()
	if err := json.Unmarshal(response.Body.Bytes(), target); err != nil {
		t.Fatal(err)
	}
}

func openTestServer(t *testing.T, dir string) (*Server, func()) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return New(store, jobs.NewManager(store.DB()), Config{Version: "test"}), func() {
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegalMoves(t *testing.T) {
	server, close := openTestServer(t, t.TempDir())
	defer close()
	get := func(fen string, status int) []string {
		res := request(t, server, "GET", "/legal-moves?fen="+url.QueryEscape(fen), "", "localhost", "", status)
		var moves []string
		if status == 200 {
			decodeResponse(t, res, &moves)
		}
		return moves
	}
	get("bad", 400)
	moves := get("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 200)
	if len(moves) != 20 || !slices.Contains(moves, "e2e4") {
		t.Fatal(moves)
	}
	moves = get("k3r3/8/8/8/8/8/4R3/4K3 w - - 0 1", 200)
	if slices.Contains(moves, "e2d2") || !slices.Contains(moves, "e2e8") {
		t.Fatal(moves)
	}
}
