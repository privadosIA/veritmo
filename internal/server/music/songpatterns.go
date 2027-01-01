package music

// songpatterns.go: the step patterns of a song through the API (openspec change add-song-patterns, task 3.1). A pattern is written into the definition of the
// song, so the versions and the undo of the definition cover it; the grid says where each step falls on the beats of the song's own audio.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"veritmo/internal/music/audiomeasure"
	"veritmo/internal/music/beatgrid"
	"veritmo/internal/music/kit"
	"veritmo/internal/music/pattern"
	"veritmo/internal/platform/reason"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
)

// gridCache remembers the grid of a song's audio while the file does not change: following the beats reads the whole song.
type gridCache struct {
	mu sync.Mutex
	m  map[string]pattern.Grid
}

func (c *gridCache) get(key string) (pattern.Grid, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	g, ok := c.m[key]
	return g, ok
}

func (c *gridCache) put(key string, g pattern.Grid) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil || len(c.m) > 64 {
		c.m = map[string]pattern.Grid{}
	}
	c.m[key] = g
}

// songAudio is the file of the song a pattern is laid on: its best take (or its first) as the manifest records it, with the tempo the song was asked for.
func (h *Handler) songAudio(id string, cfg *config.Config, song config.Track) (path string, bpm float64, err error) {
	m, rerr := export.ReadMusicManifest(filepath.Join(h.ws.ProjectDir(id), cfg.ExportDir(), "manifest.json"))
	if rerr != nil {
		return "", 0, fmt.Errorf("the song %q has not been made yet: a pattern is laid on its audio", song.ID)
	}
	var pick *export.MusicEntry
	for i := range m.Tracks {
		e := &m.Tracks[i]
		if e.TrackID != song.ID || e.File == "" {
			continue
		}
		if pick == nil || (song.Best != nil && e.Variant == *song.Best-1) {
			pick = e
		}
	}
	if pick == nil {
		return "", 0, fmt.Errorf("the song %q has not been made yet: a pattern is laid on its audio", song.ID)
	}
	full, ok := h.ws.ConfinedArtifactPath(id, pick.File)
	if !ok {
		return "", 0, fmt.Errorf("the audio of the song %q is not there", song.ID)
	}
	return full, float64(pick.BPM), nil
}

// drumsAudio is the file of the song's drums part (its current take) when the song has one that is made, "" otherwise.
func (h *Handler) drumsAudio(id string, cfg *config.Config, song config.Track) string {
	take := cfg.PartTakeOf(song.ID, "drums")
	if take == "" {
		return ""
	}
	m, err := export.ReadMusicManifest(filepath.Join(h.ws.ProjectDir(id), cfg.ExportDir(), "manifest.json"))
	if err != nil {
		return ""
	}
	for _, e := range m.Tracks {
		if e.TrackID == take && e.File != "" {
			if full, ok := h.ws.ConfinedArtifactPath(id, e.File); ok {
				if fi, serr := os.Stat(full); serr == nil && fi.Mode().IsRegular() {
					return full
				}
			}
		}
	}
	return ""
}

