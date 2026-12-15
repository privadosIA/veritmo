package assistant

// placement.go: where the local model runs and the one click that puts it right (openspec share-gpu-with-local-llm, D3).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/server/api"
)

// DefaultAssistPlacement asks Ollama which models are in memory and where. A test seam on Handler.Placement.
func DefaultAssistPlacement(ctx context.Context) (assist.Report, error) {
	a, err := assist.ForContext(ctx, "")
	if err != nil {
		return assist.Report{}, err
	}
	return a.Report(ctx), nil
}

// DefaultAssistReload puts the model on the GPUs again. A test seam on Handler.Reload.
func DefaultAssistReload(ctx context.Context, free []string) (assist.Report, error) {
	a, err := assist.ForContext(ctx, "")
	if err != nil {
		return assist.Report{}, err
	}
	return a.Reload(ctx, free)
}

// GET /api/assist/placement
//
//	-> {"model", "device", "loaded": [{"name", "size_bytes", "vram_bytes", "where", "ours", "pinned"}], "pinned": [...], "notice"?, "reload"?}
//
// Where the local model is (GPU, GPU and CPU, CPU) and the models of other programs that hold video memory and that Ollama keeps loaded for ever. It
// only reads: nothing is unloaded here.
func (h *Handler) handleAssistPlacement(w http.ResponseWriter, r *http.Request) {
	f := h.Placement
	if f == nil {
		f = DefaultAssistPlacement
	}
	rep, err := f(r.Context())
	if err != nil {
		api.WriteAssistError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rep)
}

// POST /api/assist/placement/reload   {"free"?: ["model:tag", ...]}
//
// Puts the model on the GPUs again: the click of the person is the only way a model that is not Veritmo's is unloaded, and only the ones it names (they
// must be loaded now). It waits its turn in the GPU lease, so it never cuts a render. Answers the placement after the reload; 503 names who holds the GPUs
// when they are still busy.
func (h *Handler) handleAssistReload(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Free []string `json:"free"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return
		}
	}
	f := h.Reload
	if f == nil {
		f = DefaultAssistReload
	}
	rep, err := f(r.Context(), req.Free)
	if err != nil {
		api.WriteAssistError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rep)
}
