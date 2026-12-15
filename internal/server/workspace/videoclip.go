package workspace

// videoclip.go turns a song of a music project into a video project: a plan (shots with their lyrics, camera
// movements and, when the assistant is available, the pictures to make) and the creation of the project that
// carries it, with the song as its soundtrack (see specs/music-studio).

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
)

// PeaksRate is the rate (Hz, mono) a song is decoded to for the drawing of its waveform and PeaksMaxBytes bounds the
// decoded audio held in memory (about 33 minutes). The music family draws the same waveform.
const (
	PeaksRate     = 8000
	PeaksMaxBytes = 64 << 20
)

// defaultTransition is the crossfade between the scenes of a videoclip.
const defaultTransition = 0.8

// SongTiming is the heard words of a song with the beats and sections around them, as a piece of the music motion mode keeps them (see
// songmap): what the cuts of a videoclip follow. Piece is the piece it was read from and Source says how its words were timed.
type SongTiming struct {
	Timing videoclip.Timing
	Piece  string
	Source string
}

// SongTimingFunc finds the heard words of a song (project, track, version); false when none were heard.
type SongTimingFunc func(project, trackID string, variant int) (SongTiming, bool)

// SetSongTiming gives the videoclip plan where to find the words of a song: without it every plan is the estimate.
func (h *Handler) SetSongTiming(f SongTimingFunc) { h.songTiming = f }

type videoclipPlanRequest struct {
	TrackID           string  `json:"track_id"`
	Variant           int     `json:"variant"`
	ShotSeconds       float64 `json:"shot_seconds"`
	TransitionSeconds float64 `json:"transition_seconds"`
	// AI asks the assistant (Ollama) for the pictures; without it, or when it cannot answer, each shot's prompt
	// is built from the style of the song and the lines it covers.
	AI    bool   `json:"ai"`
	Model string `json:"model"`
	// Provider replaces the routing of the assistant for this call only.
	Provider string `json:"provider"`
	// MinSeconds and MaxSeconds are the limits of a shot cut from the words of the song (4 and 8 s when zero).
	MinSeconds float64 `json:"min_seconds"`
	MaxSeconds float64 `json:"max_seconds"`
	// Engine is the animation engine the clips will be made with (wan when empty) and ClipSeconds the longest clip it makes, when the
	// default of the engine is not the wanted one: a shot longer than a clip (less the crossfade) is cut again for the model only.
	Engine      string  `json:"engine"`
	ClipSeconds float64 `json:"clip_seconds"`
}

type videoclipShot struct {
	ID        string   `json:"id"`
	Section   string   `json:"section"`
	Start     float64  `json:"start"`
	Seconds   float64  `json:"seconds"`
	Duration  float64  `json:"duration"`
	Lines     []string `json:"lines,omitempty"`
	Motion    string   `json:"motion"`
	Intensity float64  `json:"intensity"`
	Prompt    string   `json:"prompt"`
	// Words are the words sung inside the shot with their time in the song, Cut how its start was found (see videoclip.Cut*) and Snapped
	// that it moved onto a beat: only for a plan cut from the words of the song.
	Words   []videoclipWord `json:"words,omitempty"`
	Cut     string          `json:"cut,omitempty"`
	Snapped bool            `json:"snapped,omitempty"`
	// ModelParts are the pieces of the shot the animation engine makes it in when its clip is shorter than the shot (the shot keeps its cut).
	ModelParts []videoclipPart `json:"model_parts,omitempty"`
}

type videoclipPart struct {
	Start   float64 `json:"start"`
	Seconds float64 `json:"seconds"`
}

type videoclipWord struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Line  int     `json:"line"`
}

// Where the cuts of a plan come from (videoclipCut.By).
const (
	cutBySongMap  = "song_map"
	cutByEstimate = "estimate"
)

