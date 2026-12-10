package workflow

import (
	"context"
	"encoding/json"
	"errors"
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

type DrillSummary struct {
	Goal analysis.DrillGoal `json:"goal"`
	Line []game.Move        `json:"line"`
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
}

type DrillStep struct {
	RequestID       string `json:"requestId"`
	Version         int    `json:"version"`
	Action          string `json:"action"`
	Move            string `json:"move,omitempty"`
	DueOccurrenceID string `json:"dueOccurrenceId,omitempty"`
}

type drillRow struct {
	promptID, mode, occurrenceID string
	view                         DrillView
	last                         *DrillStep
}

const drillColumns = "moment_id,mode,occurrence_id,state,last_request"

func scanDrill(row scanner) (drillRow, error) {
	var result drillRow
	var state string
	var last *string
	if err := row.Scan(&result.promptID, &result.mode, &result.occurrenceID, &state, &last); err != nil {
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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DrillView{}, err
	}
	defer tx.Rollback()
	prior, err := scanDrill(tx.QueryRowContext(ctx, "SELECT "+drillColumns+" FROM lab_drills WHERE start_id=?", input.RequestID))
	if err == nil {
		if prior.promptID != promptID || prior.mode != input.Mode || prior.occurrenceID != input.DueOccurrenceID {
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
	id, err := newID()
	if err != nil {
		return DrillView{}, err
	}
	view := DrillView{ID: id, FEN: evidence.FEN, DrillSummary: DrillSummary{Goal: goal, Line: []game.Move{}}}
	raw, err := json.Marshal(view)
	if err != nil {
		return DrillView{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO lab_drills(id,moment_id,start_id,mode,occurrence_id,active,state)
		VALUES(?,?,?,?,?,1,?)`, id, promptID, input.RequestID, input.Mode, input.DueOccurrenceID, string(raw))
	if err != nil {
		return DrillView{}, err
	}
	return view, tx.Commit()
}

func readDrill(ctx context.Context, db querier, promptID, id string, step DrillStep) (drillRow, bool, error) {
	current, err := scanDrill(db.QueryRowContext(ctx, "SELECT "+drillColumns+
		" FROM lab_drills WHERE id=? AND moment_id=? AND occurrence_id=?", id, promptID, step.DueOccurrenceID))
	if err != nil {
		return current, false, err
	}
	if current.last != nil && current.last.RequestID == step.RequestID {
		if *current.last != step {
			return current, false, ErrConflict
		}
		return current, true, nil
	}
	if current.view.Feedback != nil || current.view.Version != step.Version {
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
		feedback.Drill = &view.DrillSummary
		submission := Submission{RequestID: "drill:" + id, Mode: current.mode, Action: step.Action, Move: step.Move, DueOccurrenceID: current.occurrenceID}
		saved, err := s.recordAttempt(ctx, tx, promptID, submission, zone, feedback)
		if err != nil {
			return DrillView{}, err
		}
		view.Feedback = &saved
	}
	raw, err := json.Marshal(view)
	if err != nil {
		return DrillView{}, err
	}
	request, err := json.Marshal(step)
	if err != nil {
		return DrillView{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE lab_drills SET state=?,last_request=?,active=? WHERE id=?",
		string(raw), string(request), view.Feedback == nil, id); err != nil {
		return DrillView{}, err
	}
	return view, tx.Commit()
}
