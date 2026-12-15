package setup

import (
	"strings"
	"testing"

	"veritmo/internal/platform/machine"
)

// cards is a machine with the given NVIDIA cards, each "name:capability:MB", and a Vulkan loader.
func cards(specs ...string) machine.Machine {
	m := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 32768, Cores: 16, Vulkan: true}
	for _, s := range specs {
		parts := strings.Split(s, ":")
		mb := 8192
		if len(parts) > 2 {
			mb = 12288
		}
		m.GPUs = append(m.GPUs, machine.GPU{Vendor: machine.VendorNVIDIA, Name: parts[0], ComputeCap: parts[1], VRAMMB: &mb, Backend: machine.BackendCUDA, Driver: "576.02"})
	}
	return m
}

var archFeatures = []string{"pictures.sd15", "music.acestep", "lyrics.whisper"}

func TestACardOlderThanTheCUDABuildGetsABlockerThatOffersVulkanOrBuilding(t *testing.T) {
	m := cards("GeForce GTX 1060:6.1")
	p := NewPlan(releaseInputs(t, m), Choices{Features: archFeatures})
	b := problem(p.Blockers, "cuda-arch-not-covered")
	if b == nil {
		t.Fatalf("no blocker for a capability 6.1 card: %+v", p.Blockers)
	}
	for _, want := range []string{"GTX 1060", "6.1", "Vulkan", "compilar"} {
		if !strings.Contains(b.Text.ES, want) {
			t.Errorf("the Spanish text lacks %q: %s", want, b.Text.ES)
		}
	}
	for _, want := range []string{"GTX 1060", "6.1", "Vulkan", "build"} {
		if !strings.Contains(b.Text.EN, want) {
			t.Errorf("the English text lacks %q: %s", want, b.Text.EN)
		}
	}
	// the two ways out leave no blocker about the architecture
	vk := NewPlan(releaseInputs(t, m), Choices{Device: "gpu:0", Backend: "vulkan", Features: archFeatures})
	if problem(vk.Blockers, "cuda-arch-not-covered") != nil {
		t.Errorf("Vulkan on the same card still has the blocker: %+v", vk.Blockers)
	}
	built := NewPlan(releaseInputs(t, m), Choices{Build: true, Features: archFeatures})
	if problem(built.Blockers, "cuda-arch-not-covered") != nil {
		t.Errorf("building the engines is not checked: %+v", built.Blockers)
	}
	docker := NewPlan(releaseInputs(t, m), Choices{Mode: ModeDocker, Features: archFeatures})
	if problem(docker.Blockers, "cuda-arch-not-covered") != nil {
		t.Errorf("Docker is not checked: %+v", docker.Blockers)
	}
	cpu := NewPlan(releaseInputs(t, m), Choices{Device: "cpu", Features: archFeatures})
	if problem(cpu.Blockers, "cuda-arch-not-covered") != nil {
		t.Errorf("CPU only is not checked: %+v", cpu.Blockers)
	}
}

func TestTheCardsOfTheOwnerAndAnRTX3060NeedNothingSaid(t *testing.T) {
	for _, m := range []machine.Machine{cards("GeForce RTX 3060:8.6"), cards("GeForce RTX 4070:8.9:big", "GeForce RTX 5060:12.0"), cards("GeForce RTX 2060:7.5")} {
		p := NewPlan(releaseInputs(t, m), Choices{Features: archFeatures})
		for _, pr := range append(append([]Problem{}, p.Blockers...), p.Warnings...) {
			if strings.HasPrefix(pr.Code, "cuda-arch") {
				t.Errorf("%s: %s %s", m.GPUs[0].Name, pr.Code, pr.Text.EN)
			}
		}
	}
	// a capability that is not known says nothing (an old driver)
	m := cards("GeForce RTX 3060:8.6")
	m.GPUs[0].ComputeCap = ""
	p := NewPlan(releaseInputs(t, m), Choices{Features: archFeatures})
	if len(p.Blockers)+len(p.Warnings) != 0 && (problem(p.Blockers, "cuda-arch-not-covered") != nil || problem(p.Warnings, "cuda-arch-newer") != nil) {
		t.Errorf("an unknown capability was judged: %+v", p)
	}
}

func TestACardNewerThanTheBuildIsAWarningNotABlocker(t *testing.T) {
	p := NewPlan(releaseInputs(t, cards("NVIDIA GB10:12.1")), Choices{Features: archFeatures})
	if problem(p.Warnings, "cuda-arch-newer") == nil || problem(p.Blockers, "cuda-arch-not-covered") != nil {
		t.Errorf("warnings %+v blockers %+v", p.Warnings, p.Blockers)
	}
}

func TestWithTwoCardsAutomaticLooksAtBothAndTheChosenOneAtItself(t *testing.T) {
	m := cards("GeForce GTX 1060:6.1", "GeForce RTX 3060:8.6:big")
	// automatic: the other card can run it, so it is a warning that names the old one
	auto := NewPlan(releaseInputs(t, m), Choices{Features: archFeatures})
	w := problem(auto.Warnings, "cuda-arch-one-card")
	if w == nil || !strings.Contains(w.Text.EN, "GTX 1060") || problem(auto.Blockers, "cuda-arch-not-covered") != nil {
		t.Errorf("automatic: warnings %+v blockers %+v", auto.Warnings, auto.Blockers)
	}
	// the old card chosen: a blocker; the good one chosen: nothing
	if p := NewPlan(releaseInputs(t, m), Choices{Device: "gpu:0", Features: archFeatures}); problem(p.Blockers, "cuda-arch-not-covered") == nil {
		t.Errorf("the old card chosen: %+v", p.Blockers)
	}
	p := NewPlan(releaseInputs(t, m), Choices{Device: "gpu:1", Features: archFeatures})
	if problem(p.Blockers, "cuda-arch-not-covered") != nil || problem(p.Warnings, "cuda-arch-one-card") != nil {
		t.Errorf("the good card chosen: %+v %+v", p.Blockers, p.Warnings)
	}
	// every card old: a blocker
	both := NewPlan(releaseInputs(t, cards("GeForce GTX 1060:6.1", "GeForce GTX 980:5.2")), Choices{Features: archFeatures})
	if problem(both.Blockers, "cuda-arch-not-covered") == nil {
		t.Errorf("two old cards: %+v", both.Blockers)
	}
}
