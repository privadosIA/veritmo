package director

// direction.go: what the director wrote for a chopped song, kept in the chop's folder (direction.json) and exported next to the pieces: a "prompts"
// field on each piece of pieces.json and a readable prompts.md. The prompts of a piece belong to its limits in samples, so a piece the user did not
// touch when changing the cuts keeps them, and a piece whose limits changed has none until they are written again.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/music/chop"
)

// Files of the folder of a chop that belong to the director.
const (
	DirectionFile = "direction.json"
	PromptsFile   = "prompts.md"
)

// Entry is the prompts of the piece between two samples of the song.
type Entry struct {
	FromSample int `json:"from_sample"`
	ToSample   int `json:"to_sample"`
	Prompts
}

// Direction is the treatment and the prompts of a chop.
type Direction struct {
	Version   int        `json:"version"`
	Treatment *Treatment `json:"treatment,omitempty"`
	Pieces    []Entry    `json:"pieces"`
}

// Load reads the direction of the chop in dir; a chop with none has an empty one.
func Load(dir string) (Direction, error) {
	raw, err := os.ReadFile(filepath.Join(dir, DirectionFile))
	if os.IsNotExist(err) {
		return Direction{Version: 1}, nil
	}
	if err != nil {
		return Direction{}, err
	}
	var d Direction
	if err := json.Unmarshal(raw, &d); err != nil {
		return Direction{}, fmt.Errorf("%s cannot be read: %w", DirectionFile, err)
	}
	d.Version = 1
	return d, nil
}

// Save writes the direction, whole or not at all.
func (d Direction) Save(dir string) error {
	d.Version = 1
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, DirectionFile+".tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, DirectionFile))
}

// For is the prompts written for the piece between the two samples, if any.
func (d Direction) For(from, to int) (Prompts, bool) {
	for _, e := range d.Pieces {
		if e.FromSample == from && e.ToSample == to {
			return e.Prompts, true
		}
	}
	return Prompts{}, false
}

// Set writes the prompts of the piece between the two samples, replacing the ones it had.
func (d *Direction) Set(from, to int, p Prompts) {
	for i, e := range d.Pieces {
		if e.FromSample == from && e.ToSample == to {
			d.Pieces[i].Prompts = p
			return
		}
	}
	d.Pieces = append(d.Pieces, Entry{FromSample: from, ToSample: to, Prompts: p})
}

// Briefs are the pieces of a chop as the director is told of them.
func Briefs(m chop.Manifest) []Brief {
	out := make([]Brief, len(m.Pieces))
	for i, p := range m.Pieces {
		b := Brief{N: p.N, Section: p.Section, Start: p.Start, Seconds: p.Seconds}
		for _, l := range p.Lines {
			b.Lines = append(b.Lines, l.Text)
		}
		out[i] = b
	}
	return out
}

// Around are the prompts of the pieces before and after piece n of the chop (nil where there are none).
func (d Direction) Around(m chop.Manifest, n int) (before, after *Prompts) {
	for i, p := range m.Pieces {
		if p.N != n {
			continue
		}
		if i > 0 {
			if q, ok := d.For(m.Pieces[i-1].FromSample, m.Pieces[i-1].ToSample); ok {
				before = &q
			}
		}
		if i+1 < len(m.Pieces) {
			if q, ok := d.For(m.Pieces[i+1].FromSample, m.Pieces[i+1].ToSample); ok {
				after = &q
			}
		}
	}
	return before, after
}

// Complete says how many pieces of the chop have prompts.
func (d Direction) Complete(m chop.Manifest) (have, of int) {
	for _, p := range m.Pieces {
		if _, ok := d.For(p.FromSample, p.ToSample); ok {
			have++
		}
	}
	return have, len(m.Pieces)
}

// Export makes direction.json's prompts part of pieces.json (a "prompts" field on each piece and a "treatment" field) and writes prompts.md. The
// rest of pieces.json is kept as it is.
func Export(dir string, m chop.Manifest, d Direction) error {
	path := filepath.Join(dir, "pieces.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("pieces.json cannot be read: %w", err)
	}
	if d.Treatment != nil {
		doc["treatment"] = d.Treatment
	} else {
		delete(doc, "treatment")
	}
	if list, ok := doc["pieces"].([]any); ok {
		for i, it := range list {
			obj, isObj := it.(map[string]any)
			if !isObj || i >= len(m.Pieces) {
				continue
			}
			if p, found := d.For(m.Pieces[i].FromSample, m.Pieces[i].ToSample); found {
				obj["prompts"] = p
			} else {
				delete(obj, "prompts")
			}
		}
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, PromptsFile), []byte(Markdown(m, d)), 0o644)
}

