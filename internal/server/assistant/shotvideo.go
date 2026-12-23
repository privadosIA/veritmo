package assistant

// assistant/shotvideo.go: the vision half of POST /api/assist/shot-prompt/from-video (openspec change shot-prompt-from-video). The video is cut into blocks and its
// frames are shown to the vision model of the describing task; what the model said comes back as notes for the writer.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/describe"
)

// VideoSeen is what the vision model said of a video, with how the video was cut.
type VideoSeen struct {
	// Duration is the length of the video in seconds.
	Duration float64
	Blocks   []assist.VideoBlock
	Look     assist.VideoLook
	// Model and Provider are the vision model that looked at it and where it runs.
	Model, Provider string
	// Frames is how many frames were shown to the model.
	Frames int
	// Warnings are for the person to read (blocks merged to stay within the limit, a person not described).
	Warnings []string
	// Cuts are the seconds where the video changes shot.
	Cuts []float64
	// SubjectUnknown: the age of a person could not be judged and the video was described without them.
	SubjectUnknown bool
}

// DefaultSeeVideo cuts the video at path into blocks and shows their frames to the vision model of the describing task (the provider routed to it, or the one the
// context asks for): gemma4:26b on the built-in Ollama unless the call or the settings name another. A test seam on Handler.SeeVideoRun.
func DefaultSeeVideo(ctx context.Context, path, model string, lines []assist.HeardLine) (VideoSeen, error) {
	d, err := describe.ForContext(ctx, describe.KindVideo)
	if err != nil {
		return VideoSeen{}, err
	}
	plan, err := d.VideoBlocks(ctx, path, lines)
	if err != nil {
		return VideoSeen{}, err
	}
	seen, err := d.SeeVideo(ctx, plan, describe.Options{Model: model})
	if err != nil {
		return VideoSeen{}, err
	}
	warnings := plan.Warnings
	if seen.SubjectUnknown {
		parts := make([]string, len(seen.Unjudged))
		for i, r := range seen.Unjudged {
			parts[i] = fmt.Sprintf("%.1f–%.1f s", r.Start, r.End)
		}
		warnings = append(warnings, fmt.Sprintf("the age of a person could not be judged (%s): the video is described without the person and the subject is left blank for you to fill in", strings.Join(parts, ", ")))
	}
	return VideoSeen{Duration: plan.Duration, Blocks: seen.Blocks, Look: seen.Look, Model: seen.Model, Provider: seen.Provider, Frames: seen.Frames, Warnings: warnings,
		SubjectUnknown: seen.SubjectUnknown, Cuts: plan.Cuts}, nil
}

// IsDescribeError says an error is one of the vision step (a refusal, a minor, too many calls to a remote provider): WriteDescribeError answers it.
func IsDescribeError(err error) bool {
	return errors.Is(err, describe.ErrRefused) || errors.Is(err, describe.ErrMinor) || errors.Is(err, describe.ErrTooManyCalls)
}

// WriteDescribeError answers a failure of the vision step with its own status (see POST /api/describe).
func WriteDescribeError(w http.ResponseWriter, err error) { writeDescribeError(w, err) }
