package workflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/game"
	"chesslab/internal/training"
)

const drillSchema = `
CREATE TABLE lab_drills (
	id TEXT PRIMARY KEY,
	moment_id TEXT NOT NULL REFERENCES lab_moments(id) ON DELETE CASCADE,
	start_id TEXT NOT NULL UNIQUE,
	mode TEXT NOT NULL CHECK(mode IN ('review','scheduled','retry')),
	occurrence_id TEXT NOT NULL,
	active INTEGER NOT NULL CHECK(active IN (0,1)),
	state TEXT NOT NULL,
	last_request TEXT,
	CHECK((mode='scheduled') = (occurrence_id<>''))
);
CREATE UNIQUE INDEX lab_active_drill ON lab_drills(moment_id,mode,occurrence_id) WHERE active=1;`

const drillUndoSchema = `
CREATE TABLE lab_drill_undo_requests (
	source_id TEXT NOT NULL REFERENCES lab_drills(id) ON DELETE CASCADE,
	request_id TEXT NOT NULL,
	retry_id TEXT NOT NULL REFERENCES lab_drills(id) ON DELETE CASCADE,
	request TEXT NOT NULL,
	PRIMARY KEY(source_id,request_id)
);
CREATE INDEX lab_drill_undo_retry ON lab_drill_undo_requests(retry_id);`

type DrillSummary struct {
	Goal      analysis.DrillGoal `json:"goal"`
	Line      []game.Move        `json:"line"`
	UndoCount int                `json:"undoCount,omitempty"`
}

type DrillResult struct {
	DrillSummary
	ID      string `json:"id,omitempty"`
	Version int    `json:"version,omitempty"`
}

type DrillView struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	FEN     string `json:"fen"`
	DrillSummary
	Feedback *Feedback `json:"feedback,omitempty"`
}

type DrillStart struct {
	RequestID       string `json:"requestId"`
	Mode            string `json:"mode"`
	DueOccurrenceID string `json:"dueOccurrenceId,omitempty"`
	ResumeRetryID   string `json:"resumeRetryId,omitempty"`
}

type DrillStep struct {
	RequestID       string `json:"requestId"`
	Version         int    `json:"version"`
	Action          string `json:"action"`
	Move            string `json:"move,omitempty"`
	DueOccurrenceID string `json:"dueOccurrenceId,omitempty"`
	DiscardRetryID  string `json:"discardRetryId,omitempty"`
}

type drillRow struct {
	promptID, mode, occurrenceID, startID string
	active                                bool
	view                                  DrillView
	last                                  *DrillStep
}

const drillColumns = "moment_id,mode,occurrence_id,start_id,active,state,last_request"

