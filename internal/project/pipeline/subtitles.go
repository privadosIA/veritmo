package pipeline

import (
	"context"
	"fmt"
	"path/filepath"

	"veritmo/internal/platform/events"
	"veritmo/internal/platform/fsutil"
	"veritmo/internal/project/config"
)

// SubtitleArgs are the ffmpeg arguments that burn an ASS file of the sources into the video: the video is encoded again (once) and the audio is copied,
// so the soundtrack and the length of the video are the ones the mix made.
func SubtitleArgs(in, ass, out string) []string {
	return []string{"-y", "-i", in, "-vf", "ass=" + ass, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-preset", "medium", "-crf", "18", "-c:a", "copy", "-movflags", "+faststart", out}
}

// burnSubtitles draws the project's subtitles over its finished video, when it has any. The file is written beside the final one and then takes its place,
// so a failure leaves the video without text rather than half written.
func burnSubtitles(ctx context.Context, cfg *config.Config, emitter *events.Emitter, ffmpegRunner assembleRunnerAdapter, base, tmpDir string) error {
	if cfg.Subtitles == nil {
		return nil
	}
	emitter.PhaseStart("_global", "lyrics")
	tmp := filepath.Join(tmpDir, "video_lyrics.mp4")
	args := SubtitleArgs(cfg.Output.File, filepath.ToSlash(filepath.Join(config.SourcesSubdir, cfg.Subtitles.File)), tmp)
	if _, stderr, err := ffmpegRunner.Run(ctx, args); err != nil {
		return fail(emitter, "_global", fmt.Sprintf("lyrics failed: %v (stderr: %s)", err, stderr))
	}
	if err := fsutil.Move(joinDir(base, tmp), joinDir(base, cfg.Output.File)); err != nil {
		return fail(emitter, "_global", fmt.Sprintf("lyrics failed: %v", err), err)
	}
	emitter.PhaseEnd("_global", "lyrics", cfg.Output.File)
	return nil
}
