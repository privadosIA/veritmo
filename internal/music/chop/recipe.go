package chop

// recipe.go: the recipe a piece of a chopped song carries (change embed-generation-recipe, phase 2). The WAV and the MP4 (or MOV) of a piece say which song they
// are a piece of (by its hash, never by its audio), where it was cut and how the black video was made, so a piece found alone can be put back.

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/recipe"
)

// pieceRecipe is the recipe of piece p of the song (kind "piece").
func pieceRecipe(o Options, pcm PCM, p Piece, songSHA string) *recipe.Recipe {
	r := &recipe.Recipe{
		V: recipe.Version, Veritmo: edition.Version, Mode: "videoclip", Kind: "piece", Engine: "veritmo",
		Project: &recipe.Project{Piece: strings.TrimSuffix(p.Audio, filepath.Ext(p.Audio)), Start: p.Start, End: p.End},
		Settings: map[string]any{"piece": map[string]any{
			"n": p.N, "from_sample": p.FromSample, "to_sample": p.ToSample, "rate": pcm.Rate, "channels": pcm.Channels, "size": o.Size, "fps": o.FPS,
			"frames": p.Frames, "audio_codec": o.AudioCodec, "cut": p.Cut, "section": p.Section,
		}},
		References: []recipe.Reference{{Role: "song", SHA256: songSHA, Kind: "audio"}},
	}
	return r
}

// stampPiece gives the WAV and the video of a piece their recipe. A failure is not one of the piece: the files are valid without it.
func stampPiece(ctx context.Context, o Options, pcm PCM, p Piece) {
	if o.songSHA == "" {
		return
	}
	level := o.Metadata
	if level == "" {
		level = settings.MetadataLevel()
	}
	rec := pieceRecipe(o, pcm, p, o.songSHA)
	for _, name := range []string{p.Audio, p.File} {
		_ = recipe.StampFile(ctx, o.Run, filepath.Join(o.Dir, name), level, rec, "", nil)
	}
}

// songHash is the SHA-256 of the song file being chopped ("" when it cannot be read).
func songHash(path string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	sum, err := cache.FileSHA256(path)
	if err != nil {
		return ""
	}
	return sum
}
