package videoedit

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks/skeleton"
	"veritmo/internal/platform/reason"
	"veritmo/internal/video/depthfigure"
	"veritmo/internal/video/videovision"
)

// What motion control makes: a clip at 16 frames per second, of 2 to 5 seconds as the card allows (see motionplan.go).
const (
	// MotionFrames is the shortest clip (about 2 seconds), and the least a motion of the library has.
	MotionFrames = 33
	MotionFPS    = 16
	// MotionSeconds is the length of the shortest window of a source.
	MotionSeconds = float64(MotionFrames) / MotionFPS
	// ControlDilate is how many pixels the mask of the people is grown by before it cuts the depth.
	ControlDilate = 4
)

// ControlDir is the folder of a video-edit project where the control made when the request was accepted is kept.
const ControlDir = "control"

// ErrNoPeople says that nobody is in the frames the control is taken from.
var ErrNoPeople = reason.New(ReasonNoPeople, nil, errors.New("no person was found in the part of the video the motion is taken from: motion control moves the movement of people"))

// ShapeFor is the size of the clip for a reference picture: the shape of the picture among the three the model was
// measured near (about 400 000 pixels, both sides multiples of 16): landscape 832x480, portrait 480x832 or square 640x640.
func ShapeFor(pictureW, pictureH int) (w, h int) {
	if pictureW <= 0 || pictureH <= 0 {
		return 832, 480
	}
	switch r := float64(pictureW) / float64(pictureH); {
	case r >= 1.5: // 3:2, 16:9, wider
		return 832, 480
	case r <= 0.67: // 2:3, 9:16, narrower
		return 480, 832
	}
	return 640, 640
}

// windowArgs extracts the window of the video the control is taken from: frames at 16 per second from start, the
// picture fitted into w x h with black bars (never cut: the whole of every person is needed).
func windowArgs(video string, start float64, w, h, frames int, dir string) []string {
	filter := fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black,setsar=1", MotionFPS, w, h, w, h)
	return []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", trimFloat(start), "-i", video, "-an", "-t", trimFloat(float64(frames)/MotionFPS + 0.25),
		"-vf", filter, "-frames:v", fmt.Sprint(frames), filepath.Join(dir, "%04d.png")}
}

// CheckControlDir checks that a folder holds what sd needs as a control video: 33 PNG of three channels (it refuses a
// grey one and takes an empty or short folder for no control at all, which looks like a success and is not), all of
// one size.
func CheckControlDir(dir string) error { return checkControlFrames(dir, MotionFrames) }

// checkControlFrames is CheckControlDir for a control of n frames (a motion of the library has as many as its video).
func checkControlFrames(dir string, n int) error {
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	sort.Strings(files)
	if len(files) != n || n == 0 {
		return fmt.Errorf("the control has %d frames, not %d", len(files), n)
	}
	var w, h int
	for i, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			return err
		}
		cfg, _, err := image.DecodeConfig(fh)
		_ = fh.Close()
		if err != nil {
			return fmt.Errorf("the control frame %s is not a picture: %w", filepath.Base(f), err)
		}
		if cfg.ColorModel != color.RGBAModel {
			return fmt.Errorf("the control frame %s is not an RGB picture of three channels", filepath.Base(f))
		}
		if i == 0 {
			w, h = cfg.Width, cfg.Height
		} else if cfg.Width != w || cfg.Height != h {
			return fmt.Errorf("the control frame %s is %dx%d, the first is %dx%d", filepath.Base(f), cfg.Width, cfg.Height, w, h)
		}
	}
	return nil
}

