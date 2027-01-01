package looks

// A scene asked for in the person's words (add-film-hand-edits D4): a fixed rule reads what the sentence names (said.go) and changes only that
// in the scene there was. The model chooses a gesture for a feeling, tells what is seen and says what cannot be shown. When the rule knows nothing
// of the sentence, the model proposes the scene (guess.go). Nothing is saved here.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// MaxSay is the longest sentence a scene is asked for with.
const MaxSay = 400

const (
	mostBrought  = 6 // what a scene of a plan may bring, the figure among them
	mostLeftOut  = 8
	longestLeft  = 80
	suggestReply = 700
)

type suggestAnswer struct {
	Does     string `json:"does"`
	Metaphor string `json:"metaphor"`
	// LeftOut is read apart: a small model answers one text as often as a list.
	LeftOut json.RawMessage `json:"left_out"`
}

// Suggestion is a scene as a sentence asks for it. Nothing of it is saved.
type Suggestion struct {
	Scene PlanScene
	// LeftOut is what of the sentence the look cannot show, in the person's words.
	LeftOut []string
	// Guessed says that the sentence named nothing known and the scene is what the model proposes for it.
	Guessed bool
}

// Suggest is scene n (from 0) of a plan as the sentence asks for it.
func Suggest(ctx context.Context, plan Plan, n int, say string, ask Asker) (Suggestion, error) {
	if n < 0 || n >= len(plan.Scenes) {
		return Suggestion{}, fmt.Errorf("there is no scene %d", n+1)
	}
	asked := understand(plan, n, say)
	if asked.vague() {
		return asked.guess(ctx, plan, n, say, ask)
	}
	a, err := askScene[suggestAnswer](ctx, ask, suggestSystem(plan.Look), asked.question(say))
	if err != nil {
		return Suggestion{}, err
	}
	s, left := asked.answered(plan, n, say, a)
	return Suggestion{Scene: s, LeftOut: left}, nil
}

// askScene asks the model for a JSON object, once more when it answers something else.
func askScene[T any](ctx context.Context, ask Asker, system, question string) (T, error) {
	var none T
	var last error
	for try := 0; try < 2; try++ {
		reply, err := ask.Ask(ctx, system, question, suggestReply)
		if err != nil {
			return none, err
		}
		from, to := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
		var a T
		if from < 0 || to < from {
			last = fmt.Errorf("there is no JSON in its answer")
		} else if last = json.Unmarshal([]byte(reply[from:to+1]), &a); last == nil {
			return a, nil
		}
		question += "\n\nYour answer was not the JSON asked for. Answer with that JSON and nothing else."
	}
	return none, fmt.Errorf("the model did not answer with a scene: %w", last)
}

func suggestSystem(look string) string {
	what := madeOf(look)
	return "A person asked in their own words for a change in one scene of a music video drawn as " + what + `. The scene is already changed. Answer with one JSON object and nothing else:
{"does": "", "metaphor": "one short sentence in English of what is seen", "left_out": []}

Rules:
- "does": only when you are asked to choose it, one of the names given; empty otherwise.
- "metaphor": what is seen in the scene as it is given. Name no thing, place or movement it does not have.
- "left_out": what the sentence asks for that the scene given does not show, each thing with what it does as one phrase copied exactly from the sentence; [] when it shows all of it. Never put there a word the person did not write.`
}

// asking is a scene as a sentence asks for it, by the rule, before the model is asked anything.
type asking struct {
	old, scene PlanScene
	read       sentence
	understood []bool   // the words of the sentence the rule did something with
	missed     []string // what of it cannot be shown, as the person wrote it
	choose     []string // the gestures the model may choose among, the first the one taken without it
	nothing    bool     // the sentence names nothing the rule knows
}

// vague says whether the sentence gives the rule nothing to do and asks for no thing either, "more romantic": "a dragon" is not vague, it is a
// thing the look has not.
func (a asking) vague() bool { return a.nothing && !a.read.asksForAThing() }

