package analysis

import (
	"context"
	"errors"
	"slices"
	"testing"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

type continuationEngine struct{}

func (continuationEngine) Probe(context.Context) (string, error) { return "Continuation", nil }

func (continuationEngine) Search(_ context.Context, request engine.Request) (engine.Result, error) {
	if !slices.Equal(request.Moves, []string{"e2e4", "e7e5"}) || !request.Interactive {
		return engine.Result{}, errors.New("expected search from the current position")
	}
	return engine.Result{Name: "Continuation",
		Lines: []engine.Line{{Rank: 1, Depth: request.Depth, Moves: []string{"g1f3", "b8c6"},
			Score: engine.Score{WDL: &engine.WDL{Wins: 350, Draws: 400, Losses: 250}}}}}, nil
}

func TestStrongMoveDrillGradesAtTheCurrentPosition(t *testing.T) {
	profile := DefaultProfile()
	evidence := Evidence{
		InitialFEN: game.StartFEN, FEN: game.StartFEN, Side: "white", Engine: "Continuation", Profile: profile,
		Better: engine.Line{Depth: profile.VerifyDepth, Moves: []string{"e2e4", "e7e5", "g1f3"},
			Score: engine.Score{WDL: &engine.WDL{Wins: 350, Draws: 400, Losses: 250}}},
	}
	goal, ok := GoalFor(evidence)
	if !ok || goal != (DrillGoal{Kind: "line", Moves: 2}) {
		t.Fatalf("unexpected goal: %+v", goal)
	}
	analyzer := New(continuationEngine{}, profile)
	first, err := analyzer.PlayTurn(context.Background(), evidence, goal, nil, evidence.FEN, "e2e4")
	if err != nil || len(first.Moves) != 2 || first.Moves[1].UCI != "e7e5" || first.Verdict != "" {
		t.Fatalf("expected an opponent reply: %+v, %v", first, err)
	}
	last, err := analyzer.PlayTurn(context.Background(), evidence, goal, first.Moves, first.Moves[1].FEN, "g1f3")
	if err != nil || last.Verdict != Correct || len(last.Moves) != 1 || last.Moves[0].SAN != "Nf3" {
		t.Fatalf("expected completion at the goal: %+v, %v", last, err)
	}
}
