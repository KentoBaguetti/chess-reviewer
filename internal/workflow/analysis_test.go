package workflow_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/api"
	"chesslab/internal/engine"
	"chesslab/internal/game"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
	"chesslab/internal/workflow"
)

type analysisTestEngine struct {
	blocked     chan struct{}
	resume      chan struct{}
	blockedOnce atomic.Bool
	firstScans  atomic.Int32
	unavailable bool
}

func (e *analysisTestEngine) Probe(context.Context) (string, error) {
	if e.unavailable {
		return "", errors.New("engine unavailable")
	}
	return "M2 fixture engine", nil
}

func (e *analysisTestEngine) Search(ctx context.Context, request engine.Request) (engine.Result, error) {
	profile := analysis.DefaultProfile()
	if request.Depth == profile.ScanDepth && len(request.Moves) == 0 {
		e.firstScans.Add(1)
	}
	if e.blocked != nil && len(request.Moves) == 1 && e.blockedOnce.CompareAndSwap(false, true) {
		close(e.blocked)
		select {
		case <-ctx.Done():
			return engine.Result{}, ctx.Err()
		case <-e.resume:
		}
	}

	// Use the real chess rules to provide legal continuations for all graph positions.
	board, err := game.ParseFEN(request.InitialFEN)
	if err != nil {
		return engine.Result{}, err
	}
	for _, uci := range request.Moves {
		board, err = board.PlayUCI(uci)
		if err != nil {
			return engine.Result{}, err
		}
	}
	line := engine.Line{Rank: 1, Depth: request.Depth, Score: engine.Score{WDL: &engine.WDL{Draws: 1000}}}
	switch {
	case len(request.SearchMoves) != 0:
		if request.SearchMoves[0] != "e1d1" {
			return engine.Result{}, fmt.Errorf("unexpected restricted search %q", request.SearchMoves)
		}
		line.Moves = []string{"e1d1", "g7g6"}
	case len(request.Moves) == 0:
		mate := 1
		line.Moves = []string{"e1e8"}
		line.Score.Mate, line.Score.WDL = &mate, &engine.WDL{Wins: 1000}
	default:
		line.Moves = board.LegalMoves()[:1]
	}
	return engine.Result{Name: "M2 fixture engine", BestMove: line.Moves[0], Lines: []engine.Line{line}}, nil
}

func openAnalysisTestServer(t *testing.T, directory string, evaluator analysis.Engine) (http.Handler, func()) {
	t.Helper()
	storage, err := sqlite.Open(t.Context(), directory)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = storage.Close() })

	workflows := workflow.NewStore(storage.DB(), nil)
	if err := workflows.Migrate(t.Context(), storage.Migrate); err != nil {
		t.Fatal(err)
	}
	manager := jobs.NewManager(storage.DB())
	analysisJobs := workflow.NewAnalysisJobs(workflows, storage, evaluator)
	manager.Register("analysis", analysisJobs.Run)
	if err := manager.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	var once sync.Once
	closeServer := func() {
		once.Do(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := manager.Close(ctx); err != nil {
				t.Error(err)
			}
			if err := storage.Close(); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(closeServer)

	server := api.New(storage, manager, api.Config{Version: "test", EngineAvailable: true})
	routes := workflow.NewHTTP(workflows, storage, manager, analysisJobs)
	routes.Register(server.Mux)
	return routes.Handler(server), closeServer
}

func analysisRequest[T any](t *testing.T, handler http.Handler, method, route string, body any, wantStatus int) T {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), method, "http://localhost"+api.Prefix+route, bytes.NewReader(payload))
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != wantStatus {
		t.Fatalf("%s %s: got %d, want %d: %s", method, route, w.Code, wantStatus, w.Body.String())
	}
	var result T
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("%s %s: decode response: %v", method, route, err)
	}
	return result
}

func importAnalysisFixture(t *testing.T, handler http.Handler) string {
	t.Helper()
	fixture, err := os.ReadFile("../../api/fixtures/forced-mate.pgn")
	if err != nil {
		t.Fatal(err)
	}
	result := analysisRequest[struct {
		GameID string `json:"gameId"`
	}](t, handler, http.MethodPost, "/imports/pgn", map[string]string{
		"pgn": string(fixture), "playerColor": "white",
	}, http.StatusOK)
	if result.GameID == "" {
		t.Fatal("PGN import returned an empty ID")
	}
	return result.GameID
}

func startAnalysisRequest(t *testing.T, handler http.Handler, route string) string {
	t.Helper()
	result := analysisRequest[struct {
		JobID string `json:"jobId"`
	}](t, handler, http.MethodPost, route, nil, http.StatusAccepted)
	if result.JobID == "" {
		t.Fatal("analysis request returned an empty job ID")
	}
	return result.JobID
}

