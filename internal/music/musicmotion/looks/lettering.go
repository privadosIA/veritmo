package looks

// How the letter of a film looks (add-film-hand-edits D1b): typeface, size, colours, place, the way it comes in and the large word, for the film
// or for one scene. What is not said is the look's own. The weaving stays the kit's: word by word with the voice, the large word apart, and
// nothing over the figure.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"veritmo/internal/music/musicmotion/fonts"
)

// Lettering is the letter as the plan says it.
type Lettering struct {
	Font   string `json:"font,omitempty"`
	Weight int    `json:"weight,omitempty"`
	Size   string `json:"size,omitempty"`
	Color  string `json:"color,omitempty"`
	Accent string `json:"accent,omitempty"`
	Place  string `json:"place,omitempty"`
	Enter  string `json:"enter,omitempty"`
	Big    string `json:"big,omitempty"`
}

// UnmarshalJSON reads "scene" (written on something of the set, a place there was for a day) as "over".
func (l *Lettering) UnmarshalJSON(raw []byte) error {
	type plain Lettering
	if err := json.Unmarshal(raw, (*plain)(l)); err != nil {
		return err
	}
	if l.Place == "scene" {
		l.Place = PlaceOver
	}
	return nil
}

// The places a line can stand in, the ways it comes in and what the large word does.
const (
	PlaceBelow = "below"
	PlaceAbove = "above"
	PlaceOver  = "over" // over the drawing, which takes the whole frame, on a soft veil
)

var (
	letterSizes  = []named{{"small", "Pequeña", "Small"}, {"normal", "Normal", "Normal"}, {"large", "Grande", "Large"}}
	letterPlaces = []named{{PlaceBelow, "Abajo", "Below"}, {PlaceAbove, "Arriba", "Above"}, {PlaceOver, "Sobre el dibujo", "Over the drawing"}}
	enters       = []named{{"word", "Palabra a palabra", "Word by word"}, {"letter", "Letra a letra", "Letter by letter"},
		{"line", "La línea entera", "The whole line"}, {"typed", "Tecleada", "Typed"}, {"drawn", "Dibujada a mano", "Drawn by hand"}}
	bigs    = []named{{"over", "Sobre la imagen", "Over the picture"}, {"behind", "Detrás de la figura", "Behind the figure"}, {"none", "Sin palabra grande", "No large word"}}
	colours = []named{{"cream", "Crema", "Cream"}, {"mustard", "Mostaza", "Mustard"}, {"sage", "Salvia", "Sage"}, {"terracotta", "Terracota", "Terracotta"},
		{"red", "Rojo", "Red"}, {"indigo", "Añil", "Indigo"}, {"wood", "Madera", "Wood"},
		{"ink", "Tinta", "Ink"}, {"accent", "Acento", "Accent"}, {"soft", "Gris", "Grey"}, {"glow", "Ámbar", "Amber"}}
)

// inks are the colours of each look in each light, and what the letters stand on: the band or their outline in the miniature, the paper in the
// diagram, the caption box in the comic. They are the kits' own (miniature.js COLOURS, diagram_sets.js PALETTES, comic.js INKS).
var miniatureInks = map[string]string{"cream": "#f3e9d2", "mustard": "#e0a53a", "sage": "#8ba07a", "terracotta": "#c0603f", "red": "#c8382c",
	"indigo": "#3d4a78", "wood": "#8a5a38"}

const miniatureGround = "#241820"

var comicInks = map[string]string{"ink": "#0d0a0e", "red": "#c02a14", "indigo": "#3d4a78", "wood": "#8a5a38", "terracotta": "#c0603f", "soft": "#6b6470"}

// comicAccents are the accent of each light of the comic, where it is read on the caption box.
var comicAccents = map[string]string{"day": "#d9402a", "dawn": "#5e2a78", "rain": "#e4523a"}

// comicBox is the caption box the line of the comic stands in. A copy edited by parts has no box, so there the words are comicBoxless over the
// drawing with comicHalo behind them, and the word of the scene comicSung.
const comicBox, comicHalo, comicBoxless, comicSung = "#fbf2dc", "#0d0a0e", "#fbf2dc", "#ff6a45"

var diagramInks = map[string]map[string]string{
	"day":   {"paper": "#f4efe4", "ink": "#1d2433", "soft": "#7a8294", "accent": "#d4472a", "glow": "#f2c14e"},
	"night": {"paper": "#141a30", "ink": "#ece6d6", "soft": "#8b95b4", "accent": "#ffb23e", "glow": "#ffc75a"},
	"dawn":  {"paper": "#f8ddc9", "ink": "#3a2438", "soft": "#94707c", "accent": "#d4472a", "glow": "#ff9a4a"},
	"rain":  {"paper": "#d6dde3", "ink": "#1f2c3c", "soft": "#667687", "accent": "#2e6da8", "glow": "#f2c14e"},
}

