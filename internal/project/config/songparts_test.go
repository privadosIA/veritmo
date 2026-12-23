package config

import (
	"strings"
	"testing"
)

func TestSongParts_Naming(t *testing.T) {
	if got := PartTrackID("faro", "drums", 1); got != "faro-drums" {
		t.Errorf("first take: %q", got)
	}
	if got := PartTrackID("faro", "drums", 3); got != "faro-drums-3" {
		t.Errorf("third take: %q", got)
	}
	if got := PartRawID("faro", "drums", 2); got != "faro-drums-2-raw" {
		t.Errorf("raw: %q", got)
	}
	if PartsMixID("faro") != "faro-parts" || WithoutMixID("faro", "bass") != "faro-without-bass" {
		t.Error("mix ids")
	}
	for _, id := range []string{PartTrackID("a.b_c", "backing_vocals", 12), PartRawID("a", "fx", 2), PartsMixID("a"), WithoutMixID("a", "fx")} {
		if !ValidTrackID(id) {
			t.Errorf("%q is not a valid id", id)
		}
	}
}

func TestSongParts_NextPartTake(t *testing.T) {
	c := &Config{Tracks: []Track{{ID: "faro"}, {ID: "faro-drums", PartOf: "faro"}}}
	if n := c.NextPartTake("faro", "drums"); n != 2 {
		t.Errorf("after the first take: %d", n)
	}
	c.Tracks = append(c.Tracks, Track{ID: "faro-drums-2-raw", PartOf: "faro"}, Track{ID: "faro-drums-2", PartOf: "faro"})
	if n := c.NextPartTake("faro", "drums"); n != 3 {
		t.Errorf("after the second: %d", n)
	}
	// a deleted take never gives its number back: the highest one counts
	c.Tracks = []Track{{ID: "faro"}, {ID: "faro-drums-4", PartOf: "faro"}}
	if n := c.NextPartTake("faro", "drums"); n != 5 {
		t.Errorf("gap: %d", n)
	}
	if n := c.NextPartTake("faro", "bass"); n != 1 {
		t.Errorf("a part with no take: %d", n)
	}
}

func partTrack(id, song, part string) Track {
	return Track{ID: id, Prompt: part + " of " + song, Task: TaskExtract, Source: "song:" + song, Stem: part, PartOf: song}
}

func TestSongParts_Valid(t *testing.T) {
	dir := taskProject(t)
	c := sftCfg(t,
		Track{ID: "song", Prompt: "folk ballad", SongParts: []string{"drums", "bass"}},
		partTrack("song-drums", "song", "drums"),
		partTrack("song-bass", "song", "bass"),
		Track{ID: "song-drums-2-raw", Prompt: "slow brush kit", Task: TaskAdd, Source: "mix:song-without-drums", Part: "drums", PartOf: "song", PartRaw: true},
		partTrack("song-drums-2", "song-drums-2-raw", "drums"),
	)
	c.Tracks[4].PartOf = "song"
	c.Mixes = []Mix{
		{ID: "song-parts", PartsOf: "song", Clips: []Clip{{Track: "song-drums", Solo: true}, {Track: "song-bass"}}},
		{ID: "song-without-drums", PartsOf: "song", Clips: []Clip{{Track: "song-bass"}}},
	}
	if err := c.ValidateInDir(linked(dir)); err != nil {
		t.Fatalf("a song with its parts: %v", err)
	}
	// a definition with none of the new fields is as before
	plain := sftCfg(t, Track{ID: "song", Prompt: "folk ballad"})
	if err := plain.ValidateInDir(linked(dir)); err != nil {
		t.Fatal(err)
	}
}

