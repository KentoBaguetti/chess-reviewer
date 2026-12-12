package analysis

import (
	"context"
	"errors"

	"chesslab/internal/game"
)

// EvaluateOpening compares the suggested move and the engine's best line
// at the same root, so both scores are from the mover's perspective.
func EvaluateOpening(ctx context.Context, evaluator Engine, board game.Position, move string) (game.Move, float64, error) {
	played, next, err := board.PlayMove(move, 1)
	if err != nil {
		return game.Move{}, 0, ErrIllegalMove
	}
	name, err := evaluator.Probe(ctx)
	if err != nil {
		return game.Move{}, 0, err
	}
	outcome, _ := next.Terminal()
	analyzer := New(evaluator, Profile{VerifyDepth: 12, MultiPV: 1})
	checkpoint, err := analyzer.verify(ctx, board.FEN(), nil, move, position{board: board}, position{board: next, outcome: outcome}, name, true)
	if err != nil {
		return game.Move{}, 0, err
	}
	if len(checkpoint.Better) == 0 || checkpoint.Played == nil || !comparable(checkpoint.Better[0], *checkpoint.Played) {
		return game.Move{}, 0, errors.New("missing comparable opening evaluations")
	}
	loss, _ := lossBetween(checkpoint.Better[0].Score, checkpoint.Played.Score)
	return played, loss, nil
}
