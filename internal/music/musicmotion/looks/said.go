package looks

// What a sentence names, read by a fixed table in Spanish and English (add-film-hand-edits D4): a place, a light, what the figure does or feels,
// things and what they do, the camera and the large word. What this does not find in the sentence stays in the scene as it was.

import (
	"slices"
	"strings"
	"unicode"
)

// saidKind is what a run of words of a sentence names.
type saidKind int

const (
	saidPlace   saidKind = iota + 1
	saidSea              // names the beach only when no other place is named
	saidLight            // a light
	saidGesture          // what the figure does: one of the values, the first when nobody chooses
	saidMood             // how the figure feels: a gesture of the values
	saidPiece            // a thing
	saidLamp             // "the light": the thing that lights, when the sentence says it goes on or off
	saidTime             // "time": the clock, when the sentence says it stops or runs back
	saidShot             // the camera
	saidPair             // "true" two figures, "false" one
	saidFigure           // the figure by name
	saidNothing          // words that look like something and are not
)

type saidEntry struct {
	kind   saidKind
	values []string
}

// said is one run of words of a sentence that names something: from and to are the words, to excluded.
type said struct {
	saidEntry
	from, to int
}

// sentence is a sentence as it is read: its words as written, in lower case, and without accents, and what each one is.
type sentence struct {
	orig, low, plain []string
	language         string
	quoted, negated  []bool
	foreign          []bool // a word the lists of the rule do not read in this language
	found            []said
}

var unaccent = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u")

func fold(w string) string { return unaccent.Replace(w) }

