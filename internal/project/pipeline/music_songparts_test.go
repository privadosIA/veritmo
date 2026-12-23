package pipeline

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/project/config"
)

// partsProject is a song and one part of it (an extract of the song): the part reads a song that this very run makes.
func partsProject() *config.Config {
	seed := 5
	return musicConfig(
		config.Track{ID: "song", Prompt: "folk ballad", Seed: &seed, SongParts: []string{"drums"}},
		config.Track{ID: "song-drums", Prompt: "drums of song", Seed: &seed, Task: config.TaskExtract, Source: "song:song", Stem: "drums", PartOf: "song"},
	)
}

// at is the index of the first event of the track with the type and phase, -1 when none.
func at(evs []events.Event, scene string, typ events.Type, phase string) int {
	for i, ev := range evs {
		if ev.SceneID == scene && ev.Type == typ && ev.Phase == phase {
			return i
		}
	}
	return -1
}

func TestSongParts_APartWaitsForItsSongInTheSameRun(t *testing.T) {
	for name, opts := range map[string]Options{"one card": {}, "two cards": {GPU: "0,1", FreeVRAMMB: func(string) (int, error) { return 20000, nil }}} {
		t.Run(name, func(t *testing.T) {
			env := newMusicEnv(t)
			cfg := partsProject()
			_, evs, err := env.run(t, cfg, opts)
			if err != nil {
				t.Fatal(err)
			}
			songDone := at(evs, "song", events.TypePhaseEnd, "export")
			partStart := at(evs, "song-drums", events.TypePhaseStart, "synth")
			if songDone < 0 || partStart < 0 || partStart < songDone {
				t.Fatalf("the part started (event %d) before its song was exported (event %d)", partStart, songDone)
			}
			if at(evs, "song-drums", events.TypePhaseEnd, "export") < 0 {
				t.Fatalf("the part was not exported: %v", phases(evs, "song-drums"))
			}
			ms := readMusicManifest(t, env.dir).Tracks
			if len(ms) != 2 || ms[1].Task != "extract" || ms[1].Source != "song:song" || ms[1].SourceSHA == "" {
				t.Fatalf("entries: %+v", ms)
			}
		})
	}
}

func TestSongParts_AFailedSongFailsItsPartsSayingSo(t *testing.T) {
	for name, opts := range map[string]Options{"one card": {}, "two cards": {GPU: "0,1", FreeVRAMMB: func(string) (int, error) { return 20000, nil }}} {
		t.Run(name, func(t *testing.T) {
			env := newMusicEnv(t)
			*env.failSynth = "folk ballad"
			cfg := partsProject()
			_, evs, err := env.run(t, cfg, opts)
			if err == nil {
				t.Fatal("the run of a song that failed succeeded")
			}
			var said bool
			for _, ev := range evs {
				if ev.SceneID == "song-drums" && ev.Type == events.TypeError && strings.Contains(ev.Message, `the song "song" did not finish`) {
					said = true
				}
			}
			if !said {
				t.Fatalf("the part did not say its song did not finish: %v", evs)
			}
			// no part read a song that is not there: the engine never got a request with the part's source
			for _, c := range env.fr.Calls() {
				if c.Name == "ace-synth" && argAfter(c.Args, "--src-audio") != "" {
					t.Fatalf("a part was asked of the engine though the song failed: %v", c.Args)
				}
			}
		})
	}
}

