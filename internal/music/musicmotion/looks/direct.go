package looks

// What the kit sees to in every film, whatever the model answered: the figure is who it is about, what it does follows the line, each set has
// only what belongs in it, and what comes back changes. A scene the person changed is left as it is.

import (
	"fmt"
	"slices"
	"strings"
)

// What a scene brings: the figure and one thing, or two things; the thread and an ending never add to that.
const mostObjects = 2

// verbs are the words of a line that say what the figure does.
var verbs = words(map[string]string{
	"walk walking walks ando andar anda camino caminar caminando voy vuelvo llego llegar llega": "walk", "run running runs corro correr corre corriendo": "run",
	"dance dancing danced dances bailar bailo baila bailas bailando": "dance-1", "sleep sleeping asleep duermo dormir duerme durmiendo": "sleep",
	"cry crying lloro llorar llora llorando": "cry", "laugh laughing reír río ríe reímos riendo": "laugh", "sing singing sings canto cantar canta cantando": "sing",
	"wait waiting espero esperar espera esperando": "wait", "look looking miro mirar mira": "look-around", "search searching busco buscar busca buscando": "search",
	"think thinking remember pienso pensar recuerdo recordar": "think", "write writing escribo escribir escribe escribiendo": "write",
	"read reading leo leer lee leyendo": "read", "hug embrace abrazo abrazar abraza abrázame": "hug", "goodbye adiós despedida": "goodbye",
	"jump jumping salto saltar salta saltando": "jump", "sit sitting sentado sentada sentarse": "sitting", "open opening abro abrir abre": "open-door",
})

// usedNames are the words of a line that name something the figure knows how to use: it uses it, whatever else the line says.
var usedNames = words(map[string]string{"piano pianos": "piano", "guitar guitars guitarra guitarras": "guitar", "bed beds cama camas": "bed",
	"door doors puerta puertas": "door", "book books libro libros": "book", "drum drums tambor tambores": "drum", "umbrella umbrellas paraguas": "umbrella"})

// use is what the figure does with each; an umbrella is only held, and it goes on with what it does.
var use = map[string]string{"piano": "piano", "guitar": "guitar-standing", "bed": "sleep", "door": "open-door", "book": "read", "drum": "drum"}

// things are the words that only suggest what it does.
var things = words(map[string]string{"sky cielo arriba": "look-up", "cold frío": "cold"})

// articles before "recuerdo" make it a memory, not somebody remembering.
var articles = []string{"un", "el", "cada", "mi", "tu", "su", "ese", "este", "aquel", "del", "al", "cualquier", "otro", "ningún"}

// shutEyes says whether a line is about closing the eyes: the figure lies down or bows its head.
func shutEyes(said []string) bool {
	eyes, shut := false, false
	for _, w := range said {
		eyes = eyes || w == "eyes" || w == "ojos"
		shut = shut || slices.Contains([]string{"close", "closed", "closing", "shut", "cierro", "cierra", "cierras", "cerrar", "cerrados", "cerrando"}, w)
	}
	return eyes && shut
}

// instead is what the figure does where it cannot do what the line says.
var instead = map[string]string{"sitting": "think", "piano": "sing", "drum": "dance-2", "write": "think", "read": "think", "open-door": "walk",
	"guitar-standing": "sing"}

// verbOf is what a verb of the line says the figure does, where it can be done.
func verbOf(set string, said []string) string {
	d := ""
	if shutEyes(said) {
		d = "sleep"
	}
	for i, w := range said {
		if d != "" {
			break
		}
		if w == "recuerdo" && i > 0 && slices.Contains(articles, said[i-1]) {
			continue
		}
		d = verbs[w]
	}
	if d == "" || canDo(set, d) {
		return d
	}
	if d == "sleep" {
		if set == "field" || set == "beach" || set == "snow" {
			return "lie-down"
		}
		return "think"
	}
	return instead[d]
}

// namedIn is the first thing of the line that the figure uses and the set admits; empty when there is none.
func namedIn(set string, said []string) string {
	for _, w := range said {
		if piece := usedNames[w]; piece != "" && slices.Contains(setOf(set).Admits, piece) {
			return piece
		}
	}
	return ""
}

