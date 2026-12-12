package workflow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"chesslab/internal/storage/sqlite"
)

var ErrInvalidBackup = errors.New("invalid Chess Lab backup")

const BackupLimit = 64 << 20

type Snapshot struct {
	Version int                `json:"version"`
	Data    map[string][][]any `json:"data"`
}

type RestorePreview struct {
	Token  string         `json:"token"`
	Counts map[string]int `json:"counts"`
}

type Backup struct {
	store      *Store
	directory  string
	games      *sqlite.Store
	gate       sync.RWMutex
	mu         sync.Mutex
	previews   []previewToken
	generation uint64
}

type previewToken struct {
	token   string
	digest  [sha256.Size]byte
	expires time.Time
}

func NewBackup(store *Store, games *sqlite.Store, directory string) *Backup {
	return &Backup{store: store, games: games, directory: directory}
}

type snapshotTable struct {
	name    string
	columns string
}

// The order matters for foreign key checks on restore.
var snapshotTables = []snapshotTable{
	{"settings", "key,value"},
	{"games", "id,white,black,result,player_color,played_at,time_class,rated,white_rating,black_rating,source,source_key,fingerprint,date_key,review_status,initial_fen,moves_json,pgn,created_at,time_control"},
	{"jobs", "id,kind,job_key,game_id,state,completed,total,phase,error_json,counts_json,input_json,checkpoint_json,created_at,updated_at"},
	{"lab_analysis", "game_id,revision,player_color,graph"},
	{"lab_checkpoints", "cache_key,result"},
	{"lab_moments", "id,game_id,revision,ply,fen,side,evidence,theme,useful,skip_reason"},
	{"lab_exercises", "id,moment_id,due_date,step,occurrence_id"},
	{"lab_attempts", "id,request_id,moment_id,mode,occurrence_id,consumes_occurrence,request,response,created_at"},
	{"lab_drills", "id,moment_id,start_id,mode,occurrence_id,active,state,last_request"},
	{"lab_drill_undo_requests", "source_id,request_id,retry_id,request"},
	{"lab_play_games", "id,start_id,game_id,start_request,state,last_request"},
}

var snapshotIntegerFields = map[string][]string{
	"games":         {"rated", "white_rating", "black_rating"},
	"jobs":          {"completed", "total"},
	"lab_moments":   {"ply", "useful"},
	"lab_exercises": {"step"},
	"lab_attempts":  {"consumes_occurrence"},
	"lab_drills":    {"active"},
}

func readSnapshot(ctx context.Context, tx *sql.Tx) (Snapshot, error) {
	backup := Snapshot{Version: 4, Data: make(map[string][][]any, len(snapshotTables))}
	for _, table := range snapshotTables {
		data, err := readTable(ctx, tx, table)
		if err != nil {
			return Snapshot{}, err
		}
		backup.Data[table.name] = data
	}
	return backup, nil
}

