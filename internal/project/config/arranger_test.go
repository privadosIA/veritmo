package config

import (
	"os"
	"path/filepath"
	"testing"
)

// sftCfg is a music project with the SFT model installed, which add and complete need (the turbo model does not take them).
func sftCfg(t *testing.T, tracks ...Track) *Config {
	t.Helper()
	c := musicCfg(tracks...)
	c.Defaults.Music.SynthModel = "acestep-v15-sft-Q8_0.gguf"
	if err := os.WriteFile(filepath.Join(c.Defaults.Music.ModelsDir, "acestep-v15-sft-Q8_0.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestParseSource(t *testing.T) {
	for in, want := range map[string]SourceRef{
		"base.mp3":       {Kind: SourceFile, Name: "base.mp3"},
		"song:intro":     {Kind: SourceSong, Name: "intro"},
		"song:intro/2":   {Kind: SourceSong, Name: "intro", Variant: 2},
		"mix:master":     {Kind: SourceMix, Name: "master"},
		"song:a.b-c_1/3": {Kind: SourceSong, Name: "a.b-c_1", Variant: 3},
	} {
		got, err := ParseSource(in)
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v (want %+v)", in, got, err, want)
		}
	}
	for _, in := range []string{"song:", "song:/2", "song:a/0", "song:a/x", "mix:"} {
		if _, err := ParseSource(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestArranger_ValidTracks(t *testing.T) {
	dir := taskProject(t)
	song := Track{ID: "song", Prompt: "folk ballad"}
	for name, tr := range map[string]Track{
		"add from a file":      {ID: "drums", Prompt: "p", Task: TaskAdd, Source: "base.mp3", Part: "drums"},
		"add from a song":      {ID: "drums", Prompt: "p", Task: TaskAdd, Source: "song:song", Part: "drums"},
		"add from a variant":   {ID: "drums", Prompt: "p", Task: TaskAdd, Source: "song:song/1", Part: "bass"},
		"complete a sketch":    {ID: "band", Prompt: "p", Task: TaskComplete, Source: "base.mp3", Parts: []string{"drums", "bass"}},
		"complete from a song": {ID: "band", Prompt: "p", Task: TaskComplete, Source: "song:song", Parts: []string{"guitar"}},
		"cover of a song":      {ID: "cov", Prompt: "p", Task: TaskCover, Source: "song:song"},
	} {
		c := sftCfg(t, song, tr)
		if err := c.ValidateInDir(linked(dir)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A mix of the project is a source too.
	c := sftCfg(t, song, Track{ID: "drums", Prompt: "p", Task: TaskAdd, Source: "mix:master", Part: "drums"})
	c.Mixes = []Mix{{ID: "master", Clips: []Clip{{Track: "song"}}}}
	if err := c.ValidateInDir(linked(dir)); err != nil {
		t.Errorf("mix source: %v", err)
	}
}

func TestArranger_Rejections(t *testing.T) {
	dir := taskProject(t)
	song := Track{ID: "song", Prompt: "folk ballad"}
	cases := map[string]struct {
		tracks []Track
		want   string
	}{
		"add without part":    {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "base.mp3"}}, "add needs a part"},
		"add bad part":        {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "base.mp3", Part: "kazoo"}}, `part "kazoo" is invalid`},
		"add with parts":      {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "base.mp3", Part: "drums", Parts: []string{"bass"}}}, "parts belongs to complete"},
		"complete no parts":   {[]Track{{ID: "a", Prompt: "p", Task: TaskComplete, Source: "base.mp3"}}, "complete needs parts"},
		"complete bad part":   {[]Track{{ID: "a", Prompt: "p", Task: TaskComplete, Source: "base.mp3", Parts: []string{"drums", "kazoo"}}}, `part "kazoo" is invalid`},
		"complete with part":  {[]Track{{ID: "a", Prompt: "p", Task: TaskComplete, Source: "base.mp3", Parts: []string{"drums"}, Part: "bass"}}, "part belongs to add"},
		"part on cover":       {[]Track{{ID: "a", Prompt: "p", Task: TaskCover, Source: "base.mp3", Part: "drums"}}, "part belongs to add"},
		"parts on extract":    {[]Track{{ID: "a", Prompt: "p", Task: TaskExtract, Source: "base.mp3", Stem: "vocals", Parts: []string{"drums"}}}, "parts belongs to complete"},
		"part without task":   {[]Track{{ID: "a", Prompt: "p", Part: "drums"}}, "part needs a task"},
		"song missing":        {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "song:nope", Part: "drums"}}, `the project has no track "nope"`},
		"song variant range":  {[]Track{song, {ID: "a", Prompt: "p", Task: TaskAdd, Source: "song:song/2", Part: "drums"}}, "has 1 variants"},
		"song itself":         {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "song:a", Part: "drums"}}, "is the track itself"},
		"song cycle":          {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "song:b", Part: "drums"}, {ID: "b", Prompt: "p", Task: TaskAdd, Source: "song:a", Part: "bass"}}, "could never be made"},
		"mix missing":         {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "mix:nope", Part: "drums"}}, `the project has no mix "nope"`},
		"malformed song":      {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "song:x/zero", Part: "drums"}}, "must be a number from 1"},
		"add on turbo":        {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "base.mp3", Part: "drums"}}, "add does not work with the turbo model"},
		"complete on turbo":   {[]Track{{ID: "a", Prompt: "p", Task: TaskComplete, Source: "base.mp3", Parts: []string{"drums"}}}, "complete does not work with the turbo model"},
		"duration with add":   {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "base.mp3", Part: "drums", DurationSeconds: f(30)}}, "source decides the length"},
		"missing source file": {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Source: "nope.mp3", Part: "drums"}}, `source "nope.mp3" not found`},
		"no source for add":   {[]Track{{ID: "a", Prompt: "p", Task: TaskAdd, Part: "drums"}}, "needs a source"},
	}
	for name, tc := range cases {
		c := musicCfg(tc.tracks...)
		if name != "add on turbo" && name != "complete on turbo" {
			c = sftCfg(t, tc.tracks...)
		}
		err := c.ValidateInDir(linked(dir))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		wantErr(t, err, tc.want)
	}
}

