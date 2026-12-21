package chatbox

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"veritmo/internal/platform/runner"
	"veritmo/internal/speech/tts"
)

// fakeRunner records the commands; "ffmpeg" copies its input to its output (the last argument), anything else answers "piper".
type fakeRunner struct {
	mu    sync.Mutex
	calls [][]string
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, _ ...runner.Option) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string{name}, args...))
	f.mu.Unlock()
	if name == "ffmpeg" {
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
	}
	return []byte("piper"), nil
}

func (f *fakeRunner) last() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[len(f.calls)-1]
}

// fakeService answers POST /speech with a small body and keeps what it was asked.
func fakeService(t *testing.T, asked *[]map[string]any, busyFirst int) *Client {
	t.Helper()
	var mu sync.Mutex
	busy := busyFirst
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/speech" {
			http.NotFound(w, r)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		*asked = append(*asked, body)
		b := busy
		busy--
		mu.Unlock()
		if b > 0 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"busy","message":"the queue is full"}}`))
			return
		}
		if body["voice"] == "gone" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"voice_not_found","message":"there is no voice 'gone'"}}`))
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write([]byte("RIFFfakewav"))
	}))
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, BusyWait: time.Millisecond}
}

func piperArgs(voice, lengthScale string) []string {
	return []string{tts.Flags.LengthScale, lengthScale, tts.Flags.Model, voice, tts.Flags.OutputFile, tts.StdoutTarget}
}

func TestRouterSpeaksAChatboxVoiceAndLeavesPiperAlone(t *testing.T) {
	var asked []map[string]any
	c := fakeService(t, &asked, 0)
	inner := &fakeRunner{}
	r := Router{Inner: inner, Client: func(context.Context) (*Client, error) { return c, nil }, Seed: func(id string) uint64 { return 42 }}

	out, err := r.Run(context.Background(), tts.Binary, piperArgs("voices/es.onnx", "1"), runner.WithStdin([]byte("hola")))
	if err != nil || string(out) != "piper" || len(asked) != 0 {
		t.Fatalf("a Piper voice goes to the inner runner: %q, %v, asked %v", out, err, asked)
	}

	out, err = r.Run(context.Background(), tts.Binary, piperArgs("chatbox:marta@qwen3", "0.5"), runner.WithStdin([]byte(" Fuerte eres. ")))
	if err != nil || string(out) != "RIFFfakewav" {
		t.Fatalf("a Chatbox voice is spoken by the service: %q, %v", out, err)
	}
	if len(asked) != 1 || asked[0]["text"] != "Fuerte eres." || asked[0]["voice"] != "marta" || asked[0]["engine"] != "qwen3" || asked[0]["seed"] != float64(42) {
		t.Errorf("the service was asked %v", asked)
	}
	call := strings.Join(inner.last(), " ")
	if !strings.Contains(call, "atempo=2.0000") || !strings.Contains(call, "-ar 22050") || !strings.Contains(call, "-ac 1") {
		t.Errorf("the clip is converted to a Piper clip at double speed: %s", call)
	}

	// a voice that names no engine leaves the choice to the voice itself
	asked = nil
	if _, err := r.Run(context.Background(), tts.Binary, piperArgs("chatbox:marta", "1"), runner.WithStdin([]byte("hola"))); err != nil {
		t.Fatal(err)
	}
	if _, has := asked[0]["engine"]; has {
		t.Errorf("no engine should be sent: %v", asked[0])
	}
	if strings.Contains(strings.Join(inner.last(), " "), "atempo") {
		t.Errorf("speed 1 changes nothing: %v", inner.last())
	}
}

