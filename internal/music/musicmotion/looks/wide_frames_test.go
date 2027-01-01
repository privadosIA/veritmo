package looks

// The films at 16:9 are drawn as before there were vertical ones, pixel for pixel (add-vertical-films D1). VERITMO_WIDE_FRAMES names a folder:
// the first run keeps there the frames of a fixed set of scenes as they are drawn then, and every later one asks for the same bytes. The frames
// are those of one machine and one browser, so they are not kept with the code and the test is skipped without the folder.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

// wideMoves are two movements of the person, made from takes of the house: one that stays and one that crosses the set.
func wideMoves(t *testing.T) map[string]Move {
	t.Helper()
	raw, err := os.ReadFile("figure.json")
	if err != nil {
		t.Fatal(err)
	}
	var takes map[string]Move
	if err := json.Unmarshal(raw, &takes); err != nil {
		t.Fatal(err)
	}
	walk, err := skeleton.Decode(takes["walk"].Data)
	if err != nil {
		t.Fatal(err)
	}
	long := append(append([]skeleton.Pose{}, walk...), walk...)
	for f := range long {
		root := long[f].P[skeleton.Hips]
		root[0] += 5 * float64(f) / float64(len(long)-1)
		long[f].Place(root)
	}
	stays, crosses := takes["wave"], takes["walk"]
	stays.Title, crosses.Title, crosses.Data = "saluda", "cruza", skeleton.Encode(long)
	return map[string]Move{MinePrefix + "aaaaaaaaaaaa": stays, MinePrefix + "bbbbbbbbbbbb": crosses}
}

// wideFilm is the fixed set of scenes, four seconds each.
func wideFilm(t *testing.T, look string) (Plan, Song) {
	t.Helper()
	moves := wideMoves(t)
	type one struct {
		set, light, shot, does, word, place, text string
		pair                                      bool
		objects                                   []string
	}
	all := []one{
		{set: "street", light: "day", shot: "travelling", does: "walk", word: "luna", text: "camino a casa bajo la luna", objects: []string{Figure, "car", "heart"}},
		{set: "room", light: "night", shot: "close", does: "sleep", text: "me quedo dormido pensando en ti", objects: []string{Figure, "bed", "moon"}},
		{set: "studio", light: "dawn", shot: "low", does: "piano", word: "piano", text: "tu piano suena otra vez", objects: []string{Figure, "piano", "note"}},
		{set: "field", light: "rain", shot: "reveal", does: MinePrefix + "bbbbbbbbbbbb", text: "cruzo el campo sin mirar", objects: []string{Figure, "flower", "cloud"}},
		{set: "beach", light: "day", shot: "orbit", does: MinePrefix + "aaaaaaaaaaaa", word: "mar", text: "te saludo desde el mar", objects: []string{Figure, "bird", "boat"}},
		{set: "snow", light: "night", shot: "pair", does: "hug", pair: true, text: "un abrazo bajo la nieve", objects: []string{Figure, "house"}},
		{set: "stage", light: "dawn", shot: "overhead", does: "drum", word: "ritmo", text: "el ritmo no se para", objects: []string{Figure, "drum", "lantern"}},
		{set: "table", light: "rain", shot: "crossing", text: "queda una taza y una vela", objects: []string{"candle", "cup", "key"}},
		{light: "day", shot: "orbit", word: "reloj", text: "miro el reloj parado", objects: []string{"clock", "heart"}},
		{set: "street", light: "night", shot: "travelling", does: "sing", place: PlaceAbove, text: "y canto muy alto para que me oigas desde donde quiera que estés", objects: []string{Figure, "streetlamp"}},
		{set: "room", light: "day", shot: "reveal", does: "sitting", text: "", objects: []string{Figure, "chair", "window"}},
	}
	plan := Plan{Look: look, Moves: moves, Lettering: &Lettering{Big: "behind"}}
	var beats []float64
	for i, s := range all {
		scene := PlanScene{FilmScene: FilmScene{Start: float64(i * 4), End: float64(i*4 + 4), Repeats: -1}, Objects: s.objects, Shot: s.shot, Does: s.does, Pair: s.pair,
			Word: s.word, Set: s.set, Light: s.light}
		if s.text != "" {
			scene.Lines = []Line{{Words: wordsOf(s.text, float64(i*4)+0.2)}}
		}
		if s.place != "" {
			scene.Lettering = &Lettering{Place: s.place}
		}
		plan.Scenes = append(plan.Scenes, scene)
	}
	length := float64(len(all) * 4)
	for b := 0.0; b < length; b += 0.5 {
		beats = append(beats, b)
	}
	return plan, SongOf(plan, length, 120, beats)
}

func TestWideFramesAreUnchanged(t *testing.T) {
	dir := os.Getenv("VERITMO_WIDE_FRAMES")
	if dir == "" {
		t.Skip("VERITMO_WIDE_FRAMES is not set")
	}
	browser := browserPath(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	kept, compared := 0, 0
	same := func(name string, got []byte) {
		path := filepath.Join(dir, name)
		was, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			kept++
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		compared++
		if !bytes.Equal(was, got) {
			changed := path + ".now"
			_ = os.WriteFile(changed, got, 0o644)
			t.Errorf("%s is not as it was (%d pixels apart): the new one is in %s", name, pixelsApart(was, got), changed)
		}
	}
	for _, look := range []string{Diagram, Comic, Miniature} {
		plan, song := wideFilm(t, look)
		var codes []string
		for _, one := range plan.Scenes {
			codes = append(codes, RuleCode(look, one))
		}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil {
			t.Fatal(look, err)
		}
		told, _ := json.MarshalIndent(history, "", " ")
		same(look+"-history.json", told)
		draw := func(name string, sg Song, i int, moments []float64) {
			p, err := ScenePage(look, sg, codes, i, history)
			if err != nil {
				t.Fatal(look, i, err)
			}
			s := session(t, p)
			defer s.Close()
			for _, at := range moments {
				same(fmt.Sprintf("%s-%s-%02d-%.2f.png", look, name, i+1, at), frame(t, s, at))
			}
		}
		for i := range song.Scenes {
			draw("film", song, i, []float64{0.4, 2, 3.65})
		}
		bare, none := song, song
		bare.Bare, bare.BareWord, none.NoLetter = true, true, true
		draw("bare", bare, 0, []float64{2})
		draw("noletter", none, 0, []float64{2})
	}
	t.Logf("%d kept, %d compared", kept, compared)
}
