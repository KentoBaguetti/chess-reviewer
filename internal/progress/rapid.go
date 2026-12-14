package progress

import (
	"slices"
	"strings"
	"time"
)

type Game struct {
	ID        string
	Source    string
	TimeClass string
	Rated     *bool
	PlayedAt  *time.Time
	Rating    *int
	Reviewed  bool
	Themes    []string
}

type RatingPoint struct {
	GameID   string    `json:"gameId"`
	PlayedAt time.Time `json:"playedAt"`
	Rating   int       `json:"rating"`
}

type ThemeCount struct {
	Theme     string   `json:"theme"`
	GameCount int      `json:"gameCount"`
	GameIDs   []string `json:"gameIds"`
}

type Window struct {
	GameIDs            []string     `json:"gameIds"`
	GameCount          int          `json:"gameCount"`
	ReviewedCount      int          `json:"reviewedCount"`
	MissingRatingCount int          `json:"missingRatingCount"`
	Themes             []ThemeCount `json:"themes"`
}

type Accuracy struct {
	Correct int `json:"correct"`
	Total   int `json:"total"`
}

type Pilot struct {
	Baseline Window `json:"baseline"`
	FollowUp Window `json:"followUp"`
}

type Report struct {
	Pilot                 *Pilot        `json:"pilot,omitempty"`
	Ratings               []RatingPoint `json:"ratings"`
	Recent                Window        `json:"recent"`
	Previous              Window        `json:"previous"`
	FirstTry              Accuracy      `json:"firstTry"`
	ExcludedMetadataCount int           `json:"excludedMetadataCount"`
}

func Rapid(games []Game, windowSize int, firstTry Accuracy, baselineEnd string) Report {
	report := Report{Ratings: []RatingPoint{}, FirstTry: firstTry}
	eligible := make([]Game, 0, len(games))
	for _, game := range games {
		if game.Source != "chesscom" ||
			(game.TimeClass != "" && game.TimeClass != "rapid") ||
			(game.Rated != nil && !*game.Rated) {
			continue
		}
		if game.Rated == nil || game.PlayedAt == nil || game.TimeClass == "" {
			report.ExcludedMetadataCount++
			continue
		}
		eligible = append(eligible, game)
	}

	slices.SortFunc(eligible, func(a, b Game) int {
		if order := b.PlayedAt.Compare(*a.PlayedAt); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})

	for i := len(eligible) - 1; i >= 0; i-- {
		game := eligible[i]
		if game.Rating != nil {
			report.Ratings = append(report.Ratings, RatingPoint{
				GameID: game.ID, PlayedAt: game.PlayedAt.UTC(), Rating: *game.Rating,
			})
		}
	}
	windowSize = max(windowSize, 0)
	split := min(windowSize, len(eligible))
	end := split + min(windowSize, len(eligible)-split)
	report.Recent = summarize(eligible[:split])
	report.Previous = summarize(eligible[split:end])
	// The newest baseline game anchors both groups even after the rolling windows move on.
	if baselineEnd != "" {
		for i, game := range eligible {
			if game.ID == baselineEnd {
				report.Pilot = &Pilot{
					Baseline: summarize(eligible[i:min(i+windowSize, len(eligible))]),
					FollowUp: summarize(eligible[max(0, i-windowSize):i]),
				}
				break
			}
		}
	}
	return report
}

func summarize(games []Game) Window {
	window := Window{GameIDs: []string{}, GameCount: len(games), Themes: []ThemeCount{}}
	themes := make(map[string][]string)
	for _, game := range games {
		window.GameIDs = append(window.GameIDs, game.ID)
		if game.Rating == nil {
			window.MissingRatingCount++
		}
		if !game.Reviewed {
			continue
		}
		window.ReviewedCount++
		seen := make(map[string]bool)
		for _, theme := range game.Themes {
			theme = strings.TrimSpace(theme)
			if theme != "" && !seen[theme] {
				themes[theme] = append(themes[theme], game.ID)
				seen[theme] = true
			}
		}
	}
	for theme, gameIDs := range themes {
		window.Themes = append(window.Themes, ThemeCount{Theme: theme, GameCount: len(gameIDs), GameIDs: gameIDs})
	}
	slices.SortFunc(window.Themes, func(a, b ThemeCount) int { return strings.Compare(a.Theme, b.Theme) })
	return window
}
