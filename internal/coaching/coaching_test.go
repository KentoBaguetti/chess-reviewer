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
