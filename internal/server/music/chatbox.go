package music

// chatbox.go: the voices cloned from a reference clip (Chatterbox and Qwen3-TTS, through the Chatbox service) as an option beside Piper: the library of
// reference voices, the service that speaks them and what a launch checks. See specs/chatbox-voices.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
	"veritmo/internal/speech/chatbox"
	"veritmo/internal/speech/tts"
)

// engineChatbox is the Chatbox voice service: not a generator either.
const engineChatbox = "chatbox"

// maxChatboxUpload is the biggest upload of a voice (what the service takes).
const maxChatboxUpload = 32 << 20

func (h *Handler) chatboxWeightsDir() string {
	if h.chatboxWeights != "" {
		return h.chatboxWeights
	}
	abs, err := filepath.Abs(chatbox.WeightsDir)
	if err != nil {
		return chatbox.WeightsDir
	}
	return abs
}

// chatboxLibrary is the library of reference voices (the folder the service reads).
func (h *Handler) chatboxLibrary() *chatbox.Library {
	h.chatboxOnce.Do(func() {
		dir := filepath.Join(h.host.AssetsRoot(), "chatbox-voices")
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		h.chatbox = &chatbox.Library{Dir: dir, Runner: h.host.Runner()}
	})
	return h.chatbox
}

func (h *Handler) chatboxToken() string {
	t, _ := chatbox.Token(settings.Key, settings.SetKey)
	return t
}

func (h *Handler) chatboxEngine() chatbox.Engine {
	return chatbox.Engine{
		Runner: h.heartMulaRunnerOrDefault(), Models: h.chatboxWeightsDir(), Voices: h.chatboxLibrary().Dir,
		Token: h.chatboxToken, Services: h.host.Services(),
	}
}

// ChatboxRevision is what the cache key of the audio of a Chatbox voice carries (the server hands it to tts.Revision).
func (h *Handler) ChatboxRevision(voice string) string { return h.chatboxLibrary().Revision(voice) }

// SpeechRunner makes a command runner that speaks the Chatbox voices and runs everything else with base. It never starts the service (like HeartMuLa and
// DiffRhythm2, the person starts it from the Environment screen): a stopped one is answered with "start it from the Environment screen".
func (h *Handler) SpeechRunner(base runner.CommandRunner) runner.CommandRunner {
	return chatbox.Router{
		Inner: base,
		Seed:  h.chatboxLibrary().SeedOf,
		Check: func(ref tts.ChatboxRef) error { return h.chatboxVoiceAvailable(ref.String()) },
		Client: func(ctx context.Context) (*chatbox.Client, error) {
			return h.openChatbox(ctx)
		},
	}
}

// openChatbox returns a client of the running service, or the reason it is not (a stopped one included: the person starts it).
func (h *Handler) openChatbox(ctx context.Context) (*chatbox.Client, error) {
	mc, err := h.chatboxEngine().Core().Open(ctx) // NoStart: it only finds a running one
	if err != nil {
		return nil, err
	}
	return &chatbox.Client{BaseURL: mc.BaseURL, Token: h.chatboxToken()}, nil
}

// chatboxUnavailable answers a service that cannot speak.
func chatboxUnavailable(w http.ResponseWriter, err error) {
	var ue *musicsvc.UnavailableError
	var ce *chatbox.Error
	var ve *chatbox.VoiceError
	switch {
	case errors.As(err, &ve) && ve.Missing:
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, ve.Msg)
	case errors.As(err, &ve):
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, ve.Msg)
	case errors.As(err, &ue):
		msg := ue.Detail
		if ue.Reason == musicsvc.ReasonNoWeights {
			msg += ". " + chatbox.ModelsHint
		}
		api.WriteJSON(w, http.StatusServiceUnavailable, api.APIError{Error: api.APIErrorBody{Code: api.CodeUnavailable, Message: msg, Reason: ue.Reason}})
	case errors.As(err, &ce) && ce.Status == http.StatusNotFound:
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, ce.Message)
	case errors.As(err, &ce) && (ce.Status == http.StatusUnprocessableEntity || ce.Status == http.StatusBadRequest):
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, ce.Message)
	case errors.As(err, &ce) && ce.Status == http.StatusServiceUnavailable:
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, ce.Message)
	default:
		api.WriteError(w, http.StatusBadGateway, api.CodeUnavailable, err.Error())
	}
}

