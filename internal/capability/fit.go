package capability

import (
	"fmt"
	"math"

	"veritmo/internal/platform/machine"
)

// fit.go: what one model does on THIS machine (spec "models in the folder"): ready, tight or slow, or too much for it, with the reasons in both languages.
// A file in the folder says nothing about whether it will run: this is the single calculation the API, the installer page and Crear read. It reuses the
// comparison the generation plan makes (Fits) and the verdicts of the table of features (a row of the table is the model's row when it names it).
// It is a warning, never a block: what was accepted before is accepted now.

// The statuses of a model on a machine.
const (
	FitReady   = "ready"   // it fits and nothing is wrong
	FitTight   = "tight"   // it fits just, or runs slow (the reasons say which)
	FitUnfit   = "unfit"   // it will not run: not enough video memory or RAM, a program or files missing
	FitUnknown = "unknown" // nobody knows what it needs (a model of the person's own, outside the catalog): never «ready»
)

// How much a reason matters: it blocks the model, it warns, or it only informs.
const (
	SevBlocks = "blocks"
	SevWarn   = "warn"
	SevInfo   = "info"
)

// The codes of the reasons, in the order they are told.
const (
	ReasonMissingProgram = "missing_program" // detail: program, setup_feature
	ReasonMissingFiles   = "missing_files"   // detail: files
	ReasonIncompleteFile = "incomplete_files"
	ReasonAgeJudge       = "no_age_judge" // the model only runs with a local model that checks the age
	ReasonNoRAM          = "no_ram"       // detail: needed_gb, have_gb
	ReasonRAMAdvised     = "ram_advised"  // detail: advised_gb, have_gb; warn: the RAM is less than what is advised, which is not a measured minimum
	ReasonNoVRAM         = "no_vram"      // detail: needed_gb, largest_gb
	ReasonTightVRAM      = "tight_vram"   // detail: needed_gb, largest_gb
	ReasonSlow           = "slow"         // detail: why (low_vram_mode, cpu, cpu_impractical)
	ReasonExperimental   = "experimental" //
	ReasonUnknown        = "unknown_requirements"
	ReasonLicence        = "licence_unaccepted" // detail: licence_id; warn, it never changes the status
)

// FitReason is one thing about a model on this machine.
type FitReason struct {
	Code     string         `json:"code"`
	Severity string         `json:"severity"`
	Text     Text           `json:"text"`
	Detail   map[string]any `json:"detail,omitempty"`
}

// Fit is the answer: the status and every reason, in reading order (program, files, RAM, video memory, tight or slow, licence).
type Fit struct {
	Status  string      `json:"status"`
	Reasons []FitReason `json:"reasons"`
}

// Needs are the requirements a catalog entry declares: video memory and RAM, 0 when it says none.
type Needs struct {
	VRAMMB   int
	MinRAMGB int
	// RAMAdvised says MinRAMGB is what is advised, not a measured minimum: a machine with less is "tight" (it may not run), not "does not fit".
	RAMAdvised bool
	// CPUOnly marks a model that runs on the processor by design (voices, the lyrics reader): it has no video memory to check and is known all the same.
	CPUOnly bool
}

// Known says the requirements are known: some figure, or a model that runs on the CPU, or a row of the table that speaks for it.
func (n Needs) Known(row *Row) bool { return n.VRAMMB > 0 || n.MinRAMGB > 0 || n.CPUOnly || row != nil }

// ramReserveGB is what the system keeps for itself out of what a machine sells: a computer of 24 GB reports about 23.4 and one of 16 about 15.6.
const ramReserveGB = 0.9

// RAMGB is the machine's memory in whole GB as it is sold: the reserve of the system is added back before the figure is cut (23.4 GB is a 24 GB machine, 15.6
// a 16 GB one; a container of 20 GB stays at 20). The generation plan and the status of a model both read the memory through it, so there is one account.
func RAMGB(ramMB int) int {
	if ramMB <= 0 {
		return 0
	}
	return int(math.Floor(float64(ramMB)/1024 + ramReserveGB))
}

// Fits says whether the needs fit a card of vramMB and a machine of ramGB (0: not known, which is never a reason to say no for the RAM). The generation plan
// decides what an image or video model can be used with by this very comparison.
func Fits(n Needs, vramMB, ramGB int) bool {
	return n.VRAMMB <= vramMB && (n.MinRAMGB == 0 || ramGB == 0 || n.MinRAMGB <= ramGB)
}

// LargestCard is the memory of the biggest card of the machine (0 when it has none or none could be read) and whether it has one.
func LargestCard(m machine.Machine) (mb int, has bool, gpu *machine.GPU) {
	for i := range m.GPUs {
		has = true
		if v := m.GPUs[i].VRAMMB; v != nil && *v >= mb {
			mb, gpu = *v, &m.GPUs[i]
		}
	}
	if gpu == nil && has {
		gpu = &m.GPUs[0]
	}
	return
}

