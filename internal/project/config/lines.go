package config

import (
	"fmt"
	"math"
	"strings"
)

// MaxSceneLines is how many lines of dialogue a scene may have, and MaxLineChars how long one may be.
const (
	MaxSceneLines = 40
	MaxLineChars  = 220
)

// SceneLine is one line of dialogue of a scene (change add-story-to-film): who says it (a Piper voice, and the speaker of a voice that holds several), what, and
// optionally when. The lines of a scene are spoken one after another on the scene's audio, 0.4 s apart, and the audio ends 0.6 s after the last one; a line with
// `start` (seconds from the start of the scene) waits until then if the one before has finished. A scene with lines has no tts_text and is not silent.
type SceneLine struct {
	// Voice is the voice file of the line; empty is defaults.voice. Speaker is the speaker of a voice that holds several (empty: 0, or defaults.voice_speaker
	// when the voice is defaults.voice).
	Voice   string   `yaml:"voice,omitempty" json:"voice,omitempty"`
	Speaker *int     `yaml:"speaker,omitempty" json:"speaker,omitempty"`
	Text    string   `yaml:"text" json:"text"`
	Start   *float64 `yaml:"start,omitempty" json:"start,omitempty"`
	// Who names the character who says it (the cast member): it is only a label, for the subtitles and for lip sync to know whose face to move.
	Who string `yaml:"who,omitempty" json:"who,omitempty"`
}

// HasLines says the scene is spoken by its lines.
func (s Scene) HasLines() bool { return len(s.Lines) > 0 }

// LineVoice is the voice of a line of a scene.
func (c *Config) LineVoice(l SceneLine) string {
	if l.Voice != "" {
		return l.Voice
	}
	return c.Defaults.Voice
}

// LineSpeaker is the speaker of a line.
func (c *Config) LineSpeaker(l SceneLine) int {
	if l.Speaker != nil {
		return *l.Speaker
	}
	if l.Voice != "" {
		return 0
	}
	return c.Defaults.VoiceSpeaker
}

// validateSceneLines says what is wrong with the lines of a scene: the exclusion with a narration, the text, the voices and the order of the starts.
func (c *Config) validateSceneLines(s Scene, statPath func(string) string) []error {
	if len(s.Lines) == 0 {
		return nil
	}
	var errs []error
	add := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, a...)...))
	}
	if s.TTSText != "" {
		add("lines and a non-empty tts_text are mutually exclusive: a scene is spoken by its lines or by one narration")
	}
	if s.SilenceSeconds != nil {
		add("lines and silence_seconds are mutually exclusive: a scene with lines is not silent")
	}
	if len(s.Lines) > MaxSceneLines {
		add("lines has %d entries: at most %d", len(s.Lines), MaxSceneLines)
	}
	prev := -1.0
	for i, l := range s.Lines {
		where := fmt.Sprintf("lines[%d]", i)
		if strings.TrimSpace(l.Text) == "" {
			add("%s has no text", where)
		}
		if n := len([]rune(l.Text)); n > MaxLineChars {
			add("%s has %d characters: at most %d", where, n, MaxLineChars)
		}
		voice := c.LineVoice(l)
		if voice == "" {
			add("%s has no voice and defaults.voice is not set", where)
			continue
		}
		if l.Voice != "" {
			errs = append(errs, checkVoice(fmt.Sprintf("scene %q %s voice", s.ID, where), l.Voice, statPath)...)
		}
		if l.Speaker != nil {
			errs = append(errs, checkSpeaker(fmt.Sprintf("scene %q %s speaker", s.ID, where), voice, *l.Speaker, statPath)...)
		}
		if l.Start != nil {
			if *l.Start < 0 || math.IsNaN(*l.Start) || *l.Start > 3600 {
				add("%s: start must be between 0 and 3600 seconds, got %v", where, *l.Start)
			} else if *l.Start < prev {
				add("%s: start %v is before the start of the line before (%v): the lines are in order", where, *l.Start, prev)
			} else {
				prev = *l.Start
			}
		}
	}
	return errs
}

// The pauses of the dialogue of a scene: between two lines, and after the last one.
const (
	LineGapSeconds = 0.4
	LineEndSeconds = 0.6
)

// LayoutLines says where each line of a scene starts on the scene's audio and how long the audio is, given how long each line takes to say: a line starts
// LineGapSeconds after the one before ends, or at its own `start` when that is later, and the audio ends LineEndSeconds after the last line.
func LayoutLines(lines []SceneLine, durations []float64) (starts []float64, total float64) {
	starts = make([]float64, len(lines))
	at := 0.0
	for i, l := range lines {
		if i > 0 {
			at += LineGapSeconds
		}
		if l.Start != nil && *l.Start > at {
			at = *l.Start
		}
		starts[i] = at
		if i < len(durations) {
			at += durations[i]
		}
	}
	return starts, at + LineEndSeconds
}