func TestRouterRefusesWhatAVoiceCannotDo(t *testing.T) {
	var asked []map[string]any
	c := fakeService(t, &asked, 0)
	checked := 0
	r := Router{Inner: &fakeRunner{}, Client: func(context.Context) (*Client, error) { return c, nil },
		Check: func(ref tts.ChatboxRef) error {
			checked++
			if ref.ID == "nobody" {
				return &VoiceError{Msg: "not in the library", Missing: true}
			}
			return nil
		}}
	args := append(piperArgs("chatbox:marta", "1"), tts.Flags.Speaker, "2")
	if _, err := r.Run(context.Background(), tts.Binary, args, runner.WithStdin([]byte("hola"))); err == nil || !strings.Contains(err.Error(), "one speaker") {
		t.Errorf("a second speaker does not exist: %v", err)
	}
	if _, err := r.Run(context.Background(), tts.Binary, piperArgs("chatbox:nobody", "1"), runner.WithStdin([]byte("hola"))); err == nil || len(asked) != 0 {
		t.Errorf("a voice that is not in the library is refused before the service is asked: %v %v", err, asked)
	}
	if _, err := r.Run(context.Background(), tts.Binary, piperArgs("chatbox:marta", "1"), runner.WithStdin([]byte("  "))); err == nil {
		t.Error("no text, no speech")
	}
	_, err := r.Run(context.Background(), tts.Binary, piperArgs("chatbox:gone", "1"), runner.WithStdin([]byte("hola")))
	var ce *Error
	if err == nil || !errorsAs(err, &ce) || ce.Status != 404 || ce.Code != "voice_not_found" {
		t.Errorf("the service's refusal keeps its status and code: %v", err)
	}
}

func errorsAs(err error, target **Error) bool {
	for err != nil {
		if e, ok := err.(*Error); ok {
			*target = e
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

func TestSpeakRetriesAFullQueue(t *testing.T) {
	var asked []map[string]any
	c := fakeService(t, &asked, 2)
	if _, err := c.Speak(context.Background(), "marta", "", "hola", 1); err != nil || len(asked) != 3 {
		t.Fatalf("two busy answers and then the speech: %v, asked %d", err, len(asked))
	}
	asked = nil
	c = fakeService(t, &asked, 100)
	c.BusyRetries = 2
	_, err := c.Speak(context.Background(), "marta", "", "hola", 1)
	var ce *Error
	if err == nil || !errorsAs(err, &ce) || ce.Status != 429 || len(asked) != 3 {
		t.Errorf("a queue that stays full is reported after the retries: %v, asked %d", err, len(asked))
	}
}

func TestAtempoChainsWhatOneFilterCannot(t *testing.T) {
	for speed, want := range map[float64]string{1: "", 1.0004: "", 2: "atempo=2.0000", 4: "atempo=2,atempo=2.0000", 0.25: "atempo=0.5,atempo=0.5000", 1.5: "atempo=1.5000"} {
		if got := atempo(speed); got != want {
			t.Errorf("atempo(%v) = %q, want %q", speed, got, want)
		}
	}
}

func TestLibraryKeepsTheSeedAndChangesTheRevisionWithTheClip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "voices")
	lib := &Library{Dir: dir, NewSeed: func() uint64 { return 99 }, Now: func() time.Time { return time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC) }}
	m1, err := lib.Record("marta", []byte("clip one"))
	if err != nil || m1.Seed != 99 || m1.ConsentAt != "2026-12-17T10:00:00Z" {
		t.Fatalf("%+v %v", m1, err)
	}
	lib.NewSeed = func() uint64 { return 5 }
	m2, _ := lib.Record("marta", []byte("clip two"))
	if m2.Seed != 99 || m2.Rev == m1.Rev {
		t.Errorf("a replaced voice keeps its seed and changes its revision: %+v %+v", m1, m2)
	}
	if got := lib.Revision("chatbox:marta@qwen3"); got != m2.Rev {
		t.Errorf("the revision of a voice name is the id's: %q", got)
	}
	if lib.Revision("voices/es.onnx") != "" || lib.Revision("chatbox:unknown") != "" {
		t.Error("a Piper voice and an unknown one have no revision")
	}
	if lib.SeedOf("marta") != 99 {
		t.Error("the seed")
	}
	if err := lib.Forget("marta"); err != nil || lib.SeedOf("marta") != 0 {
		t.Errorf("forgotten: %v", err)
	}
}

