package capability

import (
	"fmt"
	"strconv"
	"strings"

	"veritmo/internal/platform/machine"
)

// The verdicts a row can get for a device.
const (
	Yes   = "yes"
	Tight = "tight"
	// YesSlow and TightSlow are a yes and a tight that need the low-VRAM mode: part of the model lives in the RAM and the work is slower. They are never read as a plain yes.
	YesSlow         = "yes-slow"
	TightSlow       = "tight-slow"
	No              = "no"
	Experimental    = "experimental"
	CPUSlowV        = "cpu-slow"
	CPUImpracticalV = "cpu-impractical"
	NotMeasured     = "not-measured"
)

const (
	// desktopReserveMB is what a desktop session takes of the card (as docs/INSTALL.md says).
	desktopReserveMB = 400
	// lowModeRAMSpareMB is what the machine keeps of its RAM beyond the row's ram_mb_low when the model is offloaded into it.
	lowModeRAMSpareMB = 4096
	// spareMB is what a row needs to have left, under the usable memory, to be a plain yes.
	spareMB = 1024
)

// Verdict is what one row gets for one device.
type Verdict struct {
	ID      string `json:"id"`
	Area    string `json:"area"`
	Title   Text   `json:"title"`
	Verdict string `json:"verdict"`
	Reason  Text   `json:"reason"`
	// Backend is the one the row would run with on the device (CUDA, Vulkan, Metal, CPU), empty when the verdict does not depend on one (the row needs
	// no video memory, or it does not fit the machine); Fallback says why it is not the one the person preferred, or the card's own, when that is so.
	// Both are for the code that plans an install, and are not part of the JSON the CLI and the API have always given.
	Backend  string `json:"-"`
	Fallback Text   `json:"-"`
	// AdvisedRAM says the verdict is "tight" only because the RAM is less than the model advises (SoftenAdvisedRAM): it runs, maybe, and it is for the person to
	// choose it, so a planner does not start with it chosen.
	AdvisedRAM bool `json:"-"`
}

// NeedsLowMode says the row (by id) does not fit the card as it is but does in the low-VRAM mode on this machine: the planner then runs its engine in that mode.
// A row the table does not have, or one with no measured figures for the mode, never does.
func NeedsLowMode(t Table, id string, m machine.Machine, gpu *machine.GPU) bool {
	for _, r := range t {
		if r.ID == id {
			return Verdict{Verdict: evaluateRowFor(r, m, Choice{GPU: gpu}).verdict}.Slow()
		}
	}
	return false
}

// Slow says the verdict is a yes or a tight that needs the low-VRAM mode: the planner then runs the engine with the weights offloaded to the RAM
// (render.Model.LowVRAM). Nothing sets that by hand.
func (v Verdict) Slow() bool { return v.Verdict == YesSlow || v.Verdict == TightSlow }

// Choice is the device the verdicts are for: a card (nil: the CPU) and, optionally, the backend the person prefers on it (the card's own when empty;
// Vulkan on an NVIDIA card, for example). An engine that cannot serve the preferred backend falls back, and says so in the verdict.
type Choice struct {
	GPU    *machine.GPU
	Prefer string
}

// Resolve picks the device: "auto" is the first graphic card of the machine, or the CPU when it has none; "gpu:<n>" is
// the card at that position of the machine's list; "cpu" is the CPU view, as on a machine without a card. A nil card
// means the CPU.
func Resolve(m machine.Machine, device string) (*machine.GPU, error) {
	switch d := strings.TrimSpace(device); {
	case d == "" || d == "auto":
		if len(m.GPUs) == 0 {
			return nil, nil
		}
		return &m.GPUs[0], nil
	case d == "cpu":
		return nil, nil
	case strings.HasPrefix(d, "gpu:"):
		i, err := strconv.Atoi(strings.TrimPrefix(d, "gpu:"))
		if err != nil || i < 0 || i >= len(m.GPUs) {
			return nil, fmt.Errorf("device %q: the machine has %d graphic card(s)", device, len(m.GPUs))
		}
		return &m.GPUs[i], nil
	}
	return nil, fmt.Errorf("device %q: use auto, cpu or gpu:<n>", device)
}

