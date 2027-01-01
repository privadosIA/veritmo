package looks

// The sheets of the vertical film, to be looked at (add-vertical-films, group 1): VERITMO_VERTICAL_SHEETS names a folder; for each look, the eight
// sets with a figure, two things and a line of three rows, and what is hard. The parts the apps cover are tinted. Needs ImageMagick.

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type sheetScene struct {
	name, set, light, shot, does, word, place, text string
	pair                                            bool
	objects                                         []string
	at                                              []float64
}

const sheetSeconds = 8

func sheetFilm(t *testing.T, look string, all []sheetScene) (Plan, Song) {
	t.Helper()
	plan := Plan{Look: look, Moves: wideMoves(t), Lettering: &Lettering{Big: "behind"}}
	for i, s := range all {
		from := float64(i * sheetSeconds)
		scene := PlanScene{FilmScene: FilmScene{Start: from, End: from + sheetSeconds, Repeats: -1, Lines: []Line{{Words: wordsOf(s.text, from+0.2)}}},
			Objects: s.objects, Shot: s.shot, Does: s.does, Pair: s.pair, Word: s.word, Set: s.set, Light: s.light}
		if s.place != "" {
			scene.Lettering = &Lettering{Place: s.place}
		}
		plan.Scenes = append(plan.Scenes, scene)
	}
	length := float64(len(all) * sheetSeconds)
	var beats []float64
	for b := 0.0; b < length; b += 0.5 {
		beats = append(beats, b)
	}
	song := SongOf(plan, length, 120, beats)
	song.Vertical = true
	return plan, song
}

// tinted marks faintly what the apps lay over a vertical picture.
func tinted(t *testing.T, data []byte) image.Image {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(src.Bounds())
	draw.Draw(out, out.Bounds(), src, image.Point{}, draw.Src)
	w, h := float64(out.Bounds().Dx()), float64(out.Bounds().Dy())
	left, right, top, bottom := int(0.12*w), int(0.88*w), int(0.15*h), int(0.8*h)
	veil := image.NewUniform(color.NRGBA{R: 255, G: 0, B: 90, A: 26})
	edge := image.NewUniform(color.NRGBA{R: 255, G: 0, B: 90, A: 110})
	for _, r := range []image.Rectangle{image.Rect(0, 0, int(w), top), image.Rect(0, bottom, int(w), int(h)), image.Rect(0, top, left, bottom), image.Rect(right, top, int(w), bottom)} {
		draw.Draw(out, r, veil, image.Point{}, draw.Over)
	}
	for _, r := range []image.Rectangle{image.Rect(left, top, right, top+2), image.Rect(left, bottom, right, bottom+2), image.Rect(left, top, left+2, bottom), image.Rect(right, top, right+2, bottom)} {
		draw.Draw(out, r, edge, image.Point{}, draw.Over)
	}
	return out
}

