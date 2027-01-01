package musicmotion

// film.go: a piece made in a look (spec film-looks). Its script has one piece for each scene of the film of the song and no parts: what a scene
// shows is in the plan of the film (film_plan), and its code is written from that when it is drawn. The design of the piece is not used:
// a look brings its own.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
)

// FilmPieceID is the id of the script piece of scene i (from 0) of a film.
func FilmPieceID(i int) string { return fmt.Sprintf("s%02d", i+1) }

// PlanFingerprint is what says a scene of a plan changed: who thought it does not count.
func PlanFingerprint(s looks.PlanScene) string {
	s.By = ""
	raw, _ := json.Marshal(s)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// LookScript is the script of a film: a piece for each scene, cut as the plan cuts the song, with the numbers of the lines sung in it.
func LookScript(look string, plan looks.Plan, m songmap.Map) Script {
	s := Script{Version: ScriptVersion, Look: look}
	for i, sc := range plan.Scenes {
		p := Piece{ID: FilmPieceID(i), Start: sc.Start, End: sc.End, Section: sc.Section, Set: sc.Set}
		// the lines of what is sung in the scene: a written line nobody sings is in the map and not in the film
		sung := map[float64]bool{}
		for _, l := range sc.Lines {
			for _, w := range l.Words {
				sung[w.Start] = true
			}
		}
		seen := map[int]bool{}
		for _, w := range m.Words {
			if sung[w.Start] && !seen[w.Line] {
				seen[w.Line] = true
				n := w.Line
				p.Lines = append(p.Lines, ScriptLine{Line: &n})
			}
		}
		s.Pieces = append(s.Pieces, p)
	}
	if n := len(s.Pieces); n > 0 {
		s.Pieces[n-1].End = m.Duration
	}
	return s
}

// validateLook checks the script of a film: pieces one after another over the whole song with nothing a look cannot carry.
func (s Script) validateLook(m songmap.Map) error {
	if _, ok := looks.Kits[s.Look]; !ok {
		return fmt.Errorf("there is no look %q", s.Look)
	}
	if len(s.Layers) > 0 || len(s.Video) > 0 {
		return fmt.Errorf("a piece in a look has no layers and no video track: a look draws the whole frame")
	}
	if len(s.Pieces) == 0 {
		return fmt.Errorf("the script has no pieces")
	}
	ids := map[string]bool{}
	for i, p := range s.Pieces {
		n := name(p, i)
		if !reID.MatchString(p.ID) || ids[p.ID] {
			return fmt.Errorf("%s: the id is not valid or repeated", n)
		}
		ids[p.ID] = true
		if p.Part != "" || p.Blender != nil || p.Background != nil || len(p.With) > 0 || p.Stage != nil || len(p.Animate) > 0 || p.Design != nil {
			return fmt.Errorf("%s: a piece of a film has no part, 3D scene, background nor anything of a part: its look draws it", n)
		}
		prev := 0.0
		if i > 0 {
			prev = s.Pieces[i-1].End
		}
		if p.End <= p.Start || math.Abs(p.Start-prev) > coverTolerance {
			return fmt.Errorf("%s: the pieces of a film follow one another from 0 s (%.2f s to %.2f s after %.2f s)", n, p.Start, p.End, prev)
		}
	}
	if last := s.Pieces[len(s.Pieces)-1].End; math.Abs(last-m.Duration) > 0.05 {
		return fmt.Errorf("the film ends at %.2f s and the song at %.2f s", last, m.Duration)
	}
	return nil
}

// LoadFilmPlan reads the plan of the film of a piece.
func LoadFilmPlan(p Place) (looks.Plan, bool) {
	var plan looks.Plan
	raw, ok := p.ReadDoc(DocFilmPlan)
	return plan, ok && json.Unmarshal(raw, &plan) == nil
}

// SaveFilmPlan keeps the plan of the film of a piece.
func SaveFilmPlan(p Place, plan looks.Plan) error {
	raw, err := json.MarshalIndent(plan, "", " ")
	if err != nil {
		return err
	}
	return p.WriteDoc(DocFilmPlan, raw)
}

// KeepScenes carries a film over to a new cut of its song (the words changed): a scene that sings the same words as one before keeps what the
// plan said of it, at its new time; the others are as the new plan has them. It gives the plan and how many were kept.
func KeepScenes(old, next looks.Plan) (looks.Plan, int) {
	text := func(s looks.PlanScene) string { return strings.Join(strings.Fields(strings.ToLower(s.Text())), " ") }
	places := map[string]looks.Place{}
	for _, p := range old.Places {
		places[p.Part] = p
	}
	for i, p := range next.Places {
		if was, ok := places[p.Part]; ok {
			next.Places[i] = was
		}
	}
	kept, used := 0, map[int]bool{}
	for i := range next.Scenes {
		s := &next.Scenes[i]
		for j, o := range old.Scenes {
			// a scene where nobody sings has no words to be known by: it is the one at the same place among them
			if used[j] || text(o) != text(*s) || (text(o) == "" && j != i) {
				continue
			}
			used[j] = true
			film := s.FilmScene
			*s = o
			s.FilmScene = film
			kept++
			break
		}
	}
	next.Story, next.Place, next.Thread = old.Story, old.Place, old.Thread
	next.KeepLetter(old)
	return next, kept
}
