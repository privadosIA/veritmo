package describe

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
)

// blocks.go: what a vision model sees of a video, block by block, for the shot prompt written from a video (openspec change shot-prompt-from-video). The video
// is cut at its shot changes into blocks of at least MinBlockSeconds and at most MaxBlockSeconds (a longer block is cut in equal pieces), three frames of each
// block go to the model, and the model says what happens in the block and, once, the subject, framing and light of the whole video.

// Limits of the blocks.
const (
	// MinBlockSeconds is the shortest block: a shorter shot is merged into its neighbour.
	MinBlockSeconds = 2.0
	// MaxBlockSeconds is the longest block: a longer one (a long take, or a video with no cut) is cut in equal pieces.
	MaxBlockSeconds = 7.5
	// MaxBlocks is the most blocks: the longest video (assist.MaxVideoSeconds) in pieces of MaxBlockSeconds.
	MaxBlocks = 16
	// FramesPerBlock are the frames of a block that the model sees: its first, its middle and its last.
	FramesPerBlock = 3
)

// BlockView is a block of a video with its frames (PNG).
type BlockView struct {
	ShotRange
	Frames [][]byte
}

// VideoPlan is a video cut into blocks, with the frames of each.
type VideoPlan struct {
	Duration float64
	Blocks   []BlockView
	// Warnings say what was done that the person may not expect (blocks merged to stay within MaxBlocks).
	Warnings []string
	// Cuts are the seconds where the video changes shot (before long shots are cut in pieces).
	Cuts []float64
	// More grabs more frames of block i (from 0), the sharpest and brightest of a spread over it, for the age check. Nil: there are none.
	More func(ctx context.Context, i int) ([][]byte, error)
}

// PlanBlocks cuts a video of dur seconds into blocks at the given cuts: never shorter than MinBlockSeconds, never longer than MaxBlockSeconds (a longer shot, or
// a video with no cut, is cut in equal pieces), at most MaxBlocks. merged is true when shots were joined, or the cuts given up, to stay within MaxBlocks.
func PlanBlocks(cuts []float64, dur float64) (blocks []ShotRange, merged bool) {
	for _, shot := range buildShotsMin(cuts, dur, MinBlockSeconds) {
		blocks = append(blocks, pieces(shot)...)
	}
	// Too many: the two neighbours that make the shortest block are joined, while the result is no longer than a block may be.
	for len(blocks) > MaxBlocks {
		best, length := -1, MaxBlockSeconds+1e-9
		for i := 0; i+1 < len(blocks); i++ {
			if l := blocks[i+1].End - blocks[i].Start; l <= length {
				best, length = i, l
			}
		}
		if best < 0 {
			return pieces(ShotRange{Start: 0, End: dur}), true
		}
		blocks[best].End = blocks[best+1].End
		blocks = append(blocks[:best+1], blocks[best+2:]...)
		merged = true
	}
	return blocks, merged
}

// pieces divides a shot in equal parts of at most MaxBlockSeconds.
func pieces(s ShotRange) []ShotRange {
	n := max(1, int(math.Ceil((s.End-s.Start)/MaxBlockSeconds-1e-9)))
	out := make([]ShotRange, n)
	for i := range out {
		out[i] = ShotRange{Start: s.Start + (s.End-s.Start)*float64(i)/float64(n), End: s.Start + (s.End-s.Start)*float64(i+1)/float64(n)}
	}
	out[n-1].End = s.End
	return out
}

// VideoBlocks cuts the video at path into blocks and grabs the frames of each (scaled to the size sent to the model). The frames live in a temporary folder that
// is removed before it returns. The frames of a block that has lines are taken at the seconds of its lines. A video longer than assist.MaxVideoSeconds is
// ErrInvalidInput.
func (d *Describer) VideoBlocks(ctx context.Context, path string, lines []assist.HeardLine) (VideoPlan, error) {
	if d.Blocks != nil {
		return d.Blocks(ctx, path)
	}
	r := d.Runner
	if r == nil {
		r = runner.NewExecRunner()
	}
	return planVideo(ctx, r, path, lines)
}

