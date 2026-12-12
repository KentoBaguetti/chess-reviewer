package classification

import (
	"slices"
	"strings"
	"testing"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
)

func TestClassification(t *testing.T) {
	for _, tc := range []struct {
		theme, fen, best, played string
		miss                     bool
	}{
		{"Knight fork", "r3k3/8/8/1N6/8/8/8/4K3 w - - 0 1", "b5c7 e8d7 c7a8", "e1d1", true},
		{"Knight fork", "4k3/8/8/8/1n6/8/8/R2K4 w - - 0 1", "d1c1", "d1e1 b4c2 e1d2 c2a1", false},
		{"Missed capture", "4k3/8/8/3q4/8/8/8/3RK3 w - - 0 1", "d1d5", "e1f1", true},
		{"Hanging piece", "4k3/8/8/3q4/8/8/8/3RK3 w - - 0 1", "d1a1", "e1f1 d5d1", false},
		{"Pin", "4k3/4q3/8/8/8/8/8/R6K w - - 0 1", "a1e1 e8d7 e1e7", "a1b1", true},
		{"Skewer", "4q3/4k3/8/8/8/8/8/R6K w - - 0 1", "a1e1 e7d7 e1e8", "a1b1", true},
		{"Discovered attack", "7k/8/8/q7/8/8/N7/R6K w - - 0 1", "a2c3 h8g8 a1a5", "h1g1", true},
		{"", "4k3/8/2p5/3p4/4P3/8/8/4K3 w - - 0 1", "e4d5 c6d5", "e1f1", false},
	} {
		t.Run(tc.theme, func(t *testing.T) {
			e := analysis.Evidence{FEN: tc.fen, Better: engine.Line{Moves: strings.Fields(tc.best), Score: engine.Score{WDL: &engine.WDL{Wins: 7, Losses: 3}}}, Played: engine.Line{Moves: strings.Fields(tc.played), Score: engine.Score{WDL: &engine.WDL{Wins: 4, Losses: 6}}}}
			result := Classify(e)
			if result.Miss != tc.miss || result.Severity != "Blunder" || (tc.theme != "" && !slices.Contains(result.Themes, tc.theme)) || (tc.theme == "" && len(result.Themes) > 0) {
				t.Fatalf("%+v", result)
			}
		})
	}
}
