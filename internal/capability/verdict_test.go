package capability_test

import (
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

func mb(v int) *int { return &v }

func nvidia(vram int) machine.GPU {
	return machine.GPU{Vendor: machine.VendorNVIDIA, Name: "NVIDIA", VRAMMB: mb(vram), Backend: machine.BackendCUDA}
}

func amd(vram int) machine.GPU {
	return machine.GPU{Vendor: machine.VendorAMD, Name: "AMD", VRAMMB: mb(vram), Backend: machine.BackendVulkan, Experimental: true}
}

func verdicts(t *testing.T, m machine.Machine, device string) map[string]capability.Verdict {
	t.Helper()
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	gpu, err := capability.Resolve(m, device)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]capability.Verdict{}
	for _, v := range capability.Evaluate(table, m, gpu) {
		out[v.ID] = v
	}
	return out
}

func want(t *testing.T, got map[string]capability.Verdict, id, verdict string) {
	t.Helper()
	v, ok := got[id]
	if !ok {
		t.Fatalf("no verdict for %s", id)
	}
	if v.Verdict != verdict {
		t.Errorf("%s: %s (%s), want %s", id, v.Verdict, v.Reason.EN, verdict)
	}
	if v.Reason.ES == "" || v.Reason.EN == "" {
		t.Errorf("%s: the reason needs both languages: %+v", id, v.Reason)
	}
}

func TestEightGBNvidia(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(8192)}}
	got := verdicts(t, m, "auto")
	want(t, got, "video.wan22-5b-q4", capability.Yes)
	want(t, got, "3d.stable-fast-3d", capability.Tight)
	want(t, got, "pictures.sdxl", capability.No)
	want(t, got, "motion.chrome", capability.Yes)
	want(t, got, "lyrics.whisper", capability.Yes)
	want(t, got, "3d.blender", capability.NotMeasured)
	want(t, got, "video.wan22-5b-q8", capability.NotMeasured)
}

func TestAMDWithADotNetEngineFallsToTheCPUVerdict(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{amd(16384)}, Vulkan: true}
	got := verdicts(t, m, "auto")
	// HeartMuLa runs on a TorchSharp service, which has no Vulkan backend: its CPU class is not measured.
	want(t, got, "music.heartmula-3b", capability.NotMeasured)
	if r := got["music.heartmula-3b"].Reason.EN; r == "" || r[:9] != "no vulkan" {
		t.Errorf("the reason should say the engine has no Vulkan backend: %q", r)
	}
	want(t, got, "3d.triposr", capability.NotMeasured)
	// ACE-Step is a ggml engine: it has a Vulkan build, experimental until a card has run it
	want(t, got, "music.acestep", capability.Experimental)
}

func TestVulkanNeverSaysPlainYes(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{amd(16384)}, Vulkan: true}
	got := verdicts(t, m, "auto")
	// Real-ESRGAN/RIFE have a Vulkan backend but no measured figure; give the check a row that fits.
	table := capability.Table{{ID: "x", Area: "video", Engine: "ncnn", Backends: []string{"vulkan"}, VRAMMB: mb(2048), VRAMSource: "own", CPU: "not-measured"}}
	vs := capability.Evaluate(table, m, &m.GPUs[0])
	if vs[0].Verdict != capability.Experimental {
		t.Errorf("a row that fits on Vulkan is %s, want experimental", vs[0].Verdict)
	}
	want(t, got, "video.realesrgan-rife", capability.NotMeasured)
	// and one that does not fit stays no
	table[0].VRAMMB = mb(20000)
	if vs := capability.Evaluate(table, m, &m.GPUs[0]); vs[0].Verdict != capability.No {
		t.Errorf("too big on Vulkan is %s, want no", vs[0].Verdict)
	}
}

func TestNcnnRunsOnNvidiaThroughVulkan(t *testing.T) {
	table := capability.Table{{ID: "x", Area: "video", Engine: "ncnn", Backends: []string{"vulkan"}, VRAMMB: mb(2048), VRAMSource: "own", CPU: "not-measured"}}
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(12288)}, Vulkan: true}
	if vs := capability.Evaluate(table, m, &m.GPUs[0]); vs[0].Verdict != capability.Experimental {
		t.Errorf("%+v", vs[0])
	}
	m.Vulkan = false
	if vs := capability.Evaluate(table, m, &m.GPUs[0]); vs[0].Verdict != capability.No {
		t.Errorf("without a Vulkan loader the engine cannot run: %+v", vs[0])
	}
}

func TestRAMAboveTheMachineIsNoWhateverTheGPU(t *testing.T) {
	m := machine.Machine{RAMMB: 16384, GPUs: []machine.GPU{nvidia(24576)}}
	got := verdicts(t, m, "auto")
	want(t, got, "video.ltx23-q4", capability.No)           // 24 GB of RAM
	want(t, got, "retouch.flux-kontext-q4", capability.Yes) // 16 GB of RAM, exactly
	want(t, got, "video.wan22-5b-q4", capability.Yes)
	for _, d := range []string{"cpu", "auto"} {
		want(t, verdicts(t, m, d), "video.ltx23-q4", capability.No)
	}
}

func TestTheCPUViewWithACardPresent(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(24576)}}
	got := verdicts(t, m, "cpu")
	want(t, got, "video.wan22-5b-q4", capability.CPUImpracticalV)
	want(t, got, "pictures.sd15", capability.CPUSlowV)
	want(t, got, "lyrics.whisper", capability.Yes)
	want(t, got, "music.acestep", capability.NotMeasured) // it has a CPU build nobody has timed
	want(t, got, "video.realesrgan-rife", capability.No)  // ncnn has only Vulkan: no CPU build
	want(t, got, "music.heartmula-3b", capability.NotMeasured)
}

