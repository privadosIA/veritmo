package recipeimport

// untranslated.go: what the person can save and send about the parts of a file that Veritmo does not translate (change import-every-generator, design D5).
// It holds names the programs define (node classes, settings, extensions) and how many times each appeared, and nothing of the file: no prompt, no model or
// picture name, no path, no value. Nothing here is sent anywhere: the person gets the file and decides.

import (
	"encoding/json"

	"veritmo/internal/project/comfyimport"
)

// UntranslatedVersion is the version of the layout of the saved file.
const UntranslatedVersion = 1

// Untranslated is the file `untranslated.json`.
type Untranslated struct {
	Version int `json:"version"`
	// Source is the program that made the file: comfyui, a1111, swarmui or invokeai.
	Source string `json:"source"`
	// Unknown is every node class, setting and extension that was not translated, with its count.
	Unknown []comfyimport.Unknown `json:"unknown"`
	// Entries is how many entries of each kind the report had (untranslated, approximated, asked).
	Entries map[string]int `json:"entries"`
}

// untranslatedOf is the redacted file of a result, or nil when the report had nothing that was left out.
func untranslatedOf(source string, res *comfyimport.Result, entries []comfyimport.ReportEntry) *Untranslated {
	if len(res.Unknown) == 0 && len(entries) == 0 {
		return nil
	}
	u := &Untranslated{Version: UntranslatedVersion, Source: source, Unknown: append([]comfyimport.Unknown{}, res.Unknown...), Entries: map[string]int{}}
	for _, e := range entries {
		u.Entries[e.Kind]++
	}
	return u
}

// JSON is the file as the person saves it.
func (u *Untranslated) JSON() []byte {
	out, _ := json.MarshalIndent(u, "", "  ")
	return append(out, '\n')
}
