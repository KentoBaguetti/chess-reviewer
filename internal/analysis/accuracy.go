package analysis

import "chesslab/internal/engine"

// Accuracy summarizes the scan, independently of which plies are selected
// for deeper review. Total == 0 means there is no estimate for this player.
type Accuracy struct {
	Within int `json:"within"`
	Total  int `json:"total"`
}

func measureAccuracy(positions []position, scores []engine.Score, player string, profile Profile) Accuracy {
	var a Accuracy
	for ply, root := range positions[:len(positions)-1] {
		if root.board.Side() != player || len(root.board.LegalMoves()) < 2 {
			continue
		}
		// Scan scores belong to the side to move. Compare both from the
		// player's perspective, including when Black starts a custom FEN.
		best, played := scores[ply], reverse(scores[ply+1])
		if expected(best) == nil || expected(played) == nil {
			continue
		}
		a.Total++
		// Missing a forced mate or allowing one is always outside tolerance,
		// even if the rounded win/draw/loss estimates appear equal.
		if loss, missedMate := lossBetween(best, played); !missedMate && loss <= profile.AlternativeTolerance+1e-9 {
			a.Within++
		}
	}
	return a
}
