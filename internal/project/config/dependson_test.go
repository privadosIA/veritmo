package config

import (
	"strings"
	"testing"
)

func dependsCfg() *Config {
	one, two := 1.0, 1.6
	return &Config{
		Defaults: Defaults{Animate: &Animate{Engine: EngineLTX, Frames: 49}},
		Scenes: []Scene{
			{ID: "p001a", Prompt: "x", Animate: true, SilenceSeconds: &two, ClipSpeed: &one},
			{ID: "p001b", Prompt: "x", Animate: true, SilenceSeconds: &two, ClipSpeed: &one, DependsOn: "p001a"},
		},
	}
}

// The frame a scene goes on from is the one right after the last the first shows: 1.6 s at 24 fps are 38 frames (0..37), so frame 38.
func TestContinuationFrameIsTheOneAfterTheLastShown(t *testing.T) {
	c := dependsCfg()
	if got := c.ContinuationFrame(c.Scenes[0]); got != 38 {
		t.Errorf("1.6 s of a 49-frame LTX clip: frame %d, want 38", got)
	}
	// a clip that shows all of its frames goes on from its last one
	two := 2.04
	c.Scenes[0].SilenceSeconds = &two
	if got := c.ContinuationFrame(c.Scenes[0]); got != 48 {
		t.Errorf("a clip shown whole: frame %d, want the last (48)", got)
	}
	// a narrated scene's length is not known before it runs: the last frame
	c.Scenes[0].SilenceSeconds = nil
	if got := c.ContinuationFrame(c.Scenes[0]); got != 48 {
		t.Errorf("a narrated scene: frame %d, want the last (48)", got)
	}
	// the clip speed counts: at half speed 1.6 s show 19 frames of the clip
	half, secs := 0.5, 1.6
	c.Scenes[0].SilenceSeconds, c.Scenes[0].ClipSpeed = &secs, &half
	if got := c.ContinuationFrame(c.Scenes[0]); got != 19 {
		t.Errorf("half speed: frame %d, want 19", got)
	}
}

func TestDependsOnIsChecked(t *testing.T) {
	if errs := dependsCfg().validateDependsOn(dependsCfg().Scenes[1]); len(errs) != 0 {
		t.Fatalf("a scene that goes on from the one before is valid: %v", errs)
	}
	for name, tc := range map[string]struct {
		edit func(c *Config)
		want string
	}{
		"unknown":         {func(c *Config) { c.Scenes[1].DependsOn = "nope" }, "is not a scene"},
		"itself or later": {func(c *Config) { c.Scenes[0].DependsOn = "p001b" }, "before this one"},
		"not animated":    {func(c *Config) { c.Scenes[0].Animate = false }, "must be an animated scene"},
		"a clip":          {func(c *Config) { c.Scenes[0].Clip = "a.mp4" }, "must be an animated scene"},
		"own image":       {func(c *Config) { c.Scenes[1].Image = "a.png" }, "cannot have image"},
		"end image":       {func(c *Config) { c.Scenes[1].EndImage = "a.png" }, "end_image"},
		"not animating":   {func(c *Config) { c.Scenes[1].Animate = false }, "only works in an animated scene"},
	} {
		c := dependsCfg()
		tc.edit(c)
		s := c.Scenes[1]
		if name == "itself or later" {
			s = c.Scenes[0]
		}
		var msgs []string
		for _, e := range c.validateDependsOn(s) {
			msgs = append(msgs, e.Error())
		}
		if !strings.Contains(strings.Join(msgs, "\n"), tc.want) {
			t.Errorf("%s: errors %q, want one with %q", name, msgs, tc.want)
		}
	}
}
