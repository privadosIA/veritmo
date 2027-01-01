package capability

import (
	"strconv"

	"veritmo/internal/platform/machine"
)

func itoa(i int) string { return strconv.Itoa(i) }

// Area is a group of features the report shows together.
type Area struct {
	ID       string    `json:"id"`
	Title    Text      `json:"title"`
	Verdicts []Verdict `json:"verdicts"`
}

// DeviceInfo is the device the verdicts are for.
type DeviceInfo struct {
	// Requested is what was asked for (auto, cpu, gpu:<n>); Resolved is what it became (cpu or gpu:<n>).
	Requested string `json:"requested"`
	Resolved  string `json:"resolved"`
	Name      string `json:"name"`
	// Backend is the backend preferred on the card when it is not the card's own (Vulkan on an NVIDIA card); absent otherwise.
	Backend string `json:"backend,omitempty"`
}

// Report is the answer of `veritmo machine --json` and GET /api/machine: the machine, the device chosen and the verdict of
// every feature, grouped by area.
type Report struct {
	Machine machine.Machine `json:"machine"`
	Device  DeviceInfo      `json:"device"`
	// Tier is the machine's level and its plain summary, what is shown first (tier.go).
	Tier  Tier   `json:"tier"`
	Areas []Area `json:"areas"`
	// CPUNote is set when the device is the CPU or some features fall back to it: almost everything can run there with
	// plenty of time, and diffusion video takes hours per clip.
	CPUNote *Text `json:"cpu_note,omitempty"`
}

// CPUNoteText is the line the installer and the report show when the CPU is in play.
var CPUNoteText = Text{
	ES: "Casi todo puede funcionar en la CPU si tienes mucho tiempo; el vídeo por difusión tarda horas por clip.",
	EN: "Almost everything can run on the CPU if you have plenty of time; diffusion video takes hours per clip.",
}

var areaOrder = []struct {
	id    string
	title Text
}{
	{"pictures", Text{"Imágenes", "Pictures"}},
	{"retouch", Text{"Retoque", "Retouch"}},
	{"video", Text{"Vídeo", "Video"}},
	{"music", Text{"Música", "Music"}},
	{"3d", Text{"3D", "3D"}},
	{"motion", Text{"Gráficos animados", "Motion graphics"}},
	{"lyrics", Text{"Letras", "Lyrics"}},
	{"sources", Text{"Fuentes", "Sources"}},
}

// BuildReport evaluates the table for the machine and the device ("auto", "cpu" or "gpu:<n>").
func BuildReport(t Table, m machine.Machine, device string) (Report, error) {
	return BuildReportFor(t, m, device, "")
}

// BuildReportFor is BuildReport for a device and the backend preferred on its card (see EvaluateFor); empty for the card's own.
func BuildReportFor(t Table, m machine.Machine, device, prefer string) (Report, error) {
	gpu, err := Resolve(m, device)
	if err != nil {
		return Report{}, err
	}
	if device == "" {
		device = "auto"
	}
	rep := Report{Machine: m, Device: DeviceInfo{Requested: device, Resolved: "cpu", Name: m.CPUModel}}
	if gpu != nil {
		for i := range m.GPUs {
			if &m.GPUs[i] == gpu {
				rep.Device.Resolved = "gpu:" + itoa(i)
			}
		}
		rep.Device.Name = gpu.Name
		if prefer != "" && prefer != gpu.Backend {
			rep.Device.Backend = prefer
		}
	}
	verdicts := EvaluateFor(t, m, Choice{GPU: gpu, Prefer: prefer})
	rep.Tier = ComputeTier(t, verdicts)
	cpuInPlay := gpu == nil
	for _, a := range areaOrder {
		area := Area{ID: a.id, Title: a.title, Verdicts: []Verdict{}}
		for _, v := range verdicts {
			if v.Area == a.id {
				area.Verdicts = append(area.Verdicts, v)
				cpuInPlay = cpuInPlay || v.Verdict == CPUSlowV || v.Verdict == CPUImpracticalV
			}
		}
		if len(area.Verdicts) > 0 {
			rep.Areas = append(rep.Areas, area)
		}
	}
	if cpuInPlay {
		n := CPUNoteText
		rep.CPUNote = &n
	}
	return rep, nil
}
