package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Subtitles is the text drawn over the finished video of a video project: an ASS file of the project's sources, which ffmpeg burns into the joined video
// after the soundtrack is mixed. Its times are those of the output. A music videoclip uses it for the lyrics of the song (see videoclip.ASS).
type Subtitles struct {
	// File is the name of an .ass file in the sources folder.
	File string `yaml:"file" json:"file"`
}

var subtitleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.ass$`)

// ValidSubtitleName reports whether name is the name of an .ass file (not a path).
func ValidSubtitleName(name string) bool {
	return subtitleName.MatchString(name) && strings.ToLower(filepath.Ext(name)) == ".ass"
}

// validateSubtitles checks the subtitles block of a video project.
func (c *Config) validateSubtitles(statPath func(string) string) []error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf("config: subtitles: "+format, a...)) }
	if c.Output.Mode != ModeVideo {
		bad("subtitles only work in video mode (mode is %q)", c.Output.Mode)
		return errs
	}
	switch {
	case !ValidSubtitleName(c.Subtitles.File):
		bad("file %q must be the name of an .ass file, not a path", c.Subtitles.File)
	default:
		if _, err := os.Stat(statPath(filepath.Join(SourcesSubdir, c.Subtitles.File))); err != nil {
			bad("file %q not found in %s", c.Subtitles.File, SourcesSubdir)
		}
	}
	return errs
}