// A change of a part (design D6): an add on the song makes the whole song with the part in it, kept as an intermediate output, and an extract of the part
// on that output is the take. Both are in one run, in order, and a second run with the same seeds makes nothing again.
func TestSongParts_AChangeIsAnAddThenAnExtractAndIsCached(t *testing.T) {
	env := newMusicEnv(t)
	seed := 7
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "song-drums-2-raw", Prompt: "a slow brush kit", Seed: &seed, Task: config.TaskAdd, Source: "song:song", Part: "drums", PartOf: "song", PartRaw: true},
		config.Track{ID: "song-drums-2", Prompt: "drums of song", Seed: &seed, Task: config.TaskExtract, Source: "song:song-drums-2-raw", Stem: "drums", PartOf: "song"},
	)
	installSong(t, env, cfg, "song", "the song")
	_, evs, err := env.run(t, cfg, Options{Only: "song-drums-2-raw,song-drums-2"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth,ace-synth" {
		t.Fatalf("engine calls = %s: an add and an extract, nothing composed", got)
	}
	var tasks []string
	for _, c := range env.fr.Calls() {
		if c.Name == "ace-synth" {
			tasks = append(tasks, argAfter(c.Args, "--src-audio"))
		}
	}
	if len(tasks) != 2 || !strings.Contains(tasks[1], "cache") {
		t.Fatalf("the extract must read the add's output from the cache: %v", tasks)
	}
	if a, b := at(evs, "song-drums-2-raw", events.TypePhaseEnd, "export"), at(evs, "song-drums-2", events.TypePhaseStart, "synth"); a < 0 || b < a {
		t.Fatalf("the extract started (%d) before the add was exported (%d)", b, a)
	}
	var raw, take = -1, -1
	ms := readMusicManifest(t, env.dir).Tracks
	for i, e := range ms {
		switch e.TrackID {
		case "song-drums-2-raw":
			raw = i
		case "song-drums-2":
			take = i
		}
	}
	if raw < 0 || take < 0 || !ms[raw].PartRaw || ms[raw].PartOf != "song" || ms[raw].Task != "add" || ms[raw].Source != "song:song" {
		t.Fatalf("the intermediate output is not recorded as such: %+v", ms)
	}
	if ms[take].PartRaw || ms[take].PartOf != "song" || ms[take].Stem != "drums" || ms[take].Source != "song:song-drums-2-raw" || ms[take].SourceSHA == "" {
		t.Fatalf("the take does not record how it was made: %+v", ms[take])
	}

	env.fr.Reset()
	if _, _, err := env.run(t, cfg, Options{Only: "song-drums-2-raw,song-drums-2"}); err != nil {
		t.Fatal(err)
	}
	if n := len(engineCalls(env.fr)); n != 0 {
		t.Fatalf("a second run with the same seeds made %d engine calls, want none", n)
	}
}

// Several new parts at once: one complete, then an extract per part from its output.
func TestSongParts_ACompleteIsFollowedByAnExtractPerPart(t *testing.T) {
	env := newMusicEnv(t)
	seed := 7
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "song-strings-2-raw", Prompt: "slow strings and brass", Seed: &seed, Task: config.TaskComplete, Source: "song:song", Parts: []string{"strings", "brass"}, PartOf: "song", PartRaw: true},
		config.Track{ID: "song-strings", Prompt: "strings of song", Seed: &seed, Task: config.TaskExtract, Source: "song:song-strings-2-raw", Stem: "strings", PartOf: "song"},
		config.Track{ID: "song-brass", Prompt: "brass of song", Seed: &seed, Task: config.TaskExtract, Source: "song:song-strings-2-raw", Stem: "brass", PartOf: "song"},
	)
	installSong(t, env, cfg, "song", "the song")
	if _, _, err := env.run(t, cfg, Options{Only: "song-strings-2-raw,song-strings,song-brass"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth,ace-synth,ace-synth" {
		t.Fatalf("engine calls = %s", got)
	}
	n := 0
	for _, e := range readMusicManifest(t, env.dir).Tracks {
		if e.PartOf == "song" && !e.PartRaw {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("%d takes, want one per part", n)
	}
}

// A run may name several tracks and mixes (a song, its parts and their mix), and each has to exist.
func TestSongParts_OnlyNamesSeveralTracksAndMixes(t *testing.T) {
	cfg := partsProject()
	cfg.Mixes = []config.Mix{{ID: "song-parts", PartsOf: "song", Clips: []config.Clip{{Track: "song-drums"}}}}
	if err := CheckOnlyScene(cfg, "song,song-drums,song-parts"); err != nil {
		t.Errorf("a list of known ids: %v", err)
	}
	if err := CheckOnlyScene(cfg, "song,nobody"); err == nil || !strings.Contains(err.Error(), `"nobody"`) {
		t.Errorf("an unknown id in the list: %v", err)
	}
	if NeedsNoGenerator(cfg, "song,song-drums") {
		t.Error("songs to make are not own songs")
	}
	bins := RequiredBinariesFor(cfg, "song-drums,song-parts")
	if !strings.Contains(strings.Join(bins, ","), "ffmpeg") {
		t.Errorf("a list that names a mix needs ffmpeg: %v", bins)
	}
}

// twoParts is a song that exists and two parts of it, with their mix: what a split of two parts runs.
func twoParts(t *testing.T, env *musicEnv) *config.Config {
	t.Helper()
	seed := 3
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "song-drums", Prompt: "drums of song", Seed: &seed, Task: config.TaskExtract, Source: "song:song", Stem: "drums", PartOf: "song"},
		config.Track{ID: "song-bass", Prompt: "bass of song", Seed: &seed, Task: config.TaskExtract, Source: "song:song", Stem: "bass", PartOf: "song"},
	)
	cfg.Mixes = []config.Mix{{ID: "song-parts", PartsOf: "song", Clips: []config.Clip{{Track: "song-drums"}, {Track: "song-bass"}}}}
	installSong(t, env, cfg, "song", "the song")
	return cfg
}

