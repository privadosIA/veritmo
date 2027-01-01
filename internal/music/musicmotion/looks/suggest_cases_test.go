package looks

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/video/motion"
)

// The three sentences the owner tried on the screen and the twenty the suggestion was first measured with, on one scene: a room at night with a
// figure that thinks and a musical note. Each says all that may change; the rest of the scene has to stay as it was.

type saidCase struct {
	say    string
	set    string   // empty: as it was
	light  string   // empty: as it was
	does   []string // one of these; none: as it was
	added  []string // things that come in
	acts   map[string]string
	only   []string // the whole of the things, when the sentence takes others away
	left   []string // words that have to be among what was not done
	may    string   // a word that what was not done may also be about: something asked that no scene can do
	before func(*PlanScene)
}

var sad = []string{"cry", "walk-tired", "kneel"}

var saidCases = []saidCase{
	// the owner's three, 2026-12-26
	{say: "En la playa de día, triste, y un reloj que va hacia atrás", set: "beach", light: "day", does: sad, added: []string{"clock"}, acts: map[string]string{"clock": "runs-back"}},
	{say: "Que esté en la playa", set: "beach", before: func(s *PlanScene) {
		s.Objects, s.Acts = append(s.Objects, "clock"), map[string]string{"clock": "runs-back"}
	}},
	{say: "Pon un reloj grande que vaya hacia atrás y que él esté triste", does: sad, added: []string{"clock"}, acts: map[string]string{"clock": "runs-back"}, may: "grande"},
	// the twenty
	{say: "que se apague la farola cuando dice adiós", added: []string{"streetlamp"}, acts: map[string]string{"streetlamp": "goes-out"}},
	{say: "que el reloj vaya hacia atrás", added: []string{"clock"}, acts: map[string]string{"clock": "runs-back"}},
	{say: "que esté triste, viendo llover por la ventana", light: "rain", does: []string{"window"}},
	{say: "que se pare el reloj, en una habitación de noche", added: []string{"clock"}, acts: map[string]string{"clock": "stops"}},
	{say: "que salga un dragón volando", left: []string{"dragón"}},
	{say: "en la playa al amanecer, sentado mirando el mar", set: "beach", light: "dawn", does: []string{"sitting"}},
	{say: "que toque la guitarra en un escenario", set: "stage", does: []string{"guitar-standing", "guitar-sitting"}},
	{say: "que cruce un tren por la mesa de juguetes", set: "table", added: []string{"train"}, acts: map[string]string{"train": "crosses"}},
	{say: "que el corazón se rompa", added: []string{"heart"}, acts: map[string]string{"heart": "breaks"}},
	{say: "que se abra la puerta y entre la luz", added: []string{"door"}, acts: map[string]string{"door": "opens"}, may: "luz"},
	{say: "the streetlamp flickers", added: []string{"streetlamp"}, acts: map[string]string{"streetlamp": "flickers"}},
	{say: "make the clock run backwards", added: []string{"clock"}, acts: map[string]string{"clock": "runs-back"}},
	{say: "a happy scene in a field with butterflies, dancing", set: "field", does: []string{"dance-1", "dance-2", "dance-3"}, added: []string{"butterfly"}},
	{say: "asleep in bed while a candle goes out", does: []string{"sleep"}, added: []string{"candle"}, acts: map[string]string{"candle": "goes-out"}},
	{say: "the figure writes a letter at the table at dawn", light: "dawn", does: []string{"write"}, added: []string{"letter"}},
	{say: "walking in the snow, feeling cold", set: "snow", does: []string{"cold"}, left: []string{"walking"}},
	{say: "playing the piano while a balloon floats away", does: []string{"piano"}, added: []string{"balloon"}, acts: map[string]string{"balloon": "floats"}},
	{say: "a spaceship lands on the street", set: "street", left: []string{"spaceship"}},
	{say: "let the house lights go on", added: []string{"house"}, acts: map[string]string{"house": "goes-on"}},
	{say: "only a big clock, without the figure", only: []string{"clock"}},
}

// caseScene is the scene every case starts from, in a film with a scene on each side.
func caseScene(c saidCase) Plan {
	p := threeScenes(Miniature)
	s := &p.Scenes[1]
	s.Set, s.Light, s.Does, s.Objects, s.Word, s.Metaphor = "room", "night", "think", []string{Figure, "note"}, "tiempo", "a figure and a note in a room"
	if c.before != nil {
		c.before(s)
	}
	return p
}

