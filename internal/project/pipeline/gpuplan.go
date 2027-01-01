package pipeline

// gpuplan.go: where each kind of job (a picture, a video) goes when the machine has several cards (openspec split-image-and-video-across-gpus).
// PlanGPUs is a pure function of the cards and of what the project needs, so it is tested with made-up cards and never touches one.

import (
	"context"
	"veritmo/internal/platform/runner"

	"fmt"
	"sort"
	"strconv"
	"strings"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/sched"

	"veritmo/internal/capability"
	"veritmo/internal/project/config"
)

// PlanMode is how the cards share the work of a run.
type PlanMode string

const (
	// PlanSingle means one card does everything (or nothing is pinned, when no card could be read).
	PlanSingle PlanMode = "single"
	// PlanScene means every card takes whole scenes, a picture and then its video, as `--gpu 0,1` always did.
	PlanScene PlanMode = "scene"
	// PlanPhase means the cards that cannot animate only draw pictures; the ones that can animate take the videos and draw when no video is ready.
	PlanPhase PlanMode = "phase"
	// PlanNone means no card takes the video model as it is; the best card runs as before, with the low-memory handling the run already has.
	PlanNone PlanMode = "none"
)

// The values of the choice (`--gpu-plan`, `gpu_plan`): "" and "auto" decide from the cards.
const (
	GPUPlanAuto   = "auto"
	GPUPlanScene  = "scene"
	GPUPlanPhase  = "phase"
	GPUPlanSingle = "single"
)

// ValidGPUPlan says whether s is a value of the choice.
func ValidGPUPlan(s string) bool {
	switch s {
	case "", GPUPlanAuto, GPUPlanScene, GPUPlanPhase, GPUPlanSingle:
		return true
	}
	return false
}

// What a card keeps for the desktop: the margin of the capability table.
const planDesktopReserveMB = 400

// Card is a GPU as the planner sees it.
type Card struct {
	Index string
	// TotalMB and FreeMB are the card's memory and what is free now (what other programs, a local model among them, leave). FreeMB wins when known.
	TotalMB, FreeMB int
	// Speed is how many times slower than the reference card this one has been (below 1 is faster); 0 when nobody has measured it. AnimateSpeed is the same
	// measured on its videos alone; it decides which card animates.
	Speed, AnimateSpeed float64
}

// usableMB is the memory a job can count on: what the card has minus the desktop's share, and no more than what is free now (what other programs hold, a local
// model among them, is already out of the free figure, and so is the desktop's, which is therefore not taken off twice).
func (c Card) usableMB() int {
	switch {
	case c.TotalMB > 0 && c.FreeMB > 0:
		return min(c.TotalMB-planDesktopReserveMB, c.FreeMB)
	case c.TotalMB > 0:
		return c.TotalMB - planDesktopReserveMB
	}
	return c.FreeMB
}

// fits says the job's memory is within what the card can offer. It is the table's "tight" too: the 12 GB card took LTX 2.3 (11.5 GB in the table) 33 times
// in a run and peaked at 11.3 GB.
func (c Card) fits(needMB int) bool { return c.usableMB() >= needMB }

// Needs is what the project asks of a card.
type Needs struct {
	// DrawMB and AnimateMB are the video memory a picture job and a video job take (the capability table's figure, or the size of the model files).
	DrawMB, AnimateMB int
	// Animated is how many scenes make a video.
	Animated int
	// AnimateSlots is how many videos the RAM lets run at once (the budget of the run over the estimate of one); 0 when it is not known. With one, a second card
	// cannot animate at the same time: it waits for the first, as the two cards did in videoclip2 (67 videos, not one second of overlap).
	AnimateSlots int
	// AnimateRAM is the RAM budget one video takes (bytes, from the size of its model files) and AvailRAM what the machine has available now; with them the plan can
	// say how much memory would let every card that could animate do it at the same time. 0 when not known.
	AnimateRAM, AvailRAM int64
	// Blocker, when not empty, names a scene that cannot be split into a picture job and a video job (a browser, Cycles, lip sync use the cards in their own way).
	Blocker string
}

