package assistant

// assistant/agemodels.go: which model checks the ages in the descriptions: the list of the ones that can, and the age test run on one of the person's as a
// job with progress (openspec change choose-age-check-model). The choice itself is a setting (PUT /api/settings, age_check_model).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
)

// ageJob is a test of a model, running or done. Only one runs at a time and the last one is kept until the next.
type ageJob struct {
	Provider string                    `json:"provider"`
	Model    string                    `json:"model"`
	State    string                    `json:"state"` // running, done or failed
	Done     int                       `json:"done"`
	Total    int                       `json:"total"`
	Result   *describe.AgeVerification `json:"result,omitempty"`
	Error    string                    `json:"error,omitempty"`
}

type ageState struct {
	mu  sync.Mutex
	job *ageJob
}

func (s *ageState) snapshot() *ageJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job == nil {
		return nil
	}
	c := *s.job
	return &c
}

// GET /api/assist/age-models -> {"models": [...], "chosen": {"provider","model"}|null, "verification": job|null, "verify_calls": N}
func (h *Handler) handleAgeModels(w http.ResponseWriter, r *http.Request) {
	list := h.AgeModels
	if list == nil {
		list = func(ctx context.Context) []describe.AgeModel { return describe.FromEnv().AgeModelList(ctx) }
	}
	var chosen *settings.AgeModelRef
	if c, ok := settings.ChosenAgeModel(); ok {
		chosen = &c
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"models": list(r.Context()), "chosen": chosen, "verification": h.ages.snapshot(), "verify_calls": describe.AgeTestCalls()})
}

// POST /api/assist/age-models/verify {"provider"?, "model"} -> 202 job. The result is read from GET /api/assist/age-models.
func (h *Handler) handleAgeVerify(w http.ResponseWriter, r *http.Request) {
	var req settings.AgeModelRef
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	req.Provider = req.ProviderID()
	if err := describe.CheckAgeCandidate(req.Provider, req.Model); err != nil {
		writeDescribeError(w, err)
		return
	}
	p, saved := settings.FindProvider(req.Provider)
	if id, busy := h.host.AnyBusy(); busy && !(saved && settings.Remote(p.BaseURL)) {
		api.WriteError(w, http.StatusConflict, api.CodeConflict,
			fmt.Sprintf("run %s is queued or active: the model needs several GB of memory, so testing it waits until no run is in progress", id))
		return
	}
	run := h.AgeVerifyRun
	if run == nil {
		run = func(ctx context.Context, provider, model string, progress func(done, total int)) (describe.AgeVerification, error) {
			return describe.FromEnv().VerifyAgeModel(ctx, provider, model, progress)
		}
	}
	h.ages.mu.Lock()
	if h.ages.job != nil && h.ages.job.State == "running" {
		h.ages.mu.Unlock()
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "another model is being tested: wait for it")
		return
	}
	job := &ageJob{Provider: req.Provider, Model: req.Model, State: "running"}
	h.ages.job = job
	accepted := *job
	h.ages.mu.Unlock()
	ctx := context.WithoutCancel(r.Context()) // the test goes on after the answer
	go func() {
		ctx, cancel := context.WithTimeout(ctx, time.Hour)
		defer cancel()
		res, err := run(ctx, job.Provider, job.Model, func(done, total int) {
			h.ages.mu.Lock()
			job.Done, job.Total = done, total
			h.ages.mu.Unlock()
		})
		h.ages.mu.Lock()
		defer h.ages.mu.Unlock()
		if err != nil {
			job.State, job.Error = "failed", err.Error()
			return
		}
		job.State, job.Result = "done", &res
	}()
	api.WriteJSON(w, http.StatusAccepted, accepted)
}