// The tables: each line is a value (or the values it may be, the first by default) and the words and runs of words that name it, in Spanish and in
// English. What both languages write with the same meaning is in the two.
var saidTables = []struct {
	kind  saidKind
	lines [][3]string
}{
	{saidPlace, [][3]string{
		{"street", "calle|acera|en la ciudad", "street|sidewalk|in the city"},
		{"room", "habitación|cuarto|dormitorio|en casa", "room|bedroom|at home|indoors"},
		{"studio", "estudio", "studio"},
		{"field", "campo|prado|pradera", "field|meadow|countryside"},
		{"beach", "playa|orilla", "beach|shore|seaside"},
		{"snow", "nieve|nevando|nevado|nieva|nevar", "snow|snowy|snowing"},
		{"stage", "escenario|concierto", "stage|concert"},
		{"table", "mesa de juguetes|maqueta", "toy table"},
	}},
	{saidSea, [][3]string{{"beach", "mar|océano", "sea|ocean"}}},
	{saidLight, [][3]string{
		{"day", "de día|a pleno sol|con sol|soleado|soleada|haga sol|hace sol|mediodía", "daytime|by day|daylight|sunny|day"},
		{"night", "noche|de noche|anochecer|medianoche|oscuro|oscura|oscuridad", "night|nighttime|midnight|dark"},
		{"dawn", "amanecer|amaneciendo|alba|madrugada", "dawn|sunrise|daybreak"},
		{"rain", "lluvia|lluvioso|llueve|llueva|lloviendo|llover", "rain|rainy|raining|rains"},
	}},
	{saidShot, [][3]string{
		{"close", "acercamiento|primer plano|plano corto|de cerca|cámara se acerque|cámara se acerca|close up|closeup|close-up|zoom in",
			"close up|closeup|close-up|push in|zoom in"},
		{"travelling", "travelling|plano lateral", "travelling|tracking shot"},
		{"low", "a ras de suelo|desde abajo|plano bajo", "low angle|from below"},
		{"reveal", "reveal|plano de descubrimiento", "reveal"},
		{"orbit", "cámara alrededor|girando alrededor|cámara dé vueltas|orbit", "orbit|orbiting|camera around"},
		{"overhead", "desde arriba|cenital", "from above|overhead|bird's eye"},
		{"pair", "plano de dos", "two shot"},
	}},
	{saidGesture, [][3]string{
		{"walk", "anda|ande|andando|andar|camina|camine|caminando|caminar|pasea|pasee|paseando|pasear", "walks|walking|walk|strolling"},
		{"walk-slow", "anda despacio|ande despacio|camina despacio|camine despacio|andando despacio|caminando despacio|camina lentamente",
			"walks slowly|walking slowly|walk slowly"},
		{"walk-happy", "anda contento|camina contento", "walks happily|walking happily"},
		{"walk-tired", "anda cansado|camina cansado", "walks tired"},
		{"run", "corre|corra|corriendo|correr", "runs|running|run"},
		{"stop", "se pare|se para|se detiene|se detenga|quieto|quieta|parado|parada", "stops|stands still"},
		{"turn", "se gire|se gira|se da la vuelta|se dé la vuelta", "turns around|turn around"},
		{"sit-down", "se sienta|sentarse", "sits down|sit down"},
		{"sitting", "sentado|sentada", "sits|sitting|seated"},
		{"get-up", "se levanta|se levante|levantarse", "gets up|get up|stands up|stand up"},
		{"wave", "saluda|salude|saludando|saludar", "waving|waves hello|him wave|he waves"},
		{"goodbye", "se despide|se despida|despidiéndose|despedirse|despidiendo|diciendo adiós|dice adiós|diga adiós", "says goodbye|saying goodbye|goodbye"},
		{"point", "señala|señale|señalando|señalar", "points|pointing"},
		{"look-up", "mira arriba|mirando arriba|mira hacia arriba|mirando hacia arriba|mira al cielo|mire al cielo|mirando al cielo", "looks up|looking up|look up"},
		{"look-around", "mira alrededor|mirando alrededor", "looks around|looking around|look around"},
		{"search", "busca|busque|buscando|buscar", "searching|searches|looking for"},
		{"think", "piensa|piense|pensando|pensar", "thinking|thinks"},
		{"wait", "espera|espere|esperando|esperar", "waiting|waits"},
		{"dance-1 dance-2 dance-3", "baila|baile|bailando|bailar", "dance|dances|dancing"},
		{"jump", "salta|salte|saltando|saltar", "jumps|jumping|jump"},
		{"celebrate", "celebra|celebre|celebrando|celebrar", "celebrates|celebrating"},
		{"hug", "abraza|abrace|abrazando|abrazar|abrazo", "hugs|hugging|hug"},
		{"cry", "llora|llore|llorando|llorar", "cries|crying|cry"},
		{"laugh", "ríe|ría|riendo|reír|se ríe|sonríe|sonría|sonriendo", "laughs|laughing|smiling|smiles"},
		{"sleep", "duerme|duerma|dormido|dormida|durmiendo|dormir", "sleeps|sleeping|asleep|sleep"},
		{"lie-down", "tumbado|tumbada|se tumba|se tumbe|tumbarse|acostado|acostada", "lies down|lying|lie down"},
		{"kneel", "arrodilla|arrodillado|arrodillada|de rodillas", "kneels|kneeling|kneel"},
		{"pick-up", "recoge|recoja|recogiendo", "picks up|picking up|pick up"},
		{"carry", "cargando|lleva una maleta", "carries|carrying"},
		{"give", "ofrece|ofreciendo", "gives|giving"},
		{"open-door", "abre la puerta|abra la puerta|abriendo la puerta", "opens the door|open the door|opening the door"},
		{"peek", "se asoma|se asome|asomándose", "peeks|peeking"},
		{"sing", "canta|cante|cantando|cantar", "sings|singing|sing"},
		{"guitar-standing guitar-sitting", "toca la guitarra|toque la guitarra|tocando la guitarra|tocar la guitarra",
			"playing the guitar|playing guitar|plays the guitar|plays guitar|play the guitar"},
		{"piano", "toca el piano|toque el piano|tocando el piano|tocar el piano", "playing the piano|playing piano|plays the piano|plays piano|play the piano"},
		{"drum", "toca el tambor|toque el tambor|tocando el tambor|toca la batería|toque la batería|tocando la batería",
			"playing the drums|playing drums|plays drums|play the drums"},
		{"write", "escribe|escriba|escribiendo|escribir", "writes|writing|write"},
		{"read", "lee|lea|leyendo|leer", "reads|reading|read"},
		{"cold", "frío|tiritando|tirita", "cold|shivering|freezing"},
		{"window", "por la ventana", "out of the window|out the window"},
		{"lean", "apoyado|apoyada|se apoya|se apoye|apoyándose|apoyarse", "leans|leaning"},
	}},
	{saidMood, [][3]string{
		{"cry walk-tired kneel", "triste|tristes|tristeza|melancólico|melancólica|melancolía|apenado", "sad|sadness|melancholy|unhappy"},
		{"laugh celebrate walk-happy jump dance-1 dance-2 dance-3", "alegre|alegría|feliz|contento|contenta|felicidad", "happy|joyful|cheerful|joy"},
		{"walk-tired lie-down sit-down sitting", "cansado|cansada|agotado|agotada", "tired|exhausted"},
		{"think window sitting", "pensativo|pensativa|nostálgico|nostálgica|nostalgia", "thoughtful|nostalgic|pensive|nostalgia"},
		{"hug", "enamorado|enamorada", "in love"},
	}},
	// the things besides their names in the tables of the look
	{saidPiece, [][3]string{
		{"house", "casa", ""}, {"frame", "foto|fotografía|retrato|cuadro", "picture"}, {"heart", "corazones", ""}, {"boat", "barco", "ship"},
		{"rowboat", "barca", ""}, {"bicycle", "bici", "bike"}, {"glass", "vaso", ""}, {"cup", "café", ""}, {"record", "vinilo", "vinyl"},
		{"fire", "fuego", "bonfire"}, {"microphone", "micro", ""}, {"phone", "móvil", ""}, {"banknote", "dinero", "money"}, {"coins", "moneda", ""},
		{"lantern", "linterna", ""}, {"streetlamp", "farol", "lamp post|lamppost|street lamp"}, {"building", "rascacielos", ""},
		{"path", "sendero|carretera", "road"}, {"wave", "", "wave|waves"}, {"bird", "ave", ""}, {"shoes", "zapato", "shoe"},
		{"umbrella", "sombrilla", ""}, {"butterfly", "", "butterflies"}, {"fish", "peces", ""}, {"note", "nota", ""}, {"leaf", "hoja", ""},
	}},
	{saidLamp, [][3]string{{"", "luz|luces|lámpara", "lamp|light|lights"}}},
	{saidTime, [][3]string{{"", "tiempo", "time"}}},
	{saidPair, [][3]string{
		{"true", "dos figuras|dos muñecos|dos maniquíes|los dos|las dos", "two figures|two of them"},
		{"false", "una sola figura|un solo muñeco", "one figure"},
	}},
	{saidFigure, [][3]string{{"", "figura|maniquí|muñeco|protagonista", "mannequin|figure|he|she|him"}}},
	// "que se note" is "let it show", not a musical note
	{saidNothing, [][3]string{{"", "se note|se nota", ""}}},
}

