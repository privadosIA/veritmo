package models

import (
	"testing"

	"veritmo/internal/project/config"
)

// Every song generator says in the catalog what it is for, in both languages, and says the same in all its entries.
func TestCatalog_EveryMusicGeneratorSaysWhatItIsFor(t *testing.T) {
	said := map[string][2]string{}
	for _, e := range catalog {
		kind := e.Kind
		if kind == "music" {
			kind = config.GeneratorACEStep
		}
		for _, g := range config.MusicGenerators {
			if kind != g {
				continue
			}
			line := [2]string{e.Purpose, e.PurposeEN}
			if line[0] == "" || line[1] == "" {
				t.Errorf("%s does not say what it is for: %q", e.ID, line)
			}
			if old, ok := said[g]; ok && old != line {
				t.Errorf("%s says another thing than the rest of %s: %q", e.ID, g, line)
			}
			said[g] = line
		}
	}
	for _, g := range config.MusicGenerators {
		if _, ok := said[g]; !ok {
			t.Errorf("the catalog has no entry of %s", g)
		}
	}
}
