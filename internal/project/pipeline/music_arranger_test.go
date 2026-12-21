package pipeline

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/music"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// installSong puts an exported song where the project keeps it, as a run of its track would have.
func installSong(t *testing.T, env *musicEnv, cfg *config.Config, track, content string) string {
	t.Helper()
	rel, ok := cfg.TrackFile(track, 1)
	if !ok {
		t.Fatalf("no track %s", track)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(env.dir, rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.dir, rel), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return rel
}

func TestArranger_AddAPartToAFileAsksTheEngineForALego(t *testing.T) {
	env := newMusicEnv(t)
	installSource(t, env, "base.mp3", "original")
	seed := 5
	cfg := musicConfig(config.Track{ID: "d", Prompt: "tight rock drums", Seed: &seed, Task: config.TaskAdd, Source: "base.mp3", Part: "drums"})
	_, evs, err := env.run(t, cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth" {
		t.Fatalf("engine calls = %s: an add never composes", got)
	}
	var synth runner.Invocation
	for _, c := range env.fr.Calls() {
		if c.Name == "ace-synth" {
			synth = c
		}
	}
	if argAfter(synth.Args, "--src-audio") != "sources/base.mp3" {
		t.Fatalf("args = %v", synth.Args)
	}
	for _, p := range phases(evs, "d") {
		if strings.HasSuffix(p, ":compose") {
			t.Fatalf("compose event for an add: %v", phases(evs, "d"))
		}
	}
	e := readMusicManifest(t, env.dir).Tracks[0]
	if e.Task != "add" || e.Part != "drums" || e.Source != "base.mp3" || e.SourceSHA == "" || e.Params["task_type"] != "lego" || e.Params["track"] != "drums" {
		t.Fatalf("%+v", e)
	}
}

func TestArranger_CompleteGivesTheEngineAllTheParts(t *testing.T) {
	env := newMusicEnv(t)
	installSource(t, env, "sketch.mp3", "voice and guitar")
	seed := 5
	cfg := musicConfig(config.Track{ID: "band", Prompt: "full band", Seed: &seed, Task: config.TaskComplete, Source: "sketch.mp3", Parts: []string{"drums", "bass"}})
	if _, _, err := env.run(t, cfg, Options{}); err != nil {
		t.Fatal(err)
	}
	e := readMusicManifest(t, env.dir).Tracks[0]
	if e.Task != "complete" || strings.Join(e.Parts, ",") != "drums,bass" || e.Params["task_type"] != "complete" || e.Params["track"] != "drums | bass" {
		t.Fatalf("%+v", e)
	}
}

func TestArranger_ASongOfTheProjectIsTheSourceAndRegeneratingItMakesTheTakeStale(t *testing.T) {
	env := newMusicEnv(t)
	seed := 5
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "drums", Prompt: "p", Seed: &seed, Task: config.TaskAdd, Source: "song:song", Part: "drums"},
	)
	rel := installSong(t, env, cfg, "song", "the first song")
	if _, _, err := env.run(t, cfg, Options{Only: "drums"}); err != nil {
		t.Fatal(err)
	}
	var synth runner.Invocation
	for _, c := range env.fr.Calls() {
		if c.Name == "ace-synth" {
			synth = c
		}
	}
	if argAfter(synth.Args, "--src-audio") != rel {
		t.Fatalf("args = %v, want the exported song %s", synth.Args, rel)
	}
	e := readMusicManifest(t, env.dir).Tracks[len(readMusicManifest(t, env.dir).Tracks)-1]
	if e.Source != "song:song" || e.SourceSHA == "" {
		t.Fatalf("%+v", e)
	}
	first := e.SourceSHA

	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{Only: "drums"}); err != nil {
		t.Fatal(err)
	}
	if len(engineCalls(env.fr)) != 0 {
		t.Fatal("an unchanged source must keep the take cached")
	}

	installSong(t, env, cfg, "song", "a regenerated song")
	if _, _, err := env.run(t, cfg, Options{Only: "drums"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth" {
		t.Fatalf("engine calls = %s: a changed source song must be made again", got)
	}
	ms := readMusicManifest(t, env.dir).Tracks
	if ms[len(ms)-1].SourceSHA == first {
		t.Fatal("the entry still records the old source")
	}
}

func TestArranger_ASongThatIsNotMadeYetFailsTheTrackNamingIt(t *testing.T) {
	env := newMusicEnv(t)
	seed := 5
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "drums", Prompt: "p", Seed: &seed, Task: config.TaskAdd, Source: "song:song", Part: "drums"},
	)
	_, _, err := env.run(t, cfg, Options{Only: "drums"})
	if err == nil || !strings.Contains(err.Error(), `source song "song"`) {
		t.Fatalf("error = %v", err)
	}
	if len(engineCalls(env.fr)) != 0 {
		t.Fatal("no engine may start for a source that is not there")
	}
}

