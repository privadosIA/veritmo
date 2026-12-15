package capability

import (
	"fmt"
	"strings"

	"veritmo/internal/platform/machine"
)

// A column of the generated table: a machine to evaluate the rows for.
type column struct {
	header string
	m      machine.Machine
	device string
}

const tableRAMMB = 32768 // the RAM the CUDA, Vulkan and CPU columns are worked out for: 32 GB is enough for everything here

func cudaColumn(gb int) column {
	return column{
		header: fmt.Sprintf("%d GB", gb),
		// the NVIDIA driver installs the Vulkan loader on Linux and Windows: the ncnn programs run on the card through it
		m: machine.Machine{RAMMB: tableRAMMB, Vulkan: true, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "NVIDIA", VRAMMB: intp(gb * 1024), Backend: machine.BackendCUDA}}},
	}
}

func vulkanColumn(gb int) column {
	return column{
		header: fmt.Sprintf("Vulkan %d GB", gb),
		m:      machine.Machine{RAMMB: tableRAMMB, Vulkan: true, GPUs: []machine.GPU{{Vendor: machine.VendorAMD, Name: "AMD", VRAMMB: intp(gb * 1024), Backend: machine.BackendVulkan, Experimental: true}}},
	}
}

// appleColumn is an Apple Silicon Mac: the unified memory is the RAM, and the GPU can take 75 % of it.
func appleColumn(gb int) column {
	ram := gb * 1024
	return column{
		header: fmt.Sprintf("Apple %d GB", gb),
		m:      machine.Machine{RAMMB: ram, GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple", VRAMMB: intp(ram * 3 / 4), Unified: true, Backend: machine.BackendMetal}}},
	}
}

func intp(v int) *int { return &v }

// TableColumns are the machines of the documentation table: 8, 12, 16 and 24 GB on CUDA, 8 and 16 GB on Vulkan, Apple
// Silicon with 16 and 24 GB, and the CPU.
func tableColumns() []column {
	return []column{
		cudaColumn(8), cudaColumn(12), cudaColumn(16), cudaColumn(24),
		vulkanColumn(8), vulkanColumn(16),
		appleColumn(16), appleColumn(24),
		{header: "CPU", m: machine.Machine{RAMMB: tableRAMMB, GPUs: []machine.GPU{}}, device: "cpu"},
	}
}

// Markdown is the table of docs/INSTALL.md, in English: one row per feature, its peak video memory and RAM, and its verdict
// on each machine of tableColumns. `veritmo machine --table-markdown` prints it and scripts/check-capability-table.sh
// compares it with the document.
func Markdown(t Table) string {
	cols := tableColumns()
	verdicts := make([]map[string]string, len(cols))
	for i, c := range cols {
		gpu, _ := Resolve(c.m, c.device)
		verdicts[i] = map[string]string{}
		for _, r := range t {
			v, _ := evaluateRow(r, c.m, gpu)
			verdicts[i][r.ID] = cell(r, v, gpu)
		}
	}
	var b strings.Builder
	b.WriteString("| What | Peak VRAM |")
	for _, c := range cols {
		b.WriteString(" " + c.header + " |")
	}
	b.WriteString(" Needs RAM |\n|---|---|")
	for range cols {
		b.WriteString("---|")
	}
	b.WriteString("---|\n")
	for _, r := range t {
		fmt.Fprintf(&b, "| %s | %s |", r.Title.EN, peakCell(r))
		for i := range cols {
			b.WriteString(" " + verdicts[i][r.ID] + " |")
		}
		ram := ""
		if r.RAMMB > 0 {
			ram = gb(r.RAMMB)
		}
		b.WriteString(" " + ram + " |\n")
	}
	return b.String()
}

func peakCell(r Row) string {
	switch {
	case r.VRAMMB == nil:
		return "not measured"
	case *r.VRAMMB == 0 && r.VRAMNote != nil:
		return r.VRAMNote.EN
	case *r.VRAMMB == 0:
		return "no video memory"
	}
	fig := gb(*r.VRAMMB)
	if r.VRAMLabel != "" {
		fig = r.VRAMLabel
	}
	if r.VRAMNote != nil {
		return fig + "; " + r.VRAMNote.EN
	}
	return fig
}

// cell is a verdict as the table writes it. A row that does not fit the card at its normal size but does at the lower
// resolution of the catalog says so.
func cell(r Row, verdict string, gpu *machine.GPU) string {
	switch verdict {
	case NotMeasured:
		return "not measured"
	case CPUSlowV:
		return "CPU: slow"
	case CPUImpracticalV:
		return "CPU: impractical"
	case No:
		if gpu != nil && gpu.VRAMMB != nil && r.VRAMLowMB > 0 && r.VRAMLowMB <= *gpu.VRAMMB-desktopReserveMB && r.VRAMNote != nil {
			return "at low resolution"
		}
	}
	return verdict
}
