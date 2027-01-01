package looks

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/songmap"
)

// aSong has an intro, a verse, a chorus, a solo and the chorus again, at 120 beats a minute.
func aSong() songmap.Map {
	m := songmap.Map{Duration: 70, BPM: 120, Sections: []songmap.Section{
		{Tag: "Intro", Start: 0, End: 9}, {Tag: "Verse", Start: 9, End: 21}, {Tag: "Chorus", Start: 21, End: 31},
		{Tag: "Solo", Start: 31, End: 55}, {Tag: "Chorus", Start: 55, End: 70}}}
	for b := 0.0; b < 70; b += 0.5 {
		m.Beats = append(m.Beats, b)
	}
	line := 0
	sing := func(at float64, text string) {
		for _, w := range strings.Fields(text) {
			m.Words = append(m.Words, songmap.Word{Text: w, Start: at, End: at + 0.4, Line: line})
			at += 0.5
		}
		line++
	}
	sing(10.2, "the streets are wet with rain")
	sing(14.2, "a neon glow in every lane")
	sing(17.2, "oh")
	sing(18.2, "so sweet")
	sing(22.2, "city lights after rain")
	sing(26.2, "memories flicker and fade")
	sing(56.2, "city lights after rain")
	sing(60.2, "memories flicker and fade")
	return m
}

func TestTheScenesOfASong(t *testing.T) {
	m := aSong()
	scenes := FilmScenes(m)
	at, words, repeats := 0.0, 0, []int{}
	for i, s := range scenes {
		if s.Start != at {
			t.Errorf("scene %d begins at %.2f, the one before ends at %.2f", i+1, s.Start, at)
		}
		at = s.End
		// a line is a scene, however short it is sung; what nobody sings is never a blink
		least := 0.8
		if len(s.Lines) == 0 {
			least = minScene - 0.5
		}
		if len(s.Lines) > 1 {
			t.Errorf("scene %d holds %d lines", i+1, len(s.Lines))
		}
		if d := s.End - s.Start; d < least || d > maxScene+0.5 && len(s.Lines) == 0 {
			t.Errorf("scene %d lasts %.2f s", i+1, d)
		}
		if i > 0 && s.Start*2 != float64(int(s.Start*2)) {
			t.Errorf("scene %d is not cut on a beat: %.2f", i+1, s.Start)
		}
		for _, l := range s.Lines {
			for _, w := range l.Words {
				words++
				if w.Start < s.Start || w.Start >= s.End {
					t.Errorf("scene %d: %q is sung outside it", i+1, w.Text)
				}
			}
		}
		if s.Repeats >= 0 {
			repeats = append(repeats, i)
			if s.Text() != scenes[s.Repeats].Text() {
				t.Errorf("scene %d repeats %d with other words", i+1, s.Repeats+1)
			}
		}
	}
	if at != m.Duration || words != len(m.Words) {
		t.Errorf("the scenes end at %.2f with %d words", at, words)
	}
	if len(repeats) != 2 {
		t.Errorf("the chorus that comes back: %v", repeats)
	}
	quiet := 0
	for _, s := range scenes {
		if len(s.Lines) == 0 && s.Start >= 30 && s.End <= 57 {
			quiet++
		}
	}
	if quiet < 3 {
		t.Errorf("a solo of 24 s has %d scenes", quiet)
	}
}

// kept checks every rule of a plan.
func kept(t *testing.T, p Plan) {
	t.Helper()
	whoWhatWhere(t, p)
	for i, s := range p.Scenes {
		if s.Word != "" && len(s.Lines) == 0 {
			t.Errorf("scene %d has a large word and no line", i+1)
		}
	}
}

func TestAPlanByRule(t *testing.T) {
	for look := range Kits {
		p, report, err := MakePlan(context.Background(), PlanInput{Look: look, Scenes: FilmScenes(aSong())}, nil)
		if err != nil {
			t.Fatal(err)
		}
		kept(t, p)
		if report.Answers != 0 || report.Repaired != nil {
			t.Errorf("%s: %+v", look, report)
		}
	}
}

type answersInOrder struct {
	replies []string
	asked   []string
}

func (a *answersInOrder) Ask(_ context.Context, _, user string, _ int) (string, error) {
	a.asked = append(a.asked, user)
	return a.replies[min(len(a.asked), len(a.replies))-1], nil
}

