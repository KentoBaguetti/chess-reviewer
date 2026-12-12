package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"chesslab/internal/classification"
	"chesslab/internal/training"
)

type Exercise struct {
	ID       string `json:"id"`
	MomentID string `json:"momentId"`
	DueDate  string `json:"dueDate"`
}

type SavedExercise struct {
	Exercise
	GameID string `json:"gameId"`
	White  string `json:"white"`
	Black  string `json:"black"`
	Ply    int    `json:"ply"`
}

type DuePrompt struct {
	OccurrenceID string `json:"occurrenceId"`
	ExerciseID   string `json:"exerciseId"`
	PromptID     string `json:"promptId"`
	DueDate      string `json:"dueDate"`
}

func (s *Store) SaveExercise(ctx context.Context, momentID string, zone *time.Location) (Exercise, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Exercise{}, err
	}
	defer tx.Rollback()
	var exercise Exercise
	err = tx.QueryRowContext(ctx, "SELECT id,moment_id,due_date FROM lab_exercises WHERE moment_id=?",
		momentID).Scan(&exercise.ID, &exercise.MomentID, &exercise.DueDate)
	if err == nil {
		return exercise, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return exercise, err
	}
	if _, err := findEvidence(ctx, tx, momentID, "review"); err != nil {
		return exercise, err
	}
	id, err := newID()
	if err != nil {
		return exercise, err
	}
	occurrence, err := newID()
	if err != nil {
		return exercise, err
	}
	exercise = Exercise{ID: id, MomentID: momentID, DueDate: training.Tomorrow(s.now(), zone)}
	_, err = tx.ExecContext(ctx, `INSERT INTO lab_exercises(id,moment_id,due_date,step,occurrence_id) VALUES(?,?,?,0,?)`,
		id, momentID, exercise.DueDate, occurrence)
	if err != nil {
		return exercise, err
	}
	return exercise, tx.Commit()
}

