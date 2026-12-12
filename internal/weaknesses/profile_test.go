package weaknesses

import (
	"chesslab/internal/classification"
	"testing"
)

func TestRank(t *testing.T) {
	m := func(game string, rank int, theme string) Moment {
		return Moment{GameID: game, Rank: rank, Result: classification.Result{Themes: []string{theme}, Miss: true, Severity: "Blunder", Loss: .4}}
	}
	moments := []Moment{m("one", 1, "Fork"), m("one", 1, "fork"), m("two", 2, "Fork"), m("older", 21, "Fork"), m("three", 3, "Pin"), m("older", 21, "Skewer")}
	moments[0].Attempts = 2
	moments[0].Correct = 1
	p := Rank(moments, 21)
	if p.Games != 20 || p.Previous != 1 || len(p.Rows) != 3 || p.Rows[2].Games != 0 || p.Rows[2].Previous != 1 {
		t.Fatal(p)
	}
	r := p.Rows[0]
	if r.Theme != "Fork" || r.Previous != 1 || r.Games != 2 || r.Misses != 3 || r.Blunders != 3 || r.Correct != 1 || r.Attempts != 2 {
		t.Fatal(r)
	}
}
