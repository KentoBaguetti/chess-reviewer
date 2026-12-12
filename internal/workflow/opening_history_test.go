package workflow

import (
	"testing"
	"time"

	"chesslab/internal/game"
)

func TestOpeningHistory(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	history := func() []openingGame {
		t.Helper()
		return decodeResponse[list[openingGame]](t, send(app.handler, "GET", "/openings/games", nil, ""), 200).Items
	}
	decodeResponse[importResult](t, send(app.handler, "POST", "/imports/pgn", importBody(t, "promotion.pgn"), ""), 200)
	decodeResponse[importResult](t, send(app.handler, "POST", "/imports/pgn", []byte(`{"pgn":"1. d4 d5 1-0"}`), ""), 200)
	if items := history(); items == nil || len(items) != 0 {
		t.Fatalf("setup and unassigned games should be excluded: %+v", items)
	}

	white := decodeResponse[importResult](t, send(app.handler, "POST", "/imports/pgn", importBody(t, "white.pgn"), ""), 200)
	black := decodeResponse[importResult](t, send(app.handler, "POST", "/imports/pgn", importBody(t, "black.pgn"), ""), 200)
	recolor := func(id string) {
		t.Helper()
		decodeResponse[game.Game](t, send(app.handler, "PATCH", "/games/"+id, []byte(`{"playerColor":"black"}`), ""), 200)
	}
	recolor(black.GameID)
	items := history()
	if len(items) != 2 || items[0].ID != black.GameID || items[1].ID != white.GameID {
		t.Fatalf("unexpected game order: %+v", items)
	}
	if g := items[0]; g.PlayerColor != "black" || g.Result != "0-1" || g.White != "FixtureOpponent" || g.Black != "FixturePlayer" ||
		len(g.Moves) != 4 || g.Moves[1].UCI != "e7e5" || g.Moves[1].FEN == "" || g.Moves[1].ExpectedScore != nil {
		t.Fatalf("wrong opening for unanalysed game: %+v", g)
	}

	graph := []byte(`{"perspective":"white","points":[{"ply":0,"expectedScore":0.5},{"ply":1,"expectedScore":0.75},{"ply":3,"expectedScore":0},{"ply":4,"expectedScore":null}]}`)
	for _, item := range items {
		if err := app.store.SaveAnalysis(t.Context(), item.ID, "one", item.PlayerColor, graph, nil); err != nil {
			t.Fatal(err)
		}
	}
	items = history()
	for i, want := range []float64{.25, .75} {
		moves := items[i].Moves
		if moves[0].ExpectedScore == nil || *moves[0].ExpectedScore != want || moves[1].ExpectedScore != nil ||
			moves[2].ExpectedScore == nil || *moves[2].ExpectedScore != float64(1-i) || moves[3].ExpectedScore != nil {
			t.Fatalf("incorrect post-move score for %s", items[i].PlayerColor)
		}
	}
	recolor(white.GameID)
	if g := history()[1]; g.PlayerColor != "black" || g.Moves[0].ExpectedScore != nil {
		t.Fatal("changing player color left stale analysis in opening report")
	}
}

func TestOpeningHistoryLimits(t *testing.T) {
	app := newPracticeTestApp(t, t.TempDir(), nil)
	color := "white"
	record, err := game.ParsePGN("1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O Be7 6. Re1 b5 7. Bb3 d6 8. c3 O-O 9. h3 Nb8 10. d4 Nbd7 11. c4 c6 12. Nc3 Qc7 13. Be3 1-0", &color)
	if err != nil {
		t.Fatal(err)
	}
	for i := 100; i >= 0; i-- {
		played := time.Unix(int64(i), 0).UTC()
		record.PlayedAt = &played
		if _, duplicate, err := app.sql.AddGame(t.Context(), record); err != nil || duplicate {
			t.Fatalf("adding game %d: duplicate=%v err=%v", i, duplicate, err)
		}
	}
	items, err := app.store.openingGames(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 100 || *items[0].PlayedAt != "1970-01-01T00:01:40Z" || *items[99].PlayedAt != "1970-01-01T00:00:01Z" {
		t.Fatal("expected latest 100 games in descending play order")
	}
	for _, g := range items {
		if len(g.Moves) != 24 || g.Moves[23].FEN != record.Moves[23].FEN {
			t.Fatalf("wrong position at cutoff for game %s", g.ID)
		}
	}
}
