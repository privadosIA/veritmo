package musicmotion

// ownvideo.go: what a lyric video over the person's own video needs of music-motion (change add-own-video-lyrics): the size and frame rate of the piece, and
// the locked item that keeps the picture and the words together.

import (
	"fmt"
	"math"
)

// OwnVideoItemID is the id of the locked item of the person's own video.
const OwnVideoItemID = "own-video"

// MaxOwnVideoSide is the longest side a piece made over an own video has: a 4K video is drawn at 1920 on its long side, so that the render stays a few minutes.
const MaxOwnVideoSide = 1920

// OwnVideoSize is the width, height and frame rate of a piece made over a video: the video's own picture size (even sides, the same aspect, portrait included,
// never larger than the video and at most MaxOwnVideoSide on the long side) and the nearest of the frame rates music-motion has (24, 30 and 60; 30 when the
// rate is unknown, and a tie goes to the lower one).
func OwnVideoSize(c ClipInfo) (width, height, fps int) {
	w, h := float64(c.Width), float64(c.Height)
	if long := math.Max(w, h); long > MaxOwnVideoSide {
		w, h = w*MaxOwnVideoSide/long, h*MaxOwnVideoSide/long
	}
	even := func(v float64) int { return max(2, int(v)/2*2) }
	width, height = even(w), even(h)
	fps = 30
	if c.FPS > 0 {
		best := math.MaxFloat64
		for _, r := range FrameRates {
			if d := math.Abs(float64(r) - c.FPS); d < best {
				best, fps = d, r
			}
		}
	}
	return width, height, fps
}

// NewOwnVideoItem is the locked item of a clip: from second 0 of the song to end (the shorter of the video and the song), from the start of the clip, at speed 1.
func NewOwnVideoItem(clip string, end, scrim float64) VideoItem {
	start, speed := 0.0, 1.0
	return VideoItem{ID: OwnVideoItemID, Clip: clip, Start: 0, End: end, ClipStart: &start, ClipSpeed: &speed, Scrim: &scrim, Locked: true}
}

// lockedTolerance is how far past its limit a locked item's end may be (a rounded length).
const lockedTolerance = 0.05

// orDefault is the value of an optional number, or def when it is not set.
func orDefault(v *float64, def float64) float64 {
	if v == nil {
		return def
	}
	return *v
}

// CheckLocked checks that a script keeps the locked items of the one it replaces: each is still there, still locked, with the same clip, start, clip_start,
// clip_end and clip_speed, and not longer than limit(item) (the song's end or the clip's, whichever is shorter); its end may be shorter and its scrim may change.
// A script cannot mark an item locked that was not (only the lyric-video route does). The error names the item.
func CheckLocked(prev, next Script, limit func(VideoItem) float64) error {
	nextBy := map[string]VideoItem{}
	for _, it := range next.Video {
		nextBy[it.ID] = it
	}
	prevLocked := map[string]bool{}
	for _, old := range prev.Video {
		if !old.Locked {
			continue
		}
		prevLocked[old.ID] = true
		n := fmt.Sprintf("video item %q", old.ID)
		it, ok := nextBy[old.ID]
		switch {
		case !ok:
			return fmt.Errorf("%s is locked to the picture of the person's video: it cannot be removed", n)
		case !it.Locked:
			return fmt.Errorf("%s is locked to the picture of the person's video: it cannot be unlocked", n)
		case it.Clip != old.Clip:
			return fmt.Errorf("%s is locked: its clip cannot change", n)
		case it.Start != old.Start:
			return fmt.Errorf("%s is locked: it cannot be moved (it starts at %.2f s)", n, old.Start)
		case orDefault(it.ClipStart, 0) != orDefault(old.ClipStart, 0):
			return fmt.Errorf("%s is locked: its clip_start cannot change", n)
		case orDefault(it.ClipSpeed, 1) != orDefault(old.ClipSpeed, 1):
			return fmt.Errorf("%s is locked: its clip_speed cannot change (the picture would drift from the words)", n)
		case (it.ClipEnd == nil) != (old.ClipEnd == nil) || (it.ClipEnd != nil && *it.ClipEnd != *old.ClipEnd):
			return fmt.Errorf("%s is locked: its clip_end cannot change", n)
		case limit != nil && it.End > limit(old)+lockedTolerance:
			return fmt.Errorf("%s is locked: it can be shortened but not lengthened past the song or the video (%.2f s)", n, limit(old))
		}
	}
	for _, it := range next.Video {
		if it.Locked && !prevLocked[it.ID] {
			return fmt.Errorf("video item %q cannot be marked locked: only the lyric-video route makes a locked item", it.ID)
		}
	}
	return nil
}
