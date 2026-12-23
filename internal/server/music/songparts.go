package music

// songparts.go: the parts of a song, as a stem player shows them (change add-song-parts). The routes work on the definition of the project (the tracks of the
// parts, the parts mix, the names in song_parts) through the functions of config, and each action that makes audio is one run.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"veritmo/internal/music/separate"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
)

// partsProject checks what every route of the parts needs: a music project, the song in it (a part is not a song) and, for the routes that write, that no run
// is active. It answers the configuration and the song, or false after answering the error itself.
func (h *Handler) partsProject(w http.ResponseWriter, r *http.Request, write bool) (id string, cfg *config.Config, song config.Track, ok bool) {
	id, ok = h.ws.RequireProject(w, r)
	if !ok {
		return "", nil, config.Track{}, false
	}
	cfg, err := h.ws.InstalledProjectConfig(id)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, fmt.Sprintf("project %q is not a music project", id))
		return "", nil, config.Track{}, false
	}
	name := r.PathValue("track")
	found := false
	for _, t := range cfg.Tracks {
		if t.ID == name {
			song, found = t, true
		}
	}
	switch {
	case !found:
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the project has no track %q", name))
		return "", nil, config.Track{}, false
	case song.PartOf != "":
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, fmt.Sprintf("%q is a part of %q, not a song: ask for the parts of the song", name, song.PartOf))
		return "", nil, config.Track{}, false
	}
	if write {
		if runID, busy := h.ws.ProjectBusy(id); busy {
			api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
			return "", nil, config.Track{}, false
		}
	}
	return id, cfg, song, true
}

// PartsStarted is the answer (202) of the actions that make audio: the run, the tracks it makes in order and the parts mix it renders.
type PartsStarted struct {
	RunID  string        `json:"run_id"`
	Run    workspace.Run `json:"run"`
	Tracks []string      `json:"tracks"`
	Mix    string        `json:"mix"`
	// Estimate is what the run is expected to take; the same figures GET .../parts/estimate gives for those parts.
	Estimate *PartsEstimate `json:"estimate,omitempty"`
}

