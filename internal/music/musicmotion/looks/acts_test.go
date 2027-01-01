package looks

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// actScene is a scene where the figure waits beside a piece that does act, in a set that admits the piece.
func actScene(piece Choice, act string) PlanScene {
	s := lineOf("y el tiempo se para")
	s.Objects, s.Shot = []string{Figure, piece.Name}, "close"
	s.Set = piece.Sets[0]
	if slices.Contains(piece.Sets, "room") {
		s.Set = "room"
	}
	if act != "" {
		s.Acts = map[string]string{piece.Name: act}
	}
	return s
}

// acting draws the scene at each of the moments, and says what is over the figure there.
func acting(t *testing.T, look string, s PlanScene, moments ...float64) (pictures [][]byte, covering []string, warned []string) {
	t.Helper()
	song := *pageOfScene(t, Plan{Look: look, Scenes: []PlanScene{s}})
	codes := []string{RuleCode(look, s)}
	history, err := History(t.Context(), browserPath(t), look, song, codes)
	if err != nil {
		t.Fatal(err)
	}
	pg, err := ScenePage(look, song, codes, 0, history)
	if err != nil {
		t.Fatal(err)
	}
	session := session(t, pg)
	defer session.Close()
	for _, at := range moments {
		pictures = append(pictures, frame(t, session, at))
		covering = append(covering, read[[]string](t, session, "window.__covering()")...)
	}
	return pictures, covering, append(warnings(t, session), session.Problems()...)
}

// Every act of the table is drawn by both kits: the picture is not that of the piece standing there, nothing is warned of and nothing covers the
// figure. What is common to every piece is tried on one.
func TestEveryActIsDrawnInBothKits(t *testing.T) {
	moments := []float64{0.3, 1.45, 2.42, 2.75, 5.5} // before it begins, beginning, on a beat, between two and at the end
	for look := range Kits {
		detail, _ := DetailOf(look)
		tried := map[string]bool{}
		for _, piece := range detail.Pieces {
			for _, act := range piece.Acts {
				own := !slices.ContainsFunc(tables.Acts, func(a actTable) bool { return a.Name == act.Name && a.All })
				if piece.Name == Figure || !own && tried[act.Name] {
					continue
				}
				tried[act.Name] = true
				was, _, _ := acting(t, look, actScene(piece, "still"), moments...)
				got, covering, warned := acting(t, look, actScene(piece, act.Name), moments...)
				what := look + ": " + piece.Name + " " + act.Name
				if slices.EqualFunc(was, got, bytes.Equal) {
					t.Errorf("%s: the picture is that of the piece standing there", what)
				}
				if len(warned) > 0 {
					t.Errorf("%s: %v", what, warned)
				}
				if len(covering) > 0 {
					t.Errorf("%s: over the figure: %v", what, covering)
				}
			}
		}
		for _, a := range tables.Acts {
			if !tried[a.Name] {
				t.Errorf("%s: no piece of the look can do %q", look, a.Name)
			}
		}
	}
}

// What a piece cannot do is refused, naming the piece and what it can do.
func TestAnActAPieceDoesNotHaveIsRefused(t *testing.T) {
	s := lineOf("y el tiempo se para")
	s.Objects = []string{Figure, "chair"}
	s.Acts = map[string]string{"chair": "goes-out"}
	got := strings.Join(Plan{Look: Miniature, Scenes: []PlanScene{s}}.Check(), "; ")
	if !strings.Contains(got, `a chair cannot do "goes-out"`) || !strings.Contains(got, "falls") {
		t.Errorf("refused with %q", got)
	}
	s.Acts = map[string]string{"clock": "stops"}
	if got := strings.Join(Plan{Look: Miniature, Scenes: []PlanScene{s}}.Check(), "; "); !strings.Contains(got, "it brings no clock") {
		t.Errorf("a piece that is not there: %q", got)
	}
}

// The rule gives a piece the act the verse says, in Spanish and in English.
func TestTheVerseSaysWhatThePiecesDo(t *testing.T) {
	for line, c := range map[string]struct {
		objects []string
		want    map[string]string
	}{
		"y el tiempo se para":        {[]string{Figure, "clock"}, map[string]string{"clock": "stops"}},
		"and time stops":             {[]string{"clock"}, map[string]string{"clock": "stops"}},
		"el reloj va hacia atrás":    {[]string{"clock"}, map[string]string{"clock": "runs-back"}},
		"turn the clock back":        {[]string{"clock"}, map[string]string{"clock": "runs-back"}},
		"se apagan las farolas":      {[]string{"streetlamp"}, map[string]string{"streetlamp": "goes-out"}},
		"the lantern lights the way": {[]string{"lantern"}, map[string]string{"lantern": "goes-on"}},
		"my heart is breaking":       {[]string{"heart"}, map[string]string{"heart": "breaks"}},
		"abre la puerta":             {[]string{"door"}, map[string]string{"door": "opens"}},
		"cae una hoja":               {[]string{"leaf"}, map[string]string{"leaf": "falls"}},
		"el globo vuela":             {[]string{"balloon"}, map[string]string{"balloon": "escapes"}},
		"esto es para ti":            {[]string{"clock"}, nil},
		"a quiet morning":            {[]string{"clock", "house"}, nil},
	} {
		got := verseActs(Miniature, c.objects, plainWords(line), readSentence(line).language)
		if len(got) != len(c.want) {
			t.Errorf("%q: %v, want %v", line, got, c.want)
			continue
		}
		for piece, act := range c.want {
			if got[piece] != act {
				t.Errorf("%q: %v, want %v", line, got, c.want)
			}
		}
	}
}