// chatboxVoiceAvailable says whether a Chatbox voice of a scene or a story can be spoken now: it is in the library and, when the service is running,
// its engine has its models. It answers the reason in words when not.
func (h *Handler) chatboxVoiceAvailable(voice string) error {
	ref, err := tts.ParseChatbox(voice)
	if err != nil {
		return err
	}
	v, ok := h.chatboxLibrary().Get(ref.ID)
	if !ok || !v.Valid {
		return &chatbox.VoiceError{Msg: fmt.Sprintf("the voice %s is not in the library of reference voices (PUT /api/voices/chatbox/%s)", voice, ref.ID), Missing: true}
	}
	engine := ref.Engine
	if engine == "" {
		engine = v.Engine
	}
	for _, e := range chatbox.Engines(h.chatboxWeightsDir()) {
		if e == engine {
			return nil
		}
	}
	return &chatbox.VoiceError{Msg: fmt.Sprintf("the voice %s is spoken with %s and its models are not installed: %s", voice, engine, chatbox.ModelsHint)}
}

// chatboxVoicesOf lists the Chatbox voices a project names (its default voice, its scenes' and their lines').
func chatboxVoicesOf(cfg *config.Config) []string {
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if tts.IsChatbox(v) && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	add(cfg.Defaults.Voice)
	for _, sc := range cfg.Scenes {
		add(sc.Voice)
		for _, l := range sc.Lines {
			add(l.Voice)
		}
	}
	return out
}

// chatboxPreflight refuses to queue a run that speaks Chatbox voices when one is not in the library, its engine has no models or the service is stopped
// (a run never starts it: it would take the card from the pictures and the clips).
func (h *Handler) chatboxPreflight(cfg *config.Config) *workspace.LaunchError {
	if cfg == nil {
		return nil
	}
	voices := chatboxVoicesOf(cfg)
	if len(voices) == 0 {
		return nil
	}
	for _, v := range voices {
		if err := h.chatboxVoiceAvailable(v); err != nil {
			return &workspace.LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
		}
	}
	core := h.chatboxEngine().Core()
	a := core.Availability(context.Background())
	h.overlay(engineChatbox, &a)
	if a.Reason == musicsvc.ReasonNoService || a.Reason == musicsvc.ReasonNoWeights {
		msg := a.Detail
		if a.Reason == musicsvc.ReasonNoWeights {
			msg += ". " + chatbox.ModelsHint
		}
		return &workspace.LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: msg, Reason: a.Reason}
	}
	if a.Container == nil || a.Container.State != musicsvc.StateRunning {
		return &workspace.LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeEngineNotRunning,
			Msg: "the project speaks Chatbox voices and the chatbox service is not running: start it from the Environment screen", Reason: musicsvc.ReasonNotRunning}
	}
	return nil
}

// --- the library ----------------------------------------------------------------------------------

type chatboxEngineView struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
}

type chatboxLibraryView struct {
	// Service is the Chatbox service of this machine: its availability and, when it is not usable, why.
	Service musicsvc.Availability `json:"service"`
	// Engines say which engine has its models in place (the service loads one when it is first used).
	Engines []chatboxEngineView `json:"engines"`
	Voices  []chatbox.Voice     `json:"voices"`
}

