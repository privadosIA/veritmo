package looks

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/video/motion"
)

// vagueSaid are sentences with nothing the rule knows and no thing asked for.
var vagueSaid = []string{"más romántico", "que dé miedo", "make it epic", "un poco más mágico", "a romantic mood", "algo más íntimo"}

// A vague sentence is proposed by the model, put right by the rules of the plan, and said to be a guess.
func TestAVagueSentenceIsGuessed(t *testing.T) {
	proposal := answers(`{"set":"beach","light":"dawn","does":"hug","pair":true,"objects":["figure","heart","dragon"],"acts":{"heart":"breaks","dragon":"flies"},` +
		`"shot":"orbit","metaphor":"two figures hug at dawn","left_out":["romántico","a unicorn"]}`)
	for _, say := range vagueSaid {
		for look := range Kits {
			p := threeScenes(look)
			got, err := Suggest(t.Context(), p, 1, say, proposal)
			if err != nil {
				t.Fatal(err)
			}
			s := got.Scene
			if !got.Guessed || s.Set != "beach" || s.Light != "dawn" || s.Does != "hug" || !s.Pair || s.Objects[0] != Figure || slices.Contains(s.Objects, "dragon") {
				t.Errorf("%s %q: guessed %v, %s at %s, %q, %v", look, say, got.Guessed, s.Set, s.Light, s.Does, s.Objects)
			}
			if s.Shot != "close" || s.Word != p.Scenes[1].Word {
				t.Errorf("%s %q: the shot of a neighbour or another large word: %q %q", look, say, s.Shot, s.Word)
			}
			if slices.ContainsFunc(got.LeftOut, func(x string) bool { return strings.Contains(x, "unicorn") }) {
				t.Errorf("%s %q: left out what nobody wrote: %v", look, say, got.LeftOut)
			}
			p.Scenes[1] = s
			if problems := p.Check(); len(problems) > 0 {
				t.Errorf("%s %q: the scene cannot be drawn: %v", look, say, problems)
			}
		}
	}
}

