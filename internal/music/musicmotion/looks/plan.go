package looks

// The plan of a film: before any scene is written, one question to the model gives each scene its metaphor, its objects, its large word, its shot and
// its join, and the film a place, an object that comes back and an ending that answers the beginning. What breaks a rule is asked again, up to three
// times, and then repaired here. With no model the same repairs write the whole plan.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Shots are the shots of a scene, in the order they follow one another when nothing says.
var Shots = namesOf(tables.Shots, func(n named) string { return n.Name })

// Who decided a scene of a plan.
const (
	ByModel  = "model"
	ByRule   = "rule"
	ByPerson = "person" // the person changed what it shows
)

// PlanScene is what one scene shows.
type PlanScene struct {
	FilmScene
	Metaphor string `json:"metaphor"`
	// Objects are what the scene brings, the figure first when it is in it; the rest is the set's.
	Objects []string `json:"objects"`
	// Word is the word written large, the one the main object stands for; empty for none.
	Word string `json:"word,omitempty"`
	Shot string `json:"shot"`
	Join string `json:"join"`
	By   string `json:"by"`
	// Does is what the figure does, when the scene has one: it is then the main object. Pair says there are two of it.
	Does string `json:"does,omitempty"`
	Pair bool   `json:"pair,omitempty"`
	// Acts is what pieces of the scene do, by piece (ActsOf); a piece not named moves as it always does.
	Acts map[string]string `json:"acts,omitempty"`
	// Says is what the person wrote to be read in place of what is sung: absent, what is sung; empty, nothing (Read).
	Says *string `json:"text,omitempty"`
	// Lettering is how the letter of this scene looks, over that of the film.
	Lettering *Lettering `json:"lettering,omitempty"`
	// Set is the place the scene stands in (Sets) and Light how it is lit (Lights): the same for every scene of a part of the song.
	Set   string `json:"set,omitempty"`
	Light string `json:"light,omitempty"`
}

// Plan is the plan of a film (film_plan).
type Plan struct {
	Version int         `json:"version"`
	Look    string      `json:"look"`
	Story   string      `json:"story,omitempty"`
	Place   string      `json:"place,omitempty"`
	Thread  string      `json:"thread"` // the object that comes back
	Scenes  []PlanScene `json:"scenes"`
	// Places are where the song happens, part by part: two to four.
	Places []Place `json:"places,omitempty"`
	// Letter false draws no words; the texts are kept, so that the letter can come back.
	Letter *bool `json:"letter,omitempty"`
	// Lettering is how the letter of the film looks.
	Lettering *Lettering `json:"lettering,omitempty"`
	// Unsung are the written lines that are not heard in the song: the film does not show them.
	Unsung []string `json:"unsung,omitempty"`
	// Moves are the movements of the person that scenes do, by what does says ("mine:<id>"): the film's own copy of each.
	Moves map[string]Move `json:"moves,omitempty"`
	// Bare draws the film with the room of its letter and nothing written in it, for a copy that writes the letter itself. It is not kept.
	Bare bool `json:"-"`
	// BareWord keeps the large words of a bare film: they are part of the drawing, not of the letter a copy writes.
	BareWord bool `json:"-"`
}

// UnmarshalJSON reads a plan. What an older plan says and means nothing now is read as what it means: the joins by a house and by a clock,
// which do nothing in a set, as a window; and "chorus" as who thought the scene, which is who thought the one it repeats.
func (p *Plan) UnmarshalJSON(raw []byte) error {
	type plain Plan
	if err := json.Unmarshal(raw, (*plain)(p)); err != nil {
		return err
	}
	for i := range p.Scenes {
		if j := p.Scenes[i].Join; j == "portal" || j == "stretch" {
			p.Scenes[i].Join = "window"
		}
		if s := &p.Scenes[i]; s.By == "chorus" {
			s.By = ByRule
			if s.Repeats >= 0 && s.Repeats < i {
				s.By = p.Scenes[s.Repeats].By
			}
		}
	}
	return nil
}

// PlanVersion is the format of a plan.
const PlanVersion = 1

