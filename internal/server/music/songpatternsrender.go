package music

// songpatternsrender.go: a pattern becomes a part of its song (openspec change add-song-patterns, task 3.2). The one-shots are placed on the song's beat grid
// in Go (a graph with one delay for each hit would have thousands of inputs), the stereo WAV is written to the sources folder as `<song>-pattern-<name>.wav`,
// and the parts mix gets a clip for it, so the mixer (volume, mute, solo), the stems and the export treat it as the other parts. The render is remembered by what
// made it: a pattern whose key has not changed is not placed again.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/music/kit"
	"veritmo/internal/music/pattern"
	"veritmo/internal/platform/licence"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
)

// patternRenderNote is what is kept next to a rendered pattern: the key of the render, the sum of the pattern it was made from (the view says a part is stale when
// the pattern was changed since) and the licence of its sounds.
type patternRenderNote struct {
	Key     string         `json:"key"`
	Sum     string         `json:"sum"`
	Seconds float64        `json:"seconds"`
	Hits    int            `json:"hits"`
	Licence licence.Terms  `json:"licence"`
	Sounds  []PatternSound `json:"sounds"`
}

// PatternSound is a sound a rendered pattern plays and where it came from.
type PatternSound struct {
	Sound  string `json:"sound"`
	Origin string `json:"origin"`
	Model  string `json:"model,omitempty"`
	// Licence is what its source allows: "yes" for a sound of the person (an upload or one cut from a song), what the model's licence says for a generated one.
	Commercial string `json:"commercial"`
}

func (h *Handler) patternNotePath(id, file string) string {
	return filepath.Join(h.ws.ProjectDir(id), "patterns", file+".json")
}

func (h *Handler) readPatternNote(id, file string) (patternRenderNote, bool) {
	b, err := os.ReadFile(h.patternNotePath(id, file))
	if err != nil {
		return patternRenderNote{}, false
	}
	var n patternRenderNote
	if json.Unmarshal(b, &n) != nil {
		return patternRenderNote{}, false
	}
	return n, true
}

// patternSoundTerms says what a pattern's sound allows: the sound of the person's own is free to use; a generated sound has the licence of the model that made it
// (Stable Audio 3: the Stability AI Community License); a model that is not known is "unknown". The strictest of them is the licence of the part.
func patternSoundTerms(s kit.Sound) licence.Terms {
	switch s.Origin {
	case kit.OriginGenerated:
		if strings.Contains(s.Model, "stable-audio") {
			return licence.StabilityCommunityTerms
		}
		name := s.Model
		if name == "" {
			name = "a model that is not known"
		}
		return licence.Terms{Name: name, Commercial: licence.Unknown, Summary: "The licence of the model that made this sound is not known: read it before using the result commercially."}
	case kit.OriginSong:
		return licence.Terms{Name: "cut from a song of the project", Commercial: licence.Yes, Summary: "A hit cut from the drums of one of your songs: it has the rights of that song."}
	}
	return licence.Terms{Name: "uploaded by you", Commercial: licence.Yes, Summary: "A sound you uploaded: it has the rights you have on it."}
}

// licensedSound is a sound as the server answers it: with the licence of its source.
func licensedSound(s kit.Sound) kit.Sound {
	t := patternSoundTerms(s)
	s.Licence = &t
	return s
}

func licensedSounds(sounds []kit.Sound) []kit.Sound {
	out := make([]kit.Sound, len(sounds))
	for i, s := range sounds {
		out[i] = licensedSound(s)
	}
	return out
}

var licenceRank = map[string]int{licence.Yes: 0, licence.Conditions: 1, licence.Unknown: 2, licence.No: 3}

// strictestPatternLicence is the strictest of the licences of the sounds the rows play: no, then unknown, then conditions, then yes.
func strictestPatternLicence(p config.Pattern, k kit.Kit) (licence.Terms, []PatternSound) {
	var sounds []PatternSound
	var worst licence.Terms
	have := map[string]bool{}
	for _, r := range p.Rows {
		if have[r.Sound] {
			continue
		}
		have[r.Sound] = true
		s, _ := k.Sound(r.Sound)
		t := patternSoundTerms(s)
		sounds = append(sounds, PatternSound{Sound: r.Sound, Origin: s.Origin, Model: s.Model, Commercial: t.Commercial})
		if worst.Commercial == "" || licenceRank[t.Commercial] > licenceRank[worst.Commercial] {
			worst = t
		}
	}
	return worst, sounds
}

// PatternRender is the answer of POST .../patterns/{pattern}/render.
type PatternRender struct {
	Pattern string `json:"pattern"`
	// Part is the name of the part the rendered pattern is in the song's mixer.
	Part string `json:"part"`
	// Audio is the rendered pattern (a stereo WAV of the length of the song).
	Audio   string  `json:"audio"`
	Seconds float64 `json:"seconds"`
	Hits    int     `json:"hits"`
	// Cached is true when the pattern, its sounds and the song's beats are what the file on disk was made from: nothing was placed again.
	Cached bool `json:"cached"`
	// Licence is the strictest licence among the sounds the pattern plays; Sounds lists them with where each came from.
	Licence licence.Terms  `json:"licence"`
	Sounds  []PatternSound `json:"sounds"`
}