// startParts launches the run of a plan, one run for all the tracks and the mix, and puts the definition back when the launch is refused.
func (h *Handler) startParts(w http.ResponseWriter, id, song string, plan *config.PartsPlan, previous []byte, parts []string, action string) {
	// A song that was never made (parts asked right after writing it) is made by the same run, which the parts wait for.
	if h.songNotMade(id, song) {
		plan.Tracks = append([]string{song}, plan.Tracks...)
	}
	only := strings.Join(append(slices.Clone(plan.Tracks), plan.Mix), ",")
	rec, _, lerr := h.ws.Launch(id, runRequest{Only: only})
	if lerr != nil { // nothing is left behind in a project whose run was refused
		if previous != nil {
			_ = h.ws.SaveProjectDefinition(id, previous, "song parts not added")
			_ = h.ws.MaterializeProject(id)
		}
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	est := h.partsEstimate(id, song, action, parts)
	api.WriteJSON(w, http.StatusAccepted, PartsStarted{RunID: rec.ID, Run: rec, Tracks: plan.Tracks, Mix: plan.Mix, Estimate: est})
}

// songNotMade reports whether none of the takes of the song has an exported file: there is nothing yet for a part to be read from.
func (h *Handler) songNotMade(id, song string) bool {
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil {
		return false // the launch says what is wrong
	}
	found := false
	for _, t := range cfg.Tracks {
		if t.ID != song {
			continue
		}
		for n := 1; n <= t.EffectiveVariants(); n++ {
			rel, ok := cfg.TrackFile(song, n)
			if !ok {
				continue
			}
			found = true
			if _, err := os.Stat(filepath.Join(h.ws.ProjectDir(id), rel)); err == nil {
				return false
			}
		}
	}
	return found
}

// partsBody is the body of POST .../parts: a split ({parts, variant?}) or an add ({part | parts, prompt, seed?}).
type partsBody struct {
	Parts   []string `json:"parts"`
	Part    string   `json:"part"`
	Variant *int     `json:"variant"`
	Prompt  string   `json:"prompt"`
	Seed    *int     `json:"seed"`
}

// POST /api/projects/{id}/songs/{track}/parts
func (h *Handler) handlePartsPost(w http.ResponseWriter, r *http.Request) {
	id, cfg, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	var body partsBody
	if !api.DecodeJSONLimited(w, r, &body, 1<<14) {
		return
	}
	if strings.TrimSpace(body.Prompt) != "" || body.Part != "" { // an add: parts the song does not have, made by a prompt
		if !h.hasPartBase(w, cfg) {
			return
		}
		parts := body.Parts
		if body.Part != "" {
			parts = []string{body.Part}
		}
		var plan *config.PartsPlan
		previous, lerr := h.ws.EditDefinition(id, "song parts added", func(def []byte) ([]byte, error) {
			p, err := config.AddParts(def, song.ID, parts, body.Prompt, body.Seed)
			if err != nil {
				return nil, err
			}
			plan = p
			return p.Definition, nil
		})
		if lerr != nil {
			api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
			return
		}
		h.startParts(w, id, song.ID, plan, previous, parts, "add")
		return
	}
	variant := 0
	if body.Variant != nil {
		if *body.Variant < 0 || *body.Variant >= song.EffectiveVariants() {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("variant must be a number from 0 to %d: the take of the song to split", song.EffectiveVariants()-1))
			return
		}
		variant = *body.Variant + 1
	}
	var plan *config.PartsPlan
	previous, lerr := h.ws.EditDefinition(id, "song split into parts", func(def []byte) ([]byte, error) {
		p, err := config.EnsureSongParts(def, song.ID, body.Parts, variant)
		if err != nil {
			return nil, err
		}
		plan = p
		return p.Definition, nil
	})
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	h.deletePartFiles(id, &config.PartsRemoval{Tracks: replaced(plan)})
	asked := slices.Clone(config.SeparateStems)
	for _, p := range body.Parts {
		if slices.Contains(config.ExtraStems, p) {
			asked = append(asked, p)
		}
	}
	switch {
	case len(plan.Tracks) > 0 && !h.hasSeparator():
		if previous != nil {
			_ = h.ws.SaveProjectDefinition(id, previous, "song parts not added")
			_ = h.ws.MaterializeProject(id)
		}
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, "splitting needs demucs, which is not installed: run `bash scripts/get-demucs.sh --build`")
	case len(plan.Tracks) > 0 && len(asked) > len(config.SeparateStems) && !h.hasSixSource():
		if previous != nil {
			_ = h.ws.SaveProjectDefinition(id, previous, "song parts not added")
			_ = h.ws.MaterializeProject(id)
		}
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "guitar and keyboard need the 6-source weights of demucs: run `bash scripts/get-demucs.sh`")
	case plan.Unchanged: // everything is there: nothing to make
		h.writePartsView(w, r, id, song.ID, http.StatusOK)
	case len(plan.Tracks) == 0: // parts that were taken out joined the mix again with the take they had: only the mix is rendered
		if !h.renderPartsMix(w, r, id, song.ID, previous) {
			return
		}
		h.writePartsView(w, r, id, song.ID, http.StatusOK)
	default:
		h.startParts(w, id, song.ID, plan, previous, asked, "split")
	}
}

// renderPartsMix renders the parts mix without a run; it puts the definition back and answers the error when it cannot.
func (h *Handler) renderPartsMix(w http.ResponseWriter, r *http.Request, id, song string, previous []byte) bool {
	cfg, err := h.ws.ProjectConfig(id)
	if err == nil {
		_, err = pipeline.RenderMixNow(r.Context(), runner.NewExecRunner(), cfg, h.ws.ProjectDir(id), config.PartsMixID(song))
	}
	if err != nil {
		if previous != nil {
			_ = h.ws.SaveProjectDefinition(id, previous, "song parts mix not rendered")
		}
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("the parts mix could not be rendered: %v", err))
		return false
	}
	_ = h.ws.MaterializeProject(id)
	return true
}

