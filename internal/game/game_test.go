package game

import (
	"slices"
	"strings"
	"testing"
)

func TestMoveGenerationPerft(t *testing.T) {
	cases := []struct {
		name string
		fen  string
		want [3]int
	}{
		{"initial position", StartFEN, [3]int{20, 400, 8902}},
		{"castling and pins", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", [3]int{48, 2039, 97862}},
		{"en passant and promotion", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", [3]int{14, 191, 2812}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			position, err := ParseFEN(test.fen)
			if err != nil {
				t.Fatal(err)
			}
			for index, want := range test.want {
				if got := perft(position, index+1); got != want {
					t.Errorf("depth %d = %d, want %d", index+1, got, want)
				}
			}
		})
	}
}

func perft(position Position, depth int) int {
	if depth == 0 {
		return 1
	}
	var nodes int
	for _, move := range position.legalMoves() {
		nodes += perft(position.apply(move), depth-1)
	}
	return nodes
}

func TestEnPassantHistory(t *testing.T) {
	tests := []struct {
		fen   string
		legal bool
	}{
		{"7k/8/8/3pP3/8/8/8/4K3 w - d6 0 1", true},
		{"4r2k/8/8/3pP3/8/8/8/4K3 w - d6 0 1", false},
	}
	for _, test := range tests {
		p, err := ParseFEN(test.fen)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(p.LegalMoves(), "e5d6"); got != test.legal {
			t.Errorf("en passant legality for %s = %v", test.fen, got)
		}
		if got := strings.HasSuffix(p.RepetitionKey(), " d6"); got != test.legal {
			t.Errorf("position identity for %s includes en passant = %v", test.fen, got)
		}
	}
}

func TestParsePGNMainline(t *testing.T) {
	pgn := `[Event "Test \"quoted\""]
[White "Alpha"]
[Black "Beta"]
[BlackElo "1200"]
[Result "0-1"]
[TimeControl "600+5"]
[UTCDate "2026.01.01"]
[UTCTime "08:09:10"]
[Link "https://www.chess.com/analysis/game/live/0042?foo=1"]

1.f3 {comment} (1. e4 (1. d4) e5) 1...e5$1 2.g4 Qh4# 0-1`
	side := "black"
	g, err := ParsePGN(pgn, &side)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Moves) != 4 || g.Moves[3].SAN != "Qh4#" || g.Moves[3].UCI != "d8h4" ||
		g.Moves[3].Ply != 4 || g.PGN != pgn || g.SourceKey != "chesscom:live:42" ||
		g.Rating == nil || *g.Rating != 1200 || g.PlayedAt == nil || g.DateKey != "2026-01-01" ||
		g.TimeControl == nil || *g.TimeControl != "600+5" {
		t.Fatalf("unexpected canonical game: %+v", g)
	}
	if g.Fingerprint == "" || g.InitialFEN != StartFEN {
		t.Fatalf("missing fingerprint or initial position: %+v", g)
	}
	beforeMate, err := ParseFEN(g.Moves[2].FEN)
	if err != nil {
		t.Fatal(err)
	}
	if san, err := beforeMate.SAN("d8h4"); err != nil || san != "Qh4#" {
		t.Fatalf("format mate: %s, %v", san, err)
	}
	if _, err := beforeMate.SAN("d8h5"); err == nil {
		t.Fatal("formatted illegal UCI move")
	}
}

func TestParsePGNSetUpMoves(t *testing.T) {
	tests := []struct{ fen, san, uci string }{
		{"4k3/P7/8/8/8/8/8/4K3 w - - 0 1", "a8=Q+", "a7a8q"},
		{"r3k2r/8/8/8/8/8/8/R3K2R b KQkq - 0 1", "O-O", "e8g8"},
		{"7k/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "exd6 e.p.", "e5d6"},
		{"7k/8/8/8/8/2N5/5N2/7K w - - 0 1", "Nce4", "c3e4"},
	}
	for _, test := range tests {
		g, err := ParsePGN("[SetUp \"1\"]\n[FEN \""+test.fen+"\"]\n\n1. "+test.san+" 1-0", nil)
		if err != nil {
			t.Errorf("%s: %v", test.san, err)
		} else if len(g.Moves) != 1 || g.Moves[0].UCI != test.uci {
			t.Errorf("%s replayed as %+v", test.san, g.Moves)
		}
	}
}

func TestRejectInvalidPGN(t *testing.T) {
	for _, pgn := range []string{
		"1. e4 *",
		"1. e5 1-0",
		"[Result \"1-0\"] 1. e4 0-1",
		"[Variant \"Crazyhouse\"] 1. e4 1-0",
		"1. e4 1-0 1. e4 0-1",
		"1. e4 (1. d4 1-0",
		"1. f3 e5 2. g4 Qh4# 1-0",
		"1. Nf3 Nf6 2. Ng1 Ng8 3. Nf3 Nf6 4. Ng1 Ng8 5. Nf3 Nf6 6. Ng1 Ng8 7. Nf3 Nf6 8. Ng1 Ng8 1-0",
	} {
		if _, err := ParsePGN(pgn, nil); err == nil {
			t.Errorf("accepted invalid PGN %q", pgn)
		}
	}
}