// saidWords are the runs of words that name something in each language, and in either of the two, without accents. The first table that has a run
// keeps it.
var saidWords = map[string]map[string]saidEntry{inES: saidRuns(1), inEN: saidRuns(2), inEither: saidRuns(1, 2)}

// saidRuns are the runs of the given columns of the tables.
func saidRuns(columns ...int) map[string]saidEntry {
	out := map[string]saidEntry{}
	add := func(run string, e saidEntry) {
		key := fold(strings.ToLower(run))
		if _, taken := out[key]; !taken && key != "" {
			out[key] = e
		}
	}
	thing := func(run, piece string) {
		if run == "" {
			return
		}
		e := saidEntry{saidPiece, []string{piece}}
		add(run, e)
		add(run+"s", e)
		add(run+"es", e)
	}
	for _, table := range saidTables {
		for _, line := range table.lines {
			values := strings.Fields(line[0])
			for _, column := range columns {
				for _, run := range strings.Split(line[column], "|") {
					if table.kind == saidPiece {
						thing(run, values[0])
						continue
					}
					add(run, saidEntry{table.kind, values})
				}
			}
		}
	}
	// every thing by its name in the tables of the look
	for _, p := range tables.Pieces {
		if p.Name == Figure {
			continue
		}
		if slices.Contains(columns, 1) {
			thing(p.ES, p.Name)
		}
		if slices.Contains(columns, 2) {
			thing(p.EN, p.Name)
			thing(p.Name, p.Name)
		}
	}
	return out
}

// longestRun is how many words the longest run of the tables has.
const longestRun = 6

