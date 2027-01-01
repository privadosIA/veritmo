package looks

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/video/motion"
)

// usualWords are 131 words songs are made of. The design counted 131 and did not keep its list: this one is made of its fifteen missing words and of the
// commonest things of lyrics in English.
var usualWords = strings.Fields(`
heart love moon sun star sky night rain fire water sea river ocean wave mountain tree flower leaf forest road street city
town house home door window bed room chair table key lock clock time watch train car boat ship plane bus bike bridge
bird dog cat horse fish butterfly wolf snake lion cloud storm snow wind lightning rainbow island beach garden field stone rock sand
ice smoke flame candle light lamp shadow eye hand face lips tear smile kiss mouth ear foot letter envelope book page pen
phone camera radio music song guitar piano drum dance microphone ring crown diamond money balloon kite compass anchor mirror glass bottle wine
coffee sword gun arrow target shield cage maze broken ladder wall tower castle angel devil ghost skull doll dress umbrella neon
`)

// noDrawing and noPiece are the usual words that find nothing: the writer is given no name for them.
var (
	noDrawing = strings.Fields(`wave lion field stone sand shadow lips smile mouth kite compass maze doll`)
	noPiece   = strings.Fields(`room dog cat horse fish wolf snake lion wind lightning rainbow stone rock ice shadow eye hand face lips smile mouth ear foot pen camera dance kite compass sword gun arrow target shield cage maze broken angel devil ghost skull doll dress`)
)

func TestUsualWords(t *testing.T) {
	if len(usualWords) != 131 {
		t.Fatalf("%d words, not 131", len(usualWords))
	}
	for look, none := range map[string][]string{Diagram: noDrawing, Miniature: noPiece} {
		var got []string
		for _, w := range usualWords {
			found := Search(look, w, 16)
			if len(found) == 0 {
				got = append(got, w)
			}
			for _, n := range found {
				if look == Miniature && !slices.Contains(pieces[Miniature], n) {
					t.Errorf("%q gives %q to the miniature, which is no piece of it", w, n)
				}
				if drawnAsDiagram(look) && !slices.Contains(pieces[look], n) && !recognised(n) {
					t.Errorf("%q gives %q, which is not known at a glance", w, n)
				}
			}
		}
		if !slices.Equal(got, none) {
			t.Errorf("%s: the words that find nothing are %q", look, got)
		}
	}
}

func TestTheFirstAnswerIsTheThing(t *testing.T) {
	want := map[string][]string{
		Miniature: {"heart", "moon", "train", "rain", "bird", "fire", "key"},
		Diagram:   {"heart", "moon", "train", "rain:cloud-rain", "bird", "fire:flame", "key"},
	}
	for look, words := range want {
		for _, pair := range words {
			word, first, ok := strings.Cut(pair, ":")
			if !ok {
				first = word
			}
			got := Search(look, word, 16)
			if len(got) == 0 || got[0] != first {
				t.Errorf("%s: %q gives %v, not %q first", look, word, got, first)
			}
		}
	}
}

func TestSearchLimitsAndKeepsBrandsOut(t *testing.T) {
	if got := Search(Diagram, "heart", 2); len(got) != 2 {
		t.Errorf("heart gives %v, not 2 names", got)
	}
	for _, brand := range []string{"twitter", "google", "apple", "spotify", "instagram"} {
		for _, n := range Search(Diagram, brand, 16) {
			if strings.HasPrefix(n, "brand-") {
				t.Errorf("%q finds the mark %q", brand, n)
			}
		}
	}
	for _, dubious := range []string{"fog", "compass", "sunset"} {
		if got := Search(Diagram, dubious, 16); slices.Contains(got, dubious) || slices.Contains(got, "haze") {
			t.Errorf("%q gives %v", dubious, got)
		}
	}
	if len(pieces[Miniature]) != 68 || slices.Contains(pieces[Miniature], "circle") {
		t.Errorf("the miniature has %d pieces", len(pieces[Miniature]))
	}
}

// shapes writes a scene that draws the names, six by three, each with its name under it.
func shapes(names []string) string {
	var b strings.Builder
	b.WriteString("look.shot({name:'orbit'});\n")
	for i, n := range names {
		x, y := 0.09+0.164*float64(i%6), 0.2+0.29*float64(i/6)
		fmt.Fprintf(&b, "look.shape({name:'%s', at:[%.3f,%.3f], size:0.17, in:0, draw:0.5});\n", n, x, y)
	}
	return b.String()
}