func TestAnalysisJobRestartsFromPersistedCheckpoint(t *testing.T) {
	directory := t.TempDir()
	evaluator := &analysisTestEngine{blocked: make(chan struct{})}
	handler, closeServer := openAnalysisTestServer(t, directory, evaluator)
	gameID := importAnalysisFixture(t, handler)
	gameRoute := "/games/" + gameID
	analysisRoute := gameRoute + "/analysis"
	jobID := startAnalysisRequest(t, handler, analysisRoute)
	jobRoute := "/jobs/" + jobID

	wait, limit := context.WithTimeout(t.Context(), 5*time.Second)
	defer limit()
	select {
	case <-evaluator.blocked:
	case <-wait.Done():
		t.Fatal("analysis did not enter its second position search")
	}

	active := analysisRequest[jobs.Job](t, handler, http.MethodGet, jobRoute, nil, http.StatusOK)
	if active.State != "running" || active.Completed != 1 || active.GameID == nil || *active.GameID != gameID {
		t.Fatalf("unexpected active job: %+v", active)
	}
	if duplicate := startAnalysisRequest(t, handler, analysisRoute); duplicate != jobID {
		t.Fatalf("active job was duplicated: %q and %q", jobID, duplicate)
	}
	cancelled := analysisRequest[jobs.Job](t, handler, http.MethodPost, jobRoute+"/cancel", nil, http.StatusOK)
	if cancelled.State != "cancelled" {
		t.Fatalf("cancel returned %+v", cancelled)
	}
	analysisRequest[map[string]any](t, handler, http.MethodGet, analysisRoute, nil, http.StatusNotFound)

	closeServer()
	handler, _ = openAnalysisTestServer(t, directory, evaluator)
	if resumed := startAnalysisRequest(t, handler, analysisRoute); resumed != jobID {
		t.Fatalf("cancelled job resumed with a different identity: %q and %q", jobID, resumed)
	}
	completed := waitForAnalysis(t, handler, jobRoute)
	// Five scanned positions, one verified mistake and one strength candidate.
	if completed.Completed != completed.Total || completed.Total != 7 {
		t.Fatalf("unexpected analysis progress: %+v", completed)
	}
	if count := evaluator.firstScans.Load(); count != 1 {
		t.Fatalf("the checkpoint did not preserve the first position: %d searches", count)
	}

	graph := analysisRequest[struct {
		GameID      string           `json:"gameId"`
		Perspective string           `json:"perspective"`
		Points      []analysis.Point `json:"points"`
	}](t, handler, http.MethodGet, analysisRoute, nil, http.StatusOK)
	if graph.GameID != gameID || graph.Perspective != "white" || len(graph.Points) != 5 ||
		graph.Points[0].Ply != 0 || graph.Points[0].Mate == nil || *graph.Points[0].Mate != 1 {
		t.Fatalf("unexpected graph after restart: %+v", graph)
	}

	review := analysisRequest[workflow.Review](t, handler, http.MethodGet, gameRoute+"/review", nil, http.StatusOK)
	if len(review.Moments) != 1 || review.Moments[0].Ply != graph.Points[0].Ply || review.Moments[0].PromptID == "" {
		t.Fatalf("turning point does not match the graph: %+v", review)
	}
	if reused := startAnalysisRequest(t, handler, analysisRoute); reused != jobID {
		t.Fatalf("a completed matching analysis was duplicated: %q and %q", jobID, reused)
	}

	analysisRequest[game.Game](t, handler, http.MethodPatch, gameRoute, map[string]string{"playerColor": "black"}, http.StatusOK)
	analysisRequest[map[string]any](t, handler, http.MethodGet, analysisRoute, nil, http.StatusNotFound)
	revisedID := startAnalysisRequest(t, handler, analysisRoute)
	if revisedID == jobID {
		t.Fatal("changing player color reused the previous analysis job")
	}
	waitForAnalysis(t, handler, "/jobs/"+revisedID)
	review = analysisRequest[workflow.Review](t, handler, http.MethodGet, gameRoute+"/review", nil, http.StatusOK)
	if len(review.Moments) != 0 {
		t.Fatalf("White's turning point was shown in Black's review: %+v", review)
	}
}

func waitForAnalysis(t *testing.T, handler http.Handler, route string) jobs.Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		job := analysisRequest[jobs.Job](t, handler, http.MethodGet, route, nil, http.StatusOK)
		switch job.State {
		case "completed":
			return job
		case "failed", "cancelled":
			t.Fatalf("analysis reached %s: %+v", job.State, job.Error)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("analysis did not finish: %+v", job)
		}
	}
}

