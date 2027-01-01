package music

// storyvoices.go: the voices of a story's characters (design D3). Each member of the cast speaks with a Piper voice of the story's language, chosen from the
// installed ones (the gender comes from what the story says of the character and from the voice's own card, never from a name), changeable by the person. Each
// line is spoken once to know how long it takes (kept by what makes it, like a narration), and the shots are cut by those times.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
	"veritmo/internal/server/api"
	"veritmo/internal/server/models"
	"veritmo/internal/speech/chatbox"
	"veritmo/internal/speech/tts"
	"veritmo/internal/story"
)

// storyLinesDir is the folder of the story where the spoken lines are kept.
const storyLinesDir = "lines"

// storyVoices are the voices installed, with what is known of them.
func (h *Handler) storyVoices() []story.VoiceInfo {
	kind, ok := models.FindKind("voice")
	if !ok {
		return nil
	}
	genders := map[string]string{}
	for _, e := range h.models.InstalledCatalog() {
		if e.Kind != "voice" || e.Gender == "" {
			continue
		}
		for _, f := range e.Files {
			genders[f.Name] = e.Gender
		}
	}
	return story.ReadVoices(h.models.KindDir(kind), "voices/", func(file string) string { return genders[file] })
}

// storyVoicesChecked are the voices a story may use: the installed Piper ones and the voices of the library of reference voices (as the names a scene writes
// them with), for the check of what a member has.
func (h *Handler) storyVoicesChecked() []story.VoiceInfo {
	infos := h.storyVoices()
	for _, v := range h.chatboxLibrary().List() {
		if !v.Valid {
			continue
		}
		infos = append(infos, story.VoiceInfo{File: tts.ChatboxPrefix + v.ID, Language: v.Language}, story.VoiceInfo{File: tts.ChatboxPrefix + v.ID + "@" + tts.EngineChatterbox, Language: v.Language},
			story.VoiceInfo{File: tts.ChatboxPrefix + v.ID + "@" + tts.EngineQwen3, Language: v.Language})
	}
	return infos
}

// chatboxCandidates are the voices of the library that speak the language of a story, one for each engine whose models are installed.
func (h *Handler) chatboxCandidates(language string) []story.Candidate {
	out := []story.Candidate{}
	engines := chatbox.Engines(h.chatboxWeightsDir())
	for _, v := range h.chatboxLibrary().List() {
		if !v.Valid || !sameLanguage(language, v.Language) {
			continue
		}
		for _, e := range engines {
			out = append(out, story.Candidate{Voice: tts.ChatboxRef{ID: v.ID, Engine: e}.String(), Language: v.Language, Label: fmt.Sprintf("%s (%s)", v.Name, chatboxEngineLabel(e)), Engine: e})
		}
	}
	return out
}

func chatboxEngineLabel(engine string) string {
	if engine == tts.EngineQwen3 {
		return "Qwen3-TTS"
	}
	return "Chatterbox"
}

// sameLanguage says whether a voice of a language speaks a story's (es speaks es_MX and es_ES, and the other way round).
func sameLanguage(story, voice string) bool {
	family := func(l string) string {
		return strings.ToLower(strings.SplitN(strings.ReplaceAll(strings.TrimSpace(l), "-", "_"), "_", 2)[0])
	}
	return family(story) != "" && family(story) == family(voice)
}

// storyInstallHint is a voice of the catalog that is not installed, in the story's language, with how to install it.
type storyInstallHint struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Gender  string `json:"gender,omitempty"`
	Install string `json:"install"`
}

// storyMissingVoices lists the catalog's voices of the language that are not installed yet.
func (h *Handler) storyMissingVoices(language string) []storyInstallHint {
	var out []storyInstallHint
	for _, e := range h.models.InstalledCatalog() {
		if e.Kind != "voice" || e.Installed || len(e.Files) == 0 {
			continue
		}
		file := e.Files[0].Name
		code := file
		if i := strings.Index(file, "-"); i > 0 {
			code = file[:i]
		}
		if !strings.EqualFold(strings.SplitN(strings.ReplaceAll(code, "-", "_"), "_", 2)[0], strings.SplitN(strings.ReplaceAll(language, "-", "_"), "_", 2)[0]) {
			continue
		}
		out = append(out, storyInstallHint{ID: e.ID, Name: e.Name, Gender: e.Gender, Install: fmt.Sprintf(`POST /api/downloads {"id": %q}`, e.ID)})
	}
	return out
}

// storyTTS lets the command runner run Piper.
type storyTTS struct{ r runner.CommandRunner }

func (a storyTTS) Run(ctx context.Context, name string, args []string, stdin io.Reader, stdout io.Writer) (string, error) {
	var opts []runner.Option
	if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		opts = append(opts, runner.WithStdin(data))
	}
	out, err := a.r.Run(ctx, name, args, opts...)
	if err != nil {
		return "", err
	}
	_, err = stdout.Write(out)
	return "", err
}