// songGrid is the grid a pattern is laid on (design D3, changed after task 4.1 measured it). A song that has a drums part gets a grid fitted to the attacks of its
// kicks and snares: their tempo (the beat tracker of the song map, which is only a hint, takes some songs at 2/3 of it), their phase, bar 1 on the kick, following a
// drift of the drums (pattern.FitDrums). A song without one, or whose drums are too loose to fit, gets the regular grid that fits the beats the tracker followed
// (pattern.Regular); with no pulse found either, a steady one from its tempo; with no tempo, none.
func (h *Handler) songGrid(ctx context.Context, id string, cfg *config.Config, song config.Track) (pattern.Grid, error) {
	path, asked, err := h.songAudio(id, cfg, song)
	if err != nil {
		return pattern.Grid{}, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return pattern.Grid{}, fmt.Errorf("the audio of the song %q is not there", song.ID)
	}
	drums := h.drumsAudio(id, cfg, song)
	key := fmt.Sprintf("%s|%d|%d|%g|%s", path, fi.Size(), fi.ModTime().UnixNano(), asked, drums)
	if drums != "" {
		if di, derr := os.Stat(drums); derr == nil {
			key += fmt.Sprintf("|%d|%d", di.Size(), di.ModTime().UnixNano())
		}
	}
	if g, ok := h.grids.get(key); ok {
		return g, nil
	}
	raw, err := h.host.Runner().Run(ctx, "ffmpeg", []string{"-v", "error", "-i", path, "-vn", "-ac", "1", "-ar", fmt.Sprint(audiomeasure.Rate), "-f", "f32le", "-"})
	if err != nil || len(raw) < 4*audiomeasure.Rate {
		return pattern.Grid{}, reason.Unreadable(song.ID, fmt.Errorf("the audio of the song %q cannot be read", song.ID))
	}
	if len(raw) > measureMaxBytes {
		return pattern.Grid{}, errors.New("the song is too long to follow its beats (more than 20 minutes)")
	}
	samples := make([]float32, len(raw)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	seconds := float64(len(samples)) / audiomeasure.Rate
	bpm := asked
	if bpm <= 0 {
		if res := audiomeasure.Measure(samples); res.BPM != nil {
			bpm = *res.BPM
		}
	}
	var g pattern.Grid
	var beats []float64
	hint := bpm
	if bpm > 0 {
		if tr, ok := beatgrid.Track(samples, audiomeasure.Rate, bpm); ok && len(tr.Beats) >= 2 {
			beats, hint = tr.Beats, tr.BPM
		}
	}
	found := false
	if drums != "" {
		if x, derr := kit.Decode(ctx, h.host.Runner(), drums, 0); derr == nil {
			if dg, _, ok := pattern.FitDrums(pattern.DrumHitsOf(kit.FromDrums(x, drumOnsetsPerBand)), seconds, hint); ok {
				g, found = dg, true
			}
		} else if ctx.Err() != nil {
			return pattern.Grid{}, ctx.Err()
		}
	}
	if !found {
		if rg, ok := pattern.Regular(beats, seconds); ok {
			g, found = rg, true
		}
	}
	if !found && bpm > 0 {
		phase, _ := beatgrid.Phase(samples, audiomeasure.Rate, bpm)
		g = pattern.Grid{BPM: bpm, Phase: phase, Kind: pattern.SourceBPM}
	}
	g.Seconds = seconds
	h.grids.put(key, g)
	return g, nil
}

// drumOnsetsPerBand is how many attacks of each band (below and over 6 kHz) are cut from a drums part to fit a grid to: the 64 of the kits, as measured.
const drumOnsetsPerBand = 64

// checkPatternKit says what is wrong with the kit a pattern names: it must exist and have every sound its rows play.
func (h *Handler) checkPatternKit(p config.Pattern) error {
	k, err := h.kitStore().Get(p.Kit)
	if err != nil {
		if errors.Is(err, kit.ErrNotFound) {
			return fmt.Errorf("kit: there is no kit %q: make it first (POST /api/music/kits)", p.Kit)
		}
		return err
	}
	var missing []string
	for _, r := range p.Rows {
		if _, ok := k.Sound(r.Sound); !ok {
			missing = append(missing, r.Sound)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("rows: the kit %q has no sound %s", p.Kit, strings.Join(missing, ", "))
	}
	return nil
}

// patternSong checks what every route of the patterns needs (a music project and a song in it) and, for the routes that write, that no run is active.
func (h *Handler) patternSong(w http.ResponseWriter, r *http.Request, write bool) (id string, cfg *config.Config, song config.Track, ok bool) {
	return h.partsProject(w, r, write)
}

// PatternList is the answer of GET .../patterns.
type PatternList struct {
	Patterns []config.Pattern `json:"patterns"`
}

// GET /api/projects/{id}/songs/{track}/patterns
func (h *Handler) handlePatternsList(w http.ResponseWriter, r *http.Request) {
	_, _, song, ok := h.patternSong(w, r, false)
	if !ok {
		return
	}
	list := song.Patterns
	if list == nil {
		list = []config.Pattern{}
	}
	api.WriteJSON(w, http.StatusOK, PatternList{Patterns: list})
}

// GET /api/projects/{id}/songs/{track}/patterns/{pattern}
func (h *Handler) handlePatternGet(w http.ResponseWriter, r *http.Request) {
	_, cfg, song, ok := h.patternSong(w, r, false)
	if !ok {
		return
	}
	p, found := cfg.PatternOf(song.ID, r.PathValue("pattern"))
	if !found {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the song %q has no pattern %q", song.ID, r.PathValue("pattern")))
		return
	}
	api.WriteJSON(w, http.StatusOK, p)
}

// PUT /api/projects/{id}/songs/{track}/patterns/{pattern}   a config.Pattern (its name is the one of the path)
//
// Creates the pattern or replaces the one of that name (201 or 200) and answers it. The kit it names must exist and have every sound its rows play (422 otherwise).
// It is written into the definition of the song, with the checks of a definition, so a later run, the versions and the undo see it. It makes no sound: rendering
// it is a separate step.
func (h *Handler) handlePatternPut(w http.ResponseWriter, r *http.Request) {
	id, cfg, song, ok := h.patternSong(w, r, true)
	if !ok {
		return
	}
	var p config.Pattern
	if !api.DecodeJSONLimited(w, r, &p, 256<<10) {
		return
	}
	name := r.PathValue("pattern")
	if p.Name != "" && p.Name != name {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("the name of the pattern (%q) is not the one of the path (%q)", p.Name, name))
		return
	}
	p.Name = name
	if err := p.Check(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if err := h.checkPatternKit(p); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	_, existed := cfg.PatternOf(song.ID, name)
	if _, lerr := h.ws.EditDefinition(id, "pattern saved", func(def []byte) ([]byte, error) { return config.SetPattern(def, song.ID, p) }); lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	status := http.StatusCreated
	if existed {
		status = http.StatusOK
	}
	api.WriteJSON(w, status, p)
}

// DELETE /api/projects/{id}/songs/{track}/patterns?name={pattern}
//
// The pattern is named in the query: a path with the name would clash with the delete of the chop of a take called "patterns".
func (h *Handler) handlePatternDelete(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.patternSong(w, r, true)
	if !ok {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "name: the pattern to delete goes in the query (DELETE .../patterns?name=groove)")
		return
	}
	file := config.PatternFile(song.ID, name)
	hadClip := false
	previous, lerr := h.ws.EditDefinition(id, "pattern removed", func(def []byte) ([]byte, error) {
		out, had, err := config.RemovePatternClip(def, song.ID, name)
		if err != nil {
			return nil, err
		}
		hadClip = had
		return config.RemovePattern(out, song.ID, name)
	})
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	// what it rendered goes with it: the part leaves the mix, which is mixed again without it
	if hadClip {
		if !h.renderPartsMixIfAny(w, r, id, song.ID, previous) {
			return
		}
	}
	_ = removeIfThere(filepath.Join(h.ws.SourcesDir(id), file))
	_ = removeIfThere(h.patternNotePath(id, file))
	w.WriteHeader(http.StatusNoContent)
}

// PatternGrid is the answer of GET .../patterns/{pattern}/grid: where each step of the pattern falls in the song.
type PatternGrid struct {
	Pattern string `json:"pattern"`
	// Source is "beats" (the beats followed in the audio of the song) or "bpm" (a steady tempo).
	Source string  `json:"source"`
	BPM    float64 `json:"bpm"`
	// Bars are where each bar of the pattern starts, in seconds.
	Bars  []PatternBar   `json:"bars"`
	Steps []pattern.Step `json:"steps"`
}

// PatternBar is the second where a bar starts.
type PatternBar struct {
	Bar int     `json:"bar"`
	At  float64 `json:"at"`
}

// GET /api/projects/{id}/songs/{track}/patterns/{pattern}/grid
//
// The step times of the pattern on the beats of the song's audio, from its first bar to its last, for a client to draw on the map of the song. The beats are the ones
// followed in the audio (a song that drifts keeps the pattern on its beat) or, when its pulse is not clear, a steady tempo; 422 when the song has neither.
func (h *Handler) handlePatternGrid(w http.ResponseWriter, r *http.Request) {
	id, cfg, song, ok := h.patternSong(w, r, false)
	if !ok {
		return
	}
	p, found := cfg.PatternOf(song.ID, r.PathValue("pattern"))
	if !found {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the song %q has no pattern %q", song.ID, r.PathValue("pattern")))
		return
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
	steps, _ := pattern.Steps(p, g)
	ans := PatternGrid{Pattern: p.Name, Source: g.Source(), BPM: round2(g.BPM), Bars: []PatternBar{}, Steps: steps}
	for b := p.FromBar; b < p.ToBar; b++ {
		ans.Bars = append(ans.Bars, PatternBar{Bar: b, At: math.Round(g.BarTime(b)*1000) / 1000})
	}
	api.WriteJSON(w, http.StatusOK, ans)
}
