// Package weaknesses ranks themes across distinct analyzed games.
package weaknesses

import (
	"sort"
	"strings"

	"chesslab/internal/classification"
)

const Window = 20

type Moment struct {
	ID, GameID, Position, LastDay string
	Rank, Ply                     int
	Result                        classification.Result
	Correct, Attempts             int
	Due, Done                     bool
}

type Row struct {
	Theme    string    `json:"theme"`
	Games    int       `json:"games"`
	Previous int       `json:"previous"`
	Misses   int       `json:"misses"`
	Blunders int       `json:"blunders"`
	Correct  int       `json:"correct"`
	Attempts int       `json:"attempts"`
	Examples []Example `json:"examples"`
	score    float64
}
type Example struct {
	GameID   string `json:"gameId"`
	Ply      int    `json:"ply"`
	Severity string `json:"severity"`
	Miss     bool   `json:"miss"`
}

type Profile struct {
	Unclassified []Example `json:"unclassified"`
	Games        int       `json:"games"`
	Previous     int       `json:"previous"`
	Rows         []Row     `json:"rows"`
	Unknown      int       `json:"unknown"`
}

func Rank(moments []Moment, games int) Profile {
	p := Profile{Unclassified: []Example{}, Games: min(Window, games), Previous: max(0, games-Window), Rows: []Row{}}
	byTheme := map[string]*Row{}
	seen := map[[2]string]bool{}
	for _, m := range moments {
		example := Example{m.GameID, m.Ply, m.Result.Severity, m.Result.Miss}
		if len(m.Result.Themes) == 0 && m.Rank <= Window {
			p.Unknown++
			p.Unclassified = append(p.Unclassified, example)
		}
		for _, theme := range m.Result.Themes {
			key := strings.ToLower(theme)
			row := byTheme[key]
			if row == nil {
				row = &Row{Theme: theme, Examples: []Example{}}
				byTheme[key] = row
			}
			pair := [2]string{key, m.GameID}
			if !seen[pair] {
				seen[pair] = true
				if m.Rank > Window {
					row.Previous++
				} else {
					row.Games++
					row.score += 1 + float64(Window-m.Rank)/Window
				}
			}
			if m.Rank > Window {
				continue
			}
			row.Examples = append(row.Examples, example)
			row.score += m.Result.Loss
			if m.Result.Miss {
				row.Misses++
			}
			if m.Result.Severity == "Blunder" {
				row.Blunders++
			}
			row.Correct += m.Correct
			row.Attempts += m.Attempts
		}
	}
	for _, row := range byTheme {
		if row.Games == 0 {
			continue
		}
		// Smooth accuracy so one failed attempt cannot dominate the ranking.
		row.score *= 1 + float64(row.Attempts-row.Correct)/float64(row.Attempts+4)
		p.Rows = append(p.Rows, *row)
	}
	sort.Slice(p.Rows, func(i, j int) bool {
		a, b := p.Rows[i], p.Rows[j]
		if (a.Games >= 2) != (b.Games >= 2) {
			return a.Games >= 2
		}
		if a.score != b.score {
			return a.score > b.score
		}
		return a.Theme < b.Theme
	})
	return p
}
