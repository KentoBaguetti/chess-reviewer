package analysis

import (
	"context"
	"errors"
	"slices"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

var ErrDrillInconclusive = errors.New("Stockfish could not verify the continuation")

type DrillGoal struct {
	Kind  string `json:"kind"`
	Moves int    `json:"moves"`
}

func GoalFor(evidence Evidence) (DrillGoal, bool) {
	best := evidence.Better
	turns := min(3, (len(best.Moves)+1)/2)
	if turns < 2 || expected(best.Score) == nil {
		return DrillGoal{}, false
	}
	if mate := best.Score.Mate; mate != nil {
		if *mate >= 2 && *mate <= turns {
			return DrillGoal{Kind: "mate", Moves: *mate}, true
		}
		return DrillGoal{}, false
	}
	return DrillGoal{Kind: "line", Moves: turns}, true
}

type DrillTurn struct {
	Moves   []game.Move
	Verdict string
	Message string
}

// PlayTurn grades a move from the current position and returns only the moves
// made this turn. The stored game and drill history both go to the engine.
func (a *Analyzer) PlayTurn(ctx context.Context, evidence Evidence, goal DrillGoal, history []game.Move, fen, move string) (DrillTurn, error) {
	root, err := game.ParseFEN(fen)
	if err != nil {
		return DrillTurn{}, err
	}
	played, child, err := drillMove(root, move, len(history)+1)
	if err != nil {
		return DrillTurn{}, err
	}
	turn := DrillTurn{Moves: []game.Move{played}}
	remaining := goal.Moves - len(history)/2
	color := root.Side()
	outcome, terminal := child.Terminal()
	if terminal && winning(outcome, color) {
		turn.Verdict, turn.Message = Correct, "You delivered checkmate."
		return turn, nil
	}
	if goal.Kind == "mate" && (remaining <= 1 || terminal) {
		turn.Verdict, turn.Message = Incorrect, "The line ended without the required checkmate."
		return turn, nil
	}

	name, err := a.engine.Probe(ctx)
	if err != nil {
		return DrillTurn{}, err
	}
	request := engine.Request{InitialFEN: evidence.InitialFEN, Moves: slices.Clone(evidence.History),
		Depth: max(a.profile.VerifyDepth, evidence.Profile.VerifyDepth), MultiPV: 1, Interactive: true}
	for _, previous := range history {
		request.Moves = append(request.Moves, previous.UCI)
	}
	best := evidence.Better
	if len(history) != 0 || name != evidence.Engine || request.Depth != best.Depth {
		best, err = a.drillSearch(ctx, name, root, request)
		if err != nil {
			return DrillTurn{}, err
		}
	}

	candidate := best
	switch {
	case terminal:
		score, _ := terminalScore(position{board: child, outcome: outcome}, color)
		candidate = engine.Line{Depth: best.Depth, Score: score, Moves: []string{move}}
	case best.Moves[0] != move:
		restricted := request
		restricted.SearchMoves = []string{move}
		candidate, err = a.drillSearch(ctx, name, root, restricted)
		if err != nil {
			return DrillTurn{}, err
		}
		if candidate.Moves[0] != move {
			return DrillTurn{}, ErrDrillInconclusive
		}
	}

	if goal.Kind == "mate" {
		mate := candidate.Score.Mate
		if mate == nil || *mate <= 0 || *mate > remaining {
			turn.Verdict, turn.Message = Incorrect, "Stockfish did not find a mate within the remaining moves after that choice."
			return turn, nil
		}
		if len(verifiedLines(root, []engine.Line{candidate})) == 0 {
			return DrillTurn{}, ErrDrillInconclusive
		}
	} else {
		if !comparable(best, candidate) {
			return DrillTurn{}, ErrDrillInconclusive
		}
		switch gradeScores(best.Score, candidate.Score, evidence.Profile.AlternativeTolerance) {
		case Incorrect:
			turn.Verdict, turn.Message = Incorrect, "That move gave up too much compared with Stockfish’s best continuation."
			return turn, nil
		case Ungraded:
			return DrillTurn{}, ErrDrillInconclusive
		}
		if terminal || remaining == 1 {
			turn.Verdict, turn.Message = Correct, "You completed the continuation."
			return turn, nil
		}
	}

	var reply string
	if len(candidate.Moves) > 1 {
		reply = candidate.Moves[1]
	} else {
		request.Moves = append(request.Moves, move)
		line, err := a.drillSearch(ctx, name, child, request)
		if err != nil {
			return DrillTurn{}, err
		}
		reply = line.Moves[0]
	}
	response, after, err := drillMove(child, reply, len(history)+2)
	if err != nil {
		return DrillTurn{}, ErrDrillInconclusive
	}
	turn.Moves = append(turn.Moves, response)
	if outcome, terminal := after.Terminal(); terminal {
		turn.Verdict, turn.Message = Incorrect, "Stockfish’s reply ended the game before you reached the goal."
		if goal.Kind == "line" && outcome == "1/2-1/2" {
			turn.Verdict, turn.Message = Correct, "Your continuation reached a draw."
		}
	}
	return turn, nil
}

func (a *Analyzer) drillSearch(ctx context.Context, name string, root game.Position, request engine.Request) (engine.Line, error) {
	result, err := a.search(ctx, name, request)
	if err != nil {
		return engine.Line{}, err
	}
	lines := legalLines(root, result.Lines)
	if len(lines) == 0 || lines[0].Rank != 1 || expected(lines[0].Score) == nil {
		return engine.Line{}, ErrDrillInconclusive
	}
	return lines[0], nil
}

func drillMove(position game.Position, move string, ply int) (game.Move, game.Position, error) {
	san, err := position.SAN(move)
	if err != nil {
		return game.Move{}, game.Position{}, ErrIllegalMove
	}
	next, err := position.PlayUCI(move)
	return game.Move{Ply: ply, UCI: move, SAN: san, FEN: next.FEN()}, next, err
}

func winning(outcome, color string) bool {
	return (color == "white" && outcome == "1-0") || (color == "black" && outcome == "0-1")
}
