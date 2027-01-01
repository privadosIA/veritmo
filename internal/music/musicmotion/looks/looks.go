// Package looks draws a music video in code, in a look: a kit of its own (colours, letters, pieces and camera) that the body of each scene only calls. A
// scene says what appears, where and when; the kit says how. The diagram look is a technical drawing on paper, the miniature small solid pieces on a
// table, the comic the diagram's drawing inked. Besides the pieces of their kit, all draw by name the drawings of a pinned set of icons (scripts/get-look-drawings.mjs), found here by the words of a
// song. The page it builds asks the network for nothing and gives the same picture for the same moment.
package looks

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"veritmo/internal/music/musicmotion/fonts"
	"veritmo/internal/video/motion"
)

// The looks.
const (
	Diagram   = "diagram"
	Miniature = "miniature"
	Comic     = "comic"
)

// madeOf is what the film of a look is drawn as, said to the model.
func madeOf(look string) string {
	switch look {
	case Diagram:
		return "line drawings on paper"
	case Comic:
		return "line drawings inked as a comic"
	}
	return "small solid toys on a wooden table"
}

// drawnAsDiagram is whether a look draws the diagram's own drawing: the same pieces, sets and words.
func drawnAsDiagram(look string) bool { return look == Diagram || look == Comic }

// Width and Height are the units a film at 16:9 is laid out in. A vertical one is laid out in the same units turned (add-vertical-films D1): a
// line, a halo or a dot is as thick in both. The page tells the kits which it is; none of them has a size written in it.
const (
	Width  = 1280
	Height = 720
)

// frameOf is the units of the frame of a song, and what the page tells its script of it.
func frameOf(song Song) (w, h int, told string) {
	w, h = Width, Height
	if song.Vertical {
		w, h = Height, Width
	}
	return w, h, fmt.Sprintf("Looks.frame = {w: %d, h: %d, tall: %t};", w, h, song.Vertical)
}

const (
	fontsURL = "http://motion.invalid/fonts/"
	threeURL = "http://motion.invalid/libs/three.min.js"
)

var (
	//go:embed runtime.js
	runtime string
	//go:embed shots.js
	shots string
	//go:embed sets.js
	sets string
	//go:embed life.js
	miniatureLife string
	//go:embed diagram_sets.js
	diagramSets string
	//go:embed miniature_sets.js
	miniatureSets string
	//go:embed lines.js
	diagramLines string
	//go:embed diagram.js
	diagramKit string
	//go:embed miniature.js
	miniatureKit string
	//go:embed comic.js
	comicSkin string
	//go:embed acts.js
	actsTimes string
	//go:embed diagram_acts.js
	diagramActs string
	//go:embed miniature_acts.js
	miniatureActs string
	//go:embed pieces.js
	miniaturePieces string
	//go:embed three.min.js
	three []byte
)

// Word is a word of a line and the seconds it is sung at, from the start of the film.
type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Line is a line of the lyric.
type Line struct {
	Words []Word `json:"words"`
}

// Scene is one scene of a film: when it is, what it compares its line with and the words sung in it.
type Scene struct {
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	Metaphor string  `json:"metaphor,omitempty"`
	Lines    []Line  `json:"lines"`
	// Set is the place the scene stands in and Light how it is lit (see sets.js); empty for a scene on the bare table or paper.
	Set   string `json:"set,omitempty"`
	Light string `json:"light,omitempty"`
	// Objects, Does, Pair, Shot and Word are what the plan says the scene shows: with them the page keeps to the plan whatever the code of the
	// scene asks.
	Objects []string `json:"objects,omitempty"`
	Does    string   `json:"does,omitempty"`
	Pair    bool     `json:"pair,omitempty"`
	Shot    string   `json:"shot,omitempty"`
	Word    string   `json:"word,omitempty"`
	// Type is how the letter of the scene looks, when it is not all the kit's own.
	Type *Style `json:"type,omitempty"`
}

// Song is what a page is timed by: seconds from the start of the film.
type Song struct {
	Title      string    `json:"title,omitempty"`
	AudioStart float64   `json:"audio_start"`
	Duration   float64   `json:"duration"`
	BPM        float64   `json:"bpm"`
	Beats      []float64 `json:"beats"`
	Downbeats  []float64 `json:"downbeats"` // the first beat of each bar
	// NoLetter draws no words: the picture takes the whole frame.
	NoLetter bool `json:"no_letter,omitempty"`
	// Bare draws no words and keeps the room of the letter: the picture is framed as with it.
	Bare bool `json:"bare,omitempty"`
	// BareWord draws the large words of a bare film all the same.
	BareWord bool `json:"bare_word,omitempty"`
	// Given makes the joins between scenes the kit's, whatever the scenes ask: it is how writers are compared (the trial).
	Given  bool    `json:"given,omitempty"`
	Scenes []Scene `json:"scenes"`
	// Draft draws small and quick, for a picture to choose from and not for a film.
	Draft bool `json:"draft,omitempty"`
	// Vertical frames the film at 9:16: the same scenes, seen again, not cropped.
	Vertical bool `json:"vertical,omitempty"`
	// Moves are the movements of the person the scenes do; a page carries their takes apart from the song.
	Moves map[string]Move `json:"-"`
}

// Kit is what a look is made of besides the runtime.
type Kit struct {
	Script string // the kit, a script that registers itself in the runtime
	Font   Font
	Faces  []Style // the other typefaces it letters with (their pack and weight), named L-<pack> like those a person chooses
	Three  bool    // it draws with WebGL
}

