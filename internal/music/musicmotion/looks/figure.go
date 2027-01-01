package looks

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"
)

// The figure is a jointed mannequin with no face, a piece of both looks. It moves by takes made once from sentences with a text-to-motion model and kept
// as data (figure.json; docs/MODEL_LICENCES.md says where they come from). No model runs to draw it.

// Figure is the name of the piece.
const Figure = "figure"

// waits is the take of a figure that was told nothing.
const waits = "wait"

var used = []string{"sleep", "piano", "sitting", "open-door", "write", "drum", "guitar-standing", "read"}

var (
	//go:embed figure.js
	figureKit string
	//go:embed figure.json
	figureData []byte
)

var takes = sync.OnceValue(func() map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if err := json.Unmarshal(figureData, &out); err != nil {
		panic(err)
	}
	return out
})

// Does are the things a figure can be told to do.
func Does() []string { return slices.Sorted(maps.Keys(takes())) }

// doesOf names, as code would, the figure and what it does in the scenes of a song: the page carries their takes.
func doesOf(song Song) string {
	out := ""
	for _, s := range song.Scenes {
		if s.Does != "" {
			out += fmt.Sprintf(" '%s' '%s'", Figure, s.Does)
		}
	}
	return out
}

// takesOf is the takes the code of the scenes names: a page carries only those.
func takesOf(code string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	all := takes()
	for _, m := range quoted.FindAllStringSubmatch(code, -1) {
		if m[1] == Figure {
			out[waits] = all[waits]
			for _, d := range used { // what a set may have the figure do instead (sets.js)
				out[d] = all[d]
			}
		}
		if t, ok := all[m[1]]; ok {
			out[m[1]] = t
		}
	}
	return out
}