// read finds in a sentence what it names.
func readSentence(say string) sentence {
	var t sentence
	for _, f := range strings.Fields(strings.ReplaceAll(say, "’", "'")) {
		if w := strings.TrimFunc(f, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }); w != "" {
			t.orig = append(t.orig, w)
			t.low = append(t.low, strings.ToLower(w))
			t.plain = append(t.plain, fold(strings.ToLower(w)))
		}
	}
	n := len(t.low)
	t.language = languageOf(t.low, t.plain)
	t.foreign = foreignWords(t.language, t.plain)
	t.quoted, t.negated = make([]bool, n), make([]bool, n)
	since := 9
	for i, w := range t.low {
		if negations[w] && !t.foreign[i] {
			since = 0
			continue
		}
		since++
		t.negated[i] = since <= 3
	}
	// "when it says goodbye" says when, not what: the words of the song are not asked for
	for i, w := range t.plain {
		if (w == "dice" || w == "diga" || w == "canta" || w == "says" || w == "sings") && (i > 0 && timeWords[t.plain[i-1]] || i > 1 && timeWords[t.plain[i-2]]) {
			t.quoted[i] = true
			if i+1 < n {
				t.quoted[i+1] = true
			}
		}
	}
	for i := 0; i < n; {
		step := 1
		for l := min(longestRun, n-i); l > 0; l-- {
			if slices.Contains(t.quoted[i:i+l], true) {
				continue
			}
			e, ok := saidWords[t.language][strings.Join(t.plain[i:i+l], " ")]
			// "él" is the figure and "el" an article; "se abra la puerta" is the door opening, not the figure opening it
			if l == 1 && t.low[i] == "él" {
				e, ok = saidEntry{kind: saidFigure}, true
			}
			if ok && e.kind == saidGesture && e.values[0] == "open-door" && i > 0 && t.plain[i-1] == "se" {
				ok = false
			}
			if ok {
				t.found = append(t.found, said{e, i, i + l})
				step = l
				break
			}
		}
		i += step
	}
	return t
}

var timeWords = wordSet("cuando when as mientras while")

// removals are the words that, just before a thing, ask to take it away.
var removals = wordSet("sin quita quitar quite quites remove without fuera no")

var saidArticles = wordSet("el la los las un una unos unas the a an ese esa this that")

// takenAway says whether the words just before a run ask to take it away, not only not to do something with it.
func (t sentence) takenAway(h said) bool {
	i := h.from - 1
	for i >= 0 && saidArticles[t.plain[i]] {
		i--
	}
	// "no" alone takes away only what follows it at once: "no clock"; "que no se apague la farola" keeps the lamp
	return i >= 0 && t.removes(i) && (t.plain[i] != "no" || i == h.from-1)
}

var (
	// oneOf are the articles that bring in something not spoken of before
	oneOf = wordSet("un una unos unas a an some algun alguna algunos algunas")
	// manner are the words that, after one of those, say how the scene is and name no thing: "un poco más", "a romantic mood"
	manner = wordSet("poco pizca punto toque aire ambiente tono rollo clima estilo sensacion momento escena cosa algo mas menos muy tan " +
		"bit little touch lot mood vibe feel feeling atmosphere tone air look scene moment style sense more less much very")
)

var (
	// bringing are the words after which a thing is named with no article: "pon dragones", "add dragons"
	bringing = wordSet("pon ponme ponle ponga pongan poned anade anademe anadele anadir mete meteme metele saca salga salgan aparezca aparezcan haya quiero put add show")
	// counting stand between one of those and the thing: "pon muchos dragones", "put the dragons"
	counting = wordSet("el la los las the muchos muchas varios varias dos tres cuatro cinco many lots of several two three four five ver see")
	// feelings are what a scene is asked to have or to be that is no thing: "pon más alegría", "add some mystery"
	feelings = wordSet("misterio magia alegria tristeza miedo terror emocion romanticismo romance epica energia calma fuerza vida drama tension amor ternura " +
		"nostalgia melancolia paz movimiento ritmo sentimiento intensidad suspense humor diversion fantasia encanto dulzura soledad esperanza " +
		"alegre triste feliz oscuro oscura claro clara bonito bonita lindo linda tierno tierna dulce suave intenso intensa lento lenta rapido rapida grande pequeno pequena " +
		"sea este esta eso esto lo it them him her this that " +
		"mystery magic joy sadness fear emotion epicness energy calm strength life love tenderness peace movement rhythm intensity wonder hope " +
		"happy sad scary spooky dreamy moody dark darker bright brighter soft softer warm warmer cold colder big bigger small smaller")
	// adjectiveEnds are how the words that say what something is like end in either language
	adjectiveEnds = []string{"ico", "ica", "icos", "icas", "oso", "osa", "osos", "osas", "ado", "ada", "ados", "adas", "ivo", "iva", "ante", "ente", "ic", "ful", "ive", "ous", "ish"}
)

