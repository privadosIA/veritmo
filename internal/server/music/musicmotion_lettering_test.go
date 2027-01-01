package music

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/video/motion"
)

// The person writes what is read in a scene and how the letter looks: it is kept, what cannot be drawn is refused with why, the song does not
// change, and one second of it is seen before anything is saved.
func TestFilmLooks_TheLetterOfAFilm(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, map[string]any{"look": "miniature"})
	base := "/api/music-motion/pieces/" + v.ID

	plan := func() looks.Plan {
		t.Helper()
		var got FilmPlanAnswer
		rec := doJSON(t, s.Handler(), http.MethodGet, base+"/film-plan", nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatal(rec.Code, rec.Body, err)
		}
		return got.FilmPlan
	}
	first := plan()
	if first.Lettering == nil || first.Lettering.Big != "behind" {
		t.Errorf("a new film writes its large word behind the figure: %+v", first.Lettering)
	}
	i := slices.IndexFunc(first.Scenes, func(s looks.PlanScene) bool { return len(s.Lines) > 0 })
	if i < 0 {
		t.Fatal("nothing is sung")
	}
	sung := first.Scenes[i].Text()

	text, off := "  otra   frase ", false
	next := plan()
	next.Scenes[i].Says, next.Scenes[i].Word = &text, ""
	next.Letter, next.Lettering = &off, &looks.Lettering{Font: "fraunces", Color: "sage"}
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", next); rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	kept := plan()
	if got := kept.Scenes[i]; got.Says == nil || *got.Says != "otra frase" || got.By != looks.ByPerson || got.Text() != sung || got.ReadText() != "otra frase" {
		t.Errorf("kept %+v", got)
	}
	if kept.Lettered() || kept.Lettering == nil || kept.Lettering.Font != "fraunces" {
		t.Errorf("the letter: %v %+v", kept.Letter, kept.Lettering)
	}
	if now := pieceViewIn(t, doJSON(t, s.Handler(), http.MethodGet, base, nil), http.StatusOK); now.SongMap.Duration != v.SongMap.Duration || len(now.SongMap.Words) != len(v.SongMap.Words) {
		t.Error("the song changed")
	}

	for what, c := range map[string]struct {
		change func(p *looks.Plan)
		want   string
	}{
		"too many words":    {func(p *looks.Plan) { long := strings.Repeat("y ", 59); p.Scenes[i].Says = &long }, "fit"},
		"a colour not read": {func(p *looks.Plan) { p.Lettering = &looks.Lettering{Color: "indigo"} }, "not read"},
		"no such typeface":  {func(p *looks.Plan) { p.Scenes[i].Lettering = &looks.Lettering{Font: "comic"} }, "no typeface"},
	} {
		bad := plan()
		c.change(&bad)
		for _, call := range []struct {
			method, path string
			body         any
		}{{http.MethodPut, base + "/film-plan", bad}, {http.MethodPost, base + "/film-plan/preview", map[string]any{"plan": bad, "t": 0}}} {
			if rec := doJSON(t, s.Handler(), call.method, call.path, call.body); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), c.want) {
				t.Errorf("%s, %s: %d %s", what, call.method, rec.Code, rec.Body)
			}
		}
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/film-plan/preview", map[string]any{"t": 1e6}); rec.Code != http.StatusUnprocessableEntity {
		t.Error("outside the film:", rec.Code, rec.Body)
	}

	browser, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	s.motionBrowser = func() (motion.Browser, error) { return browser, nil }
	at := kept.Scenes[i].End - 0.3
	shown := func(body map[string]any) []byte {
		t.Helper()
		rec := doJSON(t, s.Handler(), http.MethodPost, base+"/film-plan/preview", body)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
			t.Fatal(rec.Code, rec.Body)
		}
		return rec.Body.Bytes()
	}
	saved := shown(map[string]any{"t": at})
	with := kept
	with.Letter = nil
	if tried := shown(map[string]any{"plan": with, "t": at}); bytes.Equal(saved, tried) {
		t.Error("the preview does not show the plan sent")
	}
	if now := plan(); now.Lettered() {
		t.Error("the preview saved the plan")
	}
}