func song() Song {
	return Song{Duration: 4, BPM: 120, Beats: []float64{0, 0.5, 1, 1.5, 2, 2.5, 3, 3.5}, Downbeats: []float64{0, 2},
		Scenes: []Scene{{Start: 0, End: 4}}}
}

func open(t *testing.T, look, code string) *motion.Session {
	t.Helper()
	return openSong(t, look, song(), code)
}

func openSong(t *testing.T, look string, sg Song, code string) *motion.Session {
	t.Helper()
	p, err := Page(look, sg, []string{code})
	if err != nil {
		t.Fatal(err)
	}
	return session(t, p)
}

func session(t *testing.T, p motion.Page) *motion.Session {
	t.Helper()
	b, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	s, err := motion.Open(context.Background(), b.Path, p, motion.Limits{Frame: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func frame(t *testing.T, s *motion.Session, at float64) []byte {
	t.Helper()
	png, err := s.Frame(context.Background(), at)
	if err != nil {
		t.Fatal(err)
	}
	return png
}

func warnings(t *testing.T, s *motion.Session) []string {
	t.Helper()
	var w []string
	if err := s.EvalJSON(context.Background(), "JSON.stringify(window.__warnings)", &w); err != nil {
		t.Fatal(err)
	}
	return w
}

// Every piece of each kit, and drawings of the set, are drawn with no warning and the same twice, with nothing asked of the network.
func TestEveryPieceAndDrawingByName(t *testing.T) {
	drawn := []string{"key", "umbrella", "heart-broken", "campfire", "sailboat", "feather", "cloud-rain", "bulb", "anchor"}
	for look := range Kits {
		t.Run(look, func(t *testing.T) {
			all := slices.Clone(pieces[look])
			if drawnAsDiagram(look) {
				all = append(all, drawn...)
			}
			for from := 0; from < len(all); from += 7 { // two main, two sides and three small: all have room
				some := all[from:min(from+7, len(all))]
				s := open(t, look, shapes(some))
				first := frame(t, s, 3)
				frame(t, s, 1)
				if !bytes.Equal(first, frame(t, s, 3)) {
					t.Errorf("%v: the picture at 3 s is not the same twice", some)
				}
				if w := warnings(t, s); len(w) > 0 {
					t.Errorf("%v: %v", some, w)
				}
				if p := s.Problems(); len(p) > 0 {
					t.Errorf("%v: %v", some, p)
				}
			}
		})
	}
}

// shown is what a look says is on screen.
type shown struct {
	Width, Height float64
	Pieces        []struct {
		Name, Role string
		Front      bool
		Box        [4]float64
	}
	Captions [][4]float64
}

func read[T any](t *testing.T, s *motion.Session, of string) T {
	t.Helper()
	var text string
	var v T
	if err := s.EvalJSON(context.Background(), "JSON.stringify("+of+")", &v); err != nil {
		t.Fatal(err, text)
	}
	return v
}

func apart(a, b [4]float64) bool { return a[2] <= b[0] || b[2] <= a[0] || a[3] <= b[1] || b[3] <= a[1] }

// hidden is how much of a the box b covers, from 0 to 1.
func hidden(a, b [4]float64) float64 {
	w, h := min(a[2], b[2])-max(a[0], b[0]), min(a[3], b[3])-max(a[1], b[1])
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h / ((a[2] - a[0]) * (a[3] - a[1]))
}

var shotNames = []string{"travelling", "close", "reveal", "overhead", "orbit", "crossing", "low", "pair"}

// What every shot keeps whatever its writer asks: at the word of the main piece it is seen whole, large enough and with nothing in front; the camera
// moves; the large word is never taller than a quarter of the frame, stays in it, and the small line too.
func TestEveryShot(t *testing.T) {
	words := []Line{{Words: []Word{{Text: "lost", Start: 0.3, End: 0.6}, {Text: "in", Start: 0.7, End: 0.9}, {Text: "the", Start: 1, End: 1.2}, {Text: "rain", Start: 1.4, End: 2}}}}
	for look, names := range map[string][]string{
		Miniature: {"candle", "house", "train", "tree"},
		Diagram:   {"guitar", "house", "bird", "key"},
	} {
		for _, shot := range shotNames {
			// a word sung at once, in the middle and at the end
			for _, word := range []string{"lost", "rain"} {
				t.Run(look+"/"+shot+"/"+word, func(t *testing.T) {
					sg := song()
					sg.Scenes[0].Lines = words
					code := fmt.Sprintf("look.shot({name:'%s', main:'m', word:'%s'});\nlook.shape({id:'m', name:'%s', role:'main'});\n['%s'].forEach(function (n) { look.shape({name:n}); });\nlook.words(scene.lines[0], {accent:'%s', big:{}});",
						shot, word, names[0], strings.Join(names[1:], "','"), word)
					s := openSong(t, look, sg, code)
					at := map[string]float64{"lost": 0.6, "rain": 1.4}[word]
					var seen [][4]float64
					for _, when := range []float64{0.05, at, 2.4, 3.9} {
						frame(t, s, when)
						on := read[shown](t, s, "window.__pieces()")
						var main [4]float64
						for _, p := range on.Pieces {
							if p.Role == "main" {
								main = p.Box
							}
						}
						seen = append(seen, main)
						for _, b := range read[struct{ Boxes [][4]float64 }](t, s, "window.__bigs()").Boxes {
							if h := (b[3] - b[1]) / on.Height; h > 0.25 || b[0] < 0 || b[1] < 0 || b[2] > on.Width || b[3] > on.Height {
								t.Errorf("%v s: the large word is not read: %v", when, b)
							}
						}
						if when != at {
							continue
						}
						if main[0] < 0 || main[1] < 0 || main[2] > on.Width || main[3] > on.Height {
							t.Errorf("at its word the main piece is cut: %v of %v by %v", main, on.Width, on.Height)
						}
						// large by its height, or by its width when it is a wide thing (a guitar)
						if tall, wide := (main[3]-main[1])/on.Height, (main[2]-main[0])/on.Width; tall < 0.28 && wide < 0.35 || tall > 0.8 {
							t.Errorf("at its word the main piece is %.2f of the height and %.2f of the width", tall, wide)
						}
						for _, p := range on.Pieces {
							if p.Front && hidden(main, p.Box) > 0.12 {
								t.Errorf("at its word %q is over %.2f of the main piece", p.Name, hidden(main, p.Box))
							}
						}
					}
					moved := 0.0
					for _, b := range seen[1:] {
						for k := range b {
							moved = max(moved, math.Abs(b[k]-seen[0][k]))
						}
					}
					if moved < 40 {
						t.Errorf("the camera hardly moves: the main piece goes %.0f px", moved)
					}
					if w := warnings(t, s); len(w) > 0 {
						t.Error(w)
					}
				})
			}
		}
	}
}

// Two scenes in a row never have the same shot nor the same main piece, whatever their writer asks.
func TestNeverTheSameTwiceInARow(t *testing.T) {
	for look, names := range map[string][2]string{Miniature: {"candle", "house"}, Diagram: {"guitar", "key"}} {
		sg := song()
		sg.Scenes, sg.Duration = []Scene{{Start: 0, End: 2}, {Start: 2, End: 4}, {Start: 4, End: 6}}, 6
		code := fmt.Sprintf("look.shot({name:'close', main:'a'});\nlook.shape({id:'a', name:'%s'});\nlook.shape({id:'b', name:'%s'});", names[0], names[1])
		p, err := Page(look, sg, []string{code, code, code})
		if err != nil {
			t.Fatal(err)
		}
		s := session(t, p)
		frame(t, s, 1)
		got := read[[]struct{ Shot, Main string }](t, s, "window.__shots()")
		for i := 1; i < len(got); i++ {
			if got[i].Shot == got[i-1].Shot || got[i].Main == got[i-1].Main {
				t.Errorf("%s: scenes %d and %d: %v", look, i, i+1, got)
			}
		}
		if len(got) != 3 {
			t.Errorf("%s: %v", look, got)
		}
	}
}

// A whole song has dozens of scenes, each standing farther along the table of the miniature: the last one is on it too.
func TestAFarSceneIsOnTheTable(t *testing.T) {
	sg := song()
	sg.Scenes = nil
	for i := range 45 {
		sg.Scenes = append(sg.Scenes, Scene{Start: float64(i * 2), End: float64(i*2 + 2)})
	}
	sg.Duration = 90
	p, err := Page(Miniature, sg, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, p)
	img, err := png.Decode(bytes.NewReader(frame(t, s, 89)))
	if err != nil {
		t.Fatal(err)
	}
	// the planks have lines; what is past the end of the table is one flat colour
	lines := 0
	for y := 20; y < 590; y++ {
		a, _, _, _ := img.At(100, y).RGBA()
		b, _, _, _ := img.At(100, y+4).RGBA()
		if d := int(a>>8) - int(b>>8); d > 6 || d < -6 {
			lines++
		}
	}
	if lines < 10 {
		t.Errorf("there is no wood under scene 45: %d changes down the picture", lines)
	}
}

// Every piece of the miniature, every shape of the diagram and the thirty commonest drawings have a gesture of their own.
func TestEveryPieceIsAlive(t *testing.T) {
	common := strings.Fields(`heart moon sun star cloud cloud-rain flame campfire tree car train sailboat plane bike device-mobile candle bulb lamp umbrella flower key
		lock door bell music microphone radio droplet wind mail book home building road mountain ripple anchor feather eye balloon butterfly`)
	for look, ask := range map[string]string{Miniature: "Object.keys(Looks.life)", Diagram: "Looks.lively"} {
		s := open(t, look, "")
		frame(t, s, 0)
		alive := read[[]string](t, s, ask)
		all := slices.Clone(pieces[look])
		if drawnAsDiagram(look) {
			all = append(all, common...)
		}
		for _, n := range all {
			if !slices.Contains(alive, n) {
				t.Errorf("%s: %q does nothing on its own", look, n)
			}
		}
	}
}

func TestANameNobodyHas(t *testing.T) {
	for look := range Kits {
		s := open(t, look, "look.shape({name:'wolf', at:[0.3,0.5], in:0});\nlook.shape({name:'ocean', at:[0.5,0.5]});\nlook.shape({name:'zzzz', at:[0.7,0.5], in:0});")
		frame(t, s, 2)
		w := strings.Join(warnings(t, s), "\n")
		want := []string{`unknown shape "wolf": drawn as "dog"`, `there is no shape "zzzz"`}
		if look == Miniature {
			want = []string{`there is no piece "wolf"`, `unknown shape "ocean": drawn as "wave"`, `there is no piece "zzzz"`}
		}
		for _, want := range want {
			if !strings.Contains(w, want) {
				t.Errorf("%s: the warnings lack %q: %s", look, want, w)
			}
		}
	}
}

// A piece only the miniature has is drawn by the diagram with what the search gives.
func TestAPieceOfTheOtherLook(t *testing.T) {
	s := open(t, Diagram, "look.shape({name:'bicycle', at:[0.7,0.5], in:0});")
	frame(t, s, 2)
	w := strings.Join(warnings(t, s), "\n")
	if want := `unknown shape "bicycle": drawn as "bike"`; !strings.Contains(w, want) {
		t.Errorf("the warnings lack %q: %s", want, w)
	}
}

// Whatever the piece, alone as the main one it is seen large: between a quarter and four fifths of the frame tall, or as wide as half of it.
func TestEveryPieceCanBeTheMainOne(t *testing.T) {
	for look := range Kits {
		var scenes []Scene
		var code []string
		for i, n := range pieces[look] {
			scenes = append(scenes, Scene{Start: float64(i * 2), End: float64(i*2 + 2)})
			code = append(code, "look.shot({name:'"+[]string{"orbit", "close"}[len(code)%2]+"'});\nlook.shape({name:'"+n+"', role:'main'});")
		}
		sg := song()
		sg.Scenes, sg.Duration = scenes, float64(2*len(scenes))
		b, err := motion.Find("")
		if err != nil {
			t.Skip(err)
		}
		p, err := Page(look, sg, code)
		if err != nil {
			t.Fatal(err)
		}
		s, err := motion.Open(context.Background(), b.Path, p, motion.Limits{Frame: 2 * time.Minute})
		if err != nil {
			t.Fatal(err)
		}
		for i, n := range pieces[look] {
			frame(t, s, float64(i*2)+0.9) // the moment it is seen whole
			on := read[shown](t, s, "window.__pieces()")
			on.Pieces = slices.DeleteFunc(on.Pieces, func(p struct {
				Name, Role string
				Front      bool
				Box        [4]float64
			}) bool {
				return p.Role == "back"
			})
			if len(on.Pieces) != 1 {
				t.Errorf("%s: %q: %d pieces", look, n, len(on.Pieces))
				continue
			}
			box := on.Pieces[0].Box
			if tall, wide := (box[3]-box[1])/on.Height, (box[2]-box[0])/on.Width; tall > 0.8 || tall < 0.25 && wide < 0.5 {
				t.Errorf("%s: %q alone is %.2f of the height", look, n, tall)
			}
		}
		s.Close()
	}
}

// No table nor paper is empty: every piece is there when its scene begins, however late its word is, and a lone piece has behind it two or three of the
// scene before (the first scene, of the one after).
func TestNothingIsEmpty(t *testing.T) {
	for look := range Kits {
		sg := song()
		sg.Scenes, sg.Duration = []Scene{{Start: 0, End: 4}, {Start: 4, End: 8}, {Start: 8, End: 12}}, 12
		code := []string{
			"look.shot({name:'orbit'});look.shape({name:'bird', in:0});",
			"look.shot({name:'pair'});look.shape({name:'house', in:2});look.shape({name:'guitar', in:3});look.shape({name:'note', in:3.5});",
			"look.shot({name:'close'});look.shape({name:'clock', in:2.5});",
		}
		p, err := Page(look, sg, code)
		if err != nil {
			t.Fatal(err)
		}
		s := session(t, p)
		for _, c := range []struct {
			at        float64
			own, back []string
		}{
			{0.02, []string{"bird"}, []string{"guitar", "house", "note"}},
			{4.02, []string{"guitar", "house", "note"}, nil},
			{8.02, []string{"clock"}, []string{"guitar", "house", "note"}},
		} {
			frame(t, s, c.at)
			var own, back []string
			for _, piece := range read[shown](t, s, "window.__pieces()").Pieces {
				if piece.Role == "back" {
					back = append(back, piece.Name)
				} else {
					own = append(own, piece.Name)
				}
			}
			slices.Sort(own)
			slices.Sort(back)
			if !slices.Equal(own, c.own) || !slices.Equal(back, c.back) {
				t.Errorf("%s at %.2f s: pieces %v and behind %v, want %v and %v", look, c.at, own, back, c.own, c.back)
			}
		}
	}
}

// No line nor ray of the diagram crosses a large word: around it there is only paper and the colour of the word.
func TestNothingCrossesALargeWord(t *testing.T) {
	sg := song()
	sg.Scenes[0].Lines = []Line{{Words: []Word{{Text: "light", Start: 0.5, End: 1.5}}}}
	s := openSong(t, Diagram, sg, "look.shot({name:'close', word:'light'});look.shape({name:'house'});"+
		"look.line({from:[0,0.155], to:[1,0.155], in:0, draw:0.1, color:'ink'});look.rays({at:[0.5,0.155], count:24, to:0.2, color:'ink', in:0});"+
		"look.words(scene.lines[0], {accent:'light', big:{size:0.16}});")
	img, err := png.Decode(bytes.NewReader(frame(t, s, 1.5)))
	if err != nil {
		t.Fatal(err)
	}
	box := read[struct{ Boxes [][4]float64 }](t, s, "window.__bigs()").Boxes
	if len(box) != 1 {
		t.Fatalf("large words: %v", box)
	}
	dark := 0
	for y := int(box[0][1]); y < int(box[0][3]); y++ {
		for x := int(box[0][0]); x < int(box[0][2]); x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 < 120 && g>>8 < 120 && b>>8 < 140 {
				dark++
			}
		}
	}
	if dark > 0 {
		t.Errorf("%d pixels of ink inside the box of the large word %v", dark, box[0])
	}
}

// Tobacco and drugs are not drawn, whether they are looked for or named.
func TestNoTobacco(t *testing.T) {
	for _, word := range []string{"smoking", "cigarette", "tobacco", "cigar", "vape", "lighter", "cannabis", "weed", "drug", "pill", "syringe", "vaccine", "smoke"} {
		for _, n := range Search(Diagram, word, 50) {
			if slices.Contains(banned, n) {
				t.Errorf("%q finds %q", word, n)
			}
		}
	}
	used, _ := drawingsOf(Diagram, "look.shape({name:'smoking'});look.shape({name: 'cannabis'})")
	if len(used) > 0 {
		t.Errorf("drawn by name: %v", slices.Collect(maps.Keys(used)))
	}
}