// POST /api/projects/{id}/songs/{track}/patterns/{pattern}/render
//
// Places the pattern's one-shots on the beats of the song's audio and writes the result as the part `pattern-<name>` of the song: a stereo WAV in the sources
// folder and a clip in the song's parts mix, which is rendered again so the part is heard with the others. No GPU: the one-shots are placed in memory. It is made
// again only when the pattern, the bytes of its sounds, the beats or the length of the song changed (`cached` says so). The song needs its parts first (409), a kit
// whose sounds are all there (422) and a beat grid (422); 409 while a run is active in the project.
func (h *Handler) handlePatternRender(w http.ResponseWriter, r *http.Request) {
	id, cfg, song, ok := h.patternSong(w, r, true)
	if !ok {
		return
	}
	name := r.PathValue("pattern")
	p, found := cfg.PatternOf(song.ID, name)
	if !found {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the song %q has no pattern %q", song.ID, name))
		return
	}
	if mixOf(cfg, config.PartsMixID(song.ID)) == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the song has no parts mix: split it into parts first, then the pattern joins them")
		return
	}
	invalid := func(msg string) { api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, msg) }
	k, err := h.kitStore().Get(p.Kit)
	if err != nil {
		if errors.Is(err, kit.ErrNotFound) {
			invalid(fmt.Sprintf("kit: there is no kit %q", p.Kit))
		} else {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		}
		return
	}
	sounds := map[string][]float32{}
	sums := map[string]string{}
	for _, row := range p.Rows {
		if _, done := sounds[row.Sound]; done {
			continue
		}
		path, perr := h.kitStore().AudioPath(p.Kit, row.Sound)
		if perr != nil {
			invalid(fmt.Sprintf("rows: the kit %q has no sound %s", p.Kit, row.Sound))
			return
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			invalid(fmt.Sprintf("rows: the sound %s of the kit %q cannot be read", row.Sound, p.Kit))
			return
		}
		x, derr := kit.DecodeWAV(raw)
		if derr != nil {
			invalid(fmt.Sprintf("rows: the sound %s of the kit %q: %v", row.Sound, p.Kit, derr))
			return
		}
		sounds[row.Sound] = x
		sum := sha256.Sum256(raw)
		sums[row.Sound] = hex.EncodeToString(sum[:8])
	}
	g, err := h.songGrid(r.Context(), id, cfg, song)
	if err == nil {
		err = g.Check()
	}
	if err != nil {
		if r.Context().Err() == nil {
			api.WriteCoded(w, http.StatusUnprocessableEntity, api.CodeValidation, err)
		}
		return
	}
	file := config.PatternFile(song.ID, name)
	if !config.ValidSourceName(file) {
		invalid(fmt.Sprintf("the file %q of the rendered pattern is not a name the sources folder takes: use a shorter or simpler song id", file))
		return
	}
	target := filepath.Join(h.ws.SourcesDir(id), file)
	key := pattern.Key(p, g, g.Seconds, sums)
	terms, played := strictestPatternLicence(p, k)
	note, had := h.readPatternNote(id, file)
	cached := false
	if fi, serr := os.Stat(target); had && note.Key == key && serr == nil && fi.Mode().IsRegular() {
		cached = true
	} else {
		rendered, rerr := pattern.Render(p, g, sounds, g.Seconds)
		switch {
		case errors.Is(rerr, pattern.ErrNothingToPlay):
			invalid(rerr.Error())
			return
		case rerr != nil:
			invalid(rerr.Error())
			return
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		if err := writeFileAtomic(target, rendered.EncodeWAV()); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		note = patternRenderNote{Key: key, Seconds: rendered.Seconds(), Hits: rendered.Hits}
	}
	note.Sum, note.Licence, note.Sounds = pattern.Sum(p), terms, played
	if err := os.MkdirAll(filepath.Dir(h.patternNotePath(id, file)), 0o755); err == nil {
		if b, merr := json.Marshal(note); merr == nil {
			_ = writeFileAtomic(h.patternNotePath(id, file), b)
		}
	}
	clipThere := cfg.HasPatternClip(song.ID, name)
	var previous []byte
	if !clipThere {
		var lerr *workspace.LaunchError
		previous, lerr = h.ws.EditDefinition(id, "pattern to parts", func(def []byte) ([]byte, error) { return config.AddPatternClip(def, song.ID, name) })
		if lerr != nil {
			api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
			return
		}
	}
	if !cached || !clipThere {
		if !h.renderPartsMix(w, r, id, song.ID, previous) {
			return
		}
	}
	api.WriteJSON(w, http.StatusOK, PatternRender{
		Pattern: name, Part: config.PatternPart(name), Audio: artifactURL(id, config.SourcesSubdir+"/"+file), Seconds: note.Seconds, Hits: note.Hits, Cached: cached, Licence: terms, Sounds: played,
	})
}

// writeFileAtomic writes a file by writing a neighbour and renaming it, so a reader never sees half of it.
func writeFileAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
