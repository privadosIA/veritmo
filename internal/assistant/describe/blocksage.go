package describe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/platform/runner"
)

// blocksage.go: the age check of a video (openspec change shot-prompt-from-video, 2.3). Looking under 18, in any frame looked at, stops everything. An age that
// cannot be judged (a face covered, turned away, dark or far) is looked at again in more frames; if it still cannot, the video is described without the person,
// unless there is nudity.

// Frames of the second look at a block: moreCandidates are spread over it and the moreFramesKept best are tried, one at a time.
const (
	moreCandidates = 12
	moreFramesKept = 4
)

// videoAges is what the age check of a video decided.
type videoAges struct {
	// unjudged are the parts where the age of a person could not be judged; empty when the whole video can be described.
	unjudged []ShotRange
	// calls and frames are what it took: calls to the model and different frames shown.
	calls, frames int
}

// blockAge is what is known of one block.
type blockAge struct {
	people   int
	unjudged bool
	// looked are the frames of the block that were shown to the model.
	looked [][]byte
}

// checkVideo runs the age check on every block before anything is described. A person who is, or looks, under 18 in any frame looked at is a MinorBlocksError
// naming every such block.
func (d *Describer) checkVideo(ctx context.Context, plan VideoPlan) (videoAges, error) {
	var out videoAges
	var stopped MinorBlocksError
	blocks := make([]blockAge, len(plan.Blocks))
	for i, b := range plan.Blocks {
		a, err := d.ageOf(ctx, b.Frames)
		if err != nil {
			return out, err
		}
		out.calls++
		out.frames += len(b.Frames)
		blocks[i] = blockAge{people: a.people, unjudged: a.unclear, looked: b.Frames}
		if a.minor {
			stopped.Blocks = append(stopped.Blocks, MinorBlock{Block: i + 1, ShotRange: b.ShotRange})
			continue
		}
		if !a.unclear || plan.More == nil {
			continue
		}
		more, err := plan.More(ctx, i)
		if err != nil {
			return out, err
		}
		for _, frame := range more {
			again, err := d.ageOf(ctx, [][]byte{frame})
			if err != nil {
				return out, err
			}
			out.calls++
			out.frames++
			blocks[i].looked = append(blocks[i].looked, frame)
			if again.minor {
				stopped.Blocks = append(stopped.Blocks, MinorBlock{Block: i + 1, ShotRange: b.ShotRange})
				break
			}
			// An empty frame confirms nobody: as many people as were there must be seen, and judged.
			if !again.unclear && again.people >= max(a.people, 1) {
				blocks[i].unjudged = false
				break
			}
		}
	}
	if len(stopped.Blocks) > 0 {
		return out, &stopped
	}

	most, confirmed := 0, false
	var unjudged []ShotRange
	for i, b := range blocks {
		most = max(most, b.people)
		if b.unjudged {
			unjudged = append(unjudged, plan.Blocks[i].ShotRange)
		} else if b.people > 0 {
			confirmed = true
		}
	}
	if len(unjudged) == 0 {
		return out, nil
	}
	// One person, confirmed as an adult in some blocks and not judged in others, is described in full: only when there is a single person in the whole video.
	if confirmed && most <= 1 {
		one, err := d.onePerson(ctx, blocks)
		if err != nil {
			return out, err
		}
		out.calls++
		if one {
			return out, nil
		}
	}
	out.unjudged = unjudged

	var nude UnjudgedNudityError
	for i, b := range blocks {
		seen, err := d.nudity(ctx, b.looked)
		if err != nil {
			return out, err
		}
		out.calls++
		if seen {
			nude.Blocks = append(nude.Blocks, MinorBlock{Block: i + 1, ShotRange: plan.Blocks[i].ShotRange})
		}
	}
	if len(nude.Blocks) > 0 {
		return out, &nude
	}
	return out, nil
}

const onePersonSystem = "You are shown pictures taken from one video, in time order. Count how many DIFFERENT people or characters appear across all of them, " +
	"counting a person you cannot recognise as possibly the same or different as different. " +
	`Answer only JSON: {"different_people": number}`

