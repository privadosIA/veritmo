package music

// takes.go chooses among the takes (variants) of a song: PUT .../songs/{track}/best marks the best one, and POST .../songs/{track}/{variant}/keep
// deletes all the others. A take keeps its number and its file, so nothing that names one is renamed.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
)

// takesProject checks what both routes need: a music project that is not running and the track in it. It answers the configuration, or false
// after answering the error itself.
func (h *Handler) takesProject(w http.ResponseWriter, r *http.Request) (id string, cfg *config.Config, track config.Track, ok bool) {
	id, ok = h.ws.RequireProject(w, r)
	if !ok {
		return "", nil, config.Track{}, false
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, fmt.Sprintf("project %q is not a music project", id))
		return "", nil, config.Track{}, false
	}
	if runID, busy := h.ws.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return "", nil, config.Track{}, false
	}
	name := r.PathValue("track")
	for _, t := range cfg.Tracks {
		if t.ID == name {
			return id, cfg, t, true
		}
	}
	api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the project has no track %q", name))
	return "", nil, config.Track{}, false
}

// PUT /api/projects/{id}/songs/{track}/best   {"variant": 1}   (0-based, like the variant of the other routes of a song)
func (h *Handler) handleSongBest(w http.ResponseWriter, r *http.Request) {
	id, _, track, ok := h.takesProject(w, r)
	if !ok {
		return
	}
	var body struct {
		Variant *int `json:"variant"`
	}
	if !api.DecodeJSONLimited(w, r, &body, 1<<10) {
		return
	}
	if body.Variant == nil || *body.Variant < 0 || *body.Variant >= track.EffectiveVariants() {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("variant must be a number from 0 to %d: the take that is the best", track.EffectiveVariants()-1))
		return
	}
	if _, _, lerr := h.ws.SetBestTake(id, track.ID, *body.Variant+1, false); lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"track": track.ID, "best": *body.Variant})
}

// POST /api/projects/{id}/songs/{track}/{variant}/keep   {"confirm": true}   (variant is 0-based)
func (h *Handler) handleSongKeep(w http.ResponseWriter, r *http.Request) {
	id, cfg, track, ok := h.takesProject(w, r)
	if !ok {
		return
	}
	variant, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || variant < 0 || variant >= track.EffectiveVariants() {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("variant must be a number from 0 to %d: the take to keep", track.EffectiveVariants()-1))
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
	}
	if !api.DecodeJSONLimited(w, r, &body, 1<<10) {
		return
	}
	if !body.Confirm {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "keeping one take deletes the others: send {\"confirm\": true}")
		return
	}
	dir := h.ws.ProjectDir(id)
	manifestPath := filepath.Join(dir, cfg.ExportDir(), "manifest.json")
	m, err := export.ReadMusicManifest(manifestPath)
	if err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "the project has no exported songs")
		return
	}
	found := false
	for _, e := range m.Tracks {
		found = found || (e.TrackID == track.ID && e.Variant == variant)
	}
	if !found {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("take %d of %q has not been made, so there is nothing to keep", variant, track.ID))
		return
	}

	previous, touched, lerr := h.ws.SetBestTake(id, track.ID, variant+1, true)
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	// The takes that go: their files and entries, as deleting each one would; the cover stays when another song uses it.
	var kept, gone []export.MusicEntry
	for _, e := range m.Tracks {
		if e.TrackID == track.ID && e.Variant != variant {
			gone = append(gone, e)
		} else {
			kept = append(kept, e)
		}
	}
	var deleted []int
	for _, e := range gone {
		for _, rel := range []string{e.File, e.Cover} {
			if rel == "" || shared(kept, rel) {
				continue
			}
			if full, ok := h.ws.ConfinedArtifactPath(id, rel); ok {
				if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
					h.undoKeep(id, previous)
					api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot delete %s: %v", rel, err))
					return
				}
			}
		}
		deleted = append(deleted, e.Variant)
	}
	m.Tracks = kept
	if err := export.WriteMusicManifest(manifestPath, m); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot update the manifest: %v", err))
		return
	}
	if _, err := h.ws.SyncLibrary(r.Context(), id); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("the take is kept but the library could not be updated: %v", err))
		return
	}
	if touched == nil {
		touched = []workspace.MixTouched{}
	}
	if deleted == nil {
		deleted = []int{}
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"track": track.ID, "kept": variant, "deleted": deleted, "mixes": touched})
}

// undoKeep puts back the definition a keep replaced, when what came after it failed before anything was deleted for good.
func (h *Handler) undoKeep(id string, previous []byte) {
	if previous != nil {
		_ = h.ws.SaveProjectDefinition(id, previous, "keep one take undone")
	}
}