// verseDoes is what the line says the figure does in a set, by naming something it uses or by a verb; empty when it says nothing.
func verseDoes(set string, said []string) string {
	piece, verb := namedIn(set, said), verbOf(set, said)
	switch {
	case piece == "umbrella": // held while it does what the line says, or while it walks with it
		if verb == "" || len(gestureOf(verb).Uses) > 0 || family(verb) == "lie" || verb == "sleep" {
			return "walk-slow"
		}
		return verb
	case piece != "":
		return use[piece]
	}
	for _, w := range said {
		if verb == "" && things[w] != "" && canDo(set, things[w]) {
			return things[w]
		}
	}
	return verb
}

// family is what two movements that look alike share: two scenes in a row are not of the same one.
func family(does string) string {
	switch does {
	case "walk", "walk-slow", "walk-happy", "walk-tired":
		return "walk"
	case "dance-1", "dance-2", "dance-3":
		return "dance"
	case "guitar-standing", "guitar-sitting":
		return "guitar"
	case "sleep", "lie-down":
		return "lie"
	case "sitting", "sit-down":
		return "sit"
	}
	return does
}

// variants are another way of doing what two lines in a row ask for.
var variants = map[string]string{"guitar-standing": "guitar-sitting", "guitar-sitting": "guitar-standing", "walk": "walk-happy", "walk-slow": "walk-tired",
	"walk-happy": "walk", "walk-tired": "walk-slow", "dance-1": "dance-2", "dance-2": "dance-3", "dance-3": "dance-1", "sitting": "sit-down", "sit-down": "sitting"}

// looking are the movements of a figure that only looks: one scene in five at most has one of them.
func looking(does string) bool { return does == "look-around" || does == "look-up" }

// around is what stands about a scene: what the figure does before and what it is already set to do after.
type around struct {
	before, after string
	// again is what it did the first time a chorus that comes back was seen.
	again string
}

// pickDoes is what the figure of a scene does when its line says nothing: what the model chose, when it is something of the set, else the next of
// what the set offers. It is not of the family of the scene before nor of the one after, it dances only where there is rhythm, and where nobody
// sings it does not sing either.
func pickDoes(s PlanScene, said []string, by around, rhythm bool, k int) string {
	offers := setOf(s.Set).Does
	fits := func(d string) bool {
		return d != "" && canDo(s.Set, d) && family(d) != family(by.before) && family(d) != family(by.after) && d != by.again &&
			(rhythm || family(d) != "dance") && (len(s.Lines) > 0 || d != "sing")
	}
	if slices.Contains(offers, s.Does) && fits(s.Does) {
		return s.Does
	}
	for i := range offers {
		if d := offers[(k+i)%len(offers)]; fits(d) {
			return d
		}
	}
	for _, d := range []string{"walk", "walk-slow", "wave"} {
		if fits(d) {
			return d
		}
	}
	return "turn"
}

// hasRhythm says whether a figure may dance in a scene: in a chorus, or in a song fast enough.
func hasRhythm(s PlanScene, bpm float64) bool {
	section := strings.ToLower(s.Section)
	return bpm >= 100 || strings.Contains(section, "chorus") || strings.Contains(section, "estribillo")
}

// askedDoes is what the lines ask of the figure, scene by scene: one scene in five at most only looks, and two in a row are not asked the same when
// there is another way of doing it.
func askedDoes(p *Plan, in []bool, fixed map[int]bool) []string {
	n, looks, read := len(p.Scenes), 0, lyricOf(p.Scenes)
	out := make([]string, n)
	for i, s := range p.Scenes {
		if fixed[i] && in[i] || fixed[i] && slices.Contains(s.Objects, Figure) {
			out[i] = s.Does
			if looking(s.Does) {
				looks++
			}
		}
	}
	for i, s := range p.Scenes {
		if fixed[i] || !in[i] {
			continue
		}
		said := read.words(s.Text())
		d := verseDoes(s.Set, said)
		if looking(d) {
			if (looks+1)*5 > n {
				continue
			}
			looks++
		}
		if d != "" && i > 0 && family(d) == family(out[i-1]) {
			if v := variants[d]; v != "" && canDo(s.Set, v) {
				d = v
			}
		}
		out[i] = d
	}
	return out
}

