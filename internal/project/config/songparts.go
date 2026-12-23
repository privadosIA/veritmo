package config

import (
	"fmt"
	"slices"
	"strings"
)

// songparts.go: the parts of a song (change add-song-parts). A part is a track marked with part_of, the parts of a song are in one mix, and a song that asks for
// parts lists them in song_parts. The routes of the server write all of it into the definition, so a client that reads the definition sees what the routes made.

// PartOther is what a split leaves out of the voice, the drums and the bass (guitar and keyboard are in it).
const PartOther = "other"

// SeparateStems are the parts a split gives: the sources of demucs. PartNames are every name a part of a song can have.
var SeparateStems = []string{"vocals", "drums", "bass", PartOther}

// MusicGenerators are the generators a song can be made with.
var MusicGenerators = []string{GeneratorACEStep, GeneratorHeartMuLa, GeneratorDiffRhythm2, GeneratorACEMusic, GeneratorYuE2, GeneratorStableAudio}

// ExtraStems are the parts some engines' songs can give on top of SeparateStems, only when they are asked for: they are cut out of the rest.
var ExtraStems = []string{"guitar", "keyboard"}

// extraByEngine says which of them the songs of an engine give. An engine gets a line once its separation was listened to and accepted: ACE-Step on 2026-12-22, with
// the six-source model on the whole song (openspec split-six-by-engine).
var extraByEngine = map[string][]string{GeneratorACEStep: ExtraStems}

// SplitPartsOf are the parts a split of a song of that generator can give.
func SplitPartsOf(generator string) []string {
	return append(slices.Clone(SeparateStems), extraByEngine[generator]...)
}

// Splittable are the parts the split of this song can give. A song the person brought has no engine; a repaint keeps that of the song it was made from.
func (c *Config) Splittable(song Track) []string {
	for range c.Tracks { // bounded: a chain of repaints cannot be longer than the tracks
		ref, err := ParseSource(song.Source)
		if song.Task != TaskRepaint || err != nil || ref.Kind != SourceSong {
			break
		}
		from, err := c.songOf(ref.Name)
		if err != nil {
			break
		}
		song = from
	}
	if song.IsOwn() {
		return slices.Clone(SeparateStems)
	}
	return SplitPartsOf(c.ForTrack(song).Defaults.Music.ResolvedGenerator())
}

// IsExtraCut reports whether the track is a part cut out of the rest (guitar or keyboard of a split).
func (t Track) IsExtraCut() bool {
	return t.Task == TaskSeparate && slices.Contains(ExtraStems, t.Stem)
}

