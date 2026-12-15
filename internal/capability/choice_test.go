package capability_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

// a small table with one engine of each kind the choice has to tell apart: the ggml ones (CUDA, Vulkan, CPU), a PyTorch one (CUDA and a CPU that is
// not worth it), a Vulkan-only one (ncnn), one with no video memory and one with no CPU build.
func choiceTable() capability.Table {
	return capability.Table{
		{ID: "ggml", Area: "pictures", Engine: "sd", Backends: []string{"cuda", "vulkan", "metal", "cpu"}, VRAMMB: mb(3000), VRAMSource: "own", CPU: "slow"},
		{ID: "torch", Area: "music", Engine: "dotnet-torch", Backends: []string{"cuda", "cpu"}, VRAMMB: mb(4000), VRAMSource: "own", CPU: "impractical"},
		{ID: "ncnn", Area: "video", Engine: "ncnn", Backends: []string{"vulkan"}, VRAMMB: mb(2048), VRAMSource: "own", CPU: "not-measured"},
		{ID: "nocard", Area: "motion", Engine: "chrome", Backends: []string{"cpu"}, VRAMMB: mb(0), VRAMSource: "own", CPU: "usable"},
		{ID: "gpuonly", Area: "video", Engine: "wan", Backends: []string{"cuda"}, VRAMMB: mb(3000), VRAMSource: "own", CPU: "not-measured"},
	}
}

func byID(vs []capability.Verdict) map[string]capability.Verdict {
	out := map[string]capability.Verdict{}
	for _, v := range vs {
		out[v.ID] = v
	}
	return out
}

func server8GB() machine.Machine {
	return machine.Machine{RAMMB: 32768, Vulkan: true, GPUs: []machine.GPU{nvidia(8192)}}
}

func TestEvaluateForPreferringVulkanOnAnNvidiaCard(t *testing.T) {
	m := server8GB()
	got := byID(capability.EvaluateFor(choiceTable(), m, capability.Choice{GPU: &m.GPUs[0], Prefer: capability.Vulkan}))

	// the engine that has Vulkan uses it, and it is experimental until a card has run it
	if g := got["ggml"]; g.Backend != capability.Vulkan || g.Verdict != capability.Experimental || g.Fallback.EN != "" {
		t.Errorf("ggml: %+v", g)
	}
	// an engine without it keeps the card's own backend, and the verdict is the plain one of CUDA
	g := got["torch"]
	if g.Backend != capability.CUDA || g.Verdict != capability.Yes {
		t.Errorf("torch must keep CUDA: %+v", g)
	}
	for _, s := range []string{g.Fallback.ES, g.Fallback.EN} {
		if !strings.Contains(s, "Vulkan") || !strings.Contains(s, "CUDA") {
			t.Errorf("the fallback names what was chosen and what is used, in both languages: %+v", g.Fallback)
		}
	}
	// an engine that only has CUDA too
	if g := got["gpuonly"]; g.Backend != capability.CUDA || g.Fallback.EN == "" {
		t.Errorf("gpuonly: %+v", g)
	}
}

func TestEvaluateForPreferringTheCardsOwnBackendIsAutomatic(t *testing.T) {
	m := server8GB()
	g := &m.GPUs[0]
	auto := capability.EvaluateFor(choiceTable(), m, capability.Choice{GPU: g})
	own := capability.EvaluateFor(choiceTable(), m, capability.Choice{GPU: g, Prefer: capability.CUDA})
	if !reflect.DeepEqual(auto, own) {
		t.Errorf("preferring the card's own backend changes nothing:\n%+v\n%+v", auto, own)
	}
	if !reflect.DeepEqual(auto, capability.Evaluate(choiceTable(), m, g)) {
		t.Error("Evaluate is the automatic case of EvaluateFor")
	}
	for _, v := range auto {
		if v.Fallback.EN != "" {
			t.Errorf("%s: nothing was preferred, so there is nothing to fall back from: %+v", v.ID, v.Fallback)
		}
	}
}

func TestEvaluateForTheCPUIsTheViewWithNoCard(t *testing.T) {
	m := server8GB()
	table := choiceTable()
	noCard := capability.EvaluateFor(table, m, capability.Choice{})
	preferCPU := capability.EvaluateFor(table, m, capability.Choice{GPU: &m.GPUs[0], Prefer: capability.CPU})
	if !reflect.DeepEqual(noCard, preferCPU) {
		t.Error("preferring the CPU is the CPU view")
	}
	got := byID(noCard)
	if g := got["ggml"]; g.Backend != capability.CPU || g.Verdict != capability.CPUSlowV {
		t.Errorf("ggml on the CPU: %+v", g)
	}
	// an engine with no CPU build cannot run there at all, and says so in both languages
	g := got["gpuonly"]
	if g.Verdict != capability.No || g.Backend != "" || g.Reason.ES == "" || g.Reason.EN == "" {
		t.Errorf("gpuonly on the CPU: %+v", g)
	}
	if g := got["torch"]; g.Verdict != capability.CPUImpracticalV || g.Backend != capability.CPU {
		t.Errorf("a PyTorch engine is impractical on the CPU: %+v", g)
	}
	// what takes no video memory is the same whatever the device
	if got["nocard"].Verdict != capability.Yes {
		t.Errorf("nocard: %+v", got["nocard"])
	}
}