// videoclipCut says how the shots of a plan were cut: from the words heard in the song or estimated from the lyrics, and, when it could
// not be from the words, what to do to get better cuts.
type videoclipCut struct {
	By string `json:"by"`
	// Piece and WordsSource say which music motion piece the words were read from and how they were timed (song_map only).
	Piece       string `json:"piece,omitempty"`
	WordsSource string `json:"words_source,omitempty"`
	// MinSeconds and MaxSeconds are the limits the shots were cut between (Relaxed: the minimum had to be lowered to cut the song).
	MinSeconds float64 `json:"min_seconds,omitempty"`
	MaxSeconds float64 `json:"max_seconds,omitempty"`
	Relaxed    bool    `json:"relaxed,omitempty"`
	// ClipSeconds is the longest clip of the engine and SplitForModel how many shots were longer than a clip (less the crossfade) and
	// carry the parts the engine makes them in.
	ClipSeconds   float64 `json:"clip_seconds,omitempty"`
	SplitForModel int     `json:"split_for_model,omitempty"`
	// Snapped is how many cuts moved onto a beat and Kinds how many were found each way (line, pause, loudness, bar, beat, grid).
	Snapped int            `json:"snapped,omitempty"`
	Kinds   map[string]int `json:"kinds,omitempty"`
	// Note says why the plan is an estimate (estimate only); Hear is how to hear the words so the next plan can follow them.
	Note string `json:"note,omitempty"`
	Hear string `json:"hear,omitempty"`
}

// hearWords is what a plan with no heard words tells: the existing route that hears them.
const hearWords = "make a music-motion piece of this song and hear its words: POST /api/music-motion/pieces/{id}/transcribe, then plan again"

type videoclipPlan struct {
	Title             string   `json:"title"`
	Caption           string   `json:"caption"`
	AudioFile         string   `json:"audio_file"`
	AudioSeconds      float64  `json:"audio_seconds"`
	TransitionSeconds float64  `json:"transition_seconds"`
	SubjectPrompt     string   `json:"subject_prompt"`
	UsedAI            bool     `json:"used_ai"`
	Warnings          []string `json:"warnings,omitempty"`
	// AlignedCuts is how many of the cuts between the Sections sections were moved to a change of the song (an estimated plan).
	AlignedCuts int `json:"aligned_cuts,omitempty"`
	Sections    int `json:"sections,omitempty"`
	// Cut says where the shots were cut.
	Cut   videoclipCut    `json:"cut"`
	Shots []videoclipShot `json:"shots"`
}

// SongOf finds the exported song of a track in the project's manifest.
func (h *Handler) SongOf(projectID, trackID string, variant int) (export.MusicEntry, *config.Config, error) {
	cfg, err := h.ProjectConfig(projectID)
	if err != nil {
		return export.MusicEntry{}, nil, err
	}
	if cfg.Output.Mode != config.ModeMusic {
		return export.MusicEntry{}, nil, fmt.Errorf("project %q is not a music project", projectID)
	}
	raw, err := os.ReadFile(filepath.Join(h.ProjectDir(projectID), cfg.ExportDir(), "manifest.json"))
	if err != nil {
		return export.MusicEntry{}, nil, fmt.Errorf("the project has no songs yet: create them first")
	}
	var m export.MusicManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return export.MusicEntry{}, nil, fmt.Errorf("the manifest of the songs cannot be read: %w", err)
	}
	for _, e := range m.Tracks {
		if e.TrackID == trackID && e.Variant == variant {
			if _, err := os.Stat(filepath.Join(h.ProjectDir(projectID), e.File)); err != nil {
				return export.MusicEntry{}, nil, fmt.Errorf("the song %s is no longer in the project", e.File)
			}
			return e, cfg, nil
		}
	}
	return export.MusicEntry{}, nil, fmt.Errorf("track %q has no version %d among the songs of the project", trackID, variant+1)
}

