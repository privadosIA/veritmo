package music

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/speech/chatbox"
)

// runFakeChatbox is the Chatbox service for the tests: the test binary answers /health, /speech and the voices of the folder it was given, on the
// address the server chose (CHATBOX_LISTEN), as the real service does.
func runFakeChatbox() {
	voices, token := os.Getenv("CHATBOX_VOICES"), os.Getenv("CHATBOX_ADMIN_TOKEN")
	mux := http.NewServeMux()
	fail := func(w http.ResponseWriter, status int, code, msg string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": code, "message": msg}})
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"version":"0.1.0","device":{"requested":"` + os.Getenv("CHATBOX_DEVICE") + `","in_use":"cpu","fallback":null},"engines":[],"writes_enabled":true}`))
	})
	mux.HandleFunc("POST /speech", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text, Voice, Engine string
			Seed                uint64
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, err := os.Stat(filepath.Join(voices, body.Voice, "voice.json")); err != nil {
			fail(w, http.StatusNotFound, "voice_not_found", "there is no voice '"+body.Voice+"'")
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write([]byte("RIFF" + body.Voice + "/" + body.Engine + "/" + strconv.FormatUint(body.Seed, 10) + ":" + body.Text))
	})
	mux.HandleFunc("PUT /voices/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || token == "" {
			fail(w, http.StatusUnauthorized, "unauthorized", "the token is missing or wrong")
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			fail(w, http.StatusBadRequest, "invalid_request", err.Error())
			return
		}
		if r.FormValue("language") == "xx" {
			fail(w, http.StatusUnprocessableEntity, "voice_invalid", "no engine speaks the language xx")
			return
		}
		f, _, err := r.FormFile("clip")
		if err != nil {
			fail(w, http.StatusBadRequest, "invalid_request", "no clip")
			return
		}
		defer f.Close()
		clip, _ := io.ReadAll(f)
		id := r.PathValue("id")
		status := http.StatusCreated
		if _, err := os.Stat(filepath.Join(voices, id)); err == nil {
			status = http.StatusOK
		}
		_ = os.MkdirAll(filepath.Join(voices, id), 0o755)
		engine := r.FormValue("engine")
		if engine == "" {
			engine = "chatterbox"
		}
		manifest, _ := json.Marshal(map[string]string{"id": id, "name": r.FormValue("name"), "language": r.FormValue("language"), "engine": engine, "transcript": r.FormValue("transcript")})
		_ = os.WriteFile(filepath.Join(voices, id, "voice.json"), manifest, 0o644)
		_ = os.WriteFile(filepath.Join(voices, id, "reference.wav"), clip, 0o644)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"id":"` + id + `"}`))
	})
	_ = http.ListenAndServe(strings.TrimPrefix(os.Getenv("CHATBOX_LISTEN"), "http://"), mux)
	os.Exit(1)
}

// chatboxMedia is the commands of a machine for the Chatbox tests: Piper (RIFF and the text), ffmpeg (copies), ffprobe (the seconds a clip says, "CLIP:10",
// or a tenth of the bytes) and the card.
type chatboxMedia struct{}

func (chatboxMedia) Run(_ context.Context, name string, args []string, opts ...runner.Option) ([]byte, error) {
	switch name {
	case "piper":
		return append([]byte("RIFFpiper:"), runner.StdinOf(opts)...), nil
	case "ffmpeg":
		in := ""
		for i, a := range args {
			if a == "-i" {
				in = args[i+1]
			}
		}
		data, err := os.ReadFile(in)
		if err != nil {
			return nil, err
		}
		return nil, os.WriteFile(args[len(args)-1], data, 0o644)
	case "ffprobe":
		data, _ := os.ReadFile(args[len(args)-1])
		sec := float64(len(data)) / 10
		if rest, ok := strings.CutPrefix(string(data), "CLIP:"); ok {
			sec, _ = strconv.ParseFloat(rest, 64)
		}
		return []byte(fmt.Sprintf(`{"format":{"duration":"%.2f"}}`, sec)), nil
	case "nvidia-smi":
		return []byte("1, NVIDIA GeForce RTX 5060 Ti, 15900, 16311\n"), nil
	}
	return nil, nil
}

