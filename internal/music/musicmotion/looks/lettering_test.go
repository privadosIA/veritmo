package looks

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/fonts"
)

// lineOf is a scene that sings a line, a word every 0.4 s from 0.2.
func lineOf(line string) PlanScene {
	return PlanScene{FilmScene: FilmScene{Start: 0, End: 6, Lines: []Line{{Words: wordsOf(line, 0.2)}}}, Set: "room", Light: "day",
		Objects: []string{Figure, "clock"}, Does: "wait", Shot: "close", Join: "window"}
}

func written(text string) *string { return &text }

// Another phrase of as many words is lit at the times of those it replaces; a longer one shares the time of the line; the song does not change.
func TestTheTextWrittenTakesTheTimeOfWhatIsSung(t *testing.T) {
	s := lineOf("una luz en la casa vieja")
	was := s.Text()
	s.Says = written("otra cosa que se lee aquí")
	read := s.Read()[0].Words
	for i, w := range read {
		if sw := s.Lines[0].Words[i]; w.Start != sw.Start || w.End != sw.End {
			t.Errorf("%q is read at %v-%v, what it replaces is sung at %v-%v", w.Text, w.Start, w.End, sw.Start, sw.End)
		}
	}
	if s.ReadText() != "otra cosa que se lee aquí" || s.Text() != was {
		t.Errorf("read %q, sung %q", s.ReadText(), s.Text())
	}
	s.Says = written("y ahora son muchas más palabras de las que se cantan en ella")
	read = s.Read()[0].Words
	sungWords := s.Lines[0].Words
	if len(read) != 13 || read[0].Start != sungWords[0].Start || math.Abs(read[12].End-sungWords[5].End) > 0.02 {
		t.Fatalf("they are read from %v to %v: %v", read[0].Start, read[len(read)-1].End, read)
	}
	for i, w := range read {
		if d := w.End - w.Start; d < wordAtLeast-0.011 {
			t.Errorf("%q is read for %v s", w.Text, d)
		}
		if i > 0 && w.Start < read[i-1].End-0.011 {
			t.Errorf("%q starts before %q ends", w.Text, read[i-1].Text)
		}
	}
	if long, short := read[2].End-read[2].Start, read[0].End-read[0].Start; long <= short { // "son" against "y"
		t.Errorf("a longer word is read for %v s, a shorter one for %v", long, short)
	}
}

// Words that would pass faster than one every 0.12 s are refused, saying how many fit.
func TestATextThatDoesNotFitSaysHowManyDo(t *testing.T) {
	s := lineOf("dos palabras")
	start, end := s.Lines[0].Words[0].Start, s.Lines[0].Words[1].End
	fits := int((end - start) / wordAtLeast)
	s.Says = written(strings.Repeat("y ", fits))
	if problem := s.TextProblem(); problem != "" {
		t.Errorf("%d words: %s", fits, problem)
	}
	s.Says = written(strings.Repeat("y ", fits+1))
	p := Plan{Look: Miniature, Scenes: []PlanScene{s}}
	problems := strings.Join(p.Check(), "; ")
	if want := "do not fit in the time of its line"; !strings.Contains(problems, want) || !strings.Contains(problems, " "+string(rune('0'+fits%10))+" fit") {
		t.Errorf("%d fit: %q", fits, problems)
	}
}

