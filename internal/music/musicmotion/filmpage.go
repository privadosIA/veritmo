package musicmotion

// filmpage.go: the pages of a film in a look, one for each scene (see looks.ScenePage): what the render, the frame and the preview draw.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
)

// Film is what the pages of a film are made from: its song, the code of every scene and how each one ends.
type Film struct {
	Look    string
	Plan    looks.Plan
	Song    looks.Song
	Codes   []string
	History []looks.Shown
}

// FilmCodes is the code of each scene of a plan, as the fixed rule writes it.
func FilmCodes(look string, plan looks.Plan) []string {
	out := make([]string, len(plan.Scenes))
	for i, s := range plan.Scenes {
		out[i] = looks.RuleCode(look, s)
	}
	return out
}

var histories struct {
	sync.Mutex
	kept map[string][]looks.Shown
}

// FilmOf makes the film of a piece, vertical (9:16) or wide. How its scenes end is worked out in a browser, and kept for the next time the same film is asked for.
func FilmOf(ctx context.Context, browser, look string, m songmap.Map, plan looks.Plan, vertical bool) (*Film, error) {
	f := &Film{Look: look, Plan: plan, Song: looks.SongOf(plan, m.Duration, m.BPM, m.Beats), Codes: FilmCodes(look, plan)}
	f.Song.Vertical = vertical
	f.Song.Downbeats = looks.Downbeats(m.Beats, m.BeatBase) // the bars fall where they fall in the whole song
	raw, err := json.Marshal(struct {
		Look  string
		Song  looks.Song
		Codes []string
		Moves map[string]looks.Move `json:",omitempty"`
	}{look, f.Song, f.Codes, plan.Moves})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	key := hex.EncodeToString(sum[:])
	histories.Lock()
	got, ok := histories.kept[key]
	histories.Unlock()
	if !ok {
		if got, err = looks.History(ctx, browser, look, f.Song, f.Codes); err != nil {
			return nil, fmt.Errorf("the film cannot be read: %w", err)
		}
		histories.Lock()
		if histories.kept == nil || len(histories.kept) > 64 {
			histories.kept = map[string][]looks.Shown{}
		}
		histories.kept[key] = got
		histories.Unlock()
	}
	f.History = got
	return f, nil
}

// filmPages are BuildPages for a film.
func filmPages(spec ProjectSpec, want map[string]bool) ([]PieceMotion, error) {
	f := spec.Film
	if f == nil {
		return nil, fmt.Errorf("the film of the piece is missing")
	}
	if len(f.Plan.Scenes) != len(spec.Script.Pieces) {
		return nil, fmt.Errorf("the film plan has %d scenes and the script %d: plan the film again", len(f.Plan.Scenes), len(spec.Script.Pieces))
	}
	var out []PieceMotion
	for i, p := range spec.Script.Pieces {
		if len(want) > 0 && !want[p.ID] {
			continue
		}
		page, err := looks.ScenePage(f.Look, f.Song, f.Codes, i, f.History)
		if err != nil {
			return nil, fmt.Errorf("piece %q: %w", p.ID, err)
		}
		cut := songmap.Slice(spec.Map, p.Start, p.End)
		cut.WordsSource, cut.Attacks = "", 0
		song, _ := json.Marshal(cut)
		out = append(out, PieceMotion{ID: p.ID, Part: "look-" + f.Look, Section: p.Section, Start: p.Start, End: p.End, Seconds: round3(p.End - p.Start), HTML: page.HTML, Song: song})
	}
	return out, nil
}
