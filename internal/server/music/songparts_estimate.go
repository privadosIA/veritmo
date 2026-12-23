package music

// songparts_estimate.go: the time a run of parts is expected to take, before it starts (design D4c). The estimate rides on every 202 of the actions and has
// its own route, so a client can ask for fewer parts and see the new figure without writing anything.

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strings"

	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
)

// PartsEstimate is the estimate of a run of parts.
type PartsEstimate = workspace.PartsEstimate

// partsEstimate is the estimate of an action on the parts of a song, from the project as it is now (the song, its length, whether it is made).
func (h *Handler) partsEstimate(id, song, action string, parts []string) *PartsEstimate {
	cfg, err := h.ws.InstalledProjectConfig(id)
	if err != nil {
		return nil
	}
	model := cfg.PartsMusic().ResolvedSynth()
	if action != "split" {
		model = cfg.ForTrack(config.Track{PartOf: song, Task: config.TaskAdd}).Defaults.Music.ResolvedSynth()
	}
	in := workspace.PartsEstimateInput{Action: action, Parts: parts, Model: model}
	var track config.Track
	for _, t := range cfg.Tracks {
		if t.ID == song {
			track = t
		}
	}
	made := false
	if m, err := export.ReadMusicManifest(filepath.Join(h.ws.ProjectDir(id), cfg.ExportDir(), "manifest.json")); err == nil {
		for _, e := range m.Tracks {
			if e.TrackID == song && e.AudioSeconds > in.SongSeconds {
				in.SongSeconds, made = e.AudioSeconds, true
			}
		}
	}
	if !made {
		if track.DurationSeconds != nil {
			in.SongSeconds = *track.DurationSeconds
		}
		in.MakesSong = !track.IsOwn() // a song the person brought is copied, not made
	}
	est := h.ws.EstimateParts(context.Background(), in)
	return &est
}

// GET /api/projects/{id}/songs/{track}/parts/estimate?action=split|change|add&parts=drums,bass
func (h *Handler) handlePartsEstimate(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.partsProject(w, r, false)
	if !ok {
		return
	}
	action := r.URL.Query().Get("action")
	if action == "" {
		action = "split"
	}
	if !slices.Contains([]string{"split", "change", "add"}, action) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "action must be split, change or add")
		return
	}
	var parts []string
	for _, p := range strings.Split(r.URL.Query().Get("parts"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "parts is needed: the names of the parts, separated by commas")
		return
	}
	for _, p := range parts {
		names := config.MusicStems
		if action == "split" {
			names = append(slices.Clone(config.SeparateStems), config.ExtraStems...)
			if cfg, err := h.ws.ProjectConfig(id); err == nil {
				names = cfg.Splittable(song)
			}
		}
		if !slices.Contains(names, p) {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "part "+p+" is invalid: use one of "+strings.Join(names, ", "))
			return
		}
	}
	if action == "change" && len(parts) != 1 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "a change is of one part")
		return
	}
	api.WriteJSON(w, http.StatusOK, h.partsEstimate(id, song.ID, action, parts))
}
