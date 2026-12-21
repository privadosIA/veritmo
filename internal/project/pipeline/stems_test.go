package pipeline

import (
	"archive/zip"
	"context"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

func needFFmpegStems(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
}

func makeTone(t *testing.T, path string, hz int, seconds float64) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if o, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency="+strconv.Itoa(hz)+":duration="+strconv.FormatFloat(seconds, 'f', -1, 64)+":sample_rate=44100,volume=4", "-ac", "2", path).CombinedOutput(); err != nil {
		t.Fatalf("tone: %v %s", err, o)
	}
}

// peakIn is the peak level (dBFS) of a window of a wav.
func peakIn(t *testing.T, path string, from, to float64) float64 {
	t.Helper()
	o, err := exec.Command("ffmpeg", "-hide_banner", "-nostats", "-ss", strconv.FormatFloat(from, 'f', -1, 64), "-t", strconv.FormatFloat(to-from, 'f', -1, 64), "-i", path, "-af", "volumedetect", "-f", "null", "-").CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(o), "\n") {
		if i := strings.Index(line, "max_volume:"); i >= 0 {
			v, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line[i+len("max_volume:"):]), "dB")), 64)
			return v
		}
	}
	t.Fatalf("volumedetect said nothing about %s: %s", path, o)
	return math.Inf(-1)
}

func wavSeconds(t *testing.T, path string) float64 {
	t.Helper()
	o, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := strconv.ParseFloat(strings.TrimSpace(string(o)), 64)
	return v
}

func unzipTo(t *testing.T, zipPath, dir string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		p := filepath.Join(dir, f.Name)
		_ = os.WriteFile(p, b, 0o644)
		out[f.Name] = p
	}
	return out
}

// A base at 0 s and a voice at 2 s are two WAVs of the mix's length, the voice silent until it comes in, and a muted clip has none.
func TestStems_TwoClipsAtDifferentStartsLineUpAndMutedOnesAreLeftOut(t *testing.T) {
	needFFmpegStems(t)
	base := t.TempDir()
	bpm := 71
	cfg := musicConfig(config.Track{ID: "base", Prompt: "p", BPM: &bpm, KeyScale: "C major"})
	cfg.Project = "arr"
	trackFile, _ := cfg.TrackFile("base", 1)
	makeTone(t, filepath.Join(base, trackFile), 220, 4)
	makeTone(t, filepath.Join(base, "sources", "voz.wav"), 880, 1.5)
	makeTone(t, filepath.Join(base, "sources", "ruido.wav"), 1760, 1)
	cfg.Mixes = []config.Mix{{ID: "final", Clips: []config.Clip{
		{Track: "base"},
		{File: "voz.wav", Start: fp(2), Gain: fp(0.5)},
		{File: "ruido.wav", Mute: true},
	}}}

	rel, err := ExportStems(context.Background(), runner.NewExecRunner(), cfg, base, "final")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, "cache/stems/final-") || !strings.HasSuffix(rel, ".zip") {
		t.Fatalf("zip at %s", rel)
	}
	files := unzipTo(t, filepath.Join(base, rel), t.TempDir())
	var names []string
	for n := range files {
		names = append(names, n)
	}
	if len(files) != 3 || files["01-base.wav"] == "" || files["02-voz.wav"] == "" || files["README.txt"] == "" {
		t.Fatalf("zip holds %v: want the two clips that sound and a README, not the muted one", names)
	}
	for _, n := range []string{"01-base.wav", "02-voz.wav"} {
		if d := wavSeconds(t, files[n]); math.Abs(d-4) > 0.05 {
			t.Errorf("%s lasts %.2f s, want the 4 s of the mix", n, d)
		}
	}
	if v := peakIn(t, files["02-voz.wav"], 0, 1.9); v > -80 {
		t.Errorf("the voice is not silent before it comes in: %.1f dB", v)
	}
	if v := peakIn(t, files["02-voz.wav"], 2.1, 3.4); v < -20 {
		t.Errorf("the voice is not there from its start: %.1f dB", v)
	}
	if v := peakIn(t, files["02-voz.wav"], 3.6, 3.95); v > -80 {
		t.Errorf("the voice does not end before the mix does: %.1f dB", v)
	}
	if v := peakIn(t, files["01-base.wav"], 0, 0.5); v < -20 {
		t.Errorf("the base is not at 0 s: %.1f dB", v)
	}
	readme, _ := os.ReadFile(files["README.txt"])
	for _, want := range []string{`"final"`, "4.00 s", "71 bpm, C major", "01-base.wav", "Muted clips left out", ": 3."} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("README lacks %q:\n%s", want, readme)
		}
	}
}

