package pipeline

// preview.go: the preview of a video scene or a videoclip piece (change extend-8gb-video): the same prompt and seed with the clip drawn at half the width and
// height, about a quarter of the time of the full render, to judge a piece before paying for it.

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"veritmo/internal/project/config"
	"veritmo/internal/video/render"
)

// PreviewConfig turns cfg into the preview of the scene `only`: its clip is drawn at half the resolution it would have (rounded to a multiple of 16, which is what
// the video models take), the first picture stays as it is (it is what the piece is judged by, and it is cached for the full render), the final video goes to
// out/preview-<name> so the real one is not touched, and the scene gets a seed when it had none. It returns the seed the preview uses: setting it in the scene
// makes the full render the same piece.
func PreviewConfig(cfg *config.Config, only string) (seed int64, err error) {
	if only == "" {
		return 0, fmt.Errorf("a preview is of one scene or piece: say which with `only`")
	}
	if cfg.Output.Mode != config.ModeVideo {
		return 0, fmt.Errorf("a preview is of a video scene or piece, and this project makes %q", cfg.Output.Mode)
	}
	idx := -1
	for i := range cfg.Scenes {
		if cfg.Scenes[i].ID == only {
			idx = i
		}
	}
	if idx < 0 {
		return 0, fmt.Errorf("scene %q not found in config", only)
	}
	sc := &cfg.Scenes[idx]
	if !sc.Animate {
		return 0, fmt.Errorf("scene %q is not animated: its picture is already the preview", only)
	}
	var base config.Animate
	if cfg.Defaults.Animate != nil {
		base = *cfg.Defaults.Animate
	}
	full := base.ForScene(*sc).Resolution
	w, h, err := render.ParseResolution(full)
	if err != nil {
		return 0, err
	}
	half := fmt.Sprintf("%dx%d", halfOf(w), halfOf(h))
	if sc.Animation == nil {
		sc.Animation = &config.SceneAnimation{}
	} else {
		own := *sc.Animation // the scene's own settings are kept; the copy is this run's
		sc.Animation = &own
	}
	sc.Animation.Resolution = half
	if sc.Seed == nil {
		s := int(RandomSeed() % 1_000_000_000)
		sc.Seed = &s
	}
	file := cfg.Output.File
	if file == "" {
		file = "out/video.mp4"
	}
	cfg.Output.File = path.Join(path.Dir(filepath.ToSlash(file)), "preview-"+path.Base(filepath.ToSlash(file)))
	return sc.ResolvedSeed(), nil
}

// halfOf is half of n, rounded to the nearest multiple of 16 and never under 64.
func halfOf(n int) int {
	h := (n/2 + 8) / 16 * 16
	return max(h, 64)
}

// PreviewName says whether a file is the output of a preview.
func PreviewName(file string) bool {
	return strings.HasPrefix(path.Base(filepath.ToSlash(file)), "preview-")
}
