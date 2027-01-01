package music

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/video/motion"
)

type suggestWriter struct{ system, asked string }

func (w *suggestWriter) Write(_ context.Context, system, user string, _ int) (string, error) {
	w.system, w.asked = system, user
	return `{"set":"room","light":"night","does":"think","objects":["figure","clock"],"acts":{},"shot":"close","left_out":["un dragón"]}`, nil
}

// A scene asked for in words is answered and not saved.
func TestFilmLooks_ASceneAskedInWords(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, map[string]any{"look": "miniature"})
	base := "/api/music-motion/pieces/" + v.ID + "/film-plan"
	writer := &suggestWriter{}
	s.motionWriter = func(context.Context) (motion.Writer, motion.ModelInfo, error) { return writer, motion.ModelInfo{}, nil }
	before, _ := s.place(v.ID).ReadDoc(musicmotion.DocFilmPlan)

	rec := doJSON(t, s.Handler(), http.MethodPost, base+"/scenes/1/suggest", map[string]any{"say": "que el reloj vaya hacia atrás y salga un dragón"})
	var got FilmSuggestAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body, err)
	}
	// the model answers a night: the sentence does not ask for one, so the light stays
	if got.Scene.Acts["clock"] != "runs-back" || got.Scene.Light != "day" || !slices.Contains(got.Scene.Objects, "window") || len(got.LeftOut) != 1 || got.LeftOut[0] != "un dragón" {
		t.Errorf("%+v %v", got.Scene, got.LeftOut)
	}
	if !strings.Contains(writer.asked, "hacia atrás") || !strings.Contains(writer.system, "left_out") {
		t.Error("the model was not told the sentence")
	}
	if got.Guessed {
		t.Error("said to be a guess")
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/scenes/1/suggest", map[string]any{"say": "más romántico"})
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || !got.Guessed || got.Scene.Light != "night" {
		t.Error("not guessed", rec.Code, rec.Body, err)
	}
	if after, _ := s.place(v.ID).ReadDoc(musicmotion.DocFilmPlan); string(after) != string(before) {
		t.Error("something was saved")
	}
	for what, c := range map[string]struct {
		path string
		body map[string]any
		code int
	}{
		"no sentence":     {"/scenes/1/suggest", map[string]any{"say": "  "}, http.StatusUnprocessableEntity},
		"a long one":      {"/scenes/1/suggest", map[string]any{"say": strings.Repeat("a ", 250)}, http.StatusUnprocessableEntity},
		"no such scene":   {"/scenes/0/suggest", map[string]any{"say": "algo"}, http.StatusNotFound},
		"past the scenes": {"/scenes/999/suggest", map[string]any{"say": "algo"}, http.StatusNotFound},
	} {
		if rec := doJSON(t, s.Handler(), http.MethodPost, base+c.path, c.body); rec.Code != c.code {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
}