// GET /api/voices/chatbox -> {service, engines, voices}
//
// The library of reference voices. It reads the folder and starts nothing; a clip is never part of the answer.
func (h *Handler) handleChatboxVoices(w http.ResponseWriter, r *http.Request) {
	core := h.chatboxEngine().Core()
	a := core.Availability(r.Context())
	h.overlay(engineChatbox, &a)
	have := map[string]bool{}
	for _, e := range chatbox.Engines(h.chatboxWeightsDir()) {
		have[e] = true
	}
	api.WriteJSON(w, http.StatusOK, chatboxLibraryView{
		Service: a,
		Engines: []chatboxEngineView{{Name: tts.EngineChatterbox, Installed: have[tts.EngineChatterbox]}, {Name: tts.EngineQwen3, Installed: have[tts.EngineQwen3]}},
		Voices:  h.chatboxLibrary().List(),
	})
}

// PUT /api/voices/chatbox/{id}   multipart: clip (any audio), name, language, engine?, transcript?, consent=true
//
// Creates or replaces a voice. The person declares (consent) that the voice is theirs or that its owner agreed; the clip is converted to a WAV of 3 to 30
// seconds, handed to the running service and kept only in the library: it is never returned or exported.
func (h *Handler) handleChatboxVoicePut(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !tts.ValidChatboxID(id) {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the id of a voice is lowercase letters, digits and hyphens, up to 64 characters")
		return
	}
	api.RaiseBodyLimit(w, r, maxChatboxUpload+(1<<20))
	r.Body = http.MaxBytesReader(w, r.Body, maxChatboxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("the body must be multipart/form-data with the clip (up to %d MB): %v", maxChatboxUpload>>20, err))
		return
	}
	defer r.MultipartForm.RemoveAll()
	if strings.ToLower(strings.TrimSpace(r.FormValue("consent"))) != "true" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "consent is required: say (consent=true) that the voice is yours or that its owner agreed to its use")
		return
	}
	name, language, engine, transcript := strings.TrimSpace(r.FormValue("name")), strings.TrimSpace(r.FormValue("language")), strings.TrimSpace(r.FormValue("engine")), strings.TrimSpace(r.FormValue("transcript"))
	switch {
	case name == "" || len([]rune(name)) > 100:
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "name is required, up to 100 characters")
		return
	case language == "":
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "language is required (es, en, ...)")
		return
	case engine != "" && !tts.ValidChatboxEngine(engine):
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("engine must be %s or %s", tts.EngineChatterbox, tts.EngineQwen3))
		return
	case len([]rune(transcript)) > 1000:
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the transcript is up to 1000 characters")
		return
	}
	f, _, err := r.FormFile("clip")
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the form has no clip (the audio of the voice)")
		return
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxChatboxUpload+1))
	if err != nil || len(raw) > maxChatboxUpload {
		api.WriteError(w, http.StatusRequestEntityTooLarge, api.CodeInvalid, fmt.Sprintf("the clip is bigger than %d MB", maxChatboxUpload>>20))
		return
	}
	lib := h.chatboxLibrary()
	wav, _, err := chatbox.PrepareClip(r.Context(), h.host.Runner(), raw)
	if err != nil {
		var ce *chatbox.ClipError
		if errors.As(err, &ce) {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, ce.Msg)
		} else {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		}
		return
	}
	_, replaced := lib.Get(id)
	c, err := h.openChatbox(r.Context())
	if err != nil {
		chatboxUnavailable(w, err)
		return
	}
	if _, err := c.PutVoice(r.Context(), chatbox.Upload{ID: id, Name: name, Language: language, Engine: engine, Transcript: transcript, Clip: wav}); err != nil {
		chatboxUnavailable(w, err)
		return
	}
	if _, err := lib.Record(id, wav); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	v, _ := lib.Get(id)
	status := http.StatusCreated
	if replaced {
		status = http.StatusOK
	}
	api.WriteJSON(w, status, v)
}

// DELETE /api/voices/chatbox/{id} -> 204
func (h *Handler) handleChatboxVoiceDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !tts.ValidChatboxID(id) {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "there is no such voice")
		return
	}
	lib := h.chatboxLibrary()
	if _, ok := lib.Get(id); !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the library has no voice %q", id))
		return
	}
	if err := lib.Delete(id); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
