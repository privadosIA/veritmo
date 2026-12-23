package pipeline

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// sound is two seconds of a tone at guardRate whose loudness goes up and down `beats` times a second, as the bytes ffmpeg would give.
func sound(beats, level float64) []byte {
	out := make([]byte, 0, 4*2*guardRate)
	for i := range 2 * guardRate {
		t := float64(i) / guardRate
		v := level * (0.5 + 0.5*math.Sin(2*math.Pi*beats*t)) * math.Sin(2*math.Pi*220*t)
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
	}
	return out
}

// fakeDemucs installs a demucs that writes the four stems, and answers the reading of samples with what read says for the file.
func fakeDemucs(t *testing.T, env *musicEnv, read func(file string) []byte) (separations *int) {
	t.Helper()
	dir := t.TempDir()
	for name, mode := range map[string]os.FileMode{"demucs": 0o755, "ggml-model-htdemucs-4s-f16.bin": 0o644} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), mode); err != nil {
			t.Fatal(err)
		}
	}
	oldDir, oldBin := demucsDir, demucsBinDir
	demucsDir, demucsBinDir = dir, dir
	t.Cleanup(func() { demucsDir, demucsBinDir = oldDir, oldBin })
	separations = new(int)
	*env.hook = func(inv runner.Invocation) *runner.ScriptedResult {
		switch {
		case strings.HasSuffix(inv.Name, "demucs"):
			*separations++
			for _, f := range []string{"target_0_drums.wav", "target_1_bass.wav", "target_2_other.wav", "target_3_vocals.wav"} {
				_ = os.WriteFile(filepath.Join(inv.Args[2], f), []byte(f), 0o644)
			}
			return &runner.ScriptedResult{}
		case inv.Name == "ffmpeg" && inv.Args[len(inv.Args)-1] == "-":
			return &runner.ScriptedResult{Stdout: read(inv.Args[slices.Index(inv.Args, "-i")+1])}
		}
		return nil
	}
	return separations
}

func splitSong(t *testing.T, env *musicEnv) *config.Config {
	t.Helper()
	var tracks = []config.Track{{ID: "song", Prompt: "folk"}}
	var clips []config.Clip
	for _, p := range config.SeparateStems {
		tracks = append(tracks, config.Track{ID: "song-" + p, Prompt: p + " of song", Task: config.TaskSeparate, Source: "song:song", Stem: p, PartOf: "song"})
		clips = append(clips, config.Clip{Track: "song-" + p})
	}
	cfg := musicConfig(tracks...)
	cfg.Mixes = []config.Mix{{ID: "song-parts", PartsOf: "song", Clips: clips}}
	installSong(t, env, cfg, "song", "the song")
	return cfg
}

const splitOnly = "song-vocals,song-drums,song-bass,song-other,song-parts"

// A split is one separation for all the parts, with no engine; running it again separates nothing.
func TestSongParts_SplitIsOneSeparation(t *testing.T) {
	env := newMusicEnv(t)
	cfg := splitSong(t, env)
	n := fakeDemucs(t, env, func(file string) []byte {
		if strings.Contains(file, "target_") {
			return sound(3, 0.1)
		}
		return sound(1, 0.5)
	})
	_, evs, err := env.run(t, cfg, Options{Only: splitOnly})
	if err != nil {
		t.Fatal(err)
	}
	if *n != 1 || len(engineCalls(env.fr)) != 0 {
		t.Fatalf("separations %d, engine calls %v", *n, engineCalls(env.fr))
	}
	var ids []string
	for _, e := range readMusicManifest(t, env.dir).Tracks {
		ids = append(ids, e.TrackID)
		if e.SourceSHA == "" || e.Task != config.TaskSeparate {
			t.Errorf("entry: %+v", e)
		}
	}
	if !slices.Equal(ids, []string{"song-vocals", "song-drums", "song-bass", "song-other"}) || at(evs, "song-parts", events.TypePhaseEnd, "mix") < 0 {
		t.Fatalf("made %v", ids)
	}
	if _, _, err := env.run(t, cfg, Options{Only: splitOnly}); err != nil || *n != 1 {
		t.Fatalf("a second run: %d separations, %v", *n, err)
	}
}

// A part that is the whole song while the others still sound was not separated: it fails and says so.
func TestSongParts_APartThatIsTheSongFails(t *testing.T) {
	env := newMusicEnv(t)
	cfg := splitSong(t, env)
	fakeDemucs(t, env, func(file string) []byte {
		if strings.Contains(file, "target_") && !strings.Contains(file, "vocals") {
			return sound(3, 0.3)
		}
		return sound(1, 0.5) // the song, and the voice with it
	})
	if _, _, err := env.run(t, cfg, Options{Only: splitOnly}); err == nil || !strings.Contains(err.Error(), "whole song") {
		t.Fatalf("err = %v", err)
	}
}

