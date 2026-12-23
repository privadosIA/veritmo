package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const removeDef = `project: p
output: {mode: music}
tracks:
  - id: song
    prompt: folk
    song_parts: [drums, bass]
    patterns: []
  - {id: song-drums, prompt: d, task: extract, source: "song:song", stem: drums, part_of: song}
  - {id: song-bass, prompt: b, task: extract, source: "song:song", stem: bass, part_of: song}
mixes:
  - id: song-parts
    parts_of: song
    clips: [{track: song-drums}, {track: song-bass}]
`

func loads(t *testing.T, def []byte) *Config {
	t.Helper()
	c, err := LoadBytes(def)
	if err != nil {
		t.Fatalf("%v\n%s", err, def)
	}
	return c
}

func TestRemoveAllParts(t *testing.T) {
	r, err := RemoveAllParts([]byte(removeDef), "song", false)
	if err != nil {
		t.Fatal(err)
	}
	c := loads(t, r.Definition)
	if len(c.Tracks) != 1 || len(c.Mixes) != 0 || len(c.Tracks[0].SongParts) != 0 || !slices.Equal(r.Tracks, []string{"song-drums", "song-bass"}) {
		t.Fatalf("left: %+v %+v", c.Tracks, c.Mixes)
	}
	var pe *PartsError
	if _, err := RemoveAllParts(r.Definition, "song", false); !errors.As(err, &pe) || pe.Kind != PartsNotFound {
		t.Errorf("no parts: %v", err)
	}
	// a mix of the person that plays a part is not broken without saying so
	mine := []byte(removeDef + "  - id: mine\n    clips: [{track: song-drums}, {track: song}]\n")
	if _, err := RemoveAllParts(mine, "song", false); !errors.As(err, &pe) || pe.Kind != PartsConflict || !strings.Contains(pe.Msg, `"mine"`) {
		t.Fatalf("a mix of mine: %v", err)
	}
	r, err = RemoveAllParts(mine, "song", true)
	if err != nil || len(r.Used) != 1 || r.Used[0].Clips != 1 {
		t.Fatalf("forced: %+v %v", r, err)
	}
	if c := loads(t, r.Definition); len(c.Mixes) != 1 || len(c.Mixes[0].Clips) != 1 {
		t.Errorf("my mix keeps the song: %+v", c.Mixes)
	}
}

func TestRemoveUnmadeTakes(t *testing.T) {
	r, err := RemoveUnmadeTakes([]byte(removeDef), "song", []string{"song-bass"})
	if err != nil {
		t.Fatal(err)
	}
	c := loads(t, r.Definition)
	if !slices.Equal(c.Tracks[0].SongParts, []string{"drums"}) || len(c.Mixes[0].Clips) != 1 {
		t.Fatalf("the made part stays: %+v %+v", c.Tracks[0], c.Mixes)
	}
	// none made: as before the split
	r, err = RemoveUnmadeTakes([]byte(removeDef), "song", []string{"song-drums", "song-bass"})
	if err != nil {
		t.Fatal(err)
	}
	if c := loads(t, r.Definition); len(c.Tracks) != 1 || len(c.Mixes) != 0 || len(c.Tracks[0].SongParts) != 0 {
		t.Errorf("as before: %+v %+v", c.Tracks, c.Mixes)
	}
	// a second take that was not made: the part plays the first again
	change := strings.Replace(removeDef, "clips: [{track: song-drums}, ", "clips: [{track: song-drums-2}, ", 1)
	change = strings.Replace(change, "mixes:\n", "  - {id: song-drums-2, prompt: d, task: extract, source: \"song:song\", stem: drums, part_of: song}\nmixes:\n", 1)
	r, err = RemoveUnmadeTakes([]byte(change), "song", []string{"song-drums-2"})
	if err != nil {
		t.Fatal(err)
	}
	if c := loads(t, r.Definition); c.Mixes[0].Clips[0].Track != "song-drums" || len(c.Tracks[0].SongParts) != 2 {
		t.Errorf("back to the first take: %+v", c.Mixes)
	}
}
