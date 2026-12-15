package setup

import (
	"fmt"
	"strconv"
	"strings"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

// DeviceOption is one entry of the choice of device on the features screen: what the page shows and what it sends back (Device and Backend are the two
// fields of Choices). The page does not make the list up: the machine does.
type DeviceOption struct {
	ID      string `json:"id"`
	Device  string `json:"device"`
	Backend string `json:"backend,omitempty"`
	// Label says the card, its memory when known and the backend, in both languages.
	Label capability.Text `json:"label"`
	// Experimental marks a backend that no card has measured yet (Vulkan).
	Experimental bool `json:"experimental,omitempty"`
}

// RecordedDevice is the device an install was made for, read from its record, and whether it is locked: once engines are installed they are the variants
// of that device, and a second variant would overwrite the first (openspec/changes/setup-choose-backend, design Non-goals).
type RecordedDevice struct {
	Device  string `json:"device"`
	Backend string `json:"backend,omitempty"`
	Locked  bool   `json:"locked"`
}

// DeviceOptions lists what can be chosen on this machine: Automatic first (what the program did before there was a choice), then, for each graphic card,
// the backends it can serve, and CPU only. A machine with no card has only Automatic, which says it is the CPU.
func DeviceOptions(m machine.Machine) []DeviceOption {
	gpu, _ := capability.Resolve(m, "auto")
	auto := DeviceOption{ID: "auto", Device: "auto", Label: capability.Text{ES: "Automático: la CPU", EN: "Automatic: the CPU"}}
	if gpu != nil {
		auto.Label = capability.Text{
			ES: fmt.Sprintf("Automático: %s con %s", gpu.Name, backendName(gpu.Backend)),
			EN: fmt.Sprintf("Automatic: %s with %s", gpu.Name, backendName(gpu.Backend)),
		}
		auto.Experimental = gpu.Experimental
	}
	out := []DeviceOption{auto}
	for i := range m.GPUs {
		g := &m.GPUs[i]
		dev := fmt.Sprintf("gpu:%d", i)
		for _, b := range backendsOf(m, g) {
			card := g.Name
			if g.VRAMMB != nil {
				card += fmt.Sprintf(" (%s)", gbLabel(*g.VRAMMB))
			}
			out = append(out, DeviceOption{
				ID: dev + "/" + b, Device: dev, Backend: b, Experimental: b == capability.Vulkan || g.Experimental && b == g.Backend,
				Label: capability.Text{ES: fmt.Sprintf("%s con %s", card, backendName(b)), EN: fmt.Sprintf("%s with %s", card, backendName(b))},
			})
		}
	}
	if len(m.GPUs) > 0 {
		out = append(out, DeviceOption{ID: "cpu", Device: "cpu", Label: capability.Text{ES: "Solo la CPU", EN: "CPU only"}})
	}
	return out
}

// backendsOf is the backends a card can serve: its own and, when it is not Apple's and the machine has a Vulkan loader, Vulkan.
func backendsOf(m machine.Machine, g *machine.GPU) []string {
	var out []string
	if g.Backend != "" {
		out = append(out, g.Backend)
	}
	if canServe(m, g, capability.Vulkan) && g.Backend != capability.Vulkan {
		out = append(out, capability.Vulkan)
	}
	return out
}

// ValidateChoice says why a device and a backend cannot be had on this machine, or nil: the card has to be there and serve the backend.
func ValidateChoice(m machine.Machine, device, backend string) error {
	if device == "" {
		device = "auto"
	}
	gpu, err := capability.Resolve(m, device)
	if err != nil {
		return fmt.Errorf("the machine has %s: %w", cardCount(m, "en"), err)
	}
	if backend != "" && !canServe(m, gpu, backend) {
		if gpu == nil {
			return fmt.Errorf("with the CPU there is no backend to choose (%q)", backend)
		}
		return fmt.Errorf("%s cannot use the backend %q", gpu.Name, backend)
	}
	return nil
}

func backendName(b string) string {
	switch b {
	case capability.CUDA:
		return "CUDA"
	case capability.Vulkan:
		return "Vulkan"
	case capability.Metal:
		return "Metal"
	case capability.CPU:
		return "CPU"
	}
	return b
}

// gbLabel writes a figure in MB as GB with one decimal and no trailing ".0", as the machine report does.
func gbLabel(mb int) string {
	return strings.TrimSuffix(strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64), ".0") + " GB"
}
