package config

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// songpartschange.go: what the routes of the parts of a song write into a definition after the split (change add-song-parts, design D5, D7 and D8): a new take of
// a part made by a prompt, a part that is added, a part taken out, the volume, mute and solo of the parts, the current take and keeping one take. Like
// songpartsedit.go it edits the text in place and answers the new text; the caller checks it as a run would and saves it.

// PartsBadRequest is a request that is wrong in itself (a volume out of range, a name that is not a part of the engine's).
const PartsBadRequest PartsErrorKind = 100

// PartTake is a take of a part: its number (the n of its id, 1 for the first) and its track.
type PartTake struct {
	N     int
	Track Track
}

// PartTakes are the takes of a part of the song, by number. The intermediate outputs are not takes.
func (c *Config) PartTakes(song, part string) []PartTake {
	var out []PartTake
	for _, t := range c.Tracks {
		if t.PartOf != song || t.PartRaw || t.Task != TaskExtract || t.Stem != part {
			continue
		}
		prefix := PartTrackID(song, part, 1)
		switch {
		case t.ID == prefix:
			out = append(out, PartTake{N: 1, Track: t})
		case strings.HasPrefix(t.ID, prefix+"-"):
			if n, err := strconv.Atoi(strings.TrimPrefix(t.ID, prefix+"-")); err == nil && n >= 2 {
				out = append(out, PartTake{N: n, Track: t})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].N < out[j].N })
	return out
}

