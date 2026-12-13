package analysis

import (
	"fmt"
	"strings"
	"testing"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

func TestQuietDefenseInLoss(t *testing.T) {
	// Both moves keep the graph level. The alternative rook move allows mate.
	for _, tc := range []struct{ side, fen, pgn, result, move, alternative, reply string }{
		{"white", "4r1k1/5ppp/8/8/8/R7/5PPP/6K1 w - - 0 1", "1. h3", "0-1", "h2h3", "a3b3", "e8e1"},
		{"black", "6k1/5ppp/r7/8/8/8/5PPP/4R1K1 b - - 0 1", "1... h6", "1-0", "h7h6", "a6b6", "e1e8"},
	} {
		t.Run(tc.side, func(t *testing.T) {
			record, err := game.ParsePGN(fmt.Sprintf("[FEN %q]\n[Result %q]\n\n%s %s", tc.fen, tc.result, tc.pgn, tc.result), &tc.side)
			if err != nil {
				t.Fatal(err)
			}
			fixture := &testEngine{search: func(r engine.Request) []engine.Line {
				if len(r.Moves) != 0 {
					return []engine.Line{scored(1, r.Depth, 500, tc.reply)}
				}
				top := scored(1, r.Depth, 500, tc.move)
				if r.MultiPV < 2 {
					return []engine.Line{top}
				}
				mate := -1
				return []engine.Line{top, {Rank: 2, Depth: r.Depth, Score: engine.Score{Mate: &mate}, Moves: []string{tc.alternative, tc.reply}}}
			}}
			a := New(fixture, DefaultProfile())
			store := make(savedPositions)
			for range 2 {
				got, err := a.Analyze(t.Context(), record, store, nil)
				if err != nil || len(got.Strengths) != 1 || len(got.Moments) != 0 {
					t.Fatalf("analysis = %+v, %v", got, err)
				}
				s := got.Strengths[0]
				if s.Label != "Great" || s.Evidence.Side != tc.side || s.Evidence.FEN != tc.fen ||
					s.Evidence.Played.Moves[0] != tc.move || s.Contrast.Moves[0] != tc.alternative ||
					!strings.Contains(s.Explanation, "checkmate") {
					t.Fatalf("defense = %+v", s)
				}
			}
			if len(fixture.calls) != 3 {
				t.Fatalf("expected two scans and one cached comparison, got %v", fixture.calls)
			}
		})
	}
}

func TestStrengthRequiresVerifiedContrast(t *testing.T) {
	board, err := game.ParseFEN(game.StartFEN)
	if err != nil {
		t.Fatal(err)
	}
	a := New(nil, DefaultProfile())
	top := scored(1, 14, 600, "e2e4")
	close := scored(2, 14, 570, "d2d4")
	other := scored(3, 14, 400, "a2a3")
	bound := scored(2, 14, 200, "g2g3")
	bound.Score.Bound = engine.UpperBound
	mate := -1
	unproven := engine.Line{Rank: 2, Depth: 14, Score: engine.Score{Mate: &mate}, Moves: []string{"d2d4"}}
	for _, tc := range []struct {
		name, played, label string
		lines               []engine.Line
	}{
		{"decisive gap", "e2e4", "Great", []engine.Line{top, scored(2, 14, 450, "d2d4")}},
		{"close second", "e2e4", "Best", []engine.Line{top, close, other}},
		{"near best", "d2d4", "Excellent", []engine.Line{top, close, other}},
		{"too far", "d2d4", "", []engine.Line{top, scored(2, 14, 569, "d2d4"), other}},
		{"no meaningful contrast", "e2e4", "", []engine.Line{top, close}},
		{"unknown played", "g2g3", "", []engine.Line{top, close, other}},
		{"bounded", "e2e4", "", []engine.Line{top, bound, other}},
		{"too shallow", "e2e4", "", []engine.Line{top, scored(2, 5, 100, "d2d4")}},
		{"illegal alternative", "e2e4", "", []engine.Line{top, scored(2, 14, 0, "a2a5"), other}},
		{"unproven mate", "e2e4", "", []engine.Line{top, unproven}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := a.strength("id", board.FEN(), "engine", []string{tc.played}, position{board: board}, 0, verifiedLines(board, tc.lines))
			if got.Label != tc.label || ok != (tc.label != "") {
				t.Fatalf("got %+v, want %q", got, tc.label)
			}
		})
	}
}

func TestOnlyLegalRecaptureDoesNotTriggerPraise(t *testing.T) {
	white := "white"
	g, err := game.ParsePGN("[FEN \"7k/8/8/8/8/8/1r6/K7 w - - 0 1\"]\n[Result \"1/2-1/2\"]\n\n1. Kxb2 1/2-1/2", &white)
	if err != nil {
		t.Fatal(err)
	}
	fixture := &testEngine{search: func(r engine.Request) []engine.Line {
		return []engine.Line{scored(1, r.Depth, 500, "a1b2")}
	}}
	got, err := New(fixture, DefaultProfile()).Analyze(t.Context(), g, nil, nil)
	if err != nil || len(got.Strengths) != 0 || len(fixture.calls) != 1 {
		t.Fatalf("expected just one scan, got %d searches and %+v, %v", len(fixture.calls), got.Strengths, err)
	}
}

func TestStrengthBudgetAndSelection(t *testing.T) {
	white := "white"
	g, err := game.ParsePGN("[Result \"1/2-1/2\"]\n\n1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O Be7 6. Re1 b5 7. Bb3 d6 8. c3 O-O 9. h3 1/2-1/2", &white)
	if err != nil {
		t.Fatal(err)
	}
	engineFixture := &testEngine{search: func(r engine.Request) []engine.Line {
		if len(r.Moves) == len(g.Moves) {
			return []engine.Line{scored(1, r.Depth, 500, "h7h6")}
		}
		move := g.Moves[len(r.Moves)].UCI
		top := scored(1, r.Depth, 500, move)
		if r.MultiPV < 2 {
			return []engine.Line{top}
		}
		return []engine.Line{top, scored(2, r.Depth, 400, "a2a3")}
	}}
	got, err := New(engineFixture, DefaultProfile()).Analyze(t.Context(), g, nil, nil)
	if err != nil || len(engineFixture.calls) != len(g.Moves)+1+6 || len(got.Strengths) != 3 {
		t.Fatalf("searches = %d, strengths = %+v, err = %v", len(engineFixture.calls), got.Strengths, err)
	}
	first, next := got.Strengths[0], got.Strengths[1]
	first.Evidence.Played.Moves = []string{"e2e4", "e7e5", "g1f3"}
	if len(distinctStrengths([]Strength{first, next})) != 1 {
		t.Fatal("repeated a decision covered in the previous continuation")
	}
}
