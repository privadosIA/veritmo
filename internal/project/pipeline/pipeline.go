// Package pipeline is the shared entry point that drives a full
// scenes.yaml run: Piper (TTS) -> ffprobe (duration) -> sd
// (stable-diffusion.cpp image render) -> ffmpeg (per-scene clip + final
// concat), or render -> export in images mode.
//
// It is the wiring formerly private to cmd/veritmo, extracted so the
// HTTP server can run the pipeline in-process against a project directory
// (Options.Dir) while the CLI keeps its exact pre-extraction behavior by
// passing an empty Dir (process cwd). Fatal conditions emit the same
// `error` event as before and are returned as errors instead of calling
// os.Exit, so a long-lived caller survives a failed run.
package pipeline

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"veritmo/internal/platform/legacyname"
	"veritmo/internal/platform/media"

	"veritmo/internal/capability"
	"veritmo/internal/music/music"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/machine"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/speech/tts"
	"veritmo/internal/video/animate"
	"veritmo/internal/video/assemble"
	"veritmo/internal/video/motion"
	"veritmo/internal/video/render"
	"veritmo/internal/video/videoedit"
)

// Options configures one pipeline run. The zero value reproduces a bare
// `orchestrator` invocation from the current working directory.
type Options struct {
	// Dir is the project directory every relative path (tmp/, out/,
	// model/voice paths, output.file) resolves against. Empty means the
	// process cwd, which is the CLI's behavior.
	Dir string
	// KeepTmp preserves tmp/ (the intermediates of the run: the join list, the file before the lyrics) after the run, for debugging. The cache is in cache/
	// and is never deleted by a run.
	KeepTmp bool
	// GPU is the index exported as CUDA_VISIBLE_DEVICES for the sd phases;
	// empty leaves the environment untouched. A comma-separated list ("0,1")
	// runs one scene at a time on each listed GPU (see ParseGPUs).
	GPU string
	// VRAMWarnMB is the advisory free-VRAM threshold checked when GPU is
	// set.
	VRAMWarnMB int
	// FreeVRAMMB reports the free memory of one GPU for that check; nil asks nvidia-smi. A field so a test
	// answers without it.
	FreeVRAMMB func(gpuID string) (int, error)
	// TotalVRAMMB reports the video memory of one GPU (the whole card, not what is free) for the choice of the music package that fits it; nil asks nvidia-smi.
	// A field so a test answers without it.
	TotalVRAMMB func(gpuID string) (int, error)
	// VideoEdit is the catalog of the video-edit tools a video-edit project runs with; nil builds the one of this build with
	// the real programs and no service (the command line).
	VideoEdit *videoedit.Catalog
	// MotionParts is the catalog of parts the scenes made from a part are built from (see MotionParts); nil has none.
	MotionParts MotionParts
	// MusicServices says where the .NET services of the music generators are: the same host the server shows in
	// Environment, so a run finds the service that is running there. Nil has none.
	MusicServices *musicsvc.ServiceHost
	// Lipsync is the experimental lip-sync service the scenes that say `lipsync: true` use; nil has none (the scene keeps its clip and the run says so).
	Lipsync Lipsyncer
	// Models3D is the 3D service and the library a models3d-mode run makes its models with; nil fails such a run, saying so.
	Models3D *Models3DServices
	// Force bypasses the cache for every phase of every scene.
	Force bool
	// LowVRAM runs sd in the low-VRAM mode for the pictures and the clips whatever the card is (`--low-vram`): the benchmark uses it to measure what a card of 8 GB
	// needs on any machine.
	LowVRAM bool
	// MaxVRAMGiB caps the video memory sd may use on each card (`--max-vram`): sd then runs by segments, streaming the weights from the RAM with a prefetch of the
	// next one, so a model bigger than the cap still runs. The benchmark uses it to measure what a card of N GB needs on any machine; 0 leaves sd to use what the
	// card has (its own `--auto-fit`).
	MaxVRAMGiB float64
	// Capability is the table of what each engine asks of the machine, for the choice of the memory mode of a clip; nil is the one that ships with the program.
	Capability capability.Table
	// RAMMB is the RAM of the machine for the choice of the memory mode of a clip; 0 reads it from the system. A field so a test answers without it.
	RAMMB int
	// OnMemoryMode is told the memory mode the run uses once it is decided ("low" or "normal"), to record it with the run.
	OnMemoryMode func(mode string)
	// Only restricts (re)processing to a single scene by ID.
	Only string
	// Runner executes subprocesses; nil uses the production exec runner.
	Runner runner.CommandRunner
	// MemAvailable reads the memory available for the RAM budget of a
	// multi-GPU run; nil reads /proc/meminfo.
	MemAvailable sched.AvailableFunc
	// Rand draws effective seeds for scenes without an explicit seed; nil
	// uses RandomSeed.
	Rand func() int64
	// NoContainerStart: a music generator that runs in a container is never started by the run; a stopped one fails
	// with the reason not_running. The server sets it (the user starts the containers); the CLI leaves it off.
	NoContainerStart bool
	// Overlap, when above 0, lets a video run with one GPU or none do the narration and probe of up to that many scenes
	// ahead, and the clip of a drawn scene, while the card works on another scene. 0 (the default) is the sequential
	// pipeline. It is ignored (with a warning) with several GPUs and in a project with motion graphics or overlays.
	Overlap int
	// GPUPlan asks the run to decide where each kind of job goes among the cards ("auto"), or to use one mode ("scene", "phase", "single"); see PlanGPUs.
	// Empty keeps what GPU says: one card, or whole scenes on each listed card. A plan only applies to a video project.
	GPUPlan string
	// Cards reads the cards of the machine for the plan; nil asks nvidia-smi. A field so a test answers without it, and so the server gives the speeds it measured.
	Cards func() []Card
	// OnGPUPlan is told the plan the run ends up with, to record it with the run.
	OnGPUPlan func(Plan)
}

// ApplyModeOverride applies the --mode flag onto the config before Validate
// runs (precedence: flag > YAML). An empty mode leaves the YAML value
// untouched.
func ApplyModeOverride(cfg *config.Config, mode config.OutputMode) error {
	if mode == "" {
		return nil
	}
	if mode != config.ModeVideo && mode != config.ModeImages && mode != config.ModeMusic && mode != config.ModeVideoEdit && mode != config.ModeModels3D {
		return fmt.Errorf("--mode must be %q, %q, %q, %q or %q, got %q", config.ModeVideo, config.ModeImages, config.ModeMusic, config.ModeVideoEdit, config.ModeModels3D, mode)
	}
	cfg.Output.Mode = mode
	return nil
}

// PhasePlan returns the per-scene phase sequence for a mode and whether the
// global concat phase runs after all scenes. In video mode an "animate" phase
// additionally runs between render and clip for scenes with animate: true.
func PhasePlan(mode config.OutputMode) (scenePhases []string, concat bool) {
	if mode == config.ModeImages {
		return []string{"render", "export"}, false
	}
	if mode == config.ModeModels3D {
		// the picture (an entry with its own image has none) and the model
		return []string{"render", "model3d"}, false
	}
	if mode == config.ModeVideoEdit {
		return []string{"edit"}, false
	}
	if mode == config.ModeMusic {
		// compose is skipped for tracks that bring their own lyrics.
		return []string{"compose", "synth", "export"}, false
	}
	return []string{"tts", "probe", "render", "clip"}, true
}

// RequiredBinaries lists the external binaries the pre-flight check must
// find for the selected mode. Images mode never needs piper or ffprobe, and
// needs ffmpeg only for the optional contact sheet.
func RequiredBinaries(mode config.OutputMode, contactSheet bool) []string {
	if mode == config.ModeMusic {
		return []string{music.BinarySynth}
	}
	if mode == config.ModeVideoEdit {
		return []string{export.FFmpegBinary, "ffprobe"}
	}
	if mode == config.ModeModels3D {
		return []string{render.Binary} // RequiredBinariesFor leaves it out when every entry brings its own picture
	}
	if mode == config.ModeImages {
		bins := []string{render.Binary}
		if contactSheet {
			bins = append(bins, export.FFmpegBinary)
		}
		return bins
	}
	return []string{tts.Binary, render.Binary, "ffmpeg", "ffprobe"}
}

// usesInitImage reports whether any scene starts from a picture.
func usesInitImage(cfg *config.Config) bool {
	for _, s := range cfg.Scenes {
		if s.InitImage != "" {
			return true
		}
	}
	return false
}

// needsRender reports whether any scene is generated by the diffusion
// program; when every scene brings its own picture it is not needed.
func needsRender(cfg *config.Config) bool {
	for _, s := range cfg.Scenes {
		if s.Image == "" && s.Clip == "" && !s.IsMotionGraphic() && !s.IsBlender() {
			return true
		}
	}
	return len(cfg.Scenes) == 0
}

// modelsNeedPictures reports whether a models3d run draws any picture: an entry with a prompt that the run will make.
func modelsNeedPictures(cfg *config.Config, only string) bool {
	for _, e := range cfg.Models {
		if e.Image == "" && (only == "" || e.ID == only) {
			return true
		}
	}
	return false
}

// usesIdeogram reports whether any picture of the project is drawn by the Ideogram family, which runs on its own build of the diffusion program: the project's
// own model, or the editing model of a scene that retouches a reference.
func usesIdeogram(cfg *config.Config) bool {
	if ms := cfg.Defaults.ModelSet; ms != nil && ms.Ideogram {
		return true
	}
	if r := cfg.Defaults.Retouch; r != nil && r.ModelSet.Ideogram {
		for _, s := range cfg.Scenes {
			if s.Retouch != "" {
				return true
			}
		}
	}
	return false
}

// RequiredBinariesFor is RequiredBinaries for a loaded config: in music mode
// it adds ace-lm only when a track that will run uses the language model
// (all tracks, or just the one selected with --only).
func RequiredBinariesFor(cfg *config.Config, only string) []string {
	bins := RequiredBinaries(cfg.Output.Mode, cfg.Output.ContactSheet)
	if cfg.Output.Mode == config.ModeModels3D && !modelsNeedPictures(cfg, only) {
		return nil
	}
	// a video where nobody speaks needs no voice program: the smallest install makes silent clips without it
	if cfg.Output.Mode == config.ModeVideo && !needsVoice(cfg, only) {
		bins = slices.DeleteFunc(bins, func(b string) bool { return b == tts.Binary })
	}
	if cfg.Output.Mode == config.ModeVideo && !needsRender(cfg) {
		bins = slices.DeleteFunc(bins, func(b string) bool { return b == render.Binary })
	}
	if (cfg.Output.Mode == config.ModeVideo || cfg.Output.Mode == config.ModeImages) && usesIdeogram(cfg) {
		bins = append(bins, render.IdeogramBinary) // bin/sd-ideogram: SD_VARIANT=ideogram bash scripts/build-sd.sh
	}
	if cfg.Output.Mode == config.ModeImages && usesInitImage(cfg) && !slices.Contains(bins, "ffmpeg") {
		bins = append(bins, "ffmpeg") // the starting picture is fitted with ffmpeg
	}
	server := cfg.Defaults.Music.ResolvedEngine() == config.EngineServer
	if cfg.Output.Mode == config.ModeMusic {
		return musicBinaries(cfg, only, bins, server)
	}
	if cfg.Output.Mode == config.ModeVideo && cfg.BGM.Generated() {
		if server {
			bins = append(bins, music.BinaryServer)
		} else {
			bins = append(bins, music.BinarySynth)
		}
	}
	return bins
}

// IsMixID reports whether id names a mix of the project (not a track).
func IsMixID(cfg *config.Config, id string) bool {
	if id == "" {
		return false
	}
	for _, m := range cfg.Mixes {
		if m.ID == id {
			return true
		}
	}
	return false
}

// musicBinaries lists what a music run needs: the engine program(s) unless
// the run is restricted to one mix, and ffmpeg and ffprobe when mixes are
// going to be rendered (all of them, or the selected one).
func musicBinaries(cfg *config.Config, only string, bins []string, server bool) []string {
	mixOnly := IsMixID(cfg, only)
	var out []string
	switch {
	case mixOnly:
	case !tracksNeedEngine(cfg, only):
		out = []string{export.FFmpegBinary, "ffprobe"} // songs the person brought are copied and measured: no engine program
	case cfg.Defaults.Music.UsesAudioCpp():
		out = append(slices.DeleteFunc(slices.Clone(bins), func(b string) bool { return b == music.BinarySynth }), music.BinaryAudioCpp) // audiocpp_cli replaces ace-synth; there is no language model
		if runMakesParts(cfg, cache.NewOnlyFilter(only)) {
			out = append(out, music.BinarySynth) // the parts of a song are ACE-Step's
		}
	case server:
		out = []string{music.BinaryServer} // one program replaces ace-lm and ace-synth
	default:
		out = bins
		for _, t := range cfg.Tracks {
			if cache.NewOnlyFilter(only).ShouldProcess(t.ID) && t.NeedsEngine() && t.EffectiveUseLM() {
				out = append(slices.Clone(bins), music.BinaryLM)
				break
			}
		}
	}
	mixNamed := false // a list that names a mix renders it, so it needs ffmpeg as a run of the whole project does
	for _, id := range cache.OnlyIDs(only) {
		mixNamed = mixNamed || IsMixID(cfg, id)
	}
	if len(cfg.Mixes) > 0 && (only == "" || mixOnly || mixNamed) {
		out = append(out, export.FFmpegBinary, "ffprobe")
	}
	return out
}