func TestVerticalSheets(t *testing.T) {
	dir := os.Getenv("VERITMO_VERTICAL_SHEETS")
	if dir == "" {
		t.Skip("VERITMO_VERTICAL_SHEETS is not set")
	}
	browser := browserPath(t)
	const long = "y vuelvo a casa despacio bajo la misma luna de anoche"
	sets := []sheetScene{
		{name: "calle-dia", set: "street", light: "day", shot: "travelling", does: "walk", text: long, objects: []string{Figure, "heart", "car"}},
		{name: "cuarto-noche", set: "room", light: "night", shot: "close", does: "wait", text: long, objects: []string{Figure, "moon", "clock"}},
		{name: "estudio-amanecer", set: "studio", light: "dawn", shot: "low", does: "sing", text: long, objects: []string{Figure, "note", "microphone"}},
		{name: "campo-lluvia", set: "field", light: "rain", shot: "reveal", does: "look-up", text: long, objects: []string{Figure, "flower", "cloud"}},
		{name: "playa-dia", set: "beach", light: "day", shot: "orbit", does: "wave", text: long, objects: []string{Figure, "bird", "boat"}},
		{name: "nieve-noche", set: "snow", light: "night", shot: "orbit", does: "cold", text: long, objects: []string{Figure, "house", "key"}},
		{name: "escenario-amanecer", set: "stage", light: "dawn", shot: "overhead", does: "dance-1", text: long, objects: []string{Figure, "star", "lantern"}},
		{name: "mesa-lluvia", set: "table", light: "rain", shot: "crossing", does: "wait", text: long, objects: []string{Figure, "candle", "cup"}},
	}
	hard := []sheetScene{
		{name: "tumbado", set: "room", light: "night", shot: "close", does: "sleep", text: "me quedo dormido pensando en ti", objects: []string{Figure, "bed", "moon"}},
		{name: "piano", set: "studio", light: "dawn", shot: "low", does: "piano", text: "tu piano suena otra vez", objects: []string{Figure, "piano", "note"}},
		{name: "bateria", set: "stage", light: "day", shot: "orbit", does: "drum", text: "el ritmo no se para", objects: []string{Figure, "drum", "star"}},
		{name: "dos-figuras", set: "snow", light: "night", shot: "pair", does: "hug", pair: true, text: "un abrazo bajo la nieve", objects: []string{Figure, "house"}},
		{name: "cruza", set: "field", light: "day", shot: "travelling", does: MinePrefix + "bbbbbbbbbbbb", text: "cruzo el campo sin mirar", objects: []string{Figure, "flower"}, at: []float64{0.5, 3, 7}},
		{name: "palabra-grande", set: "beach", light: "day", shot: "orbit", does: "wait", word: "mar", text: "te espero junto al mar", objects: []string{Figure, "boat"}},
		{name: "frase-arriba", set: "street", light: "night", shot: "travelling", does: "sing", place: PlaceAbove, text: long, objects: []string{Figure, "streetlamp"}},
		{name: "autobus", set: "street", light: "day", shot: "close", does: "wave", word: "autobús", text: "se va el último autobús", objects: []string{Figure, "bus"}},
		{name: "sin-figura-coche", set: "street", light: "rain", shot: "close", text: "memories flicker", objects: []string{"car", "streetlamp"}},
		{name: "sin-figura-casa", set: "street", light: "day", shot: "overhead", text: "en este momento", objects: []string{"house", "streetlamp"}},
	}
	only := os.Getenv("VERITMO_VERTICAL_LOOK")
	for _, look := range []string{Comic, Diagram, Miniature} {
		if only != "" && only != look {
			continue
		}
		for sheet, all := range map[string][]sheetScene{"decorados": sets, "dificil": hard} {
			plan, song := sheetFilm(t, look, all)
			var codes []string
			for _, one := range plan.Scenes {
				codes = append(codes, RuleCode(look, one))
			}
			history, err := History(context.Background(), browser, look, song, codes)
			if err != nil {
				t.Fatal(look, err)
			}
			parts := t.TempDir()
			var files []string
			for i, one := range all {
				p, err := ScenePage(look, song, codes, i, history)
				if err != nil {
					t.Fatal(look, one.name, err)
				}
				s := session(t, p)
				moments := one.at
				if moments == nil {
					moments = []float64{sheetSeconds - 1.2}
				}
				for k, at := range moments {
					shot := frame(t, s, at)
					path := filepath.Join(parts, fmt.Sprintf("%02d-%d.png", i, k))
					f, err := os.Create(path)
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(f, tinted(t, shot)); err != nil {
						t.Fatal(err)
					}
					f.Close()
					label := one.name
					if len(moments) > 1 {
						label += fmt.Sprintf(" %.1f s", at)
					}
					files = append(files, "-label", label, path)
					report(t, s, look+" "+label, one.place == PlaceAbove)
				}
				if w := warnings(t, s); len(w) > 0 {
					t.Log(look, one.name, "warnings:", strings.Join(w, " | "))
				}
				if w := s.Problems(); len(w) > 0 {
					t.Error(look, one.name, w)
				}
				s.Close()
			}
			out := filepath.Join(dir, look+"-"+sheet+".png")
			tile := "4x"
			if sheet == "dificil" {
				tile = "5x"
			}
			args := append([]string{"montage", "-pointsize", "18"}, files...)
			args = append(args, "-tile", tile, "-geometry", "360x640+6+6", "-depth", "8", "PNG24:"+out)
			if got, err := exec.Command("magick", args...).CombinedOutput(); err != nil {
				t.Fatal(err, string(got))
			}
		}
	}
}

// report says how much of the height the figure takes and whether a word is where the apps would cover it.
func report(t *testing.T, s interface {
	EvalJSON(context.Context, string, any) error
}, what string, above bool) {
	t.Helper()
	var got struct {
		Figure  [][2]float64
		Letters [][4]float64
		Bigs    struct{ Boxes [][4]float64 }
	}
	if err := s.EvalJSON(context.Background(), "JSON.stringify({Figure: window.__figure(), Letters: window.__letters(), Bigs: window.__bigs()})", &got); err != nil {
		t.Fatal(err)
	}
	const w, h = float64(Height), float64(Width)
	line := what
	if len(got.Figure) > 0 {
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, p := range got.Figure {
			x0, y0, x1, y1 = math.Min(x0, p[0]), math.Min(y0, p[1]), math.Max(x1, p[0]), math.Max(y1, p[1])
		}
		line += fmt.Sprintf(": figure y %.0f-%.0f%% x %.0f-%.0f%%", 100*y0/h, 100*y1/h, 100*x0/w, 100*x1/w)
	}
	for kind, boxes := range map[string][][4]float64{"line": got.Letters, "large word": got.Bigs.Boxes} {
		if len(boxes) == 0 {
			continue
		}
		x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
		for _, b := range boxes {
			x0, y0, x1, y1 = math.Min(x0, b[0]), math.Min(y0, b[1]), math.Max(x1, b[2]), math.Max(y1, b[3])
		}
		line += fmt.Sprintf("; %s y %.0f-%.0f%% x %.0f-%.0f%%", kind, 100*y0/h, 100*y1/h, 100*x0/w, 100*x1/w)
		if x0 < 0.12*w-1 || x1 > 0.88*w+1 || y0 < 0.15*h-1 || y1 > 0.8*h+1 {
			line += " <- IN WHAT THE APPS COVER"
		}
	}
	t.Log(line)
}
