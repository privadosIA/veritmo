package server

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"veritmo/internal/server/api"
	"veritmo/internal/server/assistant"

	"veritmo/internal/assistant/describe"
)

// describeServer is a server with a project "p" holding sources/ref.png and a fake describer.
func describeServer(t *testing.T, run func(path string, opts describe.Options) (describe.Result, error)) (*Server, string) {
	t.Helper()
	s, projects := newProjectsServer(t)
	createProject(t, s, "p")
	src := filepath.Join(projects, "p", "sources")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "ref.png")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.assistant.DescribeRun = func(ctx context.Context, path string, opts describe.Options) (describe.Result, error) {
		return run(path, opts)
	}
	return s, file
}

func TestDescribe_ReturnsPromptAndModel(t *testing.T) {
	var gotPath string
	var gotOpts describe.Options
	s, file := describeServer(t, func(path string, opts describe.Options) (describe.Result, error) {
		gotPath, gotOpts = path, opts
		return describe.Result{Prompt: "Two adults on a bench", Model: "gemma4:26b", Kind: describe.KindImage, Frames: 1}, nil
	})
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/describe", map[string]any{"project": "p", "source": "ref.png", "detail": true, "model": "x:1"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"prompt":"Two adults on a bench"`) || !strings.Contains(rec.Body.String(), `"model":"gemma4:26b"`) {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if gotPath != file || !gotOpts.Detail || gotOpts.Model != "x:1" {
		t.Errorf("path=%q opts=%+v", gotPath, gotOpts)
	}
}

func TestDescribe_InvalidRequestsNeverRun(t *testing.T) {
	ran := 0
	s, _ := describeServer(t, func(string, describe.Options) (describe.Result, error) { ran++; return describe.Result{}, nil })
	for name, body := range map[string]map[string]any{
		"no project":    {"source": "ref.png"},
		"traversal":     {"project": "p", "source": "../ref.png"},
		"audio source":  {"project": "p", "source": "a.mp3"},
		"unknown":       {"project": "p", "source": "other.png"},
		"other project": {"project": "nope", "source": "ref.png"},
	} {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/describe", body)
		if rec.Code < 400 || rec.Code > 404 {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
	if ran != 0 {
		t.Errorf("describe ran %d times for invalid requests", ran)
	}
}

func TestDescribe_RefusedIs422WithAlternatives(t *testing.T) {
	s, file := describeServer(t, func(string, describe.Options) (describe.Result, error) {
		return describe.Result{}, &describe.RefusedError{Model: "gemma4:26b", Alternatives: []string{"detail-model:30b"}}
	})
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/describe", map[string]any{"project": "p", "source": "ref.png"})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "describe_refused") || !strings.Contains(rec.Body.String(), "detail-model:30b") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(file); err != nil {
		t.Error("a refusal by the model must not delete the file")
	}
}

func TestDescribe_MinorIs422AndDeletesTheFile(t *testing.T) {
	s, file := describeServer(t, func(string, describe.Options) (describe.Result, error) {
		return describe.Result{}, describe.ErrMinor
	})
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/describe", map[string]any{"project": "p", "source": "ref.png"})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "describe_minor") || strings.Contains(rec.Body.String(), `"prompt"`) {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("the file of a refused picture must be deleted")
	}
}

func TestDescribe_UnavailableIs503(t *testing.T) {
	s, _ := describeServer(t, func(string, describe.Options) (describe.Result, error) {
		return describe.Result{}, describe.ErrNotInstalled
	})
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/describe", map[string]any{"project": "p", "source": "ref.png"})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestDescribe_Models(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.assistant.DescribeModels = func(ctx context.Context) (string, string, []describe.Model, error) {
		return "gemma4:26b", "detail-model:30b", []describe.Model{{Name: "gemma4:26b", SizeBytes: 1, Fits: true}}, nil
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/describe/models", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"default":"gemma4:26b"`) || !strings.Contains(rec.Body.String(), `"detail":"detail-model:30b"`) {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}

func TestDescribe_SplitIsPassedAndShotsReturned(t *testing.T) {
	var got describe.Options
	s, _ := describeServer(t, func(path string, opts describe.Options) (describe.Result, error) {
		got = opts
		return describe.Result{Prompt: "first", Model: "gemma4:26b", Kind: describe.KindVideo, Frames: 2, Shots: []describe.Shot{
			{Start: 0, End: 4, Prompt: "first", Motion: "slow push in"},
			{Start: 4, End: 9.5, Prompt: "second"},
		}}, nil
	})
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/describe", map[string]any{"project": "p", "source": "ref.png", "split": true})
	if rec.Code != http.StatusOK || !got.Split {
		t.Fatalf("status %d split=%v: %s", rec.Code, got.Split, rec.Body)
	}
	for _, want := range []string{`"shots":[`, `"start":4`, `"end":9.5`, `"motion":"slow push in"`, `"prompt":"first"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("missing %s in %s", want, rec.Body)
		}
	}
	// Not asked: no split reaches the describer.
	doJSON(t, s.Handler(), http.MethodPost, "/api/describe", map[string]any{"project": "p", "source": "ref.png"})
	if got.Split {
		t.Error("split must default to false")
	}
}

// With no verified model to check the ages the answer has a code of its own, so a dashboard can tell it from a model that is down.
func TestDescribe_NoAgeJudgeHasItsOwnCode(t *testing.T) {
	rec := httptest.NewRecorder()
	assistant.WriteDescribeError(rec, &describe.AgeCheckError{Err: errors.New("none passed")})
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), api.CodeAgeModelUnavailable) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// The picture itself can be sent: nothing is kept of it, and the answers are those of the other form.
func TestDescribe_AnUploadedPictureIsReadAndNotKept(t *testing.T) {
	var gotPath, gotBody string
	var gotOpts describe.Options
	var fail error
	s, _ := describeServer(t, func(path string, opts describe.Options) (describe.Result, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		gotPath, gotOpts, gotBody = path, opts, string(data)
		return describe.Result{Prompt: "A woman in a garden", Model: "gemma4:26b", Kind: describe.KindImage, Frames: 1}, fail
	})
	send := func(name string, fields map[string]string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for k, v := range fields {
			_ = form.WriteField(k, v)
		}
		part, err := form.CreateFormFile("image", name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte("a picture"))
		_ = form.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/describe", &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	gone := func() {
		t.Helper()
		if _, err := os.Stat(filepath.Dir(gotPath)); !os.IsNotExist(err) {
			t.Errorf("%s was kept", gotPath)
		}
	}
	rec := send("Me.JPG", map[string]string{"for": "motion-control", "model": "x:1"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"prompt":"A woman in a garden"`) {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if gotBody != "a picture" || filepath.Base(gotPath) != "picture.jpg" || gotOpts.For != describe.ForMotionControl || gotOpts.Model != "x:1" {
		t.Errorf("path=%q body=%q opts=%+v", gotPath, gotBody, gotOpts)
	}
	gone()
	fail = describe.ErrMinor
	if rec := send("a.png", nil); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "describe_minor") {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	gone()
	fail = describe.ErrNotInstalled
	if rec := send("a.png", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	gone()
	gotPath = ""
	for name, rec := range map[string]*httptest.ResponseRecorder{"a clip": send("a.mp4", nil), "another use": send("a.png", map[string]string{"for": "x"})} {
		if rec.Code != http.StatusBadRequest || gotPath != "" {
			t.Errorf("%s: status %d: %s", name, rec.Code, rec.Body)
		}
	}
}