// The large word is one of what is read; a text of nothing shows nothing, and a chorus keeps its own.
func TestTheLargeWordIsOfWhatIsRead(t *testing.T) {
	s := lineOf("una luz en la casa")
	s.Word = "casa"
	p := Plan{Look: Miniature, Scenes: []PlanScene{s}}
	if problems := p.Check(); len(problems) > 0 {
		t.Fatal(problems)
	}
	p.Scenes[0].Says = written("una vela en la mesa")
	if problems := p.Check(); len(problems) != 1 || !strings.Contains(problems[0], "what is read") {
		t.Fatal(problems)
	}
	next := p.Scenes[0]
	next.Says = written("  una   vela en la mesa ")
	Tidy(&next, s)
	if next.Word != "" || *next.Says != "una vela en la mesa" {
		t.Errorf("tidied: word %q, text %q", next.Word, *next.Says)
	}
	p.Scenes[0].Says, p.Scenes[0].Word = written(""), ""
	if code := RuleCode(Miniature, p.Scenes[0]); p.Scenes[0].Read() != nil || strings.Contains(code, "look.words") {
		t.Errorf("nothing is read, yet: %s", code)
	}
	chorus := lineOf("una luz en la casa")
	chorus.Repeats = 0
	if chorus.ReadText() != "una luz en la casa" {
		t.Errorf("the chorus reads %q", chorus.ReadText())
	}
}

// The page is told what is read, whether there is letter and how it looks; a film with nothing chosen is told what it was.
func TestThePageIsToldTheLetter(t *testing.T) {
	s := lineOf("una luz en la casa")
	p := Plan{Look: Miniature, Scenes: []PlanScene{s}}
	plain, _ := json.Marshal(SongOf(p, 6, 100, nil))
	if strings.Contains(string(plain), `"type"`) || strings.Contains(string(plain), "no_letter") {
		t.Errorf("a film with nothing chosen: %s", plain)
	}
	p.Lettering = &Lettering{Size: "normal", Place: "below", Enter: "word", Big: "over"}
	if same, _ := json.Marshal(SongOf(p, 6, 100, nil)); !bytes.Equal(same, plain) {
		t.Errorf("the look's own said aloud changes the page: %s", same)
	}
	p.Scenes[0].Says = written("otra cosa dicha así")
	p.Lettering = &Lettering{Font: "fraunces", Size: "large", Color: "sage", Place: "over"}
	p.Scenes[0].Lettering = &Lettering{Color: "mustard", Big: "behind"}
	got := SongOf(p, 6, 100, nil).Scenes[0]
	want := Style{Pack: "fraunces", Weight: 700, Size: "large", Color: "#e0a53a", Place: "over", Big: "behind"}
	if got.Type == nil || *got.Type != want {
		t.Errorf("the letter of the scene: %+v", got.Type)
	}
	if got.Lines[0].Words[0].Text != "otra" {
		t.Errorf("read: %v", got.Lines)
	}
	off := false
	p.Letter = &off
	if got := SongOf(p, 6, 100, nil); !got.NoLetter || got.Scenes[0].Type != nil || p.Scenes[0].Says == nil {
		t.Errorf("without letter: %v %+v", got.NoLetter, got.Scenes[0].Type)
	}
}

// A film drawn bare, for a copy that writes the letter itself, is framed as with its letter and has no line on it; its large word is there when it
// is asked for, as in the film.
func TestABareFilmKeepsTheFraming(t *testing.T) {
	for look := range Kits {
		on := func(letter, bare, word bool) []byte {
			p := Plan{Look: look, Bare: bare, BareWord: word, Letter: &letter, Scenes: []PlanScene{{Set: "room", Light: "day"}}}
			p.Scenes[0].FilmScene = FilmScene{Start: 0, End: 4, Lines: []Line{{Words: wordsOf("una luz en la casa", 0.2)}}}
			song := SongOf(p, 4, 100, nil)
			codes := []string{"look.shot({name:'orbit'});look.shape({name:'figure',does:'wait'});look.words(scene.lines[0], {accent:'casa', big:{size:0.16}});"}
			pg, err := Page(look, song, codes)
			if err != nil {
				t.Fatal(err)
			}
			s := session(t, pg)
			defer s.Close()
			return frame(t, s, 3)
		}
		lettered, bare, worded, without := on(true, false, false), on(true, true, false), on(true, true, true), on(false, false, false)
		if pixelsApart(lettered, bare) == 0 {
			t.Errorf("%s: a bare film still has its letter", look)
		}
		if word, line := pixelsApart(bare, worded), pixelsApart(worded, lettered); word < 2000 || line >= pixelsApart(bare, lettered) {
			t.Errorf("%s: the large word is %d pixels; with it the film is %d from the lettered one", look, word, line)
		}
		// only the toys keep a band under the picture: without letter they are framed otherwise
		if written, framed := pixelsApart(bare, lettered), pixelsApart(bare, without); look == Miniature && framed <= written {
			t.Errorf("%s: a bare film is %d pixels from the lettered one and %d from the one with no letter", look, written, framed)
		}
		if keep := os.Getenv("KEEP_BARE"); keep != "" {
			for name, b := range map[string][]byte{"lettered": lettered, "bare": bare, "worded": worded, "without": without} {
				_ = os.WriteFile(filepath.Join(keep, look+"-"+name+".png"), b, 0o644)
			}
		}
	}
}