// A proposal of things the place does not admit keeps the things there were.
func TestAGuessKeepsTheThingsWhenItsOwnDoNotFit(t *testing.T) {
	p := threeScenes(Miniature)
	got, err := Suggest(t.Context(), p, 1, "más romántico", answers(`{"light":"night","objects":["figure","dragon"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Guessed || !slices.Equal(got.Scene.Objects, p.Scenes[1].Objects) {
		t.Errorf("guessed %v, %v", got.Guessed, got.Scene.Objects)
	}
}

// A thing the look has not is left out, not guessed; so is a wish the model has nothing for.
func TestAThingThereIsNotIsNotGuessed(t *testing.T) {
	proposal := answers(`{"set":"beach","light":"dawn","does":"hug","objects":["figure","heart"]}`)
	for _, say := range []string{"un dragón", "a dragon", "que salga un dragón volando", "pon una nave espacial"} {
		p := threeScenes(Miniature)
		got, err := Suggest(t.Context(), p, 1, say, proposal)
		if err != nil {
			t.Fatal(err)
		}
		if got.Guessed || !sameScene(got.Scene, p.Scenes[1]) || !slices.Equal(got.LeftOut, []string{say}) {
			t.Errorf("%q: guessed %v, %+v, left out %v", say, got.Guessed, got.Scene, got.LeftOut)
		}
	}
}

// A thing asked for with no article is a thing too.
func TestAThingWithNoArticleIsLeftOut(t *testing.T) {
	proposal := answers(`{"set":"beach","light":"dawn","does":"hug","objects":["figure","heart"]}`)
	for _, say := range []string{"pon dragones", "pon muchos dragones", "pon más dragones", "que salgan unicornios", "add dragons", "quiero ver dragones"} {
		p := threeScenes(Miniature)
		got, err := Suggest(t.Context(), p, 1, say, proposal)
		if err != nil {
			t.Fatal(err)
		}
		if got.Guessed || !sameScene(got.Scene, p.Scenes[1]) || !slices.Equal(got.LeftOut, []string{say}) {
			t.Errorf("%q: guessed %v, %+v, left out %v", say, got.Guessed, got.Scene, got.LeftOut)
		}
	}
	for _, say := range []string{"pon romántico", "ponlo más bonito", "pon más alegría", "pon algo de magia", "add more mystery", "quiero que sea más épico", "ponle vida"} {
		if readSentence(say).asksForAThing() {
			t.Errorf("%q asks for no thing", say)
		}
	}
}

// A proposal that leaves the place, the light and what the figure does as they were is not one: what the figure does is asked for alone.
func TestAGuessAsksWhatTheFigureDoes(t *testing.T) {
	p := threeScenes(Miniature)
	asked := 0
	got, err := Suggest(t.Context(), p, 1, "que dé miedo", &inTurn{times: &asked, say: []string{`{"left_out":[]}`, `{"does":"cold"}`}})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Guessed || got.Scene.Does != "cold" || got.Scene.Light != p.Scenes[1].Light || asked != 2 {
		t.Errorf("guessed %v, asked %d times, %+v", got.Guessed, asked, got.Scene)
	}
	p.Scenes[1] = got.Scene
	if problems := p.Check(); len(problems) > 0 {
		t.Errorf("the scene cannot be drawn: %v", problems)
	}
}

// A proposal that leaves the three, and no gesture chosen either, changes the light.
func TestAGuessChangesThePlaceTheLightOrTheGesture(t *testing.T) {
	for _, reply := range []string{`{"left_out":[]}`, `{"objects":["figure","heart"],"shot":"orbit","left_out":[]}`, `{"left_out":["romántico"]}`} {
		p := threeScenes(Miniature)
		asked := 0
		got, err := Suggest(t.Context(), p, 1, "más romántico", counted{answers(reply), &asked})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Guessed || !felt(got.Scene, p.Scenes[1]) || got.Scene.Light == "rain" || asked != 2 {
			t.Errorf("%s: guessed %v, asked %d times, %+v", reply, got.Guessed, asked, got.Scene)
		}
		p.Scenes[1] = got.Scene
		if problems := p.Check(); len(problems) > 0 {
			t.Errorf("%s: the scene cannot be drawn: %v", reply, problems)
		}
	}
	// what the model says it cannot show, changing nothing, is left out
	p := threeScenes(Miniature)
	got, err := Suggest(t.Context(), p, 1, "salpicaduras brillantes", answers(`{"left_out":["salpicaduras"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.Guessed || !sameScene(got.Scene, p.Scenes[1]) || !slices.Equal(got.LeftOut, []string{"salpicaduras"}) {
		t.Errorf("a thing left out: guessed %v, left out %v", got.Guessed, got.LeftOut)
	}
}

// counted is a model that says how many times it was asked.
type counted struct {
	Asker
	times *int
}

func (c counted) Ask(ctx context.Context, system, question string, max int) (string, error) {
	*c.times++
	return c.Asker.Ask(ctx, system, question, max)
}

// The vague sentences and the dragon with real models, when asked for (see TestTheCasesWithRealModels).
func TestVagueSentencesWithRealModels(t *testing.T) {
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
			for _, say := range append(slices.Clone(vagueSaid), "un dragón", "pon dragones") {
				p := caseScene(saidCase{})
				start := time.Now()
				got, err := Suggest(ctx, p, 1, say, realModel{w})
				if err != nil {
					t.Errorf("%q: %v", say, err)
					continue
				}
				if thing := strings.Contains(say, "drag"); got.Guessed == thing || got.Guessed && !felt(got.Scene, p.Scenes[1]) {
					t.Errorf("%q: guessed %v, %+v", say, got.Guessed, got.Scene)
				}
				s := got.Scene
				left, _ := json.Marshal(got.LeftOut)
				t.Logf("| %s | %v | %s, %s; %s; %v %v %s; left out %s | %.0f s | %s", say, got.Guessed, s.Set, s.Light, s.Does, s.Objects, s.Acts, s.Shot, left,
					time.Since(start).Seconds(), s.Metaphor)
			}
		})
	}
}

// inTurn is a model that gives one answer after another, the last one from then on.
type inTurn struct {
	times *int
	say   []string
}

func (m *inTurn) Ask(context.Context, string, string, int) (string, error) {
	out := m.say[min(*m.times, len(m.say)-1)]
	*m.times++
	return out, nil
}