func (a asking) question(say string) string {
	s := a.scene
	raw, _ := json.Marshal(map[string]any{"set": s.Set, "light": s.Light, "does": s.Does, "objects": s.Objects, "acts": s.Acts})
	q := fmt.Sprintf("The scene: %s\nThe person said: %q\n", raw, say)
	if rest := a.unused(); len(rest) > 0 {
		q += "These words of the sentence changed nothing: " + strings.Join(rest, ", ") + ". What they ask for and the scene does not show goes in left_out.\n"
	}
	if len(a.choose) > 1 {
		q += `Choose "does", what the mannequin does, among: ` + strings.Join(a.choose, ", ") + ".\n"
	}
	return q
}

var (
	negations = wordSet("no not don't dont sin without never nunca quita quitar remove deja")
	onlyWords = wordSet("only just solo sólo solamente")
	noFigure  = []string{"sin figura", "sin la figura", "sin maniquí", "sin el maniquí", "sin muñeco", "sin el muñeco", "sin nadie", "no figure", "without the figure",
		"without the mannequin", "no mannequin", "nobody"}
	slowly = wordSet("despacio lentamente slowly")
	// going are the gestures that another one, said with them, takes over ("walking and feeling cold")
	going = wordSet("walk walk-slow walk-happy walk-tired run stop turn")
	// against are the gestures a feeling cannot go with
	against = map[string]map[string]bool{
		"cry":   wordSet("laugh celebrate walk-happy jump dance-1 dance-2 dance-3"),
		"laugh": wordSet("cry walk-tired kneel"),
	}
)

// lightActs are the movements of a thing that lights.
var lightActs = []string{"goes-out", "goes-on", "flickers", "is-lit"}

// actRuns are the movements said with more than one word.
var actRuns = map[string][]string{
	"goes-out": {"goes out", "go out", "going out", "turns off", "turn off"},
	"goes-on":  {"goes on", "go on", "going on", "lights up", "light up", "turns on", "turn on", "se prende"},
	"leaves":   {"se va", "se vaya", "goes away", "go away"},
}

// saysAct is the first word, from i on, that says one of the movements of an entry of actWords; -1 when none.
func saysAct(entry int, t sentence, blocked []bool, stops bool) int {
	e := actWords[entry]
	for i, w := range t.low {
		if blocked[i] {
			continue
		}
		if e.by[t.language][w] || stops && e.acts[0] == "stops" && w == "para" {
			return i
		}
		for _, run := range actRuns[e.acts[0]] {
			words := strings.Fields(run)
			if i+len(words) <= len(t.low) && slices.Equal(t.low[i:i+len(words)], words) {
				return i
			}
		}
	}
	return -1
}

// askedActs is what a sentence asks the things it names to do: each movement it says goes to the thing that can do it and is named closest to it,
// the one before when two are as close ("a balloon floats"); one closer to the figure is the figure's. It also says which words gave them.
func askedActs(t sentence, things []said, figure []int, blocked []bool) (map[string]string, []int) {
	out := map[string]string{}
	var used []int
	stops := false
	for i := 1; i < len(t.low); i++ {
		stops = stops || t.low[i] == "para" && t.low[i-1] == "se"
	}
	far := func(verb, i int) int {
		switch d := 2 * (verb - i); {
		case i == verb:
			return len(t.low) * 2 // the word that says the movement ("the house lights go on") is the thing only when there is no other
		case d < 0:
			return -d + 1
		default:
			return d
		}
	}
	for n, entry := range actWords {
		verb := saysAct(n, t, blocked, stops)
		if verb < 0 || len(out) == mostActs {
			continue
		}
		best, near, does := said{}, 0, ""
		for _, h := range things {
			piece := h.values[0]
			if out[piece] != "" {
				continue
			}
			can := slices.IndexFunc(entry.acts, func(a string) bool { return slices.Contains(ActsOf(piece), a) })
			if can < 0 {
				continue
			}
			if d := far(verb, h.from); does == "" || d < near {
				best, near, does = h, d, entry.acts[can]
			}
		}
		if does == "" || slices.ContainsFunc(figure, func(i int) bool { return i < verb && far(verb, i) < near }) {
			continue
		}
		out[best.values[0]] = does
		used = append(used, verb)
	}
	return out, used
}

