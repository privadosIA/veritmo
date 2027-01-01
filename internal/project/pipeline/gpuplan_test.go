package pipeline

import (
	"reflect"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/project/config"
)

// The cards of the machine this was designed on: an RTX 4070 and an RTX 5060 Ti.
var (
	card4070   = Card{Index: "0", TotalMB: 12282, FreeMB: 11800}
	card5060Ti = Card{Index: "1", TotalMB: 16311, FreeMB: 15800}
)

func TestPlanGPUs(t *testing.T) {
	tests := []struct {
		name    string
		cards   []Card
		need    Needs
		choice  string
		mode    PlanMode
		cardsIx []string
		animate []string
		warns   string
	}{
		{name: "the cards cannot be read", need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanSingle},
		{name: "one card", cards: []Card{card5060Ti}, need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanSingle, cardsIx: []string{"1"}},
		{name: "both cards take the video model: whole scenes on each", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanScene, cardsIx: []string{"1", "0"}},
		{name: "the video model fits only the big card: the small one draws", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000, AnimateMB: 14000, Animated: 3}, mode: PlanPhase, cardsIx: []string{"1", "0"}, animate: []string{"1"}},
		{name: "no card takes the video model", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000, AnimateMB: 30000, Animated: 3}, mode: PlanNone, cardsIx: []string{"1"}},
		{name: "no scene makes a video: both draw", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000}, mode: PlanScene, cardsIx: []string{"1", "0"}},
		{name: "a card that takes nothing is left out with a warning", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 13000, AnimateMB: 14000, Animated: 2}, mode: PlanSingle, cardsIx: []string{"1"}, warns: "card 0"},
		{name: "a browser scene is not split", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000, AnimateMB: 14000, Animated: 3, Blocker: `scene "a" draws a motion graphic`}, mode: PlanSingle, cardsIx: []string{"1"}, warns: "not split"},
		{name: "a browser scene with both cards able: whole scenes", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3, Blocker: `scene "a" draws a motion graphic`}, mode: PlanScene, cardsIx: []string{"1", "0"}, warns: "not split"},
		{name: "asked: one card", cards: []Card{card4070, card5060Ti}, choice: GPUPlanSingle,
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanSingle, cardsIx: []string{"1"}},
		{name: "asked: whole scenes, whatever fits", cards: []Card{card4070, card5060Ti}, choice: GPUPlanScene,
			need: Needs{DrawMB: 6000, AnimateMB: 14000, Animated: 3}, mode: PlanScene, cardsIx: []string{"1", "0"}},
		{name: "asked: phase, with both able, still whole scenes", cards: []Card{card4070, card5060Ti}, choice: GPUPlanPhase,
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanScene, cardsIx: []string{"1", "0"}},
		{name: "the faster card goes first", cards: []Card{{Index: "0", TotalMB: 16000, FreeMB: 16000, Speed: 0.8}, {Index: "1", TotalMB: 16000, FreeMB: 16000, Speed: 1.4}},
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanScene, cardsIx: []string{"0", "1"}},
		{name: "a card held by another program counts for what is left", cards: []Card{card4070, {Index: "1", TotalMB: 16311, FreeMB: 8000}},
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3}, mode: PlanPhase, cardsIx: []string{"0", "1"}, animate: []string{"0"}},
		{name: "the RAM lets one video run at once: the fastest card animates and the other draws", cards: []Card{{Index: "0", TotalMB: 12282, FreeMB: 11800, AnimateSpeed: 0.8}, {Index: "1", TotalMB: 16311, FreeMB: 15800, AnimateSpeed: 1.1}},
			need: Needs{DrawMB: 6000, AnimateMB: 11520, Animated: 3, AnimateSlots: 1}, mode: PlanPhase, cardsIx: []string{"0", "1"}, animate: []string{"0"}},
		{name: "without a measured speed of the videos the general one decides", cards: []Card{{Index: "0", TotalMB: 16000, FreeMB: 16000, Speed: 1.3}, {Index: "1", TotalMB: 16000, FreeMB: 16000, Speed: 0.9}},
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3, AnimateSlots: 1}, mode: PlanPhase, cardsIx: []string{"1", "0"}, animate: []string{"1"}},
		{name: "the RAM lets two videos run at once: whole scenes on each card", cards: []Card{card4070, card5060Ti},
			need: Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3, AnimateSlots: 2}, mode: PlanScene, cardsIx: []string{"1", "0"}},
		{name: "a 12 GB card takes a 11.5 GB video model (tight, as the table says and as it ran)", cards: []Card{{Index: "0", TotalMB: 12282, FreeMB: 11640}},
			need: Needs{DrawMB: 6000, AnimateMB: 11520, Animated: 3}, mode: PlanSingle, cardsIx: []string{"0"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := PlanGPUs(tc.cards, tc.need, tc.choice)
			if p.Mode != tc.mode {
				t.Fatalf("mode = %s (%s), want %s", p.Mode, p.Reason, tc.mode)
			}
			if !reflect.DeepEqual(p.Cards, tc.cardsIx) && !(len(p.Cards) == 0 && len(tc.cardsIx) == 0) {
				t.Errorf("cards = %v, want %v", p.Cards, tc.cardsIx)
			}
			if !reflect.DeepEqual(p.Animate, tc.animate) && !(len(p.Animate) == 0 && len(tc.animate) == 0) {
				t.Errorf("animate = %v, want %v", p.Animate, tc.animate)
			}
			if p.Reason == "" {
				t.Error("the plan has no reason")
			}
			if tc.warns != "" && !strings.Contains(strings.Join(p.Warnings, "|"), tc.warns) {
				t.Errorf("warnings = %v, want one with %q", p.Warnings, tc.warns)
			}
		})
	}
}

