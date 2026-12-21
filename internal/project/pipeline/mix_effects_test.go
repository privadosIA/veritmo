package pipeline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

func fx(v float64) *float64 { return &v }

// effectsFixture is a mix of two clips whose files exist, and the hash it had BEFORE clips could carry effects (computed with that code), so that a mix
// with none is proved to keep its key.
func effectsFixture(t *testing.T) (dir string, m config.Mix, clips []resolvedClip) {
	t.Helper()
	dir = t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "out", "songs"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "sources"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "out", "songs", "base.mp3"), []byte("base-bytes"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sources", "voz.mp3"), []byte("voz-bytes"), 0o644)
	m = config.Mix{ID: "final", Clips: []config.Clip{{Track: "base"}, {File: "voz.mp3", Start: fx(2.5), Gain: fx(0.8)}}}
	clips = []resolvedClip{{clip: m.Clips[0], path: "out/songs/base.mp3", variant: 1}, {clip: m.Clips[1], path: "sources/voz.mp3"}}
	return dir, m, clips
}

const hashBeforeEffects = "2146bda22290f54d6a44ed8c33ba861df7c7f7bf23c2a0009c059fd273f29ff5"

func TestClipEffects_AMixWithNoneKeepsItsKey(t *testing.T) {
	dir, m, clips := effectsFixture(t)
	got, _, err := mixHash(dir, m, clips, "mp3")
	if err != nil {
		t.Fatal(err)
	}
	if got != hashBeforeEffects {
		t.Fatalf("hash = %s, want the one from before the effects existed: %s", got, hashBeforeEffects)
	}
	for _, mc := range exportClips(clips) {
		if mc.Effects != nil {
			t.Errorf("a clip with no effect must not describe any: %+v", mc.Effects)
		}
	}
}

func TestClipEffects_EachSettingIsPartOfTheKey(t *testing.T) {
	dir, m, clips := effectsFixture(t)
	hash := func(cl config.Clip) string {
		cs := append([]resolvedClip(nil), clips...)
		cs[1].clip = cl
		h, _, err := mixHash(dir, m, cs, "mp3")
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	voz := m.Clips[1]
	seen := map[string]string{hash(voz): "none"}
	withEffects := func(name string, edit func(*config.Clip)) {
		cl := voz
		edit(&cl)
		h := hash(cl)
		if prev, dup := seen[h]; dup {
			t.Errorf("%s has the same key as %s", name, prev)
		}
		seen[h] = name
	}
	withEffects("pan -0.4", func(c *config.Clip) { c.Pan = fx(-0.4) })
	withEffects("pan 0.4", func(c *config.Clip) { c.Pan = fx(0.4) })
	withEffects("highpass", func(c *config.Clip) { c.Highpass = fx(100) })
	withEffects("lowpass", func(c *config.Clip) { c.Lowpass = fx(9000) })
	withEffects("eq", func(c *config.Clip) { c.EQ = &config.ClipEQ{High: fx(3)} })
	withEffects("eq other", func(c *config.Clip) { c.EQ = &config.ClipEQ{High: fx(4)} })
	withEffects("compressor", func(c *config.Clip) { c.Compressor = &config.ClipCompressor{Ratio: fx(3)} })
	withEffects("compressor other", func(c *config.Clip) { c.Compressor = &config.ClipCompressor{Ratio: fx(4)} })
	withEffects("reverb", func(c *config.Clip) { c.Reverb = &config.ClipReverb{Amount: fx(0.3)} })
	withEffects("reverb size", func(c *config.Clip) { c.Reverb = &config.ClipReverb{Amount: fx(0.3), Size: fx(0.9)} })
	// the same settings written with their defaults spelt out are the same key: it is what is rendered that counts
	a, b := voz, voz
	a.Reverb = &config.ClipReverb{}
	b.Reverb = &config.ClipReverb{Amount: fx(0.3), Size: fx(0.5)}
	if hash(a) != hash(b) {
		t.Error("a default left out and the same default written must be the same key")
	}
}

// A mix whose reverb changes is rendered again, and one whose effects did not change is not.
func TestClipEffects_ChangingAnEffectRendersTheMixAgain(t *testing.T) {
	env := newMusicEnv(t)
	seed := 5
	cfg := musicConfig(config.Track{ID: "t", Prompt: "p", Lyrics: "[Verse]\nla", Seed: &seed})
	cfg.Mixes = []config.Mix{{ID: "m", Clips: []config.Clip{{Track: "t", Reverb: &config.ClipReverb{Amount: fx(0.3)}}}}}
	renders := func() int {
		n := 0
		for _, c := range env.fr.Calls() {
			if c.Name == "ffmpeg" && strings.HasSuffix(c.Args[len(c.Args)-1], "m.part.mp3") {
				n++
			}
		}
		return n
	}
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if renders() != 1 {
		t.Fatalf("first run: %d renders of the mix", renders())
	}
	call := func() string {
		for _, c := range env.fr.Calls() {
			if c.Name == "ffmpeg" && strings.HasSuffix(c.Args[len(c.Args)-1], "m.part.mp3") {
				return strings.Join(c.Args, " ")
			}
		}
		return ""
	}
	if g := call(); !strings.Contains(g, "afir=irnorm=2,volume=0.3") {
		t.Fatalf("the reverb is not in the graph ffmpeg got: %s", g)
	}
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if renders() != 1 {
		t.Fatalf("an unchanged mix was rendered again: %d", renders())
	}
	cfg.Mixes[0].Clips[0].Reverb.Amount = fx(0.6)
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if renders() != 2 {
		t.Fatalf("a changed reverb must render the mix again: %d renders", renders())
	}
}

// A mix with a solo clip is heard with that clip only; one with none keeps its key (hashBeforeEffects above is the proof for the fixture).
func TestMixSolo_LeavesOutTheOthersAndKeepsTheKeyWithoutIt(t *testing.T) {
	dir, m, _ := effectsFixture(t)
	cfg := &config.Config{Tracks: []config.Track{{ID: "base"}}}
	rel, _ := cfg.TrackFile("base", 1)
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rel), []byte("base-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	plainClips, err := resolveMixInputs(cfg, dir, m.WithSolo())
	if err != nil {
		t.Fatal(err)
	}
	plain, _, err := mixHash(dir, m, plainClips, "mp3")
	if err != nil {
		t.Fatal(err)
	}
	// (the fixture's own hash is checked above; here the path of the track is the project's, so the key is only compared with itself)
	if plain == "" {
		t.Fatal("no key")
	}
	m.Clips[1].Solo = true
	// the clip that is not heard is not even read: removing its file does not break the mix
	if err := os.Remove(filepath.Join(dir, rel)); err != nil {
		t.Fatal(err)
	}
	soloClips, err := resolveMixInputs(cfg, dir, m.WithSolo())
	if err != nil {
		t.Fatalf("a clip that is not heard needs no file: %v", err)
	}
	if !soloClips[0].clip.Mute || soloClips[1].clip.Mute {
		t.Errorf("who is heard: %+v", soloClips)
	}
	soloHash, _, err := mixHash(dir, m, soloClips, "mp3")
	if err != nil {
		t.Fatal(err)
	}
	if soloHash == plain {
		t.Error("a mix with a solo clip has the key of the one without")
	}
}
