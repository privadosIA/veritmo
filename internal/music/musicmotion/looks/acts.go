package looks

// What the things of a scene do (add-film-hand-edits D3): each piece has movements of its own besides the ones all have. The kits draw them
// (acts.js) from the word that names the piece, or from the start of the scene.

import (
	"slices"
	"strings"
)

// mostActs is how many pieces may act in a scene besides the figure: more would be noise.
const mostActs = 2

// Acts are the movements there are.
func Acts() []string { return namesOf(tables.Acts, func(a actTable) string { return a.Name }) }

// ActsOf are what a piece can do: none for the figure, whose movement is Does.
func ActsOf(piece string) []string {
	if piece == Figure {
		return nil
	}
	var own []string
	for _, p := range tables.Pieces {
		if p.Name == piece || slices.Contains(p.Also, piece) {
			own = p.Acts
		}
	}
	out := slices.Clone(own)
	for _, a := range tables.Acts {
		if a.All && !slices.Contains(out, a.Name) {
			out = append(out, a.Name)
		}
	}
	return out
}

// actWords are the words of a line that say a thing does something, in the order they are looked for: the first that says it wins.
var actWords = []actEntry{
	actSaid("goes-out", "apaga apagan apagada apagado apagando apagó oscuras apague apaguen apagar apagarse", "off fades faded"),
	actSaid("goes-on is-lit", "enciende encienden encendida encendido encendió brilla brillan encienda enciendan encender encenderse brille brillen",
		"light lights lit shine shines shining"),
	actSaid("flickers", "parpadea parpadean titila titilan parpadee parpadeen parpadear titile", "flicker flickers flickering"),
	actSaid("stops", "parado parada paran detiene detienen detenido detente quieto quieta pare paren parar pararse detenga detengan detenerse",
		"stop stops stopped stopping frozen freeze"),
	actSaid("runs-back", "atrás atras retrocede", "back backwards rewind"),
	actSaid("breaks", "rompe rompen roto rota rompió rompa rompan romper romperse", "break breaks broke broken breaking"),
	actSaid("opens", "abre abren abierto abierta abriendo abra abran abrir abrirse", "open opens opening"),
	actSaid("closes", "cierra cierran cerrado cerrada cerrando cierre cierren cerrar cerrarse", "closes closed closing shut"),
	actSaid("escapes", "vuela vuelan volando voló escapa escapes escapar escapen vuele vuelen volar", "fly flies flying flew escapes escaped"),
	actSaid("falls", "cae caen cayendo cayó caiga caigan caer caerse", "fall falls falling fell"),
	actSaid("grows", "crece crecen creciendo creció crezca crezcan crecer", "grow grows growing grew"),
	actSaid("spins", "gira giran girando vueltas gire giren girar", "spin spins spinning turning"),
	actSaid("crosses", "pasa pasan pasando cruza cruzan pase pasen pasar cruce crucen cruzar", "cross crosses crossing passes passing"),
	actSaid("beats", "late laten latiendo latido latidos lata latan latir", "beat beats beating"),
	actSaid("floats", "flota flotan flotando vuela vuelan volando flote floten flotar vuele vuelen volar", "float floats floating fly flies flying"),
	actSaid("jumps", "saltan salta salte salten saltar", "jumps jumping"),
	actSaid("appears", "aparece aparecen apareció aparezca aparezcan aparecer", "appear appears appeared"),
	actSaid("leaves", "marcha marchas marchó desaparece desaparecen desaparezca desaparecer", "gone leaving"),
	actSaid("runs", "corre corren andan ande anden andar corra corran correr", "runs running ticking ticks"),
}

// actEntry is one of them: the movements it may be, the first a thing can do, and its words, all and by language.
type actEntry struct {
	acts  []string
	words map[string]bool
	by    map[string]map[string]bool
}

func actSaid(acts, es, en string) actEntry {
	all := wordSet(es + " " + en)
	return actEntry{strings.Fields(acts), all, map[string]map[string]bool{inES: wordSet(es), inEN: wordSet(en), inEither: all}}
}

func wordSet(list string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(list) {
		out[w] = true
	}
	return out
}

// verseActs is what the line says the pieces of a scene do: each act it says, by the piece that can do it, the one the line names first. At most
// two pieces act, each once. Only the words of the language of the line say it.
func verseActs(look string, objects, said []string, language string) map[string]string {
	pieces := slices.DeleteFunc(slices.Clone(objects), func(o string) bool { return o == Figure })
	named := func(piece string) bool {
		return slices.ContainsFunc(said, func(w string) bool { return drawingOf(look, w) == piece })
	}
	slices.SortStableFunc(pieces, func(a, b string) int {
		switch {
		case named(a) == named(b):
			return 0
		case named(a):
			return -1
		}
		return 1
	})
	// "se para" stops; "para" alone is "for"
	stops := false
	for i := 1; i < len(said); i++ {
		stops = stops || said[i] == "para" && said[i-1] == "se"
	}
	out := map[string]string{}
	for _, entry := range actWords {
		if !(stops && entry.acts[0] == "stops") && !slices.ContainsFunc(said, func(w string) bool { return entry.by[language][w] }) {
			continue
		}
		for _, piece := range pieces {
			if len(out) == mostActs || out[piece] != "" {
				continue
			}
			if i := slices.IndexFunc(entry.acts, func(a string) bool { return slices.Contains(ActsOf(piece), a) }); i >= 0 {
				out[piece] = entry.acts[i]
				break
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
