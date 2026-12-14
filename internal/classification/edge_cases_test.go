package classification

import (
	"math"
	"slices"
	"strings"
	"testing"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
	"chesslab/internal/game"
)

// Scores are synthetic so tests can isolate classification from engine search.
func score(wins, draws int) engine.Score {
	return engine.Score{WDL: &engine.WDL{Wins: wins, Draws: draws, Losses: 1000 - wins - draws}}
}

func mate(n int) engine.Score { return engine.Score{Mate: &n} }

func evidence(fen, best, played string) analysis.Evidence {
	return analysis.Evidence{
		FEN:    fen,
		Better: engine.Line{Moves: strings.Fields(best), Score: score(800, 0)},
		Played: engine.Line{Moves: strings.Fields(played), Score: score(400, 0)},
	}
}

// Theme order is immaterial, but unexpected or duplicate tags affect practice.
func checkResult(t *testing.T, e analysis.Evidence, severity string, loss float64, miss bool, themes ...string) {
	t.Helper()
	got := Classify(e)
	actual := slices.Clone(got.Themes)
	slices.Sort(actual)
	slices.Sort(themes)
	if got.Severity != severity || math.Abs(got.Loss-loss) > 1e-9 || got.Miss != miss || !slices.Equal(actual, themes) {
		t.Fatalf("got %+v, want %s loss %g miss %t themes %v", got, severity, loss, miss, themes)
	}
}

const quiet = "4k3/8/8/8/8/8/4P3/4K3 w - - 0 1"

func TestSeverity(t *testing.T) {
	for _, tc := range []struct {
		name         string
		best, played engine.Score
		severity     string
		loss         float64
	}{
		{"below mistake", score(700, 0), score(551, 0), "Inaccuracy", .149},
		{"mistake with draws", score(500, 400), score(450, 200), "Mistake", .15},
		{"below blunder", score(700, 0), score(401, 0), "Mistake", .299},
		{"blunder", score(700, 0), score(400, 0), "Blunder", .30},
		{"negative loss clamped", score(400, 0), score(500, 0), "Inaccuracy", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := evidence(quiet, "e2e4", "e2e3")
			e.Better.Score, e.Played.Score = tc.best, tc.played
			checkResult(t, e, tc.severity, tc.loss, false)
		})
	}
}

func TestMateClassification(t *testing.T) {
	const attack = "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1"
	const defense = "r5k1/8/8/8/8/8/1P3PPP/6K1 w - - 0 1"
	t.Run("missed back rank mate despite winning evaluation", func(t *testing.T) {
		e := evidence(attack, "a1a8", "a1a7")
		e.Better.Score, e.Played.Score = mate(1), score(950, 0)
		checkResult(t, e, "Inaccuracy", .05, true, "Missed mating chances", "Back-rank mate")
	})
	t.Run("allowing mate overrides small loss", func(t *testing.T) {
		e := evidence(defense, "h2h3", "b2b3 a8a1")
		e.Better.Score, e.Played.Score = score(50, 0), mate(-1)
		checkResult(t, e, "Blunder", .05, false, "Avoiding forced mate", "Back-rank mate")
	})
	t.Run("check with an escape square is not back rank mate", func(t *testing.T) {
		// A longer mate score alone cannot establish the pattern in a short line.
		e := evidence(defense, "h2h3", "f2f3 a8a1")
		e.Better.Score, e.Played.Score = score(50, 0), mate(-4)
		checkResult(t, e, "Blunder", .05, false, "Avoiding forced mate")
	})
	t.Run("queen mate off back rank", func(t *testing.T) {
		e := evidence("7k/8/5KQ1/8/8/8/8/8 w - - 0 1", "g6g7", "g6f5")
		e.Better.Score = mate(1)
		checkResult(t, e, "Blunder", .6, true, "Missed mating chances")
	})
	t.Run("queen lands on back rank but mates diagonally", func(t *testing.T) {
		e := evidence("4Q3/5K1k/8/6B1/8/8/8/8 w - - 0 1", "e8g8", "e8e5")
		e.Better.Score = mate(1)
		checkResult(t, e, "Blunder", .6, true, "Missed mating chances")
	})
	for _, sign := range []int{1, -1} {
		e := evidence(quiet, "e2e4", "e2e3")
		e.Better.Score, e.Played.Score = mate(2*sign), mate(3*sign)
		checkResult(t, e, "Inaccuracy", 0, false)
	}
}

