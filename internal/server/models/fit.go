package models

// fit.go: what each model does on THIS machine, for GET /api/assets and GET /api/assets/catalog. The calculation is capability.Assess (the one the generation
// plan also uses); this adds what only the server knows: whether the program is installed, whether the files are whole and whether the licence was accepted.

import (
	"sync"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
	"veritmo/internal/server/modelcat"
)

var (
	fitTable     capability.Table
	fitTableOnce sync.Once
)

func featureTable() capability.Table {
	fitTableOnce.Do(func() { fitTable, _ = capability.Load() })
	return fitTable
}

// FitOf is the status of a catalog entry on the machine m. Only sizes and directory entries were read (to set Installed and Incomplete).
func (h *Handler) FitOf(e modelcat.Entry, m machine.Machine) capability.Fit {
	tb := featureTable()
	f := capability.Assess(capability.Needs{VRAMMB: e.VRAMMB, MinRAMGB: e.MinRAMGB, RAMAdvised: e.MinRAMAdvised, CPUOnly: capability.CPUOnlyKinds[e.Kind]}, capability.RowOf(tb, e.ID), m, tb)
	var extra []capability.FitReason
	if p, ok := capability.ProgramOf(e.ID, e.Kind, tb); ok {
		if missing := h.missingProgram(e.Kind, p); len(missing) > 0 {
			extra = append(extra, capability.MissingProgram(missing, p.Feature, tb))
		}
	}
	if capability.NeedsAgeJudge[e.ID] && h.host.AgeJudgeMissing() {
		extra = append(extra, capability.MissingAgeJudge())
	}
	if e.Incomplete {
		extra = append(extra, capability.IncompleteFiles(e.MissingFiles))
	}
	return capability.Merge(f, extra...)
}

// unknownFit is the status of a file that belongs to no entry of the catalog: nobody knows what it needs, so it is never "ready".
func unknownFit(m machine.Machine) capability.Fit {
	return capability.Assess(capability.Needs{}, nil, m, featureTable())
}

// missingProgram lists the programs of a kind of model that are not found: its binaries, or the service of a generator.
func (h *Handler) missingProgram(kind string, p capability.KindProgram) []string {
	if p.Service {
		if name := p.ServiceName(kind); h.host.ServiceMissing(name) {
			return []string{name}
		}
		return nil
	}
	var out []string
	for _, b := range p.Bins {
		if _, err := h.host.LookPath(b); err != nil {
			out = append(out, b)
		}
	}
	return out
}

// FitHere is the status of a catalog entry on this machine, as the server reads it (the same machine and the same programs as GET /api/assets/catalog): what
// the lists that other families make for a selector carry.
func (h *Handler) FitHere(e modelcat.Entry) capability.Fit { return h.FitOf(e, h.host.Machine()) }