// Caveat, whose letters are small for their size, is drawn larger, also where the kit measures what it writes: its line takes what the others do.
func TestCaveatIsDrawnAsLargeAsTheOtherFaces(t *testing.T) {
	width := func(face string) float64 {
		p := Plan{Look: Diagram, Lettering: &Lettering{Font: face}, Scenes: []PlanScene{{Set: "room", Light: "day"}}}
		p.Scenes[0].FilmScene = FilmScene{Start: 0, End: 4, Lines: []Line{{Words: wordsOf("the streets are wet", 0.1)}}}
		song := SongOf(p, 4, 100, nil)
		pg, err := Page(Diagram, song, []string{"look.shot({name:'orbit'});look.words(scene.lines[0], {});"})
		if err != nil {
			t.Fatal(err)
		}
		s := session(t, pg)
		defer s.Close()
		frame(t, s, 3)
		return read[float64](t, s, "(function(){var c = document.createElement('canvas').getContext('2d'); c.font = '400 100px L-"+face+"'; return c.measureText('the streets are wet with echoes of the rain').width / 100;})()")
	}
	if caveat, grotesk := width("caveat"), width("space-grotesk"); caveat < 0.9*grotesk || caveat > 1.1*grotesk {
		t.Errorf("a line of caveat takes %.1f letters' height and of space grotesk %.1f", caveat, grotesk)
	}
}

// The large word stays inside the picture in every face offered, also one whose letters stand taller than the rest.
func TestTheLargeWordStaysInThePictureInEveryFace(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			for _, face := range faces {
				var boxes [][4]float64
				on := func(big string) []byte {
					p := Plan{Look: look, Lettering: &Lettering{Font: face}, Scenes: []PlanScene{{Set: "room", Light: "day"}}}
					p.Scenes[0].FilmScene = FilmScene{Start: 0, End: 4, Lines: []Line{{Words: wordsOf("la señal de él", 0.1)}}}
					song := SongOf(p, 4, 100, nil)
					song.Vertical = f.tall
					codes := []string{"look.shot({name:'orbit'});look.shape({name:'figure',does:'wait'});look.words(scene.lines[0], {accent:'señal'" + big + "});"}
					pg, err := Page(look, song, codes)
					if err != nil {
						t.Fatal(err)
					}
					s := session(t, pg)
					defer s.Close()
					picture := frame(t, s, 3)
					if big != "" {
						boxes = read[struct{ Boxes [][4]float64 }](t, s, "window.__bigs()").Boxes
					}
					return picture
				}
				with, without := on(", big:{size:0.16}"), on("")
				if pixelsApart(with, without) < 1000 {
					t.Errorf("%s, %s: no large word to look at", look, face)
				}
				// in a vertical film the set is framed again to make room for the word, so it is its box that is measured
				if f.tall {
					if len(boxes) != 1 || boxes[0][0] < 0 || boxes[0][1] <= 0 || boxes[0][2] > f.wide || boxes[0][3] > f.high {
						t.Errorf("%s, %s: the large word of a vertical film leaves the picture: %v", look, face, boxes)
					}
				} else if n := pixelsApartIn(with, without, 0, 3); n > 0 {
					t.Errorf("%s, %s: the large word reaches the top edge (%d pixels)", look, face, n)
				}
			}
		}
	}
}