// nodeDel removes a key of a YAML mapping.
func nodeDel(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

// partsMixNode is the parts mix of a song in the text, nil when it has none.
func partsMixNode(root *yaml.Node, song string) *yaml.Node { return mixNode(root, PartsMixID(song)) }

// clipOf finds the clip of the parts mix that names one of the tracks.
func clipOf(mix *yaml.Node, tracks ...string) *yaml.Node {
	clips := nodeGet(mix, "clips")
	if clips == nil {
		return nil
	}
	for _, cl := range clips.Content {
		if v := nodeGet(cl, "track"); v != nil && slices.Contains(tracks, v.Value) {
			return cl
		}
	}
	return nil
}

// takeIDs are the ids of every take of a part and of its intermediate outputs.
func (c *Config) takeIDs(song, part string) (takes, raws []string) {
	for _, t := range c.PartTakes(song, part) {
		takes = append(takes, t.Track.ID)
	}
	for _, t := range c.Tracks {
		if t.PartOf == song && t.PartRaw && (t.PartName() == part || slices.Contains(t.Parts, part)) {
			raws = append(raws, t.ID)
		}
	}
	return
}

// newTakes writes the tracks of a new take of one part (an add on the helper mix, then the extract of the part from its output) or of several new parts (one
// complete, then an extract each), and puts the new takes in the parts mix: the clip of a part that is there names the new take, a new part gets a clip.
func newTakes(def []byte, song string, parts []string, prompt string, seed *int, helper string, add bool) (*PartsPlan, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	v, err := cfg.sourceVariant(songTrack, 0)
	if err != nil {
		return nil, err
	}
	doc, root, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	plan := &PartsPlan{Mix: PartsMixID(song), Variant: v}
	prompt = strings.TrimSpace(prompt)
	source := "mix:" + helper

	var raw Track
	var extracts []Track
	switch {
	case len(parts) == 1:
		p := parts[0]
		n := cfg.NextPartTake(song, p)
		raw = Track{ID: PartRawID(song, p, n), Prompt: prompt, Task: TaskAdd, Source: source, Part: p, PartOf: song, PartRaw: true}
		extracts = []Track{{ID: PartTrackID(song, p, n), Prompt: p + " of " + song, Task: TaskExtract, Source: "song:" + raw.ID, Stem: p, PartOf: song}}
		if seed != nil { // the same request is the same take: what was made for it is used again
			for _, t := range cfg.PartTracks(song) {
				if t.PartRaw && t.Task == TaskAdd && t.Part == p && t.Prompt == prompt && t.Seed != nil && *t.Seed == *seed {
					raw.ID = t.ID
					extracts[0].ID = strings.TrimSuffix(t.ID, "-raw")
					extracts[0].Source = "song:" + t.ID
					raw.Prompt = ""
				}
			}
		}
	default:
		n := cfg.NextPartTake(song, parts[0])
		raw = Track{ID: PartRawID(song, parts[0], n), Prompt: prompt, Task: TaskComplete, Source: source, Parts: slices.Clone(parts), PartOf: song, PartRaw: true}
		for _, p := range parts {
			extracts = append(extracts, Track{ID: PartTrackID(song, p, cfg.NextPartTake(song, p)), Prompt: p + " of " + song, Task: TaskExtract,
				Source: "song:" + raw.ID, Stem: p, PartOf: song})
		}
	}
	reused := raw.Prompt == "" && len(parts) == 1
	if !reused {
		raw.Seed = seed
		if raw.Seed == nil {
			raw.Seed = ptrInt(seedFor(raw.ID))
		}
		n, err := encodeNode(raw)
		if err != nil {
			return nil, err
		}
		tracks.Content = append(tracks.Content, n)
		for i := range extracts {
			extracts[i].Seed = ptrInt(seedFor(extracts[i].ID))
			n, err := encodeNode(extracts[i])
			if err != nil {
				return nil, err
			}
			tracks.Content = append(tracks.Content, n)
		}
	}
	plan.Tracks = []string{raw.ID}
	for _, e := range extracts {
		plan.Tracks = append(plan.Tracks, e.ID)
	}

	// the mix: a part that was there plays its new take, a new part joins
	var joined []string
	mix := partsMixNode(root, song)
	for i, p := range parts {
		old := cfg.partTake(song, p)
		if cl := clipOf(mix, old); old != "" && mix != nil && cl != nil {
			nodeSet(cl, "track", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: extracts[i].ID})
			continue
		}
		joined = append(joined, extracts[i].ID)
	}
	if len(joined) > 0 {
		if err := cfg.joinPartsMix(root, song, joined); err != nil {
			return nil, err
		}
	}
	if add {
		if err := setSongParts(trackNode(tracks, song), appendMissing(songTrack.SongParts, parts)); err != nil {
			return nil, err
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	plan.Definition = out
	return plan, nil
}

// ChangePart makes a new take of a part the song has by a prompt (design D5): the helper mix of the other parts, an add on it and the extract of the part from
// its output. The new take is the one the parts mix plays; the old one stays. With a seed, asking again for the same prompt finds the take it made.
func ChangePart(def []byte, song, part, prompt string, seed *int) (*PartsPlan, error) {
	if err := checkPartNames([]string{part}); err != nil {
		return nil, err
	}
	if strings.TrimSpace(prompt) == "" {
		return nil, partsErr(PartsBadRequest, "prompt is needed: what the part should sound like")
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(songTrack.SongParts, part) || cfg.partTake(song, part) == "" {
		return nil, partsErr(PartsNotFound, "the song has no part %q: add it, or split the song asking for it", part)
	}
	withHelper, helper, err := EnsureWithoutMix(def, song, part)
	if err != nil {
		return nil, err
	}
	return newTakes(withHelper, song, []string{part}, prompt, seed, helper, false)
}

// AddParts adds parts the song does not have by a prompt: one part is an add and an extract, several are one complete and an extract each. A part the song
// has is a conflict: it is changed, not added.
func AddParts(def []byte, song string, parts []string, prompt string, seed *int) (*PartsPlan, error) {
	if err := checkPartNames(parts); err != nil {
		return nil, err
	}
	if strings.TrimSpace(prompt) == "" {
		return nil, partsErr(PartsBadRequest, "prompt is needed: what the new part should sound like")
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		if slices.Contains(songTrack.SongParts, p) || cfg.partTake(song, p) != "" {
			return nil, partsErr(PartsConflict, "the song already has the part %q: change it with the change route", p)
		}
		if cfg.ForeignID(PartTrackID(song, p, 1)) {
			return nil, partsErr(PartsConflict, "the project already has a track %q that is not a part: rename it, or choose other parts", PartTrackID(song, p, 1))
		}
	}
	withHelper, helper, err := EnsureWithoutMix(def, song, parts[0])
	if err != nil {
		return nil, err
	}
	return newTakes(withHelper, song, parts, prompt, seed, helper, true)
}

// RemovePart takes a part out of the parts mix and out of the song's parts list; its tracks and files stay as takes.
func RemovePart(def []byte, song, part string) ([]byte, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(songTrack.SongParts, part) {
		return nil, partsErr(PartsNotFound, "the song has no part %q", part)
	}
	doc, root, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	var left []string
	for _, p := range songTrack.SongParts {
		if p != part {
			left = append(left, p)
		}
	}
	songNode := trackNode(tracks, song)
	if len(left) == 0 {
		nodeDel(songNode, "song_parts")
	} else if err := setSongParts(songNode, left); err != nil {
		return nil, err
	}
	if mix := partsMixNode(root, song); mix != nil {
		takes, _ := cfg.takeIDs(song, part)
		if clips := nodeGet(mix, "clips"); clips != nil && clips.Kind == yaml.SequenceNode {
			var keep []*yaml.Node
			for _, cl := range clips.Content {
				if v := nodeGet(cl, "track"); v == nil || !slices.Contains(takes, v.Value) {
					keep = append(keep, cl)
				}
			}
			clips.Content = keep
		}
	}
	return yaml.Marshal(doc)
}

// PartMix is what the mixer sets for a part; a field that is nil is left as it was.
type PartMix struct {
	Volume *float64 `json:"volume,omitempty"`
	Mute   *bool    `json:"mute,omitempty"`
	Solo   *bool    `json:"solo,omitempty"`
}

// SetPartsMix writes the volume (the gain of the clip), the mute and the solo of parts of the song into the parts mix.
func SetPartsMix(def []byte, song string, set map[string]PartMix) ([]byte, error) {
	if len(set) == 0 {
		return nil, partsErr(PartsBadRequest, "send an object keyed by part, each with volume, mute or solo")
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(set))
	for p := range set {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		s := set[p]
		switch {
		case !slices.Contains(MusicStems, p):
			return nil, partsErr(PartsBadRequest, "%q is not a part the engine takes: use one of %s", p, strings.Join(MusicStems, ", "))
		case !slices.Contains(songTrack.SongParts, p):
			return nil, partsErr(PartsNotFound, "the song has no part %q", p)
		case s.Volume != nil && (*s.Volume < 0 || *s.Volume > MaxClipGain):
			return nil, partsErr(PartsBadRequest, "volume of %q must be from 0 to %g", p, MaxClipGain)
		case s.Volume == nil && s.Mute == nil && s.Solo == nil:
			return nil, partsErr(PartsBadRequest, "%q sets nothing: send volume, mute or solo", p)
		}
	}
	doc, root, _, err := docOf(def)
	if err != nil {
		return nil, err
	}
	mix := partsMixNode(root, song)
	if mix == nil {
		return nil, partsErr(PartsNotFound, "the song has no parts mix")
	}
	for _, p := range names {
		take := cfg.partTake(song, p)
		cl := clipOf(mix, take)
		if cl == nil {
			return nil, partsErr(PartsNotFound, "the part %q is not in the parts mix", p)
		}
		s := set[p]
		if s.Volume != nil {
			n, err := encodeNode(*s.Volume)
			if err != nil {
				return nil, err
			}
			nodeSet(cl, "gain", n)
		}
		for _, f := range []struct {
			key string
			v   *bool
		}{{"mute", s.Mute}, {"solo", s.Solo}} {
			if f.v == nil {
				continue
			}
			if *f.v {
				nodeSet(cl, f.key, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"})
			} else {
				nodeDel(cl, f.key)
			}
		}
	}
	return yaml.Marshal(doc)
}

// SetPartCurrent makes take n (the number in the id of its track) the one the part plays in the parts mix.
func SetPartCurrent(def []byte, song, part string, take int) ([]byte, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(songTrack.SongParts, part) {
		return nil, partsErr(PartsNotFound, "the song has no part %q", part)
	}
	var want string
	var all []string
	for _, t := range cfg.PartTakes(song, part) {
		all = append(all, t.Track.ID)
		if t.N == take {
			want = t.Track.ID
		}
	}
	if want == "" {
		return nil, partsErr(PartsNotFound, "the part %q has no take %d", part, take)
	}
	doc, root, _, err := docOf(def)
	if err != nil {
		return nil, err
	}
	mix := partsMixNode(root, song)
	cl := clipOf(mix, all...)
	if cl == nil {
		return nil, partsErr(PartsNotFound, "the part %q is not in the parts mix", part)
	}
	nodeSet(cl, "track", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: want})
	return yaml.Marshal(doc)
}

// MixMoved is a mix whose clips a change of takes moved: its id and how many.
type MixMoved struct {
	ID    string `json:"id"`
	Clips int    `json:"clips"`
}

// KeepResult is what keeping one take of a part did to the definition.
type KeepResult struct {
	Definition []byte
	Removed    []string   // the tracks taken out (the other takes and their intermediate outputs)
	Touched    []MixMoved // the mixes whose clips were moved to the kept take
}

// KeepPartTake makes take n the only take of the part: the other takes and their intermediate outputs leave the definition and every mix clip that named one
// is moved to the kept take. The caller deletes the files of what was removed. The numbers of the kept take do not change.
func KeepPartTake(def []byte, song, part string, take int) (*KeepResult, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(songTrack.SongParts, part) {
		return nil, partsErr(PartsNotFound, "the song has no part %q", part)
	}
	var keep string
	for _, t := range cfg.PartTakes(song, part) {
		if t.N == take {
			keep = t.Track.ID
		}
	}
	if keep == "" {
		return nil, partsErr(PartsNotFound, "the part %q has no take %d", part, take)
	}
	takes, raws := cfg.takeIDs(song, part)
	gone := map[string]bool{}
	for _, id := range append(slices.Clone(takes), raws...) {
		if id != keep && id != keep+"-raw" {
			gone[id] = true
		}
	}
	// a complete made the raw of several parts at once: it goes only when no part that read it stays
	for _, id := range raws {
		for _, t := range cfg.Tracks {
			if t.PartOf == song && !gone[t.ID] && t.ID != id && t.Source == "song:"+id {
				delete(gone, id)
			}
		}
	}
	doc, root, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	res := &KeepResult{}
	var kept []*yaml.Node
	for _, item := range tracks.Content {
		if v := nodeGet(item, "id"); v != nil && gone[v.Value] {
			res.Removed = append(res.Removed, v.Value)
			continue
		}
		kept = append(kept, item)
	}
	tracks.Content = kept
	if mixes := nodeGet(root, "mixes"); mixes != nil && mixes.Kind == yaml.SequenceNode {
		for _, mix := range mixes.Content {
			moved := 0
			if clips := nodeGet(mix, "clips"); clips != nil && clips.Kind == yaml.SequenceNode {
				for _, cl := range clips.Content {
					if v := nodeGet(cl, "track"); v != nil && gone[v.Value] {
						nodeSet(cl, "track", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: keep})
						moved++
					}
				}
			}
			if moved > 0 {
				id := ""
				if v := nodeGet(mix, "id"); v != nil {
					id = v.Value
				}
				res.Touched = append(res.Touched, MixMoved{ID: id, Clips: moved})
			}
		}
	}
	// the part must play the kept take even when the old current one was not among the clips moved
	if mix := partsMixNode(root, song); mix != nil {
		if cl := clipOf(mix, keep); cl == nil {
			if cl := clipOf(mix, takes...); cl != nil {
				nodeSet(cl, "track", &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: keep})
			}
		}
	}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	res.Definition = b
	return res, nil
}
