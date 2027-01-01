package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/platform/settings"
)

func TestAgeModels_VerifyIsAJobWithProgressAndTheChoiceAsksForAVerifiedModel(t *testing.T) {
	isolateSettings(t)
	t.Setenv("OLLAMA_HOST", strings.TrimPrefix(ageJudgeSim(t).URL, "http://"))
	s := newTestServer(t)
	release := make(chan struct{})
	s.assistant.AgeVerifyRun = func(ctx context.Context, provider, model string, progress func(int, int)) (describe.AgeVerification, error) {
		progress(1, 2)
		<-release
		return describe.AgeVerification{Provider: provider, Model: model, Passed: true}, nil
	}
	verify := func(model string) int {
		return doJSON(t, s.Handler(), http.MethodPost, "/api/assist/age-models/verify", map[string]any{"model": model}).Code
	}
	if code := verify("x-heretic:8b"); code != http.StatusBadRequest {
		t.Fatalf("a model without judgement: %d", code)
	}
	if code := verify("some:7b"); code != http.StatusAccepted {
		t.Fatalf("verify: %d", code)
	}
	if code := verify("other:7b"); code != http.StatusConflict {
		t.Fatalf("one at a time: %d", code)
	}
	close(release)
	var got struct {
		Models []describe.AgeModel
		Chosen *settings.AgeModelRef
		Job    *struct {
			State       string
			Done, Total int
			Result      *describe.AgeVerification
		} `json:"verification"`
		Calls int `json:"verify_calls"`
	}
	for range 200 {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/assist/age-models", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatal(rec.Code, err)
		}
		if got.Job != nil && got.Job.State == "done" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got.Job == nil || got.Job.State != "done" || got.Job.Done != 1 || !got.Job.Result.Passed || got.Calls < 78 || got.Chosen != nil {
		t.Fatalf("%+v", got)
	}
	if len(got.Models) != 1 || got.Models[0].VerifiedBy != "project" {
		t.Fatalf("models %+v", got.Models)
	}
	// the screen reads by these names whether a model may be offered
	if raw := doJSON(t, s.Handler(), http.MethodGet, "/api/assist/age-models", nil).Body.String(); !strings.Contains(raw, `"eligible":true`) || !strings.Contains(raw, `"verified_with":"Ollama `) ||
		strings.Contains(raw, "ineligible_reason") {
		t.Fatalf("eligible: %s", raw)
	}
	choose := func(model string) int {
		return doJSON(t, s.Handler(), http.MethodPut, "/api/settings", map[string]any{"age_check_model": map[string]string{"model": model}}).Code
	}
	if code := choose("never-tested:7b"); code != http.StatusUnprocessableEntity {
		t.Fatalf("choosing a model that did not pass: %d", code)
	}
	if code := choose("gemma4:26b"); code != http.StatusOK {
		t.Fatalf("choose: %d", code)
	}
	if ref, ok := settings.ChosenAgeModel(); !ok || ref.Model != "gemma4:26b" || ref.Provider != settings.BuiltinID {
		t.Fatalf("%+v %v", ref, ok)
	}
	if code := choose(""); code != http.StatusOK {
		t.Fatalf("back to automatic: %d", code)
	}
	if _, ok := settings.ChosenAgeModel(); ok {
		t.Fatal("still chosen")
	}
}
