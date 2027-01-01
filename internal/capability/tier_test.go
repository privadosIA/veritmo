package capability_test

import (
	"sort"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

func tierOf(t *testing.T, m machine.Machine, device string) capability.Tier {
	t.Helper()
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	rep, err := capability.BuildReport(table, m, device)
	if err != nil {
		t.Fatal(err)
	}
	return rep.Tier
}

func nv(gb int) machine.Machine {
	return machine.Machine{RAMMB: 32768, Vulkan: true, GPUs: []machine.GPU{nvidia(gb * 1024)}}
}

func TestTierLevels(t *testing.T) {
	apple := func(ramGB int) machine.Machine {
		ram := ramGB * 1024
		return machine.Machine{RAMMB: ram, GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple", VRAMMB: mb(ram * 3 / 4), Unified: true, Backend: machine.BackendMetal}}}
	}
	for _, c := range []struct {
		name string
		m    machine.Machine
		dev  string
		want int
	}{
		{"no GPU", machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{}}, "auto", 1},
		{"a GPU asked to be the CPU", nv(24), "cpu", 1},
		{"4 GB NVIDIA", nv(4), "auto", 1},
		{"8 GB NVIDIA, 32 GB RAM", nv(8), "auto", 2},
		{"12 GB NVIDIA, 32 GB RAM: Krea 2 Turbo does not fit, so tier 3", nv(12), "auto", 3},
		{"16 GB NVIDIA, 32 GB RAM", nv(16), "auto", 4},
		{"24 GB NVIDIA", nv(24), "auto", 4},
		{"16 GB card with 16 GB of RAM: the RAM of the anchors", machine.Machine{RAMMB: 16384, GPUs: []machine.GPU{nvidia(16384)}}, "auto", 2},
		{"16 GB card with 24 GB of RAM", machine.Machine{RAMMB: 24576, GPUs: []machine.GPU{nvidia(16384)}}, "auto", 4},
		{"Apple 16 GB (12 GB for the GPU, 16 GB of RAM)", apple(16), "auto", 2},
		{"Apple 24 GB", apple(24), "auto", 4},
	} {
		if got := tierOf(t, c.m, c.dev).Level; got != c.want {
			t.Errorf("%s: tier %d, want %d", c.name, got, c.want)
		}
	}
}

// An AMD card reaches a tier only through the Vulkan builds of sd and the music engine, which count as fitting while experimental. When
// the table lacked them the card stayed at tier 1; it follows the table.
func TestTierFollowsTheTable(t *testing.T) {
	amdMachine := machine.Machine{RAMMB: 32768, Vulkan: true, GPUs: []machine.GPU{amd(16384)}}
	if got := tierOf(t, amdMachine, "auto").Level; got != 4 {
		t.Errorf("a 16 GB AMD card with the Vulkan builds in the table: tier %d, want 4", got)
	}
	table, _ := capability.Load()
	for i := range table {
		if table[i].Engine == "sd" {
			var kept []string
			for _, b := range table[i].Backends {
				if b != capability.Vulkan {
					kept = append(kept, b)
				}
			}
			table[i].Backends = kept
		}
	}
	rep, _ := capability.BuildReport(table, amdMachine, "auto")
	if rep.Tier.Level != 1 {
		t.Errorf("without Vulkan for sd the card stays at tier 1, got %d", rep.Tier.Level)
	}
}

func TestTierNamesAndHeadline(t *testing.T) {
	for level, c := range map[int][3]string{
		1: {"Mierder 🥔", "Potato 🥔", "Tu equipo es nivel Mierder 🥔"},
		2: {"Apañao", "Decent", "Tu equipo es nivel Apañao"},
		3: {"Majo", "Solid", "Tu equipo es nivel Majo"},
		4: {"Bestia", "Beast", "Tu equipo es nivel Bestia"},
	} {
		var m machine.Machine
		switch level {
		case 1:
			m = machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{}}
		default:
			m = nv([]int{0, 0, 8, 12, 16}[level])
		}
		tr := tierOf(t, m, "auto")
		if tr.Level != level || tr.Name.ES != c[0] || tr.Name.EN != c[1] || tr.Headline.ES != c[2] {
			t.Errorf("tier %d: %+v", level, tr)
		}
	}
	en := tierOf(t, machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{}}, "auto").Headline.EN
	if en != "Your machine is Potato 🥔 tier" {
		t.Errorf("english headline: %q", en)
	}
}

