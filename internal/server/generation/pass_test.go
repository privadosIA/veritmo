package generation

import (
	"strings"
	"testing"
)

func TestLongestPassByCard(t *testing.T) {
	const ltx = 11520
	two := planMachine{VRAMMB: 16311, Cards: []int{12282, 16311}}
	small := planMachine{VRAMMB: 16311, Cards: []int{8192, 16311}}
	for name, c := range map[string]struct {
		engine string
		m      planMachine
		res    string
		own    int
		want   int
	}{
		"12 GB":                            {"ltx-2.3", machine(12282, 32), "768x416", 49, 121},
		"16 GB":                            {"ltx-2.3", machine(16311, 32), "768x416", 49, 185},
		"12 and 16 GB: the smaller":        {"ltx-2.3", two, "768x416", 49, 121},
		"a card too small does not count":  {"ltx-2.3", small, "768x416", 49, 185},
		"square, a few per cent larger":    {"ltx-2.3", machine(12282, 32), "576x576", 49, 121},
		"a larger picture, fewer frames":   {"ltx-2.3", machine(12282, 32), "1024x576", 49, 65},
		"never less than its own clip":     {"ltx-2.3", machine(12282, 32), "1920x1088", 49, 49},
		"a smaller picture, no more":       {"ltx-2.3", machine(12282, 32), "384x224", 49, 121},
		"not measured further: Wan":        {"wan", machine(16311, 32), "832x480", 33, 33},
		"not measured further: MiniMax H3": {"minimax-h3", machine(16311, 32), "864x480", 56, 56},
	} {
		if got := longestPass(c.engine, ltx, c.m, c.res, c.own); got != c.want {
			t.Errorf("%s: %d frames, want %d", name, got, c.want)
		}
	}
}

func TestOptionsSayTheLongestPass(t *testing.T) {
	cat := fullCatalog()
	seconds := func(vram int) map[string]float64 {
		out := map[string]float64{}
		for _, v := range buildVideoOptions(cat, machine(vram, 64), "") {
			if v.Available {
				out[v.ID] = v.MaxPassSeconds
			} else if v.MaxPassSeconds != 0 {
				t.Errorf("%s cannot run and says %v s", v.ID, v.MaxPassSeconds)
			}
		}
		return out
	}
	if got := seconds(12282)["ltx"]; got != 5 {
		t.Errorf("12 GB: %v s, want 5", got)
	}
	if got := seconds(16311)["ltx"]; got != 7.7 {
		t.Errorf("16 GB: %v s, want 7.7", got)
	}
	for id, got := range seconds(16311) {
		if got <= 0 {
			t.Errorf("%s: no longest pass", id)
		}
	}
}

func TestAGenerationThatFitsPlaysOnceForward(t *testing.T) {
	cat := fullCatalog()
	m := machine(12282, 64)
	ch, _ := findChoice(videoChoices(cat, m), "ltx")
	plan := func(duration float64, playback string) *videoPlan {
		p, err := planVideo("x", videoRequest{Prompt: "p", Duration: duration, AspectRatio: "16:9", Quality: "high", WholePass: true, Playback: playback}, ch, cat, m, "")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// 4 s fit: the model is asked for them and the clip is converted forward.
	four := plan(4, "")
	a := *four.Config.Defaults.Animate
	if a.Frames != 97 || a.Playback != "forward" || four.Playback != "once" || four.ClipSeconds != 4 || len(four.Warnings) != 0 {
		t.Errorf("4 s: %d frames, %q, %q, %v s, %v", a.Frames, a.Playback, four.Playback, four.ClipSeconds, four.Warnings)
	}
	// 10 s do not: forward and back as before, and said so.
	ten := plan(10, "")
	a = *ten.Config.Defaults.Animate
	if a.Frames != 0 && a.Frames != 49 || a.Playback != "" || ten.Playback != "loop" || ten.ClipSeconds != 4.1 || len(ten.Warnings) != 1 || !strings.Contains(ten.Warnings[0], "2.0 s") {
		t.Errorf("10 s: %d frames, %q, %q, %v s, %v", a.Frames, a.Playback, ten.Playback, ten.ClipSeconds, ten.Warnings)
	}
	held := plan(10, "forward")
	if held.Config.Defaults.Animate.Playback != "forward" || held.Playback != "hold" || held.ClipSeconds != 2 || len(held.Warnings) != 0 {
		t.Errorf("10 s forward: %q, %v s, %v", held.Playback, held.ClipSeconds, held.Warnings)
	}
	if plan(2, "").Estimate >= plan(5, "").Estimate {
		t.Error("a longer pass makes more frames and costs more")
	}
	if plan(15, "").Estimate != plan(20, "").Estimate {
		t.Error("beyond one pass the duration does not change the cost")
	}
}