// voiceFile is where the file of a voice named as a project does ("voices/es_ES-x.onnx") is on this machine.
func (h *Handler) voiceFile(voice string) (string, bool) {
	if tts.IsChatbox(voice) {
		// a voice cloned from a clip has no file: the library has it and its engine has its models; the "file" is the name the runner speaks
		return voice, h.chatboxVoiceAvailable(voice) == nil
	}
	kind, ok := models.FindKind("voice")
	if !ok || path.Dir(path.Clean(voice)) != "voices" || !strings.HasSuffix(voice, ".onnx") {
		return "", false
	}
	f := filepath.Join(h.models.KindDir(kind), path.Base(voice))
	for _, p := range []string{f, f + ".json"} {
		if _, err := os.Stat(p); err != nil {
			return "", false
		}
	}
	return f, true
}

// sayLine speaks a line with a voice once and says how long it takes: the file is kept in the story's lines folder under the hash of what makes it, so the same
// line with the same voice is never spoken twice.
func (h *Handler) sayLine(ctx context.Context, c storyCtx, v story.Voice, text string) (float64, error) {
	file, ok := h.voiceFile(v.Voice)
	if !ok {
		return 0, reason.Missing(v.Voice, "voice", "", fmt.Errorf("the voice %s is not installed", v.Voice))
	}
	if err := os.MkdirAll(filepath.Join(c.dir, storyLinesDir), 0o755); err != nil {
		return 0, err
	}
	hash := cache.AudioHash(cache.AudioParams{Text: text, Speed: 1, Voice: tts.CacheVoice(v.Voice), Speaker: v.Speaker})
	out := filepath.Join(c.dir, storyLinesDir, hash+".wav")
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		if err := tts.SynthesizeSpeaker(ctx, storyTTS{h.host.Runner()}, text, 1, file, v.Speaker, out); err != nil {
			return 0, fmt.Errorf("the voice %s could not speak: %w", v.Voice, err)
		}
	}
	d, err := probe.Duration(ctx, h.host.Runner(), out)
	if err != nil {
		return 0, err
	}
	return d.Seconds(), nil
}

// measureStory speaks every line of the beats that has a voice and keeps how long each takes (the shots are cut by it). A voice that cannot speak is an error
// that names it.
func (h *Handler) measureStory(ctx context.Context, c storyCtx, st *story.State) error {
	st.Measured = story.Durations{}
	if st.Plan == nil {
		return nil
	}
	for _, b := range st.Plan.Beats {
		for _, l := range b.Lines {
			v, ok := st.Voices[l.Who]
			if !ok || v.Voice == "" {
				continue
			}
			key := story.DurationKey(v, l.Text)
			if _, done := st.Measured[key]; done {
				continue
			}
			sec, err := h.sayLine(ctx, c, v, l.Text)
			if err != nil {
				return err
			}
			st.Measured[key] = sec
		}
	}
	return nil
}

// storyVoicesView is what the voices step answers: for each member who speaks, their voice and a line to listen to, and what the person can choose from.
type storyVoicesView struct {
	Language string             `json:"language"`
	Members  []storyMemberVoice `json:"members"`
	Offered  story.Offered      `json:"offered"`
	// Missing are the speaking members with no voice of the language installed; Install lists the voices of the catalog that would give them one.
	Missing []string           `json:"missing,omitempty"`
	Install []storyInstallHint `json:"install,omitempty"`
	Notes   []string           `json:"notes,omitempty"`
	Faults  []string           `json:"faults,omitempty"`
}

// storyMemberVoice is a member of the cast and the voice they have. The dashboard plays it with POST /api/tts/preview {text: sample, voice, speaker}.
type storyMemberVoice struct {
	Name   string       `json:"name"`
	Gender string       `json:"gender,omitempty"`
	Speaks bool         `json:"speaks"`
	Voice  *story.Voice `json:"voice,omitempty"`
	Label  string       `json:"label,omitempty"`
	// Sample is the first line the member says (to listen to the voice with it).
	Sample string `json:"sample,omitempty"`
}

