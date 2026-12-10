package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/api"
	"chesslab/internal/coaching"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
)

type HTTP struct {
	store    *Store
	games    *sqlite.Store
	jobs     *jobs.Manager
	analysis *AnalysisJobs
	coach    coaching.Provider
	backup   *Backup
	gate     sync.RWMutex
}

func NewHTTP(store *Store, games *sqlite.Store, manager *jobs.Manager, analysisJobs *AnalysisJobs) *HTTP {
	return &HTTP{store: store, games: games, jobs: manager, analysis: analysisJobs,
		coach: coaching.Templates{}, backup: NewBackup(store, RecoveryDirectory(games.Path()))}
}

func (h *HTTP) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+api.Prefix+"/games/{id}/analysis", h.startAnalysis)
	mux.HandleFunc("GET "+api.Prefix+"/games/{id}/analysis", h.graph)
	mux.HandleFunc("GET "+api.Prefix+"/games/{id}/review", h.review)
	mux.HandleFunc("POST "+api.Prefix+"/games/{id}/review/complete", h.completeReview)
	mux.HandleFunc("PATCH "+api.Prefix+"/moments/{id}", h.editMoment)
	mux.HandleFunc("GET "+api.Prefix+"/prompts/{id}", h.prompt)
	mux.HandleFunc("POST "+api.Prefix+"/prompts/{id}/attempts", h.submit)
	mux.HandleFunc("GET "+api.Prefix+"/prompts/{id}/attempts/{attemptId}/feedback", h.feedback)
	mux.HandleFunc("POST "+api.Prefix+"/exercises", h.saveExercise)
	mux.HandleFunc("GET "+api.Prefix+"/exercises", h.exercises)
	mux.HandleFunc("GET "+api.Prefix+"/practice/due", h.due)
	mux.HandleFunc("GET "+api.Prefix+"/progress/rapid", h.rapid)
	mux.HandleFunc("GET "+api.Prefix+"/backup", h.export)
	mux.HandleFunc("POST "+api.Prefix+"/restore/preview", h.preview)
	mux.HandleFunc("POST "+api.Prefix+"/restore", h.restore)
}

// Handler coordinates restore with HTTP mutations across both sets of routes.
func (h *HTTP) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Method == http.MethodPost && r.URL.Path == api.Prefix+"/restore" {
				h.gate.Lock()
				defer h.gate.Unlock()
			} else {
				h.gate.RLock()
				defer h.gate.RUnlock()
			}
		}
		next.ServeHTTP(w, r)
	})
}

func write(w http.ResponseWriter, value any, err error) {
	if err == nil {
		api.WriteJSON(w, http.StatusOK, value)
		return
	}
	var failure *jobs.Failure
	switch {
	case errors.Is(err, ErrNotFound):
		api.WriteError(w, http.StatusNotFound, "not_found", "This resource was not found.", false)
	case errors.Is(err, ErrConflict):
		api.WriteError(w, http.StatusConflict, "conflict", "This state has changed. Reload and try again.", false)
	case errors.Is(err, ErrInvalidBackup):
		api.WriteError(w, http.StatusBadRequest, "invalid_backup", "This file is not a valid Chess Lab backup.", false)
	case errors.Is(err, analysis.ErrIllegalMove):
		api.WriteError(w, http.StatusBadRequest, "illegal_move", "Choose a legal move in this position.", false)
	case errors.As(err, &failure):
		status := http.StatusConflict
		if failure.Retryable {
			status = http.StatusServiceUnavailable
		}
		api.WriteError(w, status, failure.Code, failure.Message, failure.Retryable)
	default:
		api.StoreError(w, err)
	}
}

func (h *HTTP) startAnalysis(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	job, err := h.analysis.Submit(ctx, h.jobs, r.PathValue("id"))
	if err != nil {
		write(w, nil, err)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, struct {
		JobID string `json:"jobId"`
	}{job.ID})
}

func (h *HTTP) graph(w http.ResponseWriter, r *http.Request) {
	graph, _, err := h.store.Analysis(r.Context(), r.PathValue("id"))
	write(w, graph, err)
}

func (h *HTTP) review(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.Review(r.Context(), r.PathValue("id"))
	write(w, value, err)
}

func (h *HTTP) completeReview(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.CompleteReview(r.Context(), r.PathValue("id"))
	write(w, value, err)
}

func (h *HTTP) editMoment(w http.ResponseWriter, r *http.Request) {
	var input MomentEdit
	if !api.Decode(w, r, &input) {
		return
	}
	for _, field := range []*Field[string]{&input.Theme, &input.SkipReason} {
		if field.Value != nil {
			text := strings.TrimSpace(*field.Value)
			if len(text) > 250 {
				api.WriteError(w, http.StatusBadRequest, "invalid_moment", "Use at most 250 characters.", false)
				return
			}
			field.Value = nil
			if text != "" {
				field.Value = &text
			}
		}
	}
	moment, err := h.store.EditMoment(r.Context(), r.PathValue("id"), input)
	write(w, moment, err)
}

func (h *HTTP) prompt(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.Prompt(r.Context(), r.PathValue("id"))
	write(w, value, err)
}

func (h *HTTP) feedback(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.Feedback(r.Context(), r.PathValue("id"), r.PathValue("attemptId"), r.URL.Query().Get("dueOccurrenceId"))
	write(w, value, err)
}

func (h *HTTP) zone(ctx context.Context) (*time.Location, error) {
	timezone, _, err := h.games.Settings(ctx)
	if err != nil {
		return nil, err
	}
	if timezone == "" {
		return time.Local, nil
	}
	return time.LoadLocation(timezone)
}