// withChatbox installs the Chatbox service (the test binary stands in for it) and models of both engines, and makes the speech go through it.
func withChatbox(t *testing.T, s *testServer) {
	t.Helper()
	if s.Services == nil {
		installServices(t, s)
	}
	sp := chatbox.Spec(t.TempDir(), func() string { return "x" })
	if err := os.MkdirAll(filepath.Join(s.Services.Dir, sp.Service.Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Services.DLLPath(sp.Service), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = musicsvc.Local{Spec: sp, Services: s.Services}.Stop(context.Background()) })
	s.chatboxWeights = t.TempDir()
	_ = os.MkdirAll(filepath.Join(s.chatboxWeights, "qwen3", "1.7b", "fp16"), 0o755)
	_ = os.MkdirAll(filepath.Join(s.chatboxWeights, "chatterbox", "multilingual-v2"), 0o755)
	_ = os.WriteFile(filepath.Join(s.chatboxWeights, "chatterbox", "multilingual-v2", "tokenizer.json"), []byte("{}"), 0o644)
	s.heartMulaRunner = chatboxMedia{}
	s.MediaRunner = s.SpeechRunner(chatboxMedia{})
	s.engines.ttl = 1
}

func putVoice(t *testing.T, s *testServer, id string, fields map[string]string, clip []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if clip != nil {
		fw, _ := mw.CreateFormFile("clip", "voice.m4a")
		_, _ = fw.Write(clip)
	}
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPut, "/api/voices/chatbox/"+id, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func chatboxState(t *testing.T, s *testServer) chatboxLibraryView {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/voices/chatbox", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var v chatboxLibraryView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

var goodVoice = map[string]string{"name": "Marta", "language": "es", "engine": "qwen3", "transcript": "hola, soy Marta", "consent": "true"}

func TestChatbox_TheLibraryTakesAVoiceOnlyWithConsentAndAGoodClip(t *testing.T) {
	s := containerServer(t)
	withChatbox(t, s)
	clip := []byte("CLIP:10")

	v := chatboxState(t, s)
	if len(v.Voices) != 0 || v.Service.Reason != musicsvc.ReasonNotRunning || len(v.Engines) != 2 || !v.Engines[0].Installed || !v.Engines[1].Installed {
		t.Fatalf("an empty library with the service stopped: %+v", v)
	}
	no := func(want int, id string, fields map[string]string, clip []byte, why string) {
		t.Helper()
		if rec := putVoice(t, s, id, fields, clip); rec.Code != want {
			t.Errorf("%s: %d %s", why, rec.Code, rec.Body)
		}
	}
	without := func(key string) map[string]string {
		m := map[string]string{}
		for k, v := range goodVoice {
			if k != key {
				m[k] = v
			}
		}
		return m
	}
	no(http.StatusUnprocessableEntity, "marta", without("consent"), clip, "no consent")
	no(http.StatusUnprocessableEntity, "marta", map[string]string{"name": "Marta", "language": "es", "consent": "yes"}, clip, "consent is the word true")
	no(http.StatusUnprocessableEntity, "Marta", goodVoice, clip, "a bad id")
	no(http.StatusUnprocessableEntity, "marta", without("name"), clip, "no name")
	no(http.StatusUnprocessableEntity, "marta", without("language"), clip, "no language")
	bad := map[string]string{"name": "M", "language": "es", "engine": "piper", "consent": "true"}
	no(http.StatusUnprocessableEntity, "marta", bad, clip, "an engine Chatbox does not have")
	no(http.StatusBadRequest, "marta", goodVoice, nil, "no clip")
	short := putVoice(t, s, "marta", goodVoice, []byte("CLIP:2"))
	if short.Code != http.StatusUnprocessableEntity || !strings.Contains(short.Body.String(), "3 to 30") {
		t.Errorf("a clip of 2 s: %d %s", short.Code, short.Body)
	}
	long := putVoice(t, s, "marta", goodVoice, []byte("CLIP:45"))
	if long.Code != http.StatusUnprocessableEntity || !strings.Contains(long.Body.String(), "45.0 s") {
		t.Errorf("a clip of 45 s says its length: %d %s", long.Code, long.Body)
	}
	if got := chatboxState(t, s); len(got.Voices) != 0 || got.Service.Container.State != musicsvc.StateStopped {
		t.Errorf("nothing of that kept, no service started: %+v", got)
	}

	if rec := putVoice(t, s, "marta", goodVoice, clip); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "start it from the Environment screen") {
		t.Fatalf("an upload never starts the service: %d %s", rec.Code, rec.Body)
	}
	if got := chatboxState(t, s); len(got.Voices) != 0 || got.Service.Container.State != musicsvc.StateStopped {
		t.Fatalf("nothing kept and still stopped: %+v", got)
	}
	startChatboxService(t, s)
	rec := putVoice(t, s, "marta", goodVoice, clip)
	if rec.Code != http.StatusCreated {
		t.Fatalf("a good voice: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "hola, soy") {
		t.Errorf("the answer carries no transcript text: %s", rec.Body)
	}
	got := chatboxState(t, s)
	if len(got.Voices) != 1 || got.Voices[0].ID != "marta" || !got.Voices[0].HasTranscript || got.Voices[0].Engine != "qwen3" || got.Voices[0].ConsentAt == "" {
		t.Fatalf("listed with what was declared: %+v", got.Voices)
	}
	seed := s.chatboxLibrary().SeedOf("marta")
	rev := s.chatboxLibrary().Revision("chatbox:marta")
	if seed == 0 || rev == "" {
		t.Fatalf("a seed and a revision are kept: %d %q", seed, rev)
	}
	if rec := putVoice(t, s, "marta", goodVoice, []byte("CLIP:11")); rec.Code != http.StatusOK {
		t.Errorf("replacing: %d %s", rec.Code, rec.Body)
	}
	if s.chatboxLibrary().SeedOf("marta") != seed || s.chatboxLibrary().Revision("chatbox:marta") == rev {
		t.Errorf("a replaced voice keeps its seed and changes its revision")
	}
	if rec := putVoice(t, s, "otra", map[string]string{"name": "O", "language": "xx", "consent": "true"}, clip); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "no engine speaks") {
		t.Errorf("the service's own refusal is a 422 with its words: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, "/api/voices/chatbox/marta", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, "/api/voices/chatbox/marta", nil); rec.Code != http.StatusNotFound {
		t.Errorf("delete twice: %d", rec.Code)
	}
	if got := chatboxState(t, s); len(got.Voices) != 0 {
		t.Errorf("gone: %+v", got.Voices)
	}
}

// startChatboxService starts the service as the Environment screen does and waits for it: nothing else ever starts it.
func startChatboxService(t *testing.T, s *testServer) {
	t.Helper()
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/chatbox/start", map[string]any{}); rec.Code != http.StatusAccepted {
		t.Fatalf("start from the Environment screen: %d %s", rec.Code, rec.Body)
	}
	waitUntil(t, func() bool { return chatboxState(t, s).Service.Available })
}

func TestChatbox_APreviewSpeaksWithTheVoiceAndNeverStartsTheService(t *testing.T) {
	s := containerServer(t)
	withChatbox(t, s)
	startChatboxService(t, s)
	if rec := putVoice(t, s, "marta", goodVoice, []byte("CLIP:10")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Code, rec.Body)
	}
	// stop the service: the preview does not start it, the person does
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/chatbox/stop", nil); rec.Code != http.StatusOK {
		t.Fatalf("stop: %d %s", rec.Code, rec.Body)
	}
	if got := chatboxState(t, s); got.Service.Container.State != musicsvc.StateStopped {
		t.Fatalf("stopped: %+v", got.Service)
	}
	preview := func(body map[string]any) *httptest.ResponseRecorder {
		return doJSON(t, s.Handler(), http.MethodPost, "/api/tts/preview", body)
	}
	if rec := preview(map[string]any{"text": "Fuerte eres.", "voice": "chatbox:marta@qwen3"}); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "start it from the Environment screen") {
		t.Fatalf("a stopped service is not started by a preview: %d %s", rec.Code, rec.Body)
	}
	if got := chatboxState(t, s); got.Service.Container.State != musicsvc.StateStopped {
		t.Fatalf("still stopped: %+v", got.Service)
	}
	startChatboxService(t, s)
	rec := preview(map[string]any{"text": "Fuerte eres.", "voice": "chatbox:marta@qwen3"})
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "audio/wav" {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	seed := s.chatboxLibrary().SeedOf("marta")
	if want := fmt.Sprintf("RIFFmarta/qwen3/%d:Fuerte eres.", seed); !strings.Contains(rec.Body.String(), want) {
		t.Errorf("the service spoke it with the voice, the engine and the seed of the voice: %q want %q", rec.Body, want)
	}
	if rec := preview(map[string]any{"text": "Hola", "voice": "voices/x.onnx"}); rec.Code != http.StatusNotFound {
		t.Errorf("a Piper voice that is not installed is as it was: %d", rec.Code)
	}
	if rec := preview(map[string]any{"text": "Hola", "voice": "chatbox:nadie"}); rec.Code != http.StatusNotFound {
		t.Errorf("a voice that is not in the library: %d %s", rec.Code, rec.Body)
	}
	if rec := preview(map[string]any{"text": "Hola", "voice": "chatbox:marta", "speaker": 1}); rec.Code != http.StatusBadRequest {
		t.Errorf("one speaker only: %d %s", rec.Code, rec.Body)
	}
	if rec := preview(map[string]any{"text": "Hola", "voice": "chatbox:Marta"}); rec.Code != http.StatusBadRequest {
		t.Errorf("a badly written name: %d", rec.Code)
	}
	if rec := preview(map[string]any{"text": strings.Repeat("a", 601), "voice": "chatbox:marta"}); rec.Code != http.StatusBadRequest {
		t.Errorf("the same limit of 600 characters: %d", rec.Code)
	}
	if rec := preview(map[string]any{"text": "Hola", "voice": "chatbox:marta", "speed": 2}); rec.Code != http.StatusOK {
		t.Errorf("speed: %d %s", rec.Code, rec.Body)
	}
}