// Plan says where the work goes and why.
type Plan struct {
	Mode PlanMode `json:"mode"`
	// Cards are the cards the run uses, the fastest first; Animate are the ones of them that take video jobs in the phase mode (the rest only draw).
	Cards   []string `json:"cards"`
	Animate []string `json:"animate,omitempty"`
	Reason  string   `json:"reason"`
	// RAMForAllGB is, when the RAM kept a card from making videos (it draws instead), the RAM in GB with which all the cards that could make them would do it at
	// the same time; 0 when the RAM did not decide.
	RAMForAllGB int      `json:"ram_for_all_gb,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
	// why is the code of Reason, which the warning of a run carries.
	why string
}

// GPUList is the value of the --gpu flag that makes the run use the cards of the plan ("" when it pins none).
func (p Plan) GPUList() string { return strings.Join(p.Cards, ",") }

// PlanGPUs decides the mode and the cards. choice is "", "auto", "scene", "phase" or "single".
func PlanGPUs(cards []Card, need Needs, choice string) Plan {
	if len(cards) == 0 {
		return Plan{Mode: PlanSingle, why: "cards_unreadable", Reason: "the cards could not be read, so nothing is pinned"}
	}
	cards = fastestFirst(cards)
	if len(cards) == 1 {
		return Plan{Mode: PlanSingle, Cards: []string{cards[0].Index}, why: "one_card", Reason: fmt.Sprintf("one card (%s)", cards[0].Index)}
	}
	switch choice {
	case GPUPlanSingle:
		return Plan{Mode: PlanSingle, Cards: []string{cards[0].Index}, why: "asked_single", Reason: fmt.Sprintf("asked: one card, the fastest (%s)", cards[0].Index)}
	case GPUPlanScene:
		return Plan{Mode: PlanScene, Cards: indexes(cards), why: "asked_scene", Reason: "asked: every card takes whole scenes"}
	}

	var draw, anim, drawOnly []Card
	var warns []string
	for _, c := range cards {
		canDraw, canAnim := c.fits(need.DrawMB), need.Animated > 0 && c.fits(need.AnimateMB)
		switch {
		case canAnim:
			anim = append(anim, c)
			draw = append(draw, c)
		case canDraw:
			drawOnly = append(drawOnly, c)
			draw = append(draw, c)
		default:
			warns = append(warns, fmt.Sprintf("card %s (%d MB usable) takes no job of this project, so it gets none", c.Index, max(c.usableMB(), 0)))
		}
	}

	// the RAM lets only so many videos run at once: the others would wait for them, so they draw instead; the ones that animate are the fastest
	ramForAll := 0
	if need.AnimateSlots > 0 && len(anim) > need.AnimateSlots {
		if need.AnimateRAM > 0 {
			ramForAll = int((sched.Margin + int64(len(anim))*need.AnimateRAM + sched.GiB - 1) / sched.GiB)
		}
		anim = animFirst(anim)
		for _, c := range anim[need.AnimateSlots:] {
			if c.fits(need.DrawMB) {
				drawOnly = append(drawOnly, c)
			} else {
				warns = append(warns, fmt.Sprintf("card %s could animate but the RAM lets %d video(s) run at once and it cannot draw", c.Index, need.AnimateSlots))
			}
		}
		anim = anim[:need.AnimateSlots]
	}

	if need.Blocker != "" {
		who := anim
		if need.Animated == 0 {
			who = draw
		}
		warns = append(warns, "the work is not split into pictures and videos: "+need.Blocker)
		return sceneOrSingle(cards, who, warns, "work_not_split", "every card takes whole scenes")
	}
	if need.Animated == 0 {
		return sceneOrSingle(cards, draw, warns, "no_video", "no scene makes a video, so every card that can draw takes pictures")
	}
	if len(anim) == 0 {
		best := mostFree(cards)
		return Plan{Mode: PlanNone, Cards: []string{best.Index}, Warnings: warns, why: "video_fits_no_card",
			Reason: fmt.Sprintf("no card takes the video model as it is (%d MB needed): the card with the most memory (%s) runs it as before", need.AnimateMB, best.Index)}
	}
	if len(drawOnly) == 0 {
		return sceneOrSingle(cards, anim, warns, "all_take_video", "every card takes the video model, so each takes whole scenes")
	}
	return Plan{Mode: PlanPhase, Cards: indexes(append(append([]Card{}, anim...), drawOnly...)), Animate: indexes(anim), Warnings: warns, why: "split_by_phase",
		Reason: phaseReason(anim, drawOnly, need, ramForAll), RAMForAllGB: ramForAll}
}

// phaseReason says why the cards were split.
func phaseReason(anim, drawOnly []Card, need Needs, ramForAllGB int) string {
	if need.AnimateSlots > 0 && need.AnimateSlots <= len(anim) && len(drawOnly) > 0 && drawOnly[0].fits(need.AnimateMB) {
		more := ""
		if ramForAllGB > 0 {
			more = fmt.Sprintf(" With about %d GB of RAM (this machine has %d GB available) they would all make videos at the same time.", ramForAllGB, need.AvailRAM/sched.GiB)
		}
		return fmt.Sprintf("the RAM lets %d video(s) run at once, so card %s (the fastest at them) animates and %s only draws pictures: the videos are made one at a time, not by both cards together.%s", need.AnimateSlots, joinIdx(anim), joinIdx(drawOnly), more)
	}
	return fmt.Sprintf("card %s takes the videos (%d MB needed) and %s only draws pictures: it does not fit them", joinIdx(anim), need.AnimateMB, joinIdx(drawOnly))
}

// animFirst orders the cards by how fast they have made videos (the measured figure of the videos, else the general one), the fastest first.
func animFirst(cards []Card) []Card {
	out := append([]Card(nil), cards...)
	speed := func(c Card) float64 {
		switch {
		case c.AnimateSpeed > 0:
			return c.AnimateSpeed
		case c.Speed > 0:
			return c.Speed
		}
		return 1
	}
	sort.SliceStable(out, func(i, j int) bool { return speed(out[i]) < speed(out[j]) })
	return out
}

// sceneOrSingle is the scene mode over who, or one card when who has fewer than two.
func sceneOrSingle(all, who []Card, warns []string, code, why string) Plan {
	switch len(who) {
	case 0:
		best := mostFree(all)
		return Plan{Mode: PlanSingle, Cards: []string{best.Index}, Warnings: warns, why: "no_card_known", Reason: fmt.Sprintf("no card is known to take the work: the card with the most memory (%s) runs it", best.Index)}
	case 1:
		return Plan{Mode: PlanSingle, Cards: []string{who[0].Index}, Warnings: warns, why: "only_card", Reason: fmt.Sprintf("only card %s takes the work", who[0].Index)}
	}
	return Plan{Mode: PlanScene, Cards: indexes(who), Warnings: warns, why: code, Reason: why}
}

// fastestFirst orders the cards by measured speed (a card with none counts as the reference) and then by free memory, then by index.
func fastestFirst(cards []Card) []Card {
	out := append([]Card(nil), cards...)
	speed := func(c Card) float64 {
		if c.Speed <= 0 {
			return 1
		}
		return c.Speed
	}
	mem := func(c Card) int {
		if c.FreeMB > 0 {
			return c.FreeMB
		}
		return c.TotalMB
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if speed(a) != speed(b) {
			return speed(a) < speed(b)
		}
		if mem(a) != mem(b) {
			return mem(a) > mem(b)
		}
		ai, _ := strconv.Atoi(a.Index)
		bi, _ := strconv.Atoi(b.Index)
		return ai < bi
	})
	return out
}

func mostFree(cards []Card) Card {
	best := cards[0]
	for _, c := range cards[1:] {
		if c.usableMB() > best.usableMB() {
			best = c
		}
	}
	return best
}

func indexes(cards []Card) []string {
	out := make([]string, len(cards))
	for i, c := range cards {
		out[i] = c.Index
	}
	return out
}

func joinIdx(cards []Card) string { return strings.Join(indexes(cards), ",") }

// NeedsFor reads what the project asks of a card: the video memory of its picture and video engines (the capability table's figure when the row has
// one, the size of the model files otherwise), how many scenes make a video, and whether a scene cannot be split between cards.
func NeedsFor(cfg *config.Config, base string, table capability.Table, availRAM int64) Needs {
	n := Needs{}
	for _, s := range cfg.Scenes {
		if isAnimated(cfg, s) {
			n.Animated++
		}
		if n.Blocker == "" {
			switch {
			case s.IsMotionGraphic() || s.Overlay != nil:
				n.Blocker = fmt.Sprintf("scene %q draws a motion graphic or an overlay with a browser", s.ID)
			case s.IsBlender():
				n.Blocker = fmt.Sprintf("scene %q is rendered with Blender, which takes a card of its own", s.ID)
			case s.Lipsync:
				n.Blocker = fmt.Sprintf("scene %q asks for lip sync, which uses a card after the clip", s.ID)
			}
		}
	}
	n.DrawMB = rowOrFiles(table, ideogramRowID(cfg), renderFootprint(cfg, base))
	if n.Animated > 0 {
		asVideo := *cfg
		if asVideo.Output.Mode == "" {
			asVideo.Output.Mode = config.ModeVideo // a project that does not say is a video one
		}
		n.AnimateMB = rowOrFiles(table, videoRowID(&asVideo), animateFootprint(cfg, base))
		n.AnimateSlots = animateSlots(animateFootprint(cfg, base), availRAM)
		n.AnimateRAM, n.AvailRAM = sched.Estimate(animateFootprint(cfg, base)), availRAM
	}
	return n
}

// animateSlots is how many videos fit in the RAM budget of a run at once (see sched.NewBudgetFromAvailable): 0 when the footprint or the RAM is not known.
func animateSlots(footprint, availRAM int64) int {
	est := sched.Estimate(footprint)
	if est <= 0 || availRAM <= 0 {
		return 0
	}
	return max(int((availRAM-sched.Margin)/est), 1)
}

// rowOrFiles is the measured video memory of the row of the capability table, or the size of the model files in MB when the row has no figure.
func rowOrFiles(table capability.Table, row string, files int64) int {
	for _, r := range table {
		if r.ID == row && r.VRAMMB != nil && *r.VRAMMB > 0 {
			return *r.VRAMMB
		}
	}
	return int(files >> 20)
}

// planForRun is the plan of a run: the cards of the machine (or only the listed ones, when the run names them) and what the project needs.
func planForRun(cfg *config.Config, opts Options, listed []string) Plan {
	read := opts.Cards
	if read == nil {
		read = QueryCards
	}
	cards := read()
	if len(listed) > 0 {
		keep := map[string]bool{}
		for _, g := range listed {
			keep[g] = true
		}
		var only []Card
		for _, c := range cards {
			if keep[c.Index] {
				only = append(only, c)
			}
		}
		cards = only
		if len(cards) == 0 { // the listed cards could not be read: they are used as named
			cards = nil
			for _, g := range listed {
				cards = append(cards, Card{Index: g})
			}
		}
	}
	table := opts.Capability
	if table == nil {
		table, _ = capability.Load()
	}
	choice := opts.GPUPlan
	if len(listed) > 0 && (choice == GPUPlanAuto) && len(listed) == 1 {
		choice = GPUPlanSingle
	}
	avail := opts.MemAvailable
	if avail == nil {
		avail = sched.MemAvailable
	}
	ram, _ := avail()
	return PlanGPUs(cards, NeedsFor(cfg, opts.Dir, table, ram), choice)
}

// announcePlan tells the run's stream where the work goes, when it is shared among cards (the stream has no event for information: a notice of the run).
func announcePlan(e *events.Emitter, p Plan) {
	if p.Mode != PlanSingle || len(p.Warnings) > 0 {
		e.WarnAs("_global", warnGPUPlan, map[string]any{"mode": string(p.Mode), "reason": p.why, "ram_for_all_gb": p.RAMForAllGB}, fmt.Sprintf("gpu plan (%s): %s", p.Mode, p.Reason))
	}
	for _, w := range p.Warnings {
		e.WarnAs("_global", warnGPUPlan, map[string]any{"mode": string(p.Mode), "detail": w}, "gpu plan: "+w)
	}
}

// QueryCards reads the cards through nvidia-smi: index, total and free memory. Empty when it is not there or fails.
func QueryCards() []Card {
	out, err := runner.NvidiaSMI(context.Background(), "--query-gpu=index,memory.total,memory.free", "--format=csv,noheader,nounits")
	if err != nil {
		return nil
	}
	var cards []Card
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, ",")
		if len(f) < 3 {
			continue
		}
		total, e1 := strconv.Atoi(strings.TrimSpace(f[1]))
		free, e2 := strconv.Atoi(strings.TrimSpace(f[2]))
		if e1 != nil || e2 != nil {
			continue
		}
		cards = append(cards, Card{Index: strings.TrimSpace(f[0]), TotalMB: total, FreeMB: free})
	}
	return cards
}
