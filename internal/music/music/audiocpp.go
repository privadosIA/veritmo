package music

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// BinaryAudioCpp is the audio.cpp command line (built by scripts/build-audiocpp.sh, a wrapper in bin/ beside the program and its libraries).
const BinaryAudioCpp = "audiocpp_cli"

// ScoreExt is the extension of the ABC score a yue2 song saves beside its audio.
const ScoreExt = ".abc"

// ScorePathOf is where the ABC score of the song at audio is kept: the same name with the extension of a score. Both the
// cached song ("....mp3") and its intermediate WAV ("....mp3.wav") give the score of the song.
func ScorePathOf(audio string) string {
	audio = strings.TrimSuffix(audio, ".wav")
	return strings.TrimSuffix(audio, filepath.Ext(audio)) + ScoreExt
}

// AudioCppEngine makes the songs of the generators that run on audio.cpp: ACE Music V1 Flash, YuE2 and Stable Audio 3. It has no compose phase (the
// model writes the song itself) and starts one audiocpp_cli per song, so the model leaves the card when the song is done. What each can do is in
// audioCppAbilities; a request asking for more is refused with the field named.
type AudioCppEngine struct {
	Runner runner.CommandRunner
	// Backend is the --backend of the program; "best" (the default) lets it pick the one of the build.
	Backend string
	// Threads is the number of CPU threads the program is given (0: its own default).
	Threads int
}

// Compose is not part of these generators.
func (AudioCppEngine) Compose(context.Context, Workspace, string, string, Request, []string) ([]byte, error) {
	return nil, errors.New("the audio.cpp generators have no compose phase")
}

// Close does nothing: the process ends with each song.
func (AudioCppEngine) Close() error { return nil }

// Resident is false: every song loads and frees its own model.
func (AudioCppEngine) Resident() bool { return false }

// AudioCppFamily is the generator a model file belongs to, from the folder in front of its name ("ace-music/x.gguf" is ace-music).
func AudioCppFamily(synthModel string) string {
	first, _, ok := strings.Cut(synthModel, "/")
	if !ok {
		return ""
	}
	switch first {
	case config.GeneratorACEMusic, config.GeneratorYuE2, config.GeneratorStableAudio:
		return first
	}
	return ""
}

// audioCppFamilyOf is the --family of audiocpp_cli for a generator.
var audioCppFamilyOf = map[string]string{
	config.GeneratorACEMusic:    "ace_music",
	config.GeneratorYuE2:        "yue2",
	config.GeneratorStableAudio: "stable_audio",
}

// AudioCppCall is one audiocpp_cli call, ready to run: the arguments, and the files it leaves that the song keeps.
type AudioCppCall struct {
	Args []string
	// OutDir is the folder the program writes its extra results to (yue2's score), "" when none is asked for.
	OutDir string
}