// A take made by lego is refused when it is the song again, and kept with a warning when demucs hardly finds the instrument in it.
func TestSongParts_ANewTakeIsChecked(t *testing.T) {
	for name, c := range map[string]struct {
		take, drums float64 // the beats of the take, the level of the drums demucs finds in it
		fails       bool
		warns       bool
	}{
		"the song again": {take: 1, drums: 0.3, fails: true},
		"hardly a drum":  {take: 3, drums: 0.01, warns: true},
		"drums":          {take: 3, drums: 0.3},
	} {
		t.Run(name, func(t *testing.T) {
			env := newMusicEnv(t)
			seed := 3
			cfg := musicConfig(config.Track{ID: "song", Prompt: "folk"},
				config.Track{ID: "song-drums", Prompt: "a kit", Seed: &seed, Task: config.TaskAdd, Source: "song:song", Part: "drums", PartOf: "song"})
			installSong(t, env, cfg, "song", "the song")
			fakeDemucs(t, env, func(file string) []byte {
				switch {
				case strings.Contains(file, "target_0"):
					return sound(c.take, c.drums)
				case strings.Contains(file, "target_"):
					return sound(c.take, 0.2)
				case strings.Contains(file, "song-drums"):
					return sound(c.take, 0.5)
				}
				return sound(1, 0.5)
			})
			_, _, err := env.run(t, cfg, Options{Only: "song-drums"})
			if (err != nil) != c.fails {
				t.Fatalf("err = %v", err)
			}
			if c.fails {
				return
			}
			e := readMusicManifest(t, env.dir).Tracks
			if got := e[len(e)-1].Warning; (got != "") != c.warns {
				t.Errorf("warning = %q", got)
			}
		})
	}
}

// Guitar and keyboard are cut with the 6-source weights and leave the rest; the one the song has nothing of is not made, stays in the rest and does not break the
// mix. The voice, the drums and the bass are not made again.
func TestSongParts_ExtraPartsLeaveTheRest(t *testing.T) {
	env := newMusicEnv(t)
	cfg := splitSong(t, env)
	n := fakeDemucs(t, env, func(file string) []byte {
		switch {
		case strings.Contains(file, "target_5_piano"):
			return sound(3, 0.001)
		case strings.Contains(file, "target_"):
			return sound(3, 0.1)
		}
		return sound(1, 0.5)
	})
	if err := os.WriteFile(filepath.Join(demucsDir, "ggml-model-htdemucs-6s-f16.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	four := *env.hook
	*env.hook = func(inv runner.Invocation) *runner.ScriptedResult {
		if strings.HasSuffix(inv.Name, "demucs") && strings.Contains(inv.Args[0], "6s") {
			for _, f := range []string{"target_4_guitar.wav", "target_5_piano.wav"} {
				_ = os.WriteFile(filepath.Join(inv.Args[2], f), []byte(f), 0o644)
			}
			return &runner.ScriptedResult{}
		}
		return four(inv)
	}
	if _, _, err := env.run(t, cfg, Options{Only: splitOnly}); err != nil {
		t.Fatal(err)
	}
	rest := cfg.Tracks[len(cfg.Tracks)-1]
	before := SeparateHash("x", rest, "mp3", 192, cfg.TakenFromRest(rest))
	for _, p := range config.ExtraStems {
		cfg.Tracks = append(cfg.Tracks, config.Track{ID: "song-" + p, Prompt: p + " of song", Task: config.TaskSeparate, Source: "song:song", Stem: p, PartOf: "song"})
		cfg.Mixes[0].Clips = append(cfg.Mixes[0].Clips, config.Clip{Track: "song-" + p})
	}
	cfg.Tracks[0].SongParts = append(slices.Clone(config.SeparateStems), config.ExtraStems...)
	if got := cfg.TakenFromRest(rest); !slices.Equal(got, []string{"guitar", "keyboard"}) || SeparateHash("x", rest, "mp3", 192, got) == before {
		t.Fatalf("taken from the rest: %v", got)
	}
	_, evs, err := env.run(t, cfg, Options{Only: "song-vocals,song-drums,song-bass,song-guitar,song-keyboard,song-other,song-parts"})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, e := range readMusicManifest(t, env.dir).Tracks {
		ids = append(ids, e.TrackID)
	}
	if !slices.Contains(ids, "song-guitar") || slices.Contains(ids, "song-keyboard") || *n != 1 || !isFile(joinDir(env.dir, AbsentFile(cfg, "song-keyboard"))) {
		t.Fatalf("made %v, %d four-source separations", ids, *n)
	}
	if at(evs, "song-parts", events.TypePhaseEnd, "mix") < 0 {
		t.Fatal("the parts mix was not rendered")
	}
	subtracted := false
	for _, inv := range env.fr.Calls() {
		args := strings.Join(inv.Args, " ")
		if strings.Contains(args, "aeval=-1*val(0)") {
			subtracted = strings.Contains(args, "target_4_guitar") && !strings.Contains(args, "target_5_piano")
		}
	}
	if !subtracted {
		t.Fatal("the rest was not made again without the guitar alone")
	}
}

// One of the four that is practically empty is made all the same, so that they add up, and is marked; a song split before is marked when it is run again, with no
// new separation.
func TestSongParts_AnEmptyOneOfTheFourIsMadeAndMarked(t *testing.T) {
	env := newMusicEnv(t)
	cfg := splitSong(t, env)
	n := fakeDemucs(t, env, func(file string) []byte {
		switch {
		case strings.Contains(file, "bass"):
			return sound(3, 0.001)
		case strings.Contains(file, "target_"):
			return sound(3, 0.1)
		}
		return sound(1, 0.5)
	})
	if _, _, err := env.run(t, cfg, Options{Only: splitOnly}); err != nil {
		t.Fatal(err)
	}
	mark := joinDir(env.dir, AbsentFile(cfg, "song-bass"))
	if !isFile(mark) || isFile(joinDir(env.dir, AbsentFile(cfg, "song-drums"))) || len(readMusicManifest(t, env.dir).Tracks) != 4 {
		t.Fatalf("marked %v, made %d", isFile(mark), len(readMusicManifest(t, env.dir).Tracks))
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	if _, _, err := env.run(t, cfg, Options{Only: splitOnly}); err != nil || *n != 1 || !isFile(mark) {
		t.Fatalf("a second run: %d separations, marked %v, %v", *n, isFile(mark), err)
	}
}
