package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

const (
	fakeMachineFile = "../../internal/capability/testdata/machine-8gb-nvidia.json"
	goldenReport    = "../../internal/capability/testdata/report-8gb-nvidia.json"
)

func useFakeMachine(t *testing.T) {
	t.Helper()
	b, err := os.ReadFile(fakeMachineFile)
	if err != nil {
		t.Fatal(err)
	}
	var m machine.Machine
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	old := detectMachine
	detectMachine = func(context.Context) machine.Machine { return m }
	t.Cleanup(func() { detectMachine = old })
}

// The JSON of `veritmo machine --json` on the fake machine is the golden file that GET /api/machine is also tested
// against (internal/server/workspace): the two answers are the same. UPDATE_GOLDEN=1 rewrites it.
func TestMachineJSONGolden(t *testing.T) {
	useFakeMachine(t)
	var out, errOut bytes.Buffer
	if code := runMachine([]string{"--json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(goldenReport, out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(goldenReport)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("the report differs from %s (UPDATE_GOLDEN=1 rewrites it):\n%s", goldenReport, out.String())
	}
}

func TestMachineTextInBothLanguages(t *testing.T) {
	useFakeMachine(t)
	for lang, want := range map[string][]string{
		"en": {"Machine: linux/amd64", "Pictures", "Stable Diffusion 1.5", "SDXL"},
		"es": {"Máquina: linux/amd64", "Imágenes", "necesita"},
	} {
		var out, errOut bytes.Buffer
		if code := runMachine([]string{"--lang", lang}, &out, &errOut); code != 0 {
			t.Fatalf("%s: exit %d: %s", lang, code, errOut.String())
		}
		for _, w := range want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%s: missing %q in:\n%s", lang, w, out.String())
			}
		}
	}
}

func TestMachineCPUViewOnAMachineWithACard(t *testing.T) {
	useFakeMachine(t)
	var out, errOut bytes.Buffer
	if code := runMachine([]string{"--device", "cpu", "--lang", "en"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	s := out.String()
	for _, w := range []string{"cpu-impractical", "plenty of time", "Device: cpu"} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in:\n%s", w, s)
		}
	}
}

func TestMachineBadArguments(t *testing.T) {
	useFakeMachine(t)
	for _, args := range [][]string{{"--device", "gpu:9"}, {"--device", "tpu"}, {"--lang", "fr"}, {"extra"}} {
		var out, errOut bytes.Buffer
		if code := runMachine(args, &out, &errOut); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestMachineTextOpensWithTheTier(t *testing.T) {
	useFakeMachine(t) // an 8 GB NVIDIA card with 32 GB of RAM: Apañao / Decent
	for lang, first := range map[string]string{"es": "Tu equipo es nivel Apañao", "en": "Your machine is Decent tier"} {
		var out, errOut bytes.Buffer
		if code := runMachine([]string{"--lang", lang}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		lines := strings.Split(out.String(), "\n")
		if lines[0] != first {
			t.Errorf("%s: first line %q, want %q", lang, lines[0], first)
		}
		if lines[3] != "" || !strings.Contains(lines[4], "linux/amd64") {
			t.Errorf("%s: the three tier lines, a blank line, then the machine: %q", lang, lines[:5])
		}
	}
}

func TestMachineJSONCarriesTheTier(t *testing.T) {
	useFakeMachine(t)
	var out, errOut bytes.Buffer
	if code := runMachine([]string{"--json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var rep struct {
		Tier struct {
			Level int
			Name  struct{ ES, EN string }
			Can   struct{ ES, EN string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Tier.Level != 2 || rep.Tier.Name.EN != "Decent" || rep.Tier.Can.ES == "" {
		t.Fatalf("%+v", rep.Tier)
	}
}

func TestMachineTextOfAnAMDCardMarksTheTierAndInvites(t *testing.T) {
	old := detectMachine
	t.Cleanup(func() { detectMachine = old })
	vram := 16384
	detectMachine = func(context.Context) machine.Machine {
		return machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 32768, CPUModel: "AMD Ryzen", Cores: 16, Vulkan: true,
			GPUs: []machine.GPU{{Vendor: machine.VendorAMD, Name: "AMD Radeon RX 7900 GRE", VRAMMB: &vram, Backend: machine.BackendVulkan, Experimental: true}}}
	}
	for lang, want := range map[string][]string{
		"en": {"Your machine is Beast tier (experimental: Vulkan untested on your card)", "If you try it, send us a machine report: " + capability.MachineReportURL},
		"es": {"Tu equipo es nivel Bestia (experimental: Vulkan sin probar en tu tarjeta)", "Si lo pruebas, mándanos un informe de equipo: " + capability.MachineReportURL},
	} {
		var out, errOut bytes.Buffer
		if code := runMachine([]string{"--lang", lang}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		lines := strings.Split(out.String(), "\n")
		if lines[0] != want[0] || lines[1] != want[1] || lines[4] != "" {
			t.Errorf("%s: the block is the headline, the invitation, what works, what does not, a blank line: %q", lang, lines[:6])
		}
	}
	var out, errOut bytes.Buffer
	if code := runMachine([]string{"--json"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var rep struct {
		Tier struct {
			Level        int
			Experimental bool
			Invite       struct{ ES, EN string }
		}
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Tier.Level != 4 || !rep.Tier.Experimental || rep.Tier.Invite.EN == "" {
		t.Fatalf("%+v", rep.Tier)
	}
}

// With no --device the report is for the device the install in this folder was made for, and --device wins.
func TestMachineDefaultsToTheDeviceOfTheInstallInTheFolder(t *testing.T) {
	useFakeMachine(t)
	dir := t.TempDir()
	t.Chdir(dir)
	device := func(args ...string) string {
		t.Helper()
		var out, errOut bytes.Buffer
		if code := runMachine(append([]string{"--json"}, args...), &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		var rep struct {
			Device struct{ Requested string }
		}
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		return rep.Device.Requested
	}
	if got := device(); got != "auto" {
		t.Errorf("no record: %q", got)
	}
	if err := os.WriteFile("install-record.json", []byte(`{"version":1,"items":{},"device":"cpu"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := device(); got != "cpu" {
		t.Errorf("an install made for the CPU: %q", got)
	}
	if got := device("--device", "auto"); got != "auto" {
		t.Errorf("--device wins: %q", got)
	}
}