// pixelsApartIn is pixelsApart over the rows from and until only.
func pixelsApartIn(a, b []byte, from, until int) int {
	x, errA := png.Decode(bytes.NewReader(a))
	y, errB := png.Decode(bytes.NewReader(b))
	if errA != nil || errB != nil || x.Bounds() != y.Bounds() {
		return 1 << 30
	}
	n := 0
	for py := from; py < until; py++ {
		for px := x.Bounds().Min.X; px < x.Bounds().Max.X; px++ {
			r1, g1, b1, _ := x.At(px, py).RGBA()
			r2, g2, b2, _ := y.At(px, py).RGBA()
			for _, d := range [3]int{int(r1>>8) - int(r2>>8), int(g1>>8) - int(g2>>8), int(b1>>8) - int(b2>>8)} {
				if d > 24 || d < -24 {
					n++
					break
				}
			}
		}
	}
	return n
}

// What the look does not list is refused, and a colour that is not read in the light of a scene.
func TestALetterThatCannotBeDrawnIsRefused(t *testing.T) {
	for _, c := range []struct {
		look, light, set, want string
		film, scene            *Lettering
	}{
		{Miniature, "day", "room", "no typeface", &Lettering{Font: "comic"}, nil},
		{Miniature, "day", "room", "no weight", &Lettering{Font: "bebas-neue", Weight: 700}, nil},
		{Miniature, "day", "room", "no size", nil, &Lettering{Size: "huge"}},
		{Miniature, "day", "room", "by hand", &Lettering{Enter: "drawn"}, nil},
		{Miniature, "day", "room", "not read", &Lettering{Color: "indigo"}, nil},
		{Diagram, "day", "room", "not read", nil, &Lettering{Accent: "glow"}},
		{Diagram, "night", "room", "", &Lettering{Color: "glow"}, nil},
		{Miniature, "day", "beach", "", &Lettering{Place: "over"}, nil},
	} {
		s := lineOf("una luz en la casa")
		s.Set, s.Light, s.Lettering = c.set, c.light, c.scene
		got := strings.Join(Plan{Look: c.look, Scenes: []PlanScene{s}, Lettering: c.film}.Check(), "; ")
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s %+v %+v: %q, want %q", c.look, c.film, c.scene, got, c.want)
		}
	}
}

// Every colour that is offered is read where it is offered, and the colours are the kits' own.
func TestTheColoursOfferedAreReadAndAreTheKits(t *testing.T) {
	for look := range Kits {
		for _, ink := range LettersOf(look).Colors {
			for light, hex := range ink.Lights {
				ground := miniatureGround
				switch look {
				case Diagram:
					ground = diagramInks[light]["paper"]
				case Comic:
					ground = comicBox
				}
				if got := contrast(hex, ground); got < readable {
					t.Errorf("%s: %s in %s has a contrast of %.1f", look, ink.Name, light, got)
				}
			}
		}
		if own := LettersOf(look).Own; (Plan{Look: look, Lettering: &own}).Check() != nil {
			t.Errorf("%s: its own letter is refused: %v", look, Plan{Look: look, Lettering: &own}.Check())
		}
	}
	for name, hex := range miniatureInks {
		if !regexp.MustCompile(name + `: 0x` + strings.TrimPrefix(hex, "#") + `\b`).MatchString(miniatureKit) {
			t.Errorf("the miniature has no %s %s", name, hex)
		}
	}
	for name, hex := range comicInks {
		if !strings.Contains(comicSkin, name+": '"+hex+"'") {
			t.Errorf("the comic has no %s %s", name, hex)
		}
	}
	for light, hex := range comicAccents {
		if line := regexp.MustCompile(light + `: \{[^}]*\}`).FindString(comicSkin); !strings.Contains(line, "accent: '"+hex+"'") {
			t.Errorf("the comic's %s has no accent %s: %s", light, hex, line)
		}
	}
	sets, _ := os.ReadFile("diagram_sets.js")
	for light, palette := range diagramInks {
		line := regexp.MustCompile(light + `: \{[^}]*\}`).FindString(string(sets))
		for name, hex := range palette {
			if !strings.Contains(line, name+": '"+hex+"'") {
				t.Errorf("the diagram's %s has no %s %s: %s", light, name, hex, line)
			}
		}
	}
}

