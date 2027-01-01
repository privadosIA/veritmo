package looks

// The movements the person made (add-written-gestures D5): a scene names one as "mine:<id>" and the plan keeps its own copy of the take, so that
// deleting or renaming the movement never changes a film.

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"veritmo/internal/music/musicmotion/looks/skeleton"
	"veritmo/internal/video/motion"
)

// MinePrefix starts what a figure does when it is a movement of the person.
const MinePrefix = "mine:"

// IsMine says whether what a figure does is a movement of the person.
func IsMine(does string) bool { return strings.HasPrefix(does, MinePrefix) }

// Move is the copy a plan keeps of a movement of the person: its title, for whoever reads the plan, and the take the pages carry.
type Move struct {
	Title string  `json:"title"`
	Yaw   float64 `json:"yaw"`
	Swing *int    `json:"swing,omitempty"`
	Data  string  `json:"data"`
}

// drawable says whether the take of a move can be drawn.
func (m Move) drawable() bool {
	poses, err := skeleton.Decode(m.Data)
	return err == nil && (m.Swing == nil || *m.Swing >= 0 && *m.Swing < len(poses))
}

// CarryMoves gives a plan the takes of the movements of the person that its scenes do, and no others: the copy a plan before it had, else the one
// find gives (nil for none). A movement found nowhere is left out, and Check says so.
func (p *Plan) CarryMoves(find func(does string) (Move, bool), before ...Plan) {
	moves := map[string]Move{}
	for _, s := range p.Scenes {
		if !IsMine(s.Does) {
			continue
		}
		got, ok := Move{}, false
		for _, b := range before {
			if got, ok = b.Moves[s.Does]; ok {
				break
			}
		}
		if !ok && find != nil {
			got, ok = find(s.Does)
		}
		if ok {
			moves[s.Does] = got
		}
	}
	if len(moves) == 0 {
		moves = nil
	}
	p.Moves = moves
}

// drawnMove is a take as the page draws it: put in the room a set has, and whether it crosses it.
type drawnMove struct {
	Move
	Cross bool `json:"cross,omitempty"`
}

// roomed puts a move in the room a set has. The plan keeps the take as it was made.
func (m Move) roomed() drawnMove {
	m.Title = "" // the page draws it, it does not read it
	out := drawnMove{Move: m}
	if poses, err := skeleton.Decode(m.Data); err == nil {
		poses, out.Cross = skeleton.Room(poses, skeleton.FPS)
		out.Data = skeleton.Encode(poses)
	}
	return out
}

// takesFor is what takesOf is, with the movements of the person that the code names.
func takesFor(code string, moves map[string]Move) map[string]json.RawMessage {
	out := takesOf(code)
	for does, m := range moves {
		if strings.Contains(code, "'"+does+"'") || strings.Contains(code, `"`+does+`"`) {
			raw, err := json.Marshal(m.roomed())
			if err == nil {
				out[does] = raw
			}
		}
	}
	return out
}

// MovePage is the page of a movement of the person alone in a look, for so many seconds, with no words and drawn small and quick: what an attempt and
// a kept movement are shown with.
func MovePage(look string, m Move, seconds float64) (motion.Page, error) {
	const does = MinePrefix + "attempt"
	return alonePage(look, "table", does, map[string]Move{does: m}, seconds)
}

// gesturePlaces are the sets the movements of the house that need something of a set are shown in: the others are shown on the table.
var gesturePlaces = map[string]string{"window": "room", "lean": "street"}

// gestureLasts is how long the picture of a movement of the house lasts, in seconds: what its take does.
const gestureLasts = 5

// GesturePage is the page of a movement of the house alone in a look, and how many seconds it lasts; false when there is no movement of that name.
func GesturePage(look, gesture string) (motion.Page, float64, bool, error) {
	if !slices.ContainsFunc(tables.Gestures, func(g gestureTable) bool { return g.Name == gesture }) {
		return motion.Page{}, 0, false, nil
	}
	set := cmp.Or(gesturePlaces[gesture], "table")
	page, err := alonePage(look, set, gesture, nil, gestureLasts)
	return page, gestureLasts, true, err
}

// alonePage is the page of a scene with the figure alone, doing one thing; who hugs has whom.
func alonePage(look, set, does string, moves map[string]Move, seconds float64) (motion.Page, error) {
	plan := Plan{Look: look, Moves: moves, Scenes: []PlanScene{{Set: set, Light: "day", FilmScene: FilmScene{Start: 0, End: seconds}}}}
	song := SongOf(plan, seconds, 100, nil)
	song.NoLetter, song.Draft = true, true
	figure := "look.shape({name:'figure', does:'" + does + "'});"
	if does == "hug" {
		figure += figure
	}
	return ScenePage(look, song, []string{"look.shot({name:'orbit'});" + figure}, 0, nil)
}
