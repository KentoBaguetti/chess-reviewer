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
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/api"
	"chesslab/internal/classification"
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
}

func NewHTTP(store *Store, games *sqlite.Store, manager *jobs.Manager, analysisJobs *AnalysisJobs) *HTTP {
	return &HTTP{store: store, games: games, jobs: manager, analysis: analysisJobs,
		coach: coaching.Templates{}, backup: NewBackup(store, games, RecoveryDirectory(games.Path()))}
}

func (h *HTTP) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+api.Prefix+"/games/{id}/analysis", h.startAnalysis)
	mux.HandleFunc("GET "+api.Prefix+"/games/{id}/analysis", h.graph)
	mux.HandleFunc("GET "+api.Prefix+"/games/{id}/review", h.review)
	mux.HandleFunc("POST "+api.Prefix+"/review/explore", h.exploreMove)
	mux.HandleFunc("GET "+api.Prefix+"/games/{id}/review/summary", h.reviewSummary)
	mux.HandleFunc("POST "+api.Prefix+"/games/{id}/review/complete", h.completeReview)
	mux.HandleFunc("PATCH "+api.Prefix+"/moments/{id}", h.editMoment)
	mux.HandleFunc("GET "+api.Prefix+"/prompts/{id}", h.prompt)
	mux.HandleFunc("POST "+api.Prefix+"/prompts/{id}/attempts", h.submit)
	mux.HandleFunc("POST "+api.Prefix+"/prompts/{id}/drills", h.startDrill)
	mux.HandleFunc("POST "+api.Prefix+"/prompts/{id}/drills/{drillId}/steps", h.stepDrill)
	mux.HandleFunc("GET "+api.Prefix+"/prompts/{id}/attempts/{attemptId}/feedback", h.feedback)
	mux.HandleFunc("POST "+api.Prefix+"/exercises", h.saveExercise)
	mux.HandleFunc("GET "+api.Prefix+"/exercises", h.exercises)
	mux.HandleFunc("GET "+api.Prefix+"/practice/due", h.due)
	mux.HandleFunc("GET "+api.Prefix+"/practice/set", h.practiceSet)
	mux.HandleFunc("GET "+api.Prefix+"/openings/games", h.openingGames)
	mux.HandleFunc("POST "+api.Prefix+"/openings/evaluate", h.evaluateOpening)
	mux.HandleFunc("POST "+api.Prefix+"/play", h.startPlay)
	mux.HandleFunc("GET "+api.Prefix+"/play/{id}", h.getPlay)
	mux.HandleFunc("POST "+api.Prefix+"/play/{id}/turns", h.turnPlay)
	mux.HandleFunc("GET "+api.Prefix+"/progress/rapid", h.rapid)
	mux.HandleFunc("GET "+api.Prefix+"/backup", h.export)
	mux.HandleFunc("POST "+api.Prefix+"/restore/preview", h.preview)
	mux.HandleFunc("POST "+api.Prefix+"/restore", h.restore)
}

// Handler coordinates restore with HTTP mutations across both sets of routes.
func (h *HTTP) Handler(server *api.Server) http.Handler {
	guarded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// Match the route just as ServeMux does, including escaped paths.
			_, pattern := server.Mux.Handler(r)
			if pattern != "POST "+api.Prefix+"/restore" && pattern != "POST "+api.Prefix+"/restore/preview" {
				h.backup.gate.RLock()
				defer h.backup.gate.RUnlock()
			}
		}
		server.Mux.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.ServeChecked(w, r, guarded)
	})
}

