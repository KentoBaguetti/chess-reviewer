package workflow

import (
	"context"
	"encoding/json"
	"errors"

	"chesslab/internal/analysis"
	"chesslab/internal/game"
	"chesslab/internal/jobs"
)

type AnalysisJobs struct {
	store *Store
	games interface {
		GetGame(context.Context, string) (game.Game, error)
	}
	engine   analysis.Engine
	analyzer *analysis.Analyzer
	profile  analysis.Profile
}

type analysisInput struct {
	Engine  string `json:"engine"`
	Profile string `json:"profile"`
	Color   string `json:"color"`
}

func NewAnalysisJobs(store *Store, games interface {
	GetGame(context.Context, string) (game.Game, error)
}, engine analysis.Engine) *AnalysisJobs {
	profile := analysis.DefaultProfile()
	return &AnalysisJobs{store: store, games: games, engine: engine,
		analyzer: analysis.New(engine, profile), profile: profile}
}

func analysisRevision(input analysisInput) string {
	raw, _ := json.Marshal(input)
	return string(raw)
}

func (a *AnalysisJobs) Submit(ctx context.Context, manager *jobs.Manager, gameID string) (jobs.Job, error) {
	record, err := a.games.GetGame(ctx, gameID)
	if err != nil {
		return jobs.Job{}, err
	}
	if record.PlayerColor == nil {
		return jobs.Job{}, &jobs.Failure{Code: "player_color_required", Message: "Confirm your color before starting analysis."}
	}
	version, err := a.engine.Probe(ctx)
	if err != nil {
		return jobs.Job{}, &jobs.Failure{Code: "engine_unavailable", Message: "Stockfish could not start. Check its executable path.", Retryable: true}
	}
	input := analysisInput{Engine: version, Profile: a.profile.ID(), Color: *record.PlayerColor}
	revision := analysisRevision(input)
	_, existing, err := a.store.Analysis(ctx, gameID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return jobs.Job{}, err
	}
	return manager.Submit(ctx, "analysis", gameID+"\n"+revision, &gameID, json.RawMessage(revision), revision == existing)
}

func (a *AnalysisJobs) Run(ctx context.Context, job jobs.Job, reporter *jobs.Reporter) error {
	if job.GameID == nil {
		return errors.New("analysis job has no game")
	}
	var input analysisInput
	if err := json.Unmarshal(job.Input, &input); err != nil {
		return err
	}
	record, err := a.games.GetGame(ctx, *job.GameID)
	if err != nil {
		return err
	}
	if record.PlayerColor == nil || *record.PlayerColor != input.Color {
		return &jobs.Failure{Code: "game_changed", Message: "The player color changed. Start a new analysis."}
	}
	_, existing, err := a.store.Analysis(ctx, record.ID)
	if err == nil && existing == analysisRevision(input) {
		return nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	// Startup and restore can requeue jobs from an older release. A retry
	// of the same input cannot produce results under a different profile.
	if input.Profile != a.profile.ID() {
		return &jobs.Failure{Code: "analysis_profile_changed", Message: "The analysis profile changed. Start a new analysis."}
	}
	result, err := a.analyzer.Analyze(ctx, record, checkpoints{a.store}, func(done, total int, phase string) {
		_ = reporter.Update(ctx, done, total, phase, nil)
	})
	if err != nil {
		return &jobs.Failure{Code: "analysis_failed", Message: "Analysis was interrupted. Retry to resume verified searches.", Retryable: true}
	}
	if result.Engine != input.Engine || result.Profile != input.Profile {
		return &jobs.Failure{Code: "analysis_profile_changed", Message: "The engine or analysis profile changed. Start a new analysis.", Retryable: true}
	}
	graph, err := json.Marshal(struct {
		GameID      string           `json:"gameId"`
		Perspective string           `json:"perspective"`
		Points      []analysis.Point `json:"points"`
	}{result.GameID, result.Perspective, result.Points})
	if err != nil {
		return err
	}
	moments := make([]AnalysisMoment, 0, len(result.Moments))
	for _, moment := range result.Moments {
		evidence, err := json.Marshal(moment.Evidence)
		if err != nil {
			return err
		}
		moments = append(moments, AnalysisMoment{
			Ply: moment.Ply, FEN: moment.Evidence.FEN, Side: moment.Evidence.Side, Evidence: evidence,
		})
	}
	err = a.store.SaveAnalysis(ctx, record.ID, analysisRevision(input), input.Color, graph, moments)
	if errors.Is(err, ErrConflict) {
		return &jobs.Failure{Code: "game_changed", Message: "The player color changed. Start a new analysis."}
	}
	return err
}

type checkpoints struct{ store *Store }

func (c checkpoints) Load(ctx context.Context, key analysis.Key) (analysis.Checkpoint, bool, error) {
	rawKey, err := json.Marshal(key)
	if err != nil {
		return analysis.Checkpoint{}, false, err
	}
	raw, err := c.store.Checkpoint(ctx, string(rawKey))
	if errors.Is(err, ErrNotFound) {
		return analysis.Checkpoint{}, false, nil
	}
	if err != nil {
		return analysis.Checkpoint{}, false, err
	}
	var result analysis.Checkpoint
	err = json.Unmarshal(raw, &result)
	return result, err == nil, err
}

func (c checkpoints) Save(ctx context.Context, key analysis.Key, result analysis.Checkpoint) error {
	rawKey, err := json.Marshal(key)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return c.store.SaveCheckpoint(ctx, string(rawKey), raw)
}
