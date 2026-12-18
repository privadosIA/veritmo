package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The kinds of source a track with a task can transform.
const (
	SourceFile = "file" // a file in the project's sources folder
	SourceSong = "song" // a song of the project: "song:<track>[/<variant>]"
	SourceMix  = "mix"  // a mix of the project: "mix:<id>"
)

// SourceRef is a task's Source taken apart: the kind, the file name, track or mix id it names and, for a song, the
// variant (1-based; 0 when the source does not name one, which means the best take or the first).
type SourceRef struct {
	Kind    string
	Name    string
	Variant int
}

// ParseSource takes a task's Source apart. A malformed song or mix reference gives an error; a plain name is a file
// whatever it contains (ValidSourceName judges it).
func ParseSource(s string) (SourceRef, error) {
	switch {
	case strings.HasPrefix(s, SourceSong+":"):
		rest := strings.TrimPrefix(s, SourceSong+":")
		ref := SourceRef{Kind: SourceSong, Name: rest}
		if i := strings.LastIndex(rest, "/"); i >= 0 {
			n, err := strconv.Atoi(rest[i+1:])
			if err != nil || n < 1 {
				return ref, fmt.Errorf("the variant in %q must be a number from 1", s)
			}
			ref.Name, ref.Variant = rest[:i], n
		}
		if ref.Name == "" {
			return ref, fmt.Errorf("%q names no track: write song:<track> or song:<track>/<variant>", s)
		}
		return ref, nil
	case strings.HasPrefix(s, SourceMix+":"):
		ref := SourceRef{Kind: SourceMix, Name: strings.TrimPrefix(s, SourceMix+":")}
		if ref.Name == "" {
			return ref, fmt.Errorf("%q names no mix: write mix:<id>", s)
		}
		return ref, nil
	}
	return SourceRef{Kind: SourceFile, Name: s}, nil
}

// SourceTracks are the tracks of the project a track's source needs to exist: the song it names, or the tracks the
// clips of the mix it names play. A file needs none.
func (c *Config) SourceTracks(t Track) []string {
	ref, err := ParseSource(t.Source)
	if err != nil {
		return nil
	}
	switch ref.Kind {
	case SourceSong:
		return []string{ref.Name}
	case SourceMix:
		for _, m := range c.Mixes {
			if m.ID != ref.Name {
				continue
			}
			var out []string
			for _, cl := range m.Clips {
				if cl.Track != "" && !slices.Contains(out, cl.Track) {
					out = append(out, cl.Track)
				}
			}
			return out
		}
	}
	return nil
}

// dependsOn reports whether the track's source, however far back it goes, needs the song of the track target.
func (c *Config) dependsOn(t Track, target string, seen map[string]bool) bool {
	for _, id := range c.SourceTracks(t) {
		if id == target {
			return true
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, o := range c.Tracks {
			if o.ID == id && o.Task != "" && c.dependsOn(o, target, seen) {
				return true
			}
		}
	}
	return false
}

// validateTaskSource checks the source of a track with a task: a file that exists, or a song or a mix of the project
// that does not, however far back, depend on this track.
func (c *Config) validateTaskSource(t Track, statPath func(string) string) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("config: track %q: "+format, append([]any{t.ID}, a...)...))
	}
	if t.Source == "" {
		bad("task %q needs a source: a file in the project's %s folder, a song (song:<track>) or a mix (mix:<id>)", t.Task, SourcesSubdir)
		return errs
	}
	ref, err := ParseSource(t.Source)
	if err != nil {
		bad("source: %v", err)
		return errs
	}
	switch ref.Kind {
	case SourceFile:
		if !ValidSourceName(t.Source) {
			bad("source %q must be the name of an .mp3 or .wav file, not a path", t.Source)
		} else if _, err := os.Stat(statPath(filepath.Join(SourcesSubdir, t.Source))); err != nil {
			bad("source %q not found in %s", t.Source, SourcesSubdir)
		}
		return errs
	case SourceSong:
		var found *Track
		for i := range c.Tracks {
			if c.Tracks[i].ID == ref.Name {
				found = &c.Tracks[i]
			}
		}
		switch {
		case ref.Name == t.ID:
			bad("source %q is the track itself", t.Source)
		case found == nil:
			bad("source %q: the project has no track %q", t.Source, ref.Name)
		case ref.Variant > found.EffectiveVariants():
			bad("source %q: track %q has %d variants", t.Source, ref.Name, found.EffectiveVariants())
		}
	case SourceMix:
		known := false
		for _, m := range c.Mixes {
			known = known || m.ID == ref.Name
		}
		if !known {
			bad("source %q: the project has no mix %q", t.Source, ref.Name)
		}
	}
	if len(errs) == 0 && c.dependsOn(t, t.ID, map[string]bool{}) {
		bad("source %q needs this track's own song, so it could never be made: a part is added to a song that exists before it", t.Source)
	}
	return errs
}

// validateArrangerParts checks the part of an add track and the parts of a complete one against the list the engine
// takes, and that no other task carries them.
func validateArrangerParts(t Track) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("config: track %q: "+format, append([]any{t.ID}, a...)...))
	}
	switch t.Task {
	case TaskAdd:
		switch {
		case t.Part == "":
			bad("add needs a part: one of %s", strings.Join(MusicStems, ", "))
		case !slices.Contains(MusicStems, t.Part):
			bad("part %q is invalid: use one of %s", t.Part, strings.Join(MusicStems, ", "))
		}
		if len(t.Parts) > 0 {
			bad("parts belongs to complete: add takes one part")
		}
	case TaskComplete:
		if len(t.Parts) == 0 {
			bad("complete needs parts: the ones to add round the sketch (%s)", strings.Join(MusicStems, ", "))
		}
		for _, p := range t.Parts {
			if !slices.Contains(MusicStems, p) {
				bad("part %q is invalid: use one of %s", p, strings.Join(MusicStems, ", "))
			}
		}
		if t.Part != "" {
			bad("part belongs to add: complete takes a list in parts")
		}
	default:
		if t.Part != "" {
			bad("part belongs to add, not %q", t.Task)
		}
		if len(t.Parts) > 0 {
			bad("parts belongs to complete, not %q", t.Task)
		}
	}
	return errs
}

// EngineTrack is what the engine's track field holds for the task: the stem of an extract, the part of an add or the
// parts of a complete joined the way the engine reads several ("drums | bass").
func (t Track) EngineTrack() string {
	switch t.Task {
	case TaskExtract:
		return t.Stem
	case TaskAdd:
		return t.Part
	case TaskComplete:
		return strings.Join(t.Parts, " | ")
	}
	return ""
}

// EngineTask is the task_type the engine is asked for: add is its lego, the others are named as it names them.
func (t Track) EngineTask() string {
	if t.Task == TaskAdd {
		return "lego"
	}
	return t.Task
}

// validateBest checks the best take of a track against its variants, and that a track that keeps only its best take says which it is.
func validateBest(t Track) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("config: track %q: "+format, append([]any{t.ID}, a...)...))
	}
	if t.Best != nil && (*t.Best < 1 || *t.Best > t.EffectiveVariants()) {
		bad("best %d is not a variant of the track (1 to %d)", *t.Best, t.EffectiveVariants())
	}
	if t.Keep && t.Best == nil {
		bad("keep needs best: the take it keeps")
	}
	return errs
}
