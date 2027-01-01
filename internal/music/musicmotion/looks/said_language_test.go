package looks

// A sentence is read in its language: a word that also exists in the other one says nothing of what it means there.

import (
	"slices"
	"testing"
)

// Each sentence, against a model that answers everything wrong: where it happens and what it brings must be only what the sentence says in its
// own language.
func TestAWordOfTheOtherLanguageDoesNotCount(t *testing.T) {
	wrong := answers(`{"set":"beach","light":"dawn","does":"celebrate","objects":["figure","sun"],"metaphor":"the sun over the sea","left_out":[]}`)
	for _, c := range []struct {
		say     string
		guessed bool
		set     string // empty: as it was
		light   string // empty: as it was; ignored for a guess
		added   []string
		gone    string
		acts    map[string]string
	}{
		// the owner's, 2026-12-27: "sea" is "be", not the sea
		{say: "que sea más romántico", guessed: true},
		{say: "ponlo más romántico", guessed: true},
		{say: "Quiero que sea de noche", light: "night"},
		{say: "que sea romantico", guessed: true},
		{say: "que sea de día", light: "day"},
		{say: "quiero ver el mar de noche", set: "beach", light: "night"},
		{say: "by the sea at night", set: "beach", light: "night"},
		// "a" is "to" in Spanish: nothing is asked for
		{say: "que dé ganas de volver a empezar", guessed: true},
		// "un ring" is where one boxes, "un récord" is beaten
		{say: "de noche, como en un ring", light: "night"},
		{say: "de noche, como quien bate un récord", light: "night"},
		{say: "a ring at night", light: "night", added: []string{"ring"}},
		{say: "un disco de noche", light: "night", added: []string{"record"}},
		{say: "a disco night", light: "night"},
		{say: "con un micro, de noche", light: "night", added: []string{"microphone"}},
		{say: "a micro scene in the snow", set: "snow"},
		// "sin" is "without" in Spanish only
		{say: "in the sin of the street at night", set: "street", light: "night"},
		// "quite" takes away in Spanish only
		{say: "with quite a moon at night", light: "night", added: []string{"moon"}},
		{say: "que se quite la nota", gone: "note"},
		// "late" is a heart's beat in Spanish only; "off" and "beat" are of English
		{say: "it is late and there is a heart in the room", added: []string{"heart"}},
		{say: "que el corazón lata", added: []string{"heart"}, acts: map[string]string{"heart": "beats"}},
		{say: "una voz en off y una vela de noche", light: "night", added: []string{"candle"}},
		{say: "un corazón con el beat de la canción", added: []string{"heart"}},
	} {
		p := caseScene(saidCase{})
		old := p.Scenes[1]
		got, err := Suggest(t.Context(), p, 1, c.say, wrong)
		if err != nil {
			t.Fatal(err)
		}
		if got.Guessed != c.guessed {
			t.Errorf("%q: guessed %v", c.say, got.Guessed)
		}
		if c.guessed {
			continue
		}
		s := got.Scene
		if want := orElse(c.set, old.Set); s.Set != want {
			t.Errorf("%q: the %s, wanted the %s", c.say, s.Set, want)
		}
		if want := orElse(c.light, old.Light); s.Light != want {
			t.Errorf("%q: at %s, wanted %s", c.say, s.Light, want)
		}
		objects := slices.DeleteFunc(append(slices.Clone(old.Objects), c.added...), func(o string) bool { return o == c.gone })
		slices.Sort(objects)
		if have := slices.Sorted(slices.Values(s.Objects)); !slices.Equal(have, objects) {
			t.Errorf("%q: it brings %v, wanted %v", c.say, have, objects)
		}
		for piece, act := range s.Acts {
			if c.acts[piece] != act {
				t.Errorf("%q: the %s %s", c.say, piece, act)
			}
		}
		for piece, act := range c.acts {
			if s.Acts[piece] != act {
				t.Errorf("%q: the %s does not %s", c.say, piece, act)
			}
		}
	}
}

// "he" is "I have" in Spanish: it names no figure.
func TestHeIsTheFigureInEnglishOnly(t *testing.T) {
	figure := func(say string) bool {
		return slices.ContainsFunc(readSentence(say).found, func(h said) bool { return h.kind == saidFigure })
	}
	if figure("he pensado en una noche de lluvia") {
		t.Error("the Spanish \"he\" named the figure")
	}
	if !figure("he waits in the rain") || !figure("que él espere") {
		t.Error("the figure is not named")
	}
}

func orElse(want, was string) string {
	if want == "" {
		return was
	}
	return want
}
