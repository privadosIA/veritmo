package looks

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The frame is told by the page (add-vertical-films D1): a size left written in a kit would draw a vertical film as a wide one.
func TestNoFrameIsWrittenInTheKits(t *testing.T) {
	scripts, err := filepath.Glob("*.js")
	if err != nil || len(scripts) == 0 {
		t.Fatal(scripts, err)
	}
	written := regexp.MustCompile(`\b(1280|720)\b`)
	for _, name := range scripts {
		if name == "three.min.js" {
			continue
		}
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if found := written.Find(text); found != nil {
			t.Errorf("%s has %s written in it: the frame is Looks.frame", name, found)
		}
	}
}

// A line of eleven words is read whole in a vertical film, in two or three rows, outside what the apps cover (add-vertical-films D3).
func TestAVerticalLineKeepsClearOfTheApps(t *testing.T) {
	browser := browserPath(t)
	for _, look := range []string{Diagram, Comic, Miniature} {
		for _, place := range []string{"", PlaceAbove} {
			plan, song := sheetFilm(t, look, []sheetScene{{set: "street", light: "day", shot: "orbit", does: "wait", place: place,
				text: "y vuelvo a casa despacio bajo la misma luna de anoche", objects: []string{Figure, "heart"}}})
			codes := []string{RuleCode(look, plan.Scenes[0])}
			history, err := History(context.Background(), browser, look, song, codes)
			if err != nil {
				t.Fatal(look, err)
			}
			p, err := ScenePage(look, song, codes, 0, history)
			if err != nil {
				t.Fatal(look, err)
			}
			if p.Width != Height || p.Height != Width {
				t.Fatalf("%s: the page is %dx%d", look, p.Width, p.Height)
			}
			s := session(t, p)
			frame(t, s, sheetSeconds-1.2)
			words := read[[][4]float64](t, s, "window.__letters()")
			if len(words) != 11 {
				t.Fatalf("%s: %d words of 11 are read", look, len(words))
			}
			rows := map[int]bool{}
			w, h := float64(p.Width), float64(p.Height)
			for _, b := range words {
				rows[int(math.Round((b[1]+b[3])/2/20))] = true
				if b[0] < .12*w-1 || b[2] > .88*w+1 || b[1] < .15*h-1 || b[3] > .8*h+1 {
					t.Errorf("%s %q: a word at %.0f,%.0f-%.0f,%.0f is where the apps cover it", look, place, b[0], b[1], b[2], b[3])
				}
				if above := (b[1]+b[3])/2 < h/2; above != (place == PlaceAbove) {
					t.Errorf("%s %q: a word at %.0f of %.0f", look, place, b[1], h)
				}
			}
			for _, b := range words {
				if place != PlaceAbove && b[1] < .625*h {
					t.Errorf("%s: a word at %.0f%% down: its box would cover the feet of the figure", look, 100*b[1]/h)
					break
				}
			}
			if len(rows) < 2 || len(rows) > 3 {
				t.Errorf("%s %q: %d rows", look, place, len(rows))
			}
			s.Close()
		}
	}
}

