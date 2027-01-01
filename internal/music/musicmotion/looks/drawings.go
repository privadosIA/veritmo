package looks

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

//go:embed drawings.json
var drawingsJSON []byte

// drawing is a drawing of the set: the words that find it and its paths, in a grid of 24 by 24, with M, L, C and Z only.
type drawing struct {
	Tags  []string `json:"t"`
	Paths []string `json:"p"`
}

var drawings = sync.OnceValue(func() map[string]drawing {
	var f struct {
		Drawings map[string]drawing `json:"drawings"`
	}
	if err := json.Unmarshal(drawingsJSON, &f); err != nil {
		panic("looks: the drawings of the program cannot be read: " + err.Error())
	}
	return f.Drawings
})

// The comic draws the diagram's own drawing: what one draws the other does.
func init() { pieces[Comic] = pieces[Diagram] }

// pieces are the things the kits draw themselves, by look: in a search they go before a drawing of the same name.
var pieces = map[string][]string{
	Diagram: {"house", "window", "frame", "page", "clock", "note", "guitar", "leaf", "bird", "record", "coat", "globe", "mirror", "lantern", Figure},
	Miniature: {"record", "banknote", "coins", "coat", "mirror", "lantern", "shoes", "globe", "house", "frame", "page", "clock", "note", "guitar", "leaf", "tree", "sun",
		"building", "car", "train", "boat", "heart", "moon", "star", "door", "bridge", "bird", "umbrella", "chair",
		"flower", "rose", "cloud", "rain", "mountain", "wave", "island", "lighthouse", "fire", "candle", "streetlamp", "window", "bed", "table", "glass", "bottle",
		"cup", "letter", "book", "key", "lock", "phone", "radio", "microphone", "piano", "drum", "suitcase", "plane", "bicycle", "rowboat", "anchor", "ladder",
		"path", "fence", "crown", "ring", "balloon", "butterfly", Figure},
}

// synonyms are words of songs the set does not have by name or tag, and words whose thing is filed under another name.
var synonyms = map[string][]string{
	"city":        {"building-skyscraper", "buildings"},
	"town":        {"buildings", "home"},
	"smoke":       {"cloud"},
	"angel":       {"feather"},
	"devil":       {"flame"},
	"kiss":        {"heart"},
	"boat":        {"sailboat"},
	"broken":      {"heart-broken"},
	"cage":        {"lock"},
	"chair":       {"armchair"},
	"dance":       {"music"},
	"doll":        {"mood-kid"},
	"dress":       {"hanger"},
	"drum":        {"music"},
	"fire":        {"flame", "campfire"},
	"gun":         {"target"},
	"house":       {"home"},
	"island":      {"beach"},
	"lips":        {"mood-smile"},
	"maze":        {"topology-ring"},
	"neon":        {"bulb"},
	"rain":        {"cloud-rain"},
	"raindrop":    {"droplet"},
	"silhouette":  {"user"},
	"snake":       {"route"},
	"streetlight": {"lamp"},
	"tear":        {"droplet"},
	"wolf":        {"dog"},
	"wall":        {"fence"},
	"storm":       {"cloud-storm"},
	"road":        {"route"},
	"eye":         {"eye"},
	"banknote":    {"cash-banknote"},
	"bill":        {"cash-banknote"},
	"money":       {"cash-banknote", "coins"},
	"shoes":       {"shoe"},
	"vinyl":       {"record"},
	"world":       {"globe"},
	"person":      {Figure},
	"man":         {Figure},
	"woman":       {Figure},
	"mannequin":   {Figure},
}

// closed are the words only their synonyms answer: what their tags would bring is another thing (a fountain for a city, a cigarette for smoke).
var closed = map[string]bool{"city": true, "town": true, "smoke": true}

// nearest is, for the miniature, the piece that stands for a word it has no piece of. A word with no piece that makes sense is left out.
var nearest = words(map[string]string{
	"home": "house", "street road": "path", "town city": "building", "road": "path", "way": "path", "forest wood woods": "tree", "garden field": "flower",
	"sea ocean river water tide beach-wave": "wave", "beach shore sand": "island", "sky": "cloud", "storm": "rain", "raindrop tear droplet puddle drop": "rain",
	"night moonlight": "moon", "sunlight sunset sunrise day summer": "sun", "starlight stars": "star", "flame ember smoke blaze": "fire", "light lights lamp streetlight lantern neon": "streetlamp",
	"ship sail": "boat", "airplane jet": "plane", "bike": "bicycle", "bus truck taxi": "car", "railway station": "train",
	"mail envelope message": "letter", "paper diary": "page", "story": "book", "picture photo photograph portrait memory": "frame", "curtain": "window", "vinyl disc": "record", "bill cash banknotes": "banknote", "coin money": "coins", "jacket overcoat": "coat", "shoe boot boots": "shoes", "world earth planet": "globe",
	"time hour watch": "clock", "music song melody tune": "note", "kiss love hug embrace": "heart", "treasure": "coins", "diamond jewel": "ring", "king queen": "crown",
	"bag luggage": "suitcase", "wine": "glass", "coffee tea": "cup", "gate": "door", "wall": "fence", "stairs step steps": "ladder", "wing wings feather": "bird", "umbrella": "umbrella",
	"desk": "table", "seat": "chair", "pillow sleep dream": "bed", "tower": "lighthouse", "harbour harbor": "anchor", "person people man woman girl boy dancer mannequin": Figure, "call telephone": "phone", "voice sing": "microphone",
	"snow winter": "cloud", "hill": "mountain", "church school castle": "building", "petal bouquet": "flower", "leaves": "leaf",
})

