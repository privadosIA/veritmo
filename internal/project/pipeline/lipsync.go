package pipeline

// lipsync.go: the optional, EXPERIMENTAL lip-sync step. After the clip of a scene that says `lipsync: true` is made, its mouth is re-synced to the voice of the
// song at the scene's place in it (the vocal stem of the soundtrack, made once by demucs), and the re-synced clip is the one the video joins. The result is
// poor (lipsync.Warning, said for every scene), so the step is off unless asked for and it never makes a run fail: whatever goes wrong is a warning and the
// scene keeps the clip it had.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"

	"veritmo/internal/music/separate"
	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/fsutil"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/video/lipsync"
)

// Lipsyncer is the lip-sync service as the run uses it (models.Lipsync in the server): Ready says whether it can do a job now, and why not.
type Lipsyncer interface {
	Ready(ctx context.Context) (bool, string)
	Lipsync(ctx context.Context, video, audio, out string, cleared agegate.Cleared) (lipsync.Result, error)
}

type lipsyncKey struct{}

// WithLipsync gives a run the lip-sync service; without it a scene that asks for lip sync keeps its clip and the run says that the service is not set up.
// It rides in the context so that the stages of a run need no new parameter.
func WithLipsync(ctx context.Context, l Lipsyncer) context.Context {
	if l == nil {
		return ctx
	}
	return context.WithValue(ctx, lipsyncKey{}, l)
}

// hasLipsync says whether a scene of the project asks for the step.
func hasLipsync(cfg *config.Config) bool {
	for _, s := range cfg.Scenes {
		if s.Lipsync && !s.Layer {
			return true
		}
	}
	return false
}

// lipsyncBusyWait is how long a scene waits before it asks again when the service has another clip (it does one at a time).
var lipsyncBusyWait = 10 * time.Second

// lipsyncStep is the state of the step in one run: what is asked of the service once (is it ready), what is made once (the vocal stem) and where the scenes are
// in the song.
type lipsyncStep struct {
	svc     Lipsyncer
	cfg     *config.Config
	emitter *events.Emitter
	run     runner.CommandRunner
	base    string

	mu         sync.Mutex
	asked      bool
	ready      bool
	why        string
	vocalsDone bool
	vocals     string
	vocalsErr  error
	shotsDone  bool
	shots      map[string][2]float64
}

func newLipsyncStep(ctx context.Context, cfg *config.Config, emitter *events.Emitter, run runner.CommandRunner, base string) *lipsyncStep {
	if !hasLipsync(cfg) {
		return nil
	}
	svc, _ := ctx.Value(lipsyncKey{}).(Lipsyncer)
	return &lipsyncStep{svc: svc, cfg: cfg, emitter: emitter, run: run, base: base}
}

// apply returns the project-relative path of the clip the join uses for a scene: the re-synced one, or clip itself when the scene does not ask for the step or
// it could not be done (a warning says why).
func (l *lipsyncStep) apply(ctx context.Context, idx int, scene config.Scene, clip string, seconds float64) string {
	if l == nil || !scene.Lipsync || scene.Layer {
		return clip
	}
	l.emitter.Warn(scene.ID, "lip sync: "+lipsync.Warning)
	out, err := l.do(ctx, idx, scene, clip, seconds)
	if err != nil {
		if ctx.Err() != nil {
			return clip
		}
		l.emitter.WarnAs(scene.ID, warnLipsyncSkipped, detail(err), fmt.Sprintf("lip sync skipped, the scene keeps its clip: %v", err))
		return clip
	}
	return out
}

