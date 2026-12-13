package analysis

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

type savedPositions map[Key]Checkpoint

func (saved savedPositions) Load(_ context.Context, key Key) (Checkpoint, bool, error) {
	value, found := saved[key]
	return value, found, nil
}

func (saved savedPositions) Save(_ context.Context, key Key, value Checkpoint) error {
	saved[key] = value
	return nil
}

type testEngine struct {
	search func(engine.Request) []engine.Line
	calls  []engine.Request
}

func (*testEngine) Probe(context.Context) (string, error) { return "fixture engine", nil }

func (fixture *testEngine) Search(_ context.Context, request engine.Request) (engine.Result, error) {
	fixture.calls = append(fixture.calls, request)
	return engine.Result{Name: "fixture engine", Lines: fixture.search(request)}, nil
}

func TestAnalysisGradesAlternativesReusesCheckpointsAndScopesPerspective(t *testing.T) {
	ctx := context.Background()
	fixture := &testEngine{search: func(request engine.Request) []engine.Line {
		depth := request.Depth
		if len(request.SearchMoves) != 0 {
			move := request.SearchMoves[0]
			switch move {
			case "a2a3":
				return []engine.Line{scored(1, depth, 350, move, "e7e5")}
			case "c2c4":
				return []engine.Line{scored(1, depth, 675, move, "e7e5")}
			case "b2b3":
				line := scored(1, depth, 675, move, "e7e5")
				line.Score.Bound = engine.LowerBound
				return []engine.Line{line}
			}
		}
		switch len(request.Moves) {
		case 1:
			return []engine.Line{scored(1, depth, 650, "e7e5")}
		case 2:
			return []engine.Line{scored(1, depth, 400, "e2e4")}
		}
		return []engine.Line{scored(1, depth, 700, "e2e4", "e7e5"), scored(2, depth, 695, "d2d4", "d7d5")}
	}}
	white := "white"
	record, err := game.ParsePGN("[Result \"1/2-1/2\"]\n\n1. a3 a6 1/2-1/2", &white)
	if err != nil {
		t.Fatal(err)
	}
	record.ID = "game"
	profile := DefaultProfile()
	a := New(fixture, profile)
	store := make(savedPositions)
	result, err := a.Analyze(ctx, record, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Perspective != "white" || len(result.Points) != 3 ||
		result.Points[1].ExpectedScore == nil || *result.Points[1].ExpectedScore != 0.35 {
		t.Fatalf("unexpected graph: %+v", result.Points)
	}
	if len(result.Moments) != 1 || result.Moments[0].Ply != 0 || result.Moments[0].Evidence.Perspective != "mover" {
		t.Fatalf("unexpected moments: %+v", result.Moments)
	}
	evidence := result.Moments[0].Evidence
	for _, test := range []struct{ move, verdict string }{
		{"e2e4", Correct}, {"d2d4", Correct}, {"c2c4", Correct}, {"a2a3", Incorrect}, {"b2b3", Ungraded},
	} {
		verdict, err := a.Grade(ctx, evidence, test.move)
		if err != nil || verdict != test.verdict {
			t.Errorf("grade %s = %s, %v; want %s", test.move, verdict, err, test.verdict)
		}
	}
	if _, err := a.Grade(ctx, evidence, "e2e5"); !errors.Is(err, ErrIllegalMove) {
		t.Errorf("illegal grade error = %v", err)
	}
	calls := len(fixture.calls)
	if _, err := a.Analyze(ctx, record, store, nil); err != nil {
		t.Fatal(err)
	}
	if len(fixture.calls) != calls {
		t.Fatalf("repeat issued %d additional searches", len(fixture.calls)-calls)
	}
	if !fixture.calls[calls-1].Interactive {
		t.Fatal("unseen move search did not request interactive priority")
	}
}

func TestMateEvidenceFromWhiteAndBlack(t *testing.T) {
	tests := []struct {
		side, fen, pgnMoves, best, played, reply string
		score                                    float64
	}{
		{"white", "6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1", "1. Rd1 g6", "e1e8", "e1d1", "g7g6", 1},
		{"black", "4r1k1/5ppp/8/8/8/8/5PPP/6K1 b - - 0 1", "1... Rd8 2. g3", "e8e1", "e8d8", "g2g3", 0},
	}
	for _, tt := range tests {
		t.Run(tt.side, func(t *testing.T) {
			record, err := game.ParsePGN(fmt.Sprintf("[FEN %q]\n[Result \"1/2-1/2\"]\n\n%s 1/2-1/2", tt.fen, tt.pgnMoves), &tt.side)
			if err != nil {
				t.Fatal(err)
			}
			fixture := &testEngine{search: func(request engine.Request) []engine.Line {
				depth := request.Depth
				if len(request.SearchMoves) > 0 {
					return []engine.Line{scored(1, depth, 500, tt.played, tt.reply)}
				}
				switch len(request.Moves) {
				case 0:
					mate := 1
					return []engine.Line{{Rank: 1, Depth: depth, Moves: []string{tt.best}, Score: engine.Score{Mate: &mate}}}
				case 1:
					return []engine.Line{scored(1, depth, 500, tt.reply)}
				default:
					return []engine.Line{scored(1, depth, 500, tt.played[2:]+tt.played[:2])}
				}
			}}
			a := New(fixture, DefaultProfile())
			result, err := a.Analyze(context.Background(), record, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if result.Points[0].ExpectedScore == nil || *result.Points[0].ExpectedScore != tt.score ||
				len(result.Moments) != 1 || result.Moments[0].Evidence.Side != tt.side {
				t.Fatalf("mate result: %+v", result)
			}
		})
	}
}

func TestTerminalCheckmateIsScoredWithoutAnEngineSearch(t *testing.T) {
	const fen = "6k1/5ppp/8/8/8/8/5PPP/4R1K1 w - - 0 1"
	white := "white"
	record, err := game.ParsePGN(fmt.Sprintf("[FEN %q]\n[Result \"1-0\"]\n\n1. Re8# 1-0", fen), &white)
	if err != nil {
		t.Fatal(err)
	}
	fixture := &testEngine{search: func(request engine.Request) []engine.Line {
		mate := 1
		lines := []engine.Line{{Rank: 1, Depth: request.Depth, Moves: []string{"e1e8"}, Score: engine.Score{Mate: &mate}}}
		if request.MultiPV > 1 {
			lines = append(lines, scored(2, request.Depth, 1000, "g1f1"))
		}
		return lines
	}}
	result, err := New(fixture, DefaultProfile()).Analyze(context.Background(), record, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// The scan and comparison of alternatives both start before Re8#.
	if len(fixture.calls) != 2 || len(fixture.calls[0].Moves) != 0 || len(fixture.calls[1].Moves) != 0 || len(result.Moments) != 0 {
		t.Fatalf("terminal verification calls = %d, moments = %+v", len(fixture.calls), result.Moments)
	}
	if len(result.Strengths) != 1 || result.Strengths[0].Label != "Best" {
		t.Fatalf("missed mate against an equally winning estimate: %+v", result.Strengths)
	}
	point := result.Points[1]
	if point.Mate == nil || *point.Mate != 0 || point.ExpectedScore == nil || *point.ExpectedScore != 1 {
		t.Fatalf("terminal graph point = %+v", point)
	}
}

func scored(rank, depth, wins int, moves ...string) engine.Line {
	return engine.Line{
		Rank: rank, Depth: depth, Moves: moves,
		Score: engine.Score{WDL: &engine.WDL{Wins: wins, Losses: 1000 - wins}},
	}
}