// BuildAudioCppCall turns the request of a song into the arguments of audiocpp_cli. modelsDir is the music models directory as the program sees it,
// out the WAV it writes, srcWAV the source of a repaint already converted to WAV (empty when there is none), srcSeconds its length, and outDir the
// scratch folder for the extra results. It refuses what the generator cannot do, naming the field.
func BuildAudioCppCall(req Request, modelsDir, out, srcWAV string, srcSeconds float64, outDir, backend string, threads int) (AudioCppCall, error) {
	family := AudioCppFamily(req.SynthModel)
	if family == "" {
		return AudioCppCall{}, fmt.Errorf("synth_model %q is not a model of the audio.cpp generators (ace-music, yue2 or stable-audio)", req.SynthModel)
	}
	model := filepath.Join(modelsDir, filepath.FromSlash(req.SynthModel))
	if family == config.GeneratorYuE2 {
		model = filepath.Dir(model) // the folder: the program finds the model, the VAE and the sidecars by their names
	}
	if backend == "" {
		backend = "best"
	}
	args := []string{"--task", "gen", "--family", audioCppFamilyOf[family], "--model", model, "--backend", backend}
	if threads > 0 {
		args = append(args, "--threads", strconv.Itoa(threads))
	}
	seed := int64(0)
	if req.Seed != nil {
		seed = *req.Seed
	}
	if seed < 0 {
		seed = -seed
	}
	call := AudioCppCall{}
	switch family {
	case config.GeneratorACEMusic:
		if req.TaskType != "" {
			return call, fmt.Errorf("task: %q is not supported by the ace-music generator (it makes new songs only)", req.TaskType)
		}
		if req.Duration > config.ACEMusicLongestSeconds {
			return call, fmt.Errorf("duration_seconds: %.0f is longer than the ace-music generator makes (%.0f s)", req.Duration, config.ACEMusicLongestSeconds)
		}
		args = append(args, "--text", req.Caption)
		if lyrics := strings.TrimSpace(req.Lyrics); lyrics != "" && lyrics != instrumentalTx {
			args = append(args, "--request-option", "lyrics="+lyrics)
		}
		if req.Duration > 0 {
			args = append(args, "--request-option", "duration_sec="+formatSeconds(req.Duration))
		}
		if req.VocalLanguage != "" {
			args = append(args, "--request-option", "language="+req.VocalLanguage)
		}
		if req.InferenceSteps > 0 {
			args = append(args, "--request-option", "num_inference_steps="+strconv.Itoa(req.InferenceSteps))
		}
	case config.GeneratorYuE2:
		if req.TaskType != "" {
			return call, fmt.Errorf("task: %q is not supported by the yue2 generator (it makes new songs only)", req.TaskType)
		}
		if strings.TrimSpace(req.Lyrics) == "" || strings.TrimSpace(req.Lyrics) == instrumentalTx {
			return call, errors.New("lyrics: the yue2 generator sings the lyrics of its sections ([Verse], [Chorus]); it makes no instrumentals")
		}
		if req.YuE2Style == "" {
			return call, errors.New("tags: the yue2 generator needs the style of the track (tags or a prompt)")
		}
		cot := req.Cot
		if cot == "" {
			cot = config.YuE2CotFull
		}
		args = append(args, "--lyrics", req.Lyrics, "--request-option", "style="+req.YuE2Style, "--request-option", "cot="+cot)
		if req.InferenceSteps > 0 {
			args = append(args, "--request-option", "num_inference_steps="+strconv.Itoa(req.InferenceSteps))
		}
		if req.GuidanceScale != nil {
			args = append(args, "--request-option", "guidance_scale="+strconv.FormatFloat(*req.GuidanceScale, 'f', -1, 64))
		}
		if cot != config.YuE2CotOff && outDir != "" {
			call.OutDir = outDir
			args = append(args, "--out-dir", outDir)
		}
	case config.GeneratorStableAudio:
		sfx := strings.Contains(strings.ToLower(req.SynthModel), "sfx")
		longest := config.StableAudioSmallLongestSeconds
		if strings.Contains(strings.ToLower(req.SynthModel), "medium") {
			longest = config.StableAudioMediumLongestSecond
		}
		if req.Duration > longest {
			return call, fmt.Errorf("duration_seconds: %.0f is longer than this Stable Audio 3 model makes (%.0f s)", req.Duration, longest)
		}
		if strings.TrimSpace(req.Caption) == "" {
			return call, errors.New("prompt: the stable-audio generator needs a description of the sound")
		}
		args = append(args, "--text", req.Caption)
		dur := req.Duration
		switch req.TaskType {
		case "":
		case config.TaskRepaint:
			if sfx {
				return call, errors.New("task: repaint is not supported by the Stable Audio 3 sound-effects model")
			}
			if srcWAV == "" || req.RepaintStart == nil || req.RepaintEnd == nil {
				return call, errors.New("repaint_start and repaint_end: a repaint needs a source and both ends of the range")
			}
			if *req.RepaintEnd <= *req.RepaintStart {
				return call, fmt.Errorf("repaint_end: %v must be after repaint_start %v", *req.RepaintEnd, *req.RepaintStart)
			}
			args = append(args, "--audio", srcWAV,
				"--request-option", "audio_input_kind=inpaint_audio",
				"--request-option", "inpaint_mask_start_sec="+formatSeconds(*req.RepaintStart),
				"--request-option", "inpaint_mask_end_sec="+formatSeconds(*req.RepaintEnd))
			if dur <= 0 {
				dur = srcSeconds
			}
		default:
			return call, fmt.Errorf("task: %q is not supported by the stable-audio generator (only repaint)", req.TaskType)
		}
		if dur <= 0 {
			dur = 30
		}
		if dur > longest {
			return call, fmt.Errorf("duration_seconds: %.0f is longer than this Stable Audio 3 model makes (%.0f s)", dur, longest)
		}
		args = append(args, "--duration-seconds", formatSeconds(dur))
		if req.InferenceSteps > 0 {
			args = append(args, "--request-option", "num_inference_steps="+strconv.Itoa(req.InferenceSteps))
		}
		if req.GuidanceScale != nil {
			args = append(args, "--request-option", "guidance_scale="+strconv.FormatFloat(*req.GuidanceScale, 'f', -1, 64))
		}
	}
	args = append(args, "--seed", strconv.FormatInt(seed, 10), "--out", out)
	call.Args = args
	return call, nil
}