// words makes a table of each word of a list to what it stands for.
func words(lists map[string]string) map[string]string {
	out := map[string]string{}
	for list, piece := range lists {
		for _, w := range strings.Fields(list) {
			if piece != "" {
				out[w] = piece
			}
		}
	}
	return out
}

var numbered = regexp.MustCompile(`^-\d+$`)

// Search gives the names a look draws for a word in English, the best first and at most limit of them: a piece of the kit with that name, a drawing with
// that name, the synonym of the word, drawings with the word in their name and drawings it tags.
func Search(look, word string, limit int) []string {
	word = strings.ToLower(strings.TrimSpace(word))
	word = strings.ReplaceAll(word, " ", "-")
	if word == "" || limit <= 0 {
		return nil
	}
	set := drawings()
	forms := []string{word}
	for _, end := range []string{"s", "es"} {
		if w, ok := strings.CutSuffix(word, end); ok && len(w) > 2 {
			forms = append(forms, w)
		}
	}
	if look == Miniature { // only solid pieces: the one of that name, or the nearest that makes sense
		for _, w := range forms {
			if slices.Contains(pieces[Miniature], w) {
				return []string{w}
			}
		}
		for _, w := range forms {
			if p, ok := nearest[w]; ok {
				return []string{p}
			}
		}
		return nil
	}
	// pieces the line drawing draws itself, with its own lines, that the library of drawings has nothing of the name for
	for _, w := range forms {
		if drawnAsDiagram(look) && (w == "streetlamp" || w == "rowboat") {
			return []string{w}
		}
	}
	var out []string
	add := func(names ...string) {
		for _, n := range names {
			_, ok := set[n]
			if (slices.Contains(pieces[look], n) || ok && recognised(n)) && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	for _, w := range forms {
		if slices.Contains(pieces[look], w) {
			add(w)
		}
		add(w)
		add(synonyms[w]...)
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	// the shorter a name the more it is the thing itself
	sort.Slice(names, func(i, j int) bool {
		if len(names[i]) != len(names[j]) {
			return len(names[i]) < len(names[j])
		}
		return names[i] < names[j]
	})
	for _, w := range forms {
		if closed[w] {
			continue
		}
		for _, n := range names {
			if rest, ok := strings.CutPrefix(n, w); ok && numbered.MatchString(rest) {
				add(n)
			}
		}
		for _, n := range names {
			if slices.Contains(strings.Split(n, "-"), w) {
				add(n)
			}
		}
		for _, n := range names {
			// a ghost is what nobody asked for: it only comes by its name
			if !strings.HasPrefix(n, "ghost") && slices.Contains(set[n].Tags, w) {
				add(n)
			}
		}
	}
	return out[:min(limit, len(out))]
}

var (
	quoted = regexp.MustCompile(`['"]([a-z0-9][a-z0-9-]*)['"]`)
	asName = regexp.MustCompile(`\bname\s*:\s*['"]([^'"]{1,40})['"]`)
)

// drawingsOf is the drawings the code of the scenes names, and what a name this look does not draw stands for.
func drawingsOf(look, code string) (used map[string][]string, alias map[string]string) {
	set := drawings()
	if look == Miniature {
		set = nil // it draws its own pieces and nothing else
	}
	used, alias = map[string][]string{}, map[string]string{}
	for _, m := range quoted.FindAllStringSubmatch(code, -1) {
		if d, ok := set[m[1]]; ok && !slices.Contains(banned, m[1]) {
			used[m[1]] = d.Paths
		}
	}
	for _, m := range asName.FindAllStringSubmatch(code, -1) {
		name := strings.ToLower(m[1])
		if _, ok := set[name]; ok && !slices.Contains(banned, name) || slices.Contains(pieces[look], name) {
			continue
		}
		if found := Search(look, name, 1); len(found) > 0 {
			alias[name] = found[0]
			if d, ok := set[found[0]]; ok {
				used[found[0]] = d.Paths
			}
		}
	}
	return used, alias
}