func TestChatbox_ALaunchIsRefusedBeforeItStartsWhenTheVoiceCannotSpeak(t *testing.T) {
	s := containerServer(t)
	withChatbox(t, s)
	cfg := &config.Config{Defaults: config.Defaults{Voice: "voices/es.onnx"}, Scenes: []config.Scene{{ID: "a", TTSText: "hola", Voice: "chatbox:marta"}}}
	if le := s.chatboxPreflight(&config.Config{Scenes: []config.Scene{{ID: "a", TTSText: "hola"}}}); le != nil {
		t.Errorf("a project of Piper voices is not asked anything: %+v", le)
	}
	if le := s.chatboxPreflight(cfg); le == nil || !strings.Contains(le.Msg, "chatbox:marta is not in the library") {
		t.Errorf("the voice is not in the library: %+v", le)
	}
	startChatboxService(t, s)
	if rec := putVoice(t, s, "marta", goodVoice, []byte("CLIP:10")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Code, rec.Body)
	}
	doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/chatbox/stop", nil)
	if le := s.chatboxPreflight(cfg); le == nil || le.Reason != musicsvc.ReasonNotRunning || !strings.Contains(le.Msg, "start it from the Environment screen") {
		t.Errorf("the service is stopped and a run never starts it: %+v", le)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/chatbox/start", map[string]any{}); rec.Code != http.StatusAccepted {
		t.Fatalf("start from the Environment screen: %d %s", rec.Code, rec.Body)
	}
	waitUntil(t, func() bool { return chatboxState(t, s).Service.Available })
	if le := s.chatboxPreflight(cfg); le != nil {
		t.Errorf("running and the voice is there: %+v", le)
	}
	cfg.Scenes[0].Voice = "chatbox:marta@chatterbox"
	_ = os.RemoveAll(filepath.Join(s.chatboxWeights, "chatterbox"))
	if le := s.chatboxPreflight(cfg); le == nil || !strings.Contains(le.Msg, "chatterbox and its models are not installed") {
		t.Errorf("an engine without models: %+v", le)
	}
}

