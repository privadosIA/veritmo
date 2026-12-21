package recipeimport

// options.go: what the caller can add to opening a file. Today it is a way of finding the models the file names among the installed ones by their hash
// (change import-every-generator, design D6); the plan stays pure: the matcher is the caller's.

import (
	"sort"

	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/config"
)

// Matcher finds an installed model file that is the one a file named, by the hashes it gave (full SHA-256, AutoV2, a shorter prefix). It returns the
// installed file's name and which hash matched. A model that was found by its name is not asked.
type Matcher func(ref comfyimport.ModelRef) (file, how string, ok bool)

type options struct{ matcher Matcher }

// Option changes how a file is opened.
type Option func(*options)

// WithMatcher gives the opening a way to find models by hash.
func WithMatcher(m Matcher) Option { return func(o *options) { o.matcher = m } }

func optionsOf(opts []Option) options {
	var o options
	for _, f := range opts {
		if f != nil {
			f(&o)
		}
	}
	return o
}

// matchModels renames, in the result, every model that is installed under another name than the file's: the scene then points to the installed file and the
// model is listed as found.
func matchModels(res *comfyimport.Result, lookup Lookup, match Matcher) {
	rename := map[string]string{}
	for i := range res.Models {
		m := &res.Models[i]
		if info := lookup(m.File); info.Present {
			continue // found by its name
		}
		file, how, ok := match(*m)
		if !ok || file == "" {
			continue
		}
		if file != m.File {
			rename[m.File] = file
		}
		m.File, m.Matched = file, how
	}
	if len(rename) == 0 {
		return
	}
	swap := func(f string) string {
		if n, ok := rename[f]; ok {
			return n
		}
		return f
	}
	swapLoRAs := func(list []config.LoRA) {
		for i := range list {
			list[i].File = swap(list[i].File)
		}
	}
	res.Defaults.Model = swap(res.Defaults.Model)
	if ms := res.Defaults.ModelSet; ms != nil {
		ms.DiffusionModel, ms.LLM, ms.VAE = swap(ms.DiffusionModel), swap(ms.LLM), swap(ms.VAE)
	}
	swapLoRAs(res.Defaults.LoRAs)
	swapLoRAs(res.Scene.LoRAs)
	froms := make([]string, 0, len(rename))
	for from := range rename {
		froms = append(froms, from)
	}
	sort.Strings(froms)
	for _, from := range froms {
		res.Report = append(res.Report, from+" is installed as "+rename[from]+" (same content)")
	}
}
