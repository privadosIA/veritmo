package config

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// split is a song with its parts as a split writes them.
func split(t *testing.T, parts ...string) []byte {
	t.Helper()
	p, err := EnsureSongParts([]byte(partsBase), "song", parts, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p.Definition
}

func mustLoad(t *testing.T, def []byte) *Config {
	t.Helper()
	c, err := LoadBytes(def)
	if err != nil {
		t.Fatalf("%v\n%s", err, def)
	}
	return c
}

func kindOf(err error) PartsErrorKind {
	var pe *PartsError
	if errors.As(err, &pe) {
		return pe.Kind
	}
	return -1
}

func partsClip(c *Config, track string) *Clip {
	for _, m := range c.Mixes {
		if m.ID != "song-parts" {
			continue
		}
		for i := range m.Clips {
			if m.Clips[i].Track == track {
				return &m.Clips[i]
			}
		}
	}
	return nil
}

func TestChangePart(t *testing.T) {
	def := split(t, "drums", "bass", "vocals")
	seed := 7
	plan, err := ChangePart(def, "song", "drums", "a slow brush kit", &seed)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(plan.Tracks, []string{"song-drums-2-raw", "song-drums-2"}) {
		t.Fatalf("tracks = %v", plan.Tracks)
	}
	c := mustLoad(t, plan.Definition)
	raw := c.Tracks[len(c.Tracks)-2]
	if raw.Task != TaskAdd || raw.Part != "drums" || !raw.PartRaw || raw.Source != "mix:song-without-drums" || *raw.Seed != 7 || raw.Prompt != "a slow brush kit" {
		t.Errorf("raw: %+v", raw)
	}
	take := c.Tracks[len(c.Tracks)-1]
	if take.Task != TaskExtract || take.Stem != "drums" || take.Source != "song:song-drums-2-raw" || take.PartRaw {
		t.Errorf("take: %+v", take)
	}
	if partsClip(c, "song-drums-2") == nil || partsClip(c, "song-drums") != nil {
		t.Error("the parts mix must play the new take")
	}
	if got := c.PartTakes("song", "drums"); len(got) != 2 || got[0].N != 1 || got[1].N != 2 {
		t.Errorf("takes: %+v", got)
	}
	// the helper mix has the other parts
	var helper *Mix
	for i := range c.Mixes {
		if c.Mixes[i].ID == "song-without-drums" {
			helper = &c.Mixes[i]
		}
	}
	if helper == nil || len(helper.Clips) != 2 {
		t.Fatalf("helper: %+v", helper)
	}
	// the same request with the same seed is the same take: nothing new is written
	again, err := ChangePart(plan.Definition, "song", "drums", "a slow brush kit", &seed)
	if err != nil {
		t.Fatal(err)
	}
	c2 := mustLoad(t, again.Definition)
	if len(c2.Tracks) != len(c.Tracks) || !slices.Equal(again.Tracks, plan.Tracks) {
		t.Errorf("a repeated change wrote tracks: %v", again.Tracks)
	}
	// another prompt is the next take
	next, err := ChangePart(plan.Definition, "song", "drums", "sticks", &seed)
	if err != nil || !slices.Equal(next.Tracks, []string{"song-drums-3-raw", "song-drums-3"}) {
		t.Errorf("next take: %v %v", next, err)
	}
}

func TestChangePart_Refuses(t *testing.T) {
	def := split(t, "drums")
	if _, err := ChangePart(def, "song", "bass", "x", nil); kindOf(err) != PartsNotFound {
		t.Errorf("a part the song does not have: %v", err)
	}
	if _, err := ChangePart(def, "song", "kazoo", "x", nil); kindOf(err) != PartsInvalid {
		t.Errorf("not a stem: %v", err)
	}
	if _, err := ChangePart(def, "song", "drums", "  ", nil); kindOf(err) != PartsBadRequest {
		t.Errorf("no prompt: %v", err)
	}
}

func TestChangePart_TheOnlyPartReadsTheSong(t *testing.T) {
	plan, err := ChangePart(split(t, "drums"), "song", "drums", "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, plan.Definition)
	for _, m := range c.Mixes {
		if m.ID == "song-without-drums" && (len(m.Clips) != 1 || m.Clips[0].Track != "song") {
			t.Errorf("helper: %+v", m)
		}
	}
}

func TestAddParts(t *testing.T) {
	def := split(t, "drums", "bass")
	one, err := AddParts(def, "song", []string{"strings"}, "slow strings", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(one.Tracks, []string{"song-strings-raw", "song-strings"}) {
		t.Fatalf("one: %v", one.Tracks)
	}
	c := mustLoad(t, one.Definition)
	if !slices.Contains(c.Tracks[0].SongParts, "strings") || partsClip(c, "song-strings") == nil {
		t.Error("the new part is in the song and the mix")
	}
	if raw := c.Tracks[len(c.Tracks)-2]; raw.Task != TaskAdd {
		t.Errorf("one part is an add: %+v", raw)
	}
	several, err := AddParts(def, "song", []string{"strings", "brass"}, "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	c = mustLoad(t, several.Definition)
	var raw Track
	for _, tr := range c.Tracks {
		if tr.PartRaw {
			raw = tr
		}
	}
	if raw.Task != TaskComplete || !slices.Equal(raw.Parts, []string{"strings", "brass"}) || len(several.Tracks) != 3 {
		t.Errorf("several: %+v %v", raw, several.Tracks)
	}
	if _, err := AddParts(def, "song", []string{"drums"}, "x", nil); kindOf(err) != PartsConflict {
		t.Errorf("a part that is there: %v", err)
	}
}

func TestRemovePartAndSplitAgain(t *testing.T) {
	def := split(t, "drums", "bass")
	out, err := RemovePart(def, "song", "bass")
	if err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, out)
	if slices.Contains(c.Tracks[0].SongParts, "bass") || partsClip(c, "song-bass") != nil || len(c.PartTakes("song", "bass")) != 1 {
		t.Errorf("after removing: parts %v", c.Tracks[0].SongParts)
	}
	if _, err := RemovePart(out, "song", "bass"); kindOf(err) != PartsNotFound {
		t.Errorf("removing it again: %v", err)
	}
	back, err := EnsureSongParts(out, "song", []string{"bass"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Tracks) != 0 || !slices.Equal(back.Rejoined, []string{"bass"}) || partsClip(mustLoad(t, back.Definition), "song-bass") == nil {
		t.Errorf("split again: %+v", back)
	}
	last, err := RemovePart(out, "song", "drums")
	if err != nil || strings.Contains(string(last), "song_parts") {
		t.Errorf("the last part leaves no song_parts: %v\n%s", err, last)
	}
}

func TestSetPartsMix(t *testing.T) {
	def := split(t, "drums", "bass")
	vol, yes := 0.5, true
	out, err := SetPartsMix(def, "song", map[string]PartMix{"drums": {Volume: &vol, Solo: &yes}, "bass": {Mute: &yes}})
	if err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, out)
	d, b := partsClip(c, "song-drums"), partsClip(c, "song-bass")
	if *d.Gain != 0.5 || !d.Solo || d.Mute || !b.Mute || b.Gain != nil {
		t.Errorf("clips: %+v %+v", d, b)
	}
	no := false
	out, err = SetPartsMix(out, "song", map[string]PartMix{"drums": {Solo: &no}, "bass": {Mute: &no}})
	if err != nil {
		t.Fatal(err)
	}
	c = mustLoad(t, out)
	if d := partsClip(c, "song-drums"); d.Solo || *d.Gain != 0.5 {
		t.Errorf("solo off: %+v", d)
	}
	big := 3.0
	if _, err := SetPartsMix(def, "song", map[string]PartMix{"drums": {Volume: &big}}); kindOf(err) != PartsBadRequest {
		t.Errorf("volume 3: %v", err)
	}
	if _, err := SetPartsMix(def, "song", map[string]PartMix{"vocals": {Mute: &yes}}); kindOf(err) != PartsNotFound {
		t.Errorf("a part the song does not have: %v", err)
	}
	if _, err := SetPartsMix(def, "song", map[string]PartMix{}); kindOf(err) != PartsBadRequest {
		t.Errorf("nothing: %v", err)
	}
}

func TestCurrentAndKeepTake(t *testing.T) {
	seed := 1
	plan, err := ChangePart(split(t, "drums", "bass"), "song", "drums", "x", &seed)
	if err != nil {
		t.Fatal(err)
	}
	back, err := SetPartCurrent(plan.Definition, "song", "drums", 1)
	if err != nil {
		t.Fatal(err)
	}
	c := mustLoad(t, back)
	if partsClip(c, "song-drums") == nil || partsClip(c, "song-drums-2") != nil || len(c.PartTakes("song", "drums")) != 2 {
		t.Error("back to the first take")
	}
	if _, err := SetPartCurrent(back, "song", "drums", 9); kindOf(err) != PartsNotFound {
		t.Errorf("a take that was never made: %v", err)
	}
	res, err := KeepPartTake(plan.Definition, "song", "drums", 2)
	if err != nil {
		t.Fatal(err)
	}
	c = mustLoad(t, res.Definition)
	if !slices.Equal(res.Removed, []string{"song-drums"}) || partsClip(c, "song-drums-2") == nil {
		t.Errorf("removed %v", res.Removed)
	}
	if got := c.PartTakes("song", "drums"); len(got) != 1 || got[0].N != 2 {
		t.Errorf("the take kept keeps its number: %+v", got)
	}
	// the raw of the kept take stays
	has := false
	for _, tr := range c.Tracks {
		has = has || tr.ID == "song-drums-2-raw"
	}
	if !has {
		t.Error("the intermediate output of the kept take was removed")
	}
	// keeping the first removes the second and its raw
	res, err = KeepPartTake(plan.Definition, "song", "drums", 1)
	if err != nil || !slices.Equal(res.Removed, []string{"song-drums-2-raw", "song-drums-2"}) {
		t.Fatalf("keep 1: %+v %v", res, err)
	}
	if len(res.Touched) != 1 || res.Touched[0].ID != "song-parts" {
		t.Errorf("mixes touched: %+v", res.Touched)
	}
}