// used are the pieces a figure would leave what it does to use (sets.js USES).
var usable = []string{"bed", "piano", "chair", "door", "table", "drum", "guitar", "book"}

// keep is what of its objects a scene may bring: what its set admits, one symbol at most, nothing that the figure holds already or that would
// have it do something else. It also says what the set does not admit.
func keep(s PlanScene, objects []string, does string) (out, strangers []string) {
	admits := setOf(s.Set).Admits
	symbol := false
	for _, o := range objects {
		switch {
		case o == Figure || slices.Contains(out, o):
		case !slices.Contains(admits, o):
			strangers = append(strangers, o)
		case does != "" && (slices.Contains(gestureOf(does).Uses, o) || slices.Contains(usable, o)):
		case slices.Contains(tables.Symbols, o) && symbol:
		default:
			symbol = symbol || slices.Contains(tables.Symbols, o)
			out = append(out, o)
		}
	}
	return out, strangers
}

// whoIsIn decides in which scenes the figure is: those the model put it in, the first, the last and every one where nobody sings, never two in a
// row without it and in two of every three at least.
func whoIsIn(p *Plan, fixed map[int]bool) []bool {
	n, read := len(p.Scenes), lyricOf(p.Scenes)
	in := make([]bool, n)
	count := 0
	add := func(i int) {
		if !in[i] && !fixed[i] {
			in[i] = true
			count++
		}
	}
	for i, s := range p.Scenes {
		if slices.Contains(s.Objects, Figure) {
			in[i] = true
			count++
		}
	}
	add(0)
	add(n - 1)
	for i, s := range p.Scenes {
		if verseDoes(s.Set, read.words(s.Text())) != "" {
			add(i)
		}
	}
	for i, s := range p.Scenes {
		if len(s.Lines) == 0 {
			add(i)
		}
	}
	for i := 1; i < n; i++ {
		if !in[i] && !in[i-1] {
			if fixed[i] {
				add(i - 1)
			} else {
				add(i)
			}
		}
	}
	// then every third scene of those left, and then any
	for step := 3; step >= 1; step-- {
		for i := 1; i < n && count*3 < n*2; i += step {
			add(i)
		}
	}
	return in
}

// silentShots push in on the figure where nobody sings.
var silentShots = []string{"close", "travelling", "low"}