// understand changes in a scene what a sentence names, and nothing else.
func understand(plan Plan, n int, say string) asking {
	look, old, t := plan.Look, plan.Scenes[n], readSentence(say)
	a := asking{old: old, read: t, understood: make([]bool, len(t.low))}
	s := old
	s.Objects, s.Acts = slices.Clone(old.Objects), maps.Clone(old.Acts)
	mark := func(from, to int) {
		for i := from; i < to && i < len(a.understood); i++ {
			a.understood[i] = true
		}
	}
	miss := func(h said) {
		mark(h.from, h.to)
		a.missed = append(a.missed, t.words(h.from, h.to))
	}

	wordAt, wordFrom, wordTo := t.largeWord()
	mark(wordFrom, wordTo)
	for i, quoted := range t.quoted {
		if quoted {
			mark(i, i+1)
		}
	}

	// what the sentence names, by what it is
	by := map[saidKind][]said{}
	var removed []string
	found := 0
	for _, h := range t.found {
		if h.kind == saidNothing || wordAt >= 0 && h.from >= wordFrom && h.from < wordTo {
			continue
		}
		found++
		if h.kind == saidPiece && t.takenAway(h) {
			removed = append(removed, h.values[0])
			mark(h.from, h.to)
			continue
		}
		if t.negated[h.from] {
			mark(h.from, h.to)
			continue
		}
		by[h.kind] = append(by[h.kind], h)
	}

	// "the light" and "time" are a thing only when the sentence says what a light or a clock does
	moves := func(acts []string) bool {
		for i, e := range actWords {
			if slices.Contains(acts, e.acts[0]) && saysAct(i, t, t.negated, false) >= 0 {
				return true
			}
		}
		return false
	}
	things := by[saidPiece]
	if lamps := by[saidLamp]; len(lamps) > 0 && moves(lightActs) {
		lit := func(p string) bool {
			return slices.ContainsFunc(ActsOf(p), func(x string) bool { return slices.Contains(lightActs, x) })
		}
		target := "lantern"
		if i := slices.IndexFunc(old.Objects, lit); i >= 0 {
			target = old.Objects[i]
		}
		h := lamps[0]
		if i := slices.IndexFunc(things, func(x said) bool { return lit(x.values[0]) }); i >= 0 {
			mark(h.from, h.to)
		} else {
			h.values = []string{target}
			things = append(things, h)
		}
	}
	if times := by[saidTime]; len(times) > 0 && moves([]string{"stops", "runs-back"}) {
		h := times[0]
		h.values = []string{"clock"}
		things = append(things, h)
	}
	slices.SortStableFunc(things, func(x, y said) int { return x.from - y.from })
	// each look calls a thing by the drawing it has for it
	things = slices.Clone(things)
	for i, h := range things {
		name := resolve(look, h.values[0])
		if name == "" {
			name = drawingOf(look, t.low[h.from])
		}
		if name != "" {
			things[i].values = []string{name}
		}
	}
	for i, p := range removed {
		if name := resolve(look, p); name != "" {
			removed[i] = name
		}
	}

	// what each does. A gesture that takes a thing ("toca la guitarra") keeps its words
	blocked := slices.Clone(t.quoted)
	for i := range blocked {
		blocked[i] = blocked[i] || t.negated[i]
	}
	for _, h := range by[saidGesture] {
		if g := gestureOf(h.values[0]); len(g.Uses) > 0 && h.to-h.from > 1 {
			for i := h.from; i < h.to; i++ {
				blocked[i] = true
			}
		}
	}
	var figureAt []int
	for _, h := range by[saidFigure] {
		figureAt = append(figureAt, h.from)
		mark(h.from, h.to)
	}
	literal, verbs := askedActs(t, things, figureAt, blocked)
	for _, v := range verbs {
		mark(v, v+1)
	}
	gestures := slices.DeleteFunc(slices.Clone(by[saidGesture]), func(h said) bool {
		return slices.ContainsFunc(verbs, func(v int) bool { return v >= h.from && v < h.to })
	})
	// "the clock runs": what a thing is said to do is not what the figure does
	var theirs []said
	gestures = slices.DeleteFunc(gestures, func(h said) bool {
		x, ok := t.thingBefore(h, things)
		if !ok {
			return false
		}
		if literal[x.values[0]] == "" {
			theirs = append(theirs, said{h.saidEntry, x.from, h.to})
		} else {
			mark(h.from, h.to)
		}
		return true
	})
	moods := by[saidMood]

	for _, h := range theirs {
		miss(h)
	}

	// the place and the light
	places := by[saidPlace]
	if len(places) == 0 {
		places = by[saidSea]
	} else {
		for _, h := range by[saidSea] {
			mark(h.from, h.to)
		}
	}
	placed := len(places) > 0
	if placed {
		s.Set = places[0].values[0]
		mark(places[0].from, places[0].to)
		for _, h := range places[1:] {
			if h.values[0] != s.Set {
				miss(h)
			} else {
				mark(h.from, h.to)
			}
		}
	}
	if lights := by[saidLight]; len(lights) > 0 {
		chosen := lights[0]
		if i := slices.IndexFunc(lights, func(h said) bool { return h.values[0] == "rain" }); i >= 0 {
			chosen = lights[i] // rain at night is the rain
		}
		s.Light = chosen.values[0]
		for _, h := range lights {
			if h.values[0] == s.Light || h.values[0] == "night" && s.Light == "rain" {
				mark(h.from, h.to)
			} else {
				miss(h)
			}
		}
	}

	// the things: those there were, without what is taken away, and those named that are not there
	present := slices.Contains(old.Objects, Figure)
	named := len(figureAt) > 0 || len(gestures) > 0 || len(moods) > 0
	lower := strings.ToLower(say)
	gone := slices.ContainsFunc(noFigure, func(x string) bool { return strings.Contains(lower, x) })
	alone := slices.ContainsFunc(things, t.onlyThis)
	if named {
		present = true
	} else if alone {
		present = false
	}
	if gone {
		present = false
		for i := range t.low {
			if t.plain[i] == "figura" || t.plain[i] == "figure" || t.plain[i] == "mannequin" || t.plain[i] == "maniqui" || t.plain[i] == "muneco" || t.plain[i] == "nadie" || t.plain[i] == "nobody" {
				mark(i, i+1)
			}
		}
	}
	var objects []string
	if !alone {
		for _, p := range old.Objects {
			if p != Figure && !slices.Contains(removed, p) {
				objects = append(objects, p)
			}
		}
	}

	// what the figure does
	var does, fallback []string
	if present {
		var chosen *said
		for i := range gestures {
			if chosen == nil || going[chosen.values[0]] && !going[gestures[i].values[0]] {
				chosen = &gestures[i]
			}
		}
		if chosen != nil {
			does = slices.Clone(chosen.values)
			mark(chosen.from, chosen.to)
			sitting := slices.ContainsFunc(gestures, func(h said) bool { return h.values[0] == "sitting" || h.values[0] == "sit-down" })
			slow := slices.ContainsFunc(t.low, func(w string) bool { return slowly[w] })
			switch {
			case does[0] == "guitar-standing" && sitting:
				does = []string{"guitar-sitting"}
			case does[0] == "walk" && slow:
				does = []string{"walk-slow"}
			}
			for _, h := range gestures {
				same := h.from == chosen.from || h.values[0] == chosen.values[0] || does[0] == "guitar-sitting" && (h.values[0] == "sitting" || h.values[0] == "sit-down") ||
					does[0] == "walk-slow" && h.values[0] == "walk"
				if same {
					mark(h.from, h.to)
				} else {
					miss(h)
				}
			}
			for _, h := range moods {
				if against[h.values[0]][does[0]] {
					miss(h)
				} else {
					mark(h.from, h.to)
				}
			}
		} else if len(moods) > 0 {
			does = slices.Clone(moods[0].values)
			mark(moods[0].from, moods[0].to)
			for _, h := range moods[1:] {
				miss(h)
			}
		}
		for i := range t.low {
			if slowly[t.low[i]] && len(does) > 0 && does[0] == "walk-slow" {
				mark(i, i+1)
			}
		}
	}

	// a movement of the figure that can only be done in one place takes the scene there, unless the sentence says another
	if len(does) > 0 {
		allowed := func(set string) []string {
			return slices.DeleteFunc(slices.Clone(does), func(d string) bool { in := gestureOf(d).In; return len(in) > 0 && !slices.Contains(in, set) })
		}
		if ok := allowed(s.Set); len(ok) > 0 {
			does = ok
		} else if !placed {
			s.Set = gestureOf(does[0]).In[0]
			does = allowed(s.Set)
		} else {
			for _, h := range gestures {
				miss(h)
			}
			does = nil
		}
	}
	if !present {
		s.Does = ""
	} else if len(does) > 0 {
		// a choice among several: what it did stays when it is one of them, else the first that needs nothing the place lacks
		first := does[0]
		if slices.Contains(does, old.Does) {
			first = old.Does
		} else if i := slices.IndexFunc(does, func(d string) bool { return canDo(s.Set, d) }); i >= 0 {
			first = does[i]
		}
		fallback = append([]string{first}, slices.DeleteFunc(does, func(d string) bool { return d == first })...)
		s.Does = first
	} else if in := gestureOf(old.Does).In; old.Does == "" || len(in) > 0 && !slices.Contains(in, s.Set) {
		var before, after string
		if n > 0 {
			before = plan.Scenes[n-1].Does
		}
		if n+1 < len(plan.Scenes) {
			after = plan.Scenes[n+1].Does
		}
		probe := s
		probe.Does = instead[old.Does]
		s.Does = pickDoes(probe, plainWords(s.Text()), around{before: before, after: after}, hasRhythm(s, 0), n)
	}
	a.choose = fallback

	if present {
		objects = append([]string{Figure}, objects...)
	}
	// named things come in, but those the figure holds by what it does
	for _, h := range things {
		p := h.values[0]
		held := present && slices.Contains(gestureOf(s.Does).Uses, p) && literal[p] == ""
		switch {
		case slices.Contains(objects, p) || held:
		case resolve(look, p) != p || len(objects) == mostBrought:
			miss(h)
			delete(literal, p)
			continue
		default:
			objects = append(objects, p)
		}
		mark(h.from, h.to)
	}
	for _, h := range by[saidGesture] {
		if len(gestureOf(h.values[0]).Uses) > 0 && slices.Contains(gestureOf(s.Does).Uses, gestureOf(h.values[0]).Uses[0]) {
			mark(h.from, h.to)
		}
	}
	if len(objects) == 0 {
		objects = slices.Clone(old.Objects) // a scene shows something
		s.Does = old.Does
	}
	s.Objects = objects

	// what moves: what the sentence says first, then what already moved
	acts := map[string]string{}
	for _, moved := range []map[string]string{literal, old.Acts} {
		for _, p := range slices.Sorted(maps.Keys(moved)) {
			if slices.Contains(objects, p) && acts[p] == "" && len(acts) < mostActs {
				acts[p] = moved[p]
			}
		}
	}
	s.Acts = nil
	if len(acts) > 0 {
		s.Acts = acts
	}

	if pairs := by[saidPair]; len(pairs) > 0 {
		s.Pair = pairs[0].values[0] == "true"
		mark(pairs[0].from, pairs[0].to)
	}
	s.Pair = s.Pair && slices.Contains(objects, Figure)

	// the camera and the large word stay unless the sentence names them
	if shots := by[saidShot]; len(shots) > 0 {
		shot := shots[0].values[0]
		taken := n > 0 && plan.Scenes[n-1].Shot == shot || n+1 < len(plan.Scenes) && plan.Scenes[n+1].Shot == shot
		if taken {
			miss(shots[0])
		} else {
			s.Shot = shot
			mark(shots[0].from, shots[0].to)
		}
		for i, w := range t.plain {
			if w == "camara" || w == "camera" || w == "plano" || w == "shot" {
				mark(i, i+1)
			}
		}
	}
	if wordAt >= 0 {
		read := plainWords(s.ReadText())
		if i := slices.IndexFunc(read, func(w string) bool { return fold(w) == t.plain[wordAt] }); i >= 0 {
			s.Word = read[i]
		} else {
			a.missed = append(a.missed, t.orig[wordAt])
		}
	}
	s.Join = "window"
	keepLegible(plan, old, &s)
	a.scene, a.nothing = s, found == 0 && wordAt < 0 && len(literal) == 0 && !gone
	return a
}

