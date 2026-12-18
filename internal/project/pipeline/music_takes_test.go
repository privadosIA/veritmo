package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

// A track that keeps only its best take makes only that one, with its own number and file, and the others are not made again.
func TestTakes_AKeptTrackMakesOnlyItsBestTake(t *testing.T) {
	env := newMusicEnv(t)
	seed, three, best := 5, 3, 2
	cfg := musicConfig(config.Track{ID: "t", Prompt: "p", Lyrics: "[Verse]\nla", Seed: &seed, Variants: &three, Best: &best, Keep: true})
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth" {
		t.Fatalf("engine calls = %s: one take, one synthesis", got)
	}
	m := readMusicManifest(t, env.dir)
	if len(m.Tracks) != 1 || m.Tracks[0].Variant != 1 || filepath.Base(m.Tracks[0].File) != "t_v2.mp3" {
		t.Fatalf("manifest = %+v", m.Tracks)
	}
	for _, name := range []string{"t_v1.mp3", "t_v3.mp3"} {
		if _, err := os.Stat(filepath.Join(env.dir, "out", "songs", name)); err == nil {
			t.Errorf("%s was made", name)
		}
	}
	// and the same project again makes nothing
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if len(engineCalls(env.fr)) != 0 {
		t.Fatalf("an unchanged kept track must not be made again: %v", engineCalls(env.fr))
	}
}

// A clip with no variant plays the best take, and a mix is made again when the best take changes.
func TestTakes_AClipWithNoVariantFollowsTheBestTake(t *testing.T) {
	env := newMusicEnv(t)
	seed, three := 5, 3
	cfg := musicConfig(config.Track{ID: "t", Prompt: "p", Lyrics: "[Verse]\nla", Seed: &seed, Variants: &three})
	cfg.Mixes = []config.Mix{{ID: "m", Clips: []config.Clip{{Track: "t"}}}}
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	mixed := func() string {
		for _, c := range env.fr.Calls() {
			if c.Name == "ffmpeg" && strings.HasSuffix(c.Args[len(c.Args)-1], "m.part.mp3") {
				return strings.Join(c.Args, " ")
			}
		}
		return ""
	}
	if first := mixed(); !strings.Contains(first, "out/songs/t_v1.mp3") {
		t.Fatalf("with nothing marked the clip plays the first take: %s", first)
	}
	best := 3
	cfg.Tracks[0].Best = &best
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if again := mixed(); !strings.Contains(again, "out/songs/t_v3.mp3") {
		t.Fatalf("the clip must follow the best take to the third: %s", again)
	}
}