// readable is the least contrast between a letter and what it stands on: that of large text (WCAG).
const readable = 3.0

// inkOf is the colour of that name in the look and the light, when it is read there.
func inkOf(look, light, name string) (string, bool) {
	ink, ground := "", ""
	switch look {
	case Miniature:
		ink, ground = miniatureInks[name], miniatureGround
	case Comic:
		ink, ground = comicInks[name], comicBox
		if name == "accent" {
			ink = cmp.Or(comicAccents[light], comicAccents["day"])
			if light == "night" {
				ink = "" // the orange of the night is not read on cream
			}
		}
	case Diagram:
		palette, ok := diagramInks[light]
		if !ok {
			palette = diagramInks["day"]
		}
		if name != "paper" {
			ink = palette[name]
		}
		ground = palette["paper"]
	}
	return ink, ink != "" && contrast(ink, ground) >= readable
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(hex string) float64 {
	n, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		return 0
	}
	part := func(v uint64) float64 {
		c := float64(v&0xff) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*part(n>>16) + 0.7152*part(n>>8) + 0.0722*part(n)
}

// over is l with what own says in its place.
func (l *Lettering) over(own *Lettering) Lettering {
	var out Lettering
	for _, x := range []*Lettering{l, own} {
		if x == nil {
			continue
		}
		set := func(to *string, v string) {
			if v != "" {
				*to = v
			}
		}
		set(&out.Font, x.Font)
		set(&out.Size, x.Size)
		set(&out.Color, x.Color)
		set(&out.Accent, x.Accent)
		set(&out.Place, x.Place)
		set(&out.Enter, x.Enter)
		set(&out.Big, x.Big)
		if x.Weight != 0 {
			out.Weight = x.Weight
		}
	}
	return out
}

// problems are what cannot be drawn in l whatever the scene.
func (l Lettering) problems(look string) []string {
	var out []string
	say := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	among := func(what, v string, list []named) {
		if v != "" && !slices.ContainsFunc(list, func(n named) bool { return n.Name == v }) {
			say("there is no %s %q", what, v)
		}
	}
	pack := ownPack(look)
	if l.Font != "" {
		if _, ok := fonts.Packed[l.Font]; !ok {
			say("there is no typeface %q", l.Font)
			return out
		}
		pack = l.Font
	}
	if l.Weight != 0 && !slices.Contains(fonts.Packed[pack].Weights, l.Weight) {
		say("%s has no weight %d", fonts.Packed[pack].Family, l.Weight)
	}
	among("size", l.Size, letterSizes)
	among("place", l.Place, letterPlaces)
	among("way of coming in", l.Enter, enters)
	among("large word", l.Big, bigs)
	among("colour", l.Color, colours)
	among("colour", l.Accent, colours)
	if l.Enter == "drawn" && look != Diagram {
		say("only the diagram draws letters by hand")
	}
	return out
}

// unread are the colours of l that are not read in that light.
func (l Lettering) unread(look, light string) []string {
	var out []string
	for _, name := range []string{l.Color, l.Accent} {
		if _, ok := inkOf(look, light, name); name != "" && !ok {
			out = append(out, fmt.Sprintf("the colour %q is not read in the light %q of this look", name, light))
		}
	}
	return out
}

func ownPack(look string) string { return Kits[look].Font.Pack }

// Style is the letter of a scene as its page is told.
type Style struct {
	Pack   string `json:"pack,omitempty"` // the typeface of the pack; empty: the kit's own
	Weight int    `json:"weight,omitempty"`
	Size   string `json:"size,omitempty"`
	Color  string `json:"color,omitempty"`
	Accent string `json:"accent,omitempty"`
	Place  string `json:"place,omitempty"`
	Enter  string `json:"enter,omitempty"`
	Big    string `json:"big,omitempty"`
}

// styleOf is what the page of a scene is told of its letter; nil when it is all the look's own.
func styleOf(look, light string, l Lettering) *Style {
	if l.Place == PlaceBelow {
		l.Place = ""
	}
	s := Style{Size: l.Size, Place: l.Place, Enter: l.Enter, Big: l.Big}
	if s.Size == "normal" {
		s.Size = ""
	}
	if s.Enter == "word" {
		s.Enter = ""
	}
	if s.Big == "over" {
		s.Big = ""
	}
	s.Color, _ = inkOf(look, light, l.Color)
	s.Accent, _ = inkOf(look, light, l.Accent)
	if l.Font != "" || l.Weight != 0 {
		s.Pack, s.Weight = l.Font, l.Weight
		if s.Pack == "" {
			s.Pack = ownPack(look)
		}
		if have := fonts.Packed[s.Pack].Weights; !slices.Contains(have, s.Weight) {
			s.Weight = Kits[look].Font.Weight // the kit's weight when the face has it
			if !slices.Contains(have, s.Weight) {
				s.Weight = have[0]
			}
		}
	}
	if s == (Style{}) {
		return nil
	}
	return &s
}

// Face is a typeface a letter can be written in.
type Face struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Weights []int  `json:"weights"`
}

