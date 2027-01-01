package pipeline

// lines.go: the audio of a scene that is spoken by lines of dialogue (change add-story-to-film). Each line is spoken once with its own voice (and kept in the
// project's store by what makes it: text, speed, voice and speaker, like a narration), measured, and the lines are laid one after another on the scene's audio
// with the pauses of config.LayoutLines. The scene lasts as long as the audio.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/speech/tts"
)

// linesLayoutVersion changes when the way the lines are laid on the audio changes the sound, so the audio made by an older layout is made again.
const linesLayoutVersion = "1"

// SceneAudioHash is the cache key of the audio of a scene: the narration (text, speed, voice, speaker) or, for a scene spoken by lines, each line's text, voice,
// speaker and start. The label of who says a line is not part of it: it changes no sound.
func SceneAudioHash(cfg *config.Config, scene config.Scene) string {
	if !scene.HasLines() {
		return cache.AudioHash(cache.AudioParams{Text: scene.TTSText, Speed: scene.SpeechSpeed(), Voice: tts.CacheVoice(cfg.VoiceFor(scene)), Speaker: cfg.SpeakerFor(scene)})
	}
	type keyed struct {
		Voice   string   `json:"voice"`
		Speaker int      `json:"speaker,omitempty"`
		Text    string   `json:"text"`
		Start   *float64 `json:"start,omitempty"`
	}
	ls := make([]keyed, len(scene.Lines))
	for i, l := range scene.Lines {
		ls[i] = keyed{tts.CacheVoice(cfg.LineVoice(l)), cfg.LineSpeaker(l), l.Text, l.Start}
	}
	raw, _ := json.Marshal(ls)
	return cache.AudioHash(cache.AudioParams{Text: "lines/" + linesLayoutVersion + ":" + string(raw), Speed: scene.SpeechSpeed(), Voice: "lines"})
}

// lineWavPath is where the audio of one line of a scene is made (project-relative, in the run's temporary folder).
func lineWavPath(tmpDir, sceneID string, i int) string {
	return filepath.ToSlash(filepath.Join(tmpDir, fmt.Sprintf("line_%s_%02d.wav", sceneID, i)))
}

// mixLinesArgs are the ffmpeg arguments that lay the wavs of the lines one after another into out: each line is brought to the same format and padded with
// the silence up to the next one (pads), the last with the closing pause.
func mixLinesArgs(wavs []string, pads []float64, out string) []string {
	args := []string{"-y"}
	for _, w := range wavs {
		args = append(args, "-i", w)
	}
	var graph strings.Builder
	for i := range wavs {
		fmt.Fprintf(&graph, "[%d:a]aresample=22050,aformat=sample_fmts=s16:channel_layouts=mono,apad=pad_dur=%.3f[a%d];", i, pads[i], i)
	}
	for i := range wavs {
		fmt.Fprintf(&graph, "[a%d]", i)
	}
	fmt.Fprintf(&graph, "concat=n=%d:v=0:a=1[out]", len(wavs))
	return append(args, "-filter_complex", graph.String(), "-map", "[out]", "-ar", "22050", "-ac", "1", "-c:a", "pcm_s16le", out)
}

// synthesizeLines makes the audio of a scene spoken by lines at wavPath (project-relative) and returns where each line starts on it and how long it is.
func synthesizeLines(ctx context.Context, cfg *config.Config, scene config.Scene, synth tts.Runner, exec runner.CommandRunner, ffmpeg assembleRunnerAdapter, store *cache.Store, emitter *events.Emitter, base, tmpDir, wavPath string, force bool) (starts []float64, total float64, err error) {
	wavs := make([]string, len(scene.Lines))
	durs := make([]float64, len(scene.Lines))
	for i, l := range scene.Lines {
		voice, speaker := cfg.LineVoice(l), cfg.LineSpeaker(l)
		wavs[i] = lineWavPath(tmpDir, scene.ID, i)
		hash := cache.AudioHash(cache.AudioParams{Text: l.Text, Speed: scene.SpeechSpeed(), Voice: tts.CacheVoice(voice), Speaker: speaker})
		if force || !store.Get(hash, ".wav", joinDir(base, wavs[i])) {
			if err := tts.SynthesizeSpeaker(ctx, synth, l.Text, scene.SpeechSpeed(), voice, speaker, joinDir(base, wavs[i])); err != nil {
				return nil, 0, fmt.Errorf("line %d: %w", i+1, err)
			}
			keepInStore(store, emitter, scene.ID, hash, ".wav", joinDir(base, wavs[i]))
		}
		d, err := probe.Duration(ctx, exec, wavs[i])
		if err != nil {
			return nil, 0, fmt.Errorf("line %d: %w", i+1, err)
		}
		durs[i] = d.Seconds()
	}
	starts, total = config.LayoutLines(scene.Lines, durs)
	pads := make([]float64, len(wavs))
	for i := range wavs {
		if i+1 < len(wavs) {
			pads[i] = starts[i+1] - starts[i] - durs[i]
		} else {
			pads[i] = config.LineEndSeconds
		}
		if pads[i] < 0 {
			pads[i] = 0
		}
	}
	if _, stderr, err := ffmpeg.Run(ctx, mixLinesArgs(wavs, pads, wavPath)); err != nil {
		return nil, 0, fmt.Errorf("laying the lines on the audio: %w (stderr: %s)", err, stderr)
	}
	return starts, total, nil
}
