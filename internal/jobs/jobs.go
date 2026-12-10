package jobs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"chesslab/internal/storage/sqlite"
)

type Counts struct {
	Imported int `json:"imported"`
	Existing int `json:"existing"`
	Skipped  int `json:"skipped"`
	Failed   int `json:"failed"`
}

type Failure struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

func (f *Failure) Error() string { return f.Message }

type Job struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	State      string          `json:"state"`
	GameID     *string         `json:"gameId"`
	Completed  int             `json:"completed"`
	Total      int             `json:"total"`
	Phase      string          `json:"phase"`
	Error      *Failure        `json:"error"`
	Counts     *Counts         `json:"counts"`
	Input      json.RawMessage `json:"-"`
	Checkpoint json.RawMessage `json:"-"`
}

type Runner func(context.Context, Job, *Reporter) error

type Manager struct {
	db      *sql.DB
	runners map[string]Runner
	wake    chan struct{}

	mu          sync.Mutex
	cancel      context.CancelFunc
	paused      bool
	activeID    string
	activeAbort context.CancelFunc
	activeDone  chan struct{}
	done        chan struct{}
}

func NewManager(db *sql.DB) *Manager {
	return &Manager{
		db:      db,
		runners: make(map[string]Runner),
		wake:    make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
}

// Register sets up a runner before the service starts.
func (m *Manager) Register(kind string, runner Runner) { m.runners[kind] = runner }

func (m *Manager) Start(parent context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return errors.New("job manager has already started")
	}
	if _, err := m.db.ExecContext(parent, `
		UPDATE jobs SET state = 'queued', phase = 'queued' WHERE state = 'running'`); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	go m.worker(ctx)
	return nil
}