// POST /api/projects/{id}/songs/{track}/parts/{part}/change   {"prompt": "...", "seed": 7}
func (h *Handler) handlePartChange(w http.ResponseWriter, r *http.Request) {
	id, cfg, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Prompt string `json:"prompt"`
		Seed   *int   `json:"seed"`
	}
	if !api.DecodeJSONLimited(w, r, &body, 1<<14) {
		return
	}
	if !h.hasPartBase(w, cfg) {
		return
	}
	part := r.PathValue("part")
	var plan *config.PartsPlan
	previous, lerr := h.ws.EditDefinition(id, "song part changed", func(def []byte) ([]byte, error) {
		p, err := config.ChangePart(def, song.ID, part, body.Prompt, body.Seed)
		if err != nil {
			return nil, err
		}
		plan = p
		return p.Definition, nil
	})
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	h.startParts(w, id, song.ID, plan, previous, []string{part}, "change")
}

// DELETE /api/projects/{id}/songs/{track}/parts/{part}; it is registered once for each part the engine takes, so the part comes from the pattern.
func (h *Handler) handlePartDelete(part string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h.deletePart(w, r, part) }
}

func (h *Handler) deletePart(w http.ResponseWriter, r *http.Request, part string) {
	id, _, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	previous, lerr := h.ws.EditDefinition(id, "song part removed", func(def []byte) ([]byte, error) { return config.RemovePart(def, song.ID, part) })
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	if slices.Contains(config.ExtraStems, part) {
		cfg, err := h.ws.ProjectConfig(id)
		if err == nil {
			err = pipeline.PutBackInRest(r.Context(), runner.NewExecRunner(), cfg, h.ws.ProjectDir(id), song.ID, part)
		}
		if err != nil {
			_ = h.ws.SaveProjectDefinition(id, previous, "song part not removed")
			_ = h.ws.MaterializeProject(id)
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	}
	if !h.renderPartsMixIfAny(w, r, id, song.ID, previous) {
		return
	}
	h.writePartsView(w, r, id, song.ID, http.StatusOK)
}

// renderPartsMixIfAny renders the parts mix when the song still has clips in it; a mix with none is gone from the definition and its file is left alone.
func (h *Handler) renderPartsMixIfAny(w http.ResponseWriter, r *http.Request, id, song string, previous []byte) bool {
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return false
	}
	for _, m := range cfg.Mixes {
		if m.ID == config.PartsMixID(song) && len(m.Clips) > 0 {
			return h.renderPartsMix(w, r, id, song, previous)
		}
	}
	return true
}

// PATCH /api/projects/{id}/songs/{track}/parts/mix   {"drums": {"volume": 0.8, "mute": false, "solo": true}, ...}
func (h *Handler) handlePartsMixPatch(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	var body map[string]config.PartMix
	if !api.DecodeJSONLimited(w, r, &body, 1<<14) {
		return
	}
	previous, lerr := h.ws.EditDefinition(id, "song parts mixed", func(def []byte) ([]byte, error) { return config.SetPartsMix(def, song.ID, body) })
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	if !h.renderPartsMix(w, r, id, song.ID, previous) {
		return
	}
	h.writePartsView(w, r, id, song.ID, http.StatusOK)
}

// PUT /api/projects/{id}/songs/{track}/parts/{part}/current   {"take": 1}
func (h *Handler) handlePartCurrent(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Take *int `json:"take"`
	}
	if !api.DecodeJSONLimited(w, r, &body, 1<<10) {
		return
	}
	if body.Take == nil || *body.Take < 1 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "take must be a number from 1: the take the part plays")
		return
	}
	part := r.PathValue("part")
	previous, lerr := h.ws.EditDefinition(id, "song part take chosen", func(def []byte) ([]byte, error) { return config.SetPartCurrent(def, song.ID, part, *body.Take) })
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	if !h.renderPartsMix(w, r, id, song.ID, previous) {
		return
	}
	h.writePartsView(w, r, id, song.ID, http.StatusOK)
}