// A mix that plays the very track that reads it is a cycle too.
func TestArranger_MixCycle(t *testing.T) {
	dir := taskProject(t)
	c := sftCfg(t, Track{ID: "song", Prompt: "p"}, Track{ID: "drums", Prompt: "p", Task: TaskAdd, Source: "mix:master", Part: "drums"})
	c.Mixes = []Mix{{ID: "master", Clips: []Clip{{Track: "song"}, {Track: "drums"}}}}
	wantErr(t, c.ValidateInDir(linked(dir)), "could never be made")
}

func TestArranger_EngineFields(t *testing.T) {
	for _, tc := range []struct {
		tr          Track
		task, track string
	}{
		{Track{Task: TaskAdd, Part: "drums"}, "lego", "drums"},
		{Track{Task: TaskComplete, Parts: []string{"drums", "bass"}}, "complete", "drums | bass"},
		{Track{Task: TaskExtract, Stem: "vocals"}, "extract", "vocals"},
		{Track{Task: TaskCover}, "cover", ""},
	} {
		if got := tc.tr.EngineTask(); got != tc.task {
			t.Errorf("%s: task %q", tc.tr.Task, got)
		}
		if got := tc.tr.EngineTrack(); got != tc.track {
			t.Errorf("%s: track %q", tc.tr.Task, got)
		}
	}
}

func TestArranger_YAMLRoundTrip(t *testing.T) {
	c, err := LoadBytes([]byte("project: p\noutput: {mode: music}\ntracks:\n  - {id: a, prompt: x, task: add, source: 'song:b/2', part: drums}\n  - {id: c, prompt: x, task: complete, source: base.mp3, parts: [drums, bass]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a := c.Tracks[0]; a.Task != TaskAdd || a.Source != "song:b/2" || a.Part != "drums" {
		t.Fatalf("%+v", a)
	}
	if b := c.Tracks[1]; b.Task != TaskComplete || len(b.Parts) != 2 || b.Parts[1] != "bass" {
		t.Fatalf("%+v", b)
	}
}

func TestBest_ValidationAndWhatFollowsIt(t *testing.T) {
	dir := taskProject(t)
	three := 3
	best2, best4 := 2, 4
	for name, tc := range map[string]struct {
		tr   Track
		want string
	}{
		"out of range": {Track{ID: "a", Prompt: "p", Variants: &three, Best: &best4}, "best 4 is not a variant"},
		"no variants":  {Track{ID: "a", Prompt: "p", Best: &best2}, "best 2 is not a variant"},
		"keep no best": {Track{ID: "a", Prompt: "p", Variants: &three, Keep: true}, "keep needs best"},
	} {
		err := musicCfg(tc.tr).ValidateInDir(linked(dir))
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		wantErr(t, err, tc.want)
	}
	ok := musicCfg(Track{ID: "a", Prompt: "p", Variants: &three, Best: &best2, Keep: true})
	if err := ok.ValidateInDir(linked(dir)); err != nil {
		t.Fatal(err)
	}
	tr := ok.Tracks[0]
	if tr.BestVariant() != 2 || tr.Wants(0) || !tr.Wants(1) || tr.Wants(2) {
		t.Fatalf("a track that keeps its second take wants only it: best %d, wants %v %v %v", tr.BestVariant(), tr.Wants(0), tr.Wants(1), tr.Wants(2))
	}
	loose := Track{ID: "b", Variants: &three}
	if loose.BestVariant() != 1 || !loose.Wants(0) || !loose.Wants(2) {
		t.Fatalf("with nothing marked the first is the best and all are wanted")
	}
	cfg := &Config{Tracks: []Track{{ID: "a", Variants: &three, Best: &best2}, {ID: "b"}}}
	explicit := 3
	for name, tc := range map[string]struct {
		clip Clip
		want int
	}{
		"follows best":   {Clip{Track: "a"}, 2},
		"names its own":  {Clip{Track: "a", Variant: &explicit}, 3},
		"no best marked": {Clip{Track: "b"}, 1},
		"unknown track":  {Clip{Track: "z"}, 1},
	} {
		if got := cfg.ClipVariant(tc.clip); got != tc.want {
			t.Errorf("%s: variant %d, want %d", name, got, tc.want)
		}
	}
}
