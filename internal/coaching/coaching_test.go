package coaching

import (
	"slices"
	"strings"
	"testing"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
)

func TestFeedbackUsesVerifiedReplyWhenOpponentPlayedADifferentMove(t *testing.T) {
	mate := 1
	evidence := analysis.Evidence{
		FEN:      "6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1",
		GameLine: []string{"e1d1", "h7h6"},
		Played:   engine.Line{Moves: []string{"e1d1", "g7g6"}},
		Better:   engine.Line{Moves: []string{"e1e8"}, Score: engine.Score{Mate: &mate}},
	}
	result := Explain(evidence)
	if result.ReplySource != "engine" || !slices.Equal(result.PlayedLine, []string{"e1d1", "g7g6"}) ||
		!slices.Equal(result.BetterLine, []string{"e1e8"}) || !slices.Equal(result.PlayedSAN, []string{"Rd1", "g6"}) ||
		!slices.Equal(result.BetterSAN, []string{"Re8#"}) || !strings.Contains(result.Explanation, "checkmate") {
		t.Fatalf("unexpected feedback: %+v", result)
	}
	evidence.GameLine = []string{"e1d1", "g7g6"}
	if result := Explain(evidence); result.ReplySource != "game" {
		t.Fatalf("unexpected source: %+v", result)
	}
}

func TestTacticalLessons(t *testing.T) {
	for _, tc := range []struct{ fen, played, better, want string }{
		{"4k3/8/8/3q4/8/8/8/3RK3 w - - 0 1", "e1f1 d5d1", "d1a1", "takes your rook"},
		{"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 2", "e1f1", "e5d6", "pawn on d5 en passant"},
		{"4k3/P7/8/8/8/8/8/4K3 w - - 0 1", "e1f1", "a7a8n", "a8=N promotes"},
		{"4k3/8/2p5/3r4/4P3/8/8/3QK3 w - - 0 1", "d1d5 c6d5", "e4d5 c6d5", "cxd5 recaptures on d5"},
		{"3rk3/8/8/8/3Q4/8/8/4K3 b - - 0 1", "e8f8", "d8d4", "queen on d4"},
		{"4k3/2p5/8/3pP3/8/8/8/4K3 w - d6 0 2", "e1f1", "e5d6 c7d6", "higher expected score"},
	} {
		f := Explain(analysis.Evidence{FEN: tc.fen, Played: engine.Line{Moves: strings.Fields(tc.played)}, Better: engine.Line{Moves: strings.Fields(tc.better)}})
		if !strings.Contains(f.Explanation, tc.want) || !strings.Contains(f.Explanation, f.BetterSAN[0]) || !strings.Contains(f.Explanation, f.PlayedSAN[0]) {
			t.Errorf("%s: got %q, want %q and both moves", tc.fen, f.Explanation, tc.want)
		}
	}
}
