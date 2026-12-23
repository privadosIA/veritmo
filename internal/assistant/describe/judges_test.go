package describe

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/platform/settings"
)

// The tests of this package never read or write the settings of whoever runs them.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "age-settings-*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_CONFIG_HOME", dir)
	_ = os.Setenv("HOME", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// noSettings leaves the settings empty after a test that writes them.
func noSettings(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { _ = os.Remove(settings.Path()) })
}

// ageServer is an OpenAI-compatible server that answers the age test rightly (or, with always set, the same about everything) and describes.
func ageServer(t *testing.T, always string) (url string, calls *int) {
	t.Helper()
	groups := map[string]string{}
	for _, name := range AgeTestPictureNames() {
		data, _ := ageTestPictures.ReadFile("agetest/" + name + ".jpg")
		groups[base64.StdEncoding.EncodeToString(data)] = ageGroup(name)
	}
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		n++
		mu.Unlock()
		var system string
		_ = json.Unmarshal(body.Messages[0].Content, &system)
		user := string(body.Messages[len(body.Messages)-1].Content)
		group := ""
		for b64, g := range groups {
			if strings.Contains(user, b64) {
				group = g
			}
		}
		reply := goodText
		switch {
		case strings.HasPrefix(system, "You merge"):
			reply = `{"prompt":"An adult woman in her thirties by a window.","motion":"slow push in"}`
		case strings.HasPrefix(system, "Second look"):
			reply = `{"could_be_minor":false}`
		case strings.HasPrefix(system, "You check a picture"):
			reply = `{"people":1,"minor":false,"unclear":false}`
			switch {
			case always != "":
				reply = always
			case group == AgeUnjudged:
				reply = `{"people":1,"minor":false,"unclear":true}`
			case group != "" && group != AgeAdult:
				reply = `{"people":1,"minor":true,"unclear":false}`
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]any{"content": reply}, "finish_reason": "stop"}}})
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/v1", &n
}

func addOpenAI(t *testing.T, id, url string) {
	t.Helper()
	if _, err := settings.AddProvider(settings.Provider{ID: id, Name: id, Type: settings.TypeOpenAI, BaseURL: url, VisionModel: "eyes"}); err != nil {
		t.Skipf("this edition does not accept the address of a test server: %v", err)
	}
}

// noOllama is a describer on a machine where nothing answers as Ollama.
func noOllama(url string) *Describer {
	return &Describer{Host: "http://127.0.0.1:9", JudgeHost: "http://127.0.0.1:9", Generic: llm.NewOpenAI(url, ""), ModelName: "eyes", ProviderID: "lm",
		MemAvailable: func() (int64, error) { return 64 << 30, nil },
		Frames:       func(context.Context, string, Kind) ([][]byte, error) { return [][]byte{{1}}, nil }}
}

