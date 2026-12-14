package analysis

import (
	"context"
	"errors"

	"chesslab/internal/game"
)

// MoveEvaluation compares both lines from the mover's perspective.
// Reply is the verified continuation of the submitted move.
type MoveEvaluation struct {
	FEN       string  `json:"fen"`
	SAN       string  `json:"san"`
	Score     float64 `json:"score"`
	Best      string  `json:"best"`
	BestSAN   string  `json:"bestSAN"`
	BestScore float64 `json:"bestScore"`
	Reply     string  `json:"reply,omitempty"`
	ReplySAN  string  `json:"replySAN,omitempty"`
	Outcome   string  `json:"outcome,omitempty"`
}

// EvaluateMove searches a single position without grading or recording an attempt.
func EvaluateMove(ctx context.Context, evaluator Engine, board game.Position, move string) (MoveEvaluation, error) {
	played, next, err := board.PlayMove(move, 1)
	if err != nil {
		return MoveEvaluation{}, ErrIllegalMove
	}
	name, err := evaluator.Probe(ctx)
	if err != nil {
		return MoveEvaluation{}, err
	}
	outcome, terminal := next.Terminal()
	analyzer := New(evaluator, Profile{VerifyDepth: 12, MultiPV: 1})
	checkpoint, err := analyzer.verify(ctx, board.FEN(), nil, move, position{board: board}, position{board: next, outcome: outcome}, name, true)
	if err != nil {
		return MoveEvaluation{}, err
	}
	if len(checkpoint.Better) == 0 || checkpoint.Played == nil || !comparable(checkpoint.Better[0], *checkpoint.Played) {
		return MoveEvaluation{}, errors.New("missing comparable move evaluations")
	}
	best := checkpoint.Better[0]
	result := MoveEvaluation{
		FEN: played.FEN, SAN: played.SAN, Score: *expected(checkpoint.Played.Score),
		Best: best.Moves[0], BestScore: *expected(best.Score),
	}
	// verify has already replayed each line from this root.
	result.BestSAN, _ = board.SAN(result.Best)
	if terminal {
		result.Outcome = outcome
	} else if len(checkpoint.Played.Moves) > 1 {
		result.Reply = checkpoint.Played.Moves[1]
		result.ReplySAN, _ = next.SAN(result.Reply)
	}
	return result, nil
}