func TestTheSummaryOfAMachineWithoutAGPU(t *testing.T) {
	tr := tierOf(t, machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{}}, "auto")
	for _, w := range []string{"gráficos animados", "letras", "videoclips de música"} {
		if !strings.Contains(tr.Can.ES, w) {
			t.Errorf("can (es) misses %q: %s", w, tr.Can.ES)
		}
	}
	for _, w := range []string{"motion graphics", "song lyrics", "music videos"} {
		if !strings.Contains(tr.Can.EN, w) {
			t.Errorf("can (en) misses %q: %s", w, tr.Can.EN)
		}
	}
	if !strings.Contains(tr.Cannot.ES, "vídeo con IA") || !strings.Contains(tr.Cannot.EN, "AI video") {
		t.Errorf("cannot: %+v", tr.Cannot)
	}
	if strings.Contains(tr.Can.EN, "AI video") {
		t.Errorf("AI video is not something a machine without a card runs: %s", tr.Can.EN)
	}
}

func TestTheSummaryOfTheBestMachineLeavesNothingOut(t *testing.T) {
	// a 24 GB card: pictures, retouch, video and music fit; 3D needs a .NET service on CUDA, which fits too
	tr := tierOf(t, nv(24), "auto")
	if !strings.HasPrefix(tr.Cannot.EN, "No area is left out") || !strings.HasPrefix(tr.Cannot.ES, "Ninguna de las áreas se queda fuera") {
		t.Errorf("%+v", tr.Cannot)
	}
}

// The tone: the joke is in the name of the tier and about the machine; the sentences never address the person.
func TestTheSentencesNeverAddressThePerson(t *testing.T) {
	for _, m := range []machine.Machine{{RAMMB: 8192, GPUs: []machine.GPU{}}, nv(8), nv(24)} {
		tr := tierOf(t, m, "auto")
		for _, s := range []string{tr.Can.ES, tr.Cannot.ES, tr.Can.EN, tr.Cannot.EN} {
			low := strings.ToLower(s)
			for _, bad := range []string{" tú ", "tu ", "you", "your", "pobre", "poor", "noob", "novato", "lento", "slow user"} {
				if strings.Contains(low, bad) {
					t.Errorf("%q speaks of the person (%q)", s, bad)
				}
			}
			if strings.ContainsAny(s, "🥔") {
				t.Errorf("the joke belongs to the name, not to %q", s)
			}
		}
	}
}

func TestOnlyAnchorsCarryATier(t *testing.T) {
	table, _ := capability.Load()
	byTier := map[int][]string{}
	for _, r := range table {
		if r.Tier != 0 {
			byTier[r.Tier] = append(byTier[r.Tier], r.ID)
		}
	}
	want := map[int][]string{
		2: {"pictures.sd15", "video.wan22-5b-q4"},
		3: {"pictures.sdxl", "video.wan22-a14b-q4", "music.acestep"},
		4: {"pictures.krea2-turbo-q4", "video.ltx23-q4"}, // H3 is not an anchor: its licence excludes four territories (h3-licence-territory)
	}
	for tier, ids := range want {
		sort.Strings(ids)
		sort.Strings(byTier[tier])
		if strings.Join(byTier[tier], ",") != strings.Join(ids, ",") {
			t.Errorf("tier %d anchors: %v, want %v", tier, byTier[tier], ids)
		}
	}
}

