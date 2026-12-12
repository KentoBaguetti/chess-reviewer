package workflow

import (
	"context"
	"encoding/json"
	"net/http"

	"chesslab/internal/analysis"
	"chesslab/internal/game"
)

type openingGame struct {
	ID          string        `json:"id"`
	PlayerColor string        `json:"playerColor"`
	White       string        `json:"white"`
	Black       string        `json:"black"`
	PlayedAt    *string       `json:"playedAt"`
	Result      string        `json:"result"`
	Moves       []openingMove `json:"moves"`
}

type openingMove struct {
	UCI           string   `json:"uci"`
	FEN           string   `json:"fen"`
	ExpectedScore *float64 `json:"expectedScore"`
}

func (h *HTTP) openingGames(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.openingGames(r.Context())
	write(w, list[openingGame]{Items: items}, err)
}

// Include unanalysed games for repertoire matching. Scores are only available
// for the current player color, as in the analysis and practice views.
func (s *Store) openingGames(ctx context.Context) ([]openingGame, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.id, g.player_color, g.white, g.black, g.played_at, g.result, g.moves_json, a.graph
		FROM games g LEFT JOIN lab_analysis a ON a.game_id=g.id AND a.player_color=g.player_color
		WHERE g.player_color IS NOT NULL AND g.initial_fen=?
		ORDER BY COALESCE(g.played_at, NULLIF(g.date_key,''), g.created_at) DESC, g.created_at DESC, g.id DESC
		LIMIT 100`, game.StartFEN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []openingGame{}
	for rows.Next() {
		var item openingGame
		var raw []byte
		var graph *string
		if err := rows.Scan(&item.ID, &item.PlayerColor, &item.White, &item.Black, &item.PlayedAt, &item.Result, &raw, &graph); err != nil {
			return nil, err
		}
		var moves []game.Move
		if err := json.Unmarshal(raw, &moves); err != nil {
			return nil, err
		}
		item.Moves = make([]openingMove, min(24, len(moves)))
		for i := range item.Moves {
			item.Moves[i] = openingMove{UCI: moves[i].UCI, FEN: moves[i].FEN}
		}
		if graph != nil {
			var result analysis.Result
			if err := json.Unmarshal([]byte(*graph), &result); err != nil {
				return nil, err
			}
			// Ply zero describes the starting position. The graph reports
			// White's expectation even on Black's turn.
			for _, point := range result.Points {
				if point.Ply < 1 || point.Ply > len(item.Moves) || point.ExpectedScore == nil {
					continue
				}
				score := *point.ExpectedScore
				if item.PlayerColor == "black" {
					score = 1 - score
				}
				item.Moves[point.Ply-1].ExpectedScore = &score
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
