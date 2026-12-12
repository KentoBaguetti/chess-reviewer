package workflow

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("resource not found")
	ErrConflict = errors.New("the requested state has changed")
)

type Store struct {
	db  *sql.DB
	now func() time.Time
}

func NewStore(db *sql.DB, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, now: now}
}

func (s *Store) Migrate(ctx context.Context, apply func(context.Context, int, string) error) error {
	if err := apply(ctx, 2, strings.Join(workflowSchema, ";\n")); err != nil {
		return err
	}
	if err := apply(ctx, 4, drillSchema); err != nil {
		return err
	}
	if err := apply(ctx, 5, drillUndoSchema); err != nil {
		return err
	}
	if err := apply(ctx, 6, playSchema); err != nil {
		return err
	}
	return apply(ctx, 7, openingPlaySchema)
}

var workflowSchema = []string{
	`CREATE TABLE IF NOT EXISTS lab_analysis (
		game_id TEXT PRIMARY KEY REFERENCES games(id) ON DELETE CASCADE,
		revision TEXT NOT NULL,
		player_color TEXT NOT NULL,
		graph TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS lab_checkpoints (
		cache_key TEXT PRIMARY KEY,
		result TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS lab_moments (
		id TEXT PRIMARY KEY,
		game_id TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
		revision TEXT NOT NULL,
		ply INTEGER NOT NULL CHECK (ply >= 0),
		fen TEXT NOT NULL,
		side TEXT NOT NULL CHECK (side IN ('white','black')),
		evidence TEXT NOT NULL,
		theme TEXT,
		useful INTEGER CHECK (useful IN (0, 1)),
		skip_reason TEXT,
		UNIQUE (game_id, revision, ply)
	)`,
	`CREATE TABLE IF NOT EXISTS lab_exercises (
		id TEXT PRIMARY KEY,
		moment_id TEXT NOT NULL UNIQUE REFERENCES lab_moments(id),
		due_date TEXT NOT NULL,
		step INTEGER NOT NULL CHECK (step BETWEEN 0 AND 3),
		occurrence_id TEXT NOT NULL UNIQUE
	)`,
	`CREATE TABLE IF NOT EXISTS lab_attempts (
		id TEXT PRIMARY KEY,
		request_id TEXT NOT NULL UNIQUE,
		moment_id TEXT NOT NULL REFERENCES lab_moments(id),
		mode TEXT NOT NULL CHECK (mode IN ('review','scheduled','retry')),
		occurrence_id TEXT,
		consumes_occurrence INTEGER NOT NULL CHECK (consumes_occurrence IN (0, 1)),
		request TEXT NOT NULL,
		response TEXT NOT NULL,
		created_at TEXT NOT NULL,
		CHECK ((mode = 'scheduled') = (occurrence_id IS NOT NULL))
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS lab_one_graded_attempt
		ON lab_attempts(occurrence_id) WHERE mode = 'scheduled' AND consumes_occurrence = 1`,
	`CREATE INDEX IF NOT EXISTS lab_due_date ON lab_exercises(due_date, id)`,
	`CREATE INDEX IF NOT EXISTS lab_review_attempts ON lab_attempts(moment_id, mode, created_at, id)`,
}

func newID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes[:]), nil
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

type AnalysisMoment struct {
	Ply      int
	FEN      string
	Side     string
	Evidence json.RawMessage
}

func (s *Store) Checkpoint(ctx context.Context, key string) (json.RawMessage, error) {
	var result string
	err := s.db.QueryRowContext(ctx, "SELECT result FROM lab_checkpoints WHERE cache_key=?", key).Scan(&result)
	return json.RawMessage(result), notFound(err)
}

func (s *Store) SaveCheckpoint(ctx context.Context, key string, result json.RawMessage) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO lab_checkpoints(cache_key,result) VALUES (?,?)
		ON CONFLICT(cache_key) DO UPDATE SET result=excluded.result`, key, string(result))
	return err
}

func (s *Store) Analysis(ctx context.Context, gameID string) (json.RawMessage, string, error) {
	var graph, revision string
	err := s.db.QueryRowContext(ctx, `SELECT a.graph,a.revision FROM lab_analysis a
		JOIN games g ON g.id=a.game_id AND g.player_color=a.player_color WHERE a.game_id=?`, gameID).Scan(&graph, &revision)
	return json.RawMessage(graph), revision, notFound(err)
}

func (s *Store) SaveAnalysis(ctx context.Context, gameID, revision, playerColor string, graph json.RawMessage, moments []AnalysisMoment) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var currentColor sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT player_color FROM games WHERE id=?", gameID).Scan(&currentColor); err != nil {
		return notFound(err)
	}
	if !currentColor.Valid || currentColor.String != playerColor {
		return ErrConflict
	}

	result, err := tx.ExecContext(ctx, `INSERT INTO lab_analysis(game_id,revision,player_color,graph) VALUES (?,?,?,?)
		ON CONFLICT(game_id) DO UPDATE SET revision=excluded.revision,player_color=excluded.player_color,graph=excluded.graph
		WHERE lab_analysis.revision<>excluded.revision`, gameID, revision, playerColor, string(graph))
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return tx.Commit()
	}
	for _, moment := range moments {
		id, err := newID()
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO lab_moments(id,game_id,revision,ply,fen,side,evidence)
			VALUES (?,?,?,?,?,?,?) ON CONFLICT(game_id,revision,ply) DO NOTHING`,
			id, gameID, revision, moment.Ply, moment.FEN, moment.Side, string(moment.Evidence)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE games SET review_status='unreviewed' WHERE id=?`, gameID); err != nil {
		return err
	}
	return tx.Commit()
}
