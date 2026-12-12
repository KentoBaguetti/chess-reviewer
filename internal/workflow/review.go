package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"chesslab/internal/analysis"
	"chesslab/internal/classification"
)

type Review struct {
	GameID   string         `json:"gameId"`
	Complete bool           `json:"complete"`
	Moments  []ReviewMoment `json:"moments"`
}

type ReviewMoment struct {
	ID         string  `json:"id"`
	PromptID   string  `json:"promptId"`
	Ply        int     `json:"ply"`
	Addressed  bool    `json:"addressed"`
	AttemptID  *string `json:"attemptId"`
	Theme      *string `json:"theme"`
	Useful     *bool   `json:"useful"`
	SkipReason *string `json:"skipReason"`
	ExerciseID *string `json:"exerciseId"`
}

type Field[T any] struct {
	Set   bool
	Value *T
}

func (f *Field[T]) UnmarshalJSON(data []byte) error {
	f.Set = true
	return json.Unmarshal(data, &f.Value)
}

type MomentEdit struct {
	Theme      Field[string] `json:"theme"`
	Useful     Field[bool]   `json:"useful"`
	SkipReason Field[string] `json:"skipReason"`
}

const reviewMoments = `SELECT m.id,m.ply,m.theme,m.useful,m.skip_reason,e.id,
	(SELECT t.id FROM lab_attempts t WHERE t.moment_id=m.id AND t.mode='review' ORDER BY t.rowid DESC LIMIT 1)
	FROM lab_moments m
	JOIN lab_analysis a ON a.game_id=m.game_id AND a.revision=m.revision
	JOIN games g ON g.id=a.game_id AND g.player_color=a.player_color
	LEFT JOIN lab_exercises e ON e.moment_id=m.id`

type scanner interface {
	Scan(...any) error
}

func scanReviewMoment(row scanner) (ReviewMoment, error) {
	var moment ReviewMoment
	err := row.Scan(&moment.ID, &moment.Ply, &moment.Theme, &moment.Useful, &moment.SkipReason, &moment.ExerciseID, &moment.AttemptID)
	moment.PromptID = moment.ID
	moment.Addressed = moment.SkipReason != nil || moment.AttemptID != nil
	if !moment.Addressed {
		moment.Theme, moment.Useful = nil, nil
	}
	return moment, notFound(err)
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadReview(ctx context.Context, db querier, gameID string) (Review, error) {
	review := Review{GameID: gameID, Moments: []ReviewMoment{}}
	var status string
	err := db.QueryRowContext(ctx, `SELECT g.review_status FROM games g
		JOIN lab_analysis a ON a.game_id=g.id AND a.player_color=g.player_color WHERE g.id=?`, gameID).Scan(&status)
	if err != nil {
		return review, notFound(err)
	}
	review.Complete = status == "complete"
	rows, err := db.QueryContext(ctx, reviewMoments+" WHERE m.game_id=? ORDER BY m.ply", gameID)
	if err != nil {
		return review, err
	}
	defer rows.Close()
	for rows.Next() {
		moment, err := scanReviewMoment(rows)
		if err != nil {
			return review, err
		}
		review.Moments = append(review.Moments, moment)
	}
	return review, rows.Err()
}

func (s *Store) Review(ctx context.Context, gameID string) (Review, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Review{}, err
	}
	defer tx.Rollback()
	return loadReview(ctx, tx, gameID)
}

func (s *Store) CompleteReview(ctx context.Context, gameID string) (Review, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Review{}, err
	}
	defer tx.Rollback()
	review, err := loadReview(ctx, tx, gameID)
	if err != nil {
		return review, err
	}
	for _, moment := range review.Moments {
		if !moment.Addressed {
			return review, ErrConflict
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE games SET review_status='complete' WHERE id=?", gameID); err != nil {
		return review, err
	}
	review.Complete = true
	return review, tx.Commit()
}