// Asking again for the same mix is the same file, at once; a change that alters the sound makes another zip and the old one goes.
func TestStems_AreKeptByTheKeyOfTheMix(t *testing.T) {
	needFFmpegStems(t)
	base := t.TempDir()
	makeTone(t, filepath.Join(base, "sources", "voz.wav"), 880, 1)
	cfg := musicConfig()
	cfg.Mixes = []config.Mix{{ID: "m", Clips: []config.Clip{{File: "voz.wav"}}}}
	r := runner.NewExecRunner()
	first, err := ExportStems(context.Background(), r, cfg, base, "m")
	if err != nil {
		t.Fatal(err)
	}
	st1, _ := os.Stat(filepath.Join(base, first))
	again, err := ExportStems(context.Background(), r, cfg, base, "m")
	st2, _ := os.Stat(filepath.Join(base, again))
	if err != nil || again != first || !st1.ModTime().Equal(st2.ModTime()) {
		t.Fatalf("an unchanged mix must give the file it had: %s, %s (%v)", first, again, err)
	}
	cfg.Mixes[0].Clips[0].Reverb = &config.ClipReverb{Amount: fp(0.5)}
	changed, err := ExportStems(context.Background(), r, cfg, base, "m")
	if err != nil || changed == first {
		t.Fatalf("a changed effect must make another zip: %s, %v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(base, first)); err == nil {
		t.Error("the zip the new one replaces must be removed")
	}
	if entries, _ := os.ReadDir(filepath.Join(base, StemsDir)); len(entries) != 1 {
		t.Errorf("the cache folder holds %d entries, want only the zip", len(entries))
	}
}

func TestStems_Refusals(t *testing.T) {
	base := t.TempDir()
	cfg := musicConfig(config.Track{ID: "base", Prompt: "p"})
	cfg.Mixes = []config.Mix{
		{ID: "needs", Clips: []config.Clip{{Track: "base"}}},
		{ID: "silent", Clips: []config.Clip{{File: "a.wav", Mute: true}}},
	}
	r := runner.NewExecRunner()
	if _, err := ExportStems(context.Background(), r, cfg, base, "nope"); err == nil || !strings.Contains(err.Error(), "no such mix") {
		t.Errorf("unknown mix: %v", err)
	}
	if _, err := ExportStems(context.Background(), r, cfg, base, "needs"); err == nil || !strings.Contains(err.Error(), "generate the track first") {
		t.Errorf("a track not made yet: %v", err)
	}
	needFFmpegStems(t)
	if _, err := ExportStems(context.Background(), r, cfg, base, "silent"); err == nil || !strings.Contains(err.Error(), "muted") {
		t.Errorf("every clip muted: %v", err)
	}
}

// Solo is a listening aid: the stems zip is the "download all", so a soloed clip changes neither what it holds nor its key.
func TestStems_IgnoreSolo(t *testing.T) {
	needFFmpegStems(t)
	base := t.TempDir()
	cfg := musicConfig(config.Track{ID: "base", Prompt: "p"})
	cfg.Project = "arr"
	trackFile, _ := cfg.TrackFile("base", 1)
	makeTone(t, filepath.Join(base, trackFile), 220, 2)
	makeTone(t, filepath.Join(base, "sources", "voz.wav"), 880, 2)
	cfg.Mixes = []config.Mix{{ID: "final", Clips: []config.Clip{{Track: "base"}, {File: "voz.wav"}}}}
	plain, err := ExportStems(context.Background(), runner.NewExecRunner(), cfg, base, "final")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Mixes[0].Clips[1].Solo = true
	soloed, err := ExportStems(context.Background(), runner.NewExecRunner(), cfg, base, "final")
	if err != nil {
		t.Fatal(err)
	}
	if plain != soloed {
		t.Errorf("solo changed the stems: %s then %s", plain, soloed)
	}
	files := unzipTo(t, filepath.Join(base, soloed), t.TempDir())
	if files["01-base.wav"] == "" || files["02-voz.wav"] == "" {
		t.Errorf("a clip that is not soloed was left out of the stems: %v", files)
	}
}

// The mixer renders one mix without a run: a soloed clip is the only sound, and the entry of the mix is in the manifest.
func TestRenderMixNow_SoloIsHeardAndTheManifestHasTheEntry(t *testing.T) {
	needFFmpegStems(t)
	base := t.TempDir()
	cfg := musicConfig(config.Track{ID: "base", Prompt: "p"})
	cfg.Project = "arr"
	trackFile, _ := cfg.TrackFile("base", 1)
	makeTone(t, filepath.Join(base, trackFile), 220, 2)
	makeTone(t, filepath.Join(base, "sources", "voz.wav"), 880, 2)
	cfg.Mixes = []config.Mix{{ID: "final", Clips: []config.Clip{{Track: "base"}, {File: "voz.wav"}}}}
	if err := os.MkdirAll(filepath.Join(base, cfg.ExportDir()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := export.WriteMusicManifest(filepath.Join(base, cfg.ExportDir(), "manifest.json"), export.MusicManifest{Project: "arr", Mode: "music"}); err != nil {
		t.Fatal(err)
	}
	r := runner.NewExecRunner()
	both, err := RenderMixNow(context.Background(), r, cfg, base, "final")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Mixes[0].Clips[1].Solo = true
	soloed, err := RenderMixNow(context.Background(), r, cfg, base, "final")
	if err != nil {
		t.Fatal(err)
	}
	if soloed.Hash == both.Hash {
		t.Error("solo did not change the mix that is rendered")
	}
	mm, err := export.ReadMusicManifest(filepath.Join(base, cfg.ExportDir(), "manifest.json"))
	if err != nil || len(mm.Mixes) != 1 || mm.Mixes[0].Hash != soloed.Hash {
		t.Fatalf("manifest: %+v %v", mm.Mixes, err)
	}
	again, err := RenderMixNow(context.Background(), r, cfg, base, "final")
	if err != nil || again.Hash != soloed.Hash {
		t.Errorf("a second time: %+v %v", again, err)
	}
	if _, err := RenderMixNow(context.Background(), r, cfg, base, "nope"); err == nil {
		t.Error("a mix that is not there")
	}
}
