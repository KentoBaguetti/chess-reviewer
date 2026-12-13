package analysis

import (
	"context"
	"fmt"
	"slices"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

const (
	strengthBudget = 6
	maxStrengths   = 3
)

type Strength struct {
	Evidence    Evidence    `json:"evidence"`
	Contrast    engine.Line `json:"contrast"`
	Label       string      `json:"label"`
	Explanation string      `json:"explanation"`
}

// A defense can hold a level position without a visible gain on the graph.
// Sample across the game, preferring matches to the scan's first choice.
// The deeper comparison below, never the scan, decides whether to praise it.
func strengthCandidates(positions []position, moves []string, scores []engine.Score, best []string, player string, profile Profile) []int {
	if profile.MultiPV < 2 {
		return nil
	}
	var choices []int
	seen := map[string]bool{}
	for ply, move := range moves {
		root := positions[ply].board
		if root.Side() != player || expected(scores[ply]) == nil || expected(scores[ply+1]) == nil {
			continue
		}
		loss, mate := lossBetween(scores[ply], reverse(scores[ply+1]))
		if mate || loss >= profile.LossThreshold/2 || loss > profile.AlternativeTolerance+1e-9 {
			continue
		}
		// Avoid spending the search budget on an automatic recapture.
		if ply > 0 && moves[ply-1][2:4] == move[2:4] && positions[ply-1].board.PieceAt(move[2:4]) != 0 {
			continue
		}
		key := root.RepetitionKey()
		if seen[key] || len(root.LegalMoves()) < 2 {
			continue
		}
		seen[key] = true
		choices = append(choices, ply)
	}
	if len(choices) <= strengthBudget {
		return choices
	}
	selected := make([]int, strengthBudget)
	for i := range selected {
		group := choices[i*len(choices)/strengthBudget : (i+1)*len(choices)/strengthBudget]
		selected[i] = group[len(group)/2]
		for _, ply := range group {
			if best[ply] == moves[ply] {
				selected[i] = ply
				break
			}
		}
	}
	return selected
}

// Compare choices at one root in a single search. A move outside the returned
// rankings does not qualify, so this needs no extra restricted searches.
func (a *Analyzer) compareChoices(ctx context.Context, initialFEN string, history []string, root position, name string) (Checkpoint, error) {
	result, err := a.search(ctx, name, engine.Request{
		InitialFEN: initialFEN, Moves: history, Depth: a.profile.VerifyDepth, MultiPV: a.profile.MultiPV,
	})
	if err != nil {
		return Checkpoint{}, err
	}
	return Checkpoint{Better: verifiedLines(root.board, result.Lines)}, nil
}

func (a *Analyzer) strength(id, initialFEN, name string, moves []string, root position, ply int, lines []engine.Line) (Strength, bool) {
	if len(lines) < 2 {
		return Strength{}, false
	}
	top := lines[0]
	var played engine.Line
	for i, line := range lines {
		// A missing rank (e.g. an illegal or truncated mating line) makes
		// comparisons to later choices unreliable.
		if line.Rank != i+1 || !comparable(top, line) || len(line.Moves) == 0 {
			lines = lines[:i]
			break
		}
		if line.Moves[0] == moves[ply] {
			played = line
		}
	}
	if played.Rank == 0 || mateOutcome(played.Score) < 0 ||
		gradeScores(top.Score, played.Score, a.profile.AlternativeTolerance) != Correct {
		return Strength{}, false
	}

	// Even excellent moves need a concrete worse alternative to illustrate.
	for _, other := range lines[played.Rank:] {
		if other.Moves[0] == moves[ply] || !comparable(played, other) {
			continue
		}
		gap, _ := lossBetween(played.Score, other.Score)
		avoidsMate := mateOutcome(other.Score) < 0
		// A forced win can saturate both WDL estimates. Finding checkmate
		// still teaches something if the other line doesn't demonstrate it.
		findsMate := mateOutcome(played.Score) > 0 && mateOutcome(other.Score) == 0
		if gap < .05-1e-9 && !avoidsMate && !findsMate {
			continue
		}
		label := "Excellent"
		if played.Rank == 1 {
			label = "Best"
			if other.Rank == 2 && (gap >= .15-1e-9 || avoidsMate) {
				label = "Great"
			}
		}
		return Strength{
			Evidence: a.evidence(id, initialFEN, name, moves, root, ply, played, lines),
			Contrast: other, Label: label, Explanation: explainStrength(root.board, played, other),
		}, true
	}
	return Strength{}, false
}

func explainStrength(board game.Position, played, other engine.Line) string {
	// Both lines have already passed legal replay and mate validation.
	move, _ := board.SAN(played.Moves[0])
	alternative, _ := board.SAN(other.Moves[0])
	switch {
	case mateOutcome(other.Score) < 0:
		return fmt.Sprintf("You avoided a mating line with %s. After %s your opponent can force checkmate.", move, alternative)
	case mateOutcome(played.Score) > 0:
		return fmt.Sprintf("You found a mating line with %s. Compare how your opponent can respond to %s.", move, alternative)
	case *expected(played.Score) >= .47 && *expected(played.Score) <= .53 && *expected(other.Score) < .45:
		return fmt.Sprintf("%s kept the position roughly level. After %s the engine favors your opponent.", move, alternative)
	default:
		return fmt.Sprintf("Stockfish estimates %.0f%% expected score after %s and %.0f%% after %s. Compare your opponent’s replies.", *expected(played.Score)*100, move, *expected(other.Score)*100, alternative)
	}
}

func distinctStrengths(choices []Strength) []Strength {
	slices.SortStableFunc(choices, func(first, second Strength) int {
		firstGap, _ := lossBetween(first.Evidence.Played.Score, first.Contrast.Score)
		secondGap, _ := lossBetween(second.Evidence.Played.Score, second.Contrast.Score)
		return comparePriority(first.Label == "Great", firstGap, second.Label == "Great", secondGap)
	})
	selected := make([]Strength, 0, maxStrengths)
	for _, choice := range choices {
		if slices.ContainsFunc(selected, func(other Strength) bool {
			first, last := choice.Evidence, other.Evidence
			if first.Ply > last.Ply {
				first, last = last, first
			}
			offset := last.Ply - first.Ply
			line := first.Played.Moves
			return len(line) > offset && line[offset] == last.Played.Moves[0] && slices.Equal(line[:offset], last.History[first.Ply:])
		}) {
			continue
		}
		selected = append(selected, choice)
		if len(selected) == maxStrengths {
			break
		}
	}
	slices.SortFunc(selected, func(first, second Strength) int { return first.Evidence.Ply - second.Evidence.Ply })
	return selected
}