func (m *Manager) Close(ctx context.Context) error {
	m.mu.Lock()
	cancel := m.cancel
	m.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-m.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Pause prevents claims and waits for an interrupted runner to release its
// resources. The returned function resumes work after database maintenance.
func (m *Manager) Pause(ctx context.Context) (resume func(), err error) {
	m.mu.Lock()
	if m.paused {
		m.mu.Unlock()
		return nil, fmt.Errorf("%w: jobs are already paused", sqlite.ErrConflict)
	}
	m.paused = true
	activeDone := m.activeDone
	if m.activeAbort != nil {
		_, err := m.db.ExecContext(ctx, `
			UPDATE jobs SET state = 'queued', phase = 'queued', updated_at = ?
			WHERE id = ? AND state = 'running'`, time.Now().UTC(), m.activeID)
		if err != nil {
			m.paused = false
			m.mu.Unlock()
			return nil, err
		}
		m.activeAbort()
	}
	m.mu.Unlock()
	var once sync.Once
	resume = func() {
		once.Do(func() {
			m.mu.Lock()
			m.paused = false
			m.mu.Unlock()
			m.signal()
		})
	}
	if activeDone != nil {
		select {
		case <-activeDone:
		case <-ctx.Done():
			resume()
			return nil, ctx.Err()
		}
	}
	return resume, nil
}

const jobColumns = `id, kind, state, game_id, completed, total, phase,
	error_json, counts_json, input_json, checkpoint_json`

type scanner interface{ Scan(...any) error }

func scanJob(row scanner) (Job, error) {
	var job Job
	var failure, counts, checkpoint *string
	var input string
	err := row.Scan(&job.ID, &job.Kind, &job.State, &job.GameID, &job.Completed, &job.Total, &job.Phase,
		&failure, &counts, &input, &checkpoint)
	if errors.Is(err, sql.ErrNoRows) {
		return job, sqlite.ErrNotFound
	}
	if err != nil {
		return job, err
	}
	if failure != nil {
		if err := json.Unmarshal([]byte(*failure), &job.Error); err != nil {
			return job, err
		}
	}
	if counts != nil {
		if err := json.Unmarshal([]byte(*counts), &job.Counts); err != nil {
			return job, err
		}
	}
	job.Input = json.RawMessage(input)
	if checkpoint != nil {
		job.Checkpoint = json.RawMessage(*checkpoint)
	}
	return job, nil
}

func (m *Manager) Get(ctx context.Context, id string) (Job, error) {
	return scanJob(m.db.QueryRowContext(ctx, "SELECT "+jobColumns+" FROM jobs WHERE id = ?", id))
}

func (m *Manager) List(ctx context.Context) ([]Job, error) {
	rows, err := m.db.QueryContext(ctx, "SELECT "+jobColumns+" FROM jobs ORDER BY updated_at DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := make([]Job, 0)
	for rows.Next() {
		record, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, rows.Err()
}

func (m *Manager) Submit(ctx context.Context, kind, key string, gameID *string, input json.RawMessage, reuseCompleted bool) (Job, error) {
	if m.runners[kind] == nil || key == "" || !json.Valid(input) {
		return Job{}, errors.New("invalid job request")
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback()
	job, err := scanJob(tx.QueryRowContext(ctx, `
		SELECT `+jobColumns+` FROM jobs WHERE kind = ? AND job_key = ?
		ORDER BY state IN ('queued', 'running') DESC, updated_at DESC LIMIT 1`, kind, key))
	now := time.Now().UTC()
	switch {
	case errors.Is(err, sqlite.ErrNotFound) || (err == nil && job.State == "completed" && !reuseCompleted):
		id, err := sqlite.NewID()
		if err != nil {
			return Job{}, err
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO jobs (id, kind, job_key, game_id, state, input_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'queued', ?, ?, ?)`, id, kind, key, gameID, string(input), now, now)
		if err != nil {
			return Job{}, err
		}
		job = Job{ID: id, Kind: kind, State: "queued", GameID: gameID, Phase: "queued", Input: input}
	case err != nil:
		return Job{}, err
	case job.State == "cancelled" || job.State == "failed":
		if _, err := tx.ExecContext(ctx, `
			UPDATE jobs SET state = 'queued', phase = 'queued', error_json = NULL, updated_at = ? WHERE id = ?
		`, now, job.ID); err != nil {
			return Job{}, err
		}
		job.State, job.Phase, job.Error = "queued", "queued", nil
	}
	if err := tx.Commit(); err != nil {
		return Job{}, err
	}
	m.signal()
	return job, nil
}

func (m *Manager) Cancel(ctx context.Context, id string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, err := m.db.ExecContext(ctx, `
		UPDATE jobs SET state = 'cancelled', phase = 'cancelled', updated_at = ?
		WHERE id = ? AND state IN ('queued', 'running')`, time.Now().UTC(), id)
	if err != nil {
		return Job{}, err
	}
	if m.activeID == id && m.activeAbort != nil {
		m.activeAbort()
	}
	return m.Get(ctx, id)
}

func (m *Manager) signal() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Wake asks the service to check the queue again after a database restore.
func (m *Manager) Wake() { m.signal() }

func (m *Manager) worker(ctx context.Context) {
	defer close(m.done)
	for ctx.Err() == nil {
		job, jobCtx, err := m.beginWork(ctx)
		switch {
		case errors.Is(err, sqlite.ErrNotFound):
			select {
			case <-ctx.Done():
			case <-m.wake:
			}
		case err != nil:
			if ctx.Err() != nil {
				return
			}
			slog.Error("claim chess lab job", "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
		default:
			m.run(ctx, jobCtx, job)
		}
	}
}

// The same lock brackets claiming and cancellation so an explicitly cancelled
// job cannot slip through the gap before its cancellation function exists.
func (m *Manager) beginWork(ctx context.Context) (Job, context.Context, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paused {
		return Job{}, nil, sqlite.ErrNotFound
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, nil, err
	}
	defer tx.Rollback()
	job, err := scanJob(tx.QueryRowContext(ctx, `
		SELECT `+jobColumns+` FROM jobs WHERE state = 'queued' ORDER BY created_at, id LIMIT 1`))
	if err != nil {
		return Job{}, nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE jobs SET state = 'running', phase = 'starting', updated_at = ? WHERE id = ?
	`, time.Now().UTC(), job.ID); err != nil {
		return Job{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return Job{}, nil, err
	}
	job.State, job.Phase = "running", "starting"
	jobCtx, cancel := context.WithCancel(ctx)
	m.activeID, m.activeAbort = job.ID, cancel
	m.activeDone = make(chan struct{})
	return job, jobCtx, nil
}

func (m *Manager) run(serviceCtx, jobCtx context.Context, job Job) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.activeAbort()
		close(m.activeDone)
		m.activeID, m.activeAbort, m.activeDone = "", nil, nil
	}()
	run := m.runners[job.Kind]
	var err error
	if run == nil {
		err = &Failure{Code: "unsupported_job", Message: "This job type is unavailable."}
	} else {
		err = run(jobCtx, job, &Reporter{db: m.db, id: job.ID})
	}
	if serviceCtx.Err() != nil || jobCtx.Err() != nil {
		// Explicit cancellations are already stored. On shutdown the next
		// service instance requeues this job with its existing checkpoint.
		return
	}
	state := "completed"
	var failureJSON *string
	if err != nil {
		state = "failed"
		var failure *Failure
		if !errors.As(err, &failure) {
			slog.Error("chess lab job failed", "kind", job.Kind, "job_id", job.ID, "error", err)
			failure = &Failure{Code: "job_failed", Message: "The job could not finish.", Retryable: true}
		}
		encoded, _ := json.Marshal(failure)
		value := string(encoded)
		failureJSON = &value
	}
	_, err = m.db.ExecContext(serviceCtx, `
		UPDATE jobs SET state = ?, phase = ?, error_json = ?, updated_at = ?
		WHERE id = ? AND state = 'running'`, state, state, failureJSON, time.Now().UTC(), job.ID)
	if err != nil && serviceCtx.Err() == nil {
		slog.Error("finish chess lab job", "job_id", job.ID, "error", err)
	}
}

type Reporter struct {
	db *sql.DB
	id string
}

func (r *Reporter) Update(ctx context.Context, completed, total int, phase string, counts *Counts) error {
	if completed < 0 || total < 0 || completed > total || phase == "" {
		return errors.New("invalid job progress")
	}
	var countsJSON *string
	if counts != nil {
		encoded, _ := json.Marshal(counts)
		value := string(encoded)
		countsJSON = &value
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET completed = ?, total = ?, phase = ?, counts_json = COALESCE(?, counts_json), updated_at = ?
		WHERE id = ? AND state = 'running'`, completed, total, phase, countsJSON, time.Now().UTC(), r.id)
	return updated(result, err)
}

func (r *Reporter) Checkpoint(ctx context.Context, data json.RawMessage) error {
	if !json.Valid(data) {
		return errors.New("invalid job checkpoint")
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET checkpoint_json = ?, updated_at = ? WHERE id = ? AND state = 'running'
	`, string(data), time.Now().UTC(), r.id)
	return updated(result, err)
}

func updated(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return fmt.Errorf("%w: job is no longer running", sqlite.ErrConflict)
	}
	return nil
}
