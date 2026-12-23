package config

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// songpartsedit.go writes the parts of a song into the text of a definition (change add-song-parts, design D1, D3, D5): the extract tracks of a split, the parts
// mix, the song's own song_parts list, and the tracks of a change or an add. It works on the text in place, so what the definition had (comments, order) stays, and
// answers the whole new text; the caller checks it as a run would and saves it. Nothing here touches a file or starts a run.

// PartsErrorKind says what was wrong with a request about parts, for the caller to turn into an answer.
type PartsErrorKind int

const (
	// PartsNotFound says the song, or the part, is not there.
	PartsNotFound PartsErrorKind = iota
	// PartsInvalid says a name or a number that cannot be.
	PartsInvalid
	// PartsConflict says the request meets something that exists.
	PartsConflict
)

// PartsError is a request about parts that cannot be done.
type PartsError struct {
	Kind PartsErrorKind
	Msg  string
}

func (e *PartsError) Error() string { return e.Msg }

func partsErr(k PartsErrorKind, format string, a ...any) *PartsError {
	return &PartsError{Kind: k, Msg: fmt.Sprintf(format, a...)}
}

// PartsPlan is the outcome of writing parts: the new text, what a run has to make, in order, and the mix it renders.
type PartsPlan struct {
	Definition []byte
	Tracks     []string // the tracks to run: a raw output before the take read from it
	Mix        string   // the parts mix, to render in the same run
	Variant    int      // 1-based take of the song the parts read
	Unchanged  bool     // nothing was written and there is nothing to run
	Rejoined   []string // parts that were taken out and have joined the mix again with the take they had
	Removed    []string // the tracks of parts made the old way that the split replaces; the caller deletes their files
}

// seedFor is a stable seed for a track: the same id gives the same take, so a run of it twice finds its cache.
func seedFor(id string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return int(h.Sum32() & 0x7fffffff)
}

// docOf parses a definition for editing.
func docOf(def []byte) (*yaml.Node, *yaml.Node, *yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(def, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, nil, partsErr(PartsInvalid, "the definition of the project is not valid, so parts cannot be written in it")
	}
	root := doc.Content[0]
	tracks := nodeGet(root, "tracks")
	if tracks == nil || tracks.Kind != yaml.SequenceNode {
		return nil, nil, nil, partsErr(PartsInvalid, "the project has no tracks: it is not a music project")
	}
	return &doc, root, tracks, nil
}

func nodeGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func nodeSet(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

func encodeNode(v any) (*yaml.Node, error) {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return nil, err
	}
	return &n, nil
}

// trackNode finds the mapping of a track in the tracks sequence.
func trackNode(tracks *yaml.Node, id string) *yaml.Node {
	for _, item := range tracks.Content {
		if v := nodeGet(item, "id"); v != nil && v.Value == id {
			return item
		}
	}
	return nil
}

// mixNode finds the mapping of a mix, nil when there is none.
func mixNode(root *yaml.Node, id string) *yaml.Node {
	mixes := nodeGet(root, "mixes")
	if mixes == nil || mixes.Kind != yaml.SequenceNode {
		return nil
	}
	for _, item := range mixes.Content {
		if v := nodeGet(item, "id"); v != nil && v.Value == id {
			return item
		}
	}
	return nil
}

// addMix appends a mix to the mixes of the definition, creating the list when it has none.
func addMix(root *yaml.Node, m Mix) error {
	n, err := encodeNode(m)
	if err != nil {
		return err
	}
	mixes := nodeGet(root, "mixes")
	if mixes == nil || mixes.Kind != yaml.SequenceNode {
		mixes = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		nodeSet(root, "mixes", mixes)
	}
	mixes.Content = append(mixes.Content, n)
	return nil
}

// setSongParts writes the parts a song asks for.
func setSongParts(song *yaml.Node, parts []string) error {
	n, err := encodeNode(parts)
	if err != nil {
		return err
	}
	n.Style = yaml.FlowStyle
	nodeSet(song, "song_parts", n)
	return nil
}