func TestSongParts_Rejections(t *testing.T) {
	dir := taskProject(t)
	song := Track{ID: "song", Prompt: "folk ballad"}
	cases := map[string]struct {
		tracks []Track
		mixes  []Mix
		want   string
	}{
		"bad part name":       {[]Track{{ID: "song", Prompt: "p", SongParts: []string{"kazoo"}}}, nil, `song_parts: part "kazoo" is invalid`},
		"repeated part":       {[]Track{{ID: "song", Prompt: "p", SongParts: []string{"drums", "drums"}}}, nil, `part "drums" is repeated`},
		"song_parts on part":  {[]Track{song, func() Track { p := partTrack("song-drums", "song", "drums"); p.SongParts = []string{"bass"}; return p }()}, nil, "song_parts is for a song"},
		"part_raw alone":      {[]Track{{ID: "song", Prompt: "p", PartRaw: true}}, nil, "part_raw needs part_of"},
		"unknown song":        {[]Track{partTrack("x-drums", "x", "drums")}, nil, `the project has no track "x"`},
		"part of a part":      {[]Track{song, partTrack("song-drums", "song", "drums"), partTrack("song-drums-b", "song-drums", "bass")}, nil, "is itself a part"},
		"song after its part": {[]Track{partTrack("song-drums", "song", "drums"), song}, nil, "must come before its parts"},
		"part of itself":      {[]Track{func() Track { p := partTrack("song", "song", "drums"); p.Source = "base.mp3"; return p }()}, nil, "part_of is the track itself"},
		"part with no task":   {[]Track{song, {ID: "song-x", Prompt: "p", PartOf: "song"}}, nil, "part_of needs a task"},
		"mix of a part":       {[]Track{song, partTrack("song-drums", "song", "drums")}, []Mix{{ID: "m", PartsOf: "song-drums", Clips: []Clip{{Track: "song"}}}}, "is itself a part"},
		"mix of nothing":      {[]Track{song}, []Mix{{ID: "m", PartsOf: "nobody", Clips: []Clip{{Track: "song"}}}}, `parts_of: the project has no track "nobody"`},
	}
	for name, tc := range cases {
		c := sftCfg(t, tc.tracks...)
		c.Mixes = tc.mixes
		err := c.ValidateInDir(linked(dir))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want an error with %q, got %v", name, tc.want, err)
		}
	}
}

func TestSongParts_ForeignID(t *testing.T) {
	c := &Config{
		Tracks: []Track{{ID: "faro"}, {ID: "faro-drums", PartOf: "faro"}, {ID: "faro-bass"}},
		Mixes:  []Mix{{ID: "faro-parts", PartsOf: "faro"}, {ID: "faro-without-bass"}},
	}
	for id, want := range map[string]bool{"faro-drums": false, "faro-bass": true, "faro-parts": false, "faro-without-bass": true, "free": false} {
		if got := c.ForeignID(id); got != want {
			t.Errorf("%s: foreign %v, want %v", id, got, want)
		}
	}
}

func TestSongParts_WithSolo(t *testing.T) {
	plain := Mix{ID: "m", Clips: []Clip{{Track: "a"}, {Track: "b", Mute: true}}}
	got := plain.WithSolo()
	if len(got.Clips) != 2 || got.Clips[0].Mute || !got.Clips[1].Mute {
		t.Errorf("a mix with no solo changed: %+v", got.Clips)
	}
	m := Mix{ID: "m", Clips: []Clip{{Track: "a"}, {Track: "b", Solo: true}, {Track: "c", Solo: true, Mute: true}}}
	heard := m.WithSolo()
	if !heard.Clips[0].Mute || heard.Clips[1].Mute || !heard.Clips[2].Mute {
		t.Errorf("only the soloed, unmuted clip is heard: %+v", heard.Clips)
	}
	if m.Clips[0].Mute {
		t.Error("the original mix was changed")
	}
}

// A part is validated with ACE-Step and the installed SFT model, whatever the generator and the model of the project are.
func TestSongParts_ThePartsDoNotTakeTheProjectsGeneratorOrTurboModel(t *testing.T) {
	dir := taskProject(t)
	song := Track{ID: "song", Prompt: "p", Lyrics: "[verse]\nla", Tags: "pop", SongParts: []string{"drums"}}
	for _, generator := range []string{GeneratorHeartMuLa, GeneratorDiffRhythm2, ""} {
		c := sftCfg(t, song, partTrack("song-drums", "song", "drums"))
		c.Defaults.Music.Generator, c.Defaults.Music.SynthModel = generator, ""
		c.Mixes = []Mix{{ID: "song-parts", PartsOf: "song", Clips: []Clip{{Track: "song-drums"}}}}
		if err := c.ValidateInDir(linked(dir)); err != nil {
			t.Fatalf("generator %q: %v", generator, err)
		}
		if m := c.ForTrack(c.Tracks[1]).Defaults.Music; m.ResolvedGenerator() != GeneratorACEStep || m.ResolvedSynth() != "acestep-v15-sft-Q8_0.gguf" {
			t.Errorf("generator %q: the part runs %s with %s", generator, m.ResolvedGenerator(), m.ResolvedSynth())
		}
		if c.ForTrack(c.Tracks[0]) != c {
			t.Errorf("generator %q: the song keeps the project's settings", generator)
		}
	}
}
