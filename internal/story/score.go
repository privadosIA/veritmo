package story

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"veritmo/internal/music/director"
)

const scoreSystem = "You are a film composer. Reply with ONE JSON object and nothing else, in English: " +
	`{"prompt": "<the style of an instrumental score, 15 to 40 words: instruments, tempo and mood, how it changes with the story; no singing, no lyrics, no names of artists or songs>"}` +
	"\nThe music goes under dialogue: calm enough not to cover voices. No preamble, no code fences."

// ScorePrompt is what the music mode is asked for the film's score: the director writes it from the look, the arc and the logline; when no model can, it is made
// from the look. The answer says which (fallback true).
func ScorePrompt(ctx context.Context, c director.Chatter, t Treatment) (prompt string, fallback bool) {
	user := fmt.Sprintf("Logline: %s\nArc: %s\nLook: %s\n", t.Logline, t.Arc, director.StyleSuffix(t.Treatment))
	for try := 0; try < 2; try++ {
		reply, err := c.Chat(ctx, scoreSystem, user, 400)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			continue
		}
		raw, err := object(reply)
		if err != nil {
			continue
		}
		var j struct {
			Prompt string `json:"prompt"`
		}
		if json.Unmarshal([]byte(raw), &j) == nil && strings.TrimSpace(j.Prompt) != "" {
			return strings.TrimSpace(j.Prompt), false
		}
	}
	return fmt.Sprintf("instrumental score, calm and cinematic, soft piano and strings under dialogue, mood of %s, %s", strings.TrimRight(t.Arc, "."), strings.TrimSpace(t.Look.Palette)), true
}

// ScoreSeconds is how long the score is: the film's planned length and a little more, so that the fade at the end is not cut.
func ScoreSeconds(shots []Shot) float64 {
	t := 0.0
	for _, s := range shots {
		t += s.Seconds
	}
	return math.Ceil(t) + 2
}
