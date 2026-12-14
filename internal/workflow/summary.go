package workflow

import (
	"context"
	"database/sql"
	"encoding/json"

	"chesslab/internal/analysis"
	"chesslab/internal/classification"
	"chesslab/internal/coaching"
	"chesslab/internal/game"
)

type ReviewSummary struct {
	GameID       string            `json:"gameId"`
	Legacy       bool              `json:"legacy"`
	Accuracy     analysis.Accuracy `json:"accuracy"`
	Strengths    []Highlight       `json:"strengths"`
	Improvements []Highlight       `json:"improvements"`
}

type Highlight struct {
	Ply             int      `json:"ply"`
	FEN             string   `json:"fen"`
	Side            string   `json:"side"`
	Label           string   `json:"label"`
	Explanation     string   `json:"explanation"`
	PlayedLine      []string `json:"playedLine"`
	PlayedSAN       []string `json:"playedSAN"`
	AlternativeLine []string `json:"alternativeLine"`
	AlternativeSAN  []string `json:"alternativeSAN"`
}

// Read status, analysis and mistakes in one snapshot so a concurrent reanalysis
// cannot unlock a new set of blind positions using the previous review's status.
func (s *Store) summaryEvidence(ctx context.Context, gameID string, reveal bool) (*summaryData, []analysis.Evidence, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	review, err := loadReview(ctx, tx, gameID)
	if err != nil {
		return nil, nil, err
	}
	for _, moment := range review.Moments {
		if !reveal && (!review.Complete || !moment.Addressed) {
			return nil, nil, ErrConflict
		}
	}

	var graph, revision string
	if err := tx.QueryRowContext(ctx, "SELECT graph,revision FROM lab_analysis WHERE game_id=?", gameID).Scan(&graph, &revision); err != nil {
		return nil, nil, notFound(err)
	}
	var stored storedAnalysis
	if err := json.Unmarshal([]byte(graph), &stored); err != nil {
		return nil, nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT evidence FROM lab_moments WHERE game_id=? AND revision=? ORDER BY ply", gameID, revision)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var mistakes []analysis.Evidence
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, nil, err
		}
		var evidence analysis.Evidence
		if err := json.Unmarshal(raw, &evidence); err != nil {
			return nil, nil, err
		}
		mistakes = append(mistakes, evidence)
	}
	return stored.Summary, mistakes, rows.Err()
}

func (s *Store) ReviewSummary(ctx context.Context, gameID string, reveal bool) (ReviewSummary, error) {
	data, mistakes, err := s.summaryEvidence(ctx, gameID, reveal)
	if err != nil {
		return ReviewSummary{}, err
	}
	result := ReviewSummary{GameID: gameID, Legacy: data == nil, Strengths: []Highlight{}, Improvements: []Highlight{}}
	if data != nil {
		result.Accuracy = data.Accuracy
		for _, strength := range data.Strengths {
			if h, ok := highlight(strength.Evidence, strength.Contrast.Moves); ok {
				h.Label, h.Explanation = strength.Label, strength.Explanation
				result.Strengths = append(result.Strengths, h)
			}
		}
	}
	for _, evidence := range mistakes {
		if h, ok := highlight(evidence, evidence.Better.Moves); ok {
			// The summary compares engine lines from the same root, even when
			// the game followed the engine's first reply and then diverged.
			evidence.GameLine = nil
			h.Label = classification.Classify(evidence).Severity
			h.Explanation = coaching.Explain(evidence).Explanation
			result.Improvements = append(result.Improvements, h)
		}
	}
	return result, nil
}

// Rebuild notation by legal replay, including when reading a restored backup.
func highlight(e analysis.Evidence, alternative []string) (Highlight, bool) {
	root, err := game.ParseFEN(e.FEN)
	if err != nil || root.Side() != e.Side || len(e.Played.Moves) == 0 || len(alternative) == 0 || e.Played.Moves[0] == alternative[0] {
		return Highlight{}, false
	}
	notation := func(line []string) []string {
		pos := root
		san := make([]string, len(line))
		for i, uci := range line {
			move, next, err := pos.PlayMove(uci, e.Ply+i+1)
			if err != nil {
				return nil
			}
			san[i], pos = move.SAN, next
		}
		return san
	}
	h := Highlight{
		Ply: e.Ply, FEN: e.FEN, Side: e.Side,
		PlayedLine: e.Played.Moves, PlayedSAN: notation(e.Played.Moves),
		AlternativeLine: alternative, AlternativeSAN: notation(alternative),
	}
	return h, h.PlayedSAN != nil && h.AlternativeSAN != nil
}
