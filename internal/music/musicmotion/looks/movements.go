package looks

// What a sentence that asks for a movement already has in the list, and which things it names (add-written-gestures D3 and D6).

import (
	"slices"
	"strings"
)

// Movement is one of the movements the figure has.
type Movement struct {
	Name string `json:"name"`
	ES   string `json:"es"`
	EN   string `json:"en"`
	// Uses are the things it is done with.
	Uses []string `json:"uses,omitempty"`
	// Preview is where its short picture is, when the server says it.
	Preview string `json:"preview,omitempty"`
}

// Movements reads a sentence that asks for a movement: the movements of the list it says, or else that use a thing it names, and those things in the
// person's words. Both may be empty.
func Movements(say string) (there []Movement, things []string) {
	t := readSentence(say)
	add := func(name string) {
		if slices.ContainsFunc(there, func(m Movement) bool { return m.Name == name }) {
			return
		}
		for _, g := range tables.Gestures {
			if g.Name == name {
				there = append(there, Movement{Name: g.Name, ES: g.ES, EN: g.EN, Uses: g.Uses})
			}
		}
	}
	for _, h := range t.found {
		if h.kind != saidGesture || t.negated[h.from] {
			continue
		}
		add(h.values[0])
		// "toca la guitarra" is read whole as the movement, and names a thing all the same
		for _, g := range tables.Gestures {
			if g.Name != h.values[0] {
				continue
			}
			for _, w := range strings.Fields(strings.ToLower(t.words(h.from, h.to))) {
				one := readSentence(w)
				if slices.ContainsFunc(one.found, func(f said) bool { return f.kind == saidPiece && slices.Contains(g.Uses, f.values[0]) }) {
					things = append(things, w)
				}
			}
		}
	}
	for _, h := range t.found {
		if h.kind != saidPiece || h.values[0] == Figure {
			continue
		}
		if w := strings.ToLower(t.words(h.from, h.to)); !slices.Contains(things, w) {
			things = append(things, w)
		}
		piece := h.values[0]
		if slices.ContainsFunc(there, func(m Movement) bool { return slices.Contains(m.Uses, piece) }) {
			continue
		}
		for _, g := range tables.Gestures {
			if slices.Contains(g.Uses, piece) {
				add(g.Name)
				break
			}
		}
	}
	return there, things
}

// notThings are what a model calls a thing that no movement misses: the body itself and where it is.
var notThings = wordSet("cabeza mano manos brazo brazos pie pies pierna piernas hombro hombros oido oidos oreja orejas frente cuerpo cadera caderas " +
	"tobillo tobillos rodilla rodillas espalda dedo dedos cara ojo ojos boca cuello pecho cintura codo codos puntillas " +
	"head hand hands arm arms foot feet leg legs shoulder shoulders ear ears forehead body hip hips ankle ankles knee knees back finger fingers face eye " +
	"eyes mouth neck chest waist elbow elbows toes tiptoe " +
	"aire viento suelo piso sudor ruido air wind floor ground sweat noise " +
	// names of actions
	"reverencia baile flamenco breakdance bow dance")

// ThingsOf keeps, of what a model says the sentence names as things, those that are in the sentence and are things: not parts of the body, the air,
// the floor or a way of being.
func ThingsOf(say string, named []string) []string {
	t := readSentence(say)
	said := " " + strings.Join(t.plain, " ") + " "
	var out []string
	for _, name := range named {
		n := readSentence(name)
		thing := slices.ContainsFunc(n.plain, func(w string) bool {
			return !saidArticles[w] && !notThings[w] && aThing(w) && !strings.HasSuffix(w, "ando") && !strings.HasSuffix(w, "iendo")
		})
		if thing && strings.Contains(said, " "+strings.Join(n.plain, " ")+" ") {
			out = append(out, strings.TrimSpace(name))
		}
	}
	return out
}

// SaysTitle says whether a sentence names a movement by its title, whole words, accents and case aside.
func SaysTitle(say, title string) bool {
	words := readSentence(title).plain
	return len(words) > 0 && strings.Contains(" "+strings.Join(readSentence(say).plain, " ")+" ", " "+strings.Join(words, " ")+" ")
}

// WithMovement is a suggestion whose sentence names a movement of the person by its title: the figure does that one, whatever the words of the title
// ask of the lists, and nothing of the title is said to be left out.
func (s Suggestion) WithMovement(does, title string) Suggestion {
	objects := append([]string{Figure}, slices.DeleteFunc(slices.Clone(s.Scene.Objects), func(o string) bool { return o == Figure })...)
	s.Scene.Objects, s.Scene.Does, s.Guessed = objects[:min(len(objects), mostObjects)], does, false
	for piece := range s.Scene.Acts {
		if !slices.Contains(s.Scene.Objects, piece) {
			delete(s.Scene.Acts, piece)
		}
	}
	s.Scene.Metaphor = telling(s.Scene)
	named := readSentence(title).plain
	s.LeftOut = slices.DeleteFunc(slices.Clone(s.LeftOut), func(left string) bool {
		return slices.ContainsFunc(readSentence(left).plain, func(w string) bool { return slices.Contains(named, w) })
	})
	return s
}
