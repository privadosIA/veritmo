package music

// songparts_view.go reads the parts of a song (GET .../parts, design D9): computed from the definition, the manifest and the runs, not stored.

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"

	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
)

// States of a part or of one of its takes.
const (
	PartPending = "pending"
	PartRunning = "running"
	PartReady   = "ready"
	PartFailed  = "failed"
	PartStale   = "stale"
)

// PartTakeView is one take of a part.
type PartTakeView struct {
	Take    int    `json:"take"` // the n of its track id, 1 for the first; it does not change when other takes are deleted
	Track   string `json:"track"`
	State   string `json:"state"`
	Audio   string `json:"audio,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Current bool   `json:"current"`
	// Prompt and Seed are what made the take (empty for the first take, which is the extract of the song).
	Prompt string `json:"prompt,omitempty"`
	Seed   *int   `json:"seed,omitempty"`
}

// PartView is a part of a song: its state, the audio of its current take, its takes and its place in the mixer.
type PartView struct {
	Part   string         `json:"part"`
	State  string         `json:"state"`
	Audio  string         `json:"audio,omitempty"`
	Take   int            `json:"take"` // the current take
	Takes  []PartTakeView `json:"takes"`
	Reason string         `json:"reason,omitempty"`
	Volume float64        `json:"volume"`
	Mute   bool           `json:"mute"`
	Solo   bool           `json:"solo"`
}

// PartsMixView is the parts mix: the audio of what is heard (with the solo and the mutes) and the zip of the stems (every part that is not muted).
type PartsMixView struct {
	ID    string `json:"id"`
	Audio string `json:"audio,omitempty"`
	Stems string `json:"stems"`
}

// PartsView is the answer of GET .../parts.
type PartsView struct {
	Song string `json:"song"`
	// Variant is the take of the song (0-based) the parts were extracted from; absent when the song has no parts.
	Variant *int          `json:"variant,omitempty"`
	Parts   []PartView    `json:"parts"`
	Mix     *PartsMixView `json:"mix"`
}

func artifactURL(project, rel string) string { return "/api/projects/" + project + "/artifacts/" + rel }

func removeIfThere(full string) error {
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// partsView builds the view of the parts of a song.
func (h *Handler) partsView(id, songID string) (PartsView, error) {
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil {
		return PartsView{}, err
	}
	view := PartsView{Song: songID, Parts: []PartView{}}
	var song config.Track
	for _, t := range cfg.Tracks {
		if t.ID == songID {
			song = t
		}
	}
	if len(song.SongParts) == 0 {
		return view, nil
	}
	base := h.ws.ProjectDir(id)
	manifest, _ := export.ReadMusicManifest(filepath.Join(base, cfg.ExportDir(), "manifest.json"))
	entryOf := func(track string) (export.MusicEntry, bool) {
		for _, e := range manifest.Tracks {
			if e.TrackID == track {
				return e, true
			}
		}
		return export.MusicEntry{}, false
	}
	fileThere := func(rel string) bool {
		full, ok := h.ws.ConfinedArtifactPath(id, rel)
		if !ok {
			return false
		}
		fi, err := os.Stat(full)
		return err == nil && fi.Mode().IsRegular()
	}
	runs, _ := h.ws.RecentRuns(id, 12)
	var active *workspace.Run
	if runID, busy := h.ws.ProjectBusy(id); busy {
		active, _ = h.ws.RunRecord(runID)
	}
	named := func(track string) bool {
		if active == nil {
			return false
		}
		if active.Only == "" {
			return true
		}
		return slices.Contains(splitList(active.Only), track)
	}
	stateOf := func(t config.Track) (state, audio, reason string) {
		e, made := entryOf(t.ID)
		switch {
		case named(t.ID):
			state = PartRunning
		default:
			if reason = h.lastFailure(id, t.ID, runs); reason != "" {
				state = PartFailed
			}
		}
		if made && e.File != "" && fileThere(e.File) {
			audio = artifactURL(id, e.File)
			if state == "" {
				state = PartReady
				// the audio it read changed since: the part is still there, but it is of an older song
				if src, ok := h.sourceEntry(cfg, t, entryOf); ok && e.SourceSHA != "" && sourceHash(src) != "" && e.SourceSHA != sourceHash(src) {
					state = PartStale
				}
			}
		}
		if state == "" {
			state = PartPending
		}
		return
	}

	mix := mixOf(cfg, config.PartsMixID(songID))
	for _, p := range song.SongParts {
		current := cfg.PartTakeOf(songID, p)
		pv := PartView{Part: p, Takes: []PartTakeView{}, Volume: 1}
		for _, tk := range cfg.PartTakes(songID, p) {
			state, audio, reason := stateOf(tk.Track)
			tv := PartTakeView{Take: tk.N, Track: tk.Track.ID, State: state, Audio: audio, Reason: reason, Current: tk.Track.ID == current}
			if tk.N > 1 {
				tv.Prompt = h.takePrompt(cfg, tk.Track)
				if raw := trackOf(cfg, rawOf(tk.Track)); raw != nil {
					tv.Seed = raw.Seed
				}
			}
			pv.Takes = append(pv.Takes, tv)
			if tv.Current {
				pv.State, pv.Audio, pv.Take, pv.Reason = state, audio, tk.N, reason
			}
		}
		if pv.State == "" {
			pv.State = PartPending
		}
		if mix != nil {
			for _, cl := range mix.Clips {
				if cl.Track != current {
					continue
				}
				if cl.Gain != nil {
					pv.Volume = *cl.Gain
				}
				pv.Mute, pv.Solo = cl.Mute, cl.Solo
			}
		}
		view.Parts = append(view.Parts, pv)
	}
	if v := cfg.PartsVariant(songID); v > 0 {
		zero := v - 1
		view.Variant = &zero
	}
	if mix != nil {
		mv := &PartsMixView{ID: mix.ID, Stems: "/api/projects/" + id + "/mixes/" + mix.ID + "/stems"}
		for _, e := range manifest.Mixes {
			if e.ID == mix.ID && e.File != "" && fileThere(e.File) {
				mv.Audio = artifactURL(id, e.File)
			}
		}
		view.Mix = mv
	}
	return view, nil
}

func splitList(s string) []string {
	var out []string
	cur := ""
	for _, c := range s {
		if c == ',' {
			out = append(out, cur)
			cur = ""
			continue
		}
		cur += string(c)
	}
	return append(out, cur)
}

func mixOf(cfg *config.Config, id string) *config.Mix {
	for i := range cfg.Mixes {
		if cfg.Mixes[i].ID == id {
			return &cfg.Mixes[i]
		}
	}
	return nil
}

func trackOf(cfg *config.Config, id string) *config.Track {
	for i := range cfg.Tracks {
		if cfg.Tracks[i].ID == id {
			return &cfg.Tracks[i]
		}
	}
	return nil
}

// rawOf is the id of the intermediate output a take was extracted from ("" for the first take, which reads the song).
func rawOf(t config.Track) string {
	ref, err := config.ParseSource(t.Source)
	if err != nil || ref.Kind != config.SourceSong {
		return ""
	}
	return ref.Name
}

// takePrompt is what the take was asked for: the prompt of the add or complete it was extracted from.
func (h *Handler) takePrompt(cfg *config.Config, t config.Track) string {
	if raw := trackOf(cfg, rawOf(t)); raw != nil && raw.PartRaw {
		return raw.Prompt
	}
	return ""
}

// sourceEntry is the manifest entry of the song a track read.
func (h *Handler) sourceEntry(cfg *config.Config, t config.Track, entryOf func(string) (export.MusicEntry, bool)) (export.MusicEntry, bool) {
	ref, err := config.ParseSource(t.Source)
	if err != nil || ref.Kind != config.SourceSong {
		return export.MusicEntry{}, false
	}
	return entryOf(ref.Name)
}

func (h *Handler) writePartsView(w http.ResponseWriter, r *http.Request, id, song string, status int) {
	view, err := h.partsView(id, song)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, status, view)
}

// sourceHash is the hash a track that reads a song records as its SourceSHA: the song as the engine made it (before the tags and the loudness of the export), or the
// file itself for a song that was copied as it came.
func sourceHash(e export.MusicEntry) string {
	if e.SynthSHA256 != "" {
		return e.SynthSHA256
	}
	return e.SHA256
}