func TestPlanGPUListIsTheFlagValue(t *testing.T) {
	p := PlanGPUs([]Card{card4070, card5060Ti}, Needs{DrawMB: 6000, AnimateMB: 14000, Animated: 1}, "")
	if got := p.GPUList(); got != "1,0" {
		t.Fatalf("GPUList = %q, want 1,0", got)
	}
	if _, err := ParseGPUs(p.GPUList()); err != nil {
		t.Fatalf("the list is not a valid --gpu value: %v", err)
	}
}

func TestNeedsForReadsTheCapabilityTableAndTheScenes(t *testing.T) {
	vram := 10500
	table := capability.Table{{ID: "video.wan22-5b-q4", VRAMMB: &vram}}
	cfg := &config.Config{
		Defaults: config.Defaults{Animate: &config.Animate{DiffusionModel: "wan2.2-ti2v-5b-Q4_K_M.gguf"}},
		Scenes:   []config.Scene{{ID: "a", Animate: true}, {ID: "b"}},
	}
	n := NeedsFor(cfg, t.TempDir(), table, 0)
	if n.Animated != 1 || n.AnimateMB != vram || n.Blocker != "" {
		t.Fatalf("needs = %+v, want 1 animated scene, %d MB, no blocker", n, vram)
	}
	cfg.Scenes = append(cfg.Scenes, config.Scene{ID: "c", Lipsync: true})
	if n := NeedsFor(cfg, t.TempDir(), table, 0); !strings.Contains(n.Blocker, `"c"`) {
		t.Fatalf("a lip sync scene is not a blocker: %+v", n)
	}
}

func TestValidGPUPlan(t *testing.T) {
	for _, ok := range []string{"", "auto", "scene", "phase", "single"} {
		if !ValidGPUPlan(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	if ValidGPUPlan("both") {
		t.Error("both is not a value")
	}
}

func TestAnimateSlotsFollowTheRAMBudget(t *testing.T) {
	const gib = int64(1) << 30
	for _, tc := range []struct {
		name           string
		footprint, ram int64
		want           int
	}{
		{"LTX (24 GiB of files, 27.6 GiB estimated) on 58 GiB available: one", 24 * gib, 58 * gib, 1},
		{"the same with 70 GiB: two", 24 * gib, 70 * gib, 2},
		{"never below one, however little RAM", 24 * gib, 10 * gib, 1},
		{"RAM unknown", 24 * gib, 0, 0},
		{"no model files", 0, 58 * gib, 0},
	} {
		if got := animateSlots(tc.footprint, tc.ram); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestPlanGPUs_TheReasonOfAPhaseSaysWhetherTheRAMOrTheMemoryDecided(t *testing.T) {
	ram := PlanGPUs([]Card{card4070, card5060Ti}, Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3, AnimateSlots: 1}, GPUPlanAuto)
	if !strings.Contains(ram.Reason, "RAM") {
		t.Errorf("reason = %q, want the RAM", ram.Reason)
	}
	// the plan tells the truth: the videos go one at a time, and how much RAM would make both cards work on them at once
	const gib = int64(1) << 30
	honest := PlanGPUs([]Card{card4070, card5060Ti}, Needs{DrawMB: 6000, AnimateMB: 9000, Animated: 3, AnimateSlots: 1, AnimateRAM: 28 * gib, AvailRAM: 58 * gib}, GPUPlanAuto)
	if honest.RAMForAllGB != 60 || !strings.Contains(honest.Reason, "one at a time") || !strings.Contains(honest.Reason, "60 GB of RAM") || !strings.Contains(honest.Reason, "58 GB available") {
		t.Errorf("ram_for_all_gb %d, reason = %q: it must say the videos go one at a time and that 60 GB would make both work at once", honest.RAMForAllGB, honest.Reason)
	}
	mem := PlanGPUs([]Card{card4070, card5060Ti}, Needs{DrawMB: 6000, AnimateMB: 14000, Animated: 3}, GPUPlanAuto)
	if !strings.Contains(mem.Reason, "does not fit") {
		t.Errorf("reason = %q, want the memory", mem.Reason)
	}
}