// keepLegible changes the letter of a scene, or gives back its light, when a colour chosen for it is not read in the new light.
func keepLegible(plan Plan, old PlanScene, s *PlanScene) {
	if len(plan.Lettering.over(s.Lettering).unread(plan.Look, s.Light)) == 0 {
		return
	}
	own := Lettering{}
	if s.Lettering != nil {
		own = *s.Lettering
	}
	own.Color, own.Accent = "ink", "accent"
	s.Lettering = &own
	if len(plan.Lettering.over(s.Lettering).unread(plan.Look, s.Light)) > 0 {
		s.Lettering, s.Light = old.Lettering, old.Light
	}
}

// unused are the words of the sentence that ask for something and the rule did nothing with, as written.
func (a asking) unused() []string {
	var out []string
	for i, w := range a.read.plain {
		if !a.understood[i] && !filler[w] && !stopWords[a.read.low[i]] && !negations[a.read.low[i]] {
			out = append(out, a.read.orig[i])
		}
	}
	return out
}

// answered is the scene with what the model adds: the gesture it chose, what is seen and what of the sentence cannot be shown.
func (a asking) answered(plan Plan, n int, say string, reply suggestAnswer) (PlanScene, []string) {
	s, old := a.scene, a.old
	if d := gestureOf(strings.ToLower(strings.TrimSpace(reply.Does))).Name; d != "" && slices.Contains(a.choose, d) {
		s.Does = d
	}
	same := s.Set == old.Set && s.Light == old.Light && s.Does == old.Does && s.Pair == old.Pair && slices.Equal(s.Objects, old.Objects) && maps.Equal(s.Acts, old.Acts)
	if !same {
		s.Metaphor = strings.TrimSpace(reply.Metaphor)
		// what is told is what is seen: not a thing the scene lacks, nor what the sentence asked and was not done
		rest := a.unused()
		asked := slices.ContainsFunc(plainWords(s.Metaphor), func(w string) bool {
			return slices.ContainsFunc(rest, func(r string) bool { return fold(strings.ToLower(r)) == fold(w) })
		})
		if s.Metaphor == "" || asked || len(unbrought(plan.Look, s)) > 0 {
			s.Metaphor = telling(s)
		}
	}
	return s, a.leftOut(say, reply.LeftOut)
}

