package clipproject

// track.go: the clips of a videoclip project as the video track of a music-motion piece (spec music-videoclip, "The clips can fill a music-motion piece").
// The shots are the clips the project makes for its generated pieces; each becomes one item of the track, with its start and end in seconds of the song, so
// the typography of the piece is drawn over them.

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/project/config"
)

// pieceTolerance is how far the clips of a piece may be from its length: a clip is a whole number of frames of the engine.
const pieceTolerance = 0.25

// sceneIDPattern is the id sceneID gives a scene: p001, or p001a, p001b... for a piece made of several clips.
var sceneIDPattern = regexp.MustCompile(`^p(\d{3,})([a-z]?)$`)

// Shot is a clip the project makes for a generated piece: its scene, the piece it belongs to and where it falls in the song.
type Shot struct {
	Scene string `json:"scene"`
	// Piece is the number of the chop's piece.
	Piece int     `json:"piece"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Singer is true when the singer is on camera in the shot (the director put them in the piece) and a line is sung while it lasts. It is only a mark:
	// nothing is made differently for it; a later step can lip-sync the mouth of the clip with the vocals of [Start, End].
	Singer bool `json:"singer,omitempty"`
}

// ShotsFile is the file of the project's sources that records its shots: where each clip falls in the song and which ones have the singer on camera.
const ShotsFile = "shots.json"

// sungIn says whether a line of the piece is sung, as written, at some moment of [start, end): a line that was not heard (missing, squeezed) or is doubtful
// has times that are guesses and does not count.
func sungIn(p chop.Piece, start, end float64) bool {
	for _, l := range p.Lines {
		if (l.Heard == "" || l.Heard == "yes") && l.Start < end && l.End > start {
			return true
		}
	}
	return false
}

// Shots lists the clips of the generated pieces of a project made by Build, in the order of the song, each at its place in the song: the piece starts
// where the chop's piece starts and its clips follow one another over the piece's length (the last one ends where the piece ends, so two shots never
// overlap). A scene that is not an animated clip (a picture, a clip of the user's, a page of typography) is not a shot.
func Shots(cfg config.Config, m chop.Manifest) ([]Shot, error) {
	byN := map[int]chop.Piece{}
	for _, p := range m.Pieces {
		byN[p.N] = p
	}
	var out []Shot
	at := map[int]float64{}    // where the next clip of each piece starts
	total := map[int]float64{} // how long the clips of each piece are together
	for _, sc := range cfg.Scenes {
		match := sceneIDPattern.FindStringSubmatch(sc.ID)
		if match == nil || !sc.Animate {
			continue
		}
		n, _ := strconv.Atoi(match[1])
		p, ok := byN[n]
		if !ok {
			return nil, fmt.Errorf("scene %s is of piece %d and the chop has no such piece", sc.ID, n)
		}
		if sc.SilenceSeconds == nil || *sc.SilenceSeconds <= 0 {
			return nil, fmt.Errorf("scene %s has no length", sc.ID)
		}
		start, started := at[n]
		if !started {
			start = p.Start
		}
		total[n] += *sc.SilenceSeconds
		end := start + *sc.SilenceSeconds
		if end > p.End || lastOfPiece(cfg.Scenes, n, sc.ID) {
			end = p.End // the piece's own boundary: the clips together are the piece, to within a rounding
		}
		end = math.Round(end*1e6) / 1e6
		at[n] = end
		out = append(out, Shot{Scene: sc.ID, Piece: n, Start: start, End: end})
	}
	// a project that was made from another cut of the song does not fit this one: its clips together are not the pieces' lengths
	for n, sum := range total {
		if p := byN[n]; math.Abs(sum-(p.End-p.Start)) > pieceTolerance {
			return nil, fmt.Errorf("the clips of piece %d last %.2f s together and the piece lasts %.2f s: the project was not made from this cut of the song", n, sum, p.End-p.Start)
		}
	}
	return out, nil
}

// lastOfPiece says whether the scene is the last animated one of the piece n.
func lastOfPiece(scenes []config.Scene, n int, id string) bool {
	last := ""
	for _, sc := range scenes {
		if m := sceneIDPattern.FindStringSubmatch(sc.ID); m != nil && sc.Animate {
			if k, _ := strconv.Atoi(m[1]); k == n {
				last = sc.ID
			}
		}
	}
	return last == id
}

// TrackItems are the items of the video track for the shots: one for each, with the file name clip(scene) names. The id of an item is the id of its scene.
func TrackItems(shots []Shot, clip func(scene string) string) []musicmotion.VideoItem {
	items := make([]musicmotion.VideoItem, 0, len(shots))
	for _, s := range shots {
		items = append(items, musicmotion.VideoItem{ID: s.Scene, Clip: clip(s.Scene), Start: s.Start, End: s.End})
	}
	return items
}