func TestArranger_AMixIsRenderedFirstAndUsedAgainWhileItDoesNotChange(t *testing.T) {
	env := newMusicEnv(t)
	installSource(t, env, "a.mp3", "one")
	installSource(t, env, "b.mp3", "two")
	seed := 5
	cfg := musicConfig(config.Track{ID: "x", Prompt: "p", Seed: &seed, Task: config.TaskAdd, Source: "mix:duo", Part: "bass"})
	cfg.Mixes = []config.Mix{{ID: "duo", Clips: []config.Clip{{File: "a.mp3"}, {File: "b.mp3"}}}}
	if _, _, err := env.run(t, cfg, Options{Only: "x"}); err != nil {
		t.Fatal(err)
	}
	renders := func() int {
		n := 0
		for _, c := range env.fr.Calls() {
			if c.Name == "ffmpeg" && strings.Contains(c.Args[len(c.Args)-1], "mix-source") {
				n++
			}
		}
		return n
	}
	if renders() != 1 {
		t.Fatalf("mix renders = %d", renders())
	}
	var synth runner.Invocation
	for _, c := range env.fr.Calls() {
		if c.Name == "ace-synth" {
			synth = c
		}
	}
	if src := argAfter(synth.Args, "--src-audio"); !strings.HasSuffix(src, "mix-source/duo.wav") {
		t.Fatalf("source = %q", src)
	}
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{Only: "x"}); err != nil {
		t.Fatal(err)
	}
	if renders() != 0 || len(engineCalls(env.fr)) != 0 {
		t.Fatalf("an unchanged mix must not render again nor make the take again: %d renders, %v", renders(), engineCalls(env.fr))
	}
	installSource(t, env, "b.mp3", "two, changed")
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{Only: "x"}); err != nil {
		t.Fatal(err)
	}
	if renders() != 1 {
		t.Fatalf("a mix whose clip changed must be rendered again: %d renders", renders())
	}
	// The fake ffmpeg writes the same bytes for the same graph, so what the engine makes again is shown by changing the mix itself.
	quiet := 0.5
	cfg.Mixes[0].Clips[0].Gain = &quiet
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{Only: "x"}); err != nil {
		t.Fatal(err)
	}
	if renders() != 1 || strings.Join(engineCalls(env.fr), ",") != "ace-synth" {
		t.Fatalf("a changed mix must be rendered and the take made again: %d renders, %v", renders(), engineCalls(env.fr))
	}
}

// chord is mono f32 audio at the rate audiomeasure reads: the notes (in Hz) sounding together for the given seconds.
func chord(seconds int, notes ...float64) []byte {
	n := seconds * 22050
	out := make([]byte, n*4)
	for i := 0; i < n; i++ {
		var v float64
		for _, f := range notes {
			v += math.Sin(2*math.Pi*f*float64(i)/22050) / float64(len(notes))
		}
		binary.LittleEndian.PutUint32(out[i*4:], math.Float32bits(float32(v)*0.5))
	}
	return out
}

func TestArranger_TheKeyOfAFileIsMeasuredButItsTempoIsNeverGuessed(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: chord(20, 220, 261.63, 329.63)} // A, C, E
	})
	tr := config.Track{ID: "d", Task: config.TaskAdd, Source: "base.mp3", Part: "drums"}
	cfg := musicConfig(tr)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sources"), 0o755)
	os.WriteFile(filepath.Join(dir, "sources", "base.mp3"), []byte("x"), 0o644)
	prep, err := PrepareTask(context.Background(), fr, cfg, dir, tr, true)
	if err != nil {
		t.Fatal(err)
	}
	if prep.Key != "A minor" || prep.BPM != 0 {
		t.Fatalf("key %q, bpm %d: an A minor chord is A minor, and a file has no known tempo", prep.Key, prep.BPM)
	}
	var req music.Request
	prep.Apply(&req, tr)
	if req.KeyScale != "A minor" || req.BPM != 0 {
		t.Fatalf("request = %+v", req)
	}
	// The track's own bpm and key win over everything.
	own := 90
	tr.BPM, tr.KeyScale = &own, "D major"
	req = music.Request{BPM: own, KeyScale: "D major"}
	prep.Apply(&req, tr)
	if req.BPM != 90 || req.KeyScale != "D major" {
		t.Fatalf("the track's own bpm and key must win: %+v", req)
	}
}

