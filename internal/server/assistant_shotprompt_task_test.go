package server

// The shot prompt writer is a task of its own in the routing (shot_prompt): its provider is routed apart and its model is saved apart, with gemma4:26b as the
// default when the provider has it installed (openspec change assist-write-shot-prompt, D5).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"veritmo/internal/assistant/assist"
)

// fakeOllamaModels is an Ollama with the given installed models that answers every chat with reply and remembers the model each chat asked for.
type fakeOllamaModels struct {
	srv   *httptest.Server
	mu    sync.Mutex
	asked []string
}

func newFakeOllamaModels(t *testing.T, installed []string, reply string) *fakeOllamaModels {
	t.Helper()
	f := &fakeOllamaModels{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			var ms []map[string]any
			for _, m := range installed {
				ms = append(ms, map[string]any{"name": m, "model": m, "size": 1 << 30})
			}
			json.NewEncoder(w).Encode(map[string]any{"models": ms})
		case "/api/chat":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.asked = append(f.asked, body["model"].(string))
			f.mu.Unlock()
			json.NewEncoder(w).Encode(map[string]any{"message": map[string]any{"role": "assistant", "content": reply}, "done_reason": "stop"})
		case "/api/ps":
			json.NewEncoder(w).Encode(map[string]any{"models": []map[string]any{}})
		default:
			w.Write([]byte(`{"done":true}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeOllamaModels) models() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.asked...)
}

func shotSettings(t *testing.T, s *Server) shotPromptModelView {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/settings", nil)
	var a struct {
		ShotPromptModel shotPromptModelView `json:"shot_prompt_model"`
	}
	json.Unmarshal(rec.Body.Bytes(), &a)
	return a.ShotPromptModel
}

func TestShotPromptTask_IsRoutedAndItsModelIsSavedValidatedAndShown(t *testing.T) {
	isolateSettings(t)
	t.Setenv("VERITMO_ASSIST_MODEL", "qwen3:8b")
	ol := newFakeOllamaModels(t, []string{"qwen3:8b", "gemma4:26b"}, "")
	t.Setenv("OLLAMA_HOST", ol.srv.URL)
	s, _ := newProjectsServer(t)

	if v := shotSettings(t, s); v.Saved != "" || v.Default != "gemma4:26b" || !v.Preferred {
		t.Fatalf("with gemma4:26b installed it is the default: %+v", v)
	}
	for _, bad := range []string{"two words", "line\nbreak", strings.Repeat("x", 121)} {
		if rec := doJSON(t, s.Handler(), http.MethodPut, "/api/settings", map[string]any{"shot_prompt_model": bad}); rec.Code != http.StatusBadRequest {
			t.Errorf("%q must be refused, got %d", bad, rec.Code)
		}
	}
	if rec := doJSON(t, s.Handler(), http.MethodPut, "/api/settings", map[string]any{"shot_prompt_model": " qwen3.8:27b "}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if v := shotSettings(t, s); v.Saved != "qwen3.8:27b" {
		t.Fatalf("saved (trimmed): %+v", v)
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/routing", nil)
	var rt struct {
		Routing map[string]struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		} `json:"routing"`
	}
	json.Unmarshal(rec.Body.Bytes(), &rt)
	if got := rt.Routing["shot_prompt"]; got.Provider != "ollama" || got.Model != "qwen3.8:27b" || rt.Routing["assistant"].Model != "" || rt.Routing["motion_graphics"].Model != "" {
		t.Fatalf("the Tasks card lists the job with its model: %+v", rt.Routing)
	}
	// the job can be routed like the others
	if rec := doJSON(t, s.Handler(), http.MethodPut, "/api/routing", map[string]any{"routing": map[string]string{"shot_prompt": "ollama"}}); rec.Code != http.StatusOK {
		t.Errorf("route: %d %s", rec.Code, rec.Body)
	}
	doJSON(t, s.Handler(), http.MethodPut, "/api/settings", map[string]any{"shot_prompt_model": ""})
	if v := shotSettings(t, s); v.Saved != "" {
		t.Error("an empty text removes the setting")
	}
	// and it is listed in the availability of the tasks
	rec = doJSON(t, s.Handler(), http.MethodGet, "/api/models/availability", nil)
	if !strings.Contains(rec.Body.String(), `"shot_prompt"`) {
		t.Errorf("availability: %s", rec.Body)
	}
}

func TestShotPromptTask_WithoutThePreferredModelTheDefaultIsAFallBack(t *testing.T) {
	isolateSettings(t)
	t.Setenv("VERITMO_ASSIST_MODEL", "qwen3:8b")
	ol := newFakeOllamaModels(t, []string{"qwen3:8b"}, "")
	t.Setenv("OLLAMA_HOST", ol.srv.URL)
	s, _ := newProjectsServer(t)
	if v := shotSettings(t, s); v.Default != "qwen3:8b" || v.Preferred {
		t.Errorf("the assistant's model, not preferred: %+v", v)
	}
}

func TestShotPromptTask_WritesWithThePreferredModelAndWarnsWhenItFallsBack(t *testing.T) {
	post := func(t *testing.T, s *Server, body map[string]any) (int, struct {
		Model    string   `json:"model"`
		Warnings []string `json:"warnings"`
	}) {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/assist/shot-prompt", body)
		var a struct {
			Model    string   `json:"model"`
			Warnings []string `json:"warnings"`
		}
		json.Unmarshal(rec.Body.Bytes(), &a)
		return rec.Code, a
	}
	idea := map[string]any{"idea": "un pescador responde a una voz", "language": "es"}
	setup := func(t *testing.T, installed []string) (*Server, *fakeOllamaModels) {
		isolateSettings(t)
		t.Setenv("VERITMO_ASSIST_MODEL", "qwen3:8b")
		ol := newFakeOllamaModels(t, installed, assist.ShotPromptSkeletonES)
		t.Setenv("OLLAMA_HOST", ol.srv.URL)
		s, _ := newProjectsServer(t)
		return s, ol
	}

	t.Run("preferred installed", func(t *testing.T) {
		s, ol := setup(t, []string{"qwen3:8b", "gemma4:26b"})
		code, a := post(t, s, idea)
		if code != http.StatusOK || a.Model != "gemma4:26b" || len(a.Warnings) != 0 || len(ol.models()) != 1 || ol.models()[0] != "gemma4:26b" {
			t.Fatalf("%d %+v asked %v", code, a, ol.models())
		}
	})
	t.Run("not installed: the default model and a warning", func(t *testing.T) {
		s, ol := setup(t, []string{"qwen3:8b"})
		code, a := post(t, s, idea)
		if code != http.StatusOK || a.Model != "qwen3:8b" || len(a.Warnings) != 1 || !strings.Contains(a.Warnings[0], "gemma4:26b is not installed") || !strings.Contains(a.Warnings[0], "written with qwen3:8b") || ol.models()[0] != "qwen3:8b" {
			t.Fatalf("%d %+v asked %v", code, a, ol.models())
		}
	})
	t.Run("the saved model wins and says nothing", func(t *testing.T) {
		s, ol := setup(t, []string{"qwen3:8b", "gemma4:26b", "qwen3.8:27b"})
		doJSON(t, s.Handler(), http.MethodPut, "/api/settings", map[string]any{"shot_prompt_model": "qwen3.8:27b"})
		code, a := post(t, s, idea)
		if code != http.StatusOK || a.Model != "qwen3.8:27b" || len(a.Warnings) != 0 || ol.models()[0] != "qwen3.8:27b" {
			t.Fatalf("%d %+v asked %v", code, a, ol.models())
		}
	})
	t.Run("the model of the request wins over everything", func(t *testing.T) {
		s, ol := setup(t, []string{"qwen3:8b", "gemma4:26b"})
		body := map[string]any{"model": "qwen3:8b"}
		for k, v := range idea {
			body[k] = v
		}
		code, a := post(t, s, body)
		if code != http.StatusOK || a.Model != "qwen3:8b" || len(a.Warnings) != 0 || ol.models()[0] != "qwen3:8b" {
			t.Fatalf("%d %+v asked %v", code, a, ol.models())
		}
	})
}
