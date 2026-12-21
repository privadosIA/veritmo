package pipeline

// offscreen.go: the lines of a voice that is not on screen (config.OffscreenLine, change import-timed-shot-prompt). Each is spoken once by its Chatbox voice (kept in
// the project's store by what makes it, like any line), given its effect, laid at its time on a track and mixed with the audio the animation model wrote, which stays
// as it is. The mix replaces the model's audio for the clip, so assemble reads it as it reads the model's own (a voice at full level when the model speaks).

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/speech/effects"
	"veritmo/internal/speech/tts"
)

// offscreenLayoutVersion changes when the way the off-screen lines are made or mixed changes the sound, so the clips made by an older way are made again.
const offscreenLayoutVersion = "1"

// offscreenEndTolerance is how far past the end of the scene a line may run (rounding of the probe) before it is refused.
const offscreenEndTolerance = 0.05

// OffscreenKey identifies the off-screen lines of a scene for the cache of its clip: text, voice (with its revision), time and effect of each. It is empty for a
// scene without them, so the clips of scenes that have none keep the hash they had.
func OffscreenKey(cfg *config.Config, scene config.Scene) string {
	if !scene.HasOffscreenLines() {
		return ""
	}
	type keyed struct {
		Voice  string  `json:"voice"`
		Text   string  `json:"text"`
		At     float64 `json:"at"`
		Effect string  `json:"effect,omitempty"`
	}
	ls := make([]keyed, len(scene.OffscreenLines))
	for i, l := range scene.OffscreenLines {
		ls[i] = keyed{tts.CacheVoice(l.Voice), l.Text, l.At, l.Effect}
	}
	raw, _ := json.Marshal(ls)
	return offscreenLayoutVersion + ":" + string(raw)
}

// OffscreenMixPath is where the model's audio mixed with the off-screen lines of a scene is made, relative to the project.
func OffscreenMixPath(sceneID string) string {
	return path.Join(cache.Dir, fmt.Sprintf("scene_%s.offscreen.wav", sceneID))
}

func offscreenWavPath(tmpDir, sceneID string, i int, fx bool) string {
	suffix := ""
	if fx {
		suffix = ".fx"
	}
	return filepath.ToSlash(filepath.Join(tmpDir, fmt.Sprintf("off_%s_%02d%s.wav", sceneID, i, suffix)))
}

// offscreenEffectArgs are the ffmpeg arguments that give a line its effect (in -> out).
func offscreenEffectArgs(effect, in, out string, seconds float64) ([]string, error) {
	g, err := effects.Graph(effect, "0:a", "fx", seconds)
	if err != nil {
		return nil, err
	}
	return []string{"-y", "-i", in, "-filter_complex", g, "-map", "[fx]", "-ar", "44100", "-ac", "1", "-c:a", "pcm_s16le", out}, nil
}

// offscreenMixArgs are the ffmpeg arguments that lay the lines (wavs, each starting at starts[i] seconds) over the model's audio (ambient): everything is brought
// to 44.1 kHz stereo and summed with no normalisation, so the model's voice and the lines keep their levels.
func offscreenMixArgs(ambient string, wavs []string, starts []float64, out string) []string {
	args := []string{"-y", "-i", ambient}
	for _, w := range wavs {
		args = append(args, "-i", w)
	}
	var g strings.Builder
	g.WriteString("[0:a]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo[m0];")
	for i := range wavs {
		ms := int(math.Round(starts[i] * 1000))
		fmt.Fprintf(&g, "[%d:a]aresample=44100,aformat=sample_fmts=fltp:channel_layouts=stereo,adelay=%d|%d[m%d];", i+1, ms, ms, i+1)
	}
	for i := 0; i <= len(wavs); i++ {
		fmt.Fprintf(&g, "[m%d]", i)
	}
	fmt.Fprintf(&g, "amix=inputs=%d:duration=longest:normalize=0:dropout_transition=0[out]", len(wavs)+1)
	return append(args, "-filter_complex", g.String(), "-map", "[out]", "-ar", "44100", "-ac", "2", "-c:a", "pcm_s16le", out)
}

// mixOffscreen makes the audio of a scene with off-screen lines: ambient (the model's audio, project-relative) with every line over it. sceneSeconds is how long
// the scene lasts: a line that would end after it is refused naming the scene and the line. It returns the project-relative path of the mix.
func mixOffscreen(ctx context.Context, scene config.Scene, ambient string, sceneSeconds float64, synth tts.Runner, exec runner.CommandRunner, ffmpeg assembleRunnerAdapter, store *cache.Store, emitter *events.Emitter, base, tmpDir string, force bool) (string, error) {
	wavs := make([]string, len(scene.OffscreenLines))
	starts := make([]float64, len(scene.OffscreenLines))
	for i, l := range scene.OffscreenLines {
		plain := offscreenWavPath(tmpDir, scene.ID, i, false)
		hash := cache.AudioHash(cache.AudioParams{Text: l.Text, Speed: 1, Voice: tts.CacheVoice(l.Voice)})
		if force || !store.Get(hash, ".wav", joinDir(base, plain)) {
			if err := tts.SynthesizeSpeaker(ctx, synth, l.Text, 1, l.Voice, 0, joinDir(base, plain)); err != nil {
				return "", fmt.Errorf("scene %q: offscreen_lines[%d]: %w", scene.ID, i, err)
			}
			keepInStore(store, emitter, scene.ID, hash, ".wav", joinDir(base, plain))
		}
		d, err := probe.Duration(ctx, exec, plain)
		if err != nil {
			return "", fmt.Errorf("scene %q: offscreen_lines[%d]: %w", scene.ID, i, err)
		}
		if l.At+d.Seconds() > sceneSeconds+offscreenEndTolerance {
			return "", fmt.Errorf("scene %q: offscreen_lines[%d] starts at %.2f s and lasts %.2f s: it ends after the scene (%.2f s)", scene.ID, i, l.At, d.Seconds(), sceneSeconds)
		}
		wavs[i], starts[i] = plain, l.At
		if l.Effect != "" {
			fx := offscreenWavPath(tmpDir, scene.ID, i, true)
			args, err := offscreenEffectArgs(l.Effect, joinDir(base, plain), joinDir(base, fx), d.Seconds())
			if err != nil {
				return "", fmt.Errorf("scene %q: offscreen_lines[%d]: %w", scene.ID, i, err)
			}
			if _, stderr, err := ffmpeg.Run(ctx, args); err != nil {
				return "", fmt.Errorf("scene %q: offscreen_lines[%d]: the effect %s failed: %w (stderr: %s)", scene.ID, i, l.Effect, err, stderr)
			}
			wavs[i] = fx
		}
	}
	for i := range wavs {
		wavs[i] = joinDir(base, wavs[i])
	}
	out := OffscreenMixPath(scene.ID)
	if _, stderr, err := ffmpeg.Run(ctx, offscreenMixArgs(joinDir(base, ambient), wavs, starts, joinDir(base, out))); err != nil {
		return "", fmt.Errorf("scene %q: laying the off-screen lines over the audio: %w (stderr: %s)", scene.ID, err, stderr)
	}
	return out, nil
}