// PrepareControl takes the window of a video, asks the vision service for the control (the depth of the people,
// black elsewhere) and checks it. It refuses with ErrNoPeople when nobody is in any of its frames, before anything
// heavy is started. framesDir and controlDir are folders of the caller's, created here.
func PrepareControl(ctx context.Context, v Vision, video string, start float64, w, h, frames int, framesDir, controlDir string) (videovision.Summary, error) {
	if v == nil {
		return videovision.Summary{}, fmt.Errorf("the vision service is not set up")
	}
	for _, d := range []string{framesDir, controlDir} {
		if err := os.RemoveAll(d); err != nil {
			return videovision.Summary{}, err
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			return videovision.Summary{}, err
		}
	}
	if err := runFFmpeg(ctx, windowArgs(video, start, w, h, frames, framesDir)); err != nil {
		return videovision.Summary{}, err
	}
	if got, _ := filepath.Glob(filepath.Join(framesDir, "*.png")); len(got) < frames {
		return videovision.Summary{}, fmt.Errorf("the video has only %d frames from %.1f s on: motion control needs %d (%.1f s)", len(got), start, frames, float64(frames)/MotionFPS)
	}
	sum, err := v.Control(ctx, framesDir, controlDir, ControlDilate)
	if err != nil {
		return videovision.Summary{}, err
	}
	if sum.FramesWithoutPeople != nil && *sum.FramesWithoutPeople >= sum.Frames {
		return sum, ErrNoPeople
	}
	if err := checkControlFrames(controlDir, frames); err != nil {
		return sum, err
	}
	return sum, nil
}

// PictureShape reads the size of a reference picture and gives the size of the clip.
func (c *Catalog) PictureShape(ctx context.Context, picture string) (int, int, error) {
	info, err := c.Probe(ctx, picture)
	if err != nil {
		return 0, 0, fmt.Errorf("the reference picture cannot be read: %w", err)
	}
	w, h := ShapeFor(info.Width, info.Height)
	return w, h, nil
}

// --- the run ----------------------------------------------------------------------------------------

// The files of the video models, in models/video. The 14B is VACE-Fun of Wan 2.2 (two experts, quantised) with the 4-step LoRAs of lightx2v; the 1.3B
// is Wan 2.1 VACE (the safetensors of Comfy-Org: the GGUF versions do not load, they lack vace_patch_embedding.weight). Both use the same VAE and text
// encoder.
const (
	Vace14BLow      = "Wan2.2-VACE-Fun-A14B-low-noise-Q4_K_S.gguf"
	Vace14BHigh     = "Wan2.2-VACE-Fun-A14B-high-noise-Q4_K_S.gguf"
	Vace14BLoRALow  = "wan2.2_t2v_A14b_low_noise_lora_rank64_lightx2v_4step_1217.safetensors"
	Vace14BLoRAHigh = "wan2.2_t2v_A14b_high_noise_lora_rank64_lightx2v_4step_1217.safetensors"
	VaceModel       = "wan2.1_vace_1.3B_fp16.safetensors"
	VaceVAE         = "wan_2.1_vae.safetensors"
	VaceEncoder     = "umt5-xxl-encoder-Q8_0.gguf"
	// MotionModelsDir is where they are, relative to the project root (the run's folder links it).
	MotionModelsDir = "models/video"
	// MinVRAMMB is the memory of a card the small model needs: it peaked at 5.5 GB at 832x480, and a little room.
	MinVRAMMB = 6144
	// program14B runs the 14B: the second sd of the product (SD_VARIANT=ideogram bash scripts/build-sd.sh), the one that loads Wan2.2 VACE-Fun.
	program14B = "sd-ideogram"
)

var (
	vaceFiles   = []string{VaceModel, VaceVAE, VaceEncoder}
	vace14Files = []string{Vace14BLow, Vace14BHigh, Vace14BLoRALow, Vace14BLoRAHigh, VaceVAE, VaceEncoder}
)

// runSD runs a stable-diffusion.cpp program in dir with the environment given on top of the process's own (the
// Catalog's RunSD, which a test replaces: the program takes minutes and a graphics card).
func runSD(ctx context.Context, program, dir string, env, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		tail := strings.TrimSpace(string(out))
		if len(tail) > 700 {
			tail = tail[len(tail)-700:]
		}
		return out, fmt.Errorf("%s failed: %w: %s", program, err, tail)
	}
	return out, nil
}

// filesMissing names the files that are not in the folder.
func filesMissing(dir string, files []string) []string {
	var out []string
	for _, f := range files {
		if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			out = append(out, f)
		}
	}
	return out
}

// motionModelMissing says why the model cannot run on this machine ("" when it can): its program and its files.
func (c *Catalog) motionModelMissing(engine string) string {
	program, files, build := "sd", vaceFiles, "run scripts/build-sd.sh"
	name := "Wan 2.1 VACE 1.3B"
	if engine == EngineVace14B {
		program, files, build = program14B, vace14Files, "run SD_VARIANT=ideogram bash scripts/build-sd.sh"
		name = "VACE 14B"
	}
	if _, err := c.LookPath(program); err != nil {
		return fmt.Sprintf("%s (stable-diffusion.cpp) is not installed, and %s needs it: %s", program, name, build)
	}
	if missing := filesMissing(MotionModelsDir, files); len(missing) > 0 {
		return fmt.Sprintf("%s: the model file %s is missing from %s", name, strings.Join(missing, ", "), MotionModelsDir)
	}
	return ""
}

