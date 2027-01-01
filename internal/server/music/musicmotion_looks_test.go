package music

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
)

func TestFilmLooks_TheCatalogListsThemWithTheirPictures(t *testing.T) {
	s := mmServer(t)
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/catalog", nil)
	var cat PieceCatalog
	if err := json.Unmarshal(rec.Body.Bytes(), &cat); err != nil {
		t.Fatal(err)
	}
	if len(cat.Looks) != 3 || !slices.Contains(cat.Features, "film-looks") {
		t.Fatalf("looks %v, features %v", cat.Looks, cat.Features)
	}
	for _, l := range cat.Looks {
		still := doJSON(t, s.Handler(), http.MethodGet, l.Still, nil)
		if still.Code != http.StatusOK || still.Header().Get("Content-Type") != "image/jpeg" || still.Body.Len() < 1000 || l.Title.ES == "" || l.SecondsPerSecond <= 0 {
			t.Errorf("%s: %d, %d bytes, %+v", l.Name, still.Code, still.Body.Len(), l)
		}
	}
}

func TestFilmLooks_APieceInALook(t *testing.T) {
	s := mmServer(t)
	v := newPiece(t, s, map[string]any{"look": "miniature"})
	if v.Look != "miniature" || v.Script == nil || v.Script.Look != "miniature" || len(v.Script.Pieces) == 0 || v.Script.Pieces[0].Part != "" || v.ScriptSource != "rule" {
		t.Fatalf("%+v %+v", v, v.Script)
	}
	if v.Estimate == nil || v.Estimate.Seconds < v.SongMap.Duration*3 {
		t.Errorf("estimate %+v", v.Estimate)
	}
	base := "/api/music-motion/pieces/" + v.ID

	rec := doJSON(t, s.Handler(), http.MethodGet, base+"/film-plan", nil)
	var got FilmPlanAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body, err)
	}
	plan := got.FilmPlan
	if len(plan.Scenes) != len(v.Script.Pieces) || plan.Scenes[0].By != looks.ByRule {
		t.Fatalf("%d scenes, %d pieces, by %s", len(plan.Scenes), len(v.Script.Pieces), plan.Scenes[0].By)
	}

	// the person changes what a scene shows; the times are the song's whatever is sent
	plan.Scenes[0].Metaphor, plan.Scenes[0].Start = "a house alone", 99
	rec = doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", plan)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Code, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got.FilmPlan.Scenes[0].Metaphor != "a house alone" || got.FilmPlan.Scenes[0].Start != 0 {
		t.Errorf("kept %+v", got.FilmPlan.Scenes[0])
	}
	for what, change := range map[string]func(p *looks.Plan){
		"an object nobody draws": func(p *looks.Plan) { p.Scenes[0].Objects = []string{"unicorn", "house", "tree"} },
		"a scene less":           func(p *looks.Plan) { p.Scenes = p.Scenes[1:] },
	} {
		bad := got.FilmPlan
		bad.Scenes = slices.Clone(bad.Scenes)
		change(&bad)
		if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", bad); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}

	// what a look cannot take
	for what, r := range map[string]struct{ method, path string }{
		"a script": {http.MethodPut, "/script"}, "a proposal": {http.MethodPost, "/propose"}, "a background": {http.MethodPost, "/backgrounds"},
		"a 3D piece": {http.MethodPost, "/script/s01/blender"}, "a split": {http.MethodPost, "/video/split"},
	} {
		rec := doJSON(t, s.Handler(), r.method, base+r.path, map[string]any{})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "made in a look") {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}

	// the look changes, and comes off
	rec = doJSON(t, s.Handler(), http.MethodPut, base+"/look", map[string]any{"look": "diagram"})
	var changed LookAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &changed)
	if rec.Code != http.StatusOK || changed.Look != "diagram" || changed.Note == "" {
		t.Fatal(rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodPut, base+"/look", map[string]any{"look": ""})
	changed = LookAnswer{}
	_ = json.Unmarshal(rec.Body.Bytes(), &changed)
	if rec.Code != http.StatusOK || changed.Look != "" || changed.Script.Look != "" || changed.Script.Pieces[0].Part == "" {
		t.Fatal(rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, base+"/film-plan", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a piece with no look has no film plan: %d", rec.Code)
	}
}

func TestFilmLooks_ALookThatDoesNotExistOrFit(t *testing.T) {
	s := mmServer(t)
	for what, extra := range map[string]map[string]any{
		"no such look": {"look": "watercolour"},
		"4 by 3":       {"look": "diagram", "resolution": "960x720"},
		"a square":     {"look": "miniature", "resolution": "1080x1080"},
	} {
		body := map[string]any{"project": "songs", "track_id": "night_drive"}
		for k, v := range extra {
			body[k] = v
		}
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces", body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
		if what == "4 by 3" && (!strings.Contains(rec.Body.String(), "16:9") || !strings.Contains(rec.Body.String(), "9:16")) {
			t.Errorf("the answer does not say which proportions there are: %s", rec.Body)
		}
		if what == "no such look" && !strings.Contains(rec.Body.String(), "miniature") {
			t.Errorf("the answer does not name the looks: %s", rec.Body)
		}
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces", nil)
	if strings.Contains(rec.Body.String(), "api-mm-") {
		t.Errorf("something was created: %s", rec.Body)
	}
}