// onePerson asks whether there is a single person in the whole video, from one frame of each block. An answer that cannot be read is no.
func (d *Describer) onePerson(ctx context.Context, blocks []blockAge) (bool, error) {
	var frames [][]byte
	for _, b := range blocks {
		if len(b.looked) > 0 {
			frames = append(frames, b.looked[len(b.looked)/2])
		}
	}
	out, err := d.askJudge(ctx, onePersonSystem, "Count the different people.", frames, 60)
	if err != nil {
		return false, err
	}
	var a struct {
		People *int `json:"different_people"`
	}
	raw := assist.ExtractJSONObject(out)
	return raw != "" && json.Unmarshal([]byte(raw), &a) == nil && a.People != nil && *a.People == 1, nil
}

const nuditySystem = "You check pictures of a video before it is described. " +
	`Answer only JSON: {"nudity": true or false}. "nudity" is true if any picture shows a person or character with bare genitals, buttocks or breasts, ` +
	"undressing, or any sexual act or pose."

// nudity asks whether the frames show nudity or a sexual act. It fails closed: an answer that cannot be read is yes, a refusal is a RefusedError.
func (d *Describer) nudity(ctx context.Context, frames [][]byte) (bool, error) {
	out, err := d.askJudge(ctx, nuditySystem, "Check these pictures.", frames, 60)
	if err != nil {
		return false, err
	}
	var a struct {
		Nudity *bool `json:"nudity"`
	}
	raw := assist.ExtractJSONObject(out)
	if raw == "" || json.Unmarshal([]byte(raw), &a) != nil || a.Nudity == nil {
		if assist.IsRefusal(assist.Clean(out, false)) {
			return false, d.judgeRefused()
		}
		return true, nil
	}
	return *a.Nudity, nil
}

// moreFrames grabs frames spread over a block and keeps the sharpest and brightest, in time order.
func moreFrames(ctx context.Context, r runner.CommandRunner, path string, b ShotRange) ([][]byte, error) {
	dir, err := os.MkdirTemp("", "describe-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	type candidate struct {
		at    int
		score float64
		png   []byte
	}
	var all []candidate
	for k := 0; k < moreCandidates; k++ {
		at := b.Start + (b.End-b.Start)*(float64(k)+0.5)/moreCandidates
		png, err := grabFrame(ctx, r, path, at, filepath.Join(dir, fmt.Sprintf("m%02d.png", k)))
		if err != nil {
			continue // past the last frame of the video
		}
		all = append(all, candidate{at: k, score: frameScore(png), png: png})
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].score > all[j].score })
	all = all[:min(len(all), moreFramesKept)]
	sort.Slice(all, func(i, j int) bool { return all[i].at < all[j].at })
	out := make([][]byte, len(all))
	for i, c := range all {
		out[i] = c.png
	}
	return out, nil
}

// frameScore is higher for a frame that is sharper (the variance of its Laplacian) and brighter (its mean light); 0 for one that cannot be read.
func frameScore(data []byte) float64 {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return 0
	}
	size := img.Bounds()
	step := max(1, size.Dx()/320)
	w, h := size.Dx()/step, size.Dy()/step
	if w < 3 || h < 3 {
		return 0
	}
	light := make([]float64, w*h)
	mean := 0.0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			light[y*w+x] = luma(img, size.Min.X+x*step, size.Min.Y+y*step)
			mean += light[y*w+x]
		}
	}
	mean /= float64(w * h)
	var sum, squares float64
	n := float64((w - 2) * (h - 2))
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			l := 4*light[i] - light[i-1] - light[i+1] - light[i-w] - light[i+w]
			sum += l
			squares += l * l
		}
	}
	variance := math.Max(0, squares/n-(sum/n)*(sum/n))
	return variance * mean
}

// luma is the light of a pixel, 0 to 255.
func luma(img image.Image, x, y int) float64 {
	r, g, b, _ := img.At(x, y).RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}