func scanDrill(row scanner) (drillRow, error) {
	var result drillRow
	var state string
	var last *string
	if err := row.Scan(&result.promptID, &result.mode, &result.occurrenceID, &result.startID, &result.active, &state, &last); err != nil {
		return result, notFound(err)
	}
	if err := json.Unmarshal([]byte(state), &result.view); err != nil {
		return result, err
	}
	if last != nil {
		if err := json.Unmarshal([]byte(*last), &result.last); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (drill drillRow) discarded() bool {
	return !drill.active && drill.view.Feedback == nil
}

func (s *Store) drillEvidence(ctx context.Context, db querier, promptID, mode, occurrenceID string, zone *time.Location) (analysis.Evidence, error) {
	if mode == "scheduled" {
		if _, err := findOccurrence(ctx, db, promptID, occurrenceID, training.Date(s.now(), zone)); err != nil {
			return analysis.Evidence{}, err
		}
	}
	stored, err := findEvidence(ctx, db, promptID, mode)
	if err != nil {
		return analysis.Evidence{}, err
	}
	var evidence analysis.Evidence
	err = json.Unmarshal([]byte(stored.raw), &evidence)
	return evidence, err
}

var ErrDrillUnavailable = errors.New("this position has no multi-move goal")

func (s *Store) StartDrill(ctx context.Context, promptID string, input DrillStart, zone *time.Location) (DrillView, error) {
	if input.ResumeRetryID != "" {
		retry, err := scanDrill(s.db.QueryRowContext(ctx, "SELECT "+drillColumns+
			" FROM lab_drills WHERE id=? AND moment_id=? AND mode='retry'", input.ResumeRetryID, promptID))
		if err != nil {
			return DrillView{}, err
		}
		if retry.discarded() {
			return DrillView{}, ErrConflict
		}
		return retry.view, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DrillView{}, err
	}
	defer tx.Rollback()
	prior, err := scanDrill(tx.QueryRowContext(ctx, "SELECT "+drillColumns+" FROM lab_drills WHERE start_id=?", input.RequestID))
	if err == nil {
		if prior.discarded() || prior.promptID != promptID || prior.mode != input.Mode || prior.occurrenceID != input.DueOccurrenceID {
			return DrillView{}, ErrConflict
		}
		return prior.view, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return DrillView{}, err
	}
	evidence, err := s.drillEvidence(ctx, tx, promptID, input.Mode, input.DueOccurrenceID, zone)
	if err != nil {
		return DrillView{}, err
	}
	goal, ok := analysis.GoalFor(evidence)
	if !ok {
		return DrillView{}, ErrDrillUnavailable
	}
	prior, err = scanDrill(tx.QueryRowContext(ctx, "SELECT "+drillColumns+
		" FROM lab_drills WHERE moment_id=? AND mode=? AND occurrence_id=? AND active=1", promptID, input.Mode, input.DueOccurrenceID))
	if err == nil {
		return prior.view, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return DrillView{}, err
	}
	view := DrillView{FEN: evidence.FEN, DrillSummary: DrillSummary{Goal: goal, Line: []game.Move{}}}
	if err := insertDrill(ctx, tx, promptID, input, &view); err != nil {
		return DrillView{}, err
	}
	return view, tx.Commit()
}

func insertDrill(ctx context.Context, tx *sql.Tx, promptID string, scope DrillStart, view *DrillView) error {
	id, err := newID()
	if err != nil {
		return err
	}
	view.ID = id
	raw, err := json.Marshal(view)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO lab_drills(id,moment_id,start_id,mode,occurrence_id,active,state)
		VALUES(?,?,?,?,?,1,?)`, id, promptID, scope.RequestID, scope.Mode, scope.DueOccurrenceID, string(raw))
	return err
}

func readDrill(ctx context.Context, db querier, promptID, id string, step DrillStep) (drillRow, bool, error) {
	current, err := scanDrill(db.QueryRowContext(ctx, "SELECT "+drillColumns+
		" FROM lab_drills WHERE id=? AND moment_id=? AND occurrence_id=?", id, promptID, step.DueOccurrenceID))
	if err != nil {
		return current, false, err
	}
	if current.discarded() {
		return current, false, ErrConflict
	}
	if current.last != nil && current.last.RequestID == step.RequestID {
		if *current.last != step {
			return current, false, ErrConflict
		}
		return current, true, nil
	}
	if current.view.Version != step.Version || (current.view.Feedback != nil && step.Action != "undo") {
		return current, false, ErrConflict
	}
	return current, false, nil
}

func (s *Store) advanceDrill(ctx context.Context, promptID, id string, step DrillStep, zone *time.Location,
	turn analysis.DrillTurn, feedback Feedback) (DrillView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DrillView{}, err
	}
	defer tx.Rollback()
	current, repeated, err := readDrill(ctx, tx, promptID, id, step)
	if err != nil || repeated {
		return current.view, err
	}
	if _, err := s.drillEvidence(ctx, tx, promptID, current.mode, current.occurrenceID, zone); err != nil {
		return DrillView{}, err
	}
	view := current.view
	view.Version++
	view.Line = append(view.Line, turn.Moves...)
	if len(view.Line) > 0 {
		view.FEN = view.Line[len(view.Line)-1].FEN
	}
	if turn.Verdict != "" {
		feedback.Drill = &DrillResult{DrillSummary: view.DrillSummary, ID: view.ID, Version: view.Version}
		submission := Submission{RequestID: "drill:" + id, Mode: current.mode, Action: step.Action, Move: step.Move, DueOccurrenceID: current.occurrenceID}
		saved, err := s.recordAttempt(ctx, tx, promptID, submission, zone, feedback)
		if err != nil {
			return DrillView{}, err
		}
		view.Feedback = &saved
	}
	if err := updateDrill(ctx, tx, view, step); err != nil {
		return DrillView{}, err
	}
	return view, tx.Commit()
}

var ErrDrillAtStart = errors.New("the drill is already at its starting position")

func (s *Store) undoDrill(ctx context.Context, promptID, id string, step DrillStep, zone *time.Location) (DrillView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DrillView{}, err
	}
	defer tx.Rollback()
	current, repeated, err := readDrill(ctx, tx, promptID, id, step)
	if err != nil || repeated {
		return current.view, err
	}
	view := current.view
	if len(view.Line) == 0 {
		return DrillView{}, ErrDrillAtStart
	}
	mode, occurrence := current.mode, current.occurrenceID
	if view.Feedback != nil {
		mode, occurrence = "retry", ""
	}
	evidence, err := s.drillEvidence(ctx, tx, promptID, mode, occurrence, zone)
	if err != nil {
		return DrillView{}, err
	}

	// The last player turn starts at the last position with an even number of plies.
	view.Line = view.Line[:(len(view.Line)-1)/2*2]
	view.FEN = evidence.FEN
	if len(view.Line) > 0 {
		view.FEN = view.Line[len(view.Line)-1].FEN
	}
	view.UndoCount++
	if view.Feedback == nil {
		view.Version++
		if err := updateDrill(ctx, tx, view, step); err != nil {
			return DrillView{}, err
		}
		return view, tx.Commit()
	}

	resumed, err := startUndoRetry(ctx, tx, promptID, id, step, view)
	if err != nil {
		return DrillView{}, err
	}
	return resumed, tx.Commit()
}

type RetryInProgress struct {
	ID string `json:"retryId"`
}

func (e *RetryInProgress) Error() string {
	return "An unfinished extra-practice run is open for this position."
}

// startUndoRetry keeps the graded attempt and links each accepted undo request
// to its retry, including requests that resume an already active retry.
func startUndoRetry(ctx context.Context, tx *sql.Tx, promptID, id string, step DrillStep, view DrillView) (DrillView, error) {
	raw, err := json.Marshal(step)
	if err != nil {
		return DrillView{}, err
	}
	var request, state string
	var active bool
	err = tx.QueryRowContext(ctx, `SELECT u.request,d.state,d.active FROM lab_drill_undo_requests u
		JOIN lab_drills d ON d.id=u.retry_id WHERE u.source_id=? AND u.request_id=?`, id, step.RequestID).Scan(&request, &state, &active)
	if err == nil {
		if request != string(raw) {
			return DrillView{}, ErrConflict
		}
		var prior DrillView
		err = json.Unmarshal([]byte(state), &prior)
		if err == nil && !active && prior.Feedback == nil {
			return DrillView{}, ErrConflict
		}
		return prior, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return DrillView{}, err
	}

	prefix := "drill:undo:" + id + ":"
	scope := DrillStart{RequestID: prefix + step.RequestID, Mode: "retry"}
	retry, err := findUndoRetry(ctx, tx, promptID, prefix, scope, step.DiscardRetryID, view)
	if err != nil {
		return DrillView{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO lab_drill_undo_requests(source_id,request_id,retry_id,request)
		VALUES(?,?,?,?)`, id, step.RequestID, retry.ID, string(raw))
	return retry, err
}

func findUndoRetry(ctx context.Context, tx *sql.Tx, promptID, prefix string, scope DrillStart, discardID string, view DrillView) (DrillView, error) {
	// Older releases keyed the first undo request directly on the retry.
	prior, err := scanDrill(tx.QueryRowContext(ctx, "SELECT "+drillColumns+" FROM lab_drills WHERE start_id=?", scope.RequestID))
	if err == nil {
		if prior.discarded() {
			return DrillView{}, ErrConflict
		}
		return prior.view, nil
	}
	if !errors.Is(err, ErrNotFound) {
		return DrillView{}, err
	}
	prior, err = scanDrill(tx.QueryRowContext(ctx, "SELECT "+drillColumns+
		" FROM lab_drills WHERE moment_id=? AND mode='retry' AND active=1", promptID))
	if err == nil {
		if strings.HasPrefix(prior.startID, prefix) {
			return prior.view, nil
		}
		if prior.view.ID != discardID {
			return DrillView{}, &RetryInProgress{ID: prior.view.ID}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE lab_drills SET active=0 WHERE id=?", discardID); err != nil {
			return DrillView{}, err
		}
	} else if !errors.Is(err, ErrNotFound) {
		return DrillView{}, err
	}
	view.Version, view.Feedback = 0, nil
	if err := insertDrill(ctx, tx, promptID, scope, &view); err != nil {
		return DrillView{}, err
	}
	return view, nil
}

func updateDrill(ctx context.Context, tx *sql.Tx, view DrillView, step DrillStep) error {
	raw, err := json.Marshal(view)
	if err != nil {
		return err
	}
	request, err := json.Marshal(step)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE lab_drills SET state=?,last_request=?,active=? WHERE id=?",
		string(raw), string(request), view.Feedback == nil, view.ID)
	return err
}
