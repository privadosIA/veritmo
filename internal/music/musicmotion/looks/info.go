package looks

import (
	"embed"
	"slices"
)

//go:embed stills/*.jpg
var stills embed.FS

// Text is a text in the two languages of the interfaces.
type Text struct {
	ES string `json:"es"`
	EN string `json:"en"`
}

// Info is a look as the catalog lists it.
type Info struct {
	Name        string `json:"name"`
	Title       Text   `json:"title"`
	Description Text   `json:"description"`
	// SecondsPerSecond is how long a second of video takes to draw on the CPU when where the song happens is not known yet. With
	// the plan of a film, what each scene costs is told by its set (see SecondsIn).
	SecondsPerSecond float64 `json:"seconds_per_second"`
	// bySet is what a second of video takes in each set: a street costs a comic several times what a room does, for all the lines to ink.
	bySet map[string]float64
}

// SecondsIn is how long a second of video takes to draw in a scene of that set; of a set not measured, or of none, SecondsPerSecond.
func (i Info) SecondsIn(set string) float64 {
	if s, ok := i.bySet[set]; ok {
		return s
	}
	return i.SecondsPerSecond
}

// The seconds of drawing of each set were measured on the CPU on 2026-12-27: the comic over the two whole songs of try-third-look (room, studio
// and street) and over one scene of six seconds of each other set; the line diagram the same way. The miniature costs the same in all of them.
var infos = []Info{
	{Name: Comic, Title: Text{ES: "Cómic", EN: "Comic"}, SecondsPerSecond: 5.0, bySet: map[string]float64{
		"room": 2.9, "studio": 2.9, "stage": 3.3, "street": 7.1, "field": 6.9, "beach": 7.1, "snow": 6.9, "table": 6.7},
		Description: Text{ES: "Dibujo entintado a pincel con colores planos y trama de puntos, el verso en una cartela y la palabra grande en mayúsculas.",
			EN: "Brush-inked drawings in flat colours and dots, the line in a caption box and the large word in heavy capitals."}},
	{Name: Diagram, Title: Text{ES: "Esquema de líneas", EN: "Line diagram"}, SecondsPerSecond: 2.6, bySet: map[string]float64{
		"room": 2.4, "studio": 2.5, "stage": 2.5, "street": 2.8, "field": 2.7, "beach": 2.7, "snow": 2.7, "table": 2.3},
		Description: Text{ES: "Dibujo de un solo trazo sobre papel, con un color de acento.", EN: "Drawings of one weight of line on paper, with one accent colour."}},
	{Name: Miniature, Title: Text{ES: "Miniatura", EN: "Miniature"}, SecondsPerSecond: 3.2,
		Description: Text{ES: "Piezas macizas y un maniquí de madera sobre una mesa, con la cámara en movimiento.", EN: "Solid pieces and a wooden mannequin on a table, with a moving camera."}},
}

// Infos are the looks there are, as the catalog lists them.
func Infos() []Info { return slices.Clone(infos) }

// InfoOf is the look of that name.
func InfoOf(name string) (Info, bool) {
	for _, i := range infos {
		if i.Name == name {
			return i, true
		}
	}
	return Info{}, false
}

// Still is a picture of the look (JPEG).
func Still(name string) ([]byte, bool) {
	if _, ok := Kits[name]; !ok {
		return nil, false
	}
	b, err := stills.ReadFile("stills/" + name + ".jpg")
	return b, err == nil
}