// pageOfScene is the song of the only scene of a plan.
func pageOfScene(t *testing.T, p Plan) *Song {
	t.Helper()
	song := SongOf(p, p.Scenes[0].End, 100, nil)
	return &song
}

func drawn(t *testing.T, p Plan, at float64, tall ...bool) (picture []byte, words int, letters [][4]float64, figure [][2]float64, warned []string) {
	t.Helper()
	song := *pageOfScene(t, p)
	song.Vertical = len(tall) > 0 && tall[0]
	codes := []string{RuleCode(p.Look, p.Scenes[0])}
	history, err := History(t.Context(), browserPath(t), p.Look, song, codes)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := ScenePage(p.Look, song, codes, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, pg)
	defer s.Close()
	picture = frame(t, s, at)
	words = len(read[[]struct{}](t, s, "window.__words()"))
	letters = read[[][4]float64](t, s, "window.__letters()")
	figure = read[[][2]float64](t, s, "window.__figure()")
	warned = append(warnings(t, s), s.Problems()...)
	return picture, words, letters, figure, warned
}

// Without letter no word is drawn: whatever the line says the picture is the same, and no word is there to be read.
func TestWithoutLetterNoWordIsDrawn(t *testing.T) {
	off := false
	for look := range Kits {
		s := lineOf("una luz en la casa")
		s.Word = "casa"
		one := Plan{Look: look, Letter: &off, Scenes: []PlanScene{s}}
		other := Plan{Look: look, Letter: &off, Scenes: []PlanScene{s}}
		other.Scenes[0].Says, other.Scenes[0].Word = written("wwww mmmm wwww mmmm casa"), "casa"
		a, words, letters, _, warned := drawn(t, one, 4)
		b, _, _, _, _ := drawn(t, other, 4)
		if !bytes.Equal(a, b) || words != 0 || len(letters) != 0 || len(warned) != 0 {
			t.Errorf("%s: same picture %v, %d words, %d letters, %v", look, bytes.Equal(a, b), words, len(letters), warned)
		}
		one.Letter, other.Letter = nil, nil
		a, _, _, _, _ = drawn(t, one, 4)
		b, _, _, _, _ = drawn(t, other, 4)
		if bytes.Equal(a, b) {
			t.Errorf("%s: with letter two texts give the same picture", look)
		}
		if look == Miniature { // the picture has the whole frame: nothing of the band under it
			with, without := foot(t, a), foot(t, drawnPicture(t, p4(one, false), 4))
			if with != bandColour || without == bandColour {
				t.Errorf("the foot of the frame is %v with letter and %v without", with, without)
			}
		}
	}
}

var bandColour = [3]uint8{0x24, 0x18, 0x20}

func p4(p Plan, letter bool) Plan {
	p.Letter = &letter
	return p
}

func drawnPicture(t *testing.T, p Plan, at float64) []byte {
	picture, _, _, _, _ := drawn(t, p, at)
	return picture
}