func TestArranger_ASongOfTheProjectGivesItsKnownTempoAndKey(t *testing.T) {
	env := newMusicEnv(t)
	seed := 5
	bpm := 100
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "tuned", Prompt: "folk", BPM: &bpm, KeyScale: "E minor"},
		config.Track{ID: "drums", Prompt: "p", Seed: &seed, Task: config.TaskAdd, Source: "song:song", Part: "drums"},
		config.Track{ID: "bass", Prompt: "p", Seed: &seed, Task: config.TaskAdd, Source: "song:tuned", Part: "bass"},
	)
	rel := installSong(t, env, cfg, "song", "the song")
	installSong(t, env, cfg, "tuned", "another song")
	sum, _ := cache.FileSHA256(filepath.Join(env.dir, rel))
	// What the last run of "song" recorded: the language model chose a tempo and a key then.
	manifest := export.MusicManifest{Mode: "music", Project: "songs", Tracks: []export.MusicEntry{{TrackID: "song", BPM: 125, KeyScale: "A minor", SynthSHA256: sum}}}
	b, _ := json.Marshal(manifest)
	os.MkdirAll(filepath.Join(env.dir, "out", "songs"), 0o755)
	os.WriteFile(filepath.Join(env.dir, "out", "songs", "manifest.json"), b, 0o644)

	prep, err := PrepareTask(context.Background(), env.fr, cfg, env.dir, cfg.Tracks[2], false)
	if err != nil || prep.BPM != 125 || prep.Key != "A minor" {
		t.Fatalf("from the manifest: %+v, %v", prep, err)
	}
	prep, err = PrepareTask(context.Background(), env.fr, cfg, env.dir, cfg.Tracks[3], false)
	if err != nil || prep.BPM != 100 || prep.Key != "E minor" {
		t.Fatalf("from the track: %+v, %v", prep, err)
	}

	// A song made again since says nothing of the new one: the record is of another file.
	installSong(t, env, cfg, "song", "the song, made again")
	prep, err = PrepareTask(context.Background(), runner.NewFakeRunner(), cfg, env.dir, cfg.Tracks[2], false)
	if err != nil || prep.BPM != 0 {
		t.Fatalf("a record of another file must not be used: %+v, %v", prep, err)
	}
}

func TestArranger_AMeasureThatFailsGivesNothingAndNeverFailsTheTrack(t *testing.T) {
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: []byte("not audio")}
	})
	tr := config.Track{ID: "d", Task: config.TaskComplete, Source: "base.mp3", Parts: []string{"drums"}}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sources"), 0o755)
	os.WriteFile(filepath.Join(dir, "sources", "base.mp3"), []byte("x"), 0o644)
	prep, err := PrepareTask(context.Background(), fr, musicConfig(tr), dir, tr, true)
	if err != nil || prep.BPM != 0 || prep.Key != "" || prep.Src == nil {
		t.Fatalf("%+v, %v", prep, err)
	}
}

// The exported song is tagged again at every run, so its bytes change every time: a track that read it would be stale at every run.
// It reads the song as the engine made it, in the cache.
func TestArranger_AReExportedSongDoesNotMakeTheTakeStaleButARemadeOneDoes(t *testing.T) {
	env := newMusicEnv(t)
	seed := 5
	cfg := musicConfig(
		config.Track{ID: "song", Prompt: "folk"},
		config.Track{ID: "drums", Prompt: "p", Seed: &seed, Task: config.TaskAdd, Source: "song:song", Part: "drums"},
	)
	installSong(t, env, cfg, "song", "exported, tagged at 10:00")
	cached := cachedSong(cfg, "song", 1)
	if err := os.MkdirAll(filepath.Dir(filepath.Join(env.dir, cached)), 0o755); err != nil {
		t.Fatal(err)
	}
	put := func(content string) {
		if err := os.WriteFile(filepath.Join(env.dir, cached), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("the song as the engine made it")
	if _, _, err := env.run(t, cfg, Options{Only: "drums"}); err != nil {
		t.Fatal(err)
	}
	var synth runner.Invocation
	for _, c := range env.fr.Calls() {
		if c.Name == "ace-synth" {
			synth = c
		}
	}
	if argAfter(synth.Args, "--src-audio") != cached {
		t.Fatalf("args = %v, want the cached song %s", synth.Args, cached)
	}

	installSong(t, env, cfg, "song", "exported, tagged at 10:05")
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{Only: "drums"}); err != nil {
		t.Fatal(err)
	}
	if len(engineCalls(env.fr)) != 0 {
		t.Fatal("a song exported again with other tags must not make the take stale")
	}

	put("a song made again")
	env.fr = newMusicEnv(t).fr
	if _, _, err := env.run(t, cfg, Options{Only: "drums"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(engineCalls(env.fr), ","); got != "ace-synth" {
		t.Fatalf("engine calls = %s: a song made again must make the take again", got)
	}
}