func TestNoGPUResolvesToTheCPU(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{}}
	gpu, err := capability.Resolve(m, "auto")
	if err != nil || gpu != nil {
		t.Fatalf("%v %v", gpu, err)
	}
	want(t, verdicts(t, m, "auto"), "video.wan22-5b-q4", capability.CPUImpracticalV)
}

func TestUnknownCardMemoryIsNotMeasured(t *testing.T) {
	g := amd(0)
	g.VRAMMB = nil
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{g}, Vulkan: true}
	table := capability.Table{{ID: "x", Area: "video", Engine: "sd", Backends: []string{"vulkan"}, VRAMMB: mb(2048), VRAMSource: "own", CPU: "slow"}}
	if vs := capability.Evaluate(table, m, &m.GPUs[0]); vs[0].Verdict != capability.NotMeasured {
		t.Errorf("%+v", vs[0])
	}
}

func TestResolveDevices(t *testing.T) {
	m := machine.Machine{GPUs: []machine.GPU{nvidia(8192), amd(8192)}}
	if g, err := capability.Resolve(m, "gpu:1"); err != nil || g.Vendor != machine.VendorAMD {
		t.Errorf("gpu:1 → %v %v", g, err)
	}
	for _, bad := range []string{"gpu:2", "gpu:-1", "gpu:x", "tpu"} {
		if _, err := capability.Resolve(m, bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}

func TestEvaluateIsPure(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(8192)}}
	table, _ := capability.Load()
	a, b := capability.Evaluate(table, m, &m.GPUs[0]), capability.Evaluate(table, m, &m.GPUs[0])
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("row %s differs between runs", a[i].ID)
		}
	}
}

func TestMarkdownTable(t *testing.T) {
	table, _ := capability.Load()
	md := capability.Markdown(table)
	lines := strings.Split(strings.TrimRight(md, "\n"), "\n")
	if len(lines) != len(table)+2 {
		t.Fatalf("%d lines for %d rows", len(lines), len(table))
	}
	if !strings.HasPrefix(lines[0], "| What | Peak VRAM | 8 GB | 12 GB | 16 GB | 24 GB | Vulkan 8 GB |") || !strings.HasSuffix(lines[0], "| CPU | Needs RAM |") {
		t.Errorf("header: %s", lines[0])
	}
	for _, want := range []string{
		"| Video: Wan 2.2 5B (Q4) | 6 GB | yes | yes | yes | yes |",
		"| Retouch: Qwen-Image-Edit (Q4) | 11.5 GB | no | tight | yes | yes |",
		"| Video: MiniMax H3 (Q4) | 14 GB; 11.2 GB at 768x416 | no | at low resolution |",
		"| Lyrics: Whisper, song recognition | on the CPU by default |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
	if strings.Count(lines[1], "---") != strings.Count(lines[0], "|")-1 {
		t.Errorf("separator does not match the header: %s", lines[1])
	}
}

// A Vulkan row is experimental until a card has run it; the evidence of the row says when it has.
func TestVulkanIsExperimentalOnlyWhileItIsNotMeasured(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{amd(16384)}, Vulkan: true}
	row := capability.Row{ID: "x", Area: "video", Engine: "sd", Backends: []string{"vulkan"}, VRAMMB: mb(2048), VRAMSource: "own", CPU: "slow",
		Evidence: map[string]string{"vulkan": "not-measured"}}
	if v := capability.Evaluate(capability.Table{row}, m, &m.GPUs[0])[0].Verdict; v != capability.Experimental {
		t.Errorf("not measured: %s, want experimental", v)
	}
	row.Evidence = map[string]string{"vulkan": "measured"}
	if v := capability.Evaluate(capability.Table{row}, m, &m.GPUs[0])[0].Verdict; v != capability.Yes {
		t.Errorf("measured: %s, want yes", v)
	}
	row.VRAMMB = mb(15500) // tight stays tight once measured
	if v := capability.Evaluate(capability.Table{row}, m, &m.GPUs[0])[0].Verdict; v != capability.Tight {
		t.Errorf("measured, little to spare: %s, want tight", v)
	}
}

// Real-ESRGAN and RIFE run on NVIDIA cards through Vulkan: with the loader they are not "no", they are not measured.
func TestUpscalersOnAnNvidiaCardWithALoader(t *testing.T) {
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(12288)}, Vulkan: true}
	want(t, verdicts(t, m, "auto"), "video.realesrgan-rife", capability.NotMeasured)
	m.Vulkan = false
	want(t, verdicts(t, m, "auto"), "video.realesrgan-rife", capability.No)
}

func TestMarkdownCUDAColumnsHaveTheVulkanLoader(t *testing.T) {
	table, _ := capability.Load()
	for _, l := range strings.Split(capability.Markdown(table), "\n") {
		if strings.HasPrefix(l, "| Video: upscale and frame rate") {
			cells := strings.Split(l, "|")
			// What | Peak VRAM | 8 | 12 | 16 | 24 GB: the CUDA columns, cells 3 to 6
			for _, c := range cells[3:7] {
				if strings.TrimSpace(c) == "no" {
					t.Errorf("a CUDA column says no for the upscalers: %s", l)
				}
			}
			return
		}
	}
	t.Fatal("the upscalers row is not in the table")
}
