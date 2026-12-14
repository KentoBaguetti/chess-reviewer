package workflow_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"chesslab/internal/analysis"
	"chesslab/internal/api"
	"chesslab/internal/engine"
	"chesslab/internal/workflow"
)

type summaryEngine struct{ analysisTestEngine }

func (e *summaryEngine) Search(ctx context.Context, r engine.Request) (engine.Result, error) {
	if len(r.Moves) == 2 && r.MultiPV > 1 {
		return engine.Result{Name: "M2 fixture engine", BestMove: "g1f1", Lines: []engine.Line{
			{Rank: 1, Depth: r.Depth, Score: engine.Score{WDL: &engine.WDL{Draws: 1000}}, Moves: []string{"g1f1", "h7h5"}},
			{Rank: 2, Depth: r.Depth, Score: engine.Score{WDL: &engine.WDL{Losses: 1000}}, Moves: []string{"g1h1", "h7h5"}},
		}}, nil
	}
	return e.analysisTestEngine.Search(ctx, r)
}

func TestReviewSummaryRequiresCompletionOrExplicitReveal(t *testing.T) {
	dir := t.TempDir()
	h, closeServer := openAnalysisTestServer(t, dir, &summaryEngine{})
	id := importAnalysisFixture(t, h)
	path := "/games/" + id
	summary := path + "/review/summary"
	waitForAnalysis(t, h, "/jobs/"+startAnalysisRequest(t, h, path+"/analysis"))
	graph := analysisRequest[map[string]any](t, h, "GET", path+"/analysis", nil, 200)
	if len(graph) != 3 || graph["points"] == nil || graph["gameId"] != id || graph["perspective"] != "white" {
		t.Fatalf("graph must only expose scores: %+v", graph)
	}
	review := analysisRequest[workflow.Review](t, h, "GET", path+"/review", nil, 200)
	if len(review.Moments) != 1 || review.Moments[0].Ply != 0 {
		t.Fatalf("strengths must not create prompts: %+v", review)
	}
	analysisRequest[map[string]any](t, h, "GET", summary, nil, 409)
	analysisRequest[map[string]any](t, h, "GET", summary+"?reveal=false", nil, 409)
	direct := analysisRequest[workflow.ReviewSummary](t, h, "GET", summary+"?reveal=true", nil, 200)
	if after := analysisRequest[workflow.Review](t, h, "GET", path+"/review", nil, 200); !reflect.DeepEqual(after, review) {
		t.Fatal("viewing the summary changed blind practice")
	}
	analysisRequest[map[string]any](t, h, "GET", summary, nil, 409)
	analysisRequest[workflow.ReviewMoment](t, h, "PATCH", "/moments/"+review.Moments[0].ID, map[string]string{"skipReason": "known"}, 200)
	analysisRequest[map[string]any](t, h, "GET", summary, nil, 409)
	analysisRequest[workflow.Review](t, h, "POST", path+"/review/complete", nil, 200)
	got := analysisRequest[workflow.ReviewSummary](t, h, "GET", summary, nil, 200)
	if !reflect.DeepEqual(direct, got) {
		t.Fatal("direct review differs from completed review")
	}
	if got.GameID != id || got.Legacy || got.Accuracy != (analysis.Accuracy{Within: 1, Total: 2}) ||
		len(got.Strengths) != 1 || len(got.Improvements) != 1 {
		t.Fatalf("unexpected summary: %+v", got)
	}
	good, bad := got.Strengths[0], got.Improvements[0]
	if good.Ply != 2 || good.Label != "Great" || good.PlayedSAN[0] != "Kf1" || good.AlternativeSAN[0] != "Kh1" || good.Explanation == "" ||
		bad.Ply != 0 || bad.Label != "Blunder" || bad.PlayedSAN[0] != "Rd1" || bad.AlternativeSAN[0] != "Re8#" || bad.Explanation == "" {
		t.Fatalf("wrong highlights: %+v", got)
	}

	closeServer()
	h, _ = openAnalysisTestServer(t, dir, &summaryEngine{})
	if reopened := analysisRequest[workflow.ReviewSummary](t, h, "GET", summary, nil, 200); !reflect.DeepEqual(reopened, got) {
		t.Fatalf("changed after restart: %+v", reopened)
	}
	backup := analysisRequest[json.RawMessage](t, h, "GET", "/backup", nil, 200)
	fresh, _ := openAnalysisTestServer(t, t.TempDir(), &summaryEngine{})
	preview := analysisRequest[workflow.RestorePreview](t, fresh, "POST", "/restore/preview", backup, 200)
	raw, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://localhost"+api.Prefix+"/restore", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Restore-Token", preview.Token)
	recorder := httptest.NewRecorder()
	fresh.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatal(recorder.Body.String())
	}
	if restored := analysisRequest[workflow.ReviewSummary](t, fresh, "GET", summary, nil, 200); !reflect.DeepEqual(restored, got) {
		t.Fatalf("changed after restore: %+v", restored)
	}
	analysisRequest[map[string]any](t, fresh, "PATCH", path, map[string]string{"playerColor": "black"}, 200)
	analysisRequest[map[string]any](t, fresh, "GET", summary, nil, 404)
	waitForAnalysis(t, fresh, "/jobs/"+startAnalysisRequest(t, fresh, path+"/analysis"))
	quiet := analysisRequest[workflow.ReviewSummary](t, fresh, "GET", summary, nil, 200)
	if quiet.Legacy || quiet.Strengths == nil || quiet.Improvements == nil || len(quiet.Strengths)+len(quiet.Improvements) != 0 {
		t.Fatalf("an empty review should be accessible without a retry: %+v", quiet)
	}
}
