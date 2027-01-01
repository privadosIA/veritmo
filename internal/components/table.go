package components

import (
	"fmt"
	"slices"
	"sort"

	"veritmo/internal/capability"
)

// SupportEngines are programs that serve every feature rather than one row of the capability table (the table has no row for them; yt-dlp has its own, optional):
// their entries need no engine in the table.
var SupportEngines = []string{"ffmpeg", "ffprobe"}

// LocalEngines are engines of the capability table that are built on the machine and never in the manifest (Ideogram 4.6's own build of sd,
// scripts/build-sd.sh with SD_VARIANT=ideogram): the table lists them, the manifest needs no entry for them.
var LocalEngines = []string{"sd-ideogram"}

// CheckAgainstTable compares the manifest with the capability table in both directions: every backend the table lists for
// an engine has an entry for some system, and no entry has an engine or a backend the table does not list. Engines in skip
// are not required to have entries yet (the table may name an engine whose entries are still to be written); entries that
// exist for them are still checked.
func CheckAgainstTable(m Manifest, t capability.Table, skip ...string) error {
	table := map[string]map[string]bool{} // engine -> backends of the table
	for _, r := range t {
		if table[r.Engine] == nil {
			table[r.Engine] = map[string]bool{}
		}
		for _, b := range r.Backends {
			table[r.Engine][b] = true
		}
	}
	have := map[string]map[string]bool{} // engine -> backends with an entry
	var errs []string
	for _, e := range m.Components {
		backends, known := table[e.Engine]
		if !known && slices.Contains(SupportEngines, e.Engine) {
			continue
		}
		if !known {
			errs = append(errs, fmt.Sprintf("%s: engine %q is not in the capability table", e.Key(), e.Engine))
			continue
		}
		if have[e.Engine] == nil {
			have[e.Engine] = map[string]bool{}
		}
		for _, b := range e.ServedBackends() {
			have[e.Engine][b] = true
			if !backends[b] {
				errs = append(errs, fmt.Sprintf("%s: the capability table does not list %s for %s", e.Key(), b, e.Engine))
			}
		}
	}
	engines := make([]string, 0, len(table))
	for eng := range table {
		engines = append(engines, eng)
	}
	sort.Strings(engines)
	for _, eng := range engines {
		if slices.Contains(skip, eng) || slices.Contains(LocalEngines, eng) {
			continue
		}
		var missing []string
		for b := range table[eng] {
			if !have[eng][b] {
				missing = append(missing, b)
			}
		}
		sort.Strings(missing)
		for _, b := range missing {
			errs = append(errs, fmt.Sprintf("the capability table lists %s for %s and the manifest has no entry for it", b, eng))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("components: %v", errs)
	}
	return nil
}