func TestChatbox_AMachineWithNoCardStartsTheServiceOnTheProcessor(t *testing.T) {
	s := containerServer(t)
	withChatbox(t, s)
	s.heartMulaRunner = noCard{}
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/chatbox/start", map[string]any{}); rec.Code != http.StatusAccepted {
		t.Fatalf("without a card it still starts: %d %s", rec.Code, rec.Body)
	}
	waitUntil(t, func() bool { return chatboxState(t, s).Service.Available })
	if c := chatboxState(t, s).Service.Container; c.GPU == nil || *c.GPU != -1 {
		t.Errorf("on the processor: %+v", c)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/heartmula/start", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a generator still needs its card: %d", rec.Code)
	}
}

// noCard is a machine whose nvidia-smi fails.
type noCard struct{}

func (noCard) Run(context.Context, string, []string, ...runner.Option) ([]byte, error) {
	return nil, fmt.Errorf("nvidia-smi: not found")
}

func TestChatbox_TheStoryVoicesStepOffersAndAcceptsClonedVoices(t *testing.T) {
	s, _, base := storyProject(t)
	withChatbox(t, s)
	storyToCast(t, s, base)
	getVoices := func() storyVoicesView {
		t.Helper()
		rec := doJSON(t, s.Handler(), http.MethodGet, base+"/voices", nil)
		var v storyVoicesView
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &v) != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return v
	}
	if v := getVoices(); v.Offered.Chatbox == nil || len(v.Offered.Chatbox) != 0 {
		t.Fatalf("an empty library offers an empty list, not nothing: %+v", v.Offered.Chatbox)
	}
	startChatboxService(t, s)
	if rec := putVoice(t, s, "marta", goodVoice, []byte("CLIP:10")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Code, rec.Body)
	}
	if rec := putVoice(t, s, "john", map[string]string{"name": "John", "language": "en", "consent": "true"}, []byte("CLIP:10")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Code, rec.Body)
	}
	off := getVoices().Offered.Chatbox
	if len(off) != 2 || off[0].Voice != "chatbox:marta@chatterbox" || off[1].Voice != "chatbox:marta@qwen3" || off[1].Engine != "qwen3" || off[1].Label != "Marta (Qwen3-TTS)" {
		t.Fatalf("the voices of the story's language, one for each engine with models (the English one is not offered): %+v", off)
	}

	// the automatic assignment never picks a cloned voice
	storyDo(t, s, http.MethodPost, base+"/voices", nil, http.StatusOK)
	for name, vc := range getVoices().Members {
		_ = name
		if vc.Voice != nil && strings.HasPrefix(vc.Voice.Voice, "chatbox:") {
			t.Errorf("assigned %s", vc.Voice.Voice)
		}
	}

	// the person gives Luna a cloned voice and Teo keeps a Piper one
	teo := "voices/es_ES-davefx-medium.onnx"
	put := func(luna map[string]any, want int) {
		t.Helper()
		storyDo(t, s, http.MethodPut, base+"/voices", map[string]any{"voices": map[string]any{"Luna": luna, "Teo": map[string]any{"voice": teo}}}, want)
	}
	put(map[string]any{"voice": "chatbox:nadie"}, http.StatusUnprocessableEntity)
	put(map[string]any{"voice": "chatbox:marta@qwen3", "speaker": 1}, http.StatusUnprocessableEntity)
	put(map[string]any{"voice": "chatbox:Marta"}, http.StatusUnprocessableEntity)
	put(map[string]any{"voice": "chatbox:marta@qwen3"}, http.StatusOK)
	v := getVoices()
	by := map[string]storyMemberVoice{}
	for _, m := range v.Members {
		by[m.Name] = m
	}
	if by["Luna"].Voice == nil || by["Luna"].Voice.Voice != "chatbox:marta@qwen3" || by["Luna"].Label != "Marta (Qwen3-TTS)" || by["Teo"].Voice.Voice != teo {
		t.Errorf("mixed voices: %+v", by)
	}
	if len(v.Faults) != 0 {
		t.Errorf("a voice of the library is a voice the story has: %v", v.Faults)
	}
	// the lines were measured with the cloned voice: its files are in the story's lines folder
	files, _ := filepath.Glob(filepath.Join(s.ProjectsDir, "film", "story", storyLinesDir, "*.wav"))
	if len(files) < 2 {
		t.Errorf("the lines of both voices were spoken to be measured: %v", files)
	}
	// a voice taken out of the library is a fault of the step, not a crash
	if rec := doJSON(t, s.Handler(), http.MethodDelete, "/api/voices/chatbox/marta", nil); rec.Code != http.StatusNoContent {
		t.Fatal(rec.Code)
	}
	if faults := getVoices().Faults; len(faults) != 1 || !strings.Contains(faults[0], "chatbox:marta@qwen3 of Luna is not installed") {
		t.Errorf("the voice is gone: %v", faults)
	}
}