// RowOf finds the row of the table that is the model's (its Model or one of its Also), nil when none is.
func RowOf(t Table, modelID string) *Row {
	if modelID == "" {
		return nil
	}
	for i := range t {
		if t[i].Model == modelID {
			return &t[i]
		}
	}
	for i := range t {
		for _, a := range t[i].Also {
			if a == modelID {
				return &t[i]
			}
		}
	}
	return nil
}

// Assess is what a model does on the machine for what it needs and what its row of the table says. The memory is the TOTAL one (in a container, the
// container's: the machine already carries it so), never what is free now. It does not look at files, programs or licences: Merge adds those.
func Assess(n Needs, row *Row, m machine.Machine, t Table) Fit {
	f := Fit{Reasons: []FitReason{}}
	if !n.Known(row) {
		f.Status = FitUnknown
		f.Reasons = append(f.Reasons, FitReason{Code: ReasonUnknown, Severity: SevWarn, Text: Text{
			ES: "no sabemos qué necesita este modelo: que esté en la carpeta no quiere decir que funcione aquí",
			EN: "we do not know what this model needs: being in the folder does not mean it will run here"}})
		return f
	}
	ramGB, have := RAMGB(m.RAMMB), m.RAMMB
	vram, hasCard, big := LargestCard(m)
	if row != nil && row.RAMMB > 0 && n.MinRAMGB*1024 < row.RAMMB {
		n.MinRAMGB = int(math.Ceil(float64(row.RAMMB) / 1024)) // the table knows more than the entry
		n.RAMAdvised = false                                   // and what the table says is measured
	}
	if n.MinRAMGB > 0 && ramGB > 0 && n.MinRAMGB > ramGB && n.RAMAdvised {
		f.Reasons = append(f.Reasons, FitReason{Code: ReasonRAMAdvised, Severity: SevWarn, Text: Text{
			ES: fmt.Sprintf("puede que no vaya: se recomiendan %d GB de RAM (no es un mínimo medido) y esta máquina tiene %d GB", n.MinRAMGB, ramGB),
			EN: fmt.Sprintf("it may not run: %d GB of RAM are recommended (not a measured minimum) and this machine has %d GB", n.MinRAMGB, ramGB)},
			Detail: map[string]any{"advised_gb": n.MinRAMGB, "have_gb": ramGB, "have_mb": have}})
	} else if n.MinRAMGB > 0 && ramGB > 0 && n.MinRAMGB > ramGB {
		f.Reasons = append(f.Reasons, FitReason{Code: ReasonNoRAM, Severity: SevBlocks, Text: Text{
			ES: fmt.Sprintf("falta memoria RAM: pide %d GB y esta máquina tiene %d GB", n.MinRAMGB, ramGB),
			EN: fmt.Sprintf("not enough RAM: it needs %d GB and this machine has %d GB", n.MinRAMGB, ramGB)},
			Detail: map[string]any{"needed_gb": n.MinRAMGB, "have_gb": ramGB, "have_mb": have}})
	}
	if n.VRAMMB > 0 && !n.CPUOnly {
		need := int(math.Round(float64(n.VRAMMB) / 1024))
		largest := int(math.Round(float64(vram) / 1024))
		switch {
		case !hasCard:
			f.Reasons = append(f.Reasons, FitReason{Code: ReasonNoVRAM, Severity: SevBlocks, Text: Text{
				ES: fmt.Sprintf("no cabe: pide una tarjeta con %d GB de memoria de vídeo y esta máquina no tiene tarjeta gráfica", need),
				EN: fmt.Sprintf("it does not fit: it needs a card with %d GB of video memory and this machine has no graphics card", need)},
				Detail: map[string]any{"needed_gb": need, "largest_gb": 0}})
		case big != nil && big.VRAMMB == nil:
			// the card's memory could not be read: nothing to compare, and nothing is claimed
		case !Fits(Needs{VRAMMB: n.VRAMMB}, vram, 0):
			f.Reasons = append(f.Reasons, FitReason{Code: ReasonNoVRAM, Severity: SevBlocks, Text: Text{
				ES: fmt.Sprintf("no cabe en la tarjeta: pide %d GB de memoria de vídeo y la mayor tiene %d GB", need, largest),
				EN: fmt.Sprintf("it does not fit the card: it needs %d GB of video memory and the largest has %d GB", need, largest)},
				Detail: map[string]any{"needed_gb": need, "largest_gb": largest}})
		}
	}
	// what the table of features says about this machine, when the model has a row: tight, slow, or only on the CPU
	if row != nil {
		blocked := len(f.Reasons) > 0
		v := evaluateRowFor(*row, m, Choice{GPU: big})
		switch v.verdict {
		case Tight:
			if !blocked {
				f.Reasons = append(f.Reasons, FitReason{Code: ReasonTightVRAM, Severity: SevWarn, Text: v.why, Detail: map[string]any{"verdict": v.verdict}})
			}
		case YesSlow, TightSlow:
			f.Reasons = append(f.Reasons, FitReason{Code: ReasonSlow, Severity: SevWarn, Text: v.why, Detail: map[string]any{"why": "low_vram_mode", "verdict": v.verdict}})
			dropVRAMBlock(&f) // it fits in the low-VRAM mode: slower, not impossible
		case CPUSlowV:
			f.Reasons = append(f.Reasons, FitReason{Code: ReasonSlow, Severity: SevWarn, Text: v.why, Detail: map[string]any{"why": "cpu", "verdict": v.verdict}})
			dropVRAMBlock(&f)
		case CPUImpracticalV:
			f.Reasons = append(f.Reasons, FitReason{Code: ReasonSlow, Severity: SevWarn, Text: v.why, Detail: map[string]any{"why": "cpu_impractical", "verdict": v.verdict}})
			dropVRAMBlock(&f)
		case Experimental:
			f.Reasons = append(f.Reasons, FitReason{Code: ReasonExperimental, Severity: SevWarn, Text: Text{
				ES: "experimental en esta tarjeta: " + v.why.ES, EN: "experimental on this card: " + v.why.EN}, Detail: map[string]any{"verdict": v.verdict}})
		case No:
			if hasCode(f, ReasonRAMAdvised) {
				// the row says "no" for the RAM, which the entry only advises: if with the RAM it asks for the row is not a no, RAM was the only reason and the
				// advice above already says it (tight); a no for anything else still blocks
				more := m
				more.RAMMB = max(m.RAMMB, row.RAMMB)
				if again := evaluateRowFor(*row, more, Choice{GPU: big}); again.verdict != No {
					break
				}
			}
			if !hasCode(f, ReasonNoVRAM) && !hasCode(f, ReasonNoRAM) {
				f.Reasons = append(f.Reasons, FitReason{Code: ReasonNoVRAM, Severity: SevBlocks, Text: Text{
					ES: "no cabe en esta máquina: " + v.why.ES, EN: "it does not fit this machine: " + v.why.EN}, Detail: map[string]any{"verdict": v.verdict}})
			}
		}
	}
	f.Status = statusOf(f.Reasons)
	return f
}

