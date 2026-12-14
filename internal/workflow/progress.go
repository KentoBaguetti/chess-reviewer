package workflow

import (
	"context"
	"database/sql"
	"time"

	"chesslab/internal/progress"
)

func (s *Store) Rapid(ctx context.Context, size int, baselineEnd string) (progress.Report, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return progress.Report{}, err
	}
	defer tx.Rollback()
	games, err := reportGames(ctx, tx)
	if err != nil {
		return progress.Report{}, err
	}
	var accuracy progress.Accuracy
	err = tx.QueryRowContext(ctx, `SELECT
		COUNT(CASE WHEN json_extract(response,'$.verdict')='correct'
			AND COALESCE(json_extract(response,'$.assisted'),0)=0
			AND COALESCE(json_extract(response,'$.drill.undoCount'),0)=0 THEN 1 END), COUNT(*)
		FROM lab_attempts WHERE mode='scheduled' AND consumes_occurrence=1`).Scan(&accuracy.Correct, &accuracy.Total)
	if err != nil {
		return progress.Report{}, err
	}
	return progress.Rapid(games, size, accuracy, baselineEnd), nil
}

func reportGames(ctx context.Context, tx *sql.Tx) ([]progress.Game, error) {
	rows, err := tx.QueryContext(ctx, `SELECT g.id,COALESCE(g.time_class,''),g.rated,g.played_at,
		CASE g.player_color WHEN 'white' THEN g.white_rating WHEN 'black' THEN g.black_rating END,
		g.review_status='complete',m.theme
		FROM games g
		LEFT JOIN lab_analysis a ON a.game_id=g.id AND a.player_color=g.player_color
		LEFT JOIN lab_moments m ON m.game_id=a.game_id AND m.revision=a.revision AND m.theme IS NOT NULL
		WHERE g.source='chesscom' ORDER BY g.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	games := []progress.Game{}
	for rows.Next() {
		item := progress.Game{Source: "chesscom"}
		var playedAt, theme *string
		if err := rows.Scan(&item.ID, &item.TimeClass, &item.Rated, &playedAt, &item.Rating, &item.Reviewed, &theme); err != nil {
			return nil, err
		}
		if len(games) == 0 || games[len(games)-1].ID != item.ID {
			if playedAt != nil {
				at, err := time.Parse(time.RFC3339Nano, *playedAt)
				if err != nil {
					return nil, err
				}
				item.PlayedAt = &at
			}
			games = append(games, item)
		}
		if theme != nil {
			games[len(games)-1].Themes = append(games[len(games)-1].Themes, *theme)
		}
	}
	return games, rows.Err()
}
