package videoedit

// agegate.go: nobody is animated whose age cannot be checked. It is done in the run of the tool, the one place every way of launching an edit goes
// through, and before anything is drawn.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/reason"
)

// AgeGate is who checks the age for motion control. The one the program uses is the judge of the descriptions: only a model that passed the age test.
type AgeGate = agegate.PersonJudge

type judgeGate struct{}

func (judgeGate) Ready(ctx context.Context) error { return describe.FromEnv().JudgeReady(ctx) }

func (judgeGate) Check(ctx context.Context, picture []byte, frames [][]byte) (string, error) {
	return describe.FromEnv().CheckAdults(ctx, picture, frames)
}

// ageFrames is how many frames of the video, spread over the part the movement is taken from, the judge looks at.
const ageFrames = 6

// checkAges runs the age check on the picture and, when the movement comes from a video, on that part of it. When somebody is, or looks, under 18 the
// files sent are deleted, as for a description. An error means nothing is to be animated; what passes is what sd may read.
func (c *Catalog) checkAges(ctx context.Context, job Job, start float64, seconds int, work string) (string, agegate.Cleared, error) {
	none := agegate.Cleared{}
	if c.Age == nil {
		return "", none, errors.New("nothing was animated: there is nobody to check the age")
	}
	dir := filepath.Join(work, "age")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", none, err
	}
	picture := filepath.Join(dir, "picture.png")
	if err := runFFmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-i", job.Image,
		"-vf", "scale='min(1280,iw)':-2", "-frames:v", "1", picture}); err != nil {
		return "", none, fmt.Errorf("the reference picture cannot be read: %w", err)
	}
	data, err := os.ReadFile(picture)
	if err != nil {
		return "", none, err
	}
	var frames [][]byte
	if job.Video != "" {
		if err := runFFmpeg(ctx, []string{"-hide_banner", "-loglevel", "error", "-y", "-ss", trimFloat(start), "-t", fmt.Sprint(seconds), "-i", job.Video,
			"-an", "-vf", fmt.Sprintf("fps=%d/%d,scale='min(768,iw)':-2", ageFrames, seconds), "-frames:v", fmt.Sprint(ageFrames), filepath.Join(dir, "v%02d.png")}); err != nil {
			return "", none, err
		}
		files, _ := filepath.Glob(filepath.Join(dir, "v*.png"))
		sort.Strings(files)
		if len(files) == 0 {
			return "", none, errors.New("nothing was animated: no frame of the video could be read to check the age")
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return "", none, err
			}
			frames = append(frames, b)
		}
	}
	gate := &agegate.Gate{Person: c.Age}
	cut, cleared, err := gate.StrictPerson(ctx, data, frames, job.Image, job.Video)
	if err != nil {
		if errors.Is(err, describe.ErrMinor) && !errors.Is(err, describe.ErrAgeUnclear) {
			for _, f := range []string{job.Image, job.Video} {
				if f != "" {
					_ = os.Remove(f)
				}
			}
			_ = os.RemoveAll(filepath.Join(job.Dir, ControlDir))
			_ = os.RemoveAll(dir)
		}
		return "", none, ageRefusal(job, err)
	}
	return cut, cleared, nil
}

// ageRefusal says which of the two files was not let through, in the words of every other refusal: it does not tell a minor from an age nobody can judge.
func ageRefusal(job Job, err error) error {
	if !errors.Is(err, describe.ErrMinor) && !errors.Is(err, describe.ErrAgeUnclear) && !errors.Is(err, describe.ErrRefused) {
		return fmt.Errorf("nothing was animated: %w", err)
	}
	video := errors.Is(err, describe.ErrInVideo)
	file, what := agegate.NameOf(job.Image), "picture"
	if video {
		file, what = agegate.NameOf(job.Video), "video"
	}
	var said error = &agegate.Refused{File: file, Video: video}
	switch {
	case errors.Is(err, describe.ErrNobody):
		said = fmt.Errorf("nothing was made from the %s %q: %w", what, file, describe.ErrNobody)
	case errors.Is(err, describe.ErrRefused):
		said = fmt.Errorf("nothing was made from the %s %q: %w", what, file, err)
	}
	return reason.New(ReasonAgeUnconfirmed, map[string]any{"file": file}, said)
}