// Evaluate gives every row a verdict for the machine and the card (nil: the CPU). It reads nothing: the same inputs give
// the same verdicts.
func Evaluate(t Table, m machine.Machine, gpu *machine.GPU) []Verdict {
	return EvaluateFor(t, m, Choice{GPU: gpu})
}

// EvaluateFor is Evaluate for a choice of device: the card and, when it is given, the backend preferred on it. Each row runs with the preferred backend
// if its engine has it, else with the card's own, else (an engine that only has Vulkan, on a machine with a loader) with Vulkan, else on the CPU.
// Preferring the CPU is the CPU view, as having no card is.
func EvaluateFor(t Table, m machine.Machine, c Choice) []Verdict {
	if c.Prefer == CPU {
		c = Choice{}
	}
	if c.GPU != nil && c.Prefer == c.GPU.Backend {
		c.Prefer = "" // preferring what the card uses is not preferring anything: it is automatic
	}
	out := make([]Verdict, 0, len(t))
	for _, r := range t {
		e := evaluateRowFor(r, m, c)
		out = append(out, Verdict{ID: r.ID, Area: r.Area, Title: r.Title, Verdict: e.verdict, Reason: e.why, Backend: e.backend, Fallback: e.fallback})
	}
	return out
}

// SoftenAdvisedRAM says "tight" instead of "no" for a row that is a no only because of the RAM its table row asks for, when the model of the row advises that RAM
// and does not measure it (catalog `min_ram_advised`): the same account the status of a model makes (capability.Assess), so the install page and the panel say one
// thing. Whatever the row says with that RAM (a card that is too small, for example) stays; a verdict that is not a no, or a no for something else, comes back as it was.
func SoftenAdvisedRAM(t Table, m machine.Machine, c Choice, v Verdict) Verdict {
	if v.Verdict != No || m.RAMMB <= 0 {
		return v
	}
	var r *Row
	for i := range t {
		if t[i].ID == v.ID {
			r = &t[i]
		}
	}
	if r == nil || r.RAMMB <= m.RAMMB {
		return v
	}
	if c.Prefer == CPU {
		c = Choice{}
	}
	if c.GPU != nil && c.Prefer == c.GPU.Backend {
		c.Prefer = ""
	}
	more := m
	more.RAMMB = r.RAMMB
	again := evaluateRowFor(*r, more, c)
	if again.verdict == No {
		return v
	}
	v.Backend, v.Fallback, v.AdvisedRAM = again.backend, again.fallback, true
	v.Verdict = again.verdict
	if again.verdict == Yes {
		v.Verdict = Tight
	}
	v.Reason = Text{
		ES: fmt.Sprintf("puede que no vaya: se recomiendan %s de RAM (no es un mínimo medido) y la máquina tiene %s", gb(r.RAMMB), gb(m.RAMMB)),
		EN: fmt.Sprintf("it may not run: %s of RAM are recommended (not a measured minimum) and the machine has %s", gb(r.RAMMB), gb(m.RAMMB))}
	return v
}

// rowEval is what the evaluation of one row finds.
type rowEval struct {
	verdict  string
	why      Text
	backend  string
	fallback Text
}

func evaluateRow(r Row, m machine.Machine, gpu *machine.GPU) (string, Text) {
	e := evaluateRowFor(r, m, Choice{GPU: gpu})
	return e.verdict, e.why
}