// NeedsNoGenerator reports whether a run limited to only ("" for all) of a music project makes nothing with the project's generator: its tracks are songs the
// person brought or parts of songs (which are ACE-Step's). The server does not ask then whether the generator's service is running.
func NeedsNoGenerator(cfg *config.Config, only string) bool {
	if cfg == nil || cfg.Output.Mode != config.ModeMusic || IsMixID(cfg, only) {
		return false
	}
	n := 0
	for _, t := range cfg.Tracks {
		if !cache.NewOnlyFilter(only).ShouldProcess(t.ID) {
			continue
		}
		if t.NeedsEngine() && t.PartOf == "" {
			return false
		}
		n++
	}
	return n > 0
}

// tracksNeedEngine reports whether a run limited to only ("" for all) makes any song: a track that is not one the person brought.
func tracksNeedEngine(cfg *config.Config, only string) bool {
	for _, t := range cfg.Tracks {
		if cache.NewOnlyFilter(only).ShouldProcess(t.ID) && t.NeedsEngine() {
			return true
		}
	}
	return false
}

// needsVoice reports whether a run limited to only ("" for all) has any line to synthesize.
func needsVoice(cfg *config.Config, only string) bool {
	filter := cache.NewOnlyFilter(only)
	for _, s := range cfg.Scenes {
		if !filter.ShouldProcess(s.ID) {
			continue
		}
		if len(s.OffscreenLines) > 0 || (!s.IsSilent() && (s.TTSText != "" || s.HasLines())) {
			return true
		}
	}
	return false
}

// PreflightFor verifies the binaries RequiredBinariesFor lists.
func PreflightFor(cfg *config.Config, only string, look func(string) (string, error)) error {
	for _, bin := range RequiredBinariesFor(cfg, only) {
		if _, err := look(bin); err != nil {
			return reason.Missing(bin, "program", "", fmt.Errorf("required binary %q not found on PATH (output mode %q): %w", bin, cfg.Output.Mode, err))
		}
	}
	return nil
}

// Preflight verifies every required binary is present via look
// (exec.LookPath in production) before any scene is processed.
func Preflight(mode config.OutputMode, contactSheet bool, look func(string) (string, error)) error {
	for _, bin := range RequiredBinaries(mode, contactSheet) {
		if _, err := look(bin); err != nil {
			return reason.Missing(bin, "program", "", fmt.Errorf("required binary %q not found on PATH (output mode %q): %w", bin, mode, err))
		}
	}
	return nil
}

// CheckOnlyScene verifies that a non-empty --only scene ID exists in the
// config.
func CheckOnlyScene(cfg *config.Config, onlyID string) error {
	if onlyID == "" {
		return nil
	}
	if cfg.Output.Mode == config.ModeMusic {
		for _, id := range cache.OnlyIDs(onlyID) {
			known := IsMixID(cfg, id)
			for _, t := range cfg.Tracks {
				known = known || t.ID == id
			}
			switch {
			case known:
			case len(cfg.Mixes) > 0:
				return fmt.Errorf("track or mix %q not found in config", id)
			default:
				return fmt.Errorf("track %q not found in config", id)
			}
		}
		return nil
	}
	if cfg.Output.Mode == config.ModeModels3D {
		for _, e := range cfg.Models {
			if e.ID == onlyID {
				return nil
			}
		}
		return fmt.Errorf("model %q not found in config", onlyID)
	}
	for _, s := range cfg.Scenes {
		if s.ID == onlyID {
			return nil
		}
	}
	return fmt.Errorf("scene %q not found in config", onlyID)
}

// RandomSeed draws one 32-bit effective seed for a variant of a scene that
// declares no explicit seed (the orchestrator, not sd, owns random seeds so
// they can be recorded in the manifest and hashed into the cache key).
func RandomSeed() int64 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // the system has no randomness: nothing sensible to do
	}
	return int64(binary.BigEndian.Uint32(b[:]))
}

// Run executes the pipeline for an already loaded and validated config. It
// emits the full event stream on emitter (starting with pipeline_start and
// ending with pipeline_end on success), returns the final artifact path, and
// on a fatal condition emits the `error` event and returns a non-nil error
// without cleaning tmp/ — exactly the pre-extraction CLI semantics, where
// the process exited immediately after the error event.
func Run(ctx context.Context, cfg *config.Config, opts Options, emitter *events.Emitter) (string, error) {
	base := opts.Runner
	if base == nil {
		base = runner.NewExecRunner()
	}
	applyMotionSong(cfg)
	ctx = WithLipsync(ctx, opts.Lipsync)
	execRunner := base
	if opts.Dir != "" {
		execRunner = dirRunner{r: base, dir: opts.Dir}
	}
	if opts.MaxVRAMGiB > 0 {
		execRunner = maxVRAMRunner{r: execRunner, gib: opts.MaxVRAMGiB}
	}
	rng := opts.Rand
	if rng == nil {
		rng = RandomSeed
	}

	gpus, err := ParseGPUs(opts.GPU)
	if err != nil {
		return "", fail(emitter, "", err.Error(), err)
	}
	var animateCards []string // the cards that take video jobs when the plan splits the work; nil otherwise
	var gpuPlan *Plan
	if opts.GPUPlan != "" && (cfg.Output.Mode == "" || cfg.Output.Mode == config.ModeVideo) {
		plan := planForRun(cfg, opts, gpus)
		gpuPlan, gpus = &plan, plan.Cards
		if plan.Mode == PlanPhase {
			animateCards = plan.Animate
		}
	}

	emitter.PipelineStart()
	if gpuPlan != nil {
		announcePlan(emitter, *gpuPlan)
		if opts.OnGPUPlan != nil {
			opts.OnGPUPlan(*gpuPlan)
		}
	}

	// --- GPU / VRAM check ---
	var renderEnv []string
	if len(gpus) == 1 {
		renderEnv = append(renderEnv, "CUDA_VISIBLE_DEVICES="+gpus[0])
	}
	for _, gpu := range gpus {
		if err := checkVRAM(opts.FreeVRAMMB, gpu, opts.VRAMWarnMB, emitter); err != nil {
			emitter.Warn("_global", fmt.Sprintf("VRAM check failed on GPU %s: %v", gpu, err))
		}
	}

	// the music models follow the card in a music project and in a video one whose soundtrack is generated (generateBGM resolves them too)
	if cfg.Output.Mode == config.ModeMusic || (cfg.BGM != nil && cfg.BGM.Generated()) {
		applyMusicSetForCard(cfg, opts, gpus, emitter)
	}
	applyLowVRAMForCard(cfg, opts, gpus, emitter)
	applyPlannedLowMode(cfg, opts, gpus, animateCards, emitter)
	applyAskedLowVRAM(cfg, opts, emitter)
	if opts.OnMemoryMode != nil {
		opts.OnMemoryMode(memoryMode(cfg))
	}

	// --- Working directories ---
	tmpDir := filepath.Join("tmp")
	if err := os.MkdirAll(joinDir(opts.Dir, tmpDir), 0o755); err != nil {
		return "", fail(emitter, "", fmt.Sprintf("cannot create tmp dir: %v", err), err)
	}
	// temporaries kept on the local disk (the media directory is a network folder) do not stay after a run that stops half way either
	if media.LocalTemporaries() && !opts.KeepTmp {
		defer func() { _ = media.RemoveTree(joinDir(opts.Dir, tmpDir)) }()
	}
	// The cache lives in its own folder, which a run never deletes; one that still has it in tmp/ gets it moved.
	if err := cache.MigrateLegacy(opts.Dir); err != nil {
		emitter.Warn("_global", fmt.Sprintf("cannot move the old cache from tmp/ to %s/: %v", cache.Dir, err))
	}
	if err := os.MkdirAll(joinDir(opts.Dir, cache.Dir), 0o755); err != nil {
		return "", fail(emitter, "", fmt.Sprintf("cannot create %s dir: %v", cache.Dir, err), err)
	}
	if cfg.Output.Mode == config.ModeVideo {
		if dir := filepath.Dir(cfg.Output.File); dir != "." && dir != "" {
			if err := os.MkdirAll(joinDir(opts.Dir, dir), 0o755); err != nil {
				return "", fail(emitter, "", fmt.Sprintf("cannot create output dir: %v", err), err)
			}
		}
	}

	synthRunner := ttsRunnerAdapter{r: execRunner}
	ffmpegRunner := assembleRunnerAdapter{r: execRunner}

	// --- Cache manifest (persists across runs: it lives in cache/, which a run does not delete) ---
	manifest, err := cache.LoadManifest(joinDir(opts.Dir, cache.ManifestPath()))
	if err != nil {
		return "", fail(emitter, "", fmt.Sprintf("cannot load cache manifest: %v", err), err)
	}

	onlyFilter := cache.NewOnlyFilter(opts.Only)

	// Scene-level parallelism (several GPUs) shares a RAM budget between the
	// concurrent sd processes; with 0 or 1 GPU there is nothing to share.
	var budget *sched.Budget
	if len(gpus) > 1 {
		avail := opts.MemAvailable
		if avail == nil {
			avail = sched.MemAvailable
		}
		budget = sched.NewBudgetFromAvailable(avail)
	}

	// --- Per-scene pipeline (phase selection by output.mode) ---
	var finalArtifact string
	switch cfg.Output.Mode {
	case config.ModeVideoEdit:
		finalArtifact, err = runVideoEdit(ctx, cfg, opts.VideoEdit, emitter, opts.Dir, gpus)
	case config.ModeMusic:
		finalArtifact, err = runMusic(ctx, cfg, emitter, execRunner, manifest, onlyFilter, opts.Force, renderEnv, rng, opts.Dir, gpus, budget, opts.NoContainerStart, opts.MusicServices)
	case config.ModeModels3D:
		if len(gpus) > 1 {
			renderEnv = append(renderEnv, "CUDA_VISIBLE_DEVICES="+gpus[0]) // one picture at a time: the first card
		}
		finalArtifact, err = runModels3D(ctx, cfg, emitter, execRunner, manifest, onlyFilter, opts.Force, renderEnv, opts.Dir, opts.Models3D)
	case config.ModeImages:
		finalArtifact, err = runImages(ctx, cfg, emitter, execRunner, manifest, onlyFilter, opts.Force, renderEnv, rng, opts.Dir, gpus, budget)
	default:
		finalArtifact, err = runVideoOverlap(ctx, cfg, emitter, execRunner, synthRunner, ffmpegRunner, manifest, onlyFilter, opts.Force, renderEnv, tmpDir, opts.Dir, gpus, animateCards, budget, opts.Overlap, opts.MotionParts)
	}
	if err != nil {
		return "", err
	}
	if finalArtifact != "" && (cfg.Output.Mode == "" || cfg.Output.Mode == config.ModeVideo) {
		stampFinalVideo(ctx, execRunner, emitter, cfg, opts.Dir, finalArtifact)
	}

	// --- Cleanup ---
	if !opts.KeepTmp {
		if err := media.RemoveTree(joinDir(opts.Dir, tmpDir)); err != nil {
			emitter.Warn("_global", fmt.Sprintf("cleanup failed: %v", err))
		}
	}

	emitter.Done(finalArtifact)
	return finalArtifact, nil
}

// runVideo drives the video pipeline (tts → probe → render → clip per
// scene, then the global concat) and returns the final video path. Its
// event stream and subprocess invocations are byte-for-byte identical to
// the pre-extraction orchestrator (see the regression test). base is the
// project directory for Go-side file access; subprocess arguments and event
// artifacts stay project-relative.
func runVideo(ctx context.Context, cfg *config.Config, emitter *events.Emitter, execRunner runner.CommandRunner, synthRunner ttsRunnerAdapter, ffmpegRunner assembleRunnerAdapter, manifest *cache.Manifest, onlyFilter cache.OnlyFilter, force bool, renderEnv []string, tmpDir, base string, gpus []string, budget *sched.Budget) (string, error) {
	return runVideoOverlap(ctx, cfg, emitter, execRunner, synthRunner, ffmpegRunner, manifest, onlyFilter, force, renderEnv, tmpDir, base, gpus, nil, budget, 0, nil)
}