func (h *Handler) voicesViewOf(st story.State, assign *story.Assignment) storyVoicesView {
	infos := h.storyVoices()
	v := storyVoicesView{Language: st.Input.Language, Offered: story.Offer(infos, st.Input.Language)}
	v.Offered.Chatbox = h.chatboxCandidates(st.Input.Language)
	if st.Treatment == nil {
		return v
	}
	cands := story.Candidates(infos, st.Input.Language)
	label := func(vc story.Voice) string {
		for _, c := range cands {
			if c.Voice == vc.Voice && c.Speaker == vc.Speaker {
				return c.Label
			}
		}
		if ref, err := tts.ParseChatbox(vc.Voice); err == nil {
			name := ref.ID
			if lv, ok := h.chatboxLibrary().Get(ref.ID); ok && lv.Name != "" {
				name = lv.Name
			}
			engine := ref.Engine
			if engine == "" {
				if lv, ok := h.chatboxLibrary().Get(ref.ID); ok {
					engine = lv.Engine
				}
			}
			return fmt.Sprintf("%s (%s)", name, chatboxEngineLabel(engine))
		}
		return strings.TrimSuffix(path.Base(vc.Voice), ".onnx")
	}
	samples := map[string]string{}
	if st.Plan != nil {
		for _, b := range st.Plan.Beats {
			for _, l := range b.Lines {
				if _, has := samples[strings.ToLower(l.Who)]; !has {
					samples[strings.ToLower(l.Who)] = l.Text
				}
			}
		}
	}
	for _, m := range st.Treatment.Cast {
		mv := storyMemberVoice{Name: m.Name, Gender: st.Treatment.Genders[m.Name], Sample: samples[strings.ToLower(m.Name)]}
		mv.Speaks = mv.Sample != ""
		if vc, ok := st.Voices[m.Name]; ok && vc.Voice != "" {
			vc := vc
			mv.Voice, mv.Label = &vc, label(vc)
		}
		v.Members = append(v.Members, mv)
	}
	if st.Plan != nil {
		v.Faults = story.CheckVoices(*st.Treatment, *st.Plan, st.Voices, h.storyVoicesChecked())
	}
	if assign != nil {
		v.Missing, v.Notes = assign.Missing, assign.Notes
	} else {
		for _, f := range v.Faults {
			if strings.HasSuffix(f, "and has no voice") {
				v.Missing = append(v.Missing, strings.TrimSuffix(f, " speaks and has no voice"))
			}
		}
	}
	if len(v.Missing) > 0 || len(cands) == 0 {
		v.Install = h.storyMissingVoices(st.Input.Language)
	}
	return v
}

// GET /api/projects/{id}/story/voices
//
// The voices of the cast: the voice each member has (and a line to listen to it with POST /api/tts/preview), the installed voices of the story's language
// offered apart by the gender their card says, and, for what is missing, the voices of the catalog to install with the command that installs them.
func (h *Handler) handleStoryVoicesGet(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	api.WriteJSON(w, http.StatusOK, h.voicesViewOf(st, nil))
}

// POST /api/projects/{id}/story/voices
//
// Gives each member of the cast a voice of the story's language that matches what the story says of them and that no other member has when there is one
// (the person changes them with PUT). A member for whom no voice of the language is installed is listed in `missing` with the voices to install. The lines are
// spoken once to know how long they take. It needs the approved beats.
func (h *Handler) handleStoryVoicesAssign(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Plan == nil || !st.Plan.Approved {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the beats are not approved yet: the voices are chosen for the people who speak in them")
		return
	}
	before := partsByBeat(st)
	a := story.Assign(*st.Treatment, h.storyVoices(), st.Input.Language)
	st.Voices = a.Voices
	if err := h.measureStory(r.Context(), c, &st); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	dropPromptsOfRecutBeats(&st, before)
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, h.voicesViewOf(st, &a))
}

// PUT /api/projects/{id}/story/voices   {voices: {"<member>": {voice, speaker?}}}
//
// The person's own choice of voices. Each must be an installed voice (voices/<file>.onnx) and a speaker it has; a member that is not in the cast is refused.
// The lines are spoken again to know how long they take.
func (h *Handler) handleStoryVoicesSave(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	var in struct {
		Voices map[string]story.Voice `json:"voices"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil || st.Plan == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this story has no treatment and beats yet")
		return
	}
	voices := map[string]story.Voice{}
	for name, v := range in.Voices {
		m, _, ok := st.Treatment.Member(name)
		if !ok {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("%q is not in the cast", name))
			return
		}
		file, ok := h.voiceFile(v.Voice)
		if !ok {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("the voice %q of %s is not installed (voices/<file>.onnx with its .onnx.json)", v.Voice, m.Name))
			return
		}
		n := tts.SpeakerCount(file)
		if tts.IsChatbox(file) {
			n = 1
		}
		if v.Speaker < 0 || v.Speaker >= n {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("speaker %d does not exist in %s (0 to %d)", v.Speaker, v.Voice, n-1))
			return
		}
		voices[m.Name] = v
	}
	before := partsByBeat(st)
	st.Voices = voices
	if err := h.measureStory(r.Context(), c, &st); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	dropPromptsOfRecutBeats(&st, before)
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, h.voicesViewOf(st, nil))
}

// partsByBeat is how many shots each beat is cut into with the voices and times the story has now.
func partsByBeat(st story.State) map[int]int {
	if st.Plan == nil {
		return nil
	}
	return story.PartsOf(story.Shots(st.Plan.Beats, st.Voices, st.Measured))
}

// dropPromptsOfRecutBeats forgets the prompts of the beats that are cut into other shots than before (a voice that speaks slower makes a beat longer): the
// prompts of the others stay, since their shots are the same.
func dropPromptsOfRecutBeats(st *story.State, before map[int]int) {
	after := partsByBeat(*st)
	for beat, n := range after {
		if before[beat] == n {
			continue
		}
		for id := range st.Prompts {
			if strings.HasPrefix(id, fmt.Sprintf("b%02d", beat+1)) {
				delete(st.Prompts, id)
			}
		}
	}
}
