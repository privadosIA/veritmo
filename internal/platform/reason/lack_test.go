package reason

import (
	"errors"
	"fmt"
	"testing"
)

// What is lacking says its code and figures, also wrapped, and the figures not known are left out.
func TestLack_CodesAndFigures(t *testing.T) {
	base := errors.New("the sentence")
	for name, c := range map[string]struct {
		err  error
		code string
		keys int
	}{
		"missing":          {Missing("ffmpeg", "program", "", base), NotInstalled, 2},
		"missing, command": {Missing("qwen", "model", "ollama pull qwen", base), NotInstalled, 3},
		"no memory":        {NoMemory(8000, 2000, base), Memory, 2},
		"memory unknown":   {NoMemory(0, 0, base), Memory, 0},
		"unreadable":       {Unreadable("song.mp3", base), FileUnreadable, 1},
	} {
		wrapped := fmt.Errorf("synth failed: %w", c.err)
		code, values := Of(wrapped)
		if code != c.code || len(values) != c.keys || !errors.Is(wrapped, base) {
			t.Errorf("%s: %q %v", name, code, values)
		}
	}
}