func hasCode(f Fit, code string) bool {
	for _, r := range f.Reasons {
		if r.Code == code {
			return true
		}
	}
	return false
}

// dropVRAMBlock removes the «does not fit the card» reason: the row says it runs in the low-VRAM mode or on the CPU, slower.
func dropVRAMBlock(f *Fit) {
	keep := f.Reasons[:0]
	for _, r := range f.Reasons {
		if r.Code != ReasonNoVRAM {
			keep = append(keep, r)
		}
	}
	f.Reasons = keep
}

// statusOf is the status the reasons give: unfit when one blocks, tight when one warns (the licence never counts), ready when none does.
func statusOf(rs []FitReason) string {
	status := FitReady
	for _, r := range rs {
		switch {
		case r.Severity == SevBlocks:
			return FitUnfit
		case r.Severity == SevWarn && r.Code != ReasonLicence:
			status = FitTight
		}
	}
	return status
}

// order is the reading order of the reasons: program, files, RAM, video memory, tight or slow, licence.
var reasonOrder = map[string]int{ReasonMissingProgram: 0, ReasonMissingFiles: 1, ReasonIncompleteFile: 1, ReasonAgeJudge: 2, ReasonNoRAM: 3, ReasonRAMAdvised: 3, ReasonNoVRAM: 4, ReasonTightVRAM: 5, ReasonSlow: 5, ReasonExperimental: 5, ReasonUnknown: 6, ReasonLicence: 7}

// Merge adds reasons that come from elsewhere (a program that is missing, files that are incomplete, a licence not accepted) to a fit, puts them in reading
// order and recomputes the status. An unknown model stays unknown, but its blocking reasons still show.
func Merge(f Fit, extra ...FitReason) Fit {
	was := f.Status
	f.Reasons = append(append([]FitReason{}, f.Reasons...), extra...)
	// stable by reading order
	for i := 1; i < len(f.Reasons); i++ {
		for j := i; j > 0 && reasonOrder[f.Reasons[j].Code] < reasonOrder[f.Reasons[j-1].Code]; j-- {
			f.Reasons[j], f.Reasons[j-1] = f.Reasons[j-1], f.Reasons[j]
		}
	}
	f.Status = statusOf(f.Reasons)
	if was == FitUnknown && f.Status != FitUnfit {
		f.Status = FitUnknown
	}
	return f
}