func (s *Store) EditMoment(ctx context.Context, id string, edit MomentEdit) (ReviewMoment, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReviewMoment{}, err
	}
	defer tx.Rollback()
	current, err := scanReviewMoment(tx.QueryRowContext(ctx, reviewMoments+" WHERE m.id=?", id))
	if err != nil {
		return current, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE lab_moments SET
		theme=CASE WHEN ? THEN ? ELSE theme END,
		useful=CASE WHEN ? THEN ? ELSE useful END,
		skip_reason=CASE WHEN ? THEN ? ELSE skip_reason END WHERE id=?`,
		edit.Theme.Set, edit.Theme.Value, edit.Useful.Set, edit.Useful.Value,
		edit.SkipReason.Set, edit.SkipReason.Value, id)
	if err != nil {
		return current, err
	}
	moment, err := scanReviewMoment(tx.QueryRowContext(ctx, reviewMoments+" WHERE m.id=?", id))
	if err != nil {
		return moment, err
	}
	if current.Addressed != moment.Addressed {
		if _, err := tx.ExecContext(ctx, `UPDATE games SET review_status='in_progress'
			WHERE id=(SELECT game_id FROM lab_moments WHERE id=?)`, id); err != nil {
			return moment, err
		}
	}
	return moment, tx.Commit()
}

type Prompt struct {
	ID      string   `json:"id"`
	FEN     string   `json:"fen"`
	Side    string   `json:"side"`
	Actions []string `json:"actions"`
}

func (s *Store) Prompt(ctx context.Context, id string) (Prompt, error) {
	prompt := Prompt{ID: id, Actions: []string{"move", "reveal"}}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT m.fen,m.side,m.evidence FROM lab_moments m
		WHERE m.id=? AND (
			EXISTS (SELECT 1 FROM lab_exercises e WHERE e.moment_id=m.id)
			OR EXISTS (SELECT 1 FROM lab_analysis a JOIN games g ON g.id=a.game_id AND g.player_color=a.player_color
				WHERE a.game_id=m.game_id AND a.revision=m.revision)
		)`, id).Scan(&prompt.FEN, &prompt.Side, &raw)
	if err != nil {
		return prompt, notFound(err)
	}
	var evidence analysis.Evidence
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		return prompt, err
	}
	if _, available := analysis.GoalFor(evidence); available {
		prompt.Actions = append(prompt.Actions, "play_out")
	}
	return prompt, nil
}

func readFeedback(raw string) (Feedback, error) {
	var feedback Feedback
	if err := json.Unmarshal([]byte(raw), &feedback); err != nil {
		return feedback, errors.New("invalid stored feedback")
	}
	return feedback, nil
}

func (s *Store) Feedback(ctx context.Context, promptID, attemptID, occurrenceID string) (Feedback, error) {
	var raw, requestID, evidence string
	err := s.db.QueryRowContext(ctx, `SELECT response,request_id,(SELECT evidence FROM lab_moments WHERE id=moment_id) FROM lab_attempts
		WHERE id=? AND moment_id=? AND COALESCE(occurrence_id,'')=?`, attemptID, promptID, occurrenceID).Scan(&raw, &requestID, &evidence)
	if err != nil {
		return Feedback{}, notFound(err)
	}
	feedback, err := readFeedback(raw)
	if err == nil && feedback.Classification == nil {
		var e analysis.Evidence
		if json.Unmarshal([]byte(evidence), &e) == nil {
			result := classification.Classify(e)
			feedback.Classification = &result
		}
	}
	if err != nil || feedback.Drill == nil || feedback.Drill.ID != "" {
		return feedback, err
	}
	// Older completed drills saved the line without the link back to the drill.
	id, ok := strings.CutPrefix(requestID, "drill:")
	if ok {
		err := s.db.QueryRowContext(ctx, `SELECT id,json_extract(state,'$.version') FROM lab_drills
			WHERE id=? AND moment_id=? AND occurrence_id=?`, id, promptID, occurrenceID).
			Scan(&feedback.Drill.ID, &feedback.Drill.Version)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return Feedback{}, err
		}
	}
	return feedback, nil
}