func (l *lipsyncStep) do(ctx context.Context, idx int, scene config.Scene, clip string, seconds float64) (string, error) {
	if scene.HasLines() {
		return l.doDialogue(ctx, scene, clip, seconds)
	}
	start, err := l.songStart(idx, scene)
	if err != nil {
		return "", err
	}
	// a clip that was already re-synced for this clip and this voice is used without the service: it only needs the vocal stem that is already there
	if vocals, ok := l.cachedVocals(); ok {
		if _, out, hit, err := l.plan(ctx, vocals, scene, clip, start, seconds); err == nil && hit {
			l.emitter.Skipped(scene.ID, "lipsync")
			return out, nil
		}
	}
	if ok, why := l.serviceReady(ctx); !ok {
		return "", errors.New(why)
	}
	vocals, err := l.vocalStem(ctx)
	if err != nil {
		return "", err
	}
	slice, out, hit, err := l.plan(ctx, vocals, scene, clip, start, seconds)
	if err != nil {
		return "", err
	}
	if hit {
		l.emitter.Skipped(scene.ID, "lipsync")
		return out, nil
	}
	return l.resync(ctx, scene, clip, slice, out)
}

// resync sends the clip and the voice slice to the service and puts the re-synced clip at out (project-relative), with the sound of the clip back.
func (l *lipsyncStep) resync(ctx context.Context, scene config.Scene, clip, slice, out string) (string, error) {
	// The clip is looked at before a mouth is redrawn in it: the person's own video first, so that it is the one a refusal names.
	var cleared agegate.Cleared
	gate := agegate.Current()
	if scene.Clip != "" {
		source := joinDir(l.base, path.Join(config.SourcesSubdir, scene.Clip))
		if _, err := gate.Files(ctx, source); err != nil {
			return "", err
		}
	}
	abs := func(rel string) string { a, _ := filepath.Abs(joinDir(l.base, rel)); return a }
	cleared, err := gate.Files(ctx, abs(clip))
	if err != nil {
		return "", err
	}
	l.emitter.PhaseStart(scene.ID, "lipsync")
	synced := path.Join(cache.Dir, fmt.Sprintf("scene_%s.lipsync.raw.mp4", scene.ID))
	res, err := l.svc.Lipsync(ctx, abs(clip), abs(slice), abs(synced), cleared)
	if errors.Is(err, lipsync.ErrBusy) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(lipsyncBusyWait):
		}
		res, err = l.svc.Lipsync(ctx, abs(clip), abs(slice), abs(synced), cleared)
	}
	if err != nil {
		_ = os.Remove(joinDir(l.base, synced))
		return "", err
	}
	if res.Untouched {
		_ = os.Remove(joinDir(l.base, synced))
		return "", fmt.Errorf("%w: %s", lipsync.ErrUntouched, res.Reason)
	}
	if res.FramesWithoutFace > 0 {
		l.emitter.WarnAs(scene.ID, warnLipsyncNoFace, map[string]any{"frames": res.FramesWithoutFace, "of": res.Frames, "followed": res.FramesFollowed},
			fmt.Sprintf("lip sync: no face in %d of %d frames (%d followed the last face): they are as they were", res.FramesWithoutFace, res.Frames, res.FramesFollowed))
	}
	// the service writes no sound: the clip's own audio stream (silent or the sound of the clip) goes back with the new frames, untouched
	tmp := out + ".part.mp4"
	if _, err := l.run.Run(ctx, "ffmpeg", []string{"-y", "-v", "error", "-i", synced, "-i", clip, "-map", "0:v:0", "-map", "1:a?", "-c", "copy", tmp}); err != nil {
		_ = os.Remove(joinDir(l.base, synced))
		return "", fmt.Errorf("cannot put the sound back: %w", err)
	}
	_ = os.Remove(joinDir(l.base, synced))
	if err := os.Rename(joinDir(l.base, tmp), joinDir(l.base, out)); err != nil {
		return "", err
	}
	// one re-synced clip per scene is kept: the older ones were for another clip or another voice
	old, _ := filepath.Glob(joinDir(l.base, path.Join(cache.Dir, fmt.Sprintf("scene_%s.lipsync.*.mp4", scene.ID))))
	for _, o := range old {
		if filepath.Base(o) != filepath.Base(out) {
			_ = os.Remove(o)
		}
	}
	l.emitter.PhaseEnd(scene.ID, "lipsync", out)
	return out, nil
}