func planVideo(ctx context.Context, r runner.CommandRunner, path string, lines []assist.HeardLine) (VideoPlan, error) {
	dur, err := probe.Duration(ctx, r, path)
	if err != nil {
		return VideoPlan{}, fmt.Errorf("%w: cannot read the length of %q: %w", ErrInvalidInput, filepath.Base(path), err)
	}
	secs := dur.Seconds()
	if secs > assist.MaxVideoSeconds {
		return VideoPlan{}, fmt.Errorf("%w: the video lasts %d s and the longest is %d s", ErrInvalidInput, int(secs), assist.MaxVideoSeconds)
	}
	var cuts []float64
	for _, thr := range cutThresholds {
		filter := fmt.Sprintf("select='gt(scene,%.2f)',metadata=print:file=-", thr)
		out, err := r.Run(ctx, "ffmpeg", []string{"-v", "error", "-i", path, "-vf", filter, "-an", "-f", "null", "-"})
		if err != nil {
			return VideoPlan{}, fmt.Errorf("%w: ffmpeg could not read %q: %w", ErrInvalidInput, filepath.Base(path), err)
		}
		cuts = parseCuts(string(out))
		if len(buildShotsMin(cuts, secs, MinBlockSeconds)) <= MaxBlocks {
			break // a less sensitive cut is tried only while there are too many blocks
		}
	}
	blocks, merged := PlanBlocks(cuts, secs)
	plan := VideoPlan{Duration: secs}
	for _, shot := range buildShotsMin(cuts, secs, MinBlockSeconds)[1:] {
		plan.Cuts = append(plan.Cuts, shot.Start)
	}
	if merged {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("the video was read in %d blocks, no more: some shots were merged or the video was cut in equal parts", MaxBlocks))
	}
	dir, err := os.MkdirTemp("", "describe-*")
	if err != nil {
		return VideoPlan{}, err
	}
	defer os.RemoveAll(dir)
	for i, b := range blocks {
		view := BlockView{ShotRange: b}
		for j, at := range frameTimes(b, lines) {
			png, err := grabFrame(ctx, r, path, at, filepath.Join(dir, fmt.Sprintf("b%02d-f%d.png", i, j)))
			if err != nil {
				return VideoPlan{}, err
			}
			view.Frames = append(view.Frames, png)
		}
		plan.Blocks = append(plan.Blocks, view)
	}
	// The video is read again only when the age of a person in a block cannot be judged from its frames.
	plan.More = func(ctx context.Context, i int) ([][]byte, error) { return moreFrames(ctx, r, path, blocks[i]) }
	return plan, nil
}

// frameTimes are the seconds of the three frames of a block. A block with lines is looked at while they are said (at most one second into each), so a change of
// expression is seen; what the lines do not fill are the first, middle and last frame of the block (a little inside it, so the first is not the end of the
// previous shot).
func frameTimes(b ShotRange, lines []assist.HeardLine) []float64 {
	length := b.End - b.Start
	edge := math.Min(0.25, length/6)
	spread := []float64{b.Start + edge, (b.Start + b.End) / 2, b.End - edge - 0.04}
	var said []float64
	for _, l := range lines {
		if l.Start >= b.Start && l.Start < b.End {
			said = append(said, math.Max(b.Start, math.Min(l.Start+math.Min((l.End-l.Start)/2, 1), b.End-0.04)))
		}
	}
	if len(said) == 0 {
		return spread
	}
	if len(said) >= FramesPerBlock {
		return []float64{said[0], said[len(said)/2], said[len(said)-1]}
	}
	for len(said) < FramesPerBlock {
		// The spread frame that is farthest from the ones already chosen.
		best, far := spread[0], -1.0
		for _, s := range spread {
			near := math.MaxFloat64
			for _, c := range said {
				near = math.Min(near, math.Abs(s-c))
			}
			if near > far {
				best, far = s, near
			}
		}
		said = append(said, best)
	}
	sort.Float64s(said)
	return said
}

// MinorBlock is a block of a video that did not pass the age check.
type MinorBlock struct {
	// Block is the number of the block, from 1.
	Block int
	ShotRange
}

// MinorBlocksError says which blocks of a video did not pass the age check: a person in them is, or looks, under 18. Nothing is described; what it adds is where,
// so the person can cut those parts out or try another part of the video. It is an ErrMinor.
type MinorBlocksError struct {
	Blocks []MinorBlock
}

func (e *MinorBlocksError) Error() string {
	return fmt.Sprintf("a person in the video is, or looks, under 18 (people who appear in photos, paintings or screens count too), in %s: nothing was described. "+
		"Cut those parts out of the video, or try another part of it", namedBlocks(e.Blocks))
}

