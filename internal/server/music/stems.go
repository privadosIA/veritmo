package music

// stems.go serves a mix as stems: GET /api/projects/{id}/mixes/{mix}/stems, a zip with one WAV per clip that is not muted (spec music-arranger, D4).

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/server/api"
)

// GET /api/projects/{id}/mixes/{mix}/stems
func (h *Handler) handleMixStems(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, fmt.Sprintf("project %q is not a music project", id))
		return
	}
	// a run can be writing the songs the stems are read from
	if runID, busy := h.ws.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return
	}
	mix := r.PathValue("mix")
	base := h.ws.ProjectDir(id)
	rel, err := pipeline.ExportStems(r.Context(), runner.NewExecRunner(), cfg, base, mix)
	var input *pipeline.StemsInputError
	switch {
	case errors.Is(err, pipeline.ErrNoSuchMix):
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the project has no mix %q", mix))
		return
	case errors.As(err, &input):
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, input.Error())
		return
	case err != nil:
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	f, err := os.Open(filepath.Join(base, filepath.FromSlash(rel)))
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s-stems.zip"`, safeFile(id), safeFile(mix)))
	http.ServeContent(w, r, "", st.ModTime(), f) // streams the file, with ranges
}

// safeFile keeps a name to what a header and every file system take.
func safeFile(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			b[i] = '_'
		}
	}
	return string(b)
}