// plan cuts the voice of the scene out of the stem and says where its re-synced clip is kept (project-relative) and whether it is already there.
func (l *lipsyncStep) plan(ctx context.Context, vocals string, scene config.Scene, clip string, start, seconds float64) (slice, out string, hit bool, err error) {
	slice = path.Join(cache.Dir, fmt.Sprintf("scene_%s.lipsync.wav", scene.ID))
	if _, err := l.run.Run(ctx, "ffmpeg", []string{"-y", "-v", "error", "-ss", fmt.Sprintf("%.3f", start), "-t", fmt.Sprintf("%.3f", seconds), "-i", vocals, "-ac", "1", "-ar", "16000", slice}); err != nil {
		return "", "", false, fmt.Errorf("cannot cut the voice of the scene out of the song: %w", err)
	}
	clipSum, err := fileSum(joinDir(l.base, clip))
	if err != nil {
		return "", "", false, err
	}
	sliceSum, err := fileSum(joinDir(l.base, slice))
	if err != nil {
		return "", "", false, err
	}
	key := sum16(clipSum, sliceSum, lipsync.Version, lipsync.Precision)
	out = path.Join(cache.Dir, fmt.Sprintf("scene_%s.lipsync.%s.mp4", scene.ID, key))
	fi, statErr := os.Stat(joinDir(l.base, out))
	return slice, out, statErr == nil && fi.Size() > 0, nil
}

// cachedVocals is the vocal stem of the soundtrack if it was already made (no separation is run here).
func (l *lipsyncStep) cachedVocals() (string, bool) {
	out, err := l.vocalsTarget()
	if err != nil {
		return "", false
	}
	fi, err := os.Stat(joinDir(l.base, out))
	return out, err == nil && fi.Size() > 0
}

// vocalsTarget is where the vocal stem of the project's soundtrack is kept (project-relative), named after the song's hash.
func (l *lipsyncStep) vocalsTarget() (string, error) {
	if l.cfg.BGM == nil || l.cfg.BGM.File == "" {
		return "", errors.New("the project has no soundtrack file (bgm.file) to take the voice from")
	}
	songSum, err := fileSum(joinDir(l.base, path.Join(config.SourcesSubdir, l.cfg.BGM.File)))
	if err != nil {
		return "", fmt.Errorf("cannot read the soundtrack: %w", err)
	}
	return path.Join(cache.Dir, "vocals-"+sum16(songSum)+".wav"), nil
}

// serviceReady asks the service once per run whether it can work.
func (l *lipsyncStep) serviceReady(ctx context.Context) (bool, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.asked {
		l.asked = true
		switch {
		case l.svc == nil:
			l.why = "the lip-sync service is not set up here"
		default:
			l.ready, l.why = l.svc.Ready(ctx)
		}
	}
	return l.ready, l.why
}

// songStart is the second of the song at which the scene starts: the one the shot of the scene has in sources/shots.json (written by chop/project) or, for a
// scene put in by hand, the sum of the lengths of the scenes before it when they are all silent scenes with a length of their own.
func (l *lipsyncStep) songStart(idx int, scene config.Scene) (float64, error) {
	l.mu.Lock()
	if !l.shotsDone {
		l.shotsDone = true
		l.shots = map[string][2]float64{}
		if data, err := os.ReadFile(joinDir(l.base, path.Join(config.SourcesSubdir, "shots.json"))); err == nil {
			var shots []struct {
				Scene string  `json:"scene"`
				Start float64 `json:"start"`
				End   float64 `json:"end"`
			}
			if json.Unmarshal(data, &shots) == nil {
				for _, s := range shots {
					l.shots[s.Scene] = [2]float64{s.Start, s.End}
				}
			}
		}
	}
	shot, ok := l.shots[scene.ID]
	l.mu.Unlock()
	if ok {
		return shot[0], nil
	}
	var at float64
	for _, s := range l.cfg.Scenes[:idx] {
		if !s.IsSilent() || s.Layer {
			return 0, errors.New("the scene has no place in the song: it is not in sources/shots.json and the scenes before it are not all silent scenes with silence_seconds")
		}
		at += s.SilenceDuration()
	}
	return at, nil
}

