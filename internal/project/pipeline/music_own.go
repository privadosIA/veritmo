package pipeline

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"veritmo/internal/music/music"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// OriginOwn is the origin of a song the person brought: the entry of the manifest carries it, and no engine or model is attributed to the song.
const OriginOwn = "own"

// ownSongBitrateGuess is the bit rate the length of an MP3 is estimated with when ffprobe cannot say it (only a size-based guess).
const ownSongBitrateGuess = 128

// exportOwnSong makes the entry of a track that is a song the person brought. Nothing is composed or synthesised: the source in sources/ is copied, byte for
// byte, to the export folder as version 0 of the track (the extension it has), and never re-encoded, loudness-evened, tagged or given a cover. A copy that is
// already there with the source's hash is left alone, so an unchanged source is not copied again and a replaced one is. The checks only read the file.
func exportOwnSong(ctx context.Context, execRunner runner.CommandRunner, emitter *events.Emitter, ws music.Workspace, cfg *config.Config, track config.Track, known map[string]*export.MusicCheck, fail func(string) error) (export.MusicEntry, error) {
	exportDir := cfg.ExportDir()
	src := path.Join(config.SourcesSubdir, track.OwnSong)
	srcSum, err := cache.FileSHA256(ws.Path(src))
	if err != nil {
		return export.MusicEntry{}, fail(fmt.Sprintf("export failed: cannot read the own song %s: %v", track.OwnSong, err))
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(track.OwnSong)), ".")
	file := path.Join(exportDir, config.VariantAudioName(track.ID, 1, 0, ext))

	emitter.PhaseStart(track.ID, "export")
	if sum, err := cache.FileSHA256(ws.Path(file)); err != nil || sum != srcSum {
		if err := export.CopyFile(ws.Path(src), ws.Path(file)); err != nil {
			return export.MusicEntry{}, fail(fmt.Sprintf("export failed: %v", err))
		}
	}

	seconds := ownSongSeconds(ctx, execRunner, ws, file)
	entry := export.MusicEntry{
		TrackID:       track.ID,
		Origin:        OriginOwn,
		Instrumental:  track.Instrumental,
		AudioSeconds:  seconds,
		KeyScale:      track.KeyScale,
		TimeSignature: track.TimeSignature,
		VocalLanguage: track.VocalLanguage,
		Params:        map[string]any{"own_song": track.OwnSong},
		File:          file,
		Title:         track.DisplayTitle(),
		SHA256:        srcSum,
	}
	if track.BPM != nil {
		entry.BPM = *track.BPM
	}
	if !track.Instrumental {
		entry.LyricsRequested = track.Lyrics
	}
	entry.Check = checkSong(ctx, execRunner, emitter, known, track.ID, file, entry.SHA256, 0, seconds)
	emitter.PhaseEnd(track.ID, "export", file)
	return entry, nil
}

// ownSongSeconds is the length of the exported song: what ffprobe says, or, when it cannot, a guess from the size of the file (0 when there is none).
func ownSongSeconds(ctx context.Context, r runner.CommandRunner, ws music.Workspace, file string) float64 {
	if d, err := probe.Duration(ctx, r, file); err == nil && d > 0 {
		return d.Seconds()
	}
	format := config.MusicFormatMP3
	if strings.EqualFold(filepath.Ext(file), ".wav") {
		format = config.MusicFormatWAV
	}
	if _, err := os.Stat(ws.Path(file)); err != nil {
		return 0
	}
	s, _ := music.AudioSeconds(ws.Path(file), format, ownSongBitrateGuess)
	return s
}
