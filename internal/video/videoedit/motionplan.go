package videoedit

// motionplan.go: which video model a card takes for motion control, for how long, with what memory budget, and how long it should take. The figures
// are of the trial try-character-animation (2026-12-27, an RTX 5060 Ti of 16 GB and an RTX 4070 of 12).

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"veritmo/internal/platform/runner"
)

// The models of motion control, as a result names them.
const (
	EngineVace14B = "wan2.2-vace-fun-14b"
	EngineVace13  = "wan2.1-vace-1.3b"
)

// The lengths of a clip of motion control, in seconds; a clip of s seconds has s*16+1 pictures (33, 49, 65, 81).
const (
	MinMotionSeconds = 2
	MaxMotionSeconds = 18 // four pieces of 5 s; longer than one run of the model is made in pieces: see motionjoin.go
)

// FramesFor is how many pictures a clip of that many seconds has, at MotionFPS.
func FramesFor(seconds int) int { return seconds*MotionFPS + 1 }

// SecondsOfFrames is the longest length of a clip that pictures of a video fill, which has no pose to hold; 0 when they do not fill the shortest.
func SecondsOfFrames(pictures int) int {
	s := min((pictures-1)/MotionFPS, MaxMotionSeconds)
	if s < MinMotionSeconds {
		return 0
	}
	return s
}

// SecondsFilled is the longest length of a clip that a movement of so many pictures fills, the last one held for up to a quarter of a second; 0 when it
// does not fill the shortest.
func SecondsFilled(pictures int) int {
	s := min((pictures+MotionFPS/4-1)/MotionFPS, MaxMotionSeconds)
	if s < MinMotionSeconds {
		return 0
	}
	return s
}

// The least --max-vram (GiB) that was measured to work: 33 pictures on a card of 12 GB, and 81 on one of 16.
const (
	budgetShort = 10.5
	budgetLong  = 13.0
)

func leastBudget(seconds int) float64 {
	if seconds <= MinMotionSeconds {
		return budgetShort
	}
	return budgetLong
}

// margin is what sd takes outside its budget, in GiB: measured at 0.6 for 33 pictures and 1.0 for 81, with a little room (0.75 and 1.25).
func margin(seconds int) float64 { return 0.40625 + float64(FramesFor(seconds))/96 }

// MemoryBudget is the --max-vram (GiB) for a clip of that length on a card with freeMB of memory free, and whether it is at least the least that works.
func MemoryBudget(freeMB, seconds int) (float64, bool) {
	b := math.Floor((float64(freeMB)/1024-margin(seconds))*10) / 10
	return b, b >= leastBudget(seconds)
}

// NeededFreeMB is the free memory a card needs for a clip of that length with the 14B.
func NeededFreeMB(seconds int) int {
	return int(math.Ceil((leastBudget(seconds) + margin(seconds)) * 1024))
}

// longestRun is the longest clip the model makes in one run.
const longestRun = 5

// MotionModelFor is the model a card of totalMB takes and the longest clip it makes with it in one run; "" and 0 when the card is too small for both.
func MotionModelFor(totalMB int) (engine string, window int) {
	for s := longestRun; s >= MinMotionSeconds; s-- {
		if _, ok := MemoryBudget(totalMB, s); ok {
			return EngineVace14B, s
		}
	}
	if totalMB >= MinVRAMMB {
		return EngineVace13, MinMotionSeconds
	}
	return "", 0
}

// Card is a graphics card as motion control plans with it.
type Card struct {
	// Index is the one nvidia-smi gives (PCI order).
	Index   string
	Name    string
	TotalMB int
	FreeMB  int
}

// nvidiaCards reads the cards of the machine (the Catalog's Cards).
func nvidiaCards() ([]Card, error) {
	out, err := runner.NvidiaSMI(context.Background(), "--query-gpu=index,name,memory.total,memory.free", "--format=csv,noheader,nounits")
	if err != nil {
		return nil, fmt.Errorf("no NVIDIA card can be read: %w", err)
	}
	var cards []Card
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, ",")
		if len(f) != 4 {
			continue
		}
		total, err1 := strconv.Atoi(strings.TrimSpace(f[2]))
		free, err2 := strconv.Atoi(strings.TrimSpace(f[3]))
		if err1 != nil || err2 != nil {
			continue
		}
		cards = append(cards, Card{Index: strings.TrimSpace(f[0]), Name: strings.TrimSpace(f[1]), TotalMB: total, FreeMB: free})
	}
	if len(cards) == 0 {
		return nil, fmt.Errorf("nvidia-smi lists no card")
	}
	return cards, nil
}

// BiggestCard is the card with most memory in all.
func BiggestCard(cards []Card) Card {
	var best Card
	for _, c := range cards {
		if c.TotalMB > best.TotalMB {
			best = c
		}
	}
	return best
}

// cardNamed is the card of that index; with no index, the only one or else the biggest.
func cardNamed(cards []Card, index string) Card {
	for _, c := range cards {
		if c.Index == index {
			return c
		}
	}
	return BiggestCard(cards)
}

// TightCard14B is how much longer the 14B takes on a card that only makes the shortest clip (12 GB), against the reference card, before the card has a
// run of its own: the model does not stay on it. Measured on an RTX 4070 on 2026-12-28 (395 s for 2 s).
const TightCard14B = 1.6

// ExpectedMotion is how many seconds a run of motion control takes on the reference card (an RTX 5060 Ti) for a clip made in those pieces (the
// pictures of each run of the model) of that size: the figures measured for 33, 65 and 81 pictures of the 14B and 33 and 81 of the 1.3B, with the age
// check before them.
func ExpectedMotion(engine string, pieces []int, w, h int) float64 {
	const check = 40 // the judge of the age is loaded, asked and unloaded
	var t float64
	for _, n := range pieces {
		frames := float64(n)
		switch {
		case engine == EngineVace13:
			t += 324 + (frames-33)*15.1
		case frames <= 65:
			t += 200 + (frames-33)*13.5
		default:
			t += 632 + (frames-65)*12.4
		}
	}
	if px := float64(w * h); px > 0 {
		t *= px / (832 * 480)
	}
	return math.Round(t + check)
}