// POST /api/projects/{id}/songs/{track}/parts/{part}/takes/{take}/keep   {"confirm": true}
func (h *Handler) handlePartTakeKeep(w http.ResponseWriter, r *http.Request) {
	id, cfg, song, ok := h.partsProject(w, r, true)
	if !ok {
		return
	}
	take, err := strconv.Atoi(r.PathValue("take"))
	if err != nil || take < 1 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "take must be a number from 1: the take to keep")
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
	part := r.PathValue("part")
	var res *config.KeepResult
	previous, lerr := h.ws.EditDefinition(id, "song part take kept", func(def []byte) ([]byte, error) {
		k, err := config.KeepPartTake(def, song.ID, part, take)
		if err != nil {
			return nil, err
		}
		res = k
		return k.Definition, nil
	})
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	// the files and the entries of the takes that went, as deleting each one would
	manifestPath := filepath.Join(h.ws.ProjectDir(id), cfg.ExportDir(), "manifest.json")
	if m, err := export.ReadMusicManifest(manifestPath); err == nil {
		var kept, gone []export.MusicEntry
		for _, e := range m.Tracks {
			if slices.Contains(res.Removed, e.TrackID) {
				gone = append(gone, e)
			} else {
				kept = append(kept, e)
			}
		}
		for _, e := range gone {
			for _, rel := range []string{e.File, e.Cover} {
				if rel == "" || shared(kept, rel) {
					continue
				}
				if full, ok := h.ws.ConfinedArtifactPath(id, rel); ok {
					_ = removeIfThere(full)
				}
			}
		}
		m.Tracks = kept
		if err := export.WriteMusicManifest(manifestPath, m); err != nil {
			h.undoKeep(id, previous)
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot update the manifest: %v", err))
			return
		}
	}
	if _, err := h.ws.SyncLibrary(r.Context(), id); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("the take is kept but the library could not be updated: %v", err))
		return
	}
	if !h.renderPartsMix(w, r, id, song.ID, nil) {
		return
	}
	touched := res.Touched
	if touched == nil {
		touched = []config.MixMoved{}
	}
	removed := res.Removed
	if removed == nil {
		removed = []string{}
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"song": song.ID, "part": part, "kept": take, "removed": removed, "mixes": touched})
}

// GET /api/projects/{id}/songs/{track}/parts
func (h *Handler) handlePartsGet(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.partsProject(w, r, false)
	if !ok {
		return
	}
	h.writePartsView(w, r, id, song.ID, http.StatusOK)
}

// jsonLine is the little of an event line the reasons of a failure need.
type jsonLine struct {
	Type    string `json:"type"`
	SceneID string `json:"scene_id"`
	Message string `json:"message"`
}

// lastFailure is the reason the latest finished run that named the track reported for it, "" when that run did not fail it (or no run named it).
func (h *Handler) lastFailure(id, track string, runs []workspace.Run) string {
	for _, rn := range runs {
		if rn.State == workspace.StateQueued || rn.State == workspace.StateRunning {
			continue
		}
		lines, err := h.ws.RunEvents(rn.ID)
		if err != nil {
			continue
		}
		named, reason := false, ""
		for _, l := range lines {
			var ev jsonLine
			if json.Unmarshal([]byte(l), &ev) != nil || ev.SceneID != track {
				continue
			}
			named = true
			if ev.Type == "error" && reason == "" {
				reason = ev.Message
			}
		}
		if named {
			if rn.State == workspace.StateCancelled {
				return "" // stopped by the person: not a failure
			}
			return reason
		}
	}
	return ""
}

// hasPartBase answers 422 when no base model is installed: only a base one makes a part alone.
func (h *Handler) hasPartBase(w http.ResponseWriter, cfg *config.Config) bool {
	if cfg.HasPartBase() {
		return true
	}
	api.WriteError(w, http.StatusUnprocessableEntity, api.CodeInvalid, "changing or adding a part needs the ACE-Step base model ("+config.PartBaseModel+"), which is not installed: install it from the Models screen (Music tab)")
	return false
}

func (h *Handler) hasSeparator() bool {
	_, _, err := separate.Model(h.demucsDir)
	return err == nil
}

// hasSixSource reports whether the weights that give guitar and keyboard are installed.
func (h *Handler) hasSixSource() bool {
	dir := h.demucsDir
	if dir == "" {
		dir = filepath.Join("models", "demucs")
	}
	_, err := separate.SixModel(dir)
	return err == nil
}

// replaced are the tracks a split took out because they were made the old way.
func replaced(plan *config.PartsPlan) []string {
	var out []string
	for _, t := range plan.Removed {
		if !slices.Contains(plan.Tracks, t) {
			out = append(out, t)
		}
	}
	return out
}