// filler are the words that ask for nothing by themselves.
var filler = wordSet(fold("cuando when let scene escena feel feeling feels siente sentir esté está estar haya hay put show see vea a al an and at be con de del el en es este esta go goes hacia haz haga hazlo in is it its la las lo los make of on pon ponga que quiero se ser sea su the to un una unos unas va vaya want with y o or él he she him mira mirando viendo ve looking watching"))

// leftOut is what of the sentence cannot be shown, in the person's words: what the rule missed, and what the model says that the person wrote and
// the rule did nothing with. A sentence that names nothing known is left out whole.
func (a asking) leftOut(say string, raw json.RawMessage) []string {
	out := []string{}
	add := func(x string) {
		if utf8.RuneCountInString(x) > longestLeft {
			x = string([]rune(x)[:longestLeft])
		}
		if x != "" && len(out) < mostLeftOut && !slices.ContainsFunc(out, func(o string) bool { return strings.Contains(strings.ToLower(o), strings.ToLower(x)) }) {
			out = append(out, x)
		}
	}
	for _, x := range a.missed {
		add(x)
	}
	for _, x := range told(raw) {
		words := readSentence(x).plain
		written, undone := len(words) > 0, false
		for _, w := range words {
			if filler[w] {
				continue
			}
			var at []int
			for i, p := range a.read.plain {
				if p == w {
					at = append(at, i)
				}
			}
			written = written && len(at) > 0
			undone = undone || slices.ContainsFunc(at, func(i int) bool { return !a.understood[i] })
		}
		repeats := slices.ContainsFunc(out, func(o string) bool {
			missed := readSentence(o).plain
			return slices.ContainsFunc(missed, func(m string) bool { return !filler[m] && slices.Contains(words, m) })
		})
		if written && undone && !repeats {
			add(strings.TrimSpace(x))
		}
	}
	if len(out) == 0 && a.nothing {
		add(strings.TrimSpace(say))
	}
	return out
}

// told is the list a model gave as what it left out, which some give as one sentence.
func told(raw json.RawMessage) []string {
	var out []string
	if json.Unmarshal(raw, &out) != nil {
		var one string
		if json.Unmarshal(raw, &one) == nil {
			out = []string{one}
		}
	}
	return out
}
