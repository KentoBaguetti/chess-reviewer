package analysis

import (
	"testing"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

func TestAccuracyUsesEveryEligibleDecisionForThePlayer(t *testing.T) {
	g, err := game.ParsePGN("[Result \"1/2-1/2\"]\n\n1. e4 e5 2. Nf3 Nc6 1/2-1/2", nil)
	if err != nil {
		t.Fatal(err)
	}
	positions, _, err := replay(g)
	if err != nil {
		t.Fatal(err)
	}
	// White loses 3 and 4 percentage points. Both Black moves are within tolerance.
	var scores []engine.Score
	for _, wins := range []int{530, 500, 520, 520, 490} {
		scores = append(scores, scored(1, 10, wins).Score)
	}
	for player, want := range map[string]Accuracy{"white": {1, 2}, "black": {2, 2}, "": {}} {
		if got := measureAccuracy(positions, scores, player, DefaultProfile()); got != want {
			t.Errorf("%q got %+v, want %+v", player, got, want)
		}
	}
	scores[1].Bound = engine.UpperBound
	scores[3] = engine.Score{}
	if got := measureAccuracy(positions, scores, "black", DefaultProfile()); got.Total != 0 {
		t.Errorf("included unavailable scores: %+v", got)
	}
}

func TestAccuracyForcedRepliesAndMateTransitions(t *testing.T) {
	start, err := game.ParseFEN(game.StartFEN)
	if err != nil {
		t.Fatal(err)
	}
	forced, err := game.ParseFEN("7k/8/8/8/8/8/1r6/K7 w - - 0 1")
	if err != nil || len(forced.LegalMoves()) != 1 {
		t.Fatalf("expected only Kxb2: %v %v", forced.LegalMoves(), err)
	}
	one, zero := 1, 0
	win, loss := scored(1, 10, 1000).Score, scored(1, 10, 0).Score
	mate := engine.Score{Mate: &one}
	mated := engine.Score{Mate: &zero, WDL: &engine.WDL{Losses: 1000}}
	for _, tc := range []struct {
		name          string
		board         game.Position
		before, after engine.Score
		want          Accuracy
	}{
		{"sole reply", forced, win, loss, Accuracy{}},
		{"missed mate", start, mate, loss, Accuracy{0, 1}},
		{"allowed mate", start, loss, mate, Accuracy{0, 1}},
		{"delivered mate", start, mate, mated, Accuracy{1, 1}},
	} {
		got := measureAccuracy([]position{{board: tc.board}, {}}, []engine.Score{tc.before, tc.after}, "white", DefaultProfile())
		if got != tc.want {
			t.Errorf("%s got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