func evaluateRowFor(r Row, m machine.Machine, c Choice) rowEval {
	gpu := c.GPU
	if m.RAMMB > 0 && r.RAMMB > m.RAMMB {
		return rowEval{verdict: No, why: Text{
			ES: fmt.Sprintf("necesita %s de RAM y la máquina tiene %s", gb(r.RAMMB), gb(m.RAMMB)),
			EN: fmt.Sprintf("needs %s of RAM and the machine has %s", gb(r.RAMMB), gb(m.RAMMB)),
		}}
	}
	if gpu == nil {
		v, why := cpuVerdict(r, Text{})
		e := rowEval{verdict: v, why: why}
		if r.HasBackend(CPU) {
			e.backend = CPU
		}
		return e
	}
	if r.VRAMMB != nil && *r.VRAMMB == 0 {
		return rowEval{verdict: Yes, why: Text{ES: "no necesita memoria de vídeo", EN: "needs no video memory"}}
	}

	backend, fallback, ok := backendFor(r, m, gpu, c.Prefer)
	if !ok {
		prefix := Text{
			ES: fmt.Sprintf("este motor no tiene backend %s", gpu.Backend),
			EN: fmt.Sprintf("no %s for this engine", gpu.Backend),
		}
		v, why := cpuVerdict(r, prefix)
		e := rowEval{verdict: v, why: why, fallback: prefix}
		if r.HasBackend(CPU) {
			e.backend = CPU
		}
		return e
	}
	if r.VRAMMB == nil {
		return rowEval{verdict: NotMeasured, why: Text{ES: "nadie ha medido su memoria de vídeo", EN: "its video memory has not been measured"}, backend: backend, fallback: fallback}
	}
	if gpu.VRAMMB == nil {
		return rowEval{verdict: NotMeasured, why: Text{ES: "no se pudo leer la memoria de la tarjeta", EN: "the card's memory could not be read"}, backend: backend, fallback: fallback}
	}
	usable := *gpu.VRAMMB - desktopReserveMB
	need := *r.VRAMMB
	fit := Text{
		ES: fmt.Sprintf("necesita %s de memoria de vídeo; la tarjeta ofrece %s (%s con el escritorio) y sobran %s", gb(need), gb(*gpu.VRAMMB), gb(usable), gb(max(usable-need, 0))),
		EN: fmt.Sprintf("needs %s of video memory; the card has %s (%s with the desktop) and %s are left", gb(need), gb(*gpu.VRAMMB), gb(usable), gb(max(usable-need, 0))),
	}
	e := rowEval{backend: backend, fallback: fallback}
	switch {
	case need > usable:
		e.verdict, e.why = No, Text{
			ES: fmt.Sprintf("necesita %s de memoria de vídeo y la tarjeta ofrece %s", gb(need), gb(usable)),
			EN: fmt.Sprintf("needs %s of video memory and the card offers %s", gb(need), gb(usable)),
		}
		if v, why, ok := lowMode(r, m, gpu, usable, backend); ok {
			e.verdict, e.why = v, why
		}
	case need > usable-spareMB:
		e.verdict, e.why = withVulkan(Tight, backend, r, fit)
	default:
		e.verdict, e.why = withVulkan(Yes, backend, r, fit)
	}
	return e
}

// lowMode is the verdict of a row that does not fit the card as it is but does in the low-VRAM mode (the weights offloaded to the RAM, the text encoder on the CPU,
// the VAE in tiles): yes-slow or tight-slow, with the reason saying part of the model lives in RAM and it is slower. It needs the row's measured figures for the mode,
// a card with its own memory (not an Apple one, where there is nothing to offload to) and a machine whose RAM covers ram_mb_low and keeps 4 GB; otherwise ok is false.
func lowMode(r Row, m machine.Machine, gpu *machine.GPU, usable int, backend string) (string, Text, bool) {
	if r.VRAMLowModeMB == nil || gpu.Unified || m.RAMMB <= 0 {
		return "", Text{}, false
	}
	low := *r.VRAMLowModeMB
	if low > usable || m.RAMMB < r.RAMLowModeMB+lowModeRAMSpareMB {
		return "", Text{}, false
	}
	why := Text{
		ES: fmt.Sprintf("cabe con parte del modelo en la RAM (%s de memoria de vídeo y %s de RAM); más lento", gb(low), gb(r.RAMLowModeMB)),
		EN: fmt.Sprintf("fits with part of the model in RAM (%s of video memory and %s of RAM); slower", gb(low), gb(r.RAMLowModeMB)),
	}
	v := YesSlow
	if low > usable-spareMB {
		v = TightSlow
	}
	if backend == machine.BackendVulkan && r.Evidence[Vulkan] != EvidenceMeasured {
		return Experimental, Text{ES: why.ES + "; Vulkan es experimental", EN: why.EN + "; Vulkan is experimental"}, true
	}
	return v, why, true
}

