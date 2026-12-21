package config

import (
	"fmt"
	"math"
	"strings"

	"veritmo/internal/speech/effects"
	"veritmo/internal/speech/tts"
)

// OffscreenLine is a line said by a voice that is not on screen, mixed over the clip's own audio at a time inside the scene (openspec change
// import-timed-shot-prompt): the casting director's radio voice over the actress's speech, which the video model says. It is spoken by a Chatbox voice (never
// Piper), once, and may take an effect so that it sounds like a radio, a telephone or a megaphone.
type OffscreenLine struct {
	Text string `yaml:"text" json:"text"`
	// Voice is a Chatbox voice (`chatbox:<id>[@engine]`).
	Voice string `yaml:"voice" json:"voice"`
	// At is when the line starts, in seconds from the start of the scene; the line has to end before the scene does (the pipeline checks it, when it knows how long
	// the line is).
	At float64 `yaml:"at" json:"at"`
	// Effect is one of the presets of the effects package (radio, phone, megaphone); empty leaves the voice as it is.
	Effect string `yaml:"effect,omitempty" json:"effect,omitempty"`
}

// HasOffscreenLines says the scene has lines of an off-screen voice.
func (s Scene) HasOffscreenLines() bool { return len(s.OffscreenLines) > 0 }

// validateOffscreenLines says what is wrong with the off-screen lines of a scene: it has to be animated by a model that keeps its audio, every line needs text, a
// Chatbox voice, a time inside the scene and, when it has one, a known effect.
func (c *Config) validateOffscreenLines(s Scene, statPath func(string) string) []error {
	if len(s.OffscreenLines) == 0 {
		return nil
	}
	var errs []error
	add := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, a...)...))
	}
	if !s.Animate {
		add("offscreen_lines are mixed over the audio of the animation: the scene has to be animated (animate: true)")
	}
	if a := c.Defaults.Animate; a == nil || !a.ModelAudio {
		add("offscreen_lines are mixed over the model's own audio: defaults.animate.model_audio has to be true")
	}
	if len(s.OffscreenLines) > MaxSceneLines {
		add("offscreen_lines has %d entries: at most %d", len(s.OffscreenLines), MaxSceneLines)
	}
	prev := -1.0
	for i, l := range s.OffscreenLines {
		where := fmt.Sprintf("offscreen_lines[%d]", i)
		if strings.TrimSpace(l.Text) == "" {
			add("%s has no text", where)
		}
		if n := len([]rune(l.Text)); n > MaxLineChars {
			add("%s has %d characters: at most %d", where, n, MaxLineChars)
		}
		switch {
		case l.Voice == "":
			add("%s has no voice: an off-screen line is spoken by a Chatbox voice", where)
		case !tts.IsChatbox(l.Voice):
			add("%s: the voice %q is not a Chatbox voice (chatbox:<id>): an off-screen line is never spoken by Piper", where, l.Voice)
		default:
			errs = append(errs, checkVoice(fmt.Sprintf("scene %q %s voice", s.ID, where), l.Voice, statPath)...)
		}
		switch {
		case l.At < 0 || math.IsNaN(l.At) || l.At > 3600:
			add("%s: at must be between 0 and 3600 seconds, got %v", where, l.At)
		case s.SilenceSeconds != nil && l.At >= *s.SilenceSeconds:
			add("%s: at %v is not inside the scene, which lasts %v s", where, l.At, *s.SilenceSeconds)
		case l.At < prev:
			add("%s: at %v is before the line before (%v): the lines are in order", where, l.At, prev)
		default:
			prev = l.At
		}
		if l.Effect != "" && !effects.Known(l.Effect) {
			add("%s: unknown effect %q: use %s", where, l.Effect, strings.Join(effects.Names(), ", "))
		}
	}
	return errs
}