func TestTacticalLabels(t *testing.T) {
	for _, tc := range []struct {
		name, fen, best, played string
		miss                    bool
		theme                   string
	}{
		{"pawn fork", "8/8/2r1k3/8/3P4/8/8/4K3 w - - 0 1", "d4d5 e6f6 d5c6", "e1f1", true, "Pawn fork"},
		{"queen fork", "4k3/8/8/r7/8/8/1Q6/6K1 w - - 0 1", "b2b5 e8f7 b5a5", "g1f1", true, "Queen fork"},
		{"rook double attack", "r3k3/8/8/8/8/8/8/1R4K1 w - - 0 1", "b1b8 e8d7 b8a8", "g1f1", true, "Double attack"},
		{"bad exchange", "4k3/8/2p5/3r4/8/8/8/3QK3 w - - 0 1", "e1f1", "d1d5 c6d5", false, "Unfavorable exchange"},
		{"recapture available", "4k3/8/2p5/3Q4/4P3/8/8/4K3 w - - 0 1", "d5d4", "e1f1 c6d5 e4d5", false, "Material loss"},
		{"black wins queen", "3rk3/8/8/8/3Q4/8/8/4K3 b - - 0 1", "d8d4", "e8f8", true, "Missed capture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkResult(t, evidence(tc.fen, tc.best, tc.played), "Blunder", .4, tc.miss, tc.theme)
		})
	}
}

func TestIncompleteEvidence(t *testing.T) {
	const fen = "4k3/8/8/3q4/8/8/8/3RK3 w - - 0 1"
	for name, e := range map[string]analysis.Evidence{
		"bad FEN":        evidence("invalid", "d1d5", "e1f1"),
		"empty":          evidence(fen, "d1d5", ""),
		"same choice":    evidence(fen, "d1d5", "d1d5"),
		"illegal reply":  evidence(fen, "d1d5 e8e6", "e1f1"),
		"illegal played": evidence(fen, "d1d5", "e1e3"),
	} {
		t.Run(name, func(t *testing.T) { checkResult(t, e, "Blunder", .4, false) })
	}
}

func TestCaptureAndPromotion(t *testing.T) {
	for _, tc := range []struct {
		name, fen, best, played string
		gain                    int
		miss                    bool
		themes                  []string
	}{
		{"en passant", "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 2", "e5d6", "e1f1", 1, true, []string{"Missed capture"}},
		{"black en passant", "4k3/8/8/8/3Pp3/8/8/4K3 b - d3 0 2", "e4d3", "e8f8", 1, true, []string{"Missed capture"}},
		{"en passant recaptured", "4k3/2p5/8/3pP3/8/8/8/4K3 w - d6 0 2", "e5d6 c7d6", "e1f1", 0, false, nil},
		{"allows en passant", "4k3/8/8/8/3p4/8/4P3/4K3 w - - 0 1", "e1f1", "e2e4 d4e3", 0, false, []string{"Hanging piece"}},
		{"same pawn taken normally", "4k3/8/2p5/3pP3/8/8/8/3QK3 w - d6 0 2", "e5d6", "d1d5 c6d5", 1, false, []string{"Unfavorable exchange"}},
		{"quiet promotion", "4k3/P7/8/8/8/8/8/4K3 w - - 0 1", "a7a8q", "e1f1", 8, true, []string{"Missed promotion"}},
		{"black promotion", "4k3/8/8/8/8/8/p7/4K3 b - - 0 1", "a2a1q", "e8f8", 8, true, []string{"Missed promotion"}},
		{"underpromotion", "4k3/P7/8/8/8/8/8/4K3 w - - 0 1", "a7a8n", "e1f1", 2, true, []string{"Missed promotion"}},
		{"capture promotion", "1r2k3/P7/8/8/8/8/8/4K3 w - - 0 1", "a7b8q", "e1f1", 13, true, []string{"Missed capture", "Missed promotion"}},
		{"promotion recaptured", "1r2k3/P7/8/8/8/8/8/4K3 w - - 0 1", "a7a8q b8a8", "e1f1", -1, false, nil},
		{"capture survives but promotion does not", "1rk5/P7/8/8/8/8/8/4K3 w - - 0 1", "a7b8q c8b8", "e1f1", 4, true, []string{"Missed capture"}},
		{"same pawn promoted differently", "4k3/P7/8/8/8/8/8/4K3 w - - 0 1", "a7a8q", "a7a8n", 8, false, nil},
		{"same rook captured with wrong attacker", "4k3/8/2p5/3r4/4P3/8/8/3QK3 w - - 0 1", "e4d5 c6d5", "d1d5 c6d5", 4, false, []string{"Unfavorable exchange"}},
		{"different rooks captured", "4k3/8/2p5/3r4/8/8/4K3/r2Q4 w - - 0 1", "d1a1", "d1d5 c6d5", 5, true, []string{"Missed capture", "Unfavorable exchange"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := evidence(tc.fen, tc.best, tc.played)
			root, err := game.ParseFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := trace(root, e.Played.Moves); !ok {
				t.Fatalf("illegal played line %q", tc.played)
			}
			line, ok := trace(root, e.Better.Moves)
			if !ok || line.gain != tc.gain {
				t.Fatalf("valid %t gain %d, want %d", ok, line.gain, tc.gain)
			}
			checkResult(t, e, "Blunder", .4, tc.miss, tc.themes...)
		})
	}
}

func TestNoPatternWithoutReply(t *testing.T) {
	var result Result
	if result.patterns(line{moves: []string{"e2e4"}}, 1) || len(result.Themes) != 0 {
		t.Fatalf("inferred a tactic without an opponent reply: %+v", result)
	}
}
