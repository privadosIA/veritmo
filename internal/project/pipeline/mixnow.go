package pipeline

// mixnow.go renders one mix of a music project without a run: the mixer of the parts of a song (change add-song-parts, D7) changes the volume, the mute or the solo
// of a clip and the audio a client plays has to be the mix as it is now set. It is the renderer of a run, for one mix, and its entry replaces the old one in
// the manifest.

import (
	"context"
	"fmt"
	"io"
	"path"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/events"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
)

// RenderMixNow renders the mix, or leaves it as it is when nothing it reads changed, and writes its entry in the manifest of the project. It answers the
// entry. An error says what the mix could not read (a song that is not made) or that the renderer failed.
func RenderMixNow(ctx context.Context, r runner.CommandRunner, cfg *config.Config, base, mixID string) (export.MixEntry, error) {
	found := false
	for _, m := range cfg.Mixes {
		found = found || m.ID == mixID
	}
	if !found {
		return export.MixEntry{}, fmt.Errorf("%w: %q", ErrNoSuchMix, mixID)
	}
	exportDir := cfg.ExportDir()
	manifestPath := joinDir(base, path.Join(exportDir, "manifest.json"))
	mm, err := export.ReadMusicManifest(manifestPath)
	if err != nil {
		return export.MixEntry{}, fmt.Errorf("the project has no exported songs yet: %w", err)
	}
	emitter := events.New(io.Discard, true)
	entries, err := runMixes(ctx, cfg, emitter, dirRunner{r: r, dir: base}, base, cache.NewOnlyFilter(mixID), false, mm.Mixes)
	if err != nil {
		return export.MixEntry{}, err
	}
	mm.Mixes = entries
	if err := export.WriteMusicManifest(manifestPath, mm); err != nil {
		return export.MixEntry{}, err
	}
	for _, e := range entries {
		if e.ID == mixID {
			return e, nil
		}
	}
	return export.MixEntry{}, fmt.Errorf("mix %q was not rendered", mixID)
}