// check says whether a suggestion is what a case asks: what it names, and nothing else changed.
func (c saidCase) check(t *testing.T, old, s PlanScene, left []string) {
	t.Helper()
	or := func(want, was string) string {
		if want == "" {
			return was
		}
		return want
	}
	objects := slices.Clone(old.Objects)
	objects = append(objects, c.added...)
	does := old.Does
	if c.only != nil {
		objects, does = c.only, ""
	}
	if s.Set != or(c.set, old.Set) || s.Light != or(c.light, old.Light) {
		t.Errorf("%q: the %s at %s", c.say, s.Set, s.Light)
	}
	if c.does == nil && s.Does != does || c.does != nil && !slices.Contains(c.does, s.Does) {
		t.Errorf("%q: the figure does %q, wanted %v or %q", c.say, s.Does, c.does, does)
	}
	got, want := slices.Sorted(slices.Values(s.Objects)), slices.Sorted(slices.Values(objects))
	if !slices.Equal(got, want) {
		t.Errorf("%q: it brings %v, wanted %v", c.say, got, want)
	}
	acts := maps.Clone(old.Acts)
	if len(c.acts) > 0 {
		acts = c.acts
	}
	if !maps.Equal(s.Acts, acts) {
		t.Errorf("%q: acting %v, wanted %v", c.say, s.Acts, acts)
	}
	if s.Shot != old.Shot || s.Word != old.Word {
		t.Errorf("%q: the shot %q and the large word %q changed", c.say, s.Shot, s.Word)
	}
	written := readSentence(c.say).plain
	for _, x := range left {
		if slices.ContainsFunc(readSentence(x).plain, func(w string) bool { return !filler[w] && !slices.Contains(written, w) }) {
			t.Errorf("%q: left out %q, which the person did not write", c.say, x)
		}
	}
	for _, w := range c.left {
		if !strings.Contains(strings.Join(left, " | "), w) {
			t.Errorf("%q: %q is not said to be left out: %v", c.say, w, left)
		}
	}
	// only what was asked and not done: nothing else of the sentence
	if c.left == nil {
		for _, x := range left {
			if c.may == "" || !strings.Contains(x, c.may) {
				t.Errorf("%q: left out %q", c.say, x)
			}
		}
	}
}

// Against a model that answers everything wrong: it moves the scene, adds things, takes others, changes the camera and names what nobody wrote.
func TestASentenceChangesOnlyWhatItNames(t *testing.T) {
	wrong := answers(`{"set":"beach","light":"dawn","does":"celebrate","objects":["figure","sun","bird"],"acts":{"sun":"spins"},"shot":"orbit","word":"adiós",` +
		`"metaphor":"a sun and a bird over the sea","left_out":["note","sun","dragón","spaceship","walking"]}`)
	for _, c := range saidCases {
		p := caseScene(c)
		old := p.Scenes[1]
		got, err := Suggest(t.Context(), p, 1, c.say, wrong)
		if err != nil {
			t.Fatal(err)
		}
		s, left := got.Scene, got.LeftOut
		if got.Guessed {
			t.Errorf("%q: guessed", c.say)
		}
		c.check(t, old, s, left)
		p.Scenes[1] = s
		if problems := p.Check(); len(problems) > 0 {
			t.Errorf("%q: the scene cannot be drawn: %v", c.say, problems)
		}
	}
}

// ollama asks a model of this computer as the server does.
type realModel struct{ w motion.Writer }

func (m realModel) Ask(ctx context.Context, system, user string, maxTokens int) (string, error) {
	return m.w.Write(motion.WithContextTokens(ctx, 8192), system, user, maxTokens)
}

// The same cases with real models, one after another, when asked for:
//
//	VERITMO_SUGGEST_MODELS=qwen3.8:27b,qwen3:8b go test -run TheCasesWithRealModels -v .
func TestTheCasesWithRealModels(t *testing.T) {
	models := os.Getenv("VERITMO_SUGGEST_MODELS")
	if models == "" {
		t.Skip("set VERITMO_SUGGEST_MODELS to the models of this computer to ask them")
	}
	for _, model := range strings.Split(models, ",") {
		t.Run(model, func(t *testing.T) {
			ctx := motion.WithModel(t.Context(), model)
			w, _, err := motion.NewWriter(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for i, c := range saidCases {
				p := caseScene(c)
				old := p.Scenes[1]
				start := time.Now()
				got, err := Suggest(ctx, p, 1, c.say, realModel{w})
				if err != nil {
					t.Errorf("%q: %v", c.say, err)
					continue
				}
				s, left := got.Scene, got.LeftOut
				if got.Guessed {
					t.Errorf("%q: guessed", c.say)
				}
				c.check(t, old, s, left)
				out, _ := json.Marshal(left)
				t.Logf("| %d | %s | %s, %s; %s; %v %v; left out %s | %.0f s | %s", i+1, c.say, s.Set, s.Light, s.Does, s.Objects, s.Acts, out, time.Since(start).Seconds(), s.Metaphor)
			}
		})
	}
}