// foot is the colour of a pixel at the bottom left of a frame.
func foot(t *testing.T, raw []byte) [3]uint8 {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(8, img.Bounds().Dy()-8).RGBA()
	return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

// The longest lines of the two songs of the trials.
var longest = []string{"Con la guitarra en mis manos, siento el mundo sonreír,", "i’m dancing with the past, not fighting the fight"}

// In every typeface and weight, large or not, below or above, the longest lines stay in the frame, no word over another, clear of the figure.
func TestEveryTypefaceFitsTheLongestLines(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			n := 0
			for _, face := range faces {
				for _, weight := range fonts.Packed[face].Weights {
					line, place := longest[n%2], []string{PlaceBelow, PlaceAbove, PlaceOver}[n/2%3]
					n++
					s := lineOf(line)
					s.Lines[0].Words = wordsOf(line, 0.2)
					s.End = s.Lines[0].Words[len(s.Lines[0].Words)-1].End + 1
					s.Lettering = &Lettering{Font: face, Weight: weight, Size: "large", Place: place}
					_, _, letters, figure, warned := drawn(t, Plan{Look: look, Scenes: []PlanScene{s}}, s.End-0.5, f.tall)
					what := []any{f.name, look, face, weight, place}
					if len(letters) != len(s.Lines[0].Words) || len(warned) > 0 {
						t.Errorf("%v: %d words of %d read, %v", what, len(letters), len(s.Lines[0].Words), warned)
					}
					for i, b := range letters {
						if b[0] < 0 || b[1] < 0 || b[2] > f.wide || b[3] > f.high {
							t.Errorf("%v: word %d is out of the frame: %v", what, i, b)
						}
						for j, o := range letters[:i] {
							if b[0] < o[2]-2 && b[2] > o[0]+2 && b[1] < o[3]-b[3]/200 && (b[1]+b[3])/2 > o[1] && (b[1]+b[3])/2 < o[3] {
								t.Errorf("%v: words %d and %d are over one another: %v %v", what, j, i, o, b)
							}
						}
						if drawnAsDiagram(look) && slices.ContainsFunc(figure, func(p [2]float64) bool { return p[0] > b[0] && p[0] < b[2] && p[1] > b[1] && p[1] < b[3] }) {
							t.Errorf("%v: word %d is over the figure: %v", what, i, b)
						}
					}
				}
			}
		}
	}
}

