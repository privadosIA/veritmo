package config

import (
	"strings"
	"testing"
)

func offscreenConfig(t *testing.T) *Config {
	t.Helper()
	c := ltxConfig(t)
	c.Defaults.Animate.ModelAudio = true
	c.Defaults.Animate.ModelAudioSpeech = true
	c.Scenes[0].OffscreenLines = []OffscreenLine{{Text: "Orgullo.", Voice: "chatbox:casting", At: 0, Effect: "radio"}, {Text: "Culpa.", Voice: "chatbox:casting", At: 3}}
	return c
}

func TestOffscreenLines_Valid(t *testing.T) {
	c := offscreenConfig(t)
	if err := c.Validate(); err != nil {
		t.Fatalf("a valid scene was refused: %v", err)
	}
	if !c.Scenes[0].HasOffscreenLines() || (Scene{}).HasOffscreenLines() {
		t.Error("HasOffscreenLines")
	}
}

func TestOffscreenLines_Errors(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*Config)
		want string
	}{
		"not animated":   {func(c *Config) { c.Scenes[0].Animate = false }, "has to be animated"},
		"no model audio": {func(c *Config) { c.Defaults.Animate.ModelAudio, c.Defaults.Animate.ModelAudioSpeech = false, false }, "model_audio has to be true"},
		"no text":        {func(c *Config) { c.Scenes[0].OffscreenLines[0].Text = " " }, "offscreen_lines[0] has no text"},
		"too long":       {func(c *Config) { c.Scenes[0].OffscreenLines[0].Text = strings.Repeat("a", MaxLineChars+1) }, "characters: at most"},
		"no voice":       {func(c *Config) { c.Scenes[0].OffscreenLines[0].Voice = "" }, "has no voice"},
		"piper voice":    {func(c *Config) { c.Scenes[0].OffscreenLines[0].Voice = "voices/es.onnx" }, "never spoken by Piper"},
		"bad chatbox":    {func(c *Config) { c.Scenes[0].OffscreenLines[0].Voice = "chatbox:" }, "offscreen_lines[0] voice"},
		"negative at":    {func(c *Config) { c.Scenes[0].OffscreenLines[0].At = -1 }, "at must be between"},
		"after the end": {func(c *Config) {
			d := 2.0
			c.Scenes[0].SilenceSeconds = &d
			c.Scenes[0].OffscreenLines[1].At = 3
		}, "is not inside the scene"},
		"out of order":   {func(c *Config) { c.Scenes[0].OffscreenLines[0].At, c.Scenes[0].OffscreenLines[1].At = 5, 1 }, "the lines are in order"},
		"unknown effect": {func(c *Config) { c.Scenes[0].OffscreenLines[0].Effect = "echo" }, `unknown effect "echo": use radio, phone, megaphone`},
	} {
		t.Run(name, func(t *testing.T) {
			c := offscreenConfig(t)
			tc.edit(c)
			err := c.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), `scene "s1"`) {
				t.Errorf("want an error naming the scene with %q, got %v", tc.want, err)
			}
		})
	}
}