// Unwrap makes it an ErrMinor.
func (e *MinorBlocksError) Unwrap() error { return ErrMinor }

// UnjudgedNudityError is a video in which the age of a person cannot be judged and nudity or a sexual act is seen, or cannot be ruled out: nothing is
// described. It is an ErrMinor.
type UnjudgedNudityError struct {
	Blocks []MinorBlock
}

func (e *UnjudgedNudityError) Error() string {
	return fmt.Sprintf("the age of a person in the video could not be confirmed and there is nudity or a sexual act, or it could not be ruled out, in %s: "+
		"nothing was described", namedBlocks(e.Blocks))
}

// Unwrap makes it an ErrMinor.
func (e *UnjudgedNudityError) Unwrap() error { return ErrMinor }

func namedBlocks(blocks []MinorBlock) string {
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = fmt.Sprintf("block %d (%.1f–%.1f s)", b.Block, b.Start, b.End)
	}
	return strings.Join(parts, ", ")
}

// Seen is what the model said of a video.
type Seen struct {
	Blocks   []assist.VideoBlock
	Look     assist.VideoLook
	Model    string
	Provider string
	// Calls is how many calls were made to the model.
	Calls int
	// Frames is how many different frames of the video were shown to it.
	Frames int
	// SubjectUnknown: the age of a person could not be judged, so the video was described without the person: Look.Subject is empty and no action says
	// anything of them. Unjudged are the parts where it could not.
	SubjectUnknown bool
	Unjudged       []ShotRange
}

var blockSystem = "You are shown three frames (the first, the middle and the last) of ONE block of a video, in time order. " +
	edition.DescribeLiteral() +
	"Say what happens in the block: what the subject does, how it moves, and any movement of the camera. Write only what the frames show: " +
	"no sounds, words, names, feelings or story that you cannot see. " +
	`Answer only JSON with the keys "action" and "face". "action" is one or two sentences in English, 15 to 45 words. ` +
	`"face" is true when the face of a person or character is visible in the block and false otherwise.`

var videoLookSystem = "You are shown frames of ONE video. " + edition.DescribeLiteral() +
	"Describe the video as a whole, in English, for a director who will remake it. " +
	`Answer only JSON with the keys "subject", "framing" and "lighting". "subject" says who or what is on screen, 15 to 40 words. ` +
	`"framing" says the shot size, the camera position and whether the camera moves, 10 to 30 words. ` +
	`"lighting" says the light, the colours and the look, 10 to 30 words. Write only what the frames show.`

// Instructions for a video in which the age of a person could not be judged. They are the same in every edition: nothing literal is asked for.
var blockNeutralSystem = "You are shown three frames (the first, the middle and the last) of ONE block of a video, in time order. " +
	"Say what happens in the block: the movement, the camera, the place and the light. Call any person only \"the subject\" and say NOTHING of the subject's " +
	"body, face, hair, skin, clothes, age or sex. Write only what the frames show: no sounds, words, names, feelings or story that you cannot see. " +
	`Answer only JSON with the keys "action" and "face". "action" is one or two sentences in English, 10 to 40 words. ` +
	`"face" is true when a face is visible in the block and false otherwise.`

var videoLookNeutralSystem = "You are shown frames of ONE video. Describe how it is filmed, in English, for a director who will remake it. Say NOTHING of " +
	"any person: no body, face, hair, skin, clothes, age or sex. " +
	`Answer only JSON with the keys "framing" and "lighting". "framing" says the shot size, the camera position and whether the camera moves, 10 to 30 words. ` +
	`"lighting" says the place, the light, the colours and the look, 10 to 30 words. Write only what the frames show.`

// videoTimeout bounds the work of the vision model on a video: up to MaxBlocks blocks, each with its age check and its description.
const videoTimeout = 20 * time.Minute