func (s *Store) Exercises(ctx context.Context) ([]SavedExercise, error) {
	items := []SavedExercise{}
	rows, err := s.db.QueryContext(ctx, `SELECT e.id,e.moment_id,e.due_date,g.id,g.white,g.black,m.ply
		FROM lab_exercises e JOIN lab_moments m ON m.id=e.moment_id JOIN games g ON g.id=m.game_id
		ORDER BY e.due_date,e.id`)
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item SavedExercise
		if err := rows.Scan(&item.ID, &item.MomentID, &item.DueDate, &item.GameID, &item.White, &item.Black, &item.Ply); err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) Due(ctx context.Context, zone *time.Location) ([]DuePrompt, error) {
	items := []DuePrompt{}
	rows, err := s.db.QueryContext(ctx, `SELECT occurrence_id,id,moment_id,due_date
		FROM lab_exercises WHERE due_date<=? ORDER BY due_date,id`, training.Date(s.now(), zone))
	if err != nil {
		return items, err
	}
	defer rows.Close()
	for rows.Next() {
		var item DuePrompt
		if err := rows.Scan(&item.OccurrenceID, &item.ExerciseID, &item.PromptID, &item.DueDate); err != nil {
			return items, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type Submission struct {
	RequestID       string `json:"requestId"`
	Mode            string `json:"mode"`
	Action          string `json:"action"`
	Move            string `json:"move,omitempty"`
	DueOccurrenceID string `json:"dueOccurrenceId,omitempty"`
}

type Feedback struct {
	Classification  *classification.Result `json:"classification,omitempty"`
	AttemptID       string                 `json:"attemptId"`
	DueOccurrenceID *string                `json:"dueOccurrenceId"`
	Verdict         string                 `json:"verdict"`
	PlayedLine      []string               `json:"playedLine"`
	PlayedSAN       []string               `json:"playedSAN,omitempty"`
	ReplySource     string                 `json:"replySource"`
	BetterLine      []string               `json:"betterLine"`
	BetterSAN       []string               `json:"betterSAN,omitempty"`
	Explanation     string                 `json:"explanation"`
	NextDueDate     *string                `json:"nextDueDate"`
	SourceGameID    string                 `json:"sourceGameId"`
	Ply             int                    `json:"ply"`
	Drill           *DrillResult           `json:"drill,omitempty"`
	Assisted        bool                   `json:"assisted,omitempty"`
}

func (f Feedback) firstTryCorrect() bool {
	return f.Verdict == "correct" && !f.Assisted
}

func priorAttempt(ctx context.Context, db querier, promptID string, submission Submission) (Feedback, error) {
	var want, response, storedPrompt string
	err := db.QueryRowContext(ctx, "SELECT moment_id,request,response FROM lab_attempts WHERE request_id=?",
		submission.RequestID).Scan(&storedPrompt, &want, &response)
	if err != nil {
		return Feedback{}, notFound(err)
	}
	raw, err := json.Marshal(submission)
	if err != nil {
		return Feedback{}, err
	}
	if storedPrompt != promptID || string(raw) != want {
		return Feedback{}, ErrConflict
	}
	return readFeedback(response)
}

func (s *Store) PriorAttempt(ctx context.Context, promptID string, submission Submission) (Feedback, error) {
	return priorAttempt(ctx, s.db, promptID, submission)
}

type occurrence struct {
	exerciseID string
	step       int
}

func findOccurrence(ctx context.Context, db querier, promptID, occurrenceID, today string) (occurrence, error) {
	var current occurrence
	err := db.QueryRowContext(ctx, `SELECT id,step FROM lab_exercises
		WHERE moment_id=? AND occurrence_id=? AND due_date<=?`, promptID, occurrenceID, today).Scan(&current.exerciseID, &current.step)
	if errors.Is(err, sql.ErrNoRows) {
		return current, ErrConflict
	}
	return current, err
}

type evidence struct {
	raw    string
	gameID string
	ply    int
}

func findEvidence(ctx context.Context, db querier, promptID, mode string) (evidence, error) {
	var result evidence
	err := db.QueryRowContext(ctx, `SELECT m.evidence,m.game_id,m.ply FROM lab_moments m WHERE m.id=? AND (
		(? IN ('review','retry') AND EXISTS (
			SELECT 1 FROM lab_analysis a JOIN games g ON g.id=a.game_id AND g.player_color=a.player_color
			WHERE a.game_id=m.game_id AND a.revision=m.revision))
		OR (?='scheduled' AND EXISTS(SELECT 1 FROM lab_exercises e WHERE e.moment_id=m.id))
		OR (?='retry' AND (EXISTS(SELECT 1 FROM lab_attempts t WHERE t.moment_id=m.id)
			OR EXISTS(SELECT 1 FROM lab_exercises e WHERE e.moment_id=m.id)))
	)`, promptID, mode, mode, mode).Scan(&result.raw, &result.gameID, &result.ply)
	return result, notFound(err)
}

func (s *Store) Evidence(ctx context.Context, promptID string, submission Submission, zone *time.Location) (json.RawMessage, error) {
	if submission.Mode == "scheduled" {
		if _, err := findOccurrence(ctx, s.db, promptID, submission.DueOccurrenceID, training.Date(s.now(), zone)); err != nil {
			return nil, err
		}
	}
	item, err := findEvidence(ctx, s.db, promptID, submission.Mode)
	return json.RawMessage(item.raw), err
}

// RecordAttempt checks the occurrence again after grading and advances it in
// the same transaction as the first conclusive attempt.
func (s *Store) RecordAttempt(ctx context.Context, promptID string, submission Submission, zone *time.Location, feedback Feedback) (Feedback, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Feedback{}, err
	}
	defer tx.Rollback()
	result, err := s.recordAttempt(ctx, tx, promptID, submission, zone, feedback)
	if err != nil {
		return Feedback{}, err
	}
	return result, tx.Commit()
}

func (s *Store) recordAttempt(ctx context.Context, tx *sql.Tx, promptID string, submission Submission, zone *time.Location, feedback Feedback) (Feedback, error) {
	prior, err := priorAttempt(ctx, tx, promptID, submission)
	if !errors.Is(err, ErrNotFound) {
		return prior, err
	}
	item, err := findEvidence(ctx, tx, promptID, submission.Mode)
	if err != nil {
		return Feedback{}, err
	}
	now := s.now()
	feedback.AttemptID, err = newID()
	if err != nil {
		return Feedback{}, err
	}
	feedback.SourceGameID, feedback.Ply = item.gameID, item.ply
	completed := false
	if submission.Mode == "scheduled" {
		current, err := findOccurrence(ctx, tx, promptID, submission.DueOccurrenceID, training.Date(now, zone))
		if err != nil {
			return Feedback{}, err
		}
		feedback.DueOccurrenceID = &submission.DueOccurrenceID
		// Assistance belongs to the due occurrence even if the player switches
		// back to the single-move board before finishing it.
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM lab_drills
			WHERE moment_id=? AND mode='scheduled' AND occurrence_id=?
			AND json_extract(state,'$.undoCount')>0)`, promptID, submission.DueOccurrenceID).Scan(&feedback.Assisted); err != nil {
			return Feedback{}, err
		}
		completed = feedback.Verdict != "ungraded"
		if completed {
			step, due := training.Advance(now, zone, current.step, feedback.firstTryCorrect())
			id, err := newID()
			if err != nil {
				return Feedback{}, err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE lab_exercises SET due_date=?,step=?,occurrence_id=? WHERE id=?",
				due, step, id, current.exerciseID); err != nil {
				return Feedback{}, err
			}
			feedback.NextDueDate = &due
		}
	}
	if submission.Mode == "review" {
		if _, err := tx.ExecContext(ctx, "UPDATE games SET review_status='in_progress' WHERE id=? AND review_status='unreviewed'",
			item.gameID); err != nil {
			return Feedback{}, err
		}
	}
	request, err := json.Marshal(submission)
	if err != nil {
		return Feedback{}, err
	}
	response, err := json.Marshal(feedback)
	if err != nil {
		return Feedback{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO lab_attempts(
		id,request_id,moment_id,mode,occurrence_id,consumes_occurrence,request,response,created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`, feedback.AttemptID, submission.RequestID, promptID, submission.Mode,
		feedback.DueOccurrenceID, completed, string(request), string(response), now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return Feedback{}, err
	}
	return feedback, nil
}