// PlanInput is what a plan is made from.
type PlanInput struct {
	Look   string
	Title  string
	Scenes []FilmScene
	// what the person said of the piece, as it reaches the script
	Prompt, World, Device, Hook string
	// Unsung are the written lines the song does not sing (Unsung of its map).
	Unsung []string
	// BPM is the tempo of the song: with rhythm the figure dances also outside a chorus.
	BPM float64
	// Fixed are the scenes the person changed, by their number from 0: they stay as they are and the rest fits them.
	Fixed map[int]PlanScene
}

// Asker is the model of the person: assist.Assistant is one.
type Asker interface {
	Ask(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// PlanReport is how a plan came to be.
type PlanReport struct {
	Asked    int      `json:"asked"` // scenes the model was asked for
	Answers  int      `json:"answers"`
	Faults   []string `json:"faults,omitempty"`   // what the first answer broke
	Repaired []string `json:"repaired,omitempty"` // what was still broken after the last one and the rules put right
}

type sceneAnswer struct {
	N        int      `json:"n"`
	Metaphor string   `json:"metaphor"`
	Objects  []string `json:"objects"`
	Word     string   `json:"word"`
	Shot     string   `json:"shot"`
	Join     string   `json:"join"`
	Does     string   `json:"does"`
	Pair     bool     `json:"pair"`
}

type planAnswer struct {
	Places []Place       `json:"places"`
	Story  string        `json:"story"`
	Place  string        `json:"place"`
	Thread string        `json:"thread"`
	Scenes []sceneAnswer `json:"scenes"`
}

// stopWords say nothing that can be drawn nor written large.
var stopWords = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(`a an and are as at be been but by can could did do does don't for from had has have he her here hers him his how i i'm i've i'll
		if in into is it its it's just like me my no nor not of off on or our out over she so some than that the their them then there these they this those through to
		too under until up us was we we're we've we'll were what when where which who why will with would you you're your all am any after before again
		el la los las un una unos unas y o u de del al en con por para que qué se me te nos mi mis tu tus su sus es son lo le les no ni si sí ya más muy como cuando
		donde cada este esta estos estas ese esa eso hay yo él ella sin sobre entre hasta desde pero porque`) {
		out[w] = true
	}
	return out
}()

// resolve is the name the look draws for an object the plan names; empty when it has nothing for it.
func resolve(look, object string) string {
	o := strings.ToLower(strings.TrimSpace(object))
	if o == "" {
		return ""
	}
	if found := Search(look, o, 1); len(found) > 0 {
		return found[0]
	}
	return ""
}

// spanish are the things of songs in Spanish and what stands for them: the search of the drawings only reads English.
var spanish = func() map[string]string {
	out := map[string]string{}
	for thing, list := range map[string]string{
		"house": "casa casas hogar", "lamp": "luz luces farola", "piano": "piano", "frame": "foto fotos fotografía imagen imágenes retrato cuadro recuerdo recuerdos",
		"clock": "reloj tiempo hora horas", "heart": "corazón corazones amor", "guitar": "guitarra guitarras", "window": "ventana ventanas", "door": "puerta puertas",
		"table": "mesa", "chair": "silla", "cup": "café taza", "building": "ciudad edificio", "path": "calle calles camino caminos carretera", "rain": "lluvia",
		"cloud": "cielo nube nubes viento", "moon": "luna noche noches", "sun": "sol día días amanecer", "star": "estrella estrellas", "tree": "árbol árboles",
		"record": "disco discos vinilo", "banknote": "billete billetes dinero", "coins": "moneda monedas", "coat": "abrigo abrigos",
		"mirror": "espejo espejos", "lantern": "farolillo farolillos linterna", "shoes": "zapato zapatos", "globe": "mundo planeta",
		"flower": "flor flores", "rose": "rosa rosas", "wave": "mar ola olas océano", "mountain": "montaña", "island": "isla", "fire": "fuego hoguera",
		"candle": "vela velas", "book": "libro libros historia historias cuento", "letter": "carta cartas mensaje mensajes palabra palabras", "page": "página verso versos papel",
		"note": "nota notas canción canciones acorde acordes música melodía", "microphone": "micrófono voz", "phone": "teléfono", "car": "coche", "train": "tren",
		"boat": "barco", "plane": "avión", "bicycle": "bici bicicleta", "key": "llave llaves", "lock": "candado", "suitcase": "maleta", "bird": "pájaro pájaros",
		"butterfly": "mariposa mariposas", "crown": "corona", "ring": "anillo", "balloon": "globo", "umbrella": "paraguas", "ladder": "escalera",
		"bridge": "puente", "bottle": "botella", "glass": "vaso copa", "bed": "cama sueño sueños", "leaf": "hoja hojas",
	} {
		for _, w := range strings.Fields(list) {
			out[w] = thing
		}
	}
	return out
}()

// drawingOf is the drawing a word of the lyric has of its own, which is stricter than a search: the thing by its name or its synonym, never by a
// tag, which would give a drawing to any abstract word.
func drawingOf(look, word string) string {
	if d := drawingAny(look, word); d != Figure { // the figure is decided by the plan, not found by a word
		return d
	}
	return ""
}

func drawingAny(look, word string) string {
	if stopWords[word] || len(word) < 3 {
		return ""
	}
	if english, ok := spanish[word]; ok {
		return resolve(look, english)
	}
	if look == Miniature {
		return resolve(look, word)
	}
	forms := []string{word}
	for _, end := range []string{"s", "es"} {
		if w, ok := strings.CutSuffix(word, end); ok && len(w) > 2 {
			forms = append(forms, w)
		}
	}
	for _, w := range forms {
		names := append([]string{w}, synonyms[w]...)
		for _, n := range Search(look, w, 8) {
			if slices.Contains(names, n) {
				return n
			}
		}
	}
	return ""
}

// commonThings are what a plan for the diagram may always draw from, besides what the words of the song find.
var commonThings = strings.Fields(`house window door chair bed table lamp key lock book letter page frame clock hourglass candle flame cup glass bottle umbrella
	suitcase bag phone radio microphone guitar piano note music headphones camera car train bus plane bicycle boat anchor road path bridge ladder fence
	building city tower church castle tent tree leaf flower plant seedling mountain wave beach island lighthouse sun moon star cloud rain storm snow wind
	droplet bird feather butterfly fish dog cat footsteps hand eye heart balloon gift crown ring mirror compass map flag bell bulb telescope armchair sofa
	desk bench mailbox envelope pencil ticket hat shoe glasses watch coin diamond rocket campfire`)

// Vocabulary is what a plan can name in a look: all the pieces of the miniature; for the diagram, what the search gives for the words of the song
// and for the commonest things.
func Vocabulary(look string, scenes []FilmScene) []string {
	if look == Miniature {
		return Pieces(Miniature)
	}
	out := Pieces(Diagram)
	add := func(n string) {
		if n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	read := lyricOf(scenes)
	for _, s := range scenes {
		for _, w := range read.words(s.Text()) {
			add(drawingOf(look, w))
		}
	}
	for _, w := range commonThings {
		add(resolve(look, w))
	}
	return out
}

// asked says whether the model is asked for a scene: not for a chorus that comes back nor for a part where nobody sings, except the first and the
// last, which are the beginning of the story and what answers it.
func asked(scenes []FilmScene, i int) bool {
	if i == 0 || i == len(scenes)-1 {
		return true
	}
	return len(scenes[i].Lines) > 0 && scenes[i].Repeats < 0
}

// MakePlan plans the film of a song. With no asker, the whole plan is by rule.
func MakePlan(ctx context.Context, in PlanInput, ask Asker) (Plan, PlanReport, error) {
	var report PlanReport
	if len(in.Scenes) == 0 {
		return Plan{}, report, fmt.Errorf("there are no scenes to plan")
	}
	if _, ok := Kits[in.Look]; !ok {
		return Plan{}, report, fmt.Errorf("there is no look %q", in.Look)
	}
	var wanted []int
	for i := range in.Scenes {
		if _, fixed := in.Fixed[i]; !fixed && asked(in.Scenes, i) {
			wanted = append(wanted, i)
		}
	}
	report.Asked = len(wanted)
	var got planAnswer
	answers := map[int]sceneAnswer{}
	if ask != nil {
		system := planSystem(in.Look)
		question := planQuestion(in, wanted)
		text := question
		for try := 0; try < 4; try++ {
			reply, err := ask.Ask(ctx, system, text, 600+160*len(wanted))
			if err != nil {
				if ctx.Err() != nil {
					return Plan{}, report, ctx.Err()
				}
				if try == 0 {
					return Plan{}, report, err
				}
				break
			}
			report.Answers++
			a, err := readAnswer(reply)
			if err != nil {
				text = question + "\n\nYour answer was not the JSON asked for (" + err.Error() + "). Answer with that JSON and nothing else."
				continue
			}
			if a.Story != "" {
				got.Story = a.Story
			}
			if len(a.Places) > 0 {
				got.Places = a.Places
			}
			if a.Place != "" {
				got.Place = a.Place
			}
			if a.Thread != "" {
				got.Thread = a.Thread
			}
			for _, s := range a.Scenes {
				answers[s.N-1] = s
			}
			_, faults := build(in, got, answers)
			if try == 0 {
				report.Faults = faults.list()
			}
			if len(faults) == 0 {
				break
			}
			have, _ := json.Marshal(got.Thread)
			text = question + "\n\nYour plan so far has the thread " + string(have) + " and broke these rules:\n- " + strings.Join(faults.list(), "\n- ") +
				"\nAnswer again with the same JSON, with \"scenes\" holding only the scenes named above (their \"n\" kept). Their neighbours stay as you had them:\n" + neighbours(answers, faults)
		}
	}
	plan, faults := build(in, got, answers)
	plan.Unsung = in.Unsung
	if ask != nil {
		report.Repaired = faults.list()
	}
	return plan, report, nil
}

func neighbours(answers map[int]sceneAnswer, faults faultList) string {
	var out []string
	seen := map[int]bool{}
	for _, f := range faults {
		for _, i := range []int{f.scene - 1, f.scene, f.scene + 1} {
			if a, ok := answers[i]; ok && !seen[i] && i >= 0 {
				seen[i] = true
				raw, _ := json.Marshal(a)
				out = append(out, string(raw))
			}
		}
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

func readAnswer(reply string) (planAnswer, error) {
	var a planAnswer
	from, to := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if from < 0 || to < from {
		return a, fmt.Errorf("there is no JSON in it")
	}
	if err := json.Unmarshal([]byte(reply[from:to+1]), &a); err != nil {
		return a, err
	}
	return a, nil
}

type fault struct {
	scene int // from 0; -1 for the film
	text  string
}

type faultList []fault

func (f faultList) list() []string {
	out := make([]string, 0, len(f))
	for _, x := range f {
		if x.scene < 0 {
			out = append(out, x.text)
		} else {
			out = append(out, fmt.Sprintf("scene %d: %s", x.scene+1, x.text))
		}
	}
	return out
}

// build makes the plan of a film from what was answered, keeping every rule: what an answer broke is put right and listed.
func build(in PlanInput, got planAnswer, answers map[int]sceneAnswer) (Plan, faultList) {
	var faults faultList
	n := len(in.Scenes)
	vocabulary := Vocabulary(in.Look, in.Scenes)
	film := func(format string, args ...any) { faults = append(faults, fault{-1, fmt.Sprintf(format, args...)}) }

	thread := resolve(in.Look, got.Thread)
	if thread == "" || thread == Figure {
		if got.Thread != "" {
			film("the thread %q cannot be drawn: take one from the list", got.Thread)
		} else {
			film("there is no thread: name the object that comes back")
		}
		thread = ruleThread(in, vocabulary)
	}
	if got.Place == "" {
		film("there is no place: say where the story happens")
	}
	p := Plan{Version: PlanVersion, Look: in.Look, Story: got.Story, Place: got.Place, Thread: thread, Scenes: make([]PlanScene, n)}

	fixed := map[int]bool{}
	for i, fs := range in.Scenes {
		if keptScene, ok := in.Fixed[i]; ok {
			keptScene.FilmScene = fs
			p.Scenes[i], fixed[i] = keptScene, true
			continue
		}
		s := PlanScene{FilmScene: fs, By: ByRule, Join: "window"}
		a, answered := answers[i]
		say := func(format string, args ...any) {
			faults = append(faults, fault{i, fmt.Sprintf(format, args...)})
		}
		switch {
		case fs.Repeats >= 0 && fs.Repeats < i && !asked(in.Scenes, i):
			s.By, s.Join = p.Scenes[fs.Repeats].By, p.Scenes[fs.Repeats].Join
		case asked(in.Scenes, i) && answered:
			s.By, s.Metaphor, s.Word, s.Shot, s.Join = ByModel, strings.TrimSpace(a.Metaphor), strings.Join(plainWords(a.Word), " "), a.Shot, a.Join
			s.Does, s.Pair = strings.ToLower(strings.TrimSpace(a.Does)), a.Pair
			var unknown []string
			for _, o := range a.Objects {
				if r := resolve(in.Look, o); r == "" {
					unknown = append(unknown, o)
				} else if !slices.Contains(s.Objects, r) {
					s.Objects = append(s.Objects, r)
				}
			}
			if len(unknown) > 0 {
				say("these cannot be drawn: %s", strings.Join(unknown, ", "))
			}
			if len(a.Objects) > 3 {
				say("more than three objects")
			}
			if s.Word != "" && (!slices.Contains(plainWords(fs.Text()), s.Word) || stopWords[s.Word]) {
				say("%q is not a word of the line that can be written large", s.Word)
				s.Word = ""
			}
			if !slices.Contains(Shots, s.Shot) {
				say("%q is not a shot", s.Shot)
			} else if i > 0 && s.Shot == p.Scenes[i-1].Shot {
				say("the shot %q is the one of the scene before", s.Shot)
			}
			if s.Join != "" && s.Join != "window" && !joins(s.Join, s.Objects) {
				say("the join %q cannot be done with its objects (portal needs a house, stretch a clock)", s.Join)
			}
		case asked(in.Scenes, i):
			if len(answers) > 0 {
				say("it is missing")
			}
			for _, w := range lyricOf(in.Scenes).words(fs.Text()) {
				if d := drawingOf(in.Look, w); d != "" && !slices.Contains(s.Objects, d) {
					s.Objects = append(s.Objects, d)
				}
			}
		}
		p.Scenes[i] = s
	}
	places(&p, got.Places, func(format string, args ...any) {
		if len(answers) > 0 {
			faults = append(faults, fault{-1, fmt.Sprintf(format, args...)})
		}
	})
	for i, keptScene := range in.Fixed {
		if i < n {
			p.Scenes[i].Set, p.Scenes[i].Light = keptScene.Set, keptScene.Light
		}
	}
	direct(&p, fixed, in.BPM, func(scene int, format string, args ...any) {
		if len(answers) > 0 {
			faults = append(faults, fault{scene, fmt.Sprintf(format, args...)})
		}
	})
	return p, faults
}

func nextShot(shot string) string { return Shots[(slices.Index(Shots, shot)+1)%len(Shots)] }

// standsFor says whether the large word of a scene is what something it shows stands for: the thing of the word, or, for a figure, what it does
// or holds.
func standsFor(look string, s PlanScene) bool {
	if d := drawingOf(look, s.Word); d != "" && slices.Contains(s.Objects, d) {
		return true
	}
	if !slices.Contains(s.Objects, Figure) {
		return false
	}
	return verbs[s.Word] == s.Does && s.Does != "" || slices.Contains(gestureOf(s.Does).Uses, drawingOf(look, s.Word))
}

// unbrought are the pieces the metaphor of a scene names and the scene does not have.
func unbrought(look string, s PlanScene) []string {
	var out []string
	names := Pieces(look)
	names = append(names, s.Objects...)
	brought := func(n string) bool {
		return slices.Contains(s.Objects, n) || slices.Contains(gestureOf(s.Does).Uses, n)
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(s.Metaphor), func(r rune) bool { return (r < 'a' || r > 'z') && r != '-' }) {
		for _, form := range []string{w, strings.TrimSuffix(w, "s"), strings.TrimSuffix(w, "es")} {
			if form != Figure && slices.Contains(names, form) {
				if !brought(form) && !brought(w) && !slices.Contains(out, form) {
					out = append(out, form)
				}
				break
			}
		}
	}
	return out
}

// ruleThread is the object that comes back when nobody chose it: the drawing of the word of the song that is sung the most.
func ruleThread(in PlanInput, vocabulary []string) string {
	count := map[string]int{}
	best := ""
	read := lyricOf(in.Scenes)
	for _, s := range in.Scenes {
		for _, w := range read.words(s.Text()) {
			if d := drawingOf(in.Look, w); d != "" {
				count[d]++
				if best == "" || count[d] > count[best] {
					best = d
				}
			}
		}
	}
	if best == "" {
		best = "window"
		if !slices.Contains(vocabulary, best) {
			best = vocabulary[0]
		}
	}
	return best
}

// Check says what a plan breaks, as one edited by a person: empty when it can be drawn.
func (p Plan) Check() []string {
	var out []string
	if p.Lettering != nil {
		for _, problem := range p.Lettering.problems(p.Look) {
			out = append(out, "lettering: "+problem)
		}
	}
	for i, s := range p.Scenes {
		say := func(format string, args ...any) {
			out = append(out, fmt.Sprintf("scene %d: "+format, append([]any{i + 1}, args...)...))
		}
		if s.Lettering != nil {
			for _, problem := range s.Lettering.problems(p.Look) {
				say("%s", problem)
			}
		}
		for _, problem := range p.Lettering.over(s.Lettering).unread(p.Look, s.Light) {
			say("%s", problem)
		}
		if problem := s.TextProblem(); problem != "" {
			say("%s", problem)
		}
		if len(s.Objects) < 1 || len(s.Objects) > 6 {
			say("it takes 1 to 6 objects, it has %d", len(s.Objects))
		}
		for _, o := range s.Objects {
			if resolve(p.Look, o) != o {
				say("%q is not drawn by the %s look", o, p.Look)
			}
		}
		if k := slices.Index(s.Objects, Figure); k > 0 {
			say("the figure is the main object where it is")
		} else if k == 0 && IsMine(s.Does) {
			if m, ok := p.Moves[s.Does]; !ok || !m.drawable() {
				say("there is no movement %q", s.Does)
			}
		} else if k == 0 && gestureOf(s.Does).Name == "" {
			say("the figure cannot %q", s.Does)
		}
		if s.Word != "" && !slices.Contains(plainWords(s.ReadText()), s.Word) {
			say("%q is not a word of what is read in it", s.Word)
		}
		if len(s.Acts) > mostActs {
			say("at most %d pieces act", mostActs)
		}
		for _, piece := range slices.Sorted(maps.Keys(s.Acts)) {
			switch {
			case piece == Figure:
				say("what the figure does is said in does")
			case !slices.Contains(s.Objects, piece):
				say("it brings no %s", piece)
			case !slices.Contains(ActsOf(piece), s.Acts[piece]):
				say("a %s cannot do %q: it can do %s", piece, s.Acts[piece], strings.Join(ActsOf(piece), ", "))
			}
		}
		if s.Set != "" && !slices.Contains(Sets, s.Set) {
			say("%q is not a set: %s", s.Set, strings.Join(Sets, ", "))
		}
		if s.Light != "" && !slices.Contains(Lights, s.Light) {
			say("%q is not a light: %s", s.Light, strings.Join(Lights, ", "))
		}
		if !slices.Contains(Shots, s.Shot) {
			say("%q is not a shot", s.Shot)
		}
		if i > 0 && s.Shot == p.Scenes[i-1].Shot {
			say("its shot is that of the scene before")
		}
		if s.Join != "window" && !joins(s.Join, s.Objects) {
			say("the join %q cannot be done", s.Join)
		}
	}
	return out
}

func planSystem(look string) string {
	what := madeOf(look)
	return "You plan a music video drawn as " + what + `. You do not draw it: you decide what each scene shows. Answer with one JSON object and nothing else:
{"places": [{"part": "verse", "set": "room", "light": "night"}, {"part": "chorus", "set": "street", "light": "rain"}], "story": "one or two sentences", "place": "where it all happens", "thread": "one object of the list", "scenes": [{"n": 1, "metaphor": "one short sentence of what is seen, made of the objects", "objects": ["main", "second", "third"], "word": "a word of the line, or empty", "shot": "close", "join": "window", "does": "", "pair": false}]}

Rules:
- "places": where the song happens, one for each part of it (the parts are in brackets in the list of scenes). Sets: ` + strings.Join(Sets, ", ") + ` (table is bare: toys on a wooden table). Lights: ` + strings.Join(Lights, ", ") + `. Two to four different sets in the song; the verse in one, the chorus in another. Choose them for what the words say, and a light that changes the mood between parts. The figure uses what is there: in a room it can lie on the bed or open the door, in a studio play the piano.
- The film tells something: it happens in a few places, one object (the thread) comes back through it, and the last scene answers the first. The thread is in the first and in the last scene and elsewhere only where it has something to do.
- "objects": 1 to 3, only names from the list, written exactly. One good object is better than three odd ones. Only what belongs in the set of the scene: no bed, table or candle in the street; no cloud, moon, tree or bridge in a room. What each set admits:
` + admitsText() + `
- "word": the word of the line that is written large: the one an object of the scene is the thing of, or that anybody would tie to it at once (a heart for love, a clock for time). A record is not a bottle and a banknote is not a table: when no object is the thing of a word of the line, leave it empty.
- "metaphor": name in it only the objects of that scene.
- People: only "figure", a wooden mannequin with no face, the protagonist of the film: put it first in the objects of most scenes. "does" is what it does, the one that goes with the line (dancing is dancing, walking is walking): ` + strings.Join(Does(), ", ") + `. What it holds or sits on by doing it (guitar, piano, drum, book, suitcase, door, table, chair) is not listed again. "pair" true when the line is of two (you and I): there are two figures.
- "shot": one of close (ends very near the main object), travelling (goes along a row to the main one), low (at table level, the main one huge), reveal (from a detail to everything), orbit (round the main one), pair (two come together or part), overhead (from above down), crossing (one goes across in front). Never the same shot in two scenes in a row.
- "join": window.
- Answer for every scene asked, with its number "n". "metaphor", "story" and "place" in English.`
}

func planQuestion(in PlanInput, wanted []int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Song: %s\n", in.Title)
	for _, x := range [][2]string{{"What the person asks of it", in.Prompt}, {"World", in.World}, {"Device", in.Device}, {"Hook", in.Hook}} {
		if x[1] != "" {
			fmt.Fprintf(&b, "%s: %s\n", x[0], x[1])
		}
	}
	fmt.Fprintf(&b, "\nThe objects there are: %s\n\nThe whole film, %d scenes. Plan the ones marked *; the others are a chorus that comes back or a part with no voice, and follow by themselves.\n",
		strings.Join(Vocabulary(in.Look, in.Scenes), ", "), len(in.Scenes))
	if len(in.Fixed) > 0 {
		b.WriteString("Scenes marked = are already decided by the person: leave them out of your answer and make the rest fit them.\n")
	}
	for i, s := range in.Scenes {
		mark, text := " ", "(nobody sings)"
		if slices.Contains(wanted, i) {
			mark = "*"
		}
		if t := s.Text(); t != "" {
			text = `"` + t + `"`
		}
		if kept, ok := in.Fixed[i]; ok {
			mark = "="
			text += fmt.Sprintf(" -> %s, %s: %s (shot %s)", kept.Set, kept.Light, strings.Join(kept.Objects, ", "), kept.Shot)
		}
		again := ""
		if s.Repeats >= 0 {
			again = fmt.Sprintf(" (as scene %d)", s.Repeats+1)
		}
		fmt.Fprintf(&b, "%s %d. [%s] %.1f s: %s%s\n", mark, i+1, s.Section, s.End-s.Start, text, again)
	}
	return b.String()
}

// Sets are the places a scene can stand in (sets.js lays them out) and Lights how they are lit.
var (
	Sets   = namesOf(tables.Sets, func(s setTable) string { return s.Name })
	Lights = namesOf(tables.Lights, func(n named) string { return n.Name })
)

// admitsText is what each set admits, for the question of the plan.
func admitsText() string {
	var out []string
	for _, s := range tables.Sets {
		out = append(out, "  "+s.Name+": "+strings.Join(s.Admits, ", "))
	}
	return strings.Join(out, "\n")
}

// Place is where a part of the song happens.
type Place struct {
	Part  string `json:"part"` // verse, chorus, bridge, intro or outro
	Set   string `json:"set"`
	Light string `json:"light"`
}

// partOf is the part of a song a section tag names.
func partOf(tag string) string {
	t := strings.ToLower(tag)
	switch {
	case chorus(t):
		return "chorus"
	case strings.Contains(t, "bridge") || strings.Contains(t, "puente") || strings.Contains(t, "solo"):
		return "bridge"
	case strings.Contains(t, "outro") || strings.Contains(t, "final"):
		return "outro"
	case strings.Contains(t, "intro"):
		return "intro"
	}
	return "verse"
}

// what the words of a song say of where and in what light it happens
var setWords = words(map[string]string{
	"street road city lane lights calle ciudad camino carretera luces farola":         "street",
	"room home house bed window casa habitación cama ventana rincón cocina":           "room",
	"piano song guitar music studio canción canciones guitarra estudio música versos": "studio",
	"field tree flower garden river forest campo árbol flor flores jardín río bosque": "field",
	"sea beach wave sand ocean mar playa ola arena barco":                             "beach",
	"snow winter cold frost nieve invierno frío hielo":                                "snow",
	"stage dance crowd show escenario baile bailar público":                           "stage",
})

var lightWords = words(map[string]string{
	"night moon stars dark noche luna estrellas oscuro sombra":    "night",
	"rain storm wet tears lluvia llueve tormenta lágrimas llorar": "rain",
	"dawn morning sunrise amanecer mañana alba aurora":            "dawn",
})

// places gives every scene its set and light by the part of the song it is in: what the model chose where it serves, and by the words
// otherwise, with two to four sets in the song.
func places(p *Plan, chosen []Place, say func(format string, args ...any)) {
	parts := make([]string, len(p.Scenes))
	tagged := slices.ContainsFunc(p.Scenes, func(s PlanScene) bool { return s.Section != "" })
	for i, s := range p.Scenes {
		switch {
		case tagged:
			parts[i] = partOf(s.Section)
		case s.Repeats >= 0 || (len(p.Scenes) > 3 && (i*4/len(p.Scenes))%2 == 1):
			parts[i] = "chorus" // with no tags, the song in four: a verse, a chorus, a verse, a chorus
		default:
			parts[i] = "verse"
		}
	}
	read, sung := lyricOf(p.Scenes), map[string][]string{}
	var order []string
	for i, s := range p.Scenes {
		if !slices.Contains(order, parts[i]) {
			order = append(order, parts[i])
		}
		sung[parts[i]] = append(sung[parts[i]], read.words(s.Text())...)
	}
	said := func(part string, table map[string]string) string {
		count, best := map[string]int{}, ""
		for _, w := range sung[part] {
			if v := table[w]; v != "" {
				count[v]++
				if best == "" || count[v] > count[best] {
					best = v
				}
			}
		}
		return best
	}
	got := map[string]Place{}
	for _, c := range chosen {
		part := partOf(c.Part)
		if !slices.Contains(Sets, c.Set) || !slices.Contains(Lights, c.Light) {
			say("%q in %q light is not a place: the sets are %s and the lights %s", c.Set, c.Light, strings.Join(Sets, ", "), strings.Join(Lights, ", "))
			continue
		}
		got[part] = Place{part, c.Set, c.Light}
	}
	used := func() []string {
		var out []string
		for _, part := range order {
			if pl, ok := got[part]; ok && !slices.Contains(out, pl.Set) {
				out = append(out, pl.Set)
			}
		}
		return out
	}
	for k, part := range order {
		pl, ok := got[part]
		if !ok {
			// the bridge and the ends stay where the verse is, unless the words take them elsewhere
			if part != "verse" && part != "chorus" {
				if v, has := got["verse"]; has {
					got[part] = Place{part, v.Set, v.Light}
					continue
				}
			}
			pl = Place{Part: part, Set: said(part, setWords), Light: said(part, lightWords)}
			if pl.Set == "" || slices.Contains(used(), pl.Set) {
				for _, s := range []string{pl.Set, []string{"room", "street", "field", "studio"}[k%4], "room", "street", "field", "studio"} {
					if s != "" && !slices.Contains(used(), s) {
						pl.Set = s
						break
					}
				}
			}
			if pl.Light == "" {
				pl.Light = []string{"day", "night", "dawn", "rain"}[k%4]
			}
			got[part] = pl
		}
	}
	if len(used()) < 2 && len(order) > 1 {
		second := got[order[1]]
		for _, s := range []string{"street", "room", "field"} {
			if s != second.Set {
				say("the song happens in one place only: the %s goes to another", order[1])
				second.Set = s
				break
			}
		}
		got[order[1]] = second
	}
	// no more than four places: what is over takes that of the verse
	sets := used()
	if len(sets) > 4 {
		say("the song has %d places, at most 4", len(sets))
		for _, part := range order {
			if pl := got[part]; slices.Index(sets, pl.Set) >= 4 {
				got[part] = Place{part, got[order[0]].Set, got[order[0]].Light}
			}
		}
	}
	p.Places = nil
	for _, part := range order {
		p.Places = append(p.Places, got[part])
	}
	for i := range p.Scenes {
		p.Scenes[i].Set, p.Scenes[i].Light = got[parts[i]].Set, got[parts[i]].Light
	}
}