// A split is one run: the parts and their mix are made by it, with the phases of every part in its events, and no second request renders the mix.
func TestSongParts_ARunMakesThePartsAndTheirMix(t *testing.T) {
	env := newMusicEnv(t)
	cfg := twoParts(t, env)
	_, evs, err := env.run(t, cfg, Options{Only: "song-drums,song-bass,song-parts"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth,ace-synth" {
		t.Fatalf("engine calls = %s", got)
	}
	for _, id := range []string{"song-drums", "song-bass"} {
		if at(evs, id, events.TypePhaseEnd, "export") < 0 {
			t.Errorf("%s has no export phase: %v", id, phases(evs, id))
		}
	}
	if at(evs, "song-parts", events.TypePhaseEnd, "mix") < 0 {
		t.Fatalf("the parts mix was not rendered by the run: %v", phases(evs, "song-parts"))
	}
	ms := readMusicManifest(t, env.dir)
	if len(ms.Mixes) != 1 || ms.Mixes[0].ID != "song-parts" || len(ms.Tracks) < 2 {
		t.Fatalf("manifest: %+v", ms)
	}
}

// The parts of a song made by another generator are ACE-Step's, with the model that extracts: the song keeps its generator, the part runs ace-synth.
func TestSongParts_APartOfAnotherGeneratorsSongIsMadeByACEStep(t *testing.T) {
	env := newMusicEnv(t)
	const sft = "acestep-v15-sft-Q8_0.gguf"
	if err := os.WriteFile(filepath.Join(env.dir, "models", "music", sft), []byte("stub"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := 45.0
	cfg := audioCppProject(t, env, config.GeneratorACEMusic, []string{"ace-music-v1-flash-q8_0.gguf"},
		config.Track{ID: "song", Prompt: "folk ballad", Lyrics: "[Verse]\nin the evening light", DurationSeconds: &d, SongParts: []string{"drums"}},
		config.Track{ID: "song-drums", Prompt: "drums of song", Task: config.TaskExtract, Source: "song:song", Stem: "drums", PartOf: "song"},
	)
	if err := cfg.ValidateInDir(env.dir); err != nil {
		t.Fatalf("a part of an ace-music song: %v", err)
	}
	if bins := RequiredBinariesFor(cfg, ""); !slices.Contains(bins, "ace-synth") || !slices.Contains(bins, "audiocpp_cli") {
		t.Errorf("programs: %v", bins)
	}
	if !NeedsNoGenerator(cfg, "song-drums,song-parts") || NeedsNoGenerator(cfg, "song,song-drums") {
		t.Error("only the parts need no generator")
	}
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth" || audioCppCalls(env) != 1 {
		t.Fatalf("one audio.cpp song and one ACE-Step part: %s, %d", got, audioCppCalls(env))
	}
	ms := readMusicManifest(t, env.dir).Tracks
	if len(ms) != 2 || ms[1].SynthModel != sft {
		t.Fatalf("the part records the SFT model: %+v", ms)
	}
}

// A run that fails after making a part lists it: the finished part is not lost with the failed one.
func TestSongParts_AFailedRunKeepsWhatItFinished(t *testing.T) {
	env := newMusicEnv(t)
	cfg := twoParts(t, env)
	*env.failSynth = "bass of song"
	if _, _, err := env.run(t, cfg, Options{Only: "song-drums,song-bass,song-parts"}); err == nil {
		t.Fatal("the run succeeded")
	}
	var ids []string
	for _, e := range readMusicManifest(t, env.dir).Tracks {
		ids = append(ids, e.TrackID)
	}
	if !slices.Contains(ids, "song-drums") || slices.Contains(ids, "song-bass") {
		t.Fatalf("manifest after the failure: %v", ids)
	}
}