// A vertical figure is whole and over the line from the first moment of its scene: after a scene of things, which is looked at higher, and
// leaning on a post at the back of the street.
func TestAVerticalFigureStaysClearOfTheEdgesAndTheLine(t *testing.T) {
	browser := browserPath(t)
	for _, look := range []string{Comic, Miniature} {
		plan, song := sheetFilm(t, look, []sheetScene{
			{set: "room", light: "night", shot: "close", text: "la luna en la ventana", objects: []string{"window", "moon"}},
			{set: "street", light: "rain", shot: "low", does: "lean", text: "y vuelvo a casa despacio bajo la misma luna de anoche", objects: []string{Figure, "balloon"}},
		})
		plan.Scenes[1].Set, song.Scenes[1].Set = "street", "street"
		codes := []string{RuleCode(look, plan.Scenes[0]), RuleCode(look, plan.Scenes[1])}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil {
			t.Fatal(look, err)
		}
		p, err := ScenePage(look, song, codes, 1, history)
		if err != nil {
			t.Fatal(look, err)
		}
		s := session(t, p)
		for _, at := range []float64{0.1, 0.8, 2, sheetSeconds - 0.3} {
			frame(t, s, at)
			w, h := float64(p.Width), float64(p.Height)
			for _, q := range read[[][2]float64](t, s, "window.__figure()") {
				if q[0] < 0 || q[0] > w || q[1] < 0.08*h || q[1] > 0.63*h {
					t.Errorf("%s at %.1f s: the figure reaches %.0f%% across, %.0f%% down", look, at, 100*q[0]/w, 100*q[1]/h)
					break
				}
			}
		}
		s.Close()
	}
}