// POST /api/projects/{id}/videoclip/plan
func (h *Handler) handleVideoclipPlan(w http.ResponseWriter, r *http.Request) {
	id, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	var req videoclipPlanRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	song, cfg, err := h.SongOf(id, req.TrackID, req.Variant)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	lyrics := ""
	if !song.Instrumental {
		lyrics = song.LyricsSung
		if strings.TrimSpace(lyrics) == "" {
			lyrics = song.LyricsRequested
		}
	}
	trans := req.TransitionSeconds
	if trans == 0 {
		trans = defaultTransition
	}
	clip := req.ClipSeconds
	if clip <= 0 {
		clip = videoclip.ClipSecondsOf(req.Engine)
	}
	var shots []videoclip.Shot
	var aligned int
	cut := videoclipCut{By: cutByEstimate, Hear: hearWords, Note: "the words of this song have not been heard: the cuts are estimated from the lyrics"}
	if song.Instrumental {
		cut.Hear, cut.Note = "", "the song has no words: it is cut evenly"
	}
	if !song.Instrumental && h.songTiming != nil {
		if st, found := h.songTiming(id, req.TrackID, req.Variant); found {
			opts := videoclip.Options{AudioSeconds: song.AudioSeconds, ShotSeconds: req.ShotSeconds, TransitionSeconds: trans, Timing: &st.Timing,
				MinPieceSeconds: req.MinSeconds, MaxPieceSeconds: req.MaxSeconds, ClipSeconds: clip}
			m, rep, merr := videoclip.BuildFromMap(opts)
			if merr == nil {
				var nsplit int
				if nsplit, merr = videoclip.SplitForModel(m, opts); merr == nil {
					shots = m
					cut = videoclipCut{By: cutBySongMap, Piece: st.Piece, WordsSource: st.Source, MinSeconds: rep.Min, MaxSeconds: rep.Max, Relaxed: rep.Relaxed,
						ClipSeconds: clip, SplitForModel: nsplit, Snapped: rep.Snapped, Kinds: rep.Kinds}
				}
			}
			if merr != nil {
				cut.Note = "the words heard in this song could not be used (" + merr.Error() + "): the cuts are estimated from the lyrics"
			}
		}
	}
	if shots == nil {
		var err error
		env := h.songEnvelope(r.Context(), id, song.File)
		shots, aligned, err = videoclip.BuildAligned(videoclip.Options{Lyrics: lyrics, AudioSeconds: song.AudioSeconds, ShotSeconds: req.ShotSeconds, TransitionSeconds: trans, Envelope: env})
		if err != nil {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
			return
		}
	}
	title := song.Title
	if title == "" {
		for _, t := range cfg.Tracks {
			if t.ID == song.TrackID {
				title = t.DisplayTitle()
			}
		}
	}
	sections := len(videoclip.ParseLyrics(lyrics))
	plan := videoclipPlan{AlignedCuts: aligned, Sections: sections, Cut: cut, Title: title, Caption: song.Caption, AudioFile: song.File, AudioSeconds: song.AudioSeconds, TransitionSeconds: trans}
	prompts := make([]string, len(shots))
	if req.AI {
		// No consent is an answer of its own, not a plan that quietly goes without the assistant.
		if err := llm.Check(settings.TaskAssistant, req.Provider); err != nil && api.WriteRoutingError(w, err) {
			return
		}
		sb, werr := h.storyboard(llm.WithProvider(r.Context(), req.Provider), song.Caption, title, shots, req.Model)
		if werr != nil {
			plan.Warnings = append(plan.Warnings, "the assistant could not write the pictures ("+werr.Error()+"): they come from the style and the lyrics")
		} else {
			plan.UsedAI, plan.SubjectPrompt, prompts = true, sb.Subject, sb.Prompts
		}
	}
	for i, sh := range shots {
		p := prompts[i]
		if p == "" {
			p = videoclip.FallbackPrompt(song.Caption, sh)
		}
		plan.Shots = append(plan.Shots, videoclipShot{
			ID: sh.ID, Section: sh.Section, Start: sh.Start, Seconds: sh.Seconds, Duration: sh.Duration,
			Lines: sh.Lines, Motion: sh.Motion, Intensity: sh.Intensity, Prompt: p, Cut: sh.Cut, Snapped: sh.Snapped,
			Words: wordsOfShot(sh.Words), ModelParts: partsOfShot(sh.Parts),
		})
	}
	if plan.SubjectPrompt == "" {
		plan.SubjectPrompt = "cinematic music video, " + strings.TrimSpace(song.Caption)
	}
	api.WriteJSON(w, http.StatusOK, plan)
}

func partsOfShot(parts []videoclip.Part) []videoclipPart {
	var out []videoclipPart
	for _, p := range parts {
		out = append(out, videoclipPart{Start: p.Start, Seconds: p.Seconds})
	}
	return out
}

func wordsOfShot(words []videoclip.Word) []videoclipWord {
	var out []videoclipWord
	for _, w := range words {
		out = append(out, videoclipWord{Text: w.Text, Start: w.Start, End: w.End, Line: w.Line})
	}
	return out
}

