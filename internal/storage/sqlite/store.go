package sqlite

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"chesslab/internal/game"
)

var (
	ErrNotFound = errors.New("resource not found")
	ErrConflict = errors.New("conflicting resource state")
)

type Store struct {
	db   *sql.DB
	path string
}

func Open(ctx context.Context, directory string) (*Store, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(directory, "chesslab.sqlite3")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open data file: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	return openStore(ctx, path)
}

// OpenMemory creates a private database with the production schema and constraints.
func OpenMemory(ctx context.Context) (*Store, error) { return openStore(ctx, ":memory:") }

// SnapshotReader opens an independent WAL reader. The caller must close it.
func (s *Store) SnapshotReader() *sql.DB {
	return sql.OpenDB(connector{path: s.path, readOnly: true})
}

func openStore(ctx context.Context, path string) (*Store, error) {
	db := sql.OpenDB(connector{path: path})
	// SQLite supports only one writer. A single pooled connection also makes
	// consistent transactions straightforward and keeps per-connection settings.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	store := &Store{db: db, path: path}
	if err := store.initialize(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("initialize data file: %w", err)
	}
	return store, nil
}

func (s *Store) DB() *sql.DB  { return s.db }
func (s *Store) Path() string { return s.path }
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) initialize(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "PRAGMA journal_mode = WAL"); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY);
	`); err != nil {
		return err
	}
	if err := s.Migrate(ctx, 1, initialSchema); err != nil {
		return err
	}
	return s.Migrate(ctx, 3, "ALTER TABLE games ADD COLUMN time_control TEXT;")
}

// Migrate runs a numbered migration once and records its version in the same transaction.
func (s *Store) Migrate(ctx context.Context, version int, schema string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var installed int
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = ?)
	`, version).Scan(&installed); err != nil {
		return err
	}
	if installed == 0 {
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return fmt.Errorf("migration %d: %w", version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES (?)", version); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const initialSchema = `
CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
CREATE TABLE games (
    id TEXT PRIMARY KEY,
    white TEXT NOT NULL,
    black TEXT NOT NULL,
    result TEXT NOT NULL CHECK (result IN ('1-0', '0-1', '1/2-1/2')),
    player_color TEXT CHECK (player_color IN ('white', 'black')),
    played_at TEXT,
    time_class TEXT,
    rated INTEGER CHECK (rated IN (0, 1)),
    white_rating INTEGER,
    black_rating INTEGER,
    source TEXT NOT NULL,
    source_key TEXT,
    fingerprint TEXT NOT NULL,
    date_key TEXT NOT NULL,
    review_status TEXT NOT NULL DEFAULT 'unreviewed' CHECK (review_status IN ('unreviewed', 'in_progress', 'complete')),
    initial_fen TEXT NOT NULL,
    moves_json TEXT NOT NULL,
    pgn TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE UNIQUE INDEX games_source_key ON games(source_key) WHERE source_key IS NOT NULL;
CREATE INDEX games_fingerprint ON games(fingerprint);
CREATE INDEX games_order ON games(played_at DESC, created_at DESC);
CREATE TABLE jobs (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    job_key TEXT NOT NULL,
    game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
    state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'completed', 'failed', 'cancelled')),
    completed INTEGER NOT NULL DEFAULT 0,
    total INTEGER NOT NULL DEFAULT 0,
    phase TEXT NOT NULL DEFAULT 'queued',
    error_json TEXT,
    counts_json TEXT,
    input_json TEXT NOT NULL,
    checkpoint_json TEXT,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX jobs_active_key ON jobs(kind, job_key) WHERE state IN ('queued', 'running');
CREATE INDEX jobs_claim ON jobs(state, created_at);
`

const gameColumns = `id, white, black, result, player_color, played_at, time_class, rated, white_rating,
	black_rating, source, source_key, fingerprint, date_key, review_status, initial_fen, moves_json, pgn, time_control`

type scanner interface{ Scan(...any) error }

func scanGame(row scanner) (game.Game, error) {
	var g game.Game
	var playedAt *string
	var sourceKey *string
	var moves string
	err := row.Scan(&g.ID, &g.White, &g.Black, &g.Result, &g.PlayerColor, &playedAt,
		&g.TimeClass, &g.Rated, &g.WhiteRating, &g.BlackRating, &g.Source, &sourceKey,
		&g.Fingerprint, &g.DateKey, &g.ReviewStatus, &g.InitialFEN, &moves, &g.PGN, &g.TimeControl)
	if errors.Is(err, sql.ErrNoRows) {
		return g, ErrNotFound
	}
	if err != nil {
		return g, err
	}
	if playedAt != nil {
		instant, err := time.Parse(time.RFC3339Nano, *playedAt)
		if err != nil {
			return g, fmt.Errorf("invalid stored game timestamp: %w", err)
		}
		g.PlayedAt = &instant
	}
	if sourceKey != nil {
		g.SourceKey = *sourceKey
	}
	if err := json.Unmarshal([]byte(moves), &g.Moves); err != nil {
		return g, err
	}
	g.AssignColor(g.PlayerColor)
	return g, nil
}

func (s *Store) GetGame(ctx context.Context, id string) (game.Game, error) {
	return scanGame(s.db.QueryRowContext(ctx, "SELECT "+gameColumns+" FROM games WHERE id = ?", id))
}

type GameFilter struct {
	PlayerColor, Result, From, To string
	Source                        string
	ReviewStatus                  string
}

func (s *Store) ListGames(ctx context.Context, limit, offset int, filter GameFilter) ([]game.Summary, int, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	var total int
	const where = ` FROM games WHERE (?1 IS NULL OR source = ?1) AND (?2 IS NULL OR review_status = ?2)
 AND (?3 IS NULL OR player_color = ?3)
 AND (?4 IS NULL OR ?4 = CASE
 WHEN result='1/2-1/2' THEN 'draw'
 WHEN player_color IS NULL OR result NOT IN ('1-0','0-1') THEN 'unknown'
 WHEN (player_color='white')=(result='1-0') THEN 'win' ELSE 'loss' END)
 AND (?5 IS NULL OR COALESCE(substr(played_at,1,10),NULLIF(date_key,'')) >= ?5)
 AND (?6 IS NULL OR COALESCE(substr(played_at,1,10),NULLIF(date_key,'')) <= ?6)`
	args := []any{nullString(filter.Source), nullString(filter.ReviewStatus), nullString(filter.PlayerColor), nullString(filter.Result), nullString(filter.From), nullString(filter.To)}
	if err := tx.QueryRowContext(ctx, "SELECT count(*)"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, white, black, result, player_color, played_at, time_class, rated, white_rating, black_rating, source, review_status, time_control`+where+`
		ORDER BY COALESCE(played_at, NULLIF(date_key, ''), created_at) DESC, created_at DESC, id DESC LIMIT ?7 OFFSET ?8`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]game.Summary, 0)
	for rows.Next() {
		var g game.Game
		var playedAt *string
		err := rows.Scan(&g.ID, &g.White, &g.Black, &g.Result, &g.PlayerColor, &playedAt,
			&g.TimeClass, &g.Rated, &g.WhiteRating, &g.BlackRating, &g.Source, &g.ReviewStatus, &g.TimeControl)
		if err != nil {
			return nil, 0, err
		}
		if playedAt != nil {
			instant, err := time.Parse(time.RFC3339Nano, *playedAt)
			if err != nil {
				return nil, 0, err
			}
			g.PlayedAt = &instant
		}
		g.AssignColor(g.PlayerColor)
		items = append(items, g.Summary)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Store) AddGame(ctx context.Context, incoming game.Game) (game.Game, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return game.Game{}, false, err
	}
	defer tx.Rollback()
	existing, err := findDuplicate(ctx, tx, incoming)
	switch {
	case err == nil:
		if err := mergeGame(ctx, tx, &existing, incoming); err != nil {
			return game.Game{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return game.Game{}, false, err
		}
		return existing, true, nil
	case !errors.Is(err, ErrNotFound):
		return game.Game{}, false, err
	}
	incoming.ID, err = NewID()
	if err != nil {
		return game.Game{}, false, err
	}
	moves, err := json.Marshal(incoming.Moves)
	if err != nil {
		return game.Game{}, false, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO games (`+gameColumns+`, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		incoming.ID, incoming.White, incoming.Black, incoming.Result, incoming.PlayerColor,
		incoming.PlayedAt, incoming.TimeClass, incoming.Rated, incoming.WhiteRating, incoming.BlackRating,
		incoming.Source, nullString(incoming.SourceKey), incoming.Fingerprint, incoming.DateKey,
		incoming.ReviewStatus, incoming.InitialFEN, string(moves), incoming.PGN, incoming.TimeControl, time.Now().UTC())
	if err != nil {
		return game.Game{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return game.Game{}, false, err
	}
	return incoming, false, nil
}

func findDuplicate(ctx context.Context, tx *sql.Tx, incoming game.Game) (game.Game, error) {
	if incoming.SourceKey != "" {
		existing, err := scanGame(tx.QueryRowContext(ctx, "SELECT "+gameColumns+" FROM games WHERE source_key = ?", incoming.SourceKey))
		if err == nil {
			if !sameSourceGame(existing, incoming) {
				return game.Game{}, fmt.Errorf("%w: game link matches a different game", ErrConflict)
			}
			return existing, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return game.Game{}, err
		}
	}

	rows, err := tx.QueryContext(ctx, "SELECT "+gameColumns+" FROM games WHERE fingerprint = ?", incoming.Fingerprint)
	if err != nil {
		return game.Game{}, err
	}
	defer rows.Close()
	var matched game.Game
	for rows.Next() {
		existing, err := scanGame(rows)
		if err != nil {
			return game.Game{}, err
		}
		if incoming.SourceKey != "" && existing.SourceKey != "" && incoming.SourceKey != existing.SourceKey {
			continue
		}
		if incoming.DateKey != "" && existing.DateKey != "" && incoming.DateKey != existing.DateKey {
			continue
		}
		if incoming.PlayedAt != nil && existing.PlayedAt != nil && !incoming.PlayedAt.Equal(*existing.PlayedAt) {
			continue
		}
		if matched.ID != "" {
			return game.Game{}, fmt.Errorf("%w: more than one game matches this PGN", ErrConflict)
		}
		matched = existing
	}
	if err := rows.Err(); err != nil {
		return game.Game{}, err
	}
	if matched.ID == "" {
		return game.Game{}, ErrNotFound
	}
	return matched, nil
}

func sameSourceGame(a, b game.Game) bool {
	compatibleNames := func(left, right string) bool {
		return left == "?" || right == "?" || strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
	}
	if a.InitialFEN != b.InitialFEN || a.Result != b.Result || len(a.Moves) != len(b.Moves) ||
		!compatibleNames(a.White, b.White) || !compatibleNames(a.Black, b.Black) {
		return false
	}
	for index, move := range a.Moves {
		if move.UCI != b.Moves[index].UCI {
			return false
		}
	}
	return true
}

func mergeGame(ctx context.Context, tx *sql.Tx, existing *game.Game, incoming game.Game) error {
	if existing.SourceKey == "" {
		existing.SourceKey = incoming.SourceKey
	}
	if existing.DateKey == "" {
		existing.DateKey = incoming.DateKey
	}
	if existing.PlayedAt == nil {
		existing.PlayedAt = incoming.PlayedAt
	}
	if existing.PlayerColor == nil {
		existing.PlayerColor = incoming.PlayerColor
	}
	if existing.White == "?" || existing.Black == "?" {
		existing.UsePlayerNames(incoming.White, incoming.Black)
	}
	if incoming.Source == "chesscom" {
		existing.Source = incoming.Source
		existing.TimeClass = incoming.TimeClass
		existing.Rated = incoming.Rated
	}
	if incoming.TimeControl != nil && (existing.TimeControl == nil || incoming.Source == "chesscom") {
		existing.TimeControl = incoming.TimeControl
	}
	if existing.WhiteRating == nil {
		existing.WhiteRating = incoming.WhiteRating
	}
	if existing.BlackRating == nil {
		existing.BlackRating = incoming.BlackRating
	}
	existing.AssignColor(existing.PlayerColor)
	_, err := tx.ExecContext(ctx, `
		UPDATE games SET source_key = ?, date_key = ?, played_at = ?, player_color = ?, source = ?, white = ?, black = ?, fingerprint = ?,
			time_class = ?, rated = ?, white_rating = ?, black_rating = ?, time_control = ?
		WHERE id = ?`,
		nullString(existing.SourceKey), existing.DateKey, existing.PlayedAt, existing.PlayerColor, existing.Source,
		existing.White, existing.Black, existing.Fingerprint,
		existing.TimeClass, existing.Rated, existing.WhiteRating, existing.BlackRating, existing.TimeControl, existing.ID)
	return err
}

func (s *Store) UpdatePlayerColor(ctx context.Context, id, color string) (game.Game, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return game.Game{}, err
	}
	defer tx.Rollback()
	g, err := scanGame(tx.QueryRowContext(ctx, "SELECT "+gameColumns+" FROM games WHERE id = ?", id))
	if err != nil {
		return game.Game{}, err
	}
	if g.PlayerColor == nil || *g.PlayerColor != color {
		_, err := tx.ExecContext(ctx, "UPDATE games SET player_color = ?, review_status = 'unreviewed' WHERE id = ?", color, id)
		if err != nil {
			return game.Game{}, err
		}
		g.AssignColor(&color)
		g.ReviewStatus = "unreviewed"
	}
	if err := tx.Commit(); err != nil {
		return game.Game{}, err
	}
	return g, nil
}

func (s *Store) Settings(ctx context.Context) (timezone, username string, err error) {
	rows, err := s.db.QueryContext(ctx, "SELECT key, value FROM settings")
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return "", "", err
		}
		switch key {
		case "timezone":
			timezone = value
		case "username":
			username = value
		}
	}
	return timezone, username, rows.Err()
}

func (s *Store) SetSettings(ctx context.Context, timezone, username *string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, value := range map[string]*string{"timezone": timezone, "username": username} {
		if value == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, *value); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func NewID() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", fmt.Errorf("generate identifier: %w", err)
	}
	return hex.EncodeToString(random[:]), nil
}

func nullString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
