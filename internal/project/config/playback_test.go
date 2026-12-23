package config

import (
	"strings"
	"testing"
)

func TestPlaybackOfASceneIsChecked(t *testing.T) {
	for name, c := range map[string]struct {
		scene Scene
		want  string
	}{
		"a value that is not one": {Scene{ID: "s", Animate: true, Playback: "once"}, "not one of loop, forward"},
		"with no animation":       {Scene{ID: "s", Playback: "forward"}, "needs animate"},
		"nothing":                 {Scene{ID: "s"}, ""},
	} {
		cfg := &Config{Scenes: []Scene{c.scene}, SkipModelFiles: true, Defaults: Defaults{Animate: &Animate{Engine: EngineLTX}}}
		var all []string
		for _, err := range cfg.validateAnimateUse(func(p string) string { return p }) {
			all = append(all, err.Error())
		}
		got := strings.Join(all, "; ")
		if c.want == "" && strings.Contains(got, "playback") || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
