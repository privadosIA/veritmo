package story

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/project/importer/shotprompt"
)

// The text the program writes from a video is read by the reader with every line in its block and as a line that is said.
func TestAPromptWrittenFromAVideoIsReadWithNoFault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reply any = map[string]any{"models": []map[string]any{{"name": "qwen3:8b", "size": 1}}}
		if r.URL.Path == "/api/chat" {
			reply = map[string]any{"message": map[string]string{"content": `{"subject":"A man","actions":["He waves.","He waits.","He leaves."]}`}}
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	defer srv.Close()
	var lines []assist.HeardLine
	var words []assist.HeardWord
	for i, w := range strings.Fields("Welcome to the class. This one is short. It was you. And that is all for today, thank you.") {
		words = append(words, assist.HeardWord{Text: w, Start: 0.6 + float64(i)*0.9, End: 1.0 + float64(i)*0.9})
	}
	lines = assist.LinesFromWords(words, 0)
	for _, language := range []string{"en", "es"} {
		n := assist.ShotNotes{Duration: 20.4, Language: "en", Cuts: []float64{13.6}, Lines: lines,
			Blocks: []assist.VideoBlock{{Start: 0, End: 6.8, Face: true}, {Start: 6.8, End: 13.6}, {Start: 13.6, End: 20.4, Face: true}}}
		a := &assist.Assistant{Host: srv.URL, Model: "qwen3:8b", Device: assist.DeviceCPU, MemAvailable: func() (int64, error) { return 64 << 30, nil }}
		got, err := a.WriteShotPrompt(context.Background(), assist.ShotPromptInput{Video: &n, Language: language, Check: CheckShotText})
		if err != nil {
			t.Fatal(err)
		}
		p, err := shotprompt.Parse(got.Text)
		if err != nil {
			t.Fatalf("%s: %v\n%s", language, err, got.Text)
		}
		if problems := CheckShotText(got.Text).Problems; len(problems) != 0 {
			t.Errorf("%s: %v\n%s", language, problems, got.Text)
		}
		said := 0
		for _, b := range p.Blocks {
			for _, e := range b.Events {
				if e.Kind != shotprompt.Action {
					said++
				}
			}
		}
		if said != len(lines) || p.Duration != 20 {
			t.Errorf("%s: %d lines said of %d, duration %v\n%s", language, said, len(lines), p.Duration, got.Text)
		}
	}
}