// Ink is a colour a letter can have, with what it is in each light where it is read.
type Ink struct {
	Name   string            `json:"name"`
	Title  Text              `json:"title"`
	Lights map[string]string `json:"lights"`
}

// Letters is what the letter of a look can be.
type Letters struct {
	Fonts  []Face    `json:"fonts"`
	Sizes  []Choice  `json:"sizes"`
	Colors []Ink     `json:"colors"`
	Places []Choice  `json:"places"`
	Enters []Choice  `json:"enters"`
	Bigs   []Choice  `json:"bigs"`
	Own    Lettering `json:"own"` // what the look writes when nothing is said
}

// faces are the typefaces of the pack that letters are offered in.
var faces = []string{"space-grotesk", "inter", "fraunces", "playfair-display", "bebas-neue", "jetbrains-mono",
	"caveat", "pacifico", "anton", "fredoka", "cinzel", "press-start-2p"}

// LettersOf is what the letter of the look of that name can be.
func LettersOf(look string) Letters {
	var out Letters
	for _, name := range faces {
		f := fonts.Packed[name]
		out.Fonts = append(out.Fonts, Face{Name: name, Title: f.Family, Weights: slices.Clone(f.Weights)})
	}
	for _, n := range letterSizes {
		out.Sizes = append(out.Sizes, choice(n))
	}
	for _, n := range colours {
		ink := Ink{Name: n.Name, Title: Text{ES: n.ES, EN: n.EN}, Lights: map[string]string{}}
		for _, light := range Lights {
			if hex, ok := inkOf(look, light, n.Name); ok {
				ink.Lights[light] = hex
			}
		}
		if len(ink.Lights) > 0 {
			out.Colors = append(out.Colors, ink)
		}
	}
	for _, n := range letterPlaces {
		out.Places = append(out.Places, choice(n))
	}
	for _, n := range enters {
		if n.Name != "drawn" || look == Diagram {
			out.Enters = append(out.Enters, choice(n))
		}
	}
	for _, n := range bigs {
		c := choice(n)
		// a vertical picture has no room beside the figure: there the large word goes behind it, whatever the plan keeps
		c.NotInVertical = n.Name == "over"
		out.Bigs = append(out.Bigs, c)
	}
	own := Lettering{Font: ownPack(look), Weight: Kits[look].Font.Weight, Size: "normal", Color: "cream", Accent: "mustard", Place: PlaceBelow, Enter: "word", Big: "over"}
	switch look {
	case Diagram:
		own.Color, own.Accent = "ink", "accent"
	case Comic:
		own.Color, own.Accent = "ink", "red"
	}
	out.Own = own
	return out
}

// SeenLetter is how the letter of a scene is seen, said in full: what a copy of the film by parts starts from.
type SeenLetter struct {
	Pack string // the typeface of the pack
	// Ground is what the letters stand on, Ink the colour of the words and Accent that of the word of the scene; all hex.
	Ground, Ink, Accent string
	Place, Size         string
}

// LetterIn is the letter of scene i (from 0) of the plan.
func (p Plan) LetterIn(i int) SeenLetter {
	s := p.Scenes[i]
	l := p.Lettering.over(s.Lettering)
	out := SeenLetter{Pack: cmp.Or(l.Font, ownPack(p.Look)), Place: cmp.Or(l.Place, PlaceBelow), Size: cmp.Or(l.Size, "normal")}
	ink, accent := "cream", "mustard"
	out.Ground = miniatureGround
	if p.Look == Diagram {
		ink, accent = "ink", "accent"
		palette, ok := diagramInks[s.Light]
		if !ok {
			palette = diagramInks["day"]
		}
		out.Ground = palette["paper"]
	}
	read := func(name, own string) string {
		if c, ok := inkOf(p.Look, s.Light, name); ok {
			return c
		}
		c, _ := inkOf(p.Look, s.Light, own)
		return c
	}
	if p.Look == Comic { // the copy has no caption box: what was chosen is kept where it is read on the dark, and the rest is light
		out.Ground = comicHalo
		over := func(name, own string) string {
			if c, ok := inkOf(p.Look, s.Light, name); ok && contrast(c, comicHalo) >= readable {
				return c
			}
			return own
		}
		out.Ink, out.Accent = over(l.Color, comicBoxless), over(l.Accent, comicSung)
		return out
	}
	out.Ink, out.Accent = read(l.Color, ink), read(l.Accent, accent)
	if out.Accent == "" {
		out.Accent = out.Ink
	}
	return out
}