// A model that answers the same poor plan every time is asked again with the reasons, and what it leaves broken is repaired.
func TestAPoorAnswerIsAskedAgainAndRepaired(t *testing.T) {
	scenes := FilmScenes(aSong())
	var all []string
	for i := range scenes {
		all = append(all, fmt.Sprintf(`{"n":%d,"objects":["house","unicorn-of-nowhere"],"word":"banana","shot":"close","join":"stretch"}`, i+1))
	}
	ask := &answersInOrder{replies: []string{"```json\n{\"thread\":\"nothing-at-all\",\"scenes\":[" + strings.Join(all, ",") + "]}\n```"}}
	p, report, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: scenes}, ask)
	if err != nil {
		t.Fatal(err)
	}
	kept(t, p)
	if report.Answers != 4 || len(report.Faults) == 0 || len(report.Repaired) == 0 {
		raw, _ := json.Marshal(report)
		t.Errorf("report: %s", raw)
	}
	for _, want := range []string{"cannot be drawn", "not a word of the line", "cannot be done", "the shot"} {
		if !strings.Contains(ask.asked[1], want) {
			t.Errorf("the second question does not say %q:\n%s", want, ask.asked[1])
		}
	}
}

// The word written large is one with a drawing when the line has one, and the scene brings it.
func TestTheLargeWordHasADrawing(t *testing.T) {
	scenes := []FilmScene{{End: 4, Repeats: -1, Lines: []Line{{Words: []Word{{Text: "hope"}, {Text: "and"}, {Text: "umbrella,"}}}}}}
	ask := &answersInOrder{replies: []string{`{"place":"a street","thread":"moon","places":[{"part":"verse","set":"street","light":"day"}],"scenes":[{"n":1,"objects":["umbrella","tree"],"word":"hope","shot":"close"}]}`}}
	p, _, err := MakePlan(context.Background(), PlanInput{Look: Miniature, Scenes: scenes}, ask)
	if err != nil {
		t.Fatal(err)
	}
	if s := p.Scenes[0]; s.Word != "umbrella" || !slices.Contains(s.Objects, "umbrella") {
		t.Errorf("large word %q with %v", s.Word, s.Objects)
	}
}

// Tags written without brackets and written lines the song never reaches make no scenes, and no scene is too short to be seen.
func TestWhatIsNotSungHasNoScene(t *testing.T) {
	m := aSong()
	m.Words = append(m.Words, songmap.Word{Text: "Verso", Start: 63, End: 63.4, Line: 100}, songmap.Word{Text: "1", Start: 63.5, End: 63.9, Line: 100})
	for i, w := range strings.Fields("in this moment i am lost") {
		m.Words = append(m.Words, songmap.Word{Text: w, Start: 68 + float64(i)*0.05, End: 68.05 + float64(i)*0.05, Line: 101})
	}
	for i, s := range FilmScenes(m) {
		if text := s.Text(); strings.Contains(text, "Verso") || strings.Contains(text, "moment") {
			t.Errorf("scene %d sings %q", i+1, text)
		}
		if d := s.End - s.Start; d < 0.8 {
			t.Errorf("scene %d lasts %.2f s", i+1, d)
		}
	}
}

func TestASpanishWordHasItsDrawing(t *testing.T) {
	for word, want := range map[string]string{"casa": "house", "corazón": "heart", "reloj": "clock"} {
		if got := drawingOf(Miniature, word); got != want {
			t.Errorf("%q: %q", word, got)
		}
		if drawingOf(Diagram, word) == "" {
			t.Errorf("%q has nothing in the diagram", word)
		}
	}
}

// A plan of before may join by a house or by a clock: it is read as a window, and it can be drawn whatever its scenes bring.
func TestAnOldJoinIsReadAsAWindow(t *testing.T) {
	var p Plan
	raw := `{"look":"miniature","scenes":[{"objects":["tree"],"shot":"close","join":"portal"},{"objects":["tree"],"shot":"low","join":"stretch"},{"objects":["tree"],"shot":"close","join":"window"}]}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	for i, s := range p.Scenes {
		if s.Join != "window" {
			t.Errorf("scene %d: join %q", i+1, s.Join)
		}
	}
	if problems := p.Check(); len(problems) > 0 {
		t.Errorf("problems: %v", problems)
	}
}
