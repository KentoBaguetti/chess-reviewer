package planner

import (
	"chesslab/internal/weaknesses"
	"testing"
)

func TestDaily(t *testing.T) {
	var moments []weaknesses.Moment
	for i, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		m := weaknesses.Moment{ID: id, Position: id, GameID: id, Rank: i + 1}
		if i < 7 {
			m.Result.Themes = []string{"Fork"}
		} else {
			m.Result.Themes = []string{"Pin"}
		}
		moments = append(moments, m)
	}
	moments[0].Due = true
	moments[1].Done = true
	moments[2].LastDay = "2026-12-10"
	moments = append(moments, moments[0])
	plan := Daily("2026-12-11", weaknesses.Rank(moments, 12), moments)
	if plan.Completed != 1 || len(plan.Items) != 7 || plan.Items[0].PromptID != "d" || plan.Items[3].PromptID != "h" {
		t.Fatal(plan)
	}
	for _, item := range plan.Items {
		if item.PromptID < "d" {
			t.Fatal(item)
		}
	}
}