// songEnvelope reads the loudness of an exported song over time, so the cuts of the video can follow the song;
// nil when ffmpeg is missing or cannot read it (the cuts then follow the text alone).
func (h *Handler) songEnvelope(ctx context.Context, projectID, rel string) []float64 {
	if _, err := h.host.LookPath("ffmpeg"); err != nil {
		return nil
	}
	full, ok := h.ConfinedArtifactPath(projectID, filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel))))
	if !ok {
		return nil
	}
	raw, err := h.host.Runner().Run(ctx, "ffmpeg", []string{"-v", "error", "-i", full, "-vn", "-ac", "1", "-ar", strconv.Itoa(PeaksRate), "-f", "f32le", "-"})
	if err != nil || len(raw) > PeaksMaxBytes {
		return nil
	}
	samples := make([]float32, len(raw)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return videoclip.Envelope(samples, PeaksRate)
}

// storyboard asks the assistant, unless a run is in progress (it needs several GB of memory).
func (h *Handler) storyboard(ctx context.Context, style, title string, shots []videoclip.Shot, model string) (assist.Storyboard, error) {
	if id, busy := h.rm.anyBusy(); busy && api.NeedsLocalMemory(ctx, settings.TaskAssistant) {
		return assist.Storyboard{}, fmt.Errorf("run %s is in progress and the assistant waits for it", id)
	}
	briefs := make([]assist.ShotBrief, len(shots))
	for i, sh := range shots {
		briefs[i] = assist.ShotBrief{Section: sh.Section, Lines: sh.Lines}
	}
	run := h.Overrides.StoryboardRun
	if run == nil {
		run = defaultAssistStoryboard
	}
	return run(ctx, style, title, briefs, model)
}

func defaultAssistStoryboard(ctx context.Context, style, title string, shots []assist.ShotBrief, model string) (assist.Storyboard, error) {
	a, err := assist.ForContext(ctx, model)
	if err != nil {
		return assist.Storyboard{}, err
	}
	return a.Storyboard(ctx, style, title, shots)
}

type videoclipCreateRequest struct {
	TrackID string `json:"track_id"`
	Variant int    `json:"variant"`
	// ID is the new project; YAML its scenes.yaml, which names the song as its soundtrack (bgm.file).
	ID   string `json:"id"`
	YAML string `json:"yaml"`
}

// POST /api/projects/{id}/videoclip — creates the video project of a song.
func (h *Handler) handleVideoclipCreate(w http.ResponseWriter, r *http.Request) {
	id, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	var req videoclipCreateRequest
	api.RaiseBodyLimit(w, r, 4<<20)
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if !api.ProjectIDPattern.MatchString(req.ID) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid project id %q", req.ID))
		return
	}
	if h.ProjectExists(req.ID) || api.DirExists(h.ProjectDir(req.ID)) {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q already exists", req.ID))
		return
	}
	song, _, err := h.SongOf(id, req.TrackID, req.Variant)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	cfg, err := config.LoadBytes([]byte(req.YAML))
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if cfg.Output.Mode != config.ModeVideo || cfg.BGM == nil || cfg.BGM.File == "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the videoclip must be a video project whose soundtrack (bgm.file) is the song")
		return
	}
	if ext := strings.ToLower(filepath.Ext(cfg.BGM.File)); ext != strings.ToLower(filepath.Ext(song.File)) {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("bgm.file %q must have the song's extension %s", cfg.BGM.File, filepath.Ext(song.File)))
		return
	}
	if err := h.materializeProject(req.ID, []byte(req.YAML)); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	fail := func(status int, code, msg string) {
		_ = h.removeProjectFiles(req.ID)
		api.WriteError(w, status, code, msg)
	}
	src := filepath.Join(h.ProjectDir(id), song.File)
	dstDir := filepath.Join(h.ProjectDir(req.ID), config.SourcesSubdir)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		fail(http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if err := export.CopyFile(src, filepath.Join(dstDir, cfg.BGM.File)); err != nil {
		fail(http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot copy the song: %v", err))
		return
	}
	if err := h.validateInDir(cfg, h.ProjectDir(req.ID)); err != nil {
		fail(http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusCreated, map[string]string{"id": req.ID})
}