// direct sees to all of it, scene by scene. say tells what an answer of the model broke and was put right here.
func direct(p *Plan, fixed map[int]bool, bpm float64, say func(scene int, format string, args ...any)) {
	if len(p.Scenes) == 0 {
		return
	}
	n, read := len(p.Scenes), lyricOf(p.Scenes)
	in := whoIsIn(p, fixed)
	asked := askedDoes(p, in, fixed)
	// chosen is what the figure of a scene with no line asking does: what stands about it is what is before and what is already asked after it
	chosen := func(i int, s PlanScene, said []string, before, again string) string {
		by := around{before: before, again: again}
		if i+1 < n {
			by.after = asked[i+1]
		}
		return pickDoes(s, said, by, hasRhythm(s, bpm), i)
	}
	for i := range p.Scenes {
		s := &p.Scenes[i]
		if fixed[i] {
			continue
		}
		var before PlanScene
		if i > 0 {
			before = p.Scenes[i-1]
		}
		said := read.words(s.Text())
		again := s.Repeats >= 0 && s.Repeats < i // a chorus that comes back: nothing more, another shot and another movement
		var first PlanScene
		if again {
			first = p.Scenes[s.Repeats]
			s.Objects, s.Word, s.Metaphor, s.Does, s.Pair = slices.Clone(first.Objects), first.Word, first.Metaphor, first.Does, first.Pair
		}
		does := ""
		if in[i] {
			if does = asked[i]; does == "" {
				if again {
					s.Does = ""
				}
				does = chosen(i, *s, said, before.Does, first.Does)
			}
		} else {
			s.Pair = false
		}
		// what the line names is brought: the umbrella it holds, and the thing its movement takes is drawn with it
		if piece := namedIn(s.Set, said); in[i] && piece == "umbrella" {
			s.Objects = append([]string{piece}, slices.DeleteFunc(s.Objects, func(o string) bool { return o == piece })...)
		}
		objects, strangers := keep(*s, s.Objects, does)
		if len(strangers) > 0 && s.By == ByModel && s.Repeats < 0 {
			say(i, "the %s does not admit %s", s.Set, strings.Join(strangers, ", "))
		}
		room := mostObjects
		if in[i] {
			room--
		}
		// the thread begins and ends the story, where it belongs
		if (i == 0 || i == n-1) && !slices.Contains(objects, p.Thread) {
			if got, _ := keep(*s, []string{p.Thread}, does); len(got) == 1 {
				objects = append(got, objects...)
			}
		}
		// the thing of a word of the line comes first, the one the model chose before any other: it is what the scene is about
		for _, w := range append([]string{s.Word}, said...) {
			if d := drawingOf(p.Look, w); d != "" && slices.Contains(said, w) && slices.Contains(objects, d) {
				objects = append([]string{d}, slices.DeleteFunc(objects, func(o string) bool { return o == d })...)
				break
			}
		}
		// the same thing is not the main one of two scenes in a row
		if main := mainThing(before); main != "" && !again && len(objects) > 1 && objects[0] == main {
			objects[0], objects[1] = objects[1], objects[0]
		}
		if len(objects) > room {
			objects = objects[:room]
		}
		// with nothing of its own to show, the scene is the figure's: the camera does not go to look at what the set has
		if len(objects) == 0 && !in[i] {
			in[i], does = true, verseDoes(s.Set, said)
			if does == "" || looking(does) {
				does = chosen(i, *s, said, before.Does, first.Does)
			}
		}
		if in[i] {
			objects = append([]string{Figure}, objects...)
		}
		s.Objects, s.Does = objects, does
		s.Acts = verseActs(p.Look, objects, said, read.language(s.Text()))

		// the shot: not that of the scene before nor of one the person fixed after it; where nobody sings the camera goes forward
		next := ""
		if i+1 < n && fixed[i+1] {
			next = p.Scenes[i+1].Shot
		}
		taken := func(shot string) bool { return shot == before.Shot || shot == next || again && shot == first.Shot }
		want := s.Shot
		if again {
			want = nextShot(first.Shot)
		}
		if len(s.Lines) == 0 {
			want = silentShots[i%len(silentShots)]
			for k := 1; taken(want) && k < len(silentShots); k++ {
				want = silentShots[(i+k)%len(silentShots)]
			}
		}
		for k := 0; (!slices.Contains(Shots, want) || taken(want)) && k < len(Shots); k++ {
			if !slices.Contains(Shots, want) {
				want = Shots[0]
			} else {
				want = nextShot(want)
			}
		}
		s.Shot = want
		s.Join = "window" // every scene here stands in a set, and there a window is the only join

		// the large word is the thing of something the scene shows
		if s.Word == "" || !slices.Contains(said, s.Word) || !standsFor(p.Look, *s) {
			s.Word = ""
			for _, w := range said {
				if probe := (PlanScene{Objects: objects, Does: does, Word: w}); standsFor(p.Look, probe) {
					s.Word = w
					break
				}
			}
		}
		if missing := unbrought(p.Look, *s); len(missing) > 0 || s.Metaphor == "" {
			if s.By == ByModel && s.Repeats < 0 && len(missing) > 0 {
				say(i, "its metaphor names %s, which it does not bring", strings.Join(missing, ", "))
			}
			s.Metaphor = telling(*s)
		}
	}
}

// telling is what is said of a scene when nobody else says it well.
func telling(s PlanScene) string {
	var rest []string
	for _, o := range s.Objects {
		if o != Figure {
			rest = append(rest, "the "+o)
		}
	}
	if s.Does == "" {
		return strings.Join(rest, " and ")
	}
	out := fmt.Sprintf("the figure (%s)", s.Does)
	if len(rest) > 0 {
		out += " with " + strings.Join(rest, " and ")
	}
	return out
}

// mainThing is the first object of a scene that is not the figure.
func mainThing(s PlanScene) string {
	for _, o := range s.Objects {
		if o != Figure {
			return o
		}
	}
	return ""
}

func joins(join string, objects []string) bool {
	for _, j := range tables.Joins {
		if j.Name == join {
			return j.Needs == "" || slices.Contains(objects, j.Needs)
		}
	}
	return false
}
