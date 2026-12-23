package music

// songparts_view.go reads the parts of a song (GET .../parts, design D9): computed from the definition, the manifest and the runs, not stored.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"veritmo/internal/music/pattern"
	"veritmo/internal/platform/licence"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/pipeline"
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
	Log     string `json:"log,omitempty"` // what the engine wrote, when it is more than the reason
	Warning string `json:"warning,omitempty"`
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
	Log    string         `json:"log,omitempty"`
	// Warning is that of the current take, or of the newest one when that was set aside for it.
	Warning string  `json:"warning,omitempty"`
	Volume  float64 `json:"volume"`
	Mute    bool    `json:"mute"`
	Solo    bool    `json:"solo"`
	// Pattern is set on the part of a rendered pattern (Part is `pattern-<name>`): the pattern it was placed from. It has no takes. Licence is the strictest
	// licence among the sounds it plays.
	Pattern string         `json:"pattern,omitempty"`
	Licence *licence.Terms `json:"licence,omitempty"`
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
	// Splittable are the parts the split of this song can give: by the engine it was made with.
	Splittable []string `json:"splittable"`
	// Absent are the parts the song turned out to have practically nothing of. Guitar and keyboard are not in Parts then, and their sound is in the rest; vocals,
	// drums, bass and other stay in Parts with their track.
	Absent []AbsentPart `json:"absent,omitempty"`
}

// AbsentPart is a part the song has practically nothing of.
type AbsentPart struct {
	Part   string `json:"part"`
	Reason string `json:"reason"`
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
	view.Splittable = cfg.Splittable(song)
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
	stateOf := func(t config.Track) (state, audio, reason, warning string) {
		e, made := entryOf(t.ID)
		warning = e.Warning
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
				if t.Task == config.TaskExtract {
					state, reason = PartStale, "made with the old method, which gives the whole song again: split the song again"
				}
			}
		}
		if state == "" && active == nil && stoppedBefore(t.ID, runs) {
			state, reason = PartFailed, "the run stopped before it got to this part"
		}
		if state == "" {
			state = PartPending
		}
		return
	}

	mix := mixOf(cfg, config.PartsMixID(songID))
	for _, p := range song.SongParts {
		current := cfg.PartTakeOf(songID, p)
		if t := trackOf(cfg, current); t != nil && t.IsExtraCut() && !named(current) && fileThere(pipeline.AbsentFile(cfg, current)) {
			view.Absent = append(view.Absent, AbsentPart{Part: p, Reason: fmt.Sprintf("there is no %s in this song: its sound stays in %q", p, config.PartOther)})
			continue
		}
		// one of the four that is practically empty keeps its track, so that the parts add up, and is listed as absent too
		if t := trackOf(cfg, current); t != nil && t.Task == config.TaskSeparate && !t.IsExtraCut() && !named(current) && fileThere(pipeline.AbsentFile(cfg, current)) {
			reason := fmt.Sprintf("there is hardly any %s in this song: its track is kept so that the parts add up", p)
			if p == config.PartOther {
				reason = fmt.Sprintf("there is hardly anything left in %q: its track is kept so that the parts add up", p)
			}
			view.Absent = append(view.Absent, AbsentPart{Part: p, Reason: reason})
		}
		pv := PartView{Part: p, Takes: []PartTakeView{}, Volume: 1}
		for _, tk := range cfg.PartTakes(songID, p) {
			state, audio, reason, warning := stateOf(tk.Track)
			short, log := shortReason(reason)
			tv := PartTakeView{Take: tk.N, Track: tk.Track.ID, State: state, Audio: audio, Reason: short, Log: log, Warning: warning, Current: tk.Track.ID == current}
			switch {
			case tk.Track.Task == config.TaskAdd:
				tv.Prompt, tv.Seed = tk.Track.Prompt, tk.Track.Seed
			case tk.N > 1:
				tv.Prompt = h.takePrompt(cfg, tk.Track)
				if raw := trackOf(cfg, rawOf(tk.Track)); raw != nil {
					tv.Seed = raw.Seed
				}
			}
			pv.Takes = append(pv.Takes, tv)
			if tv.Current {
				pv.State, pv.Audio, pv.Take, pv.Reason, pv.Log = state, audio, tk.N, short, log
				pv.Warning = warning
			}
		}
		if pv.State == "" {
			pv.State = PartPending
		}
		if n := len(pv.Takes); n > 0 && pv.Takes[n-1].Warning != "" {
			pv.Warning = pv.Takes[n-1].Warning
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
	// the patterns that were rendered are parts too: the clip of their file in the mix
	for _, pat := range song.Patterns {
		cl, in := cfg.PatternClip(songID, pat.Name)
		if !in {
			continue
		}
		file := config.PatternFile(songID, pat.Name)
		pv := PartView{Part: config.PatternPart(pat.Name), Pattern: pat.Name, Takes: []PartTakeView{}, Volume: 1, State: PartPending, Mute: cl.Mute, Solo: cl.Solo}
		if cl.Gain != nil {
			pv.Volume = *cl.Gain
		}
		if fileThere(config.SourcesSubdir + "/" + file) {
			pv.State, pv.Audio = PartReady, artifactURL(id, config.SourcesSubdir+"/"+file)
			if note, ok := h.readPatternNote(id, file); ok {
				l := note.Licence
				pv.Licence = &l
				if note.Sum != pattern.Sum(pat) { // the pattern was changed since: the part is of the older one
					pv.State, pv.Reason = PartStale, "the pattern changed since it was rendered: render it again"
				}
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

// maxReason is the longest reason a part gives; what the engine wrote goes apart.
const maxReason = 200

// shortReason is the sentence of a failure and, when the message says more, the whole of it. The command line and what the program wrote are not part of it.
func shortReason(msg string) (reason, log string) {
	reason = strings.TrimSpace(msg)
	reason, _, _ = strings.Cut(reason, "(stderr:")
	reason = engineCall.ReplaceAllString(reason, "the engine program $1 failed ($2)")
	reason, _, _ = strings.Cut(strings.TrimSpace(reason), "\n")
	if r := []rune(reason); len(r) > maxReason {
		reason = string(r[:maxReason-1]) + "…"
	}
	if reason != strings.TrimSpace(msg) {
		log = msg
	}
	return reason, log
}

// engineCall is how the runner writes the failure of a program: its path, its arguments (which may hold a whole prompt) and how it ended.
var engineCall = regexp.MustCompile(`(?s)runner: (?:\S*/)?(\S+) .*: (exit status \d+|signal: [a-z ]+)`)

// stoppedBefore reports whether the latest run that named the track ended badly: a part with no audio is then not waiting for anything.
func stoppedBefore(track string, runs []workspace.Run) bool {
	for _, rn := range runs {
		if rn.Only != "" && !slices.Contains(splitList(rn.Only), track) {
			continue
		}
		return rn.State == workspace.StateFailed || rn.State == workspace.StateInterrupted
	}
	return false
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