// The box of a line of the comic has its width and its place from the first word and shows only the rows that have begun: it grows down a row at
// a time, and no word moves (add-vertical-films).
func TestAVerticalLineBoxGrowsDownByRows(t *testing.T) {
	browser := browserPath(t)
	plan, song := sheetFilm(t, Comic, []sheetScene{{set: "street", light: "day", shot: "orbit", does: "wait",
		text: "y vuelvo a casa despacio bajo la misma luna de anoche", objects: []string{Figure, "heart"}}})
	codes := []string{RuleCode(Comic, plan.Scenes[0])}
	history, err := History(context.Background(), browser, Comic, song, codes)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ScenePage(Comic, song, codes, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	s := session(t, p)
	defer s.Close()
	const caption = `(function(){var r=[].slice.call(document.querySelectorAll('rect[stroke-width="5"]')).filter(function(q){return q.style.display!=='none'})[0];return r?[+r.getAttribute('x'),+r.getAttribute('y'),+r.getAttribute('width'),+r.getAttribute('height')]:[]})()`
	words := plan.Scenes[0].Lines[0].Words
	frame(t, s, sheetSeconds-1.2)
	whole := read[[]float64](t, s, caption)
	rows := read[[][4]float64](t, s, "window.__letters()")
	if len(whole) != 4 || len(rows) != len(words) {
		t.Fatalf("no box or not every word: %v, %d words", whole, len(rows))
	}
	heights := map[int]bool{}
	for n, word := range words {
		frame(t, s, word.Start+0.3)
		box := read[[]float64](t, s, caption)
		if len(box) != 4 {
			t.Fatalf("no box with %q", word.Text)
		}
		if math.Abs(box[0]-whole[0]) > 1 || math.Abs(box[1]-whole[1]) > 1 || math.Abs(box[2]-whole[2]) > 1 {
			t.Errorf("with %q the box is at %v, and with all the words at %v", word.Text, box, whole)
		}
		foot := box[1] + box[3]
		for i, w := range rows {
			middle := (w[1] + w[3]) / 2
			switch begun := w[1] < rows[n][1]+1; {
			case begun && foot < w[3]-1:
				t.Errorf("with %q the box ends at %.0f, over the row of %q (%v)", word.Text, foot, words[i].Text, w)
			case !begun && foot > middle:
				t.Errorf("with %q the box ends at %.0f, past the row of %q, not yet begun (%v)", word.Text, foot, words[i].Text, w)
			}
		}
		heights[int(math.Round(box[3]))] = true
	}
	if len(heights) < 2 {
		t.Errorf("the box never grows: %v", heights)
	}
}

// No word of a line moves when the next one comes, in any look (add-vertical-films).
func TestAVerticalLineMovesNoWordWhenTheNextComes(t *testing.T) {
	browser := browserPath(t)
	for _, look := range []string{Comic, Diagram, Miniature} {
		plan, song := sheetFilm(t, look, []sheetScene{{set: "street", light: "day", shot: "orbit", does: "wait",
			text: "y vuelvo a casa despacio bajo la misma luna de anoche", objects: []string{Figure, "heart"}}})
		codes := []string{RuleCode(look, plan.Scenes[0])}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil {
			t.Fatal(look, err)
		}
		p, err := ScenePage(look, song, codes, 0, history)
		if err != nil {
			t.Fatal(look, err)
		}
		s := session(t, p)
		words := plan.Scenes[0].Lines[0].Words
		var seen [][][4]float64
		for _, w := range words[1:] {
			frame(t, s, w.Start+0.05)
			seen = append(seen, read[[][4]float64](t, s, "window.__letters()"))
		}
		frame(t, s, sheetSeconds-1.2)
		last := read[[][4]float64](t, s, "window.__letters()")
		s.Close()
		if len(last) != len(words) {
			t.Fatalf("%s: %d words of %d are read", look, len(last), len(words))
		}
		for n, now := range seen {
			for i := 0; i < n && i < len(now); i++ { // the words before the one that comes
				if math.Abs(now[i][0]-last[i][0]) > 3 || math.Abs(now[i][1]-last[i][1]) > 3 {
					t.Errorf("%s: word %d is at %.0f,%.0f when word %d comes and at %.0f,%.0f in the end", look, i+1, now[i][0], now[i][1], n+2, last[i][0], last[i][1])
				}
			}
		}
	}
}

// No line and no large word of a vertical film enters what the apps lay over it, at any word of it, in the three looks (add-vertical-films 2.2).
func TestAVerticalFilmKeepsItsLetterOutOfTheStrips(t *testing.T) {
	browser := browserPath(t)
	scenes := []sheetScene{
		{set: "street", light: "day", shot: "travelling", does: "walk", text: "vuelvo a casa", objects: []string{Figure, "car"}},
		{set: "room", light: "night", shot: "close", does: "wait", word: "luna", text: "y miro la luna desde mi ventana", objects: []string{Figure, "moon", "clock"}},
		{set: "beach", light: "dawn", shot: "orbit", does: "wave", word: "mar", text: "te espero junto al mar", objects: []string{Figure, "boat"}},
		{set: "stage", light: "night", shot: "close", does: "sing", place: PlaceAbove, text: "canto todo lo que no supe decirte cuando todavía estabas conmigo", objects: []string{Figure, "microphone"}},
		{set: "street", light: "rain", shot: "close", word: "autobús", text: "se va el último autobús", objects: []string{Figure, "bus"}},
		{set: "field", light: "day", shot: "overhead", text: "extraordinariamente incomprensible", objects: []string{"tree"}},
		{set: "snow", light: "night", shot: "orbit", does: "hug", word: "corazón", text: "y se me hiela el corazón", objects: []string{Figure, Figure}},
		{set: "table", light: "day", shot: "travelling", text: "una carta que nunca mandé a nadie", objects: []string{"letter", "cup"}},
	}
	const w, h = float64(Height), float64(Width)
	for _, look := range []string{Comic, Diagram, Miniature} {
		plan, song := sheetFilm(t, look, scenes)
		codes := make([]string, len(plan.Scenes))
		for i := range plan.Scenes {
			codes[i] = RuleCode(look, plan.Scenes[i])
		}
		history, err := History(context.Background(), browser, look, song, codes)
		if err != nil {
			t.Fatal(look, err)
		}
		lines, bigs := 0, 0
		for i, scene := range plan.Scenes {
			p, err := ScenePage(look, song, codes, i, history)
			if err != nil {
				t.Fatal(look, err)
			}
			s := session(t, p)
			seen := map[string]bool{}
			for _, word := range scene.Lines[0].Words {
				frame(t, s, math.Min(word.Start-scene.Start+0.4, sheetSeconds-0.2))
				got := read[struct {
					Letters [][4]float64
					Bigs    struct{ Boxes [][4]float64 }
				}](t, s, "({Letters: window.__letters(), Bigs: window.__bigs()})")
				lines, bigs = lines+len(got.Letters), bigs+len(got.Bigs.Boxes)
				for what, boxes := range map[string][][4]float64{"line": got.Letters, "large word": got.Bigs.Boxes} {
					for _, b := range boxes {
						if !seen[what] && (b[0] < .12*w-2 || b[2] > .88*w+2 || b[1] < .15*h-2 || b[3] > .8*h+2) {
							seen[what] = true
							t.Errorf("%s scene %d %s: at %.0f,%.0f-%.0f,%.0f, in what the apps cover (at %q)", look, i+1, what, b[0], b[1], b[2], b[3], word.Text)
						}
					}
				}
			}
			s.Close()
		}
		if lines == 0 || bigs == 0 {
			t.Errorf("%s: %d words of lines and %d large words were seen: nothing is measured", look, lines, bigs)
		}
	}
}

// In a vertical film the large word goes behind the figure also when the plan says in front of it, and no letter of it is hidden more than a wide
// film allows; the plan is not changed, and the wide film of the same plan has it in front. It uses the free width over the head: a long word at
// least 70 % of it, a short one as much as it is tall, with the head showing before it and the figure not under 36 % of the frame.
func TestAVerticalLargeWordGoesBehind(t *testing.T) {
	const allowed = 0.12 // HIDDEN in runtime.js
	const w, h = float64(Height), float64(Width)
	const free = (0.88 - 0.12) * w
	for look := range Kits {
		for _, word := range []string{"mar", "autobús"} {
			for _, set := range Sets {
				s := lineOf("se va el último " + word)
				s.Set, s.Word, s.Does = set, word, "wave"
				p := Plan{Look: look, Scenes: []PlanScene{s}, Lettering: &Lettering{Big: "over"}}
				for _, f := range formats {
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
					hidden := read[[]float64](t, session, "window.__hidden || []")
					boxes := read[struct{ Boxes [][4]float64 }](t, session, "window.__bigs()").Boxes
					figure := read[[][2]float64](t, session, "window.__figure()")
					session.Close()
					what := look + " " + set + " " + word
					switch {
					case !f.tall && len(hidden) != 0:
						t.Errorf("%s: the wide film puts it behind: %v", what, hidden)
					case f.tall && (len(boxes) != 1 || len(hidden) == 0 || len(figure) == 0):
						t.Errorf("%s: %d large words, %d put behind, figure %v", what, len(boxes), len(hidden), figure)
					case f.tall:
						b := boxes[0]
						if hidden[len(hidden)-1] > allowed {
							t.Errorf("%s: a letter is hidden %.2f", what, hidden[len(hidden)-1])
						}
						wide, tall := (b[2]-b[0])/free, (b[3]-b[1])/h
						if word == "autobús" && wide < 0.7 {
							t.Errorf("%s: it takes %.0f %% of the free width", what, 100*wide)
						}
						if word == "mar" && wide < 0.7 && tall < 0.11 {
							t.Errorf("%s: a short word %.0f %% wide and %.1f %% tall", what, 100*wide, 100*tall)
						}
						top, foot := figure[0][1], figure[0][1]
						for _, point := range figure {
							top, foot = math.Min(top, point[1]), math.Max(foot, point[1])
						}
						// the point is in the head: a solid one rises over it
						if figure[0][1] >= b[3]+0.015*h {
							t.Errorf("%s: the head (%.0f) does not come before the word (%.0f-%.0f)", what, figure[0][1], b[1], b[3])
						}
						if (foot-top)/h < 0.34 { // from its crown to its ankles: with the feet it is 36 %
							t.Errorf("%s: the figure takes %.0f %% of the height", what, 100*(foot-top)/h)
						}
					}
				}
				if p.Lettering.Big != "over" {
					t.Errorf("the plan is changed to %q", p.Lettering.Big)
				}
			}
		}
	}
}
