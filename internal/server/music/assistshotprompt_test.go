package music

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
)

func shotWriteSeam(s *testServer, text string, err error) *assist.ShotPromptInput {
	var seen assist.ShotPromptInput
	s.Assistant.AssistShotPromptRun = func(ctx context.Context, in assist.ShotPromptInput, model string) (assist.ShotPromptResult, error) {
		seen = in
		if err != nil {
			return assist.ShotPromptResult{}, err
		}
		c := in.Check(text)
		return assist.ShotPromptResult{Text: text, Blocks: c.Blocks, Seconds: c.Seconds, Model: "qwen3:8b"}, nil
	}
	return &seen
}

func postShotWrite(t *testing.T, s *testServer, body map[string]any) (int, ShotPromptWriteAnswer, string) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/assist/shot-prompt", body)
	var a ShotPromptWriteAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	return rec.Code, a, rec.Body.String()
}

func TestAssistShotPrompt_ReturnsTheTextAndWhatTheReaderMadeOfIt(t *testing.T) {
	raw, err := os.ReadFile("../../project/importer/shotprompt/testdata/owner.es.txt")
	if err != nil {
		t.Fatal(err)
	}
	s := mmServer(t)
	seen := shotWriteSeam(s, string(raw), nil)
	ex := []map[string]string{{"prompt": strings.Repeat("a", 5000)}}
	code, a, body := postShotWrite(t, s, map[string]any{"idea": "  un casting de cuatro emociones ", "language": "es", "seconds": 30, "examples": ex})
	if code != http.StatusOK || a.Text != string(raw) || a.Blocks != 4 || a.Seconds != 30 || a.Model != "qwen3:8b" || len(a.Warnings) != 0 {
		t.Fatalf("%d %s", code, body)
	}
	if seen.Idea != "un casting de cuatro emociones" || seen.Language != "es" || seen.Seconds != 30 || seen.Check == nil {
		t.Errorf("the task is told: %+v", *seen)
	}
}

func TestAssistShotPrompt_TheTextConvertsWithNoBlockingLine(t *testing.T) {
	raw, _ := os.ReadFile("../../project/importer/shotprompt/testdata/owner.es.txt")
	s := mmServer(t)
	shotWriteSeam(s, string(raw), nil)
	_, a, _ := postShotWrite(t, s, map[string]any{"idea": "casting"})
	if a.Text == "" {
		t.Fatal("no text")
	}
	// the answer is what POST /api/import/shot-prompt reads: it parses with no problem at all
	if got := doJSON(t, s.Handler(), http.MethodPost, "/api/import/shot-prompt", map[string]any{"text": a.Text}); got.Code == http.StatusBadRequest {
		t.Errorf("the text is not readable by the import: %d %s", got.Code, got.Body.String())
	}
}

func TestAssistShotPrompt_WarnsWhenTheLengthIsNotTheOneAsked(t *testing.T) {
	s := mmServer(t)
	shotWriteSeam(s, "DURATION: 8 s\nSEQUENCE:\n[0–8 s]\n00:00 — She smiles.\n", nil)
	code, a, body := postShotWrite(t, s, map[string]any{"idea": "she smiles", "seconds": 20})
	if code != http.StatusOK || len(a.Warnings) != 1 || !strings.Contains(a.Warnings[0], "20 seconds were asked and the text lasts 8") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestAssistShotPrompt_RefusesWhatItCannotRead(t *testing.T) {
	s := mmServer(t)
	shotWriteSeam(s, "", fmt.Errorf("%w: the duration says 10s", assist.ErrShotPromptInvalid))
	code, _, body := postShotWrite(t, s, map[string]any{"idea": "x"})
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "validation_failed") || !strings.Contains(body, "the duration says 10s") {
		t.Fatalf("%d %s", code, body)
	}
	shotWriteSeam(s, "", assist.ErrRefused)
	if code, _, body := postShotWrite(t, s, map[string]any{"idea": "x"}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "assist_refused") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestAssistShotPrompt_ValidatesTheRequest(t *testing.T) {
	s := mmServer(t)
	called := false
	s.Assistant.AssistShotPromptRun = func(context.Context, assist.ShotPromptInput, string) (assist.ShotPromptResult, error) {
		called = true
		return assist.ShotPromptResult{}, nil
	}
	long := strings.Repeat("a", assist.MaxShotExampleLen+1)
	four := []map[string]string{{"prompt": "a"}, {"prompt": "a"}, {"prompt": "a"}, {"prompt": "a"}}
	for name, body := range map[string]map[string]any{
		"no idea":       {"idea": " "},
		"long idea":     {"idea": strings.Repeat("a", assist.MaxShotIdeaLen+1)},
		"language":      {"idea": "x", "language": "fr"},
		"short":         {"idea": "x", "seconds": 2},
		"long":          {"idea": "x", "seconds": 300},
		"example size":  {"idea": "x", "examples": []map[string]string{{"prompt": long}}},
		"four examples": {"idea": "x", "examples": four},
	} {
		if code, _, b := postShotWrite(t, s, body); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, b)
		}
	}
	if called {
		t.Error("an invalid request does not reach the model")
	}
	// six thousand characters is a valid example
	shotWriteSeam(s, "DURATION: 5 s\nSEQUENCE:\n[0–5 s]\n00:00 — x.\n", nil)
	if code, _, b := postShotWrite(t, s, map[string]any{"idea": "x", "examples": []map[string]string{{"prompt": strings.Repeat("a", assist.MaxShotExampleLen)}}}); code != http.StatusOK {
		t.Errorf("a long example: %d %s", code, b)
	}
}

func TestAssistShotPrompt_IsListedInTheFeatures(t *testing.T) {
	s := mmServer(t)
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/catalog", nil)
	if !strings.Contains(rec.Body.String(), `"shot_prompt_writer"`) {
		t.Errorf("features: %s", rec.Body.String()[:min(400, rec.Body.Len())])
	}
}