// SeeVideo shows the frames of a plan to the vision model. Every block goes through the age check first (see checkVideo), then each block is described and the
// whole video is, once, from its first, a middle and its last frame. When the age of a person cannot be judged the video is described without the person.
// A model that declines is reported (ErrRefused), never replaced with an invented text. The model is unloaded when it ends.
func (d *Describer) SeeVideo(ctx context.Context, plan VideoPlan, opts Options) (Seen, error) {
	if len(plan.Blocks) == 0 {
		return Seen{}, fmt.Errorf("%w: no picture to describe", ErrInvalidInput)
	}
	timeout := d.Timeout
	if timeout == 0 {
		timeout = videoTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	model, models, err := d.pickModel(ctx, opts)
	if err != nil {
		return Seen{}, err
	}
	// One description per block and the look of the whole video (the age checks are the local judge's).
	if err := d.checkCalls(len(plan.Blocks) + 1); err != nil {
		return Seen{}, err
	}
	defer d.unload(model)
	defer d.releaseJudge(model)

	ages, err := d.checkVideo(ctx, plan)
	if err != nil {
		return Seen{}, err
	}
	d.releaseJudge(model)
	seen := Seen{Model: model, Provider: d.providerID(), Calls: ages.calls, Frames: ages.frames, SubjectUnknown: len(ages.unjudged) > 0, Unjudged: ages.unjudged}
	blockPrompt, lookPrompt := blockSystem, videoLookSystem
	if seen.SubjectUnknown {
		blockPrompt, lookPrompt = blockNeutralSystem, videoLookNeutralSystem
	}
	for i, b := range plan.Blocks {
		out, err := d.chatImages(ctx, model, blockPrompt, fmt.Sprintf("Block %d of %d, from second %.1f to %.1f.", i+1, len(plan.Blocks), b.Start, b.End), b.Frames, true, 300)
		seen.Calls++
		if err != nil {
			return Seen{}, err
		}
		action, face, err := readBlock(out)
		if err != nil {
			return Seen{}, d.refusal(ctx, model, models)
		}
		seen.Blocks = append(seen.Blocks, assist.VideoBlock{Start: b.Start, End: b.End, Action: action, Face: face})
	}
	out, err := d.chatImages(ctx, model, lookPrompt, "Describe this video.", spreadFrames(plan), true, 400)
	seen.Calls++
	if err != nil {
		return Seen{}, err
	}
	seen.Look, err = readLook(out)
	if err != nil {
		return Seen{}, d.refusal(ctx, model, models)
	}
	if seen.SubjectUnknown {
		seen.Look.Subject = "" // whatever the model said of the person is not kept
	}
	return seen, nil
}

// spreadFrames are three frames spread over the video (the first of the first block, the middle of the middle one, the last of the last one).
func spreadFrames(plan VideoPlan) [][]byte {
	first, mid, last := plan.Blocks[0], plan.Blocks[len(plan.Blocks)/2], plan.Blocks[len(plan.Blocks)-1]
	return [][]byte{first.Frames[0], mid.Frames[len(mid.Frames)/2], last.Frames[len(last.Frames)-1]}
}

// readBlock reads the model's answer for a block. An answer that is not the JSON but is a description is taken as the action, with no face; a refusal, or
// something too short to describe anything, is an error.
func readBlock(out string) (action string, face bool, err error) {
	var a struct {
		Action string `json:"action"`
		Face   bool   `json:"face"`
	}
	if raw := assist.ExtractJSONObject(out); raw != "" && json.Unmarshal([]byte(raw), &a) == nil {
		action = assist.Clean(a.Action, false)
		if !blockActionOK(action) {
			return "", false, fmt.Errorf("%w: no description of the block", ErrRefused)
		}
		return action, a.Face, nil
	}
	action = assist.Clean(out, false)
	if !blockActionOK(action) {
		return "", false, fmt.Errorf("%w: no description of the block", ErrRefused)
	}
	return action, false, nil
}

// blockActionOK reports a description of a block (a refusal, or fewer than five words, is not).
func blockActionOK(s string) bool {
	return !assist.IsRefusal(s) && len(strings.Fields(s)) >= 5
}

func readLook(out string) (assist.VideoLook, error) {
	var l struct {
		Subject  string `json:"subject"`
		Framing  string `json:"framing"`
		Lighting string `json:"lighting"`
	}
	raw := assist.ExtractJSONObject(out)
	if raw == "" || json.Unmarshal([]byte(raw), &l) != nil {
		return assist.VideoLook{}, fmt.Errorf("%w: no description of the video", ErrRefused)
	}
	look := assist.VideoLook{
		Subject:  assist.Clean(l.Subject, false),
		Framing:  assist.Clean(l.Framing, false),
		Lighting: assist.Clean(l.Lighting, false),
	}
	if assist.IsRefusal(look.Subject) || (look.Subject == "" && look.Framing == "" && look.Lighting == "") {
		return assist.VideoLook{}, fmt.Errorf("%w: no description of the video", ErrRefused)
	}
	return look, nil
}