var validMove = regexp.MustCompile(`^[a-h][1-8][a-h][1-8][qrbn]?$`)

func validSubmission(input Submission) bool {
	if len(input.RequestID) == 0 || len(input.RequestID) > 128 || len(input.DueOccurrenceID) > 128 {
		return false
	}
	if input.Mode != "review" && input.Mode != "scheduled" && input.Mode != "retry" {
		return false
	}
	if (input.Mode == "scheduled") != (input.DueOccurrenceID != "") {
		return false
	}
	return (input.Action == "move" && validMove.MatchString(input.Move)) ||
		(input.Action == "reveal" && input.Move == "")
}

func (h *HTTP) submit(w http.ResponseWriter, r *http.Request) {
	var input Submission
	if !api.Decode(w, r, &input) {
		return
	}
	if !validSubmission(input) {
		api.WriteError(w, http.StatusBadRequest, "invalid_attempt", "Submit a move or reveal with a valid request ID and practice mode.", false)
		return
	}
	ctx, promptID := r.Context(), r.PathValue("id")
	prior, err := h.store.PriorAttempt(ctx, promptID, input)
	if !errors.Is(err, ErrNotFound) {
		write(w, prior, err)
		return
	}
	zone, err := h.zone(ctx)
	if err != nil {
		write(w, nil, err)
		return
	}
	raw, err := h.store.Evidence(ctx, promptID, input, zone)
	if err != nil {
		// An identical in-flight request might have finished after our lookup.
		if errors.Is(err, ErrConflict) {
			prior, lookupErr := h.store.PriorAttempt(ctx, promptID, input)
			if !errors.Is(lookupErr, ErrNotFound) {
				write(w, prior, lookupErr)
				return
			}
		}
		write(w, nil, err)
		return
	}
	var evidence analysis.Evidence
	if err := json.Unmarshal(raw, &evidence); err != nil {
		write(w, nil, err)
		return
	}
	verdict := "revealed"
	if input.Action == "move" {
		gradeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		verdict, err = h.analysis.analyzer.Grade(gradeCtx, evidence, input.Move)
		cancel()
		if errors.Is(err, analysis.ErrIllegalMove) {
			write(w, nil, err)
			return
		}
		if err != nil {
			slog.Warn("unable to verify chess lab attempt", "error", err)
			verdict = analysis.Ungraded
		}
	}
	explanation := h.coach.Explain(evidence)
	feedback, err := h.store.RecordAttempt(ctx, promptID, input, zone, Feedback{
		Verdict: verdict, PlayedLine: explanation.PlayedLine, PlayedSAN: explanation.PlayedSAN,
		ReplySource: explanation.ReplySource, BetterLine: explanation.BetterLine, BetterSAN: explanation.BetterSAN,
		Explanation: explanation.Explanation,
	})
	write(w, feedback, err)
}

func (h *HTTP) saveExercise(w http.ResponseWriter, r *http.Request) {
	var input struct {
		MomentID string `json:"momentId"`
	}
	if !api.Decode(w, r, &input) {
		return
	}
	if input.MomentID == "" {
		api.WriteError(w, http.StatusBadRequest, "invalid_exercise", "Choose a reviewed moment to save.", false)
		return
	}
	zone, err := h.zone(r.Context())
	if err != nil {
		write(w, nil, err)
		return
	}
	value, err := h.store.SaveExercise(r.Context(), input.MomentID, zone)
	write(w, value, err)
}

type list[T any] struct {
	Items []T `json:"items"`
}

func (h *HTTP) exercises(w http.ResponseWriter, r *http.Request) {
	items, err := h.store.Exercises(r.Context())
	write(w, list[Exercise]{items}, err)
}

func (h *HTTP) due(w http.ResponseWriter, r *http.Request) {
	zone, err := h.zone(r.Context())
	if err != nil {
		write(w, nil, err)
		return
	}
	items, err := h.store.Due(r.Context(), zone)
	write(w, list[DuePrompt]{items}, err)
}

func (h *HTTP) rapid(w http.ResponseWriter, r *http.Request) {
	size := 10
	if raw := r.URL.Query().Get("window"); raw != "" {
		var err error
		size, err = strconv.Atoi(raw)
		if err != nil || size < 1 || size > 50 {
			api.WriteError(w, http.StatusBadRequest, "invalid_window", "Choose a window of 1 to 50 games.", false)
			return
		}
	}
	report, err := h.store.Rapid(r.Context(), size)
	write(w, report, err)
}

func (h *HTTP) export(w http.ResponseWriter, r *http.Request) {
	snapshot, err := h.backup.Export(r.Context())
	if err == nil {
		w.Header().Set("Content-Disposition", `attachment; filename="chess-lab-backup.json"`)
	}
	write(w, snapshot, err)
}

func backupBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil && media == "application/json" {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, BackupLimit))
		if err == nil {
			return raw, true
		}
	}
	api.WriteError(w, http.StatusBadRequest, "invalid_backup", "Send a JSON backup file smaller than 64 MiB.", false)
	return nil, false
}

func (h *HTTP) preview(w http.ResponseWriter, r *http.Request) {
	raw, ok := backupBody(w, r)
	if !ok {
		return
	}
	preview, err := h.backup.Preview(r.Context(), raw)
	write(w, preview, err)
}

func (h *HTTP) restore(w http.ResponseWriter, r *http.Request) {
	raw, ok := backupBody(w, r)
	if !ok {
		return
	}
	value, err := h.backup.Restore(r.Context(), r.Header.Get("X-Restore-Token"), raw, h.jobs.Pause)
	write(w, struct {
		Counts map[string]int `json:"counts"`
	}{value}, err)
}