// Markdown is prompts.md: the treatment and, by file, what was written for each piece, ready to copy into an image or video tool.
func Markdown(m chop.Manifest, d Direction) string {
	var b strings.Builder
	b.WriteString("# Prompts of the pieces\n\n")
	if t := d.Treatment; t != nil {
		state := "not approved yet"
		if t.Approved {
			state = "approved"
		}
		fmt.Fprintf(&b, "## Treatment (%s, written by %s%s)\n\n%s\n\n- Palette: %s\n- Lens: %s\n- Era: %s\n- Texture: %s\n- Arc: %s\n", state, t.By, whoText(t.Provider, t.Model), t.Logline, t.Look.Palette, t.Look.Lens, t.Look.Era, t.Look.Grain, t.Arc)
		for _, set := range t.Sets {
			fmt.Fprintf(&b, "- Set: %s\n", set)
		}
		for _, c := range t.Cast {
			singer := ""
			if c.Singer {
				singer = " (the singer)"
			}
			fmt.Fprintf(&b, "- Cast: **%s**%s: %s\n", c.Name, singer, c.Description)
		}
		if t.Note != "" {
			fmt.Fprintf(&b, "\n> %s\n", t.Note)
		}
		b.WriteString("\n")
	}
	for _, p := range m.Pieces {
		fmt.Fprintf(&b, "## %s", p.File)
		if p.Section != "" {
			fmt.Fprintf(&b, " — %s", p.Section)
		}
		fmt.Fprintf(&b, " (%.2f–%.2f s)\n\n", p.Start, p.End)
		for _, l := range p.Lines {
			fmt.Fprintf(&b, "> %s\n", l.Text)
		}
		if len(p.Lines) > 0 {
			b.WriteString("\n")
		}
		q, ok := d.For(p.FromSample, p.ToSample)
		if !ok {
			b.WriteString("_No prompts written for this piece yet._\n\n")
			continue
		}
		singer := "no"
		if q.SingerOnCamera {
			singer = "yes"
		}
		fmt.Fprintf(&b, "**Image prompt:** %s\n\n**Video prompt:** %s\n\n**Camera:** %s · **Shot:** %s · **Set:** %s · **Energy:** %s · **Cast:** %s · **Singer on camera:** %s · **Written by:** %s%s\n",
			q.ImagePrompt, q.VideoPrompt, q.Camera, dash(q.ShotSize), dash(q.Set), dash(q.Energy), dash(strings.Join(q.Cast, ", ")), singer, q.By, whoText(q.Provider, q.Model))
		for _, r := range q.Review {
			fmt.Fprintf(&b, "\n> **review:** %s\n", r)
		}
		if q.ContinuityNote != "" {
			fmt.Fprintf(&b, "\n**Continuity:** %s\n", q.ContinuityNote)
		}
		if q.Note != "" {
			fmt.Fprintf(&b, "\n> %s\n", q.Note)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// whoText is ", by provider/model" for a piece or treatment a model wrote.
func whoText(provider, model string) string {
	switch {
	case provider != "" && model != "":
		return " with " + provider + " / " + model
	case model != "":
		return " with " + model
	}
	return ""
}

func dash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "–"
	}
	return s
}

// NeedReview counts the pieces of the chop with faults the model did not put right (or written by the fallback because it could not).
func (d Direction) NeedReview(m chop.Manifest) (review, fallback int) {
	for _, p := range m.Pieces {
		q, ok := d.For(p.FromSample, p.ToSample)
		switch {
		case !ok:
		case q.By == ByFallback:
			fallback++
		case len(q.Review) > 0:
			review++
		}
	}
	return review, fallback
}

// ReviewPieces are the numbers of the pieces of the chop that need another look: the ones with faults the model did not put right and the ones the
// fallback wrote because the model could not. A piece the person wrote or edited is theirs and is never in the list.
func (d Direction) ReviewPieces(m chop.Manifest) []int {
	var out []int
	for _, p := range m.Pieces {
		if q, ok := d.For(p.FromSample, p.ToSample); ok && q.By != ByUser && (q.By == ByFallback || len(q.Review) > 0) {
			out = append(out, p.N)
		}
	}
	return out
}

// linesOf is the text of the lines of a piece as one comparable string.
func linesOf(p chop.Piece) string {
	parts := make([]string, len(p.Lines))
	for i, l := range p.Lines {
		parts[i] = strings.Join(strings.Fields(strings.ToLower(l.Text)), " ")
	}
	return strings.Join(parts, "\n")
}

// Inherit gives a piece of the new chop that has no prompts those of the piece of the old chop it is the same piece as: the one with the same lines that
// it overlaps for more than half of each (a cut that moved a little, such as the end of the song after its silent tail was left out, does not make a new
// piece). A piece of the old chop passes its prompts to one piece only (the one it overlaps most), and prompts the fallback wrote are not passed on: a
// model is asked again for them. It answers the numbers of the pieces of the new chop that inherited. The prompts of the old limits stay in the
// direction: if the cut goes back they are the piece's again.
func (d *Direction) Inherit(old, now chop.Manifest) []int {
	taken := map[int]bool{} // the pieces of the old chop already passed on
	var got []int
	for _, p := range now.Pieces {
		if _, has := d.For(p.FromSample, p.ToSample); has {
			continue
		}
		best, bestOverlap := -1, 0
		for i, o := range old.Pieces {
			if taken[i] || linesOf(o) != linesOf(p) {
				continue
			}
			if e, ok := d.For(o.FromSample, o.ToSample); !ok || e.By == ByFallback {
				continue
			}
			lo, hi := max(o.FromSample, p.FromSample), min(o.ToSample, p.ToSample)
			overlap := hi - lo
			if overlap*2 <= p.ToSample-p.FromSample || overlap*2 <= o.ToSample-o.FromSample {
				continue
			}
			if overlap > bestOverlap {
				best, bestOverlap = i, overlap
			}
		}
		if best < 0 {
			continue
		}
		taken[best] = true
		e, _ := d.For(old.Pieces[best].FromSample, old.Pieces[best].ToSample)
		d.Set(p.FromSample, p.ToSample, e)
		got = append(got, p.N)
	}
	return got
}
