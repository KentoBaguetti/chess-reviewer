// Package planner selects a bounded daily supplement to scheduled reviews.
package planner

import (
	"sort"
	"strings"

	"chesslab/internal/weaknesses"
)

const Limit = 8

type Item struct {
	PromptID string  `json:"promptId"`
	Theme    *string `json:"theme"`
}
type Plan struct {
	Date      string `json:"date"`
	Completed int    `json:"completed"`
	Items     []Item `json:"items"`
}

func Daily(date string, profile weaknesses.Profile, moments []weaknesses.Moment) Plan {
	plan := Plan{Date: date, Items: []Item{}}
	blocked := map[string]bool{}
	done := map[string]bool{}
	candidates := []weaknesses.Moment{}
	for _, m := range moments {
		if m.Rank > weaknesses.Window {
			continue
		}
		if m.Due {
			blocked[m.Position] = true
		}
		if m.Done {
			done[m.Position] = true
		}
		candidates = append(candidates, m)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.LastDay != b.LastDay {
			return a.LastDay < b.LastDay
		}
		if a.Attempts != b.Attempts {
			return a.Attempts < b.Attempts
		}
		return a.Result.Loss > b.Result.Loss
	})
	add := func(m weaknesses.Moment, theme *string) {
		if blocked[m.Position] || len(plan.Items)+plan.Completed >= Limit {
			return
		}
		blocked[m.Position] = true
		if done[m.Position] {
			plan.Completed++
			return
		}
		plan.Items = append(plan.Items, Item{m.ID, theme})
	}
	// Reserve four slots for the top weakness, two for the next, then mix.
	for i, row := range profile.Rows {
		if i >= 2 {
			break
		}
		count := 0
		for _, m := range candidates {
			for _, theme := range m.Result.Themes {
				if !blocked[m.Position] && strings.EqualFold(theme, row.Theme) {
					add(m, &theme)
					count++
					break
				}
			}
			if count >= 4-2*i {
				break
			}
		}
	}
	for _, m := range candidates {
		var label *string
		if len(m.Result.Themes) > 0 {
			label = &m.Result.Themes[0]
		}
		add(m, label)
	}
	return plan
}