// Font is a family of the fonts the program carries.
type Font struct {
	Family, Pack string
	Weight       int
}

// Kits are the looks there are.
var Kits = map[string]Kit{
	Diagram: {Script: actsTimes + diagramLines + figureKit + diagramActs + diagramSets + diagramKit, Font: Font{"Fraunces", "fraunces", 400}},
	Comic: {Script: actsTimes + diagramLines + figureKit + diagramActs + diagramSets + comicSkin + diagramKit, Font: Font{"Fredoka", "fredoka", 700},
		Faces: []Style{{Pack: "anton", Weight: 400}}},
	Miniature: {Script: actsTimes + miniaturePieces + miniatureLife + figureKit + miniatureActs + miniatureSets + miniatureKit, Font: Font{"Grotesk", "space-grotesk", 700}, Three: true},
}

// Pieces are the names a kit draws itself.
func Pieces(look string) []string { return slices.Clone(pieces[look]) }

// Page builds the page of a film in a look: the runtime, the kit, the drawings the scenes name and the body of each scene.
func Page(look string, song Song, scenes []string) (motion.Page, error) {
	kit, ok := Kits[look]
	if !ok {
		return motion.Page{}, fmt.Errorf("there is no look %q", look)
	}
	return pageOf(look, kit, song, scenes)
}

// PageOf builds the page of a film with a kit that is not one of Kits: a look being tried.
func PageOf(kit Kit, song Song, scenes []string) (motion.Page, error) {
	return pageOf("", kit, song, scenes)
}

func pageOf(look string, kit Kit, song Song, scenes []string) (motion.Page, error) {
	return pageWith(look, kit, song, scenes, func(s Song) any { return s })
}

// pageWith builds the page; told is what the script is given of the song.
func pageWith(look string, kit Kit, song Song, scenes []string, told func(Song) any) (motion.Page, error) {
	song = noNil(song)
	data, err := json.Marshal(told(song))
	if err != nil {
		return motion.Page{}, err
	}
	used, alias := drawingsOf(look, strings.Join(scenes, "\n"))
	named, err := json.Marshal(used)
	if err != nil {
		return motion.Page{}, err
	}
	aliases, err := json.Marshal(alias)
	if err != nil {
		return motion.Page{}, err
	}
	moves, err := json.Marshal(takesFor(strings.Join(scenes, "\n")+doesOf(song), song.Moves))
	if err != nil {
		return motion.Page{}, err
	}
	wanted := []string{fmt.Sprintf("%d 40px %s", kit.Font.Weight, kit.Font.Family)}
	faces := facesOf(song)
	for _, f := range kit.Faces {
		if !slices.Contains(faces, f) {
			faces = append(faces, f)
		}
	}
	for _, f := range faces {
		wanted = append(wanted, fmt.Sprintf("%d 40px L-%s", f.Weight, f.Pack))
	}
	families, err := json.Marshal(wanted)
	if err != nil {
		return motion.Page{}, err
	}
	var html strings.Builder
	html.WriteString(`<!doctype html><html><head><meta charset="utf-8">`)
	if look != "" {
		html.WriteString(lookMark + look + `">`)
	}
	w, h, frame := frameOf(song)
	fmt.Fprintf(&html, `<style>html,body{margin:0;padding:0;overflow:hidden}#stage{width:%dpx;height:%dpx}svg,canvas{display:block}`, w, h)
	fmt.Fprintf(&html, "@font-face{font-family:'%s';font-weight:%d;src:url(%s%s) format('woff2')}", kit.Font.Family, kit.Font.Weight, fontsURL, kit.Font.Pack)
	for _, f := range faces {
		fmt.Fprintf(&html, "@font-face{font-family:'L-%s';font-weight:%d;%ssrc:url(%sface/%s/%d) format('woff2')}", f.Pack, f.Weight, fonts.Packed[f.Pack].FaceSize(), fontsURL, f.Pack, f.Weight)
	}
	html.WriteString(`</style></head><body><div id="stage"></div>`)
	if kit.Three {
		html.WriteString(`<script src="` + threeURL + `"></script>`)
	}
	fmt.Fprintf(&html, "<script>%s</script><script>%s</script><script>%s</script><script>%s Looks.drawings = %s; Looks.alias = %s; Looks.takes = %s;</script><script>%s</script>", runtime, shots, sets, frame, named, aliases, moves, kit.Script)
	for i := range song.Scenes {
		body := ""
		if i < len(scenes) {
			body = scenes[i]
		}
		fmt.Fprintf(&html, "<script>Looks.scene(%d, function (look, scene) {\n%s\n});</script>", i, body)
	}
	fmt.Fprintf(&html, "<script>Looks.start(%s, %s);</script></body></html>", data, families)
	resource := func(url string) ([]byte, string, bool) { return resourceOf(kit, url) }
	return motion.Page{HTML: html.String(), Width: w, Height: h, Duration: song.Duration, GPU: kit.Three, Resource: resource}, nil
}

// facesOf are the typefaces the letters of a song are written in besides the kit's, each once.
func facesOf(song Song) []Style {
	var out []Style
	for _, s := range song.Scenes {
		if s.Type == nil || s.Type.Pack == "" {
			continue
		}
		f := Style{Pack: s.Type.Pack, Weight: s.Type.Weight}
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}