// partTake is the current take of a part of the song: the non-raw track of the part that the clip of the parts mix names, else the highest take. "" when none.
func (c *Config) partTake(song, part string) string {
	var takes []Track
	for _, t := range c.PartTracks(song) {
		if !t.PartRaw && t.PartName() == part {
			takes = append(takes, t)
		}
	}
	if len(takes) == 0 {
		return ""
	}
	for _, m := range c.Mixes {
		if m.ID != PartsMixID(song) {
			continue
		}
		for _, cl := range m.Clips {
			for _, t := range takes {
				if cl.Track == t.ID {
					return t.ID
				}
			}
		}
	}
	return takes[len(takes)-1].ID
}

// PartTakeOf is the current take of a part of the song, "" when it has none.
func (c *Config) PartTakeOf(song, part string) string { return c.partTake(song, part) }

// songOf finds the song a request is about.
func (c *Config) songOf(song string) (Track, error) {
	for _, t := range c.Tracks {
		if t.ID == song {
			if t.PartOf != "" {
				return t, partsErr(PartsInvalid, "%q is a part of %q, not a song: ask for the parts of the song", song, t.PartOf)
			}
			return t, nil
		}
	}
	return Track{}, partsErr(PartsNotFound, "the project has no track %q", song)
}

// checkSplitNames checks the parts a split can give.
func checkSplitNames(parts []string) error {
	if len(parts) == 0 {
		return partsErr(PartsInvalid, "name at least one part: %s", strings.Join(SeparateStems, ", "))
	}
	seen := map[string]bool{}
	for _, p := range parts {
		switch {
		case !slices.Contains(SeparateStems, p) && !slices.Contains(ExtraStems, p):
			return partsErr(PartsInvalid, "%q cannot be split out: a split gives %s (guitar, keyboard and the rest of the instruments are in %q). It can be added with a prompt", p, strings.Join(SeparateStems, ", "), PartOther)
		case seen[p]:
			return partsErr(PartsInvalid, "part %q is repeated", p)
		}
		seen[p] = true
	}
	return nil
}

func checkPartNames(parts []string) error {
	if slices.Contains(parts, PartOther) {
		return partsErr(PartsInvalid, "%q is what a split leaves, not an instrument: name the instrument to add", PartOther)
	}
	if len(parts) == 0 {
		return partsErr(PartsInvalid, "name at least one part: %s", strings.Join(MusicStems, ", "))
	}
	seen := map[string]bool{}
	for _, p := range parts {
		if !slices.Contains(MusicStems, p) {
			return partsErr(PartsInvalid, "part %q is invalid: use one of %s", p, strings.Join(MusicStems, ", "))
		}
		if seen[p] {
			return partsErr(PartsInvalid, "part %q is repeated", p)
		}
		seen[p] = true
	}
	return nil
}

// existingVariant is the take (1-based) of the song the parts it already has were read from, 0 when it has none.
func (c *Config) existingVariant(song string) int {
	for _, t := range c.PartTracks(song) {
		if (t.Task != TaskExtract && t.Task != TaskSeparate) || t.PartRaw {
			continue
		}
		if ref, err := ParseSource(t.Source); err == nil && ref.Kind == SourceSong && ref.Name == song {
			return ref.Variant
		}
	}
	return 0
}

// sourceVariant is the 1-based take of the song the parts read: the one asked for, else the one the parts already have, else the best take.
func (c *Config) sourceVariant(songTrack Track, asked int) (int, error) {
	have := c.existingVariant(songTrack.ID)
	switch {
	case asked > 0 && have > 0 && asked != have:
		return 0, partsErr(PartsConflict, "the parts of %q are of take %d: remove them, or keep one take of the song, to take them from another", songTrack.ID, have-1)
	case asked > songTrack.EffectiveVariants():
		return 0, partsErr(PartsInvalid, "the song has %d takes: variant must be from 0 to %d", songTrack.EffectiveVariants(), songTrack.EffectiveVariants()-1)
	case asked > 0:
		return asked, nil
	case have > 0:
		return have, nil
	}
	return songTrack.BestVariant(), nil
}

