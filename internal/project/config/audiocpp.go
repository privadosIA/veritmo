package config

import (
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
)

// The generators that run on audio.cpp (audiocpp_cli, built by scripts/build-audiocpp.sh): each makes the songs itself, with its own weights in a folder of
// the music models directory, and none of ACE-Step's models or phases are part of them.
const (
	GeneratorACEMusic    = "ace-music"
	GeneratorYuE2        = "yue2"
	GeneratorStableAudio = "stable-audio"
)

// The folder of each audio.cpp generator inside the music models directory is the generator's own name. A song of one of them records its synthesis
// model as "<folder>/<file>" (the file the run used), so the folder tells the generator afterwards.
const (
	// StableAudioMusic and StableAudioSFX are the kinds of Stable Audio 3 (defaults.music.kind): the music model and the sound-effects model.
	StableAudioMusic = "music"
	StableAudioSFX   = "sfx"
	// YuE2CotFull plans the song in ABC notation first, YuE2CotMelody plans only the melody and YuE2CotOff plans nothing (defaults.music.cot).
	YuE2CotFull   = "full"
	YuE2CotMelody = "melody"
	YuE2CotOff    = "off"
)

// Longest song of each audio.cpp generator in seconds: ACE Music 600; Stable Audio 3 small 120 and medium 380 (its sound effects, 120).
const (
	ACEMusicLongestSeconds         = 600.0
	StableAudioSmallLongestSeconds = 120.0
	StableAudioMediumLongestSecond = 380.0
)

// UsesACEMusic reports whether the songs are made by ACE Music V1 Flash.
func (m *Music) UsesACEMusic() bool { return m.ResolvedGenerator() == GeneratorACEMusic }

// UsesYuE2 reports whether the songs are made by YuE2.
func (m *Music) UsesYuE2() bool { return m.ResolvedGenerator() == GeneratorYuE2 }

// UsesStableAudio reports whether the songs are made by Stable Audio 3.
func (m *Music) UsesStableAudio() bool { return m.ResolvedGenerator() == GeneratorStableAudio }

// UsesAudioCpp reports whether the songs are made by one of the audio.cpp generators.
func (m *Music) UsesAudioCpp() bool { return m.UsesACEMusic() || m.UsesYuE2() || m.UsesStableAudio() }

// OwnsWeights reports whether the generator has weights of its own and takes none of ACE-Step's models or phases: the services in a container and the
// audio.cpp generators.
func (m *Music) OwnsWeights() bool { return m.UsesService() || m.UsesAudioCpp() }

// ResolvedKind is the kind of Stable Audio 3 the project uses: music unless it says sfx.
func (m *Music) ResolvedKind() string {
	if m == nil || m.Kind == "" {
		return StableAudioMusic
	}
	return m.Kind
}

// ResolvedCot is how the YuE2 generator plans: full unless the project says otherwise.
func (m *Music) ResolvedCot() string {
	if m == nil || m.Cot == "" {
		return YuE2CotFull
	}
	return m.Cot
}

// AudioCppFolder is the folder of the generator inside the music models directory ("" for one that is not an audio.cpp generator).
func (m *Music) AudioCppFolder() string {
	if m.UsesAudioCpp() {
		return m.ResolvedGenerator()
	}
	return ""
}

