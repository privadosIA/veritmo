package music

// ownvideo_audio.go takes the audio of the video of a lyric video (change add-own-video-lyrics): the first audio stream, decoded to a WAV source of the project.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/songmap"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
)

// ErrOwnVideoNoSound is the error of a video that has no audio stream: with nothing to hear there is nothing to time.
var ErrOwnVideoNoSound = errors.New("the video has no sound: there is nothing to time the words on")

// extractOwnVideoAudio decodes the first audio stream of sources/<clip> to sources/<clip base>.wav, in PCM at the stream's own sample rate and channels (nothing
// is resampled or mixed down, so the song map hears exactly the video's sound). A source that has the name already is never overwritten: the WAV gets a
// numbered name ("mi-video-2.wav"). It returns the name it kept the audio under.
func extractOwnVideoAudio(ctx context.Context, r runner.CommandRunner, sourcesDir, clip string) (string, error) {
	video := filepath.Join(sourcesDir, clip)
	info, err := probe.AudioStream(ctx, r, video)
	switch {
	case errors.Is(err, probe.ErrNoAudio):
		return "", ErrOwnVideoNoSound
	case err != nil:
		return "", reason.Unreadable(clip, fmt.Errorf("cannot read the video: %w", err))
	}
	base := strings.TrimSuffix(clip, filepath.Ext(clip))
	name := base + ".wav"
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(sourcesDir, name)); err != nil {
			break
		}
		name = fmt.Sprintf("%s-%d.wav", base, n)
	}
	part := filepath.Join(sourcesDir, "."+name+".part.wav")
	defer os.Remove(part)
	args := []string{"-v", "error", "-y", "-i", video, "-map", "0:a:0", "-vn", "-c:a", "pcm_s16le"}
	if info.SampleRate > 0 {
		args = append(args, "-ar", fmt.Sprint(info.SampleRate))
	}
	if info.Channels > 0 {
		args = append(args, "-ac", fmt.Sprint(info.Channels))
	}
	if _, err := r.Run(ctx, "ffmpeg", append(args, part)); err != nil {
		return "", fmt.Errorf("cannot take the audio out of the video: %w", err)
	}
	if err := os.Rename(part, filepath.Join(sourcesDir, name)); err != nil {
		return "", err
	}
	return name, nil
}

// lockedLimit is how far a locked item may run: to the end of the song, or of its clip when that is shorter.
func (h *Handler) lockedLimit(m songmap.Map, pieceID string) func(musicmotion.VideoItem) float64 {
	return func(it musicmotion.VideoItem) float64 {
		limit := m.Duration
		if clip, err := musicmotion.ProbeClip(context.Background(), filepath.Join(h.pieceSources(pieceID), it.Clip)); err == nil && clip.Seconds < limit {
			limit = clip.Seconds
		}
		return limit
	}
}
