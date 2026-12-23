package config

import (
	"os"
	"strings"
)

// partsengine.go: the parts of a song are always made by ACE-Step with a model that can extract and add, whatever made the song (openspec add-song-parts). The
// generator and the synthesis model of the project are those of its songs; a part track (`part_of`) is read and run with its own.

// partSynthPrefixes are the ACE-Step synthesis models that take extract, add and complete (the turbo ones do not), the preferred first.
var partSynthPrefixes = []string{"acestep-v15-xl-sft-", "acestep-v15-sft-", "acestep-v15-xl-base-", "acestep-v15-base-"}

// partBasePrefixes are the models that make a new part (lego): only the base ones give the part alone.
var partBasePrefixes = []string{"acestep-v15-xl-base-", "acestep-v15-base-"}

// PartBaseModel is the file `change` and `add` ask for when no base model is installed.
const PartBaseModel = "acestep-v15-base-Q8_0.gguf"

// HasPartBase reports whether a base model is installed, which changing and adding a part need.
func (c *Config) HasPartBase() bool { return c.partBase != "" }

// findPartSynth remembers the installed model the parts can use, "" when there is none.
func (c *Config) findPartSynth(statPath func(string) string) {
	c.partSynth, c.partBase = "", ""
	entries, err := os.ReadDir(statPath(c.Defaults.Music.ResolvedModelsDir()))
	if err != nil {
		return
	}
	first := func(prefixes []string) string {
		for _, p := range prefixes {
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), p) && strings.HasSuffix(e.Name(), ".gguf") {
					return e.Name()
				}
			}
		}
		return ""
	}
	c.partSynth, c.partBase = first(partSynthPrefixes), first(partBasePrefixes)
}

// PartsMusic is the music settings the part tracks run with: the project's when its songs are made by ACE-Step with a model that takes the parts, and otherwise
// ACE-Step with the installed model that does. The settings that belong to the other model (steps, shift, guidance, solver, adapter) are left to their defaults.
// With no such model installed the model stays as it was, and the validation says what to install.
func (c *Config) PartsMusic() *Music {
	m := c.Defaults.Music
	otherGenerator := m.ResolvedGenerator() != GeneratorACEStep
	turbo := strings.Contains(strings.ToLower(m.ResolvedSynth()), "turbo")
	if !otherGenerator && (!turbo || c.partSynth == "") {
		return m
	}
	var out Music
	if m != nil {
		out = *m
	}
	out.Generator = ""
	if turbo && c.partSynth != "" {
		out.SynthModel, out.synthAdopted = c.partSynth, false
		out.InferenceSteps, out.GuidanceScale, out.Shift, out.Solver = 0, nil, nil, ""
	}
	out.Adapter, out.AdapterScale = "", nil
	return &out
}

// ForTrack is the configuration a track is validated and run with: the project's, except for the part of a song, which uses PartsMusic.
func (c *Config) ForTrack(t Track) *Config {
	if t.PartOf == "" {
		return c
	}
	m := c.PartsMusic()
	if t.Task == TaskAdd && !t.PartRaw && c.partBase != "" { // a new take of a part: lego with a base model, whatever the project's
		var base Music
		if m != nil {
			base = *m
		}
		base.Generator, base.SynthModel, base.synthAdopted = "", c.partBase, false
		base.InferenceSteps, base.GuidanceScale, base.Shift, base.Solver = 0, nil, nil, ""
		base.Adapter, base.AdapterScale = "", nil
		m = &base
	}
	if m == c.Defaults.Music {
		return c
	}
	out := *c
	out.Defaults.Music = m
	return &out
}