// AudioCppModel picks the model file the audio.cpp generator runs for a song of the given length, among the files of its folder (names, without the
// folder), preferring the quantisation that keeps the most: Q8_0 over F16 over Q4_0. The result is "<folder>/<file>", "" when none of the files fits.
// For Stable Audio 3 the kind picks the sound-effects model or a music one, and a song longer than the small model reaches goes to the medium one.
func (m *Music) AudioCppModel(files []string, seconds float64) string {
	folder := m.AudioCppFolder()
	if folder == "" {
		return ""
	}
	pick := func(match func(string) bool) string {
		var best string
		rank := func(n string) int {
			switch {
			case strings.Contains(n, "q8_0"):
				return 0
			case strings.Contains(n, "f16"):
				return 1
			}
			return 2
		}
		var names []string
		for _, n := range files {
			if strings.HasSuffix(n, ".gguf") && match(strings.ToLower(n)) {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		for _, n := range names {
			if best == "" || rank(strings.ToLower(n)) < rank(strings.ToLower(best)) {
				best = n
			}
		}
		if best == "" {
			return ""
		}
		return path.Join(folder, best)
	}
	switch {
	case m.UsesACEMusic():
		return pick(func(n string) bool { return strings.HasPrefix(n, "ace-music") })
	case m.UsesYuE2():
		return pick(func(n string) bool { return strings.HasPrefix(n, "yue2-3b") })
	}
	if m.ResolvedKind() == StableAudioSFX {
		return pick(func(n string) bool { return strings.Contains(n, "sfx") })
	}
	if seconds > StableAudioSmallLongestSeconds {
		if medium := pick(func(n string) bool { return strings.Contains(n, "medium") }); medium != "" {
			return medium
		}
	}
	if small := pick(func(n string) bool { return strings.Contains(n, "small") && strings.Contains(n, "music") }); small != "" {
		return small
	}
	return pick(func(n string) bool { return strings.Contains(n, "medium") })
}

// LongestSeconds is how long a song of the generator can be, given the files installed: 0 where the generator is not an audio.cpp one.
func (m *Music) LongestSeconds(files []string) float64 {
	switch {
	case m.UsesACEMusic():
		return ACEMusicLongestSeconds
	case m.UsesStableAudio():
		if m.ResolvedKind() == StableAudioSFX {
			return StableAudioSmallLongestSeconds
		}
		for _, n := range files {
			if strings.Contains(strings.ToLower(n), "medium") && strings.HasSuffix(n, ".gguf") {
				return StableAudioMediumLongestSecond
			}
		}
		return StableAudioSmallLongestSeconds
	}
	return 0
}

// validateAudioCppTrack reports what the audio.cpp generator cannot do with a track, naming the field: a task the runtime has none of, a reference, lyrics
// where the model sings none, or a track longer than the model makes. The fields only ACE-Step understands are ignored with a warning.
func (c *Config) validateAudioCppTrack(t Track) []error {
	c = c.ForTrack(t) // the part of a song is made by ACE-Step
	m := c.Defaults.Music
	if !m.UsesAudioCpp() {
		return nil
	}
	gen := m.ResolvedGenerator()
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("config: track %q: "+format, append([]any{t.ID}, a...)...))
	}
	if t.Reference != "" {
		bad("reference: a reference audio is not supported by the %s generator", gen)
	}
	switch {
	case m.UsesStableAudio():
		if t.Task != "" && t.Task != TaskRepaint {
			bad("task: %q is not supported by the %s generator (only repaint, which fills a range of a source)", t.Task, gen)
		}
		if t.Task == TaskRepaint && (t.RepaintStart == nil || t.RepaintEnd == nil) {
			bad("repaint_start and repaint_end: a repaint with the %s generator needs both", gen)
		}
	default:
		if t.Task != "" {
			bad("task: %q is not supported by the %s generator (it makes new songs only)", t.Task, gen)
		}
	}
	if m.UsesYuE2() && t.Task == "" && (t.Instrumental || strings.TrimSpace(t.Lyrics) == "") {
		bad("lyrics: the yue2 generator sings the lyrics of its sections ([Verse], [Chorus]); it makes no instrumentals")
	}
	if (m.UsesYuE2() || m.UsesStableAudio()) && t.Tags == "" && strings.TrimSpace(t.Prompt) == "" {
		bad("tags: the %s generator needs the style of the track (tags or a caption)", gen)
	}
	if t.DurationSeconds != nil {
		if longest := m.LongestSeconds(nil); longest > 0 && *t.DurationSeconds > longest && !(m.UsesStableAudio() && m.ResolvedKind() == StableAudioMusic && *t.DurationSeconds <= StableAudioMediumLongestSecond) {
			bad("duration_seconds: %.0f is longer than the %s generator makes (%.0f s)", *t.DurationSeconds, gen, longest)
		}
		if m.UsesStableAudio() && *t.DurationSeconds > StableAudioMediumLongestSecond {
			bad("duration_seconds: %.0f is longer than the %s generator makes (%.0f s with the medium model)", *t.DurationSeconds, gen, StableAudioMediumLongestSecond)
		}
	}
	var ignored []string
	if t.BPM != nil {
		ignored = append(ignored, "bpm")
	}
	if t.KeyScale != "" {
		ignored = append(ignored, "keyscale")
	}
	if t.TimeSignature != "" {
		ignored = append(ignored, "timesignature")
	}
	if !m.UsesACEMusic() && t.Vocals != "" {
		ignored = append(ignored, "vocals")
	}
	if m.UsesStableAudio() && strings.TrimSpace(t.Lyrics) != "" {
		ignored = append(ignored, "lyrics")
	}
	if len(ignored) > 0 {
		c.warn("track %q: %s %s ignored by the %s generator", t.ID, strings.Join(ignored, ", "), map[bool]string{true: "is", false: "are"}[len(ignored) == 1], gen)
	}
	return errs
}

// AudioCppFiles lists the files of the generator's folder in the music models directory (names only; none when the folder is not there).
func (m *Music) AudioCppFiles(statPath func(string) string) []string {
	folder := m.AudioCppFolder()
	if folder == "" {
		return nil
	}
	entries, err := os.ReadDir(statPath(path.Join(m.ResolvedModelsDir(), folder)))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

// validateAudioCppModels checks that the model of the audio.cpp generator is installed for the longest track of the project, and for yue2 that its
// VAE and the four configuration files the runtime reads are beside it.
func (c *Config) validateAudioCppModels(statPath func(string) string) []error {
	m := c.Defaults.Music
	files := m.AudioCppFiles(statPath)
	var longest float64
	for _, t := range c.Tracks {
		if !t.IsOwn() && t.DurationSeconds != nil && *t.DurationSeconds > longest {
			longest = *t.DurationSeconds
		}
	}
	model := m.AudioCppModel(files, longest)
	if model == "" {
		return []error{fmt.Errorf("config: the %s generator has no model in %s: install it from the Models screen (Music tab) or with POST /api/downloads", m.ResolvedGenerator(), path.Join(m.ResolvedModelsDir(), m.AudioCppFolder()))}
	}
	if !m.UsesYuE2() {
		return nil
	}
	var errs []error
	dir := path.Join(m.ResolvedModelsDir(), m.AudioCppFolder())
	for _, need := range []string{"yue2-vae-f16.gguf", "sidecars/yue2-model-config.json", "sidecars/yue2-generation-config.json", "sidecars/yue2-qwen.tiktoken", "sidecars/yue2-vae-config.json"} {
		if _, err := os.Stat(statPath(path.Join(dir, need))); err != nil {
			errs = append(errs, fmt.Errorf("config: the yue2 generator needs %s, which is not there: install the model again from the Models screen", path.Join(dir, need)))
		}
	}
	return errs
}
