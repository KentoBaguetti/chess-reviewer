package workflow

import (
	"context"
	"sort"
	"strings"

	"chesslab/internal/game"
)

const (
	practiceGameWindow = 20
	practiceSetSize    = 8
)

type PracticeSet struct {
	Focus      *string           `json:"focus"`
	FocusGames int               `json:"focusGames"`
	Items      []PracticeSetItem `json:"items"`
}

type PracticeSetItem struct {
	PromptID string  `json:"promptId"`
	Theme    *string `json:"theme"`
}

type practiceCandidate struct {
	PracticeSetItem
	gameID   string
	position string
	themeKey string
}

func (s *Store) PracticeSet(ctx context.Context) (PracticeSet, error) {
	set := PracticeSet{Items: []PracticeSetItem{}}
	rows, err := s.db.QueryContext(ctx, `WITH recent AS (
		SELECT g.id,a.revision,ROW_NUMBER() OVER (ORDER BY
			COALESCE(g.played_at,NULLIF(g.date_key,''),g.created_at) DESC,g.created_at DESC,g.id DESC) AS recency
		FROM games g JOIN lab_analysis a ON a.game_id=g.id AND a.player_color=g.player_color
		ORDER BY recency LIMIT ?
	)
	SELECT m.id,m.game_id,m.fen,m.theme,
		json_extract(m.evidence,'$.better.score.mate'),json_extract(m.evidence,'$.played.score.mate')
	FROM recent r JOIN lab_moments m ON m.game_id=r.id AND m.revision=r.revision
	WHERE m.skip_reason IS NULL AND m.useful IS NOT 0 AND json_array_length(m.evidence,'$.better.moves')>0
	ORDER BY ROW_NUMBER() OVER (PARTITION BY m.game_id ORDER BY m.ply),r.recency`, practiceGameWindow)
	if err != nil {
		return set, err
	}
	defer rows.Close()

	var candidates []practiceCandidate
	gamesByTheme := make(map[string]map[string]struct{})
	for rows.Next() {
		var candidate practiceCandidate
		var fen string
		var betterMate, playedMate *int
		if err := rows.Scan(&candidate.PromptID, &candidate.gameID, &fen, &candidate.Theme, &betterMate, &playedMate); err != nil {
			return set, err
		}
		position, err := game.ParseFEN(fen)
		if err != nil {
			continue
		}
		candidate.position = position.RepetitionKey()
		candidate.Theme = practiceTheme(candidate.Theme, betterMate, playedMate)
		if candidate.Theme != nil {
			key := strings.ToLower(*candidate.Theme)
			candidate.themeKey = key
			if gamesByTheme[key] == nil {
				gamesByTheme[key] = make(map[string]struct{})
			}
			gamesByTheme[key][candidate.gameID] = struct{}{}
		}
		candidates = append(candidates, candidate)
	}
	if err := rows.Err(); err != nil {
		return set, err
	}

	focusKey := ""
	for _, candidate := range candidates {
		if games := len(gamesByTheme[candidate.themeKey]); games >= 2 && games > set.FocusGames {
			set.Focus, set.FocusGames, focusKey = candidate.Theme, games, candidate.themeKey
		}
	}
	if focusKey != "" {
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].themeKey == focusKey && candidates[j].themeKey != focusKey
		})
	}
	seen := make(map[string]struct{})
	for _, candidate := range candidates {
		if _, duplicate := seen[candidate.position]; duplicate {
			continue
		}
		seen[candidate.position] = struct{}{}
		set.Items = append(set.Items, candidate.PracticeSetItem)
		if len(set.Items) == practiceSetSize {
			break
		}
	}
	return set, nil
}

func practiceTheme(confirmed *string, betterMate, playedMate *int) *string {
	if confirmed != nil {
		if theme := strings.TrimSpace(*confirmed); theme != "" {
			return &theme
		}
	}
	var theme string
	switch {
	case betterMate != nil && *betterMate > 0 && (playedMate == nil || *playedMate <= 0):
		theme = "Missed mating chances"
	case playedMate != nil && *playedMate < 0 && (betterMate == nil || *betterMate >= 0):
		theme = "Avoiding forced mate"
	default:
		return nil
	}
	return &theme
}