// motionAvailable is motionUnavailable as the pair every tool answers.
func (c *Catalog) motionAvailable() (bool, string) {
	if err := c.motionUnavailable(); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// motionUnavailable is why the tool cannot be used, nil when it can: ffmpeg, a card with room, the program and the files of the model
// that card takes, and somebody to check the age. It says which of them is not there. The vision service is only
// needed to take the movement from a video.
func (c *Catalog) motionUnavailable() error {
	if ok, why := ffmpegAvailable(); !ok {
		return Refusef(ReasonNotInstalled, nil, "%s", why)
	}
	cards, err := c.Cards()
	if err != nil {
		return Refusef(ReasonNoCard, nil, "%w", err)
	}
	best := BiggestCard(cards)
	engine, _ := MotionModelFor(best.TotalMB)
	if engine == "" {
		return Refusef(ReasonNoCard, Values{"needed_mb": MinVRAMMB, "total_mb": best.TotalMB},
			"it needs a graphics card with %.1f GB and the biggest one has %.1f GB", float64(MinVRAMMB)/1024, float64(best.TotalMB)/1024)
	}
	if why := c.motionModelMissing(engine); why != "" {
		return Refusef(ReasonNotInstalled, nil, "%s", why)
	}
	if c.Age == nil {
		return Refusef(ReasonAgeModel, nil, "there is nobody to check the age")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := c.Age.Ready(ctx); err != nil {
		return Refusef(ReasonAgeModel, nil, "%w", err)
	}
	return nil
}

var loraTag = regexp.MustCompile(`<lora:[^>]*>`)

func motionPrompt(prompt string) string {
	if prompt = strings.TrimSpace(loraTag.ReplaceAllString(prompt, "")); prompt == "" {
		return "the people of the picture move, natural soft lighting, photograph"
	}
	return prompt
}

// sdArgs is the recipe of the small model, measured on 2026-11-06 (Wan 2.1 VACE 1.3B, 20 steps, 317 s for 33 frames on
// an RTX 5060 Ti and 5.5 GB of video memory): the control video is a folder of frames, the picture is the reference, and
// the strength says how much the motion rules. The model paths are relative to the folder sd runs in (the project's).
func sdArgs(w, h, frames int, picture, control, prompt string, strength, guidance float64, out string) []string {
	return []string{
		"-M", "vid_gen",
		"--diffusion-model", MotionModelsDir + "/" + VaceModel,
		"--vae", MotionModelsDir + "/" + VaceVAE,
		"--t5xxl", MotionModelsDir + "/" + VaceEncoder,
		"-W", fmt.Sprint(w), "-H", fmt.Sprint(h),
		"--steps", "20", "--cfg-scale", trimFloat(guidance), "--sampling-method", "euler",
		"--diffusion-fa", "--vae-tiling", "--offload-to-cpu",
		"-i", picture, "--control-video", control,
		"--vace-strength", trimFloat(strength), "--video-frames", fmt.Sprint(frames),
		"-p", motionPrompt(prompt), "-o", out,
	}
}

// sdArgs14B is the recipe of the 14B as measured on 2026-12-27: 4 and 4 steps with the distilled LoRAs, no guidance,
// the text encoder on the processor and the memory held to a budget (GiB).
func sdArgs14B(w, h, frames int, picture, control, prompt string, strength, budget float64, out string) []string {
	lora := func(name string) string { return strings.TrimSuffix(name, ".safetensors") }
	return []string{
		"-M", "vid_gen",
		"--diffusion-model", MotionModelsDir + "/" + Vace14BLow,
		"--high-noise-diffusion-model", MotionModelsDir + "/" + Vace14BHigh,
		"--vae", MotionModelsDir + "/" + VaceVAE,
		"--t5xxl", MotionModelsDir + "/" + VaceEncoder,
		"--lora-model-dir", MotionModelsDir,
		"-W", fmt.Sprint(w), "-H", fmt.Sprint(h),
		"--cfg-scale", "1", "--sampling-method", "euler", "--steps", "4", "--high-noise-steps", "4", "--flow-shift", "5",
		"--diffusion-fa", "--vae-tiling", "--offload-to-cpu", "--backend", "te=cpu", "--max-vram", trimFloat(budget),
		"-i", picture, "--control-video", control,
		"--vace-strength", trimFloat(strength), "--video-frames", fmt.Sprint(frames),
		"-p", motionPrompt(prompt) + "<lora:" + lora(Vace14BLoRALow) + ":1><lora:|high_noise|" + lora(Vace14BLoRAHigh) + ":1>",
		"-o", out,
	}
}

// countFrames counts the frames of a video by decoding it.
func countFrames(ctx context.Context, path string) (int, error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", path).Output()
	if err != nil {
		return 0, err
	}
	var n int
	if _, err := fmt.Sscan(strings.TrimSpace(string(out)), &n); err != nil {
		return 0, fmt.Errorf("ffprobe did not say how many frames: %q", out)
	}
	return n, nil
}

// lengthsUpTo are the pictures of the clips of seconds and shorter, longest first.
func lengthsUpTo(seconds int) []int {
	var out []int
	for s := seconds; s >= MinMotionSeconds; s-- {
		out = append(out, FramesFor(s))
	}
	return out
}

// KeptPoses reads a kept movement as the file the program exports and gives its moments at MotionFPS, starting facing the camera unless the sentence
// it was written with asks otherwise, and slowed where the head would move too fast to be drawn.
func KeptPoses(file []byte) ([]skeleton.Pose, error) {
	kept, err := gestures.Import(file)
	if err != nil {
		return nil, err
	}
	poses, err := depthfigure.Poses(kept.Motion, MotionFPS)
	if err != nil {
		return nil, err
	}
	depthfigure.Face(poses, depthfigure.Facing(kept.Say, kept.EN, kept.You))
	return depthfigure.Slow(poses, MotionFPS), nil
}

// memoryFor waits until the card has the memory free for a clip of that length (the judge of the age has just been
// unloaded) and gives the budget of sd.
func (c *Catalog) memoryFor(ctx context.Context, card string, seconds int) (float64, error) {
	deadline := time.Now().Add(c.Settle)
	for {
		cards, err := c.Cards()
		if err != nil {
			return 0, err
		}
		now := cardNamed(cards, card)
		budget, ok := MemoryBudget(now.FreeMB, seconds)
		if ok {
			return budget, nil
		}
		if !time.Now().Before(deadline) {
			return 0, errNoRoom(now, seconds)
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// errNoRoom says that a card has not the memory free for a clip of that length.
func errNoRoom(card Card, seconds int) error {
	return Refusef(ReasonMemory, Values{"needed_mb": NeededFreeMB(seconds), "free_mb": card.FreeMB},
		"a clip of %d s does not fit: the %s has %.1f GB of video memory free and it needs %.1f", seconds, card.Name,
		float64(card.FreeMB)/1024, float64(NeededFreeMB(seconds))/1024)
}

// NoRoom is errNoRoom for whoever refuses before a run.
func NoRoom(card Card, seconds int) error { return errNoRoom(card, seconds) }

func (c *Catalog) runMotionControl(ctx context.Context, job Job) (Result, error) {
	if job.Image == "" {
		return Result{}, fmt.Errorf("motion control needs a reference picture")
	}
	if job.Video == "" && job.Motion == "" && job.Gesture == "" {
		return Result{}, fmt.Errorf("motion control needs a video, a motion of the library or a kept movement")
	}
	w, h, err := c.PictureShape(ctx, job.Image)
	if err != nil {
		return Result{}, err
	}
	start := Float(job.Settings, "start")

	// the card, its model and the length
	cards, err := c.Cards()
	if err != nil {
		return Result{}, err
	}
	card := cardNamed(cards, job.GPU)
	engine, window := MotionModelFor(card.TotalMB)
	most := MotionLimit(card.TotalMB)
	if engine == "" {
		return Result{}, fmt.Errorf("the %s has not the memory motion control needs", card.Name)
	}
	if why := c.motionModelMissing(engine); why != "" {
		return Result{}, errors.New(why)
	}
	var poses []skeleton.Pose
	var lib Library
	slowed := 0.0 // the seconds a kept movement was made longer by, not to move too fast
	available := FramesFor(MaxMotionSeconds)
	switch {
	case job.Gesture != "":
		raw, err := os.ReadFile(job.Gesture)
		if err != nil {
			return Result{}, fmt.Errorf("the movement is not there: %w", err)
		}
		if poses, err = KeptPoses(raw); err != nil {
			return Result{}, err
		}
		if kept, err := gestures.Import(raw); err == nil {
			// the take has up to two poses fewer than the movement: less than that is no stretching
			slowed = float64(len(poses)-1)/MotionFPS - float64(kept.Motion.Frames())/gestures.MotionFPS
		}
		available = len(poses) - int(start*MotionFPS+.5)
	case job.Motion != "":
		if lib = c.LibraryOf(); lib == nil {
			return Result{}, fmt.Errorf("the library of motions is not set up")
		}
		n, err := lib.Pictures(job.Motion)
		if err != nil {
			return Result{}, err
		}
		available = n - int(start*MotionFPS+.5)
	default:
		info, err := c.Probe(ctx, job.Video)
		if err != nil {
			return Result{}, fmt.Errorf("the video cannot be read: %w", err)
		}
		if info.Duration > 0 {
			available = int((info.Duration-start)*MotionFPS + .5)
		}
	}
	seconds, filled := Int(job.Settings, "seconds"), SecondsOfFrames(available)
	if job.Gesture != "" {
		filled = SecondsFilled(available) // the last pose can be held a moment
	}
	switch {
	case filled == 0:
		return Result{}, fmt.Errorf("a clip of %d s from %g s on does not fit: the movement lasts %.1f s", MinMotionSeconds, start, float64(max(available+int(start*MotionFPS+.5), 0))/MotionFPS)
	case seconds > most:
		return Result{}, fmt.Errorf("the %s makes clips of up to %d s", card.Name, most)
	case seconds > filled:
		return Result{}, fmt.Errorf("the movement fills %d s from %g s on, not %d", filled, start, seconds)
	case seconds == 0:
		seconds = min(filled, window) // a joined clip takes several runs: it is asked for
	}

	res := Result{Engine: engine}
	note := func(code string, values Values, format string, args ...any) {
		res.addNote(code, values, format, args...)
	}
	warn := func(code string, values Values, format string, args ...any) {
		text := res.addNote(code, values, format, args...)
		if job.Warn != nil {
			job.Warn(text)
		}
	}
	work, err := workDir(job, "motion")
	if err != nil {
		return Result{}, err
	}

	// before anything is drawn
	cut, cleared, err := c.checkAges(ctx, job, start, seconds, work)
	if err != nil {
		return Result{}, err
	}
	if said := Str(job.Settings, "framing"); said != "" && said != FramingAuto {
		cut = said
	}
	frame, read, err := c.personFrame(ctx, job.Image, cut, w, h, work)
	if err != nil {
		return Result{}, err
	}
	if !read {
		frame = standardFrame(cut, w, h)
		if cut == "" && job.Gesture != "" {
			warn(NoteFramingUnread, nil, "what the picture shows of the person could not be read: a whole body is taken (say `framing` if it is not)")
		}
	}

	control := filepath.Join(work, "control")
	switch {
	case job.Gesture != "":
		first := int(start*MotionFPS + .5)
		for _, join := range sharedPictures(PiecesOf(FramesFor(seconds), FramesFor(window))) {
			if depthfigure.SideOrBack(poses[min(first+join[0], len(poses)-1):min(first+join[1], len(poses))]) {
				seconds = window
				warn(NoteJoinShortened, Values{"seconds": seconds}, "the movement is not facing the camera where two pieces would be joined, which draws a face on a back: the clip was made shorter, %d s, in one run", seconds)
				break
			}
		}
		if first < len(poses) && depthfigure.TurnsItsBack(poses[first:min(first+FramesFor(seconds), len(poses))]) {
			warn(NoteTurnsBack, nil, "the movement turns its back to the camera: the model does not always follow it, and the person may stay facing the front")
		}
		if said := Str(job.Settings, "body"); said != "" && said != BodyAuto {
			frame.Build = depthfigure.Build(said)
		} else if frame.Build == "" {
			frame.Build = depthfigure.Medium
			warn(NoteBodyUnmeasured, nil, "how broad the person of the picture is could not be measured: a medium body is used (say `body`: slim, medium or broad)")
		} else {
			note(NoteBodyFromPicture, Values{"body": string(frame.Build)}, "the body of the control is %s, as the person of the picture", frame.Build)
		}
		plan, err := depthfigure.Arrange(poses, first, lengthsUpTo(seconds), frame, w, h)
		if err != nil {
			return Result{}, err
		}
		if err := depthfigure.Draw(plan, w, h, control, ctx.Err); err != nil {
			return Result{}, err
		}
		if plan.Travel > 0 {
			warn(NoteTravel, Values{"metres": plan.Travel, "smallest_percent": plan.Smallest * 100}, "the movement goes %.1f m: at its farthest the figure is at %.0f %% of its size in the picture", plan.Travel, plan.Smallest*100)
		}
		if plan.Cut {
			warn(NoteFarShortened, Values{"seconds": (len(plan.Poses) - 1) / MotionFPS}, "the clip was made shorter, %d s, so that the figure does not start too small", (len(plan.Poses)-1)/MotionFPS)
		}
		switch {
		case plan.Leaves:
			warn(NoteLeavesPicture, Values{"figure_percent": plan.Zoom * 100}, "in part of the clip the movement takes the head, the hands or the feet out of the picture, even with the figure at %.0f %% of its size", plan.Zoom*100)
		case plan.Zoom < 1:
			note(NoteFigureSmaller, Values{"figure_percent": plan.Zoom * 100}, "the figure was made smaller, %.0f %% of its size in the picture, so that the whole movement is inside it", plan.Zoom*100)
		case plan.Moved:
			note(NoteFigureMoved, nil, "the figure was moved so that the whole movement is inside the picture")
		}
		seconds = (len(plan.Poses) - 1) / MotionFPS
		if slowed > .2 {
			note(NoteMovementSlowed, Values{"extra_seconds": slowed}, "the fast parts of the movement were slowed so that the face stays sharp: it lasts %.1f s more", slowed)
		}
		note(NoteKeptMovementUsed, Values{"from": start, "frames": len(plan.Poses), "fps": MotionFPS}, "the kept movement is used from %.1f s, %d frames at %d per second", start, len(plan.Poses), MotionFPS)
	case job.Motion != "":
		// A motion of the library has its control made: a window of it is cut and fitted to the picture's shape. The
		// vision service does no work.
		win, err := lib.Window(job.Motion, start, FramesFor(seconds))
		if err != nil {
			return Result{}, err
		}
		if err := RefitControl(ctx, win, w, h, control); err != nil {
			return Result{}, err
		}
		note(NoteMotionUsed, Values{"motion": job.Motion, "from": win.From, "to": win.To, "frames": FramesFor(seconds), "fps": MotionFPS}, "the motion %s is used from %.1f to %.1f s, %d frames at %d per second", job.Motion, win.From, win.To, FramesFor(seconds), MotionFPS)
	default:
		frames := FramesFor(seconds)
		note(NoteVideoMotionUsed, Values{"from": start, "to": start + float64(seconds), "frames": frames, "fps": MotionFPS}, "the motion is taken from %.1f to %.1f s of the video, %d frames at %d per second", start, start+float64(seconds), frames, MotionFPS)
		if err := os.MkdirAll(control, 0o755); err != nil {
			return Result{}, err
		}
		// The control the request made is used when it is there and fits; otherwise it is made now.
		made := filepath.Join(job.Dir, ControlDir)
		if err := checkControlFrames(made, frames); err == nil && controlHasSize(made, w, h) {
			if err := copyFrames(made, control); err != nil {
				return Result{}, err
			}
		} else {
			v, verr := c.requireVision()
			if verr != nil {
				return Result{}, verr
			}
			if _, err := PrepareControl(ctx, v, job.Video, start, w, h, frames, filepath.Join(work, "frames"), control); err != nil {
				return Result{}, err
			}
		}
	}
	if job.Gesture == "" && (read || cut != "") {
		used, why, err := reframeControl(control, frame, w, h, lengthsUpTo(seconds))
		if err != nil {
			return Result{}, err
		}
		if used < FramesFor(seconds) {
			seconds = (used - 1) / MotionFPS
			warn(NoteSourcePeopleShorter, Values{"seconds": seconds, "cause": causeOf(why)}, "the clip was made shorter, %d s: %s", seconds, why)
		} else if why != "" {
			warn(NoteSourcePeopleInClip, Values{"cause": causeOf(why)}, "in the clip %s", why)
		}
	}
	frames := FramesFor(seconds)
	// A folder that is empty or short does not make sd fail: it makes a picture-to-video clip, which looks like a success
	// and is not one. It is checked once more right before sd is launched.
	if err := checkControlFrames(control, frames); err != nil {
		return Result{}, fmt.Errorf("the control is not what sd needs: %w", err)
	}

	gen, err := workDir(job, "motion-clip")
	if err != nil {
		return Result{}, err
	}
	// the card is named whenever there is one to name: a clip planned for a card must not land on another
	var env []string
	if job.GPU != "" || len(cards) > 1 {
		env = append(env, "CUDA_DEVICE_ORDER=PCI_BUS_ID", "CUDA_VISIBLE_DEVICES="+card.Index)
	}
	prompt, strength := Str(job.Settings, "prompt"), Float(job.Settings, "strength")
	pieces := PiecesOf(frames, FramesFor(window))
	res.Pieces = pieces
	budget := 0.0
	if engine == EngineVace14B {
		if budget, err = c.memoryFor(ctx, card.Index, PieceSeconds(pieces)); err != nil {
			return Result{}, err
		}
	} else {
		warn(NoteSmallModel, nil, "made with the small model (1.3B), which comes out worse, with burnt colours and a face that changes: a card with 12 GB or more makes it with the 14B")
	}
	run := func(control, reference string, pictures int, out string) (string, error) {
		// sd is given the person only when the check let their picture through
		if err := cleared.Covers(job.Image); err != nil {
			return "", err
		}
		program, args := "sd", sdArgs(w, h, pictures, reference, control, prompt, strength, Float(job.Settings, "guidance"), out)
		if engine == EngineVace14B {
			program, args = program14B, sdArgs14B(w, h, pictures, reference, control, prompt, strength, budget, out)
		}
		if _, err := c.RunSD(ctx, program, job.Dir, env, args); err != nil {
			return "", err
		}
		written, _ := filepath.Glob(out + "*") // sd writes motion.mp4 as motion.mp4.avi
		if len(written) == 0 {
			return "", fmt.Errorf("sd finished without writing a video")
		}
		return written[0], nil
	}
	var made []string // what ffmpeg reads the clip from
	if len(pieces) == 1 {
		video, err := run(control, job.Image, frames, filepath.Join(gen, "motion.mp4"))
		if err != nil {
			return Result{}, err
		}
		made = []string{"-i", video}
	} else {
		note(NoteJoinedPieces, Values{"run_seconds": window, "pieces": len(pieces), "pictures": joinPictures}, "the card makes up to %d s in one run: the clip is made in %d pieces joined over %d pictures each", window, len(pieces), joinPictures)
		dir, err := joinedClip(ctx, control, job.Image, frames, pieces, gen, run)
		if err != nil {
			return Result{}, err
		}
		made = []string{"-framerate", fmt.Sprint(MotionFPS), "-i", filepath.Join(dir, "%04d.png")}
	}
	result := filepath.Join(job.OutDir, ResultName)
	encode := append([]string{"-hide_banner", "-loglevel", "error", "-y"}, made...)
	encode = append(encode, "-an", "-c:v", "libx264", "-preset", "medium", "-crf", "16", "-pix_fmt", "yuv420p", "-movflags", "+faststart", result)
	if err := runFFmpeg(ctx, encode); err != nil {
		return Result{}, err
	}
	n, err := countFrames(ctx, result)
	if err != nil {
		return Result{}, err
	}
	if n != frames {
		_ = os.Remove(result)
		return Result{}, fmt.Errorf("the clip has %d frames, not the %d it should: it is not offered", n, frames)
	}
	return c.finish(ctx, job, res, ResultName, "mp4")
}

// copyFrames copies the pictures of a control into dst.
func copyFrames(src, dst string) error {
	files, _ := filepath.Glob(filepath.Join(src, "*.png"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, filepath.Base(f)), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// controlHasSize says whether the control frames are w x h.
func controlHasSize(dir string, cw, ch int) bool {
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	if len(files) == 0 {
		return false
	}
	f, err := os.Open(files[0])
	if err != nil {
		return false
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	return err == nil && cfg.Width == cw && cfg.Height == ch
}