func TestTiersMarkdownIsWorkedOutFromTheAnchors(t *testing.T) {
	table, _ := capability.Load()
	md := capability.TiersMarkdown(table)
	lines := strings.Split(strings.TrimRight(md, "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("%d lines: %s", len(lines), md)
	}
	for i, want := range []string{
		"| 1 | Potato 🥔 (Mierder) | Motion graphics, music videos and song lyrics",
		"| 2 | Decent (Apañao) | Pictures: Stable Diffusion 1.5; Video: Wan 2.2 5B (Q4) | a card with 8 GB of video memory |",
		"| 3 | Solid (Majo) | Everything of tier 2, and ",
		"| 4 | Beast (Bestia) | Everything of tier 3, and ",
	} {
		if !strings.HasPrefix(lines[i+2], want) {
			t.Errorf("line %d: %q, want it to start with %q", i+2, lines[i+2], want)
		}
	}
	if !strings.Contains(lines[4], "a card with 12 GB of video memory and 21 GB of RAM") || !strings.Contains(lines[5], "a card with 16 GB of video memory and 24 GB of RAM") {
		t.Errorf("the minimums: %q / %q", lines[4], lines[5])
	}
	// changing an anchor changes the table: that is what the check against the README is for
	for i := range table {
		if table[i].ID == "video.wan22-5b-q4" {
			table[i].Tier = 3
		}
	}
	if capability.TiersMarkdown(table) == md {
		t.Error("moving an anchor of tier changed nothing")
	}
}

// The tier counts `experimental` as fitting, and says so when it rests on it.
func TestTheTierSaysWhenItRestsOnTheExperimental(t *testing.T) {
	amd16 := machine.Machine{RAMMB: 32768, Vulkan: true, GPUs: []machine.GPU{amd(16384)}}
	tr := tierOf(t, amd16, "auto")
	if tr.Level != 4 || !tr.Experimental {
		t.Fatalf("a 16 GB AMD card: %+v", tr)
	}
	if tr.Headline.ES != "Tu equipo es nivel Bestia (experimental: Vulkan sin probar en tu tarjeta)" ||
		tr.Headline.EN != "Your machine is Beast tier (experimental: Vulkan untested on your card)" {
		t.Errorf("headline: %+v", tr.Headline)
	}
	if tr.Invite.ES != "Si lo pruebas, mándanos un informe de equipo: "+capability.MachineReportURL || tr.Invite.EN != "If you try it, send us a machine report: "+capability.MachineReportURL {
		t.Errorf("invite: %+v", tr.Invite)
	}
	// the invitation is kind and about trying: it never speaks of the person's skill or taste
	for _, s := range []string{tr.Invite.ES, tr.Invite.EN} {
		for _, bad := range []string{"pobre", "poor", "noob", "novato", "lento", "slow"} {
			if strings.Contains(strings.ToLower(s), bad) {
				t.Errorf("%q: %s", s, bad)
			}
		}
	}

	for _, c := range []struct {
		name string
		m    machine.Machine
		dev  string
		want int
		exp  bool
	}{
		{"NVIDIA 16 GB: Bestia, measured backend, no mark", nv(16), "auto", 4, false},
		{"Apple 24 GB: Metal is not experimental", machine.Machine{RAMMB: 24576, GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple", VRAMMB: mb(18432), Unified: true, Backend: machine.BackendMetal}}}, "auto", 4, false},
		{"AMD 8 GB: Apañao on Vulkan", machine.Machine{RAMMB: 32768, Vulkan: true, GPUs: []machine.GPU{amd(8192)}}, "auto", 2, true},
		{"no GPU: Potato, nothing to mark", machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{}}, "auto", 1, false},
		{"the CPU view of an AMD machine", amd16, "cpu", 1, false},
	} {
		got := tierOf(t, c.m, c.dev)
		if got.Level != c.want || got.Experimental != c.exp {
			t.Errorf("%s: tier %d experimental %v, want %d %v", c.name, got.Level, got.Experimental, c.want, c.exp)
		}
		if !c.exp && (strings.Contains(got.Headline.EN, "experimental") || got.Invite.EN != "" || got.Invite.ES != "") {
			t.Errorf("%s: no mark and no invitation expected: %+v", c.name, got)
		}
	}
}

// An anchor that is not reached does not mark the tier: an AMD card that stops at a lower tier because of RAM is marked only for what it needs.
func TestOnlyTheAnchorsOfTheReachedTierMarkIt(t *testing.T) {
	// 16 GB AMD card but 16 GB of RAM: the anchors of Majo and Bestia need more RAM, so it stops at Apañao, whose two anchors are experimental
	m := machine.Machine{RAMMB: 16384, Vulkan: true, GPUs: []machine.GPU{amd(16384)}}
	tr := tierOf(t, m, "auto")
	if tr.Level != 2 || !tr.Experimental {
		t.Fatalf("%+v", tr)
	}
	// without Vulkan for sd in the table the same card stays at tier 1: nothing it reached is experimental
	table, _ := capability.Load()
	for i := range table {
		if table[i].Engine == "sd" {
			var kept []string
			for _, b := range table[i].Backends {
				if b != capability.Vulkan {
					kept = append(kept, b)
				}
			}
			table[i].Backends = kept
		}
	}
	rep, _ := capability.BuildReport(table, machine.Machine{RAMMB: 32768, Vulkan: true, GPUs: []machine.GPU{amd(16384)}}, "auto")
	if rep.Tier.Level != 1 || rep.Tier.Experimental {
		t.Errorf("%+v", rep.Tier)
	}
}
