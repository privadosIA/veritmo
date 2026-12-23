package music

// songpartsdelete.go: all the parts of a song, deleted (openspec add-song-parts, design D12).

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
)

// PartsDeleted is the answer of DELETE .../parts: the parts as they are now (none), the tracks that are gone and the mixes of the person that lost clips.
type PartsDeleted struct {
	PartsView
	RemovedTracks []string          `json:"removed_tracks"`
	Clips         []config.MixMoved `json:"clips,omitempty"`
}

// DELETE /api/projects/{id}/songs/{track}/parts   {"confirm": true, "force": false}
func (h *Handler) handlePartsDeleteAll(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Confirm bool `json:"confirm"`
		Force   bool `json:"force"`
	}
	if !api.DecodeJSONLimited(w, r, &body, 1<<10) {
		return
	}
	if !body.Confirm {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "deleting the parts of a song deletes their audio: send {\"confirm\": true}")
		return
	}
	var removal *config.PartsRemoval
	_, lerr := h.ws.EditDefinition(id, "song parts deleted", func(def []byte) ([]byte, error) {
		res, err := config.RemoveAllParts(def, song.ID, body.Force)
		if err != nil {
			return nil, err
		}
		removal = res
		return res.Definition, nil
	})
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	if err := h.ws.MaterializeProject(id); err != nil {
		slog.Warn("cannot write the project after deleting parts", "project", id, "err", err)
	}
	h.deletePartFiles(id, removal)
	view, err := h.partsView(id, song.ID)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, PartsDeleted{PartsView: view, RemovedTracks: removal.Tracks, Clips: removal.Used})
}

// deletePartFiles removes the audio of the tracks and mixes that are gone and takes them out of the manifest. The song and the rendered patterns are not touched.
func (h *Handler) deletePartFiles(id string, removal *config.PartsRemoval) {
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil {
		return
	}
	dir := h.ws.ProjectDir(id)
	out := filepath.Join(dir, cfg.ExportDir())
	drop := func(pattern string) {
		found, _ := filepath.Glob(pattern)
		for _, f := range found {
			if err := os.RemoveAll(f); err != nil {
				slog.Warn("cannot delete the file of a part", "project", id, "file", f, "err", err)
			}
		}
	}
	// the names are ids, which have no glob characters; the dot keeps "a-drums" from matching "a-drums-2"
	for _, t := range removal.Tracks {
		drop(filepath.Join(out, t+".*"))
		drop(filepath.Join(out, t+"_v*"))
		drop(filepath.Join(dir, "cache", "track_"+t+".*"))
		drop(filepath.Join(dir, "cache", "track_"+t+"_v*"))
	}
	for _, m := range removal.Mixes {
		drop(filepath.Join(out, m+".*"))
	}
	if len(removal.Tracks) == 0 && len(removal.Mixes) == 0 {
		return
	}
	path := filepath.Join(out, "manifest.json")
	manifest, err := export.ReadMusicManifest(path)
	if err != nil {
		return
	}
	manifest.Tracks = slices.DeleteFunc(manifest.Tracks, func(e export.MusicEntry) bool { return slices.Contains(removal.Tracks, e.TrackID) })
	manifest.Mixes = slices.DeleteFunc(manifest.Mixes, func(e export.MixEntry) bool { return slices.Contains(removal.Mixes, e.ID) })
	if err := export.WriteMusicManifest(path, manifest); err != nil {
		slog.Warn("cannot update the manifest after deleting parts", "project", id, "err", err)
	}
}