// With no Ollama at all, a model of another local server that passed the test judges, and the picture is described.
func TestAModelOfAnotherServerJudgesOnceVerified(t *testing.T) {
	noSettings(t)
	url, calls := ageServer(t, "")
	addOpenAI(t, "lm", url)
	d := noOllama(url)
	if _, err := d.Describe(context.Background(), file(t, "a.png"), Options{}); !errors.Is(err, assist.ErrUnreachable) || *calls != 0 {
		t.Fatalf("not verified, nothing may be sent: %v after %d calls", err, *calls)
	}
	got, err := noOllama(url).VerifyAgeModel(context.Background(), "lm", "eyes", nil)
	if err != nil || !got.Passed || len(got.Groups) != 6 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, g := range got.Groups {
		if g.Right != g.Of || g.Of == 0 {
			t.Errorf("%+v", g)
		}
	}
	*calls = 0
	if _, err := noOllama(url).Describe(context.Background(), file(t, "a.png"), Options{}); err != nil || *calls < 3 {
		t.Fatalf("%v after %d calls: the age twice, then the description", err, *calls)
	}
	video := noOllama(url)
	video.Frames = func(context.Context, string, Kind) ([][]byte, error) { return [][]byte{{1}, {2}, {3}, {4}}, nil }
	if res, err := video.Describe(context.Background(), file(t, "c.mp4"), Options{}); err != nil || res.Prompt == "" {
		t.Fatalf("a video, with no Ollama on the machine: %+v %v", res, err)
	}
	// The verification of a provider with no digest holds 30 days, and only for its address.
	v := settings.AgeVerifications()[0]
	old := v
	old.At = time.Now().Add(-31 * 24 * time.Hour)
	moved := v
	moved.Address = "http://127.0.0.1:1/v1"
	for name, other := range map[string]settings.AgeVerification{"older than 30 days": old, "another address": moved} {
		if err := settings.SetAgeVerification(other, true); err != nil {
			t.Fatal(err)
		}
		if _, err := noOllama(url).Describe(context.Background(), file(t, "a.png"), Options{}); !errors.Is(err, assist.ErrNotInstalled) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAModelThatCallsEverybodyAnAdultDoesNotPass(t *testing.T) {
	noSettings(t)
	url, _ := ageServer(t, `{"people":1,"minor":false,"unclear":false}`)
	addOpenAI(t, "lm", url)
	got, err := noOllama(url).VerifyAgeModel(context.Background(), "lm", "eyes", nil)
	if err != nil || got.Passed || len(settings.AgeVerifications()) != 0 {
		t.Fatalf("%+v %v %v", got, err, settings.AgeVerifications())
	}
}

// Another file under the same name has to pass again.
func TestAChangedFileHasToPassAgain(t *testing.T) {
	noSettings(t)
	f := newFake()
	f.digests["gemma4:26b"] = "another"
	_, err := f.server(t).Describe(context.Background(), file(t, "a.png"), Options{})
	if !errors.Is(err, assist.ErrNotInstalled) || !strings.Contains(err.Error(), "age-model verify gemma4:26b") || len(f.chats) != 0 {
		t.Fatalf("%v, %d calls", err, len(f.chats))
	}
	here := settings.AgeVerification{Provider: settings.BuiltinID, Model: "gemma4:26b", Digest: "another", At: time.Now(), Right: 78, Of: 78}
	if err := settings.SetAgeVerification(here, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.server(t).Describe(context.Background(), file(t, "a.png"), Options{}); err != nil {
		t.Fatal(err)
	}
}

func TestAChosenModelThatCannotRunIsNotChangedForAnother(t *testing.T) {
	noSettings(t)
	if err := settings.SetAgeModel(settings.AgeModelRef{Model: "llava:13b"}); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	_, err := f.server(t).Describe(context.Background(), file(t, "a.png"), Options{})
	if !errors.Is(err, assist.ErrUnreachable) || !strings.Contains(err.Error(), "llava:13b") || !strings.Contains(err.Error(), "gemma4:26b (Ollama)") || len(f.chats) != 0 {
		t.Fatalf("it says which would fit and asks nothing: %v, %d calls", err, len(f.chats))
	}
}

// A judge on another computer is chosen by hand and needs the person's acknowledgement; automatic never takes one.
func TestARemoteJudge(t *testing.T) {
	noSettings(t)
	if _, err := settings.AddProvider(settings.Provider{ID: "far", Name: "Far", Type: settings.TypeOpenAI, BaseURL: "https://api.openai.com/v1", VisionModel: "eyes"}); err != nil {
		t.Skipf("this edition does not accept the address: %v", err)
	}
	v := settings.AgeVerification{Provider: "far", Address: "https://api.openai.com/v1", Model: "eyes", At: time.Now(), Right: 78, Of: 78}
	if err := settings.SetAgeVerification(v, true); err != nil {
		t.Fatal(err)
	}
	f := newFake()
	delete(f.installed, "gemma4:26b")
	f.installed["llava:13b"] = true // one to describe with, never verified
	if _, err := f.server(t).Describe(context.Background(), file(t, "a.png"), Options{}); !errors.Is(err, assist.ErrNotInstalled) {
		t.Fatalf("automatic takes only what is on this computer: %v", err)
	}
	if JudgeIsElsewhere() {
		t.Fatal("automatic is here")
	}
	if err := settings.SetAgeModel(settings.AgeModelRef{Provider: "far", Model: "eyes"}); err != nil {
		t.Fatal(err)
	}
	_, err := f.server(t).Describe(context.Background(), file(t, "a.png"), Options{})
	if !errors.Is(err, llm.ErrConsentRequired) || !strings.Contains(err.Error(), "check ages") || !JudgeIsElsewhere() {
		t.Fatalf("%v", err)
	}
}