func TestEvaluateForAVulkanOnlyEngineOnNvidiaKeepsWorkingAndSaysWhy(t *testing.T) {
	m := server8GB()
	got := byID(capability.EvaluateFor(choiceTable(), m, capability.Choice{GPU: &m.GPUs[0], Prefer: capability.CUDA}))
	g := got["ncnn"]
	if g.Backend != capability.Vulkan || g.Verdict != capability.Experimental {
		t.Errorf("ncnn: %+v", g)
	}
	m.Vulkan = false
	g = byID(capability.EvaluateFor(choiceTable(), m, capability.Choice{GPU: &m.GPUs[0]}))["ncnn"]
	if g.Verdict != capability.No || g.Backend != "" {
		t.Errorf("without a Vulkan loader it cannot run: %+v", g)
	}
	for _, s := range []string{g.Fallback.ES, g.Fallback.EN} {
		if s == "" {
			t.Errorf("a row that cannot use the backend of the card says why in both languages: %+v", g.Fallback)
		}
	}
}

func TestEvaluateForTheFallbackAndBackendAreNotPartOfTheJSON(t *testing.T) {
	m := server8GB()
	vs := capability.EvaluateFor(choiceTable(), m, capability.Choice{GPU: &m.GPUs[0], Prefer: capability.Vulkan})
	b, err := json.Marshal(vs)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"backend"`, `"fallback"`} {
		if strings.Contains(string(b), key) {
			t.Errorf("the JSON of the CLI and the API is the one it always was, but it holds %s: %s", key, b)
		}
	}
}

func TestEvaluateForOnTheRealTableDoesNotChangeTheAutomaticVerdicts(t *testing.T) {
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []machine.Machine{
		{RAMMB: 32768, GPUs: []machine.GPU{nvidia(8192)}, Vulkan: true},
		{RAMMB: 32768, GPUs: []machine.GPU{amd(16384)}, Vulkan: true},
		{RAMMB: 16384},
	} {
		var g *machine.GPU
		if len(m.GPUs) > 0 {
			g = &m.GPUs[0]
		}
		a, b := capability.Evaluate(table, m, g), capability.EvaluateFor(table, m, capability.Choice{GPU: g})
		if !reflect.DeepEqual(a, b) {
			t.Error("EvaluateFor with no preference is Evaluate")
		}
		for _, v := range a {
			if v.Backend == "" && v.Verdict != capability.No && v.Verdict != capability.Yes && v.Verdict != capability.NotMeasured {
				t.Errorf("%s: a way it runs has a backend: %+v", v.ID, v)
			}
		}
	}
}

func TestBuildReportForSaysTheBackendPreferredAndEvaluatesForIt(t *testing.T) {
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	m := server8GB()
	auto, err := capability.BuildReport(table, m, "auto")
	if err != nil {
		t.Fatal(err)
	}
	same, _ := capability.BuildReportFor(table, m, "auto", "")
	own, _ := capability.BuildReportFor(table, m, "auto", capability.CUDA)
	if !reflect.DeepEqual(auto, same) || !reflect.DeepEqual(auto, own) {
		t.Error("with no preference, or the card's own, the report is the one BuildReport gives")
	}
	if auto.Device.Backend != "" {
		t.Errorf("automatic names no backend: %+v", auto.Device)
	}
	vk, err := capability.BuildReportFor(table, m, "gpu:0", capability.Vulkan)
	if err != nil {
		t.Fatal(err)
	}
	if vk.Device.Backend != capability.Vulkan || vk.Device.Resolved != "gpu:0" {
		t.Errorf("the device the verdicts are for: %+v", vk.Device)
	}
	found := false
	for _, a := range vk.Areas {
		for _, v := range a.Verdicts {
			if v.ID == "pictures.sd15" {
				found = true
				if v.Verdict != capability.Experimental {
					t.Errorf("sd on Vulkan is experimental: %+v", v)
				}
			}
		}
	}
	if !found {
		t.Error("no verdict for pictures.sd15")
	}
}
