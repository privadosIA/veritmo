package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

const partsBase = `project: faro
output: {mode: music}
defaults:
  music:
    synth_model: acestep-v15-sft-Q8_0.gguf
tracks:
  # the song
  - id: song
    prompt: folk ballad
`

func TestEnsureSongParts_Split(t *testing.T) {
	plan, err := EnsureSongParts([]byte(partsBase), "song", []string{"drums", "bass"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Unchanged || !slices.Equal(plan.Tracks, []string{"song-vocals", "song-drums", "song-bass", "song-other"}) || plan.Mix != "song-parts" || plan.Variant != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	if !strings.Contains(string(plan.Definition), "# the song") {
		t.Error("the comments of the definition were lost")
	}
	cfg, err := LoadBytes(plan.Definition)
	if err != nil {
		t.Fatalf("the result does not load: %v\n%s", err, plan.Definition)
	}
	if got := cfg.Tracks[0].SongParts; !slices.Equal(got, SeparateStems) { // one separation gives them all
		t.Errorf("song_parts = %v", got)
	}
	if cfg.PartTakeOf("song", "drums") != "song-drums" || cfg.PartTakeOf("song", "guitar") != "" {
		t.Error("part takes")
	}
	var mix *Mix
	for i := range cfg.Mixes {
		if cfg.Mixes[i].ID == "song-parts" {
			mix = &cfg.Mixes[i]
		}
	}
	if mix == nil || mix.PartsOf != "song" || len(mix.Clips) != 4 {
		t.Fatalf("mix: %+v", mix)
	}
}

func TestEnsureSongParts_AddsOnlyWhatIsMissing(t *testing.T) {
	first, err := EnsureSongParts([]byte(partsBase), "song", []string{"drums"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	again, err := EnsureSongParts(first.Definition, "song", []string{"drums"}, 0)
	if err != nil || !again.Unchanged {
		t.Fatalf("a second split of the same part: %+v %v", again, err)
	}
	more, err := EnsureSongParts(first.Definition, "song", []string{"drums", "vocals"}, 0)
	if err != nil || !more.Unchanged {
		t.Fatalf("another part of the same separation starts nothing: %+v %v", more, err)
	}
}

// The parts made with extract are replaced by the split, and a mix of the person that plays one the split does not make again is left alone.
func TestEnsureSongParts_ReplacesTheOldMethod(t *testing.T) {
	old := partsBase + `    song_parts: [drums, guitar]
  - {id: song-drums, prompt: d, task: extract, source: "song:song", stem: drums, part_of: song}
  - {id: song-guitar, prompt: g, task: extract, source: "song:song", stem: guitar, part_of: song}
mixes:
  - id: song-parts
    parts_of: song
    clips: [{track: song-drums}, {track: song-guitar}]
  - id: mine
    clips: [{track: song-drums}, {track: song}]
`
	plan, err := EnsureSongParts([]byte(old), "song", []string{"drums"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, plan.Definition)
	if !slices.Equal(c.Tracks[0].SongParts, []string{"vocals", "drums", "bass", "other"}) || !slices.Equal(plan.Removed, []string{"song-drums", "song-guitar"}) {
		t.Fatalf("parts %v, removed %v\n%s", c.Tracks[0].SongParts, plan.Removed, plan.Definition)
	}
	for _, tr := range c.PartTracks("song") {
		if tr.Task != TaskSeparate {
			t.Errorf("an old part stays: %+v", tr)
		}
	}
	if got := withoutClips(t, plan.Definition, "mine"); len(got) != 2 {
		t.Errorf("my mix plays the drums made again: %+v", got)
	}
	var pe *PartsError
	mine := strings.Replace(old, "{track: song-drums}, {track: song}]", "{track: song-guitar}]", 1)
	if _, err := EnsureSongParts([]byte(mine), "song", []string{"drums"}, 0); !errors.As(err, &pe) || pe.Kind != PartsConflict {
		t.Errorf("my mix plays a guitar the split does not give: %v", err)
	}
}

func TestEnsureSongParts_Refuses(t *testing.T) {
	kind := func(def, song string, parts []string, v int) PartsErrorKind {
		_, err := EnsureSongParts([]byte(def), song, parts, v)
		var pe *PartsError
		if !errors.As(err, &pe) {
			t.Fatalf("%s %v: error %v is not a PartsError", song, parts, err)
		}
		return pe.Kind
	}
	if kind(partsBase, "song", []string{"kazoo"}, 0) != PartsInvalid || kind(partsBase, "song", nil, 0) != PartsInvalid ||
		kind(partsBase, "song", []string{"bass", "bass"}, 0) != PartsInvalid || kind(partsBase, "song", []string{"strings"}, 0) != PartsInvalid {
		t.Error("bad part names")
	}
	if kind(partsBase, "nope", []string{"bass"}, 0) != PartsNotFound {
		t.Error("a song that is not there")
	}
	if kind(partsBase, "song", []string{"bass"}, 3) != PartsInvalid {
		t.Error("a take the song does not have")
	}
	foreign := partsBase + "  - id: song-bass\n    prompt: something else\n"
	if kind(foreign, "song", []string{"bass"}, 0) != PartsConflict {
		t.Error("a track with the id of a part that is not one")
	}
	first, err := EnsureSongParts([]byte(partsBase+"    variants: 2\n"), "song", []string{"bass"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := RemovePart(first.Definition, "song", "drums")
	if err != nil {
		t.Fatal(err)
	}
	if kind(string(gone), "song", []string{"drums"}, 1) != PartsConflict {
		t.Error("parts of another take of the song")
	}
}

func TestMaterializeSongParts(t *testing.T) {
	def := partsBase + "    song_parts: [drums, bass]\n"
	out, changed, err := MaterializeSongParts([]byte(def))
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	cfg, err := LoadBytes(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(cfg.PartTracks("song")) != 4 {
		t.Errorf("part tracks: %d", len(cfg.PartTracks("song")))
	}
	_, changed, err = MaterializeSongParts(out)
	if err != nil || changed {
		t.Errorf("a definition with its parts changed again: %v %v", changed, err)
	}
}

func TestOnlyWithParts(t *testing.T) {
	out, _, err := MaterializeSongParts([]byte(partsBase + "    song_parts: [drums, bass]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := OnlyWithParts(out, "song"); got != "song,song-vocals,song-drums,song-bass,song-other,song-parts" {
		t.Errorf("only = %q", got)
	}
	if got := OnlyWithParts(out, ""); got != "" {
		t.Errorf("the whole project must stay whole: %q", got)
	}
	if got := OnlyWithParts(out, "song-drums"); got != "song-drums" {
		t.Errorf("a part alone stays alone: %q", got)
	}
}

func withoutClips(t *testing.T, def []byte, id string) []Clip {
	t.Helper()
	cfg, err := LoadBytes(def)
	if err != nil {
		t.Fatalf("%v\n%s", err, def)
	}
	for _, m := range cfg.Mixes {
		if m.ID == id {
			return m.Clips
		}
	}
	t.Fatalf("no mix %q", id)
	return nil
}

func TestEnsureWithoutMix(t *testing.T) {
	// no other part: the song itself
	out, id, err := EnsureWithoutMix([]byte(partsBase), "song", "drums")
	if err != nil || id != "song-without-drums" {
		t.Fatalf("%q %v", id, err)
	}
	if cl := withoutClips(t, out, id); len(cl) != 1 || cl[0].Track != "song" || cl[0].Variant == nil || *cl[0].Variant != 1 {
		t.Errorf("no other part: %+v", cl)
	}
	// two other parts, one muted, one with its volume
	split, err := EnsureSongParts([]byte(partsBase), "song", []string{"drums", "bass", "vocals"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	def := strings.Replace(string(split.Definition), "- track: song-bass", "- {track: song-bass, mute: true}", 1)
	def = strings.Replace(def, "- track: song-vocals", "- {track: song-vocals, gain: 0.5}", 1)
	out, id, err = EnsureWithoutMix([]byte(def), "song", "drums")
	if err != nil {
		t.Fatal(err)
	}
	cl := withoutClips(t, out, id)
	if len(cl) != 2 || cl[0].Track != "song-vocals" || cl[1].Track != "song-other" || cl[0].Gain == nil || *cl[0].Gain != 0.5 || cl[0].Solo || cl[0].Mute {
		t.Errorf("clips: %+v", cl)
	}
	// written again: the same text, byte for byte
	again, _, err := EnsureWithoutMix(out, "song", "drums")
	if err != nil || string(again) != string(out) {
		t.Errorf("a second time changed the text (%v)", err)
	}
	// a mix of the person with that id is not touched
	taken := partsBase + "mixes:\n  - id: song-without-drums\n    clips: [{track: song}]\n"
	if _, _, err := EnsureWithoutMix([]byte(taken), "song", "drums"); err == nil {
		t.Error("a mix of the person was taken over")
	}
}
