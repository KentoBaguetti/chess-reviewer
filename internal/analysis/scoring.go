package analysis

import (
	"context"
	"fmt"
	"math"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

const (
	Correct   = "correct"
	Incorrect = "incorrect"
	Ungraded  = "ungraded"
)

func (a *Analyzer) Grade(ctx context.Context, evidence Evidence, move string) (string, error) {
	root, err := game.ParseFEN(evidence.FEN)
	if err != nil {
		return "", fmt.Errorf("read practice position: %w", err)
	}
	child, err := root.PlayUCI(move)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrIllegalMove, move)
	}
	if len(evidence.Better.Moves) == 0 || expected(evidence.Better.Score) == nil {
		return Ungraded, nil
	}
	if move == evidence.Better.Moves[0] {
		return Correct, nil
	}
	if outcome, terminal := child.Terminal(); terminal {
		score, _ := terminalScore(position{board: child, outcome: outcome}, root.Side())
		return gradeScores(evidence.Better.Score, score, evidence.Profile.AlternativeTolerance), nil
	}

	known := append([]engine.Line{evidence.Played}, evidence.Alternatives...)
	for _, line := range known {
		if len(line.Moves) != 0 && line.Moves[0] == move && comparable(evidence.Better, line) {
			return gradeScores(evidence.Better.Score, line.Score, evidence.Profile.AlternativeTolerance), nil
		}
	}

	name, err := a.engine.Probe(ctx)
	if err != nil {
		return "", err
	}
	if name != evidence.Engine {
		return Ungraded, nil
	}
	result, err := a.search(ctx, name, engine.Request{
		InitialFEN: evidence.InitialFEN, Moves: evidence.History, SearchMoves: []string{move},
		Depth: evidence.Profile.VerifyDepth, Interactive: true,
	})
	if err != nil {
		return "", err
	}
	lines := verifiedLines(root, result.Lines)
	if len(lines) == 0 || lines[0].Moves[0] != move || !comparable(evidence.Better, lines[0]) {
		return Ungraded, nil
	}
	return gradeScores(evidence.Better.Score, lines[0].Score, evidence.Profile.AlternativeTolerance), nil
}

func gradeScores(best, candidate engine.Score, tolerance float64) string {
	bestExpected := expected(best)
	submitted := expected(candidate)
	if bestExpected == nil || submitted == nil {
		return Ungraded
	}
	if mateOutcome(best) > 0 {
		if mateOutcome(candidate) > 0 {
			return Correct
		}
		if *bestExpected-*submitted <= tolerance+1e-9 {
			return Ungraded
		}
		return Incorrect
	}
	if mateOutcome(best) == 0 && mateOutcome(candidate) < 0 {
		return Incorrect
	}
	if *bestExpected-*submitted <= tolerance+1e-9 {
		return Correct
	}
	return Incorrect
}

func comparable(first, second engine.Line) bool {
	return expected(first.Score) != nil && expected(second.Score) != nil &&
		(first.Score.Mate != nil || second.Score.Mate != nil || math.Abs(float64(first.Depth-second.Depth)) <= 2)
}

func expected(score engine.Score) *float64 {
	if score.Bound != "" {
		return nil
	}
	if outcome := mateOutcome(score); outcome != 0 {
		value := float64(outcome+1) / 2
		return &value
	}
	if score.WDL == nil {
		return nil
	}
	total := score.WDL.Wins + score.WDL.Draws + score.WDL.Losses
	if total <= 0 {
		return nil
	}
	value := (float64(score.WDL.Wins) + float64(score.WDL.Draws)/2) / float64(total)
	return &value
}

func mateOutcome(score engine.Score) int {
	if score.Mate == nil {
		return 0
	}
	switch {
	case *score.Mate > 0:
		return 1
	case *score.Mate < 0:
		return -1
	case score.WDL != nil && score.WDL.Wins > 0:
		return 1
	case score.WDL != nil && score.WDL.Losses > 0:
		return -1
	default:
		return 0
	}
}

func reverse(score engine.Score) engine.Score {
	if score.Centipawns != nil {
		value := -*score.Centipawns
		score.Centipawns = &value
	}
	if score.Mate != nil {
		value := -*score.Mate
		score.Mate = &value
	}
	switch score.Bound {
	case engine.LowerBound:
		score.Bound = engine.UpperBound
	case engine.UpperBound:
		score.Bound = engine.LowerBound
	}
	if score.WDL != nil {
		score.WDL = &engine.WDL{Wins: score.WDL.Losses, Draws: score.WDL.Draws, Losses: score.WDL.Wins}
	}
	return score
}

func terminalScore(p position, perspective string) (engine.Score, bool) {
	zero := 0
	switch p.outcome {
	case "1-0":
		score := engine.Score{Mate: &zero, WDL: &engine.WDL{Wins: 1000}}
		if perspective == "black" {
			score = reverse(score)
		}
		return score, true
	case "0-1":
		score := engine.Score{Mate: &zero, WDL: &engine.WDL{Wins: 1000}}
		if perspective == "white" {
			score = reverse(score)
		}
		return score, true
	case "1/2-1/2":
		return engine.Score{Centipawns: &zero, WDL: &engine.WDL{Draws: 1000}}, true
	default:
		return engine.Score{}, false
	}
}

func lossBetween(best, played engine.Score) (float64, bool) {
	primary, original := expected(best), expected(played)
	if primary == nil || original == nil {
		return 0, false
	}
	loss := max(0, *primary-*original)
	return loss, mateOutcome(best) > mateOutcome(played)
}

// ExpectedLoss returns the player's drop in expected score, with draws worth half.
func (e Evidence) ExpectedLoss() float64 {
	loss, _ := lossBetween(e.Better.Score, e.Played.Score)
	return loss
}