// withVulkan turns a fit into experimental when the backend is Vulkan and the row has not been run on it (its evidence for
// "vulkan" is not "measured"): it is never a plain yes until a card has run it, and then it is.
func withVulkan(v, backend string, r Row, why Text) (string, Text) {
	if backend != machine.BackendVulkan || r.Evidence[Vulkan] == EvidenceMeasured {
		return v, why
	}
	return Experimental, Text{ES: why.ES + "; Vulkan es experimental", EN: why.EN + "; Vulkan is experimental"}
}

// backendFor is the backend the row would use on the card: the preferred one when the engine has it, else the card's own, or, for an engine that only
// has Vulkan (the ncnn programs, which also run on NVIDIA cards), Vulkan when the machine has a loader. When it is not the one the person preferred it
// also says why, in both languages. ok is false when the engine has none of them.
func backendFor(r Row, m machine.Machine, gpu *machine.GPU, prefer string) (backend string, fallback Text, ok bool) {
	if prefer != "" && r.HasBackend(prefer) {
		return prefer, Text{}, true
	}
	switch {
	case r.HasBackend(gpu.Backend):
		backend = gpu.Backend
	case r.HasBackend(Vulkan) && m.Vulkan:
		backend = Vulkan
	default:
		return "", Text{}, false
	}
	if prefer != "" && prefer != backend {
		fallback = Text{
			ES: fmt.Sprintf("se pidió %s, pero este motor no lo tiene: usa %s", backendName(prefer), backendName(backend)),
			EN: fmt.Sprintf("%s was chosen, but this engine does not have it: it uses %s", backendName(prefer), backendName(backend)),
		}
	}
	return backend, fallback, true
}

// backendName writes a backend the way the pages do.
func backendName(b string) string {
	switch b {
	case CUDA:
		return "CUDA"
	case Vulkan:
		return "Vulkan"
	case Metal:
		return "Metal"
	case CPU:
		return "CPU"
	}
	return b
}

// cpuVerdict is the verdict on the CPU. An engine with no CPU backend cannot run there at all.
func cpuVerdict(r Row, prefix Text) (string, Text) {
	join := func(a, b string) string {
		if a == "" {
			return b
		}
		return a + ": " + b
	}
	if !r.HasBackend(CPU) {
		return No, Text{ES: join(prefix.ES, "este motor no funciona en la CPU"), EN: join(prefix.EN, "this engine does not run on the CPU")}
	}
	switch r.CPU {
	case CPUUsable:
		return Yes, Text{ES: join(prefix.ES, "funciona en la CPU en minutos"), EN: join(prefix.EN, "runs on the CPU in minutes")}
	case CPUSlow:
		return CPUSlowV, Text{ES: join(prefix.ES, "funciona en la CPU, en decenas de minutos o más"), EN: join(prefix.EN, "runs on the CPU, in tens of minutes or more")}
	case CPUImpractical:
		return CPUImpracticalV, Text{ES: join(prefix.ES, "en la CPU tarda horas por resultado"), EN: join(prefix.EN, "takes hours per result on the CPU")}
	}
	return NotMeasured, Text{ES: join(prefix.ES, "nadie lo ha probado en la CPU"), EN: join(prefix.EN, "nobody has tried it on the CPU")}
}

// gb writes a figure in MB as GB with one decimal, without a trailing ".0".
func gb(mb int) string {
	return strings.TrimSuffix(strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64), ".0") + " GB"
}

// RowByID is the row of the table with that id, or nil.
func RowByID(t Table, id string) *Row {
	for i := range t {
		if t[i].ID == id {
			return &t[i]
		}
	}
	return nil
}
