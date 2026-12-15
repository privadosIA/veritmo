package workspace

// gpuplan.go: where a run would put its work among the cards, answered without starting anything (openspec split-image-and-video-across-gpus).

import (
	"net/http"
	"strconv"

	"veritmo/internal/project/pipeline"
	"veritmo/internal/server/api"
)

// GPUPlanView is the answer of GET /api/projects/{id}/gpu-plan.
type GPUPlanView struct {
	// GPU and GPUPlan are what a run launched now with no GPU named would get.
	GPU     string        `json:"gpu"`
	GPUPlan string        `json:"gpu_plan"`
	Plan    pipeline.Plan `json:"plan"`
	// Cards are the cards of the machine as the plan saw them; Busy says a run holds or waits for one (it is left out of the plan).
	Cards []GPUPlanCard `json:"cards"`
}

// GPUPlanCard is one card in a GPUPlanView.
type GPUPlanCard struct {
	Index       int     `json:"index"`
	TotalVRAMMB int     `json:"total_vram_mb"`
	FreeVRAMMB  int     `json:"free_vram_mb"`
	SpeedFactor float64 `json:"speed_factor,omitempty"`
	Busy        bool    `json:"busy,omitempty"`
}

// GET /api/projects/{id}/gpu-plan?gpu_plan=auto|scene|phase|single
//
//	-> {"gpu": "1,0", "gpu_plan": "auto", "plan": {"mode", "cards", "animate"?, "reason", "warnings"?}, "cards": [...]}
//
// What a run launched now would do with the cards. It only reads: no run starts and no card is touched.
func (h *Handler) handleGPUPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	choice := r.URL.Query().Get("gpu_plan")
	if !pipeline.ValidGPUPlan(choice) {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "gpu_plan is not auto, scene, phase or single")
		return
	}
	view := GPUPlanView{Cards: []GPUPlanCard{}, GPUPlan: choice}
	_, all := h.freeCards()
	busy := h.rm.busyLanes()
	for _, c := range all {
		n, _ := strconv.Atoi(c.Index)
		view.Cards = append(view.Cards, GPUPlanCard{Index: n, TotalVRAMMB: c.TotalMB, FreeVRAMMB: c.FreeMB, SpeedFactor: c.Speed, Busy: busy[c.Index]})
	}
	if plan, ok := h.planCards(id, choice); ok {
		view.Plan = plan
		view.GPU = plan.GPUList()
		if view.GPUPlan == "" {
			view.GPUPlan = pipeline.GPUPlanAuto
		}
	} else {
		view.GPU = h.defaultGPU("")
		view.Plan = pipeline.Plan{Mode: pipeline.PlanSingle, Reason: "one card, or every card is held by a run, or the project is not a video or images one: the run takes the card with the most free memory"}
		if view.GPU != "" {
			view.Plan.Cards = []string{view.GPU}
		}
	}
	api.WriteJSON(w, http.StatusOK, view)
}