func TestAnalysisEngineUnavailableIsRetryable(t *testing.T) {
	handler, _ := openAnalysisTestServer(t, t.TempDir(), &analysisTestEngine{unavailable: true})
	gameID := importAnalysisFixture(t, handler)
	failure := analysisRequest[jobs.Failure](t, handler, http.MethodPost, "/games/"+gameID+"/analysis", nil, http.StatusServiceUnavailable)
	if failure.Code != "engine_unavailable" || !failure.Retryable {
		t.Fatalf("unexpected engine availability response: %+v", failure)
	}
}

func TestAnalysisColorChangesBeforeSave(t *testing.T) {
	e := &analysisTestEngine{blocked: make(chan struct{}), resume: make(chan struct{})}
	handler, _ := openAnalysisTestServer(t, t.TempDir(), e)
	route := "/games/" + importAnalysisFixture(t, handler)
	id := startAnalysisRequest(t, handler, route+"/analysis")
	timeout := time.After(5 * time.Second)
	select {
	case <-e.blocked:
	case <-timeout:
		t.Fatal("search did not start")
	}
	analysisRequest[game.Game](t, handler, http.MethodPatch, route, map[string]string{"playerColor": "black"}, http.StatusOK)
	close(e.resume)
	for {
		j := analysisRequest[jobs.Job](t, handler, http.MethodGet, "/jobs/"+id, nil, http.StatusOK)
		if j.State == "failed" {
			if j.Error == nil || j.Error.Code != "game_changed" || j.Error.Retryable {
				t.Fatalf("wrong failure: %+v", j.Error)
			}
			return
		}
		select {
		case <-timeout:
			t.Fatalf("unexpected job state %s", j.State)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

type upgradeEngine struct {
	analysisTestEngine
	probes   atomic.Int32
	searches atomic.Int32
}

func (e *upgradeEngine) Probe(ctx context.Context) (string, error) {
	e.probes.Add(1)
	return e.analysisTestEngine.Probe(ctx)
}

func (e *upgradeEngine) Search(ctx context.Context, request engine.Request) (engine.Result, error) {
	e.searches.Add(1)
	return e.analysisTestEngine.Search(ctx, request)
}

func TestAnalysisUpgradeRejectsStaleJobsBeforeEngineWork(t *testing.T) {
	for _, state := range []string{"queued", "running"} {
		t.Run(state, func(t *testing.T) {
			dir := t.TempDir()
			e := &upgradeEngine{}
			h, stop := openAnalysisTestServer(t, dir, e)
			gameID := importAnalysisFixture(t, h)
			stop()

			// Persist the previous release's input and job key before startup recovery.
			const input = `{"engine":"M2 fixture engine","profile":"v1-d10-d14-pv3-n12-loss0.1-tol0.03","color":"white"}`
			db, err := sqlite.Open(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			completed := 0
			if state == "running" {
				completed = 1
			}
			_, err = db.DB().ExecContext(t.Context(), `INSERT INTO jobs
				(id,kind,job_key,game_id,state,completed,input_json,created_at,updated_at)
				VALUES ('old','analysis',?,?,?,?,?,'2026-12-12','2026-12-12')`,
				gameID+"\n"+input, gameID, state, completed, input)
			if closeErr := db.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			if err != nil {
				t.Fatal(err)
			}

			h, _ = openAnalysisTestServer(t, dir, e)
			deadline := time.After(5 * time.Second)
			for {
				j := analysisRequest[jobs.Job](t, h, "GET", "/jobs/old", nil, 200)
				if j.State != "queued" && j.State != "running" {
					if j.State != "failed" || j.Error == nil || j.Error.Code != "analysis_profile_changed" ||
						j.Error.Retryable || j.Completed != completed || e.probes.Load() != 0 || e.searches.Load() != 0 {
						t.Fatalf("stale job: %+v, error %+v, probes %d, searches %d", j, j.Error, e.probes.Load(), e.searches.Load())
					}
					break
				}
				select {
				case <-deadline:
					t.Fatalf("stale job stuck in %s", j.State)
				case <-time.After(5 * time.Millisecond):
				}
			}
			route := "/games/" + gameID + "/analysis"
			analysisRequest[map[string]any](t, h, "GET", route, nil, 404)
			id := startAnalysisRequest(t, h, route)
			if id == "old" {
				t.Fatal("new analysis reused the stale job")
			}
			waitForAnalysis(t, h, "/jobs/"+id)
		})
	}
}
