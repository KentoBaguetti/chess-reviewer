package workflow

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/classification"
	"chesslab/internal/game"
	"chesslab/internal/planner"
	"chesslab/internal/training"
	"chesslab/internal/weaknesses"
)

type PracticeSet struct {
	Focus      *string            `json:"focus"`
	FocusGames int                `json:"focusGames"`
	Items      []planner.Item     `json:"items"`
	Profile    weaknesses.Profile `json:"profile"`
	Daily      planner.Plan       `json:"daily"`
}

func (s *Store) PracticeSet(ctx context.Context, zone *time.Location) (PracticeSet, error) {
	set := PracticeSet{Items: []planner.Item{}}
	today := training.Date(s.now(), zone)
	rows, err := s.db.QueryContext(ctx, `WITH recent AS (
 SELECT g.id,a.revision,ROW_NUMBER() OVER (ORDER BY
 COALESCE(g.played_at,NULLIF(g.date_key,''),g.created_at) DESC,g.created_at DESC,g.id DESC) AS recency
 FROM games g JOIN lab_analysis a ON a.game_id=g.id AND a.player_color=g.player_color
 ORDER BY recency LIMIT ?
 )
 SELECT r.id,r.recency,m.id,m.ply,m.fen,m.theme,m.evidence,e.due_date,
 (SELECT json_group_array(json_object('at',created_at,'scheduled',consumes_occurrence,
 'correct',json_extract(response,'$.verdict')='correct' AND COALESCE(json_extract(response,'$.assisted'),0)=0
 AND COALESCE(json_extract(response,'$.drill.undoCount'),0)=0))
 FROM lab_attempts WHERE moment_id=m.id AND (consumes_occurrence=1 OR
 (mode='retry' AND json_extract(response,'$.verdict')!='ungraded')))
 FROM recent r LEFT JOIN lab_moments m ON m.game_id=r.id AND m.revision=r.revision
 AND m.skip_reason IS NULL AND m.useful IS NOT 0 AND json_array_length(m.evidence,'$.better.moves')>0
 LEFT JOIN lab_exercises e ON e.moment_id=m.id
 ORDER BY ROW_NUMBER() OVER (PARTITION BY r.id ORDER BY m.ply),r.recency`, 2*weaknesses.Window)
	if err != nil {
		return set, err
	}
	defer rows.Close()
	var moments []weaknesses.Moment
	games := 0
	for rows.Next() {
		var m weaknesses.Moment
		var id, fen, theme, raw, due *string
		var history string
		var ply *int
		if err := rows.Scan(&m.GameID, &m.Rank, &id, &ply, &fen, &theme, &raw, &due, &history); err != nil {
			return set, err
		}
		games = max(games, m.Rank)
		if id == nil {
			continue
		}
		pos, err := game.ParseFEN(*fen)
		if err != nil {
			continue
		}
		var evidence analysis.Evidence
		if err := json.Unmarshal([]byte(*raw), &evidence); err != nil {
			return set, err
		}
		evidence.FEN = *fen
		m.ID, m.Ply, m.Position = *id, *ply, pos.RepetitionKey()
		m.Result = classification.Classify(evidence)
		if theme != nil && strings.TrimSpace(*theme) != "" {
			m.Result.Themes = []string{strings.TrimSpace(*theme)}
		}
		m.Due = due != nil && *due <= today
		var attempts []struct {
			At                 time.Time
			Scheduled, Correct int
		}
		if err := json.Unmarshal([]byte(history), &attempts); err != nil {
			return set, err
		}
		for _, attempt := range attempts {
			day := training.Date(attempt.At, zone)
			if attempt.Scheduled == 1 {
				m.Attempts++
				m.Correct += attempt.Correct
				if day == today {
					m.Due = true
				}
			} else if day == today {
				m.Done = true
			}
			if day < today {
				m.LastDay = max(m.LastDay, day)
			}
		}
		moments = append(moments, m)
	}
	if err := rows.Err(); err != nil {
		return set, err
	}
	set.Profile = weaknesses.Rank(moments, games)
	set.Daily = planner.Daily(today, set.Profile, moments)
	// Keep an unrestricted practice set available after the daily plan.
	for _, row := range set.Profile.Rows {
		if row.Games >= 2 && row.Games > set.FocusGames {
			set.Focus, set.FocusGames = &row.Theme, row.Games
		}
	}
	label := func(m weaknesses.Moment) *string {
		for _, theme := range m.Result.Themes {
			if set.Focus != nil && strings.EqualFold(theme, *set.Focus) {
				return set.Focus
			}
		}
		if len(m.Result.Themes) > 0 {
			return &m.Result.Themes[0]
		}
		return nil
	}
	if set.Focus != nil {
		sort.SliceStable(moments, func(i, j int) bool { return label(moments[i]) == set.Focus && label(moments[j]) != set.Focus })
	}
	seen := map[string]bool{}
	for _, m := range moments {
		if m.Rank > weaknesses.Window || seen[m.Position] {
			continue
		}
		seen[m.Position] = true
		set.Items = append(set.Items, planner.Item{PromptID: m.ID, Theme: label(m)})
		if len(set.Items) == planner.Limit {
			break
		}
	}
	return set, nil
}