// aThing says whether a word, as readSentence leaves it, may name a thing: not a way of being, nor a word that only holds the sentence together.
func aThing(w string) bool {
	return !manner[w] && !feelings[w] && !stopWords[w] && !filler[w] && !slices.ContainsFunc(adjectiveEnds, func(end string) bool { return strings.HasSuffix(w, end) })
}

// asksForAThing says whether the sentence brings in a thing, whether or not there is one: "a dragon" or "pon dragones", not "a bit more epic".
func (t sentence) asksForAThing() bool {
	for i := range t.plain {
		if t.among(oneOf, i) && i+1 < len(t.plain) && !slices.ContainsFunc(t.plain[i+1:min(i+4, len(t.plain))], func(x string) bool { return manner[x] }) {
			return true
		}
		if !t.among(bringing, i) {
			continue
		}
		more := false
		j := i + 1
		for ; j < len(t.plain) && (counting[t.plain[j]] || t.plain[j] == "mas" || t.plain[j] == "more"); j++ {
			more = more || t.plain[j] == "mas" || t.plain[j] == "more"
		}
		// after "more", only what is counted is a thing: "more dragons", not "more romantic"
		if j < len(t.plain) && aThing(t.plain[j]) && (!more || strings.HasSuffix(t.plain[j], "s")) {
			return true
		}
	}
	return false
}

// onlyThis says whether a thing is asked for alone: "only a big clock".
func (t sentence) onlyThis(h said) bool {
	for i := h.from - 1; i >= 0 && i >= h.from-3; i-- {
		if onlyWords[t.low[i]] {
			return true
		}
	}
	return false
}

// words are the words of a run as the person wrote them.
func (t sentence) words(from, to int) string { return strings.Join(t.orig[from:to], " ") }

// largeWord is the word the sentence asks to write large, with the words it takes to say it; -1 when it asks none.
func (t sentence) largeWord() (at, from, to int) {
	skip := func(i int) int {
		for i < len(t.plain) && (saidArticles[t.plain[i]] || t.plain[i] == "sea" || t.plain[i] == "es" || t.plain[i] == "is" || t.plain[i] == "be" || t.plain[i] == "palabra" || t.plain[i] == "word") {
			i++
		}
		return i
	}
	for i := 0; i+1 < len(t.plain); i++ {
		switch a, b := t.plain[i], t.plain[i+1]; {
		case a == "palabra" && b == "grande" || a == "big" && b == "word":
			if j := skip(i + 2); j < len(t.plain) {
				return j, i, j + 1
			}
		case a == "en" && b == "grande" && i > 0:
			return i - 1, i - 1, i + 2
		case a == "in" && b == "big" && i > 0 && i+2 < len(t.plain) && t.plain[i+2] == "letters":
			return i - 1, i - 1, i + 3
		}
	}
	return -1, 0, 0
}

var (
	// between are the words that may stand between a thing and what it does: "el reloj que anda", "the door to open"
	between = wordSet("que se that to")
	// after these a thing is where or with what something is done, not who does it: "en la cama duerme"
	beside = wordSet("en in on al at with con por junto sobre bajo by near de del a")
)

// thingBefore is the thing that a run of words is said of, when one stands just before it as who does it; false when none does.
func (t sentence) thingBefore(h said, things []said) (said, bool) {
	i := h.from - 1
	for i >= 0 && between[t.plain[i]] {
		i--
	}
	for _, x := range things {
		if i < x.from || i >= x.to {
			continue
		}
		j := x.from - 1
		for j >= 0 && saidArticles[t.plain[j]] {
			j--
		}
		return x, j < 0 || !beside[t.plain[j]]
	}
	return said{}, false
}
