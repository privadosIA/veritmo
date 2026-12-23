package config

import (
	"fmt"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

// patterns.go: the step patterns of a song (openspec change add-song-patterns, design D3). A pattern belongs to a song and is kept in its definition (so the
// versions and the undo of the definition cover it): rows of sounds of a kit, a length in steps, a step size and, for each step, on or off, a velocity and a repeat.
// It is laid on the beat grid of the song from one bar to another and repeats to fill them. The rendering is in package pattern.

// The limits of a pattern.
const (
	PatternMinSteps  = 8
	PatternMaxSteps  = 64
	PatternMaxRows   = 16
	PatternMaxRepeat = 4
	// MaxPatterns is how many patterns a song holds.
	MaxPatterns = 16
	// PatternMaxBars is the longest stretch of bars a pattern is laid on.
	PatternMaxBars = 256
)

// The step sizes: the note a step lasts (a bar has four beats).
const (
	StepEighth        = "1/8"
	StepSixteenth     = "1/16"
	StepThirtySeconds = "1/32"
)

// PatternSteps are the step sizes a pattern can have.
var PatternSteps = []string{StepEighth, StepSixteenth, StepThirtySeconds}

var patternNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,29}$`)
var patternSoundRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// PatternCell is one step of a row: on or off, how hard (0 to 1; 1 when unset) and how many times it is played within the step (1 to 4; 1 when unset, as a note
// repeat).
type PatternCell struct {
	On       bool     `yaml:"on" json:"on"`
	Velocity *float64 `yaml:"velocity,omitempty" json:"velocity,omitempty"`
	Repeat   int      `yaml:"repeat,omitempty" json:"repeat,omitempty"`
}

// PatternRow is a sound of the kit and what it plays in each step. Volume (0 to 2, 1 when unset) and Pan (-1 left to 1 right, 0 when unset) are the row's;
// Mute and Solo work as in a mixer: with any row soloed, only the soloed rows are heard.
type PatternRow struct {
	Sound  string        `yaml:"sound" json:"sound"`
	Mute   bool          `yaml:"mute,omitempty" json:"mute,omitempty"`
	Solo   bool          `yaml:"solo,omitempty" json:"solo,omitempty"`
	Volume *float64      `yaml:"volume,omitempty" json:"volume,omitempty"`
	Pan    *float64      `yaml:"pan,omitempty" json:"pan,omitempty"`
	Cells  []PatternCell `yaml:"cells" json:"cells"`
}

// Pattern is a step pattern of a song. It starts at bar FromBar and ends where ToBar starts (bars count from 1; ToBar is not played): bars 9 to 17 are eight bars.
type Pattern struct {
	Name    string `yaml:"name" json:"name"`
	Kit     string `yaml:"kit" json:"kit"`
	Steps   int    `yaml:"steps" json:"steps"`
	Step    string `yaml:"step,omitempty" json:"step,omitempty"`
	FromBar int    `yaml:"from_bar" json:"from_bar"`
	ToBar   int    `yaml:"to_bar" json:"to_bar"`
	// OffsetSteps and OffsetMS move the whole pattern later (positive) or earlier (negative) than the grid puts it: by that many steps (a fraction is fine) and by that many
	// milliseconds, the two added. They are the by-ear adjustment for a song whose beat the grid did not find exactly. TempoRatio says that the song moves that many times
	// faster than its grid does (1.5 for a grid that took 96 BPM where the player feels 144; 0.5 for one that took double): the steps get that much closer. 0 or 1 is no change.
	OffsetSteps float64      `yaml:"offset_steps,omitempty" json:"offset_steps,omitempty"`
	OffsetMS    float64      `yaml:"offset_ms,omitempty" json:"offset_ms,omitempty"`
	TempoRatio  float64      `yaml:"tempo_ratio,omitempty" json:"tempo_ratio,omitempty"`
	Rows        []PatternRow `yaml:"rows" json:"rows"`
}

// The limits of the manual adjustments.
const (
	PatternMaxOffsetSteps = 32
	PatternMaxOffsetMS    = 2000
	PatternMinRatio       = 0.25
	PatternMaxRatio       = 4
)

// Ratio is the tempo ratio (1 when unset).
func (p Pattern) Ratio() float64 {
	if p.TempoRatio == 0 {
		return 1
	}
	return p.TempoRatio
}

// GridStepBeats is how many beats of the grid a step lasts: the step's beats divided by the tempo ratio.
func (p Pattern) GridStepBeats() float64 { return p.StepBeats() / p.Ratio() }

// ResolvedStep is the step size, 1/16 when unset.
func (p Pattern) ResolvedStep() string {
	if p.Step == "" {
		return StepSixteenth
	}
	return p.Step
}

// StepBeats is how many beats a step lasts: 0.5 for 1/8, 0.25 for 1/16, 0.125 for 1/32.
func (p Pattern) StepBeats() float64 {
	switch p.ResolvedStep() {
	case StepEighth:
		return 0.5
	case StepThirtySeconds:
		return 0.125
	}
	return 0.25
}

// PatternPartPrefix starts the name of a rendered pattern as a part of its song: `pattern-<name>`. It is not one of MusicStems: the part is not extracted from the
// song but placed from a kit, and it lives in the parts mix as a clip of the sources folder.
const PatternPartPrefix = "pattern-"

// PatternPart is the name of the part a rendered pattern is in its song.
func PatternPart(name string) string { return PatternPartPrefix + name }

// PatternOfPart is the pattern a part name stands for, "" when the name is not that of a rendered pattern.
func PatternOfPart(part string) string {
	if len(part) > len(PatternPartPrefix) && part[:len(PatternPartPrefix)] == PatternPartPrefix {
		return part[len(PatternPartPrefix):]
	}
	return ""
}

// PatternFile is the file of the sources folder a pattern is rendered to: `<song>-pattern-<name>.wav`.
func PatternFile(song, name string) string { return song + "-" + PatternPartPrefix + name + ".wav" }

// VelocityOf is the velocity of a cell (1 when unset).
func (c PatternCell) VelocityOf() float64 {
	if c.Velocity == nil {
		return 1
	}
	return *c.Velocity
}

// RepeatOf is how many times the cell is played within its step (1 when unset).
func (c PatternCell) RepeatOf() int {
	if c.Repeat < 1 {
		return 1
	}
	return c.Repeat
}

// VolumeOf and PanOf are the row's volume and pan with their defaults.
func (r PatternRow) VolumeOf() float64 {
	if r.Volume == nil {
		return 1
	}
	return *r.Volume
}

// PanOf is the pan of the row, 0 (the middle) when unset.
func (r PatternRow) PanOf() float64 {
	if r.Pan == nil {
		return 0
	}
	return *r.Pan
}

// Check says what is wrong with a pattern, naming the field; nil when it is a pattern.
func (p Pattern) Check() error {
	bad := func(format string, a ...any) error {
		return fmt.Errorf("pattern %q: "+format, append([]any{p.Name}, a...)...)
	}
	switch {
	case !patternNameRe.MatchString(p.Name):
		return fmt.Errorf("pattern: name %q must be 1 to 30 lower-case letters, digits and hyphens, starting with a letter or a digit", p.Name)
	case !patternSoundRe.MatchString(p.Kit):
		return bad("kit: %q is not the name of a kit (1 to 40 lower-case letters, digits and hyphens)", p.Kit)
	case p.Steps < PatternMinSteps || p.Steps > PatternMaxSteps:
		return bad("steps: %d is out of range (%d to %d)", p.Steps, PatternMinSteps, PatternMaxSteps)
	case p.Step != "" && !slices.Contains(PatternSteps, p.Step):
		return bad("step: %q is not one of 1/8, 1/16, 1/32", p.Step)
	case p.FromBar < 1:
		return bad("from_bar: %d is before the first bar (bars count from 1)", p.FromBar)
	case p.ToBar <= p.FromBar:
		return bad("to_bar: %d must be after from_bar %d (to_bar is the bar where it stops, not played)", p.ToBar, p.FromBar)
	case p.ToBar-p.FromBar > PatternMaxBars:
		return bad("to_bar: a pattern is laid on at most %d bars", PatternMaxBars)
	case p.OffsetSteps < -PatternMaxOffsetSteps || p.OffsetSteps > PatternMaxOffsetSteps:
		return bad("offset_steps: %g is out of range (-%d to %d)", p.OffsetSteps, PatternMaxOffsetSteps, PatternMaxOffsetSteps)
	case p.OffsetMS < -PatternMaxOffsetMS || p.OffsetMS > PatternMaxOffsetMS:
		return bad("offset_ms: %g is out of range (-%d to %d)", p.OffsetMS, PatternMaxOffsetMS, PatternMaxOffsetMS)
	case p.TempoRatio != 0 && (p.TempoRatio < PatternMinRatio || p.TempoRatio > PatternMaxRatio):
		return bad("tempo_ratio: %g is out of range (%g to %g)", p.TempoRatio, PatternMinRatio, float64(PatternMaxRatio))
	case len(p.Rows) == 0:
		return bad("rows: a pattern has at least one row")
	case len(p.Rows) > PatternMaxRows:
		return bad("rows: at most %d rows", PatternMaxRows)
	}
	for i, r := range p.Rows {
		rbad := func(format string, a ...any) error { return bad("row %d: "+format, append([]any{i + 1}, a...)...) }
		switch {
		case !patternSoundRe.MatchString(r.Sound):
			return rbad("sound: %q is not the name of a sound of the kit", r.Sound)
		case len(r.Cells) != p.Steps:
			return rbad("cells: %d cells for %d steps", len(r.Cells), p.Steps)
		case r.Volume != nil && (*r.Volume < 0 || *r.Volume > 2):
			return rbad("volume: %g is out of range (0 to 2)", *r.Volume)
		case r.Pan != nil && (*r.Pan < -1 || *r.Pan > 1):
			return rbad("pan: %g is out of range (-1 to 1)", *r.Pan)
		}
		for j, c := range r.Cells {
			switch {
			case c.Velocity != nil && (*c.Velocity < 0 || *c.Velocity > 1):
				return rbad("cell %d: velocity %g is out of range (0 to 1)", j+1, *c.Velocity)
			case c.Repeat != 0 && (c.Repeat < 1 || c.Repeat > PatternMaxRepeat):
				return rbad("cell %d: repeat %d is out of range (1 to %d)", j+1, c.Repeat, PatternMaxRepeat)
			}
		}
	}
	return nil
}

// validatePatterns checks the patterns of the songs.
func (c *Config) validatePatterns() []error {
	var errs []error
	for _, t := range c.Tracks {
		if len(t.Patterns) == 0 {
			continue
		}
		if t.PartOf != "" {
			errs = append(errs, fmt.Errorf("config: track %q: patterns are for a song: this track is a part of %q", t.ID, t.PartOf))
			continue
		}
		if len(t.Patterns) > MaxPatterns {
			errs = append(errs, fmt.Errorf("config: track %q: a song holds at most %d patterns", t.ID, MaxPatterns))
		}
		seen := map[string]bool{}
		for _, p := range t.Patterns {
			if err := p.Check(); err != nil {
				errs = append(errs, fmt.Errorf("config: track %q: %w", t.ID, err))
			}
			if seen[p.Name] {
				errs = append(errs, fmt.Errorf("config: track %q: pattern %q is repeated", t.ID, p.Name))
			}
			seen[p.Name] = true
		}
	}
	return errs
}

// PatternOf finds a pattern of a song.
func (c *Config) PatternOf(song, name string) (Pattern, bool) {
	for _, t := range c.Tracks {
		if t.ID == song {
			for _, p := range t.Patterns {
				if p.Name == name {
					return p, true
				}
			}
		}
	}
	return Pattern{}, false
}

// SetPattern writes a pattern into the song of a definition: a new one at the end, or the one of the same name replaced. The text is edited in place, so
// the rest of the definition stays as it was.
func SetPattern(def []byte, song string, p Pattern) ([]byte, error) {
	if err := p.Check(); err != nil {
		return nil, partsErr(PartsInvalid, "%v", err)
	}
	doc, _, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	node := trackNode(tracks, song)
	if node == nil {
		return nil, partsErr(PartsNotFound, "the project has no track %q", song)
	}
	if v := nodeGet(node, "part_of"); v != nil {
		return nil, partsErr(PartsInvalid, "%q is a part of %q, not a song: a pattern belongs to a song", song, v.Value)
	}
	n, err := encodePattern(p)
	if err != nil {
		return nil, err
	}
	list := nodeGet(node, "patterns")
	if list == nil || list.Kind != yaml.SequenceNode {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		nodeSet(node, "patterns", list)
	}
	replaced := false
	for i, item := range list.Content {
		if v := nodeGet(item, "name"); v != nil && v.Value == p.Name {
			list.Content[i], replaced = n, true
		}
	}
	if !replaced {
		if len(list.Content) >= MaxPatterns {
			return nil, partsErr(PartsConflict, "the song already has %d patterns, the most it holds", MaxPatterns)
		}
		list.Content = append(list.Content, n)
	}
	return encodeDoc(doc)
}

// RemovePattern takes a pattern out of the song of a definition.
func RemovePattern(def []byte, song, name string) ([]byte, error) {
	doc, _, tracks, err := docOf(def)
	if err != nil {
		return nil, err
	}
	node := trackNode(tracks, song)
	if node == nil {
		return nil, partsErr(PartsNotFound, "the project has no track %q", song)
	}
	list := nodeGet(node, "patterns")
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil, partsErr(PartsNotFound, "the song %q has no pattern %q", song, name)
	}
	for i, item := range list.Content {
		if v := nodeGet(item, "name"); v != nil && v.Value == name {
			list.Content = append(list.Content[:i], list.Content[i+1:]...)
			if len(list.Content) == 0 {
				nodeDel(node, "patterns")
			}
			return encodeDoc(doc)
		}
	}
	return nil, partsErr(PartsNotFound, "the song %q has no pattern %q", song, name)
}

// encodePattern makes the node of a pattern with each cell on one line (a pattern has up to 16 rows of 64 cells: one line each keeps the file readable).
func encodePattern(p Pattern) (*yaml.Node, error) {
	n, err := encodeNode(p)
	if err != nil {
		return nil, err
	}
	if rows := nodeGet(n, "rows"); rows != nil {
		for _, r := range rows.Content {
			if cells := nodeGet(r, "cells"); cells != nil {
				for _, c := range cells.Content {
					c.Style = yaml.FlowStyle
				}
			}
		}
	}
	return n, nil
}

func encodeDoc(doc *yaml.Node) ([]byte, error) {
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, partsErr(PartsInvalid, "the definition could not be written: %v", err)
	}
	return out, nil
}

// AddPatternClip puts the rendered file of a pattern in the parts mix of the song as a clip (the mix of the part is the one the other parts are in): the clip is
// left as it is when it is there. A song without a parts mix is a conflict: the parts come first.
func AddPatternClip(def []byte, song, name string) ([]byte, error) {
	cfg, err := LoadBytes(def)
	if err != nil {
		return nil, err
	}
	if _, ok := cfg.PatternOf(song, name); !ok {
		return nil, partsErr(PartsNotFound, "the song %q has no pattern %q", song, name)
	}
	doc, root, _, err := docOf(def)
	if err != nil {
		return nil, err
	}
	mix := partsMixNode(root, song)
	if mix == nil {
		return nil, partsErr(PartsConflict, "the song has no parts mix: split it into parts first, then the pattern joins them")
	}
	file := PatternFile(song, name)
	if !ValidSourceName(file) {
		return nil, partsErr(PartsInvalid, "the file %q of the rendered pattern is not a name the sources folder takes", file)
	}
	clips := nodeGet(mix, "clips")
	if clips == nil || clips.Kind != yaml.SequenceNode {
		clips = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		nodeSet(mix, "clips", clips)
	}
	for _, cl := range clips.Content {
		if v := nodeGet(cl, "file"); v != nil && v.Value == file {
			return def, nil
		}
	}
	n, err := encodeNode(Clip{File: file})
	if err != nil {
		return nil, err
	}
	clips.Content = append(clips.Content, n)
	return encodeDoc(doc)
}

// RemovePatternClip takes the clip of a rendered pattern out of the parts mix; it answers whether there was one.
func RemovePatternClip(def []byte, song, name string) ([]byte, bool, error) {
	doc, root, _, err := docOf(def)
	if err != nil {
		return nil, false, err
	}
	mix := partsMixNode(root, song)
	if mix == nil {
		return def, false, nil
	}
	clips := nodeGet(mix, "clips")
	if clips == nil || clips.Kind != yaml.SequenceNode {
		return def, false, nil
	}
	file := PatternFile(song, name)
	for i, cl := range clips.Content {
		if v := nodeGet(cl, "file"); v != nil && v.Value == file {
			clips.Content = append(clips.Content[:i], clips.Content[i+1:]...)
			out, err := encodeDoc(doc)
			return out, true, err
		}
	}
	return def, false, nil
}

// HasPatternClip says whether the parts mix of the song plays the rendered pattern.
func (c *Config) HasPatternClip(song, name string) bool {
	_, ok := c.PatternClip(song, name)
	return ok
}

// PatternClip is the clip of the parts mix that plays the rendered pattern (its gain, mute and solo are the mixer's for that part).
func (c *Config) PatternClip(song, name string) (Clip, bool) {
	file := PatternFile(song, name)
	for _, m := range c.Mixes {
		if m.ID != PartsMixID(song) {
			continue
		}
		for _, cl := range m.Clips {
			if cl.File == file {
				return cl, true
			}
		}
	}
	return Clip{}, false
}
