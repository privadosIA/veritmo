package looks

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"veritmo/internal/video/motion"
)

// How long a vertical film takes to draw against a wide one (add-vertical-films D6), when asked for: VERITMO_VERTICAL_TIMES set, on a machine
// with nothing else to do.
func TestVerticalTimes(t *testing.T) {
	if os.Getenv("VERITMO_VERTICAL_TIMES") == "" {
		t.Skip("VERITMO_VERTICAL_TIMES is not set")
	}
	browser := browserPath(t)
	for _, look := range []string{Comic, Diagram, Miniature} {
		for _, set := range []string{"street", "room"} {
			var took [2]float64
			for n, tall := range []bool{false, true} {
				plan, song := sheetFilm(t, look, []sheetScene{{set: set, light: "night", shot: "orbit", does: "wait", text: "y miro la luna desde mi ventana", objects: []string{Figure, "moon"}}})
				song.Vertical = tall
				codes := []string{RuleCode(look, plan.Scenes[0])}
				history, err := History(context.Background(), browser, look, song, codes)
				if err != nil {
					t.Fatal(look, err)
				}
				p, err := ScenePage(look, song, codes, 0, history)
				if err != nil {
					t.Fatal(look, err)
				}
				if tall {
					p.Width, p.Height = 1080, 1920
				}
				Extend(&p)
				p.Duration = 3
				began := time.Now()
				frames, _, err := motion.Render(context.Background(), motion.Job{Page: p, FPS: 30, Browser: browser, Out: filepath.Join(t.TempDir(), "s.mp4"), Limits: motion.Limits{Frame: time.Minute, Load: time.Minute}})
				if err != nil {
					t.Fatal(look, set, err)
				}
				took[n] = time.Since(began).Seconds() / (float64(frames) / 30)
			}
			t.Logf("%-9s %-6s: %.1f s a second of song wide, %.1f vertical, %.2f times", look, set, took[0], took[1], took[1]/took[0])
		}
	}
}