func TestLibraryListsTheFolderAndNeverTheClip(t *testing.T) {
	dir := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("marta/voice.json", `{"id":"marta","name":"Marta","language":"es","engine":"qwen3","transcript":"hola"}`)
	write("marta/reference.wav", "wav")
	write("sin-clip/voice.json", `{"id":"sin-clip","name":"Sin clip","language":"es","engine":"chatterbox"}`)
	write(".work/voice.json", `{"id":".work"}`)
	lib := &Library{Dir: dir}
	got := lib.List()
	if len(got) != 2 || got[0].ID != "marta" || !got[0].Valid || !got[0].HasTranscript || got[0].Engine != "qwen3" {
		t.Fatalf("%+v", got)
	}
	if got[1].ID != "sin-clip" || got[1].Valid || len(got[1].Problems) == 0 {
		t.Errorf("a voice with no clip is listed as invalid: %+v", got[1])
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "reference.wav") || strings.Contains(string(raw), `"clip"`) || strings.Contains(string(raw), "hola") {
		t.Errorf("the clip is never part of the listing: %s", raw)
	}
	if err := lib.Delete("marta"); err != nil {
		t.Fatal(err)
	}
	if _, ok := lib.Get("marta"); ok {
		t.Error("deleted")
	}
	if err := lib.Delete("../etc"); err == nil {
		t.Error("an id that is not an id is refused")
	}
}

func TestEnginesAreThoseWithModelsInPlace(t *testing.T) {
	dir := t.TempDir()
	if got := Missing(dir); len(got) == 0 || len(Engines(dir)) != 0 {
		t.Errorf("nothing there: %v", got)
	}
	_ = os.MkdirAll(filepath.Join(dir, "qwen3", "1.7b", "fp16"), 0o755)
	if got := Engines(dir); len(got) != 1 || got[0] != "qwen3" || Missing(dir) != nil {
		t.Errorf("qwen3 only: %v", got)
	}
	_ = os.MkdirAll(filepath.Join(dir, "chatterbox", "multilingual-v2"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "chatterbox", "multilingual-v2", "tokenizer.json"), []byte("{}"), 0o644)
	if got := Engines(dir); len(got) != 2 {
		t.Errorf("both: %v", got)
	}
}

func TestPrepareClipChecksTheLength(t *testing.T) {
	// the fake ffmpeg copies the file; the length comes from ffprobe, which the fake answers with the duration the test wants
	for _, c := range []struct {
		seconds string
		ok      bool
		words   string
	}{{"2.0", false, "needs 3 to 30"}, {"10.0", true, ""}, {"45.5", false, "choose the part"}} {
		r := durationRunner{seconds: c.seconds}
		wav, sec, err := PrepareClip(context.Background(), r, []byte("audio"))
		if c.ok != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.words)) {
			t.Errorf("%s s: %v", c.seconds, err)
		}
		if c.ok && (string(wav) != "audio" || sec != 10) {
			t.Errorf("the converted clip is returned: %q %v", wav, sec)
		}
	}
}

// durationRunner is ffmpeg (copies) and ffprobe (answers a duration).
type durationRunner struct{ seconds string }

func (d durationRunner) Run(ctx context.Context, name string, args []string, opts ...runner.Option) ([]byte, error) {
	if name == "ffprobe" {
		return []byte(`{"format":{"duration":"` + d.seconds + `"}}`), nil
	}
	return (&fakeRunner{}).Run(ctx, name, args, opts...)
}

func TestSpec_TheMessageOfAMissingServiceNamesTheCommandThatBuildsIt(t *testing.T) {
	// a plain get-services.sh skips Chatbox: the message must say --only chatbox, or the person builds everything but it
	if got := Spec("v", func() string { return "t" }).BuildCommand(); !strings.Contains(got, "get-services.sh --only chatbox") {
		t.Errorf("the build command: %q", got)
	}
}