// EnsureSongParts writes the parts of a song that are not there (design D3, D11). A split cuts the song with demucs, which gives all its parts in one separation, so
// every one of SeparateStems that the song has no take of is written, whichever were asked: together they are the song. A part that was taken out joins the mix again
// when it is asked. The parts made the old way (extract) are replaced. variant is the 1-based take of the song, 0 for the one its parts already read or else the best.
func EnsureSongParts(def []byte, song string, parts []string, variant int) (*PartsPlan, error) {
	if err := checkSplitNames(parts); err != nil {
		return nil, err
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, err
	}
	if !songTrack.IsOwn() && songTrack.Task == TaskExtract {
		return nil, partsErr(PartsInvalid, "%q is itself a part made by an extract: ask for the parts of a song", song)
	}
	splittable := cfg.Splittable(songTrack)
	for _, p := range parts {
		if !slices.Contains(splittable, p) {
			return nil, partsErr(PartsInvalid, "%q cannot be split out of %q: guitar and keyboard stay in %q for this song (it is not of an engine whose separation gives them). It can be added with a prompt", p, song, PartOther)
		}
	}
	v, err := cfg.sourceVariant(songTrack, variant)
	if err != nil {
		return nil, err
	}
	stripped, removed, err := cfg.dropOldMethod(def, song)
	if err != nil {
		return nil, err
	}
	if len(removed) > 0 {
		if cfg, err = LoadBytes(stripped); err != nil {
			return nil, err
		}
		if songTrack, err = cfg.songOf(song); err != nil {
			return nil, err
		}
	}
	doc, root, tracks, err := docOf(stripped)
	if err != nil {
		return nil, err
	}
	plan := &PartsPlan{Mix: PartsMixID(song), Variant: v, Removed: removed}
	var newTracks, rejoin, clips, added []string // clips: the tracks that get a clip in the parts mix; added: the names that join song_parts
	for _, p := range PartNames() {
		asked, stem := slices.Contains(parts, p), slices.Contains(SeparateStems, p)
		if !asked && !stem {
			continue
		}
		take := cfg.partTake(song, p)
		switch {
		case take != "" && slices.Contains(songTrack.SongParts, p):
			continue
		case take != "":
			if !asked {
				continue
			}
			rejoin, clips, added = append(rejoin, p), append(clips, take), append(added, p)
		default:
			id := PartTrackID(song, p, cfg.NextPartTake(song, p))
			if first := PartTrackID(song, p, 1); cfg.ForeignID(first) {
				return nil, partsErr(PartsConflict, "the project already has a track %q that is not a part: rename it", first)
			}
			n, err := encodeNode(Track{ID: id, Prompt: p + " of " + song, Task: TaskSeparate, Source: fmt.Sprintf("song:%s/%d", song, v), Stem: p, PartOf: song})
			if err != nil {
				return nil, err
			}
			tracks.Content = append(tracks.Content, n)
			newTracks, clips, added = append(newTracks, id), append(clips, id), append(added, p)
		}
	}
	if len(newTracks) == 0 && len(rejoin) == 0 && len(removed) == 0 {
		return &PartsPlan{Definition: def, Unchanged: true, Mix: plan.Mix, Variant: v}, nil
	}
	// The rest is what is left after the extra parts, so it is made again when they, or it, join.
	touched, extras := false, false
	for _, p := range added {
		touched = touched || p == PartOther || slices.Contains(ExtraStems, p)
		extras = extras || slices.Contains(ExtraStems, p)
	}
	for _, t := range cfg.PartTracks(song) {
		extras = extras || t.IsExtraCut()
	}
	if rest := PartTrackID(song, PartOther, 1); touched && extras && !slices.Contains(newTracks, rest) && trackNode(tracks, rest) != nil {
		newTracks = append(newTracks, rest)
	}
	if len(clips) > 0 {
		if err := cfg.joinPartsMix(root, song, clips); err != nil {
			return nil, err
		}
		if err := setSongParts(trackNode(tracks, song), appendMissing(songTrack.SongParts, added)); err != nil {
			return nil, err
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	plan.Definition, plan.Tracks, plan.Rejoined = out, newTracks, rejoin
	return plan, nil
}

// dropOldMethod takes out the parts of the song made with extract (and the outputs they were read from), which were the whole song again (D11). A mix of the person
// that plays one which the split does not make again is a conflict.
func (c *Config) dropOldMethod(def []byte, song string) ([]byte, []string, error) {
	var old []string
	again := map[string]bool{}
	for _, t := range c.PartTracks(song) {
		if t.Task == TaskExtract || t.PartRaw {
			old = append(old, t.ID)
		}
	}
	if len(old) == 0 {
		return def, nil, nil
	}
	for _, p := range SeparateStems {
		again[PartTrackID(song, p, 1)] = true
	}
	for _, m := range c.Mixes {
		for _, cl := range m.Clips {
			if m.PartsOf != song && slices.Contains(old, cl.Track) && !again[cl.Track] {
				return nil, nil, partsErr(PartsConflict, "your mix %q plays %q, a part made the old way that a split does not make again: take that clip out first", m.ID, cl.Track)
			}
		}
	}
	r, err := removeTakes(def, song, old, again)
	if err != nil {
		return nil, nil, err
	}
	return r.Definition, r.Tracks, nil
}

func ptrInt(v int) *int { return &v }

func appendMissing(have, add []string) []string {
	out := slices.Clone(have)
	for _, p := range add {
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// joinPartsMix gives the parts mix of the song a clip for each track that has none: it creates the mix when it is not there, and refuses one that the routes
// did not write under that id.
func (c *Config) joinPartsMix(root *yaml.Node, song string, trackIDs []string) error {
	id := PartsMixID(song)
	node := mixNode(root, id)
	if node == nil {
		for _, m := range c.Mixes {
			if m.ID == id {
				return partsErr(PartsConflict, "the project already has a mix %q that is not the parts of the song", id)
			}
		}
		var cl []Clip
		for _, t := range trackIDs {
			cl = append(cl, Clip{Track: t})
		}
		return addMix(root, Mix{ID: id, PartsOf: song, Clips: cl})
	}
	if v := nodeGet(node, "parts_of"); v == nil || v.Value != song {
		return partsErr(PartsConflict, "the project already has a mix %q that is not the parts of the song", id)
	}
	clips := nodeGet(node, "clips")
	if clips == nil || clips.Kind != yaml.SequenceNode {
		clips = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		nodeSet(node, "clips", clips)
	}
	for _, t := range trackIDs {
		has := false
		for _, cl := range clips.Content {
			if v := nodeGet(cl, "track"); v != nil && v.Value == t {
				has = true
			}
		}
		if has {
			continue
		}
		n, err := encodeNode(Clip{Track: t})
		if err != nil {
			return err
		}
		clips.Content = append(clips.Content, n)
	}
	return nil
}

// MaterializeSongParts writes, for every song that asks for parts (song_parts) that are not tracks yet, what a split would have written. It answers the new text and
// whether it changed anything: a definition that has all its parts is returned as it is.
func MaterializeSongParts(def []byte) ([]byte, bool, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return def, false, err
	}
	out, changed := def, false
	for _, t := range cfg.Tracks {
		if len(t.SongParts) == 0 || t.PartOf != "" {
			continue
		}
		var missing []string
		for _, p := range t.SongParts {
			if cfg.partTake(t.ID, p) == "" {
				missing = append(missing, p)
			}
		}
		if len(missing) == 0 {
			continue
		}
		plan, err := EnsureSongParts(out, t.ID, missing, 0)
		if err != nil {
			return def, false, fmt.Errorf("the parts of %q: %w", t.ID, err)
		}
		if !plan.Unchanged {
			out, changed = plan.Definition, true
		}
	}
	return out, changed, nil
}

// OnlyWithParts adds to a run's only list the parts and the parts mix of every song that the list names and that asks for parts, so a run that makes the song
// makes its parts after it. An empty list (the whole project) is left empty.
func OnlyWithParts(def []byte, only string) string {
	if only == "" {
		return only
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		return only
	}
	ids := strings.Split(only, ",")
	out := slices.Clone(ids)
	for _, t := range cfg.Tracks {
		if len(t.SongParts) == 0 || !slices.Contains(ids, t.ID) {
			continue
		}
		for _, p := range cfg.PartTracks(t.ID) {
			if !slices.Contains(out, p.ID) && slices.Contains(t.SongParts, p.PartName()) {
				out = append(out, p.ID)
			}
		}
		if mix := PartsMixID(t.ID); !slices.Contains(out, mix) {
			for _, m := range cfg.Mixes {
				if m.ID == mix {
					out = append(out, mix)
				}
			}
		}
	}
	return strings.Join(out, ",")
}

// EnsureWithoutMix writes the helper mix a change or an add reads (design D5): the current take of every other part of the song with the volume of the parts mix
// (a muted part is left out, solo is ignored), or the song itself when there is no other part. It is written again each time, so it follows the parts as they are; the
// text comes back as it was when nothing differs. It answers the id of the mix.
func EnsureWithoutMix(def []byte, song, part string) (out []byte, mixID string, err error) {
	if !slices.Contains(PartNames(), part) {
		return nil, "", partsErr(PartsInvalid, "part %q is invalid: use one of %s", part, strings.Join(MusicStems, ", "))
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, "", err
	}
	songTrack, err := cfg.songOf(song)
	if err != nil {
		return nil, "", err
	}
	mixID = WithoutMixID(song, part)
	var parts Mix
	for _, m := range cfg.Mixes {
		if m.ID == PartsMixID(song) {
			parts = m
		}
		if m.ID == mixID && m.PartsOf != song {
			return nil, "", partsErr(PartsConflict, "the project already has a mix %q that is not the helper of the song", mixID)
		}
	}
	var clips []Clip
	for _, p := range PartNames() {
		if p == part {
			continue
		}
		take := cfg.partTake(song, p)
		if take == "" {
			continue
		}
		clip := Clip{Track: take}
		for _, c := range parts.Clips {
			if c.Track == take {
				if c.Mute {
					clip.Mute = true
				}
				clip.Gain = c.Gain
			}
		}
		if clip.Mute {
			continue
		}
		clips = append(clips, clip)
	}
	if len(clips) == 0 {
		v, err := cfg.sourceVariant(songTrack, 0)
		if err != nil {
			return nil, "", err
		}
		clips = []Clip{{Track: song, Variant: ptrInt(v)}}
	}
	doc, root, _, err := docOf(def)
	if err != nil {
		return nil, "", err
	}
	mixes := nodeGet(root, "mixes")
	if mixes == nil || mixes.Kind != yaml.SequenceNode {
		mixes = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		nodeSet(root, "mixes", mixes)
	}
	n, err := encodeNode(Mix{ID: mixID, PartsOf: song, Clips: clips})
	if err != nil {
		return nil, "", err
	}
	if cur := mixNode(root, mixID); cur != nil {
		*cur = *n
	} else {
		mixes.Content = append(mixes.Content, n)
	}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return nil, "", err
	}
	// the same mix written again changes nothing: the old text is kept byte for byte
	if old, err := LoadBytes(def); err == nil {
		if nw, err := LoadBytes(b); err == nil && sameMix(old, nw, mixID) {
			return def, mixID, nil
		}
	}
	return b, mixID, nil
}

// sameMix says whether a mix has the same clips in two definitions.
func sameMix(a, b *Config, id string) bool {
	find := func(c *Config) *Mix {
		for i := range c.Mixes {
			if c.Mixes[i].ID == id {
				return &c.Mixes[i]
			}
		}
		return nil
	}
	x, y := find(a), find(b)
	if x == nil || y == nil {
		return false
	}
	xb, _ := yaml.Marshal(x)
	yb, _ := yaml.Marshal(y)
	return string(xb) == string(yb)
}

// PartsVariant is the take (1-based) of the song the parts of it were extracted from, 0 when it has none.
func (c *Config) PartsVariant(song string) int { return c.existingVariant(song) }