// vocalStem makes, once per run and once per song, the vocal stem of the soundtrack with demucs and returns its project-relative path.
func (l *lipsyncStep) vocalStem(ctx context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.vocalsDone {
		return l.vocals, l.vocalsErr
	}
	l.vocals, l.vocalsErr = l.makeVocals(ctx)
	// a failed attempt is not repeated for every scene; a cancelled one is not a failure of the song
	l.vocalsDone = l.vocalsErr == nil || ctx.Err() == nil
	return l.vocals, l.vocalsErr
}

func (l *lipsyncStep) makeVocals(ctx context.Context) (string, error) {
	out, err := l.vocalsTarget()
	if err != nil {
		return "", err
	}
	song := path.Join(config.SourcesSubdir, l.cfg.BGM.File)
	if fi, err := os.Stat(joinDir(l.base, out)); err == nil && fi.Size() > 0 {
		return out, nil
	}
	model, _, err := separate.Model(filepath.FromSlash("models/demucs"))
	if err != nil {
		return "", fmt.Errorf("the voice separator is not installed: %w", err)
	}
	model, _ = filepath.Abs(model)
	l.emitter.PhaseStart("_global", "vocals")
	if err := os.MkdirAll(joinDir(l.base, "tmp"), 0o755); err != nil {
		return "", err
	}
	// the separator reads and writes with absolute paths: the project's directory is the working directory of the programs, not of this one
	stems, _ := filepath.Abs(joinDir(l.base, path.Join("tmp", "lipsync-stems")))
	wav, _ := filepath.Abs(joinDir(l.base, path.Join("tmp", "lipsync-song44k.wav")))
	defer func() { _ = os.RemoveAll(stems); _ = os.Remove(wav) }()
	if _, err := l.run.Run(ctx, "ffmpeg", []string{"-y", "-v", "error", "-i", song, "-vn", "-ac", "2", "-ar", "44100", wav}); err != nil {
		return "", fmt.Errorf("cannot read the soundtrack: %w", err)
	}
	stem, err := (separate.Tool{Runner: l.run, Binary: "demucs", Model: model}).Run(ctx, wav, stems)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(joinDir(l.base, cache.Dir), 0o755); err != nil {
		return "", err
	}
	if err := fsutil.Move(stem, joinDir(l.base, out)); err != nil {
		return "", err
	}
	l.emitter.PhaseEnd("_global", "vocals", out)
	return out, nil
}

// fileSum is the SHA-256 of a file, in hex.
func fileSum(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// sum16 is the first 16 hex digits of the SHA-256 of the parts.
func sum16(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// doDialogue re-syncs a scene that is spoken by lines of dialogue (change add-story-to-film) to the scene's own audio: its voice is the dialogue, not a stem of the
// soundtrack. The service follows one face and cannot tell two apart, so a scene whose lines are said by more than one speaker is left as it is, and the run says
// why; the pauses between the lines are silent in the audio, so the mouth is closed while nobody speaks.
func (l *lipsyncStep) doDialogue(ctx context.Context, scene config.Scene, clip string, seconds float64) (string, error) {
	if n := speakersOf(scene); n > 1 {
		return "", fmt.Errorf("the lines are said by %d speakers and the service cannot tell their faces apart: the scene is left as it is", n)
	}
	voice := path.Join(cache.Dir, fmt.Sprintf("scene_%s.wav", scene.ID))
	slice, out, hit, err := l.plan(ctx, voice, scene, clip, 0, seconds)
	if err != nil {
		return "", err
	}
	if hit {
		l.emitter.Skipped(scene.ID, "lipsync")
		return out, nil
	}
	if ok, why := l.serviceReady(ctx); !ok {
		return "", errors.New(why)
	}
	return l.resync(ctx, scene, clip, slice, out)
}

// speakersOf is how many different people say the lines of a scene (a line with no `who` counts as one speaker by its voice).
func speakersOf(scene config.Scene) int {
	seen := map[string]bool{}
	for _, ln := range scene.Lines {
		who := ln.Who
		if who == "" {
			who = fmt.Sprintf("%s#%v", ln.Voice, ln.Speaker)
		}
		seen[who] = true
	}
	return len(seen)
}