// "In the scene", a place there was for a day, is read as over the drawing.
func TestTheLineThatWasInTheSceneGoesOverTheDrawing(t *testing.T) {
	var p Plan
	if err := json.Unmarshal([]byte(`{"look":"miniature","lettering":{"place":"scene"},"scenes":[{"lettering":{"place":"scene"}}]}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.Lettering.Place != PlaceOver || p.Scenes[0].Lettering.Place != PlaceOver {
		t.Errorf("read as %q and %q", p.Lettering.Place, p.Scenes[0].Lettering.Place)
	}
}

// Over the drawing, the picture takes the whole frame without moving anything of it, and in the eight sets the line is read at the foot of the
// frame, clear of the figure and of its feet.
func TestTheLineOverTheDrawingInEverySet(t *testing.T) {
	for _, f := range formats {
		// the foot of the frame where the line is read: in a vertical film it is over the strip of the apps
		from, until := 0.8*f.high, f.high
		if f.tall {
			from, until = 0.6*f.high, 0.8*f.high
		}
		for look := range Kits {
			for i, set := range Sets {
				s := lineOf("y el tiempo se para")
				s.Set, s.Light = set, Lights[i%len(Lights)]
				below := Plan{Look: look, Scenes: []PlanScene{s}}
				over := Plan{Look: look, Scenes: []PlanScene{s}, Lettering: &Lettering{Place: PlaceOver}}
				_, _, _, was, _ := drawn(t, below, 4, f.tall)
				picture, words, letters, figure, warned := drawn(t, over, 4, f.tall)
				if words != 5 || len(letters) != 5 || len(warned) > 0 {
					t.Errorf("%s %s: %d words, %d on the picture, %v", look, set, words, len(letters), warned)
					continue
				}
				if !slices.EqualFunc(was, figure, func(a, b [2]float64) bool { return math.Abs(a[0]-b[0])+math.Abs(a[1]-b[1]) < 0.5 }) {
					t.Errorf("%s %s: the figure moved: %v, over the drawing %v", look, set, was, figure)
				}
				for _, b := range letters {
					if b[0] < 0 || b[2] > f.wide || b[1] < from || b[3] > until {
						t.Errorf("%s %s %s: not at the foot of the frame: %v", f.name, look, set, b)
					}
					if slices.ContainsFunc(figure, func(q [2]float64) bool {
						return q[0] > b[0]-6 && q[0] < b[2]+6 && q[1] > b[1]-6 && q[1] < b[3]+6
					}) {
						t.Errorf("%s %s: the line covers the figure: %v of %v", look, set, b, figure)
					}
				}
				if look == Miniature && foot(t, picture) == bandColour {
					t.Errorf("%s: there is a band under a line that goes over the drawing", set)
				}
			}
		}
	}
}

// Through the window that opens on a scene of another light, the paper under the line of the scene that leaves does not show over it.
func TestNoPaperShowsThroughTheWindowOfAnotherLight(t *testing.T) {
	first, second := lineOf("una luz en la casa"), lineOf("y el tiempo se para")
	first.Set, first.Light, second.Set, second.Light = "room", "day", "street", "night"
	second.Start, second.End = first.End, first.End+6
	second.Lines[0].Words = wordsOf("y el tiempo se para", first.End+0.5)
	p := Plan{Look: Diagram, Scenes: []PlanScene{first, second}}
	song := SongOf(p, second.End, 100, nil)
	codes := []string{RuleCode(p.Look, p.Scenes[0]), RuleCode(p.Look, p.Scenes[1])}
	history, err := History(t.Context(), browserPath(t), p.Look, song, codes)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := ScenePage(p.Look, song, codes, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, pg)
	defer s.Close()
	img, err := png.Decode(bytes.NewReader(frame(t, s, first.End-0.15)))
	if err != nil {
		t.Fatal(err)
	}
	// along the foot of the window, where the paper of the day would be
	light := 0
	for x := 240; x <= 1040; x += 40 {
		r, g, b, _ := img.At(x, 660).RGBA()
		if (r+g+b)/3>>8 > 160 {
			light++
		}
	}
	if light > 4 {
		t.Errorf("%d of 21 points at the foot of the window of the night are light", light)
	}
}

// A large word behind the figure is moved aside when the figure would hide one of its letters: its head is never in the middle of the word.
func TestTheFigureHidesNoLetterOfTheWordBehindIt(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			for _, set := range Sets {
				s := lineOf("y el tiempo se para")
				s.Set, s.Word, s.Shot = set, "tiempo", "close"
				p := Plan{Look: look, Scenes: []PlanScene{s}, Lettering: &Lettering{Big: "behind"}}
				song := SongOf(p, s.End, 100, nil)
				song.Vertical = f.tall
				codes := []string{RuleCode(p.Look, p.Scenes[0])}
				history, err := History(t.Context(), browserPath(t), p.Look, song, codes)
				if err != nil {
					t.Fatal(err)
				}
				pg, err := ScenePage(p.Look, song, codes, 0, history)
				if err != nil {
					t.Fatal(err)
				}
				session := session(t, pg)
				frame(t, session, 4)
				words := read[struct{ Boxes [][4]float64 }](t, session, "window.__bigs()").Boxes
				figure := read[[][2]float64](t, session, "window.__figure()")
				session.Close()
				if len(words) != 1 || len(figure) == 0 {
					t.Errorf("%s %s: %d large words, figure %v", look, set, len(words), figure)
					continue
				}
				b, head := words[0], figure[0]
				wide, tall := b[2]-b[0], b[3]-b[1]
				if head[0] > b[0]+0.08*wide && head[0] < b[2]-0.08*wide && head[1] > b[1]+0.3*tall && head[1] < b[1]+0.7*tall {
					t.Errorf("%s %s: the head %v is in the middle of the word %v", look, set, head, b)
				}
			}
		}
	}
}

// The detail of each look says that a vertical film has no large word in front of the figure.
func TestTheDetailSaysWhatAVerticalFilmHasNot(t *testing.T) {
	for look := range Kits {
		var not []string
		for _, c := range LettersOf(look).Bigs {
			if c.NotInVertical {
				not = append(not, c.Name)
			}
		}
		if strings.Join(not, ",") != "over" {
			t.Errorf("%s: not in vertical: %v", look, not)
		}
	}
}