func write(w http.ResponseWriter, value any, err error) {
	if err == nil {
		api.WriteJSON(w, http.StatusOK, value)
		return
	}
	var failure *jobs.Failure
	var retry *RetryInProgress
	switch {
	case errors.Is(err, ErrNotFound):
		api.WriteError(w, http.StatusNotFound, "not_found", "This resource was not found.", false)
	case errors.Is(err, ErrConflict):
		api.WriteError(w, http.StatusConflict, "conflict", "This state has changed. Reload and try again.", false)
	case errors.Is(err, ErrInvalidBackup):
		api.WriteError(w, http.StatusBadRequest, "invalid_backup", "This file is not a valid Chess Lab backup.", false)
	case errors.Is(err, ErrDrillUnavailable):
		api.WriteError(w, http.StatusConflict, "drill_unavailable", "This position has a one-move exercise.", false)
	case errors.Is(err, ErrDrillAtStart):
		api.WriteError(w, http.StatusBadRequest, "drill_at_start", "There are no moves to take back yet.", false)
	case errors.Is(err, errOpeningFEN):
		api.WriteError(w, http.StatusBadRequest, "invalid_fen", "Choose a valid chess position.", false)
	case errors.Is(err, errPlayRating):
		api.WriteError(w, http.StatusBadRequest, "player_rating_required", "Enter your rating to set Stockfish’s difficulty.", false)
	case errors.Is(err, errPlayTerminal):
		api.WriteError(w, http.StatusConflict, "position_finished", "Choose an earlier position. This position is already game over.", false)
	case errors.Is(err, errPlayPosition):
		api.WriteError(w, http.StatusBadRequest, "invalid_play_position", "Choose a position from the source game.", false)
	case errors.Is(err, errPlayEngine):
		slog.Warn("stockfish play", "error", err)
		api.WriteError(w, http.StatusServiceUnavailable, "play_engine_unavailable", "Stockfish couldn’t play from this position. Check the engine and try again.", true)
	case errors.Is(err, analysis.ErrIllegalMove):
		api.WriteError(w, http.StatusBadRequest, "illegal_move", "Choose a legal move in this position.", false)
	case errors.As(err, &retry):
		api.WriteJSON(w, http.StatusConflict, struct {
			jobs.Failure
			RetryID string `json:"retryId"`
		}{jobs.Failure{Code: "retry_in_progress", Message: retry.Error()}, retry.ID})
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
	raw, _, err := h.store.Analysis(r.Context(), r.PathValue("id"))
	var graph analysisGraph
	if err == nil {
		err = json.Unmarshal(raw, &graph)
	}
	write(w, graph, err)
}

func (h *HTTP) reviewSummary(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.ReviewSummary(r.Context(), r.PathValue("id"), r.URL.Query().Get("reveal") == "true")
	write(w, value, err)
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
	return validAttemptScope(input.RequestID, input.Mode, input.DueOccurrenceID) &&
		validAction(input.Action, input.Move)
}

func validAttemptScope(requestID, mode, occurrenceID string) bool {
	if !validRequestID(requestID) || len(occurrenceID) > 128 {
		return false
	}
	if mode != "review" && mode != "scheduled" && mode != "retry" {
		return false
	}
	return (mode == "scheduled") == (occurrenceID != "")
}

func validRequestID(id string) bool {
	return len(id) > 0 && len(id) <= 128 && !strings.HasPrefix(id, "drill:")
}

func validAction(action, move string) bool {
	return (action == "move" && validMove.MatchString(move)) || (action == "reveal" && move == "")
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
	feedback, err := h.store.RecordAttempt(ctx, promptID, input, zone, h.explain(evidence, verdict))
	write(w, feedback, err)
}

func (h *HTTP) explain(evidence analysis.Evidence, verdict string) Feedback {
	explanation := h.coach.Explain(evidence)
	result := classification.Classify(evidence)
	return Feedback{
		Classification: &result, Verdict: verdict, PlayedLine: explanation.PlayedLine, PlayedSAN: explanation.PlayedSAN,
		ReplySource: explanation.ReplySource, BetterLine: explanation.BetterLine, BetterSAN: explanation.BetterSAN,
		Explanation: explanation.Explanation,
	}
}

func (h *HTTP) startDrill(w http.ResponseWriter, r *http.Request) {
	var input DrillStart
	if !api.Decode(w, r, &input) {
		return
	}
	if !validAttemptScope(input.RequestID, input.Mode, input.DueOccurrenceID) ||
		len(input.ResumeRetryID) > 128 || (input.ResumeRetryID != "" && input.Mode != "retry") {
		api.WriteError(w, http.StatusBadRequest, "invalid_drill", "Start a drill with a valid request ID and practice mode.", false)
		return
	}
	zone, err := h.zone(r.Context())
	if err != nil {
		write(w, nil, err)
		return
	}
	view, err := h.store.StartDrill(r.Context(), r.PathValue("id"), input, zone)
	write(w, view, err)
}

func (h *HTTP) stepDrill(w http.ResponseWriter, r *http.Request) {
	var input DrillStep
	if !api.Decode(w, r, &input) {
		return
	}
	undo := input.Action == "undo" && input.Move == ""
	if !validRequestID(input.RequestID) || input.Version < 0 || len(input.DueOccurrenceID) > 128 ||
		len(input.DiscardRetryID) > 128 ||
		(!undo && (input.DiscardRetryID != "" || !validAction(input.Action, input.Move))) {
		api.WriteError(w, http.StatusBadRequest, "invalid_drill_step", "Submit a move, reveal, or undo with the current drill version.", false)
		return
	}
	ctx, promptID, id := r.Context(), r.PathValue("id"), r.PathValue("drillId")
	if undo {
		zone, err := h.zone(ctx)
		if err != nil {
			write(w, nil, err)
			return
		}
		view, err := h.store.undoDrill(ctx, promptID, id, input, zone)
		write(w, view, err)
		return
	}
	current, repeated, err := readDrill(ctx, h.store.db, promptID, id, input)
	if err != nil || repeated {
		write(w, current.view, err)
		return
	}
	zone, err := h.zone(ctx)
	if err != nil {
		write(w, nil, err)
		return
	}
	evidence, err := h.store.drillEvidence(ctx, h.store.db, promptID, current.mode, current.occurrenceID, zone)
	if err != nil {
		if errors.Is(err, ErrConflict) {
			latest, wasRepeated, _ := readDrill(ctx, h.store.db, promptID, id, input)
			if wasRepeated {
				write(w, latest.view, nil)
				return
			}
		}
		write(w, nil, err)
		return
	}
	turn := analysis.DrillTurn{Verdict: "revealed", Message: "You revealed the answer before finishing the goal."}
	if input.Action == "move" {
		gradeCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		defer cancel()
		turn, err = h.analysis.analyzer.PlayTurn(gradeCtx, evidence, current.view.Goal, current.view.Line, current.view.FEN, input.Move)
		if errors.Is(err, analysis.ErrIllegalMove) {
			write(w, nil, err)
			return
		}
		if err != nil {
			slog.Warn("unable to verify play-it-out move", "error", err)
			api.WriteError(w, http.StatusServiceUnavailable, "drill_engine_unavailable", "Stockfish couldn’t verify this move. Retry from the same position.", true)
			return
		}
	}
	var feedback Feedback
	if turn.Verdict != "" {
		feedback = h.explain(evidence, turn.Verdict)
		feedback.Explanation = turn.Message + " " + feedback.Explanation
	}
	view, err := h.store.advanceDrill(ctx, promptID, id, input, zone, turn, feedback)
	write(w, view, err)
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
	write(w, list[SavedExercise]{items}, err)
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

func (h *HTTP) practiceSet(w http.ResponseWriter, r *http.Request) {
	zone, err := h.zone(r.Context())
	if err != nil {
		write(w, nil, err)
		return
	}
	value, err := h.store.PracticeSet(r.Context(), zone)
	write(w, value, err)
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
	report, err := h.store.Rapid(r.Context(), size, r.URL.Query().Get("baselineEnd"))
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