func formatSeconds(s float64) string { return strconv.FormatFloat(s, 'f', -1, 64) }

// Synth makes one song and writes it, as a WAV, to dst; the ABC score a yue2 song planned is kept beside it (ScorePathOf).
func (e AudioCppEngine) Synth(ctx context.Context, ws Workspace, modelsDir, _, workDir string, request []byte, format, dst string, env []string, src *SourceAudio) error {
	if format != config.MusicFormatWAV {
		return fmt.Errorf("the audio.cpp generators write WAV, not %q (the pipeline encodes the mp3)", format)
	}
	var req Request
	if err := json.Unmarshal(request, &req); err != nil {
		return fmt.Errorf("audio.cpp: unreadable request: %w", err)
	}
	if src != nil && src.Ref != "" {
		return fmt.Errorf("synth: reference: a reference audio is not supported by the %s generator", AudioCppFamily(req.SynthModel))
	}
	if err := ws.prepare(workDir); err != nil {
		return fmt.Errorf("synth: prepare %s: %w", workDir, err)
	}
	var srcWAV string
	var srcSeconds float64
	if src != nil && src.Path != "" {
		srcWAV = ws.abs(filepath.Join(workDir, "source.wav"))
		if _, err := e.Runner.Run(ctx, "ffmpeg", []string{"-y", "-i", ws.abs(src.Path), "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le", srcWAV}); err != nil {
			return fmt.Errorf("synth: reading the source: %w", err)
		}
		s, err := AudioSeconds(srcWAV, config.MusicFormatWAV, 0)
		if err != nil {
			return fmt.Errorf("synth: reading the source: %w", err)
		}
		srcSeconds = s
	}
	out := ws.abs(dst)
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return fmt.Errorf("synth: %w", err)
	}
	outDir := ws.abs(path.Join(workDir, "out"))
	call, err := BuildAudioCppCall(req, ws.abs(modelsDir), out, srcWAV, srcSeconds, outDir, e.Backend, e.Threads)
	if err != nil {
		return fmt.Errorf("synth: %w", err)
	}
	var stderr bytes.Buffer
	_ = os.Remove(out)
	_ = os.Remove(ScorePathOf(out)) // a score of an earlier song of this key is not this one's
	if _, err := e.Runner.Run(ctx, BinaryAudioCpp, call.Args, append(runOpts(env), runner.WithStderr(&stderr))...); err != nil {
		return fmt.Errorf("synth: %w", err)
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() < 1024 {
		return fmt.Errorf("synth: audiocpp_cli did not write a song to %s%s", filepath.Base(out), whyNoOutput(stderr.String()))
	}
	if call.OutDir != "" {
		if score, err := os.ReadFile(filepath.Join(call.OutDir, "score.abc")); err == nil && len(bytes.TrimSpace(score)) > 0 {
			if err := os.WriteFile(ScorePathOf(out), score, 0o644); err != nil {
				return fmt.Errorf("synth: saving the score: %w", err)
			}
		}
	}
	_ = os.RemoveAll(ws.abs(workDir))
	return nil
}