// TakenFromRest are the parts to leave out of the track when it is the rest of a split: the extra ones cut from the song that are still among its parts.
func (c *Config) TakenFromRest(track Track) []string {
	if track.Task != TaskSeparate || track.Stem != PartOther {
		return nil
	}
	var asked []string
	for _, t := range c.Tracks {
		if t.ID == track.PartOf {
			asked = t.SongParts
		}
	}
	var out []string
	for _, p := range ExtraStems {
		for _, t := range c.PartTracks(track.PartOf) {
			if t.IsExtraCut() && t.Stem == p && slices.Contains(asked, p) {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// PartNames are the names a part of a song can have: the instruments of the engine and `other`.
func PartNames() []string { return append(slices.Clone(MusicStems), PartOther) }

// PartTrackID is the id of the take n (1-based) of a part of a song: the first take is "<song>-<part>", the next ones "<song>-<part>-<n>".
func PartTrackID(song, part string, n int) string {
	if n <= 1 {
		return song + "-" + part
	}
	return fmt.Sprintf("%s-%s-%d", song, part, n)
}

// PartRawID is the id of the intermediate output the take n of a part is extracted from (the add or complete that made the whole song).
func PartRawID(song, part string, n int) string { return PartTrackID(song, part, n) + "-raw" }

// PartsMixID is the id of the mix with the parts of a song.
func PartsMixID(song string) string { return song + "-parts" }

// WithoutMixID is the id of the helper mix a change reads: the parts of the song except part.
func WithoutMixID(song, part string) string { return song + "-without-" + part }

// IsPart reports whether the track is a part of a song (a take or the intermediate output of one).
func (t Track) IsPart() bool { return t.PartOf != "" }

// PartName is the part a track of a song's parts plays (its stem, its part, or the only part it adds), "" for a track that is not one.
func (t Track) PartName() string {
	switch {
	case t.PartOf == "":
		return ""
	case t.Task == TaskExtract || t.Task == TaskSeparate:
		return t.Stem
	case t.Task == TaskAdd:
		return t.Part
	case t.Task == TaskComplete && len(t.Parts) > 0:
		return strings.Join(t.Parts, "|")
	}
	return ""
}

// PartTracks are the tracks that are parts of the song (takes and intermediate outputs), in project order.
func (c *Config) PartTracks(song string) []Track {
	var out []Track
	for _, t := range c.Tracks {
		if t.PartOf == song {
			out = append(out, t)
		}
	}
	return out
}

// NextPartTake is the number (1-based) the next take of the part of the song gets: one after the highest take there is, so a number is never reused
// after a take was deleted.
func (c *Config) NextPartTake(song, part string) int {
	max := 0
	for n := 1; n < 10000; n++ {
		for _, t := range c.Tracks {
			if t.ID == PartTrackID(song, part, n) || t.ID == PartRawID(song, part, n) {
				max = n
			}
		}
		if n > max+50 {
			break
		}
	}
	return max + 1
}

// validateSongParts checks song_parts, part_of, part_raw and parts_of (design D1).
func (c *Config) validateSongParts() []error {
	var errs []error
	index := make(map[string]int, len(c.Tracks))
	for i, t := range c.Tracks {
		index[t.ID] = i
	}
	for i, t := range c.Tracks {
		bad := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("config: track %q: "+format, append([]any{t.ID}, a...)...))
		}
		if len(t.SongParts) > 0 {
			if t.PartOf != "" {
				bad("song_parts is for a song: this track is itself a part of %q", t.PartOf)
			}
			seen := map[string]bool{}
			for _, p := range t.SongParts {
				switch {
				case !slices.Contains(PartNames(), p):
					bad("song_parts: part %q is invalid: use one of %s", p, strings.Join(PartNames(), ", "))
				case seen[p]:
					bad("song_parts: part %q is repeated", p)
				}
				seen[p] = true
			}
		}
		if t.PartRaw && t.PartOf == "" {
			bad("part_raw needs part_of: it marks the intermediate output of a part")
		}
		if t.PartOf == "" {
			continue
		}
		j, ok := index[t.PartOf]
		switch {
		case t.PartOf == t.ID:
			bad("part_of is the track itself")
		case !ok:
			bad("part_of: the project has no track %q", t.PartOf)
		case c.Tracks[j].PartOf != "":
			bad("part_of: %q is itself a part: a part belongs to a song", t.PartOf)
		case j > i:
			bad("part_of: the song %q must come before its parts in the project, so a run makes it first", t.PartOf)
		}
		if t.IsOwn() {
			bad("part_of does not apply to a song the person brought")
		}
		switch t.Task {
		case TaskExtract, TaskAdd, TaskComplete, TaskSeparate:
		default:
			bad("part_of needs a task of separate, add, extract or complete (a part is made from the song)")
		}
	}
	for _, m := range c.Mixes {
		if m.PartsOf == "" {
			continue
		}
		j, ok := index[m.PartsOf]
		switch {
		case !ok:
			errs = append(errs, fmt.Errorf("config: mix %q: parts_of: the project has no track %q", m.ID, m.PartsOf))
		case c.Tracks[j].PartOf != "":
			errs = append(errs, fmt.Errorf("config: mix %q: parts_of: %q is itself a part", m.ID, m.PartsOf))
		}
	}
	return errs
}

// ForeignID reports whether a track or a mix with the id exists that the routes of the parts did not write (it has no part_of, or no parts_of): such a name is
// a person's own work and a route that needs it answers with a conflict instead of taking it over.
func (c *Config) ForeignID(id string) bool {
	for _, t := range c.Tracks {
		if t.ID == id && t.PartOf == "" {
			return true
		}
	}
	for _, m := range c.Mixes {
		if m.ID == id && m.PartsOf == "" {
			return true
		}
	}
	return false
}

// WithSolo is the mix as it is heard: when any clip has solo, the clips without it are muted (a clip that is both muted and soloed stays muted). A mix with no
// solo clip is returned as it is, so it renders, and is keyed, as before solo existed. The stems export does not use it: it leaves out only the muted clips.
func (m Mix) WithSolo() Mix {
	any := false
	for _, cl := range m.Clips {
		any = any || cl.Solo
	}
	if !any {
		return m
	}
	clips := make([]Clip, len(m.Clips))
	for i, cl := range m.Clips {
		if !cl.Solo {
			cl.Mute = true
		}
		clips[i] = cl
	}
	m.Clips = clips
	return m
}
