package music

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/video/motion"
)

// houseMotion is one of the motions the fitting is tested with.
func houseMotion(t *testing.T, name string) gestures.Motion {
	t.Helper()
	read := func(part string) []float32 {
		b, err := os.ReadFile(filepath.Join("..", "..", "music", "musicmotion", "gestures", "testdata", "house", name+part))
		if err != nil {
			t.Fatal(err)
		}
		out := make([]float32, len(b)/4)
		for i := range out {
			out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		}
		return out
	}
	return gestures.Motion{Root: read(".root.f32"), Turns: read(".rot.f32")}
}

func TestFilmGestures_APieceKeepsItsOwnCopy(t *testing.T) {
	wave := houseMotion(t, "wave") // read before the server moves to its folder
	browser, noChrome := motion.Find("")
	s := mmServer(t)
	s.motionBrowser = func() (motion.Browser, error) { return browser, noChrome }
	v := newPiece(t, s, map[string]any{"look": "miniature"})
	base := "/api/music-motion/pieces/" + v.ID
	kept, err := gestures.NewStore(s.Stack.Store).Keep(gestures.Movement{Title: "mi saludo", Say: "saluda", EN: "a person waves", Motion: wave})
	if err != nil {
		t.Fatal(err)
	}
	put := func(plan looks.Plan) (FilmPlanAnswer, int, string) {
		rec := doJSON(t, s.Handler(), http.MethodPut, base+"/film-plan", plan)
		var got FilmPlanAnswer
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return got, rec.Code, rec.Body.String()
	}
	plan := planOf(t, s, v.ID).FilmPlan
	plan.Scenes[0].Objects, plan.Scenes[0].Does = []string{looks.Figure}, "mine:000000000000"
	plan.Scenes[0].Acts, plan.Scenes[0].Word = nil, ""
	if _, code, body := put(plan); code != http.StatusUnprocessableEntity {
		t.Fatalf("a movement there is not: %d %s", code, body)
	}
	// what a screen sends of the takes is not read
	plan.Scenes[0].Does = kept.Does()
	plan.Moves = map[string]looks.Move{kept.Does(): {Title: "x", Data: "<script>"}, "mine:aaaaaaaaaaaa": {Data: "x"}}
	got, code, body := put(plan)
	if code != http.StatusOK {
		t.Fatal(code, body)
	}
	move := got.FilmPlan.Moves[kept.Does()]
	if len(got.FilmPlan.Moves) != 1 || move.Data != kept.Take.Data || move.Title != "mi saludo" || got.FilmPlan.Scenes[0].By != looks.ByPerson {
		t.Fatalf("%+v", got.FilmPlan.Moves)
	}

	page := func() string {
		saved, ok := musicmotion.LoadFilmPlan(s.place(v.ID))
		if !ok {
			t.Fatal("no plan")
		}
		p, err := looks.ScenePage("miniature", looks.SongOf(saved, v.SongMap.Duration, v.SongMap.BPM, v.SongMap.Beats), musicmotion.FilmCodes("miniature", saved), 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		return p.HTML
	}
	frame := func(plan looks.Plan) []byte {
		rec := doJSON(t, s.Handler(), http.MethodPost, base+"/film-plan/preview", map[string]any{"plan": plan, "t": 1.0})
		if rec.Code != http.StatusOK {
			t.Fatal(rec.Code, rec.Body)
		}
		return rec.Body.Bytes()
	}
	before, drawn := page(), []byte(nil)
	if noChrome == nil {
		drawn = frame(got.FilmPlan)
		// not the figure waiting, which is what a page with no take of it would draw
		other := got.FilmPlan
		other.Scenes = slices.Clone(other.Scenes)
		other.Scenes[0].Does = "wait"
		if slices.Equal(drawn, frame(other)) {
			t.Error("the movement of the person is not what is drawn")
		}
	}

	if ok, err := gestures.NewStore(s.Stack.Store).Delete(kept.ID); !ok || err != nil {
		t.Fatal(ok, err)
	}
	// the plan is saved again, as a screen would after changing something else
	got.FilmPlan.Scenes[0].Metaphor = "the figure greets"
	got, code, body = put(got.FilmPlan)
	if code != http.StatusOK || got.FilmPlan.Moves[kept.Does()].Data != kept.Take.Data {
		t.Fatalf("after deleting it: %d %s", code, body)
	}
	if page() != before {
		t.Error("the page of the scene changed")
	}
	if noChrome == nil && !slices.Equal(drawn, frame(got.FilmPlan)) {
		t.Error("the film does not draw the same")
	}
	// a scene that stops doing it leaves no copy behind
	got.FilmPlan.Scenes[0].Does = "wave"
	if got, code, body = put(got.FilmPlan); code != http.StatusOK || len(got.FilmPlan.Moves) != 0 {
		t.Errorf("%d %s", code, body)
	}
}