func readTable(ctx context.Context, tx *sql.Tx, table snapshotTable) ([][]any, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+table.columns+" FROM "+table.name+" ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := [][]any{}
	size := strings.Count(table.columns, ",") + 1
	for rows.Next() {
		values := make([]any, size)
		targets := make([]any, size)
		for i := range targets {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		result = append(result, values)
	}
	return result, rows.Err()
}

func (b *Backup) Export(ctx context.Context) (Snapshot, error) {
	reader := b.games.SnapshotReader()
	defer reader.Close()
	tx, err := reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	return readSnapshot(ctx, tx)
}

func decodeSnapshot(raw []byte) (Snapshot, error) {
	var snapshot Snapshot
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&snapshot); err != nil {
		return snapshot, ErrInvalidBackup
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return snapshot, ErrInvalidBackup
	}
	if snapshot.Version < 1 || snapshot.Version > 4 || snapshot.Data == nil {
		return snapshot, ErrInvalidBackup
	}
	if _, exists := snapshot.Data["lab_drills"]; snapshot.Version == 1 && !exists {
		snapshot.Data["lab_drills"] = [][]any{}
	}
	if _, exists := snapshot.Data["lab_drill_undo_requests"]; snapshot.Version < 3 && !exists {
		snapshot.Data["lab_drill_undo_requests"] = [][]any{}
	}
	if _, exists := snapshot.Data["lab_play_games"]; snapshot.Version < 4 && !exists {
		snapshot.Data["lab_play_games"] = [][]any{}
	}
	if len(snapshot.Data) != len(snapshotTables) {
		return snapshot, ErrInvalidBackup
	}
	for _, table := range snapshotTables {
		rows, exists := snapshot.Data[table.name]
		if !exists || rows == nil {
			return snapshot, ErrInvalidBackup
		}
		columns := strings.Split(table.columns, ",")
		for rowIndex, row := range rows {
			if table.name == "games" && len(row) == len(columns)-1 {
				// The first snapshot format predates the optional time control.
				row = append(row, nil)
				rows[rowIndex] = row
			}
			if len(row) != len(columns) {
				return snapshot, ErrInvalidBackup
			}
			for i, value := range row {
				integer := slices.Contains(snapshotIntegerFields[table.name], columns[i])
				switch value := value.(type) {
				case nil:
				case string:
					if integer {
						return snapshot, ErrInvalidBackup
					}
				case json.Number:
					number, err := strconv.ParseInt(string(value), 10, 64)
					if err != nil || !integer {
						return snapshot, ErrInvalidBackup
					}
					row[i] = number
				default:
					return snapshot, ErrInvalidBackup
				}
			}
		}
	}
	if err := validateSnapshotContent(snapshot); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

func validateSnapshotContent(snapshot Snapshot) error {
	jsonFields := map[string][]string{
		"games": {"moves_json"}, "jobs": {"error_json", "counts_json", "input_json", "checkpoint_json"},
		"lab_analysis": {"graph"}, "lab_checkpoints": {"result"}, "lab_moments": {"evidence"},
		"lab_attempts": {"request", "response"}, "lab_drills": {"state", "last_request"},
		"lab_drill_undo_requests": {"request"},
		"lab_play_games":          {"start_request", "state", "last_request"},
	}
	for _, table := range snapshotTables {
		columns := strings.Split(table.columns, ",")
		for _, field := range jsonFields[table.name] {
			index := slices.Index(columns, field)
			for _, row := range snapshot.Data[table.name] {
				if row[index] == nil {
					continue
				}
				value, ok := row[index].(string)
				if !ok || !json.Valid([]byte(value)) {
					return ErrInvalidBackup
				}
			}
		}
	}
	for _, setting := range snapshot.Data["settings"] {
		if setting[0] == "timezone" {
			name, ok := setting[1].(string)
			if !ok || name == "" {
				return ErrInvalidBackup
			}
			if _, err := time.LoadLocation(name); err != nil {
				return ErrInvalidBackup
			}
		}
	}
	return nil
}

func counts(snapshot Snapshot) map[string]int {
	return map[string]int{
		"games": len(snapshot.Data["games"]), "jobs": len(snapshot.Data["jobs"]),
		"moments": len(snapshot.Data["lab_moments"]), "exercises": len(snapshot.Data["lab_exercises"]),
		"attempts": len(snapshot.Data["lab_attempts"]),
	}
}

func replaceSnapshot(ctx context.Context, tx *sql.Tx, snapshot Snapshot) error {
	for i := len(snapshotTables) - 1; i >= 0; i-- {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+snapshotTables[i].name); err != nil {
			return err
		}
	}
	for _, table := range snapshotTables {
		size := strings.Count(table.columns, ",")
		query := "INSERT INTO " + table.name + "(" + table.columns + ") VALUES (?" + strings.Repeat(",?", size) + ")"
		for _, row := range snapshot.Data[table.name] {
			if _, err := tx.ExecContext(ctx, query, row...); err != nil {
				return fmt.Errorf("%w: %s contains an invalid row", ErrInvalidBackup, table.name)
			}
		}
	}
	// The old service cannot resume an in-memory search after a restore.
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET state='queued',phase='queued' WHERE state='running'`); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		return ErrInvalidBackup
	}
	return rows.Err()
}

func (b *Backup) Preview(ctx context.Context, raw []byte) (RestorePreview, error) {
	b.mu.Lock()
	generation := b.generation
	b.mu.Unlock()
	snapshot, err := decodeSnapshot(raw)
	if err != nil {
		return RestorePreview{}, err
	}
	scratch, err := sqlite.OpenMemory(ctx)
	if err != nil {
		return RestorePreview{}, err
	}
	defer scratch.Close()
	if err = b.store.Migrate(ctx, scratch.Migrate); err != nil {
		return RestorePreview{}, err
	}
	tx, err := scratch.DB().BeginTx(ctx, nil)
	if err != nil {
		return RestorePreview{}, err
	}
	defer tx.Rollback()
	if err = replaceSnapshot(ctx, tx, snapshot); err != nil {
		return RestorePreview{}, err
	}
	token, err := newID()
	if err != nil {
		return RestorePreview{}, err
	}
	digest := sha256.Sum256(raw)
	b.mu.Lock()
	defer b.mu.Unlock()
	if generation != b.generation {
		return RestorePreview{}, ErrConflict
	}
	// Allow previews in multiple tabs without retaining uploaded data.
	if len(b.previews) == 16 {
		b.previews = b.previews[1:]
	}
	b.previews = append(b.previews, previewToken{token, digest, time.Now().Add(10 * time.Minute)})
	return RestorePreview{Token: token, Counts: counts(snapshot)}, nil
}

func (b *Backup) valid(token string, digest [sha256.Size]byte) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range b.previews {
		if token == p.token && digest == p.digest && time.Now().Before(p.expires) {
			return true
		}
	}
	return false
}

func (b *Backup) Restore(ctx context.Context, token string, raw []byte, pause func(context.Context) (func(), error)) (map[string]int, error) {
	digest := sha256.Sum256(raw)
	if !b.valid(token, digest) {
		return nil, ErrConflict
	}
	snapshot, err := decodeSnapshot(raw)
	if err != nil {
		return nil, err
	}
	b.gate.Lock()
	defer b.gate.Unlock()
	// Another restore may have consumed the preview while we waited.
	if !b.valid(token, digest) {
		return nil, ErrConflict
	}
	resume, err := pause(ctx)
	if err != nil {
		return nil, err
	}
	defer resume()
	tx, err := b.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	original, err := readSnapshot(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := b.writeRecovery(original); err != nil {
		return nil, err
	}
	if err := replaceSnapshot(ctx, tx, snapshot); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	b.mu.Lock()
	b.previews = nil
	b.generation++
	b.mu.Unlock()
	return counts(snapshot), nil
}

func (b *Backup) writeRecovery(snapshot Snapshot) error {
	if err := os.MkdirAll(b.directory, 0o700); err != nil {
		return err
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	file, err := os.CreateTemp(b.directory, "before-restore-"+stamp+"-*.json")
	if err != nil {
		return err
	}
	defer file.Close()
	if err := json.NewEncoder(file).Encode(snapshot); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	return file.Close()
}

func RecoveryDirectory(databasePath string) string {
	return filepath.Join(filepath.Dir(databasePath), "restore-recovery")
}