// runVideoOverlap is runVideo with the overlap option: with overlap > 0, one GPU or none and nothing in the project that
// needs another program next to the card (motion graphics and overlays), the narration and probe of up to `overlap`
// scenes ahead and the clip of the scenes already drawn run while the card works on another scene (see runStaged).
// With 0 it is the sequential pipeline.
func runVideoOverlap(ctx context.Context, cfg *config.Config, emitter *events.Emitter, execRunner runner.CommandRunner, synthRunner ttsRunnerAdapter, ffmpegRunner assembleRunnerAdapter, manifest *cache.Manifest, onlyFilter cache.OnlyFilter, force bool, renderEnv []string, tmpDir, base string, gpus, animateCards []string, budget *sched.Budget, overlap int, parts MotionParts) (string, error) {
	width, height, err := render.ParseResolution(cfg.Defaults.Resolution)
	if err != nil {
		return "", fail(emitter, "", fmt.Sprintf("render failed: %v", err), err)
	}

	st := &runState{emitter: emitter, manifest: manifest, budget: budget}
	store := newArtifactStore(base)
	mo := &motionRun{parts: parts}
	lipsyncStage := newLipsyncStep(ctx, cfg, emitter, execRunner, base) // nil unless a scene asks for lip sync
	gradeStage := newGradeStep(cfg, emitter, execRunner, base)          // nil unless the project asks for the colour grade
	renderBytes := sched.Estimate(renderFootprint(cfg, base))
	animateBytes := sched.Estimate(animateFootprint(cfg, base))
	clipPathBy := make([]string, len(cfg.Scenes))
	clipLenBy := make([]float64, len(cfg.Scenes))
	// sceneDone is closed when the animation of a scene another one goes on from (depends_on) is ready: with several cards the scenes run side by
	// side, and the one that goes on from another must wait for it. With one card the scenes are already in order.
	sceneDone := map[string]chan struct{}{}
	for _, sc := range cfg.Scenes {
		if sc.DependsOn != "" {
			sceneDone[sc.DependsOn] = make(chan struct{})
		}
	}

	// A scene goes through three stages: prepare (the hashes, the cache decision, tts and probe: CPU), gpu (render and
	// animate: the card) and finish (the clip, ffmpeg on the CPU, and the manifest). One after another they are the
	// sequential pipeline; with the overlap option the CPU stages of other scenes run while the card works.
	prepare := func(ctx context.Context, idx int, scene config.Scene) (*videoJob, error) {
		audioHash := SceneAudioHash(cfg, scene)
		// The pages of a motion graphic or an overlay are written first (the model is asked only for
		// the ones the project does not have yet): their content is part of the cache keys.
		if _, err := mo.ensureMotionPages(ctx, cfg, scene, base, width, height, emitter); err != nil {
			return nil, st.fail(scene.ID, fmt.Sprintf("motion failed: %v", err), err)
		}
		var imageHash string
		var err error
		if scene.IsMotionGraphic() {
			imageHash = MotionImageHash(cfg, scene, base, audioHash)
		} else if scene.IsBlender() {
			imageHash = BlenderImageHash(cfg, scene, base, audioHash)
		} else if imageHash, err = VideoImageHash(cfg, scene, base); err != nil {
			return nil, fail(emitter, scene.ID, fmt.Sprintf("render failed: %v", err), err)
		}
		clipHash := SceneClipHash(cfg, scene, base)
		// The size this scene's picture is drawn (or fitted) at; the video keeps the project's size.
		renderW, renderH, err := sceneRenderSize(cfg, scene)
		if err != nil {
			return nil, fail(emitter, scene.ID, fmt.Sprintf("render failed: %v", err), err)
		}
		animated := isAnimated(cfg, scene)
		var animateHash string
		var decision cache.Decision
		st.mu.Lock()
		if animated {
			animateHash = cache.AnimateHash(SceneAnimateParams(cfg, scene, base))
			decision = cache.DecideAnimated(manifest, onlyFilter, scene.ID, audioHash, imageHash, clipHash, animateHash, force)
		} else {
			decision = cache.DecideWithFilter(manifest, onlyFilter, scene.ID, audioHash, imageHash, clipHash, force)
		}
		st.mu.Unlock()
		if BlendMissing(base, scene) {
			// A built scene whose kept .blend is gone is rendered again, and its clip made again with it.
			decision.Phases[cache.PhaseRender], decision.Phases[cache.PhaseClip] = false, false
		}
		wavPath, pngPath, mp4Path := cache.ArtifactPaths(scene.ID)
		animRawPath, animPath := cache.AnimatePaths(scene.ID)
		if scene.Layer {
			// a layer is a transparent video laid over the video track (see trackstack.go): it is its own artifact and has no clip of its own
			ext, err := motion.OverlayExt()
			if err != nil {
				return nil, st.fail(scene.ID, fmt.Sprintf("layer failed: %v", err), err)
			}
			mp4Path = LayerPath(scene.ID, ext)
		}

		// Phases: TTS + Probe. A silent scene skips both entirely — no
		// subprocess and no events (phases that do not run are silent in
		// the stream) — and takes its duration from silence_seconds.
		var durationSeconds float64
		if scene.IsSilent() {
			durationSeconds = scene.SilenceDuration()
		} else {
			// Phase: TTS
			if decision.Phases[cache.PhaseTTS] {
				emitter.Skipped(scene.ID, "tts")
				keepInStore(store, emitter, scene.ID, audioHash, ".wav", joinDir(base, wavPath)) // a run before the store had it
			} else if !force && store.Get(audioHash, ".wav", joinDir(base, wavPath)) {
				// The same narration (text, voice, speed) was already made, by this scene before or by another one.
				emitter.Skipped(scene.ID, "tts")
			} else {
				emitter.PhaseStart(scene.ID, "tts")
				// Synthesize creates the output file itself (a Go-side
				// write), so it gets the project-resolved path; the event
				// artifact and manifest keep the project-relative one.
				if scene.HasLines() {
					// a scene spoken by lines of dialogue: each line with its voice, laid one after another (see lines.go)
					if _, _, err := synthesizeLines(ctx, cfg, scene, synthRunner, execRunner, ffmpegRunner, store, emitter, base, tmpDir, wavPath, force); err != nil {
						return nil, st.fail(scene.ID, fmt.Sprintf("tts failed: %v", err), err)
					}
				} else if err := tts.SynthesizeSpeaker(ctx, synthRunner, scene.TTSText, scene.SpeechSpeed(), cfg.VoiceFor(scene), cfg.SpeakerFor(scene), joinDir(base, wavPath)); err != nil {
					return nil, st.fail(scene.ID, fmt.Sprintf("tts failed: %v", err), err)
				}
				emitter.PhaseEnd(scene.ID, "tts", wavPath)
				keepInStore(store, emitter, scene.ID, audioHash, ".wav", joinDir(base, wavPath))
			}

			// Phase: Probe (always run; cheap, and clip generation always needs duration)
			emitter.PhaseStart(scene.ID, "probe")
			duration, err := probe.Duration(ctx, execRunner, wavPath)
			if err != nil {
				return nil, st.fail(scene.ID, fmt.Sprintf("probe failed: %v", err), err)
			}
			emitter.PhaseEnd(scene.ID, "probe", "")
			durationSeconds = duration.Seconds()
		}

		return &videoJob{idx: idx, scene: scene, audioHash: audioHash, imageHash: imageHash, clipHash: clipHash, animateHash: animateHash,
			renderW: renderW, renderH: renderH, animated: animated, decision: decision, durationSeconds: durationSeconds,
			wavPath: wavPath, pngPath: pngPath, mp4Path: mp4Path, animRawPath: animRawPath, animPath: animPath}, nil
	}
	// The card's work on a scene is two jobs: drawStage makes its picture and animateStage its video. One after another on the same card they are
	// gpuStage; with the phase plan (see gpuplan.go) each may run on a different card.
	drawStage := func(ctx context.Context, job *videoJob, renderEnv []string) error {
		scene, decision := job.scene, job.decision
		renderW, renderH, durationSeconds := job.renderW, job.renderH, job.durationSeconds
		pngPath := job.pngPath
		// Only a picture the diffusion program draws is worth keeping by its hash: a given picture, a clip or a motion
		// graphic is a cheap fit, not a render.
		drawn := scene.Image == "" && scene.Clip == "" && scene.DependsOn == "" && !scene.IsMotionGraphic() && !scene.IsBlender()
		// A scene that goes on from another waits for the animation it takes its first picture from.
		if scene.DependsOn != "" {
			select {
			case <-sceneDone[scene.DependsOn]:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		// Phase: Render. The picture is drawn under the lock of its key: the scene before this one may need it as the last frame of its clip (end_from) and draw it first.
		unlockPicture := func() {}
		if drawn {
			unlockPicture = lockPicture(job.imageHash)
		}
		if err := func() error {
			defer unlockPicture()
			if decision.Phases[cache.PhaseRender] {
				emitter.Skipped(scene.ID, "render")
				if drawn {
					keepInStore(store, emitter, scene.ID, job.imageHash, ".png", joinDir(base, pngPath)) // a run before the store had it
				}
			} else if drawn && !force && store.Get(job.imageHash, ".png", joinDir(base, pngPath)) {
				// The same picture (prompt, seed, model, size...) was already drawn, by this scene before or by another one.
				emitter.Skipped(scene.ID, "render")
			} else {
				need := renderBytes
				if scene.Image != "" || scene.Clip != "" || (scene.DependsOn != "" && scene.Refresh == "") || scene.IsMotionGraphic() {
					need = 0 // no model is loaded for a given picture or clip, a frame of another scene, or a motion graphic
				}
				if scene.IsBlender() {
					need = sched.Estimate(blenderBytes(base, scene)) // no model either, but Cycles needs memory of its own
				}
				release, err := st.reserve(ctx, need)
				if err != nil {
					return err
				}
				onCard := visibleGPU(renderEnv)
				emitter.PhaseStartOn(scene.ID, "render", onCard)
				renderLoadMs := 0 // what sd says it spent loading models in this phase (0: it did not say)
				if scene.Layer {
					// A layer: the page is played on a transparent background to the video the scene makes (job.mp4Path); its first frame is the picture.
					err = renderLayerScene(ctx, mo, execRunner, base, scene, width, height, cfg.Defaults.FPS, durationSeconds, job.mp4Path, pngPath)
				} else if scene.IsMotionGraphic() {
					// A motion graphic: the page is played to a video as long as the scene; its first
					// frame is the scene picture.
					err = renderMotionScene(ctx, mo, execRunner, base, scene, width, height, cfg.Defaults.FPS, durationSeconds, pngPath)
				} else if scene.IsBlender() {
					// A Blender scene: rendered on the card this stage holds (or the CPU) to a video as long as the scene.
					err = renderBlenderScene(ctx, execRunner, emitter, cfg, base, scene, width, height, cfg.Defaults.FPS, durationSeconds, renderEnv, pngPath)
				} else if scene.DependsOn != "" {
					// The scene goes on from another: its picture is a frame of that scene's animation, with the colours of the picture the chain started from.
					err = continueFromScene(ctx, execRunner, cfg, scene, pngPath)
					if err == nil {
						_, prevAnim := cache.AnimatePaths(scene.DependsOn)
						ageSame(base, prevAnim, pngPath)
					}
					if err == nil && scene.Refresh != "" {
						// The frame is refreshed with the reference of the cast before it is animated, so the face does not drift along the chain.
						renderLoadMs, err = refreshFrame(ctx, execRunner, emitter, cfg, scene, base, pngPath, renderEnv)
					}
					if err == nil {
						ageRewritten(base, pngPath, func() {
							if cerr := matchToChainStart(cfg, scene, base, pngPath); cerr != nil {
								emitter.Warn(scene.ID, fmt.Sprintf("the colours of the frame were not brought back to those of the chain's first picture: %v", cerr))
							}
						})
					}
				} else if scene.Clip != "" {
					// The scene's own clip: its first frame is the scene picture.
					err = fitSceneClipFrame(ctx, execRunner, scene, renderW, renderH, pngPath)
				} else if scene.Image != "" {
					// The scene's own picture: no diffusion, just fit it to the resolution.
					err = fitSceneImage(ctx, execRunner, scene, renderW, renderH, pngPath)
				} else {
					renderLoadMs, err = drawScenePicture(ctx, execRunner, emitter, cfg, scene, base, renderW, renderH, pngPath, renderEnv)
				}
				release()
				if err != nil {
					return st.fail(scene.ID, fmt.Sprintf("render failed: %v", err), err)
				}
				emitter.PhaseEndLoadOn(scene.ID, "render", pngPath, renderLoadMs, onCard)
				if drawn {
					// before the store keeps it: the stored picture carries its recipe
					ageRewritten(base, pngPath, func() { stampPicture(emitter, cfg, scene, base, pngPath) })
					keepInStore(store, emitter, scene.ID, job.imageHash, ".png", joinDir(base, pngPath))
				}
			}

			return nil
		}(); err != nil {
			return err
		}
		return nil
	}
	animateStage := func(ctx context.Context, job *videoJob, renderEnv []string) error {
		scene, decision, animated := job.scene, job.decision, job.animated
		pngPath, animRawPath, animPath := job.pngPath, job.animRawPath, job.animPath

		// Phase: Animate (animated scenes only): Wan turns the rendered image
		// into a short ping-pong clip. A failure stops the run: there is no
		// silent fallback to the still image.
		if animated {
			if decision.Phases[cache.PhaseAnimate] {
				emitter.Skipped(scene.ID, "animate")
			} else {
				animScene := scene
				if scene.EndFrom != "" {
					// the clip ends on the picture of a later scene: draw it now (the scene will find it in the store and not draw it again)
					endPNG, err := ensureKeyframe(ctx, st, store, emitter, execRunner, cfg, base, scene.EndFrom, renderBytes, renderEnv)
					if err != nil {
						return st.fail(scene.ID, fmt.Sprintf("render failed: the picture the clip ends on (scene %q): %v", scene.EndFrom, err), err)
					}
					// sources/<name> with a path that climbs out of sources/ is the picture in cache/: it is only the input of the engine, not a file the person gave
					animScene.EndImage = path.Join("..", endPNG)
				}
				// The person's own photo first, so that it is the one a refusal names; then what the engine is given.
				if scene.Image != "" {
					own := filepath.Join(config.SourcesSubdir, scene.Image)
					if _, err := ageFiles(ctx, base, own); err != nil {
						return st.fail(scene.ID, fmt.Sprintf("animate failed: %v", err), err)
					}
					ageSame(base, own, pngPath)
				}
				animInputs := append(animate.Sources(animScene), pngPath)
				cleared, err := ageFiles(ctx, base, animInputs...)
				if err != nil {
					return st.fail(scene.ID, fmt.Sprintf("animate failed: %v", err), err)
				}
				release, err := st.reserve(ctx, animateBytes)
				if err != nil {
					return err
				}
				onCard := visibleGPU(renderEnv)
				emitter.PhaseStartOn(scene.ID, "animate", onCard)
				var animateLoadMs int
				animateLoadMs, err = animate.Run(ctx, execRunner, animate.Params{
					Scene:    animScene,
					Defaults: cfg.Defaults,
					Seed:     scene.ResolvedSeed(),
					Image:    pngPath,
					RawPath:  animRawPath,
					OutPath:  animPath,
					Dir:      base,
					Cleared:  cleared,
				}, renderEnv)
				release()
				if err != nil {
					return st.fail(scene.ID, fmt.Sprintf("animate failed: %v", err), err)
				}
				emitter.PhaseEndLoadOn(scene.ID, "animate", animPath, animateLoadMs, onCard)
				ageProduced(cleared, base, animPath, animInputs...)
				ageRewritten(base, animPath, func() { stampClip(ctx, execRunner, emitter, cfg, scene, base, animPath) })
			}
		}

		if animated {
			if err := keepAnimation(base, scene.ID, animPath); err != nil {
				emitter.Warn(scene.ID, fmt.Sprintf("cannot keep the animation: %v", err))
			}
		}
		if done, ok := sceneDone[scene.ID]; ok {
			close(done) // the scenes that go on from this one may start
		}
		return nil
	}
	gpuStage := func(ctx context.Context, job *videoJob, renderEnv []string) error {
		if err := drawStage(ctx, job, renderEnv); err != nil {
			return err
		}
		return animateStage(ctx, job, renderEnv)
	}
	finishStage := func(ctx context.Context, job *videoJob) error {
		scene, idx, decision, animated := job.scene, job.idx, job.decision, job.animated
		audioHash, imageHash, clipHash, animateHash := job.audioHash, job.imageHash, job.clipHash, job.animateHash
		renderW, renderH, durationSeconds := job.renderW, job.renderH, job.durationSeconds
		wavPath, pngPath, mp4Path, animRawPath, animPath := job.wavPath, job.pngPath, job.mp4Path, job.animRawPath, job.animPath
		// Phase: Clip (mux rendered image + synthesized audio into a timed clip). A layer has none: its transparent video is what it makes.
		if scene.Layer {
			// nothing to build
		} else if decision.Phases[cache.PhaseClip] {
			emitter.Skipped(scene.ID, "clip")
		} else {
			emitter.PhaseStart(scene.ID, "clip")
			clipScene := assemble.Scene{
				ID:              scene.ID,
				ImagePath:       pngPath,
				AudioPath:       wavPath,
				Duration:        durationSeconds,
				MotionType:      scene.MotionType(),
				MotionIntensity: scene.MotionIntensity(),
				Grain:           scene.LookGrain(),
				WhiteBalance:    scene.LookWhiteBalance(),
				Seed:            scene.ResolvedSeed(),
				Silent:          scene.IsSilent(),
				Width:           width,
				Height:          height,
				SourceWidth:     renderW,
				SourceHeight:    renderH,
			}
			if animated {
				clipScene.AnimatedPath = animPath
				clipScene.AnimatedDuration = animatedDuration(cfg.Defaults.Animate, scene)
				clipScene.AnimatedHold = scene.PlaysForward(cfg.Defaults.Animate.ForScene(scene))
				if cfg.Defaults.Animate.ModelAudio && scene.Clip == "" && !scene.IsMotionGraphic() && !scene.ClipTrimmed() {
					clipScene.AmbientPath = animate.AmbientPath(animRawPath)
					clipScene.AmbientSpeech = cfg.Defaults.Animate.ModelAudioSpeech
					if scene.HasOffscreenLines() {
						// a voice that is not on screen goes over the model's audio (see offscreen.go)
						mixed, err := mixOffscreen(ctx, scene, clipScene.AmbientPath, durationSeconds, synthRunner, execRunner, ffmpegRunner, store, emitter, base, tmpDir, force)
						if err != nil {
							return st.fail(scene.ID, fmt.Sprintf("clip failed: %v", err), err)
						}
						clipScene.AmbientPath = mixed
					}
				}
			}
			if scene.Clip != "" {
				own := filepath.Join(config.SourcesSubdir, scene.Clip)
				length, err := probe.Duration(ctx, execRunner, own)
				if err != nil {
					return st.fail(scene.ID, fmt.Sprintf("probe failed: cannot read the clip %s: %v", scene.Clip, err), err)
				}
				clipScene.AnimatedPath = own
				clipScene.AnimatedDuration = length.Seconds()
				if scene.ClipAudio {
					// the clip's own sound, which a scene drops unless it asks for it, goes under the scene (and under the song, in the mix)
					if _, err := probe.SampleRate(ctx, execRunner, own); err != nil {
						emitter.WarnAs(scene.ID, warnClipWithoutSound, map[string]any{"clip": scene.Clip}, fmt.Sprintf("clip_audio: the clip %s has no sound: the scene stays silent", scene.Clip))
					} else {
						wav := path.Join(cache.Dir, fmt.Sprintf("scene_%s.clipaudio.wav", scene.ID))
						if _, err := execRunner.Run(ctx, "ffmpeg", assemble.BuildClipAudioArgs(own, scene.ResolvedClipStart(), durationSeconds, wav)); err != nil {
							return st.fail(scene.ID, fmt.Sprintf("clip failed: cannot take the sound of %s: %v", scene.Clip, err), err)
						}
						clipScene.AmbientPath = wav
					}
				}
			}
			if scene.IsMotionGraphic() {
				// The page was drawn as long as the scene: it plays at its own speed.
				clipScene.AnimatedPath = MotionPath(scene.ID)
				clipScene.AnimatedDuration = durationSeconds
			}
			if scene.IsBlender() {
				// The render was made as long as the scene: it plays at its own speed.
				clipScene.AnimatedPath = BlenderPath(scene.ID)
				clipScene.AnimatedDuration = durationSeconds
			}
			if clipScene.AnimatedPath != "" {
				clipScene.AnimatedSpeed = clipSpeedKey(scene)
				if scene.IsMotionGraphic() || scene.IsBlender() {
					clipScene.AnimatedSpeed = 1
				}
			}
			if o := scene.Overlay; o != nil {
				start, end := overlayWindow(*o, durationSeconds)
				if start >= end-0.05 {
					emitter.WarnAs(scene.ID, warnOverlayOutsideClip, map[string]any{"start_seconds": start, "scene_seconds": durationSeconds},
						fmt.Sprintf("the overlay starts at %.2f s but the scene lasts %.2f s: it is not drawn", start, durationSeconds))
				} else {
					ext, err := motion.OverlayExt()
					if err != nil {
						return st.fail(scene.ID, fmt.Sprintf("clip failed: %v", err), err)
					}
					ovPath := OverlayVideoPath(scene.ID, ext)
					if err := mo.renderPage(ctx, base, scene.ID, true, width, height, cfg.Defaults.FPS, end-start, ovPath); err != nil {
						return st.fail(scene.ID, fmt.Sprintf("clip failed: cannot draw the overlay: %v", err), err)
					}
					clipScene.OverlayPath, clipScene.OverlayStart, clipScene.OverlayEnd = ovPath, start, end
				}
			}
			if scene.ClipTrimmed() && clipScene.AnimatedPath != "" {
				// Only part of the video: an own clip counts from the start of the file; an animation,
				// from the start of its forward half (the file is the ping-pong, twice that long, unless the
				// animation plays forward only: then the file is that half and nothing else).
				source, total, label := clipScene.AnimatedPath, clipScene.AnimatedDuration, scene.Clip
				if scene.Clip == "" {
					label = "the animation"
					if !clipScene.AnimatedHold {
						total /= 2
					}
				}
				start, end := scene.ResolvedClipStart(), total
				if scene.ClipEnd != nil {
					end = *scene.ClipEnd
				}
				if start >= total || end > total+0.05 {
					return st.fail(scene.ID, fmt.Sprintf("clip failed: the part %.2f-%.2f s is beyond the end of %s, which lasts %.2f s", start, end, label, total))
				}
				cut := path.Join(cache.Dir, fmt.Sprintf("scene_%s.cut.mp4", scene.ID))
				if _, err := execRunner.Run(ctx, "ffmpeg", assemble.BuildCutArgs(source, start, end-start, cut)); err != nil {
					return st.fail(scene.ID, fmt.Sprintf("clip failed: cannot cut the part of %s: %v", label, err), err)
				}
				clipScene.AnimatedPath = cut
				clipScene.AnimatedDuration = end - start
			}
			if stderr, err := assemble.GenerateClip(ctx, ffmpegRunner, clipScene, cfg.Defaults.FPS, mp4Path); err != nil {
				return st.fail(scene.ID, fmt.Sprintf("clip failed: %v (stderr: %s)", err, stderr))
			}
			emitter.PhaseEnd(scene.ID, "clip", mp4Path)
			// the scene's video shows who is in its animation, or in its picture
			shown := pngPath
			if animated {
				shown = animPath
			}
			if scene.Clip == "" {
				ageSame(base, shown, mp4Path)
			}
			ageRewritten(base, mp4Path, func() { stampClip(ctx, execRunner, emitter, cfg, scene, base, mp4Path) })
		}
		if !scene.Layer {
			if err := keepClip(base, scene.ID, mp4Path); err != nil {
				emitter.Warn(scene.ID, fmt.Sprintf("cannot keep the clip: %v", err))
			}
		}
		// The optional, experimental lip sync: the video joins the re-synced clip when the scene asks for it and it could be made (the kept clip and the cache entry
		// stay the plain one, so turning the flag off gives it back without redrawing anything).
		joined := lipsyncStage.apply(ctx, idx, scene, mp4Path, durationSeconds)
		// The optional colour grade: the clip the video joins (the plain or the re-synced one) is brought down in saturation when its skin is too colourful.
		joined = gradeStage.apply(ctx, scene, joined)

		entry := cache.SceneEntry{
			AudioHash: audioHash,
			ImageHash: imageHash,
			ClipHash:  clipHash,
			WavPath:   wavPath,
			PngPath:   pngPath,
			Mp4Path:   mp4Path,
		}
		if animated {
			entry.AnimateHash = animateHash
			entry.AnimPath = animPath
		}
		// A scene --only leaves out is assumed to have its artifacts from an earlier run, so its
		// entry stays as that run left it: recording the current hashes would make a later run
		// treat as cached a scene that was never produced, or was produced from an older prompt.
		if onlyFilter.ShouldProcess(scene.ID) {
			st.mu.Lock()
			manifest.UpdateEntry(scene.ID, entry)
			// Saved scene by scene, not only at the end: a run that is interrupted (a cancel, the
			// server restarting, a failure in a later scene) keeps what it already made.
			if err := cache.SaveManifest(joinDir(base, cache.ManifestPath()), manifest); err != nil {
				emitter.Warn(scene.ID, fmt.Sprintf("cannot save cache manifest: %v", err))
			}
			st.mu.Unlock()
		}
		// The concat demuxer resolves relative paths in the list file
		// against the list file's own directory (tmp/), not the cwd, so
		// list entries must be absolute to avoid a doubled "tmp/" prefix.
		absMp4Path, err := filepath.Abs(joinDir(base, joined))
		if err != nil {
			return st.fail(scene.ID, fmt.Sprintf("cannot resolve absolute path for %s: %v", joined, err), err)
		}
		clipPathBy[idx] = absMp4Path
		clipLenBy[idx] = durationSeconds
		return nil
	}
	sequential := func(ctx context.Context, idx int, scene config.Scene, renderEnv []string) error {
		job, err := prepare(ctx, idx, scene)
		if err != nil {
			return err
		}
		if err := gpuStage(ctx, job, renderEnv); err != nil {
			return err
		}
		return finishStage(ctx, job)
	}
	switch reason := overlapBlocker(cfg, gpus); {
	case len(animateCards) > 0:
		// the phase plan: a picture and a video are two jobs, and each card takes the ones it can run (see runPhases)
		if overlap > 0 {
			emitter.Warn("_global", "overlap ignored: the cards share the pictures and the videos")
		}
		animating := make(map[string]bool, len(animateCards))
		for _, c := range animateCards {
			animating[c] = true
		}
		err = runPhases(ctx, phaseScenes(cfg), gpus, animating, renderEnv,
			func(ctx context.Context, idx int) (*videoJob, error) { return prepare(ctx, idx, cfg.Scenes[idx]) },
			drawStage, animateStage, finishStage)
	case overlap > 0 && reason == "":
		err = runStaged(ctx, len(cfg.Scenes), overlap, renderEnv,
			func(ctx context.Context, idx int) (*videoJob, error) { return prepare(ctx, idx, cfg.Scenes[idx]) },
			gpuStage, finishStage)
	default:
		if overlap > 0 {
			emitter.Warn("_global", "overlap ignored: "+reason)
		}
		err = runScenes(ctx, cfg.Scenes, gpus, renderEnv, sequential)
	}
	if err != nil {
		return "", st.runError(err)
	}
	if err != nil {
		return "", st.runError(err)
	}
	clipPaths := clipPathBy
	gradeStage.finish()
	pruneKeptClips(base, cfg.Scenes)
	PruneLeftovers(base, cfg.Scenes)

	if err := cache.SaveManifest(joinDir(base, cache.ManifestPath()), manifest); err != nil {
		emitter.Warn("_global", fmt.Sprintf("cannot save cache manifest: %v", err))
	}

	// A project with a video track draws its scenes as layers over it: the items of the track are built, joined, and the scenes laid over the
	// result (the `track` and `stack` phases) instead of being concatenated.
	if cfg.HasVideoTrack() {
		stacked := cfg.Output.File
		if cfg.BGM != nil {
			stacked = filepath.Join(tmpDir, "video_nobgm.mp4")
		}
		hashes := make([]string, len(cfg.Scenes))
		for i, sc := range cfg.Scenes {
			e := manifest.Scenes[sc.ID]
			if sc.Layer {
				hashes[i] = e.ImageHash
			} else {
				hashes[i] = e.ClipHash
			}
		}
		if err := buildTrackAndStack(ctx, trackStackInput{cfg: cfg, emitter: emitter, run: execRunner, manifest: manifest, force: force, base: base,
			width: width, height: height, clipPaths: clipPaths, clipLens: clipLenBy, join: joinClips(cfg, clipPaths, clipLenBy, emitter), layerHash: hashes, out: stacked}); err != nil {
			return "", err
		}
		if err := cache.SaveManifest(joinDir(base, cache.ManifestPath()), manifest); err != nil {
			emitter.Warn("_global", fmt.Sprintf("cannot save cache manifest: %v", err))
		}
		if cfg.BGM != nil {
			env := renderEnv
			if len(gpus) > 1 {
				env = []string{"CUDA_VISIBLE_DEVICES=" + gpus[0]}
			}
			if err := mixBGM(ctx, cfg, emitter, execRunner, ffmpegRunner, manifest, force, env, base, stacked, cfg.Output.File); err != nil {
				return "", err
			}
		}
		if err := burnSubtitles(ctx, cfg, emitter, ffmpegRunner, base, tmpDir); err != nil {
			return "", err
		}
		return cfg.Output.File, nil
	}

	// --- Final concat ---
	emitter.PhaseStart("_global", "concat")
	join := joinClips(cfg, clipPaths, clipLenBy, emitter)
	renderShaderJoins(ctx, cfg, join, ffmpegRunner, base, tmpDir, emitter)
	fades := assemble.HasFades(join)
	if !fades {
		if _, err := assemble.WriteConcatList(joinDir(base, tmpDir), clipPaths); err != nil {
			return "", fail(emitter, "_global", fmt.Sprintf("concat failed: %v", err), err)
		}
	}
	// The list is written through the Go-side path (joined with the project
	// directory), but ffmpeg runs with the project directory as its cwd, so
	// it must be given the project-relative path.
	listFile := filepath.Join(tmpDir, "concat_list.txt")
	// With background music the joined video is an intermediate; the mix writes the final file.
	joined := cfg.Output.File
	if cfg.BGM != nil {
		joined = filepath.Join(tmpDir, "video_nobgm.mp4")
	}
	if fades {
		if stderr, err := assemble.JoinWithFades(ctx, ffmpegRunner, join, cfg.Defaults.FPS, joined); err != nil {
			return "", fail(emitter, "_global", fmt.Sprintf("concat failed: %v (stderr: %s)", err, stderr))
		}
	} else if stderr, err := assemble.ConcatClips(ctx, ffmpegRunner, listFile, joined); err != nil {
		return "", fail(emitter, "_global", fmt.Sprintf("concat failed: %v (stderr: %s)", err, stderr))
	}
	emitter.PhaseEnd("_global", "concat", joined)

	if cfg.BGM != nil {
		env := renderEnv
		if len(gpus) > 1 {
			env = []string{"CUDA_VISIBLE_DEVICES=" + gpus[0]}
		}
		if err := mixBGM(ctx, cfg, emitter, execRunner, ffmpegRunner, manifest, force, env, base, joined, cfg.Output.File); err != nil {
			return "", err
		}
	}
	if err := burnSubtitles(ctx, cfg, emitter, ffmpegRunner, base, tmpDir); err != nil {
		return "", err
	}

	return cfg.Output.File, nil
}

// runImages drives the images-mode pipeline: render (× variants, strictly
// sequential) → per-scene export, then the global manifest write and
// optional contact sheet. It returns the final artifact path for the
// pipeline_end event. base is the project directory for Go-side file
// access; manifest entries, subprocess arguments and event artifacts stay
// project-relative.
func runImages(ctx context.Context, cfg *config.Config, emitter *events.Emitter, execRunner runner.CommandRunner, manifest *cache.Manifest, onlyFilter cache.OnlyFilter, force bool, renderEnv []string, rng func() int64, base string, gpus []string, budget *sched.Budget) (string, error) {
	exportDir := cfg.ExportDir()
	if _, _, err := render.ParseResolution(cfg.Defaults.Resolution); err != nil {
		return "", fail(emitter, "", fmt.Sprintf("render failed: %v", err), err)
	}

	st := &runState{emitter: emitter, manifest: manifest, budget: budget}
	renderBytes := sched.Estimate(renderFootprint(cfg, base))

	// Random seeds are drawn here, in project order, before any scene starts,
	// so the same random source gives the same seeds however the scenes are
	// scheduled.
	seedsBy := make([][]int64, len(cfg.Scenes))
	for i, scene := range cfg.Scenes {
		if onlyFilter.ShouldProcess(scene.ID) {
			seedsBy[i] = render.VariantSeeds(scene, scene.EffectiveVariants(), rng)
		}
	}
	entriesBy := make([][]export.Entry, len(cfg.Scenes))

	err := runScenes(ctx, cfg.Scenes, gpus, renderEnv, func(ctx context.Context, idx int, scene config.Scene, renderEnv []string) error {
		if !onlyFilter.ShouldProcess(scene.ID) {
			return nil
		}
		n := scene.EffectiveVariants()
		seeds := seedsBy[idx]
		// An edit keeps the shape of its picture: a portrait photo is not cropped to the project's landscape.
		scene = withEditSize(ctx, execRunner, cfg, scene)
		sceneW, sceneH, err := sceneRenderSize(cfg, scene)
		if err != nil {
			return fail(emitter, scene.ID, fmt.Sprintf("render failed: %v", err), err)
		}

		keys := make([]string, n)
		pngs := make([]string, n)
		hashes := make([]string, n)
		toRender := make([]bool, n)
		// madeAt is the size a picture was made at when it is not the one asked for (the card ran out of memory).
		madeAt := make([][2]int, n)
		allCached := true
		for i := 0; i < n; i++ {
			keys[i] = cache.VariantKey(scene.ID, n, i)
			_, pngs[i], _ = cache.ArtifactPaths(keys[i])
			ip, err := SceneImageParamsAt(cfg, scene, seeds[i], i, base)
			if err != nil {
				return fail(emitter, scene.ID, fmt.Sprintf("render failed: %v", err), err)
			}
			hashes[i] = cache.ImageHash(ip)
			st.mu.Lock()
			toRender[i] = !cache.DecideImages(manifest, keys[i], hashes[i], force)
			st.mu.Unlock()
			if toRender[i] {
				allCached = false
			}
		}

		// Phase: Render (one event pair per scene, covering all variants)
		if allCached {
			emitter.Skipped(scene.ID, "render")
		} else {
			release, err := st.reserve(ctx, renderBytes)
			if err != nil {
				return err
			}
			emitter.PhaseStart(scene.ID, "render")
			drawnFrom := render.Inputs(scene)
			cleared, err := ageFiles(ctx, base, drawnFrom...)
			if err != nil {
				release()
				return st.fail(scene.ID, fmt.Sprintf("render failed: %v", err), err)
			}
			if scene.InitImage != "" {
				if err := fitInitImage(ctx, execRunner, scene, sceneW, sceneH, keepsReferenceWhole(cfg)); err != nil {
					release()
					return st.fail(scene.ID, fmt.Sprintf("render failed: %v", err), err)
				}
			}
			loadMs := 0
			for i := 0; i < n; i++ {
				if !toRender[i] {
					continue
				}
				res, err := render.RunVariant(ctx, execRunner, scene, cfg.Defaults, i, seeds[i], pngs[i], renderEnv, cleared)
				loadMs += res.LoadMs
				if err != nil {
					release()
					return st.fail(scene.ID, fmt.Sprintf("render failed: %v", err), err)
				}
				if note := render.ShrunkNote(scene.EffectiveRender(cfg.Defaults).Resolution, res); note != "" {
					emitter.Warn(scene.ID, note)
					if w, h, perr := render.ParseResolution(res.Resolution); perr == nil {
						madeAt[i] = [2]int{w, h}
					}
				}
				ageProduced(cleared, base, pngs[i], drawnFrom...)
				ageRewritten(base, pngs[i], func() { stampPictureAt(emitter, cfg, scene, seeds[i], i, base, pngs[i]) })
			}
			release()
			emitter.PhaseEndLoad(scene.ID, "render", pngs[n-1], loadMs)
		}

		st.mu.Lock()
		for i := 0; i < n; i++ {
			entry := manifest.Scenes[keys[i]]
			entry.ImageHash = hashes[i]
			entry.PngPath = pngs[i]
			manifest.UpdateEntry(keys[i], entry)
		}
		st.mu.Unlock()

		// Phase: Export (copy this scene's PNGs into out/<project>/)
		emitter.PhaseStart(scene.ID, "export")
		items := make([]export.Item, 0, n)
		for i := 0; i < n; i++ {
			file := path.Join(exportDir, config.VariantPNGName(scene.ID, n, i))
			resolution := [2]int{sceneW, sceneH}
			if madeAt[i] != ([2]int{}) {
				resolution = madeAt[i]
			}
			items = append(items, export.Item{
				Src: joinDir(base, pngs[i]),
				Dst: joinDir(base, file),
				Entry: export.Entry{
					SceneID:        scene.ID,
					Variant:        i,
					EffectiveSeed:  seeds[i],
					Prompt:         render.ComposePositive(cfg.Defaults.SubjectPrompt, scene.Prompt),
					NegativePrompt: render.ComposeNegative(scene.NegativePrompt, cfg.Defaults.NegativePrompt),
					Model:          cfg.Defaults.Model,
					ModelSet:       cfg.Defaults.ModelSet,
					Resolution:     resolution,
					Sampler:        cfg.Defaults.Sampler,
					Steps:          scene.EffectiveRender(cfg.Defaults).Steps,
					File:           file,
					InitImage:      scene.InitImage,
					Strength:       initStrength(scene),
				},
			})
		}
		if err := export.CopyItems(items); err != nil {
			return st.fail(scene.ID, fmt.Sprintf("export failed: %v", err), err)
		}
		for _, it := range items {
			entriesBy[idx] = append(entriesBy[idx], it.Entry)
		}
		emitter.PhaseEnd(scene.ID, "export", items[n-1].Entry.File)
		return nil
	})
	if err != nil {
		return "", st.runError(err)
	}
	// Assemble in project order, whatever order the scenes finished in.
	var entries []export.Entry
	var exportedPNGs []string
	for _, es := range entriesBy {
		for _, e := range es {
			entries = append(entries, e)
			exportedPNGs = append(exportedPNGs, e.File)
		}
	}

	if err := cache.SaveManifest(joinDir(base, cache.ManifestPath()), manifest); err != nil {
		emitter.Warn("_global", fmt.Sprintf("cannot save cache manifest: %v", err))
	}

	// Global export step: mandatory manifest.json, optional contact sheet.
	emitter.PhaseStart("_global", "export")
	manifestPath := path.Join(exportDir, "manifest.json")
	m := export.Manifest{
		Project:     cfg.Project,
		Mode:        "images",
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Images:      entries,
	}
	if err := export.WriteManifest(joinDir(base, manifestPath), m); err != nil {
		return "", fail(emitter, "_global", fmt.Sprintf("export failed: %v", err), err)
	}
	if cfg.Output.ContactSheet {
		if err := export.ContactSheet(ctx, execRunner, exportedPNGs, path.Join(exportDir, "contact_sheet.png")); err != nil {
			return "", fail(emitter, "_global", fmt.Sprintf("%v", err), err)
		}
	}
	emitter.PhaseEnd("_global", "export", manifestPath)

	return manifestPath, nil
}

// newArtifactStore is the store of the artifacts of a video project by the hash of their inputs: `cache/store/` of the
// project, so it goes with the rest of the cache (and lasts as long as the manifest does: across runs). Its size limit comes from VERITMO_STORE_MB (default 2048; 0 turns it off).
func newArtifactStore(base string) *cache.Store {
	limit, ok := cache.StoreMaxBytes(legacyname.Getenv("STORE_MB"))
	if !ok {
		return nil
	}
	return &cache.Store{Dir: joinDir(base, filepath.Join(cache.Dir, "store")), MaxBytes: limit}
}

// keepInStore puts the artifact of a phase in the store under the hash of its inputs, when it is not there yet. A
// store that cannot be written only warns: it is an optimisation, never a reason to stop a run.
func keepInStore(store *cache.Store, emitter *events.Emitter, sceneID, hash, ext, path string) {
	if store == nil || store.Has(hash, ext) {
		return
	}
	if err := store.Put(hash, ext, path); err != nil {
		emitter.Warn(sceneID, fmt.Sprintf("cannot keep the artifact in the store: %v", err))
	}
}

// VideoImageHash is the cache key of a video scene's picture: the generation
// inputs, or for a scene with its own picture the content of the file and the
// resolution it is fitted to. base is the project directory.
func VideoImageHash(cfg *config.Config, scene config.Scene, base string) (string, error) {
	if scene.DependsOn != "" {
		return continuationImageHash(cfg, scene, base)
	}
	if scene.Clip != "" {
		sha, err := cache.FileSHA256(joinDir(base, filepath.Join(config.SourcesSubdir, scene.Clip)))
		if err != nil {
			return "", fmt.Errorf("cannot read the clip %s: %w", scene.Clip, err)
		}
		return cache.ImageHash(cache.ImageParams{Resolution: scene.EffectiveRender(cfg.Defaults).Resolution, SourceImage: "clip:" + sha + clipTrimKey(scene)}), nil
	}
	if scene.Image == "" {
		view, drawn := cfg.RetouchView(scene) // a scene that redraws a reference is drawn by the editing model, from the reference
		p, err := SceneImageParamsAt(view, drawn, scene.ResolvedSeed(), 0, base)
		if err != nil {
			return "", err
		}
		return cache.ImageHash(p), nil
	}
	sha, err := cache.FileSHA256(joinDir(base, filepath.Join(config.SourcesSubdir, scene.Image)))
	if err != nil {
		return "", fmt.Errorf("cannot read the image %s: %w", scene.Image, err)
	}
	return cache.ImageHash(cache.ImageParams{Resolution: scene.EffectiveRender(cfg.Defaults).Resolution, SourceImage: sha}), nil
}

// continuationImageHash is the key of the picture of a scene that goes on from another (depends_on): that scene's own picture and animation, and the
// frame taken from it, so a change in anything the first clip was made from makes this one again.
func continuationImageHash(cfg *config.Config, scene config.Scene, base string) (string, error) {
	prev, _, ok := cfg.SceneByID(scene.DependsOn)
	if !ok {
		return "", fmt.Errorf("scene %q depends on %q, which is not a scene", scene.ID, scene.DependsOn)
	}
	if cfg.Defaults.Animate == nil {
		return "", fmt.Errorf("scene %q depends on %q but the project has no animation engine", scene.ID, scene.DependsOn)
	}
	ph, err := VideoImageHash(cfg, prev, base)
	if err != nil {
		return "", err
	}
	ah := cache.AnimateHash(SceneAnimateParams(cfg, prev, base))
	src := fmt.Sprintf("depends_on:%s:%s:frame%d:%s", ph, ah, cfg.ContinuationFrame(prev), continuationColourStep)
	if scene.Refresh != "" {
		// refreshed: the key also follows the reference, the editing model, its steps and size, the strength and the prompt
		view, drawn := cfg.RefreshView(scene, "")
		rp, err := SceneImageParamsAt(view, drawn, scene.ResolvedSeed(), 0, base)
		if err != nil {
			return "", err
		}
		src += ":refresh:" + cache.ImageHash(rp)
	}
	return cache.ImageHash(cache.ImageParams{Resolution: scene.EffectiveRender(cfg.Defaults).Resolution, SourceImage: src}), nil
}

// drawScenePicture draws the picture of a scene that draws its own: with the diffusion model from the prompt, or, for a scene that redraws a reference, with
// the editing model from that picture. It returns what sd says it spent loading models.
func drawScenePicture(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, scene config.Scene, base string, renderW, renderH int, pngPath string, renderEnv []string) (loadMs int, err error) {
	drawCfg, drawn := cfg.RetouchView(scene) // a scene that redraws a reference: the editing model, from the reference
	if drawn.Retouch != "" {
		// the view left it as it was (no defaults.retouch): the picture is drawn without the reference. Validation refuses it; this is for a project that skipped it
		emitter.Warn(scene.ID, fmt.Sprintf("retouch %q is ignored: the project has no defaults.retouch, so the scene is drawn from its prompt alone", drawn.Retouch))
	}
	drawnFrom := render.Inputs(drawn)
	cleared, err := ageFiles(ctx, base, drawnFrom...)
	if err != nil {
		return 0, err
	}
	if drawn.InitImage != "" {
		w, h := renderW, renderH
		if keepsReferenceWhole(drawCfg) {
			// the reference is kept whole, at most as big as the editing model draws (defaults.retouch.resolution), not as the scene
			if dw, dh, perr := render.ParseResolution(drawn.EffectiveRender(drawCfg.Defaults).Resolution); perr == nil {
				w, h = dw, dh
			}
		}
		if err = fitInitImage(ctx, r, drawn, w, h, keepsReferenceWhole(drawCfg)); err != nil {
			return 0, err
		}
	}
	res, err := render.RunVariant(ctx, r, drawn, drawCfg.Defaults, 0, scene.ResolvedSeed(), pngPath, renderEnv, cleared)
	if err != nil {
		return res.LoadMs, err
	}
	ageProduced(cleared, base, pngPath, drawnFrom...)
	if note := render.ShrunkNote(drawn.EffectiveRender(drawCfg.Defaults).Resolution, res); note != "" {
		emitter.Warn(scene.ID, note)
	}
	return res.LoadMs, nil
}

// pictureLocks serialize the drawing of one picture (by its key): the scene whose clip ends on a later scene's picture draws it first, and the later scene,
// possibly on another card at the same time, must not draw it too and write the same file.
var pictureLocks sync.Map

// lockPicture takes the lock of the picture with that key and returns the function that frees it.
func lockPicture(key string) func() {
	m, _ := pictureLocks.LoadOrStore(key, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ensureKeyframe makes sure the picture of the scene a clip ends on is drawn, and returns where it is (relative to the project): from the store when the
// same picture was drawn before, else drawn now with the model that scene is drawn with and kept by its key, so the scene itself finds it and skips its own render.
func ensureKeyframe(ctx context.Context, st *runState, store *cache.Store, emitter *events.Emitter, r runner.CommandRunner, cfg *config.Config, base, id string, renderBytes int64, renderEnv []string) (string, error) {
	target, _, ok := cfg.SceneByID(id)
	if !ok {
		return "", fmt.Errorf("it is not a scene of the project")
	}
	hash, err := VideoImageHash(cfg, target, base)
	if err != nil {
		return "", err
	}
	_, png, _ := cache.ArtifactPaths(target.ID)
	defer lockPicture(hash)()
	if store.Get(hash, ".png", joinDir(base, png)) {
		return png, nil
	}
	w, h, err := sceneRenderSize(cfg, target)
	if err != nil {
		return "", err
	}
	release, err := st.reserve(ctx, renderBytes)
	if err != nil {
		return "", err
	}
	emitter.PhaseStart(target.ID, "render")
	loadMs, err := drawScenePicture(ctx, r, emitter, cfg, target, base, w, h, png, renderEnv)
	release()
	if err != nil {
		return "", err
	}
	emitter.PhaseEndLoad(target.ID, "render", png, loadMs)
	keepInStore(store, emitter, target.ID, hash, ".png", joinDir(base, png))
	return png, nil
}

// refreshFrame refreshes the picture of a chained scene (the frame it goes on from, already at pngPath) with the editing model: the frame is what the model
// draws from, lightly (defaults.retouch.refresh_strength), and the reference of the cast says who is in it, so the face is brought back to the reference without
// changing the pose or the place; the result replaces the frame. It returns what sd says it spent loading models.
func refreshFrame(ctx context.Context, r runner.CommandRunner, emitter *events.Emitter, cfg *config.Config, scene config.Scene, base, pngPath string, env []string) (int, error) {
	frame, out := cache.RefreshPaths(scene.ID)
	view, drawn := cfg.RefreshView(scene, frame)
	w, h, err := render.ParseResolution(drawn.EffectiveRender(view.Defaults).Resolution)
	if err != nil {
		return 0, err
	}
	if _, err := r.Run(ctx, "ffmpeg", assemble.BuildFitImageArgs(pngPath, w, h, frame)); err != nil {
		return 0, fmt.Errorf("scene %q: cannot fit the frame to refresh: %w", scene.ID, err)
	}
	ageSame(base, pngPath, frame)
	drawnFrom := render.Inputs(drawn)
	cleared, err := ageFiles(ctx, base, drawnFrom...)
	if err != nil {
		return 0, err
	}
	if err := fitInitImage(ctx, r, drawn, w, h, keepsReferenceWhole(view)); err != nil { // the reference, fitted (whole for Ideogram)
		return 0, err
	}
	res, err := render.RunVariant(ctx, r, drawn, view.Defaults, 0, scene.ResolvedSeed(), out, env, cleared)
	if err != nil {
		return res.LoadMs, fmt.Errorf("refreshing the frame: %w", err)
	}
	if note := render.ShrunkNote(drawn.EffectiveRender(view.Defaults).Resolution, res); note != "" {
		emitter.Warn(scene.ID, note)
	}
	if err := os.Rename(joinDir(base, out), joinDir(base, pngPath)); err != nil {
		return res.LoadMs, fmt.Errorf("replacing the frame with the refreshed one: %w", err)
	}
	return res.LoadMs, nil
}

// continuationColourStep is part of the key of a continuation picture: the frame is brought back to the colours of the chain's first picture (see
// matchToChainStart), so pictures made without that step are not reused.
const continuationColourStep = "colour1"

// chainStart is the first scene of the chain a scene belongs to: the one that goes on from nobody.
func chainStart(cfg *config.Config, scene config.Scene) config.Scene {
	for i := 0; scene.DependsOn != "" && i <= len(cfg.Scenes); i++ {
		prev, _, ok := cfg.SceneByID(scene.DependsOn)
		if !ok {
			break
		}
		scene = prev
	}
	return scene
}

// matchToChainStart brings the colours of the picture of a scene that goes on from another (depends_on) back to those of the picture its chain started from,
// channel by channel. Each clip starts from one decoded frame of the one before and the colours drift a little at each step (measured with LTX-2.3: the pink and
// silver of a jacket were gone in 4-5 clips); anchoring every frame to the first picture keeps the drift from piling up. The first scene of a chain is left as it is.
func matchToChainStart(cfg *config.Config, scene config.Scene, base, pngPath string) error {
	root := chainStart(cfg, scene)
	if root.ID == scene.ID {
		return nil
	}
	_, rootPNG, _ := cache.ArtifactPaths(root.ID)
	return assemble.MatchColour(joinDir(base, pngPath), joinDir(base, rootPNG))
}

// continueFromScene writes the first picture of a scene that goes on from another (depends_on): the frame of the other scene's animation that follows
// the last one it shows, at the size of the animation, so that animating it needs no crop and the two clips are one shot.
func continueFromScene(ctx context.Context, r runner.CommandRunner, cfg *config.Config, scene config.Scene, pngPath string) error {
	prev, _, ok := cfg.SceneByID(scene.DependsOn)
	if !ok {
		return fmt.Errorf("scene %q depends on %q, which is not a scene", scene.ID, scene.DependsOn)
	}
	_, prevAnim := cache.AnimatePaths(prev.ID)
	if _, err := r.Run(ctx, "ffmpeg", assemble.BuildFrameArgs(prevAnim, cfg.ContinuationFrame(prev), pngPath)); err != nil {
		return fmt.Errorf("scene %q: cannot take the first picture from the animation of %q: %w", scene.ID, prev.ID, err)
	}
	return nil
}

// SceneImageParamsAt is SceneImageParams plus the starting picture of an
// img2img scene (its content and strength), read from the project directory.
func SceneImageParamsAt(cfg *config.Config, scene config.Scene, seed int64, variantIndex int, base string) (cache.ImageParams, error) {
	p := SceneImageParams(cfg, scene, seed, variantIndex)
	if scene.InitImage == "" {
		return p, nil
	}
	sha, err := cache.FileSHA256(joinDir(base, filepath.Join(config.SourcesSubdir, scene.InitImage)))
	if err != nil {
		return p, fmt.Errorf("cannot read the init image %s: %w", scene.InitImage, err)
	}
	p.InitImage, p.InitStrength = sha, scene.ResolvedStrength()
	if p.Edit && p.Ideogram {
		p.RefFit = "whole"
	}
	var refs []string
	for _, name := range scene.RetouchRefs {
		ref, err := cache.FileSHA256(joinDir(base, filepath.Join(config.SourcesSubdir, name)))
		if err != nil {
			return p, fmt.Errorf("cannot read the reference picture %s: %w", name, err)
		}
		refs = append(refs, ref)
	}
	p.RefImages = strings.Join(refs, ",")
	return p, nil
}

// fitInitImage writes the starting picture of an img2img scene, fitted to the
// project resolution, where the diffusion program reads it. whole keeps the picture with its own proportions instead of cropping it: the reference an Ideogram
// editing model redraws from is looked at as a whole, and a full-length picture cropped to the size of the scene (a 16:9 band) loses its head, so the person
// it redraws comes out with another face each time.
func fitInitImage(ctx context.Context, r runner.CommandRunner, scene config.Scene, width, height int, whole bool) error {
	in := filepath.Join(config.SourcesSubdir, scene.InitImage)
	args := assemble.BuildFitImageArgs(in, width, height, cache.InitImagePath(scene.ID))
	if whole {
		args = assemble.BuildFitReferenceArgs(in, max(width, height), cache.InitImagePath(scene.ID))
	}
	if _, err := r.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("scene %q: cannot fit the init image: %w", scene.ID, err)
	}
	for i, name := range scene.RetouchRefs {
		args := assemble.BuildFitReferenceArgs(filepath.Join(config.SourcesSubdir, name), max(width, height), cache.RefImagePath(scene.ID, i))
		if _, err := r.Run(ctx, "ffmpeg", args); err != nil {
			return fmt.Errorf("scene %q: cannot fit the reference picture %s: %w", scene.ID, name, err)
		}
	}
	return nil
}

// keepsReferenceWhole says the project is drawn by an Ideogram editing model, which takes its picture to edit as a reference and sees it whole.
func keepsReferenceWhole(cfg *config.Config) bool {
	ms := cfg.Defaults.ModelSet
	return ms != nil && ms.Edit && ms.Ideogram
}

func initStrength(scene config.Scene) *float64 {
	if scene.InitImage == "" {
		return nil
	}
	v := scene.ResolvedStrength()
	return &v
}

// joinClips pairs each scene clip with the crossfade into it: the scene's own value or the project's,
// limited to half of the shorter of the two scenes it joins (with a warning when it is shortened).
func joinClips(cfg *config.Config, paths []string, lengths []float64, emitter *events.Emitter) []assemble.JoinClip {
	out := make([]assemble.JoinClip, len(paths))
	for i, p := range paths {
		out[i] = assemble.JoinClip{Path: p, Duration: lengths[i]}
		if i == 0 {
			continue
		}
		fade := cfg.Scenes[i].ResolvedTransition(cfg.Defaults)
		if limit := math.Min(lengths[i-1], lengths[i]) / 2; fade > limit {
			emitter.Warn(cfg.Scenes[i].ID, fmt.Sprintf("the %.2f s fade into this scene was shortened to %.2f s: a fade cannot be longer than half of the shorter scene it joins", fade, limit))
			fade = limit
		}
		out[i].Fade = fade
		out[i].Kind = cfg.Scenes[i].ResolvedTransitionKind(cfg.Defaults)
		out[i].Accent = cfg.Scenes[i].ResolvedTransitionAccent(cfg.Defaults)
	}
	return out
}

// KeptClipsDir is where each scene's clip is kept (project-relative), outside
// tmp/ so cleaning tmp/ does not remove it.
const KeptClipsDir = "out/clips"

// keepClip copies a scene's finished clip to out/clips/<scene>.mp4, atomically.
// A clip that is not there (a scene --only left out and never made) is not an error.
func keepClip(base, sceneID, mp4Path string) error {
	return keepFile(base, mp4Path, sceneID+".mp4")
}

// keepAnimation copies a scene's complete animation (the ping-pong file) to out/clips/<scene>.anim.mp4.
func keepAnimation(base, sceneID, animPath string) error {
	return keepFile(base, animPath, sceneID+".anim.mp4")
}

// keepFile copies the project-relative file src to out/clips/<name>, atomically; a missing source is not an error.
func keepFile(base, srcPath, name string) error {
	src, err := os.Open(joinDir(base, srcPath))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer src.Close()
	dir := joinDir(base, KeptClipsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".clip-*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// pruneKeptClips removes from out/clips/ the clips of scenes that are no longer
// in the project, the complete animations of scenes that no longer animate, and
// any half-written copy, so no clip outlives its scene.
func pruneKeptClips(base string, scenes []config.Scene) {
	dir := joinDir(base, KeptClipsDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	live := make(map[string]bool, len(scenes))
	for _, sc := range scenes {
		live[sc.ID+".mp4"] = true
		if sc.Animate {
			live[sc.ID+".anim.mp4"] = true // the complete animation, only for a scene that animates
		}
	}
	for _, e := range entries {
		if !live[e.Name()] {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// fitSceneClipFrame writes the first frame of the scene's own clip as the scene image.
func fitSceneClipFrame(ctx context.Context, r runner.CommandRunner, scene config.Scene, width, height int, out string) error {
	args := assemble.BuildPosterArgs(filepath.Join(config.SourcesSubdir, scene.Clip), width, height, scene.ResolvedClipStart(), out)
	if _, err := r.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("scene %q: cannot take the first frame of the clip: %w", scene.ID, err)
	}
	return nil
}

// fitSceneImage writes the scene image from the scene's own picture.
func fitSceneImage(ctx context.Context, r runner.CommandRunner, scene config.Scene, width, height int, out string) error {
	args := assemble.BuildFitImageArgs(filepath.Join(config.SourcesSubdir, scene.Image), width, height, out)
	if _, err := r.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("scene %q: cannot fit the image: %w", scene.ID, err)
	}
	return nil
}

// pictureLoRAKey is what the LoRAs of a scene's picture add to its hash: the scene's own list or the project's, and the reserved single `lora` of the scene
// when there is no list (the hash it always had).
func pictureLoRAKey(cfg *config.Config, scene config.Scene) string {
	if list := cfg.Defaults.PictureLoRAs(scene); len(list) > 0 {
		return config.LoRAKey(list)
	}
	return scene.Lora
}

// SceneImageParams builds the cache-key inputs for one variant.
func SceneImageParams(cfg *config.Config, scene config.Scene, seed int64, variantIndex int) cache.ImageParams {
	eff := scene.EffectiveRender(cfg.Defaults)
	p := cache.ImageParams{
		Prompt:               scene.Prompt,
		NegativePrompt:       scene.NegativePrompt,
		Seed:                 seed,
		Model:                cfg.Defaults.Model,
		Resolution:           eff.Resolution,
		Sampler:              cfg.Defaults.Sampler,
		Steps:                eff.Steps,
		SubjectPrompt:        cfg.Defaults.SubjectPrompt,
		GlobalNegativePrompt: cfg.Defaults.NegativePrompt,
		Lora:                 pictureLoRAKey(cfg, scene),
		VariantIndex:         variantIndex,
	}
	if ms := cfg.Defaults.ModelSet; ms != nil {
		p.DiffusionModel, p.LLM, p.VAE = ms.DiffusionModel, ms.LLM, ms.VAE
		p.Edit, p.EditClipL, p.EditT5XXL, p.EditLLMVision = ms.Edit, ms.ClipL, ms.T5XXL, ms.LLMVision
		p.Ideogram = ms.Ideogram
	}
	if eff.CfgScale != nil {
		p.CfgScale = *eff.CfgScale
	}
	return p
}

// isAnimated reports whether the scene runs the animate phase.
func isAnimated(cfg *config.Config, scene config.Scene) bool {
	return scene.Animate && cfg.Defaults.Animate != nil
}

// SceneAnimateParams builds the animate-phase cache-key inputs for one
// animated scene, with every unset setting resolved to its default.
func SceneAnimateParams(cfg *config.Config, scene config.Scene, base string) cache.AnimateParams {
	a := cfg.Defaults.Animate.ForScene(scene)
	p := cache.AnimateParams{
		Prompt:         animate.Prompt(scene, cfg.Defaults),
		Seed:           scene.ResolvedSeed(),
		DiffusionModel: a.DiffusionModel,
		T5XXL:          a.T5XXL,
		VAE:            a.VAE,
		Resolution:     a.Resolution,
		Frames:         a.Frames,
		FPS:            a.FPS,
		Steps:          a.Steps,
		CfgScale:       *a.CfgScale,
	}
	if a.Playback == config.PlaybackForward {
		p.Playback = a.Playback
	}
	if a.IsAnimateDiff() {
		// The Wan models are not inputs of an AnimateDiff clip.
		p.Engine = config.EngineAnimateDiff
		p.DiffusionModel, p.T5XXL, p.VAE = "", "", ""
		p.Checkpoint = a.Checkpoint
		p.MotionModule = a.MotionModule
		p.Strength = *a.Strength
		return p
	}
	if a.IsMiniMaxH3() {
		p.Engine = config.EngineMiniMaxH3
		p.T5XXL = ""
		p.AudioVAE, p.LLM, p.LoRA, p.FirstFrame = a.AudioVAE, a.LLM, config.LoRAKey(a.LoRAList()), a.FirstFrame
		p.ModelAudio = a.ModelAudio
		p.EndImage, p.References = sceneInputHashes(base, scene)
		p.EndImage = endFromHash(cfg, base, scene, p.EndImage)
		return p
	}
	if a.IsLTX() {
		p.Engine = config.EngineLTX
		p.T5XXL = ""
		p.AudioVAE, p.LLM, p.Connectors = a.AudioVAE, a.LLM, a.Connectors
		p.ModelAudio, p.ModelAudioSpeech = a.ModelAudio, a.ModelAudioSpeech
		p.EndImage, p.References = sceneInputHashes(base, scene)
		p.EndImage = endFromHash(cfg, base, scene, p.EndImage)
		return p
	}
	if a.TwoExpert() {
		p.HighNoiseModel = a.HighNoiseDiffusionModel
		p.HighNoiseSteps = a.HighNoiseSteps
		p.HighNoiseCfgScale = *a.HighNoiseCfgScale
		p.FlowShift = config.AnimateTwoExpertFlowShift
	}
	return p
}

// endFromHash is the end-picture part of the key of a clip that ends on the picture of a later scene: the key of that picture (everything it is drawn from),
// so changing it makes the clip again; the hash of the given file otherwise.
func endFromHash(cfg *config.Config, base string, scene config.Scene, end string) string {
	if scene.EndFrom == "" {
		return end
	}
	target, _, ok := cfg.SceneByID(scene.EndFrom)
	if !ok {
		return "unreadable:end_from:" + scene.EndFrom
	}
	h, err := VideoImageHash(cfg, target, base)
	if err != nil {
		return "unreadable:end_from:" + scene.EndFrom
	}
	return "picture:" + h
}

// sceneInputHashes are the content hashes of a scene's last picture and references, in the order they go to the
// engine: pictures, videos, then audios. A file that cannot be read hashes to a marker that never matches a stored key.
func sceneInputHashes(base string, scene config.Scene) (end string, refs []string) {
	hash := func(name string) string {
		data, err := os.ReadFile(filepath.Join(base, config.SourcesSubdir, name))
		if err != nil {
			return "unreadable:" + name
		}
		sum := sha256.Sum256(data)
		return hex.EncodeToString(sum[:])
	}
	if scene.EndImage != "" {
		end = hash(scene.EndImage)
	}
	if r := scene.References; r != nil {
		for _, n := range r.Images {
			refs = append(refs, "image:"+hash(n))
		}
		for _, n := range r.Videos {
			refs = append(refs, "video:"+hash(n))
		}
		for _, n := range r.Audios {
			refs = append(refs, "audio:"+hash(n))
		}
	}
	return end, refs
}

// animatedDuration is the length in seconds of the ping-pong clip: the
// forward frames plus the reversed ones minus the two shared endpoints.
func animatedDuration(a *config.Animate, scene config.Scene) float64 {
	r := a.ForScene(scene)
	if scene.PlaysForward(r) {
		return float64(r.Frames) / float64(r.FPS) // played once, not back and forth
	}
	return float64(2*r.Frames-2) / float64(r.FPS)
}

// sceneRenderSize is the size a scene's picture is drawn at: its own
// resolution when it sets one, the project's otherwise.
func sceneRenderSize(cfg *config.Config, scene config.Scene) (int, int, error) {
	return render.ParseResolution(scene.EffectiveRender(cfg.Defaults).Resolution)
}

// SceneClipParams builds the clip-phase cache-key inputs for one scene.
func SceneClipParams(cfg *config.Config, scene config.Scene, base string) cache.ClipParams {
	var animateHash string
	if isAnimated(cfg, scene) {
		animateHash = cache.AnimateHash(SceneAnimateParams(cfg, scene, base))
	}
	return cache.ClipParams{
		AnimateHash:     animateHash,
		MotionType:      scene.MotionType(),
		MotionIntensity: scene.MotionIntensity(),
		Grain:           scene.LookGrain(),
		WhiteBalance:    scene.LookWhiteBalance(),
		FPS:             cfg.Defaults.FPS,
		SilenceSeconds:  scene.SilenceDuration(),
		Seed:            scene.ResolvedSeed(),
		ClipTrim:        clipTrimKey(scene),
		ClipSpeed:       clipSpeedKey(scene),
		Assembly:        videoClipAssembly(cfg, scene),
		ClipAudio:       scene.ClipAudio && scene.Clip != "",
	}
}

// videoClipAssembly is the revision of the assembly of a scene made from a video (an animation or its own clip); 0 for a still.
func videoClipAssembly(cfg *config.Config, scene config.Scene) int {
	if scene.Clip != "" || scene.IsMotionGraphic() || scene.IsBlender() || isAnimated(cfg, scene) {
		return 2
	}
	return 0
}

// clipSpeedKey is the speed of a scene's video for the cache key (0 when automatic or when the scene has no video of its own).
func clipSpeedKey(scene config.Scene) float64 {
	if scene.ClipSpeed == nil || (scene.Clip == "" && !scene.Animate) {
		return 0
	}
	return *scene.ClipSpeed
}

// clipTrimKey is the cache-key form of the part of a clip a scene uses ("" for the whole clip).
func clipTrimKey(scene config.Scene) string {
	if !scene.ClipTrimmed() || (scene.Clip == "" && !scene.Animate) {
		return ""
	}
	end := "end"
	if scene.ClipEnd != nil {
		end = fmt.Sprintf("%.3f", *scene.ClipEnd)
	}
	return fmt.Sprintf("%.3f-%s", scene.ResolvedClipStart(), end)
}

// applyMusicSetForCard gives a music project that does not name its models the package that fits the card it runs on (see config.AdoptMusicSetForCard): the
// smallest memory among the cards of the run, since each song runs on one of them. When the memory cannot be read nothing changes.
func applyMusicSetForCard(cfg *config.Config, opts Options, gpus []string, emitter *events.Emitter) {
	least, ok := leastCardMB(opts, gpus)
	if !ok {
		return
	}
	if note := cfg.AdoptMusicSetForCard(least, opts.Dir); note != "" {
		emitter.Warn("_global", note)
	}
}

// leastCardMB is the smallest memory among the cards of the run (the first one nvidia-smi lists when none was pinned); ok is false when it cannot be read.
func leastCardMB(opts Options, gpus []string) (int, bool) {
	total := opts.TotalVRAMMB
	if total == nil {
		total = queryTotalVRAM
	}
	ids := gpus
	if len(ids) == 0 {
		ids = []string{""}
	}
	least := 0
	for _, id := range ids {
		mb, err := total(id)
		if err != nil || mb <= 0 {
			return 0, false
		}
		if least == 0 || mb < least {
			least = mb
		}
	}
	return least, true
}

// The pictures run in the low-VRAM mode only on a card of 8 GB, the one it was measured on (an RTX 5060, which reports 8151 MB; the cards of 8 GB report
// between 8100 and 8200): from lowVRAMCardMinMB up to lowVRAMCardMaxMB. A card of less or of more memory runs as always.
const (
	lowVRAMCardMinMB = 7680
	lowVRAMCardMaxMB = 8704
)

// applyLowVRAMForCard asks sd for the low-VRAM mode when the card of the run is of 8 GB. It is measured: on an RTX 5060 8 GB the same picture took 6.2 s
// against 6.7 s and needed 2.9 GB of video memory instead of 4.7, at the price of 3.6 GB of RAM. When the memory cannot be read nothing changes.
func applyLowVRAMForCard(cfg *config.Config, opts Options, gpus []string, emitter *events.Emitter) {
	least, ok := leastCardMB(opts, gpus)
	if !ok || least < lowVRAMCardMinMB || least > lowVRAMCardMaxMB {
		return
	}
	cfg.Defaults.LowVRAM = true
	emitter.Warn("_global", fmt.Sprintf("the card has %d MB of video memory: the pictures run in the low-memory mode, measured for cards of 8 GB (part of the model stays in the RAM)", least))
}

// memoryMode is the memory mode the run ended up with: "low" when part of the models stays in the RAM, "normal" otherwise.
func memoryMode(cfg *config.Config) string {
	if cfg.Defaults.LowVRAM || cfg.Defaults.LowVRAMVideo {
		return "low"
	}
	return "normal"
}

// videoRowID is the row of the capability table that says what the clip engine of the project asks of the machine ("" when the project makes no clips).
func videoRowID(cfg *config.Config) string {
	if cfg.Output.Mode != config.ModeVideo || cfg.Defaults.Animate == nil {
		return ""
	}
	a := *cfg.Defaults.Animate
	switch {
	case a.IsMiniMaxH3():
		return "video.minimax-h3-q4"
	case a.IsLTX():
		return "video.ltx23-q4"
	case a.IsAnimateDiff():
		return "video.animatediff-v3"
	case a.TwoExpert():
		return "video.wan22-a14b-q4"
	case strings.Contains(strings.ToLower(a.DiffusionModel), "q8"):
		return "video.wan22-5b-q8"
	}
	return "video.wan22-5b-q4"
}

// ideogramRowID is the row of the capability table of the Ideogram 4.6 model the project draws or retouches with ("" when it uses another).
func ideogramRowID(cfg *config.Config) string {
	ms := cfg.Defaults.ModelSet
	switch {
	case ms == nil || !ms.Ideogram:
		return ""
	case strings.Contains(strings.ToLower(ms.DiffusionModel), "q8"):
		return "retouch.ideogram-4-6-q8"
	}
	return "retouch.ideogram-4-6-q4"
}

// applyPlannedLowMode puts the clips, or the Ideogram pictures and retouches, in the low-VRAM mode when the card does not take the engine as it is but takes it in that mode, by the figures the
// capability table has measured for the row of the engine. Every row without them (all but SD 1.5, until a card of 8 GB measures them) leaves the run as it was.
// The clips are judged by the cards that take them (animate, when the plan splits the work): a small card that only draws does not slow them down.
func applyPlannedLowMode(cfg *config.Config, opts Options, gpus, animate []string, emitter *events.Emitter) {
	row, video := videoRowID(cfg), true
	if row == "" {
		row, video = ideogramRowID(cfg), false
	}
	if row == "" || (video && cfg.Defaults.LowVRAMVideo) || (!video && cfg.Defaults.LowVRAM) {
		return
	}
	table := opts.Capability
	if table == nil {
		var err error
		if table, err = capability.Load(); err != nil {
			return
		}
	}
	if video && len(animate) > 0 {
		gpus = animate
	}
	least, ok := leastCardMB(opts, gpus)
	if !ok {
		return
	}
	ram := opts.RAMMB
	if ram == 0 {
		ram = machine.Detect(context.Background()).RAMMB
	}
	card := machine.GPU{Vendor: machine.VendorNVIDIA, Backend: machine.BackendCUDA, VRAMMB: &least}
	if !capability.NeedsLowMode(table, row, machine.Machine{RAMMB: ram, GPUs: []machine.GPU{card}}, &card) {
		return
	}
	what := "the pictures"
	if video {
		cfg.Defaults.LowVRAMVideo, what = true, "the clips"
	} else {
		cfg.Defaults.LowVRAM = true
	}
	emitter.Warn("_global", fmt.Sprintf("the card has %d MB of video memory and %s does not fit it as it is: %s run in the low-memory mode (part of the model stays in the RAM; slower)", least, row, what))
}

// applyAskedLowVRAM puts the pictures and the clips in the low-VRAM mode when the run asked for it (`--low-vram`), whatever the card is.
func applyAskedLowVRAM(cfg *config.Config, opts Options, emitter *events.Emitter) {
	if !opts.LowVRAM {
		return
	}
	cfg.Defaults.LowVRAM, cfg.Defaults.LowVRAMVideo = true, true
	emitter.Warn("_global", "the low-VRAM mode was asked for: sd offloads the weights to the RAM, keeps the text encoder on the CPU and decodes in tiles")
}

// queryTotalVRAM shells out to nvidia-smi for the memory of gpuID ("" is the first card it lists).
func queryTotalVRAM(gpuID string) (int, error) {
	args := []string{"--query-gpu=memory.total", "--format=csv,noheader,nounits"}
	if gpuID != "" {
		args = append(args, "--id="+gpuID)
	}
	out, err := runner.NvidiaSMI(context.Background(), args...)
	if err != nil {
		return 0, fmt.Errorf("nvidia-smi failed: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return 0, fmt.Errorf("nvidia-smi returned no data")
	}
	return strconv.Atoi(fields[0])
}

// queryFreeVRAM shells out to nvidia-smi for the free memory of gpuID.
func queryFreeVRAM(gpuID string) (int, error) {
	out, err := runner.NvidiaSMI(context.Background(), "--query-gpu=memory.free", "--format=csv,noheader,nounits", "--id="+gpuID)
	if err != nil {
		var stderr string
		if exitErr, ok := err.(*exec.ExitError); ok {
			stderr = string(exitErr.Stderr)
		}
		return 0, fmt.Errorf("nvidia-smi failed: %w (stderr: %s)", err, strings.TrimSpace(stderr))
	}

	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return 0, fmt.Errorf("nvidia-smi returned no data")
	}

	freeMB, err := strconv.Atoi(strings.TrimSpace(fields[0]))
	if err != nil {
		return 0, fmt.Errorf("cannot parse VRAM value %q: %w", fields[0], err)
	}
	return freeMB, nil
}

// checkVRAM warns if free memory on gpuID is below threshold. freeVRAMMB reports the free memory of one GPU; nil asks nvidia-smi.
func checkVRAM(freeVRAMMB func(gpuID string) (int, error), gpuID string, thresholdMB int, emitter *events.Emitter) error {
	if freeVRAMMB == nil {
		freeVRAMMB = queryFreeVRAM
	}
	freeMB, err := freeVRAMMB(gpuID)
	if err != nil {
		return err
	}
	if freeMB < thresholdMB {
		emitter.WarnAs("_global", warnLowMemory, map[string]any{"gpu": gpuID, "free_mb": freeMB, "threshold_mb": thresholdMB},
			fmt.Sprintf("free VRAM on GPU %s is %d MB (threshold: %d MB)", gpuID, freeMB, thresholdMB))
	}
	return nil
}

// fail emits the error event (exactly as the pre-extraction fatal did) and
// returns the same message as an error for the caller to act on.
func fail(emitter *events.Emitter, sceneID, msg string, cause ...error) error {
	err := failure(msg, cause)
	emitter.Fail(sceneID, msg, err)
	return err
}

// failure is the sentence of a failed run as an error, with the code of its cause when it has one (a screen says it in its language).
func failure(msg string, cause []error) error {
	for _, c := range cause {
		if code, values := reason.Of(c); code != "" {
			return reason.New(code, values, errors.New(msg))
		}
	}
	return errors.New(msg)
}

// joinDir resolves a project-relative path against the project directory;
// an empty base keeps the path as-is (cwd semantics).
func joinDir(base, p string) string {
	if base == "" {
		return p
	}
	return filepath.Join(base, p)
}

// dirRunner decorates a CommandRunner so every subprocess runs with the
// project directory as its working directory.
type dirRunner struct {
	r   runner.CommandRunner
	dir string
}

func (d dirRunner) Run(ctx context.Context, name string, args []string, opts ...runner.Option) ([]byte, error) {
	return d.r.Run(ctx, name, args, append(opts, runner.WithDir(d.dir))...)
}

// maxVRAMRunner gives every call of sd the budget of video memory of `--max-vram`, unless the call has one already.
type maxVRAMRunner struct {
	r   runner.CommandRunner
	gib float64
}

func (m maxVRAMRunner) Run(ctx context.Context, name string, args []string, opts ...runner.Option) ([]byte, error) {
	if base := filepath.Base(name); (base == render.Binary || base == render.IdeogramBinary) && !slices.Contains(args, "--max-vram") {
		args = append(slices.Clone(args), "--max-vram", strconv.FormatFloat(m.gib, 'g', -1, 64))
	}
	return m.r.Run(ctx, name, args, opts...)
}

// ---------------------------------------------------------------------------
// Adapters: bridge the production runner.CommandRunner (internal/platform/runner) to
// the narrower, independently-defined Runner interfaces that internal/speech/tts
// and internal/video/assemble each accept.
// ---------------------------------------------------------------------------

// ttsRunnerAdapter satisfies tts.Runner by delegating to runner.CommandRunner.
type ttsRunnerAdapter struct{ r runner.CommandRunner }

func (a ttsRunnerAdapter) Run(ctx context.Context, name string, args []string, stdin io.Reader, stdout io.Writer) (string, error) {
	var opts []runner.Option
	if stdin != nil {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return "", err
		}
		opts = append(opts, runner.WithStdin(data))
	}
	out, err := a.r.Run(ctx, name, args, opts...)
	if err != nil {
		return "", err
	}
	if stdout != nil {
		if _, err := stdout.Write(out); err != nil {
			return "", err
		}
	}
	return "", nil
}

// assembleRunnerAdapter satisfies assemble.CommandRunner by invoking ffmpeg
// through runner.CommandRunner.
type assembleRunnerAdapter struct{ r runner.CommandRunner }

func (a assembleRunnerAdapter) Run(ctx context.Context, args []string) (string, string, error) {
	out, err := a.r.Run(ctx, "ffmpeg", args)
	if err != nil {
		return "", "", err
	}
	return string(out), "", nil
}

// withEditSize gives a scene of an editing project the resolution of its picture's shape (see render.EditResolution),
// so the picture is edited whole instead of cropped to the project's. Any problem leaves the scene as it is.
func withEditSize(ctx context.Context, r runner.CommandRunner, cfg *config.Config, scene config.Scene) config.Scene {
	if ms := cfg.Defaults.ModelSet; ms == nil || !ms.Edit || scene.InitImage == "" {
		return scene
	}
	w, h, err := probe.ImageSize(ctx, r, filepath.Join(config.SourcesSubdir, scene.InitImage))
	if err != nil {
		return scene
	}
	res, err := render.EditResolution(w, h, scene.EffectiveRender(cfg.Defaults).Resolution)
	if err != nil {
		return scene
	}
	own := config.SceneRender{}
	if scene.Render != nil {
		own = *scene.Render
	}
	own.Resolution = res
	scene.Render = &own
	return scene
}
