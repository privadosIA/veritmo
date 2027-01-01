package looks

import (
	"fmt"
	"slices"
	"testing"
)

// realHeights is how tall each thing is, in metres, beside a figure of 1.72: the least and the most it may be drawn. What can be held or stands on a table is
// drawn a little large, or it would not be seen. A new piece of the table has to be given its size here.
var realHeights = map[string][2]float64{
	// the street and the open air
	"bus": {2.7, 3.5}, "car": {1.2, 1.7}, "bicycle": {0.9, 1.2}, "train": {2, 4}, "plane": {0.9, 3}, "boat": {2.4, 3.6}, "rowboat": {0.7, 1.1},
	"building": {4, 6}, "house": {2.8, 4.5}, "tree": {2.8, 4}, "mountain": {4, 6}, "streetlamp": {2.7, 3.5}, "lighthouse": {3.8, 6}, "bridge": {1.4, 3},
	"island": {1.4, 2.5}, "fence": {0.8, 1.1}, "ladder": {2, 2.6},
	// furniture
	"door": {2, 2.5}, "window": {1.3, 1.8}, "bed": {0.75, 1.1}, "table": {0.65, 0.95}, "desk": {0.65, 0.95}, "chair": {0.75, 1.05}, "sofa": {0.7, 1},
	"piano": {1.2, 1.7}, "drum": {0.6, 0.9}, "lantern": {1.6, 2.3}, "mirror": {1.5, 1.95}, "coat": {1.5, 1.95}, "clock": {0.9, 1.3}, "globe": {0.6, 1},
	"frame": {0.5, 0.95}, "microphone": {1.3, 1.65}, "guitar": {0.8, 1.2}, "umbrella": {1, 2.2}, "suitcase": {0.45, 0.7}, "fire": {0.6, 1}, "anchor": {0.5, 1.1},
	// what stands for something: the sky and the signs
	"balloon": {1.4, 2}, "sun": {0.8, 2.1}, "moon": {0.8, 2.1}, "star": {0.8, 2.1}, "cloud": {0.8, 2.1}, "rain": {0.8, 2.1}, "wave": {0.8, 1.3},
	"heart": {0.7, 1}, "note": {0.6, 0.9}, "record": {0.5, 0.75},
	// small things
	"banknote": {0.15, 0.7}, "bird": {0.2, 0.7}, "book": {0.2, 0.7}, "bottle": {0.2, 0.7}, "butterfly": {0.2, 0.7}, "camera": {0.2, 0.7},
	"candle": {0.2, 0.7}, "cat": {0.2, 0.7}, "coins": {0.15, 0.7}, "crown": {0.2, 0.7}, "cup": {0.2, 0.7}, "dog": {0.2, 0.75}, "fish": {0.2, 0.7},
	"flower": {0.2, 0.75}, "glass": {0.2, 0.7}, "headphones": {0.2, 0.7}, "hourglass": {0.2, 0.7}, "key": {0.15, 0.7}, "leaf": {0.2, 0.7},
	"letter": {0.2, 0.7}, "lock": {0.2, 0.7}, "page": {0.2, 0.7}, "phone": {0.15, 0.7}, "radio": {0.2, 0.7}, "ring": {0.15, 0.7}, "rose": {0.2, 0.75},
	"shoes": {0.1, 0.5},
}

// toys are what the toy table has as toys, not at its size (sets.js).
var toys = []string{"bicycle", "boat", "bridge", "building", "bus", "car", "cloud", "house", "island", "lighthouse", "moon", "mountain", "plane", "rain",
	"rowboat", "star", "streetlamp", "sun", "train", "tree", "wave"}

func TestEveryPieceHasItsSizeBesideTheFigure(t *testing.T) {
	for _, f := range formats {
		for look := range Kits {
			d, _ := DetailOf(look)
			for _, set := range Sets {
				// the figure alone in the first scene, to measure against; then each piece by itself (beside the figure some would be taken up in its hands)
				scenes := []PlanScene{{Set: set, Light: "day"}}
				codes := []string{"look.shot({name:'orbit'});look.shape({name:'figure',does:'wait'});"}
				var names []string
				for _, p := range d.Pieces {
					if p.Name == Figure || !slices.Contains(p.Sets, set) {
						continue
					}
					names = append(names, p.Name)
					scenes = append(scenes, PlanScene{Set: set, Light: "day"})
					codes = append(codes, fmt.Sprintf("look.shot({name:'orbit'});look.shape({name:'%s'});", p.Name))
				}
				song, _ := staged(t, look, scenes, codes, f.tall)
				pg, err := Page(look, song, codes)
				if err != nil {
					t.Fatal(err)
				}
				s := session(t, pg)
				frame(t, s, 1)
				figure := read[map[string]float64](t, s, "window.__heights(0)")[Figure]
				if figure == 0 {
					t.Fatal(look, set, "the figure was not measured")
				}
				for i, name := range names {
					got := read[map[string]float64](t, s, fmt.Sprintf("window.__heights(%d)", i+1))
					if got[name] == 0 {
						t.Errorf("%s %s, %s: %s was not measured: %v", f.name, look, set, name, got)
						continue
					}
					metres, real := got[name]/figure*1.72, realHeights[name]
					if set == "table" && slices.Contains(toys, name) {
						real = [2]float64{0.3, 1.1}
					}
					// in a vertical picture what has its light at the top stands lower, for the light to be in it (sets.js)
					if f.tall && set != "table" && (name == "streetlamp" || name == "lighthouse") {
						real = [2]float64{2.2, 2.5}
					}
					if metres < real[0]-0.01 || metres > real[1]+0.01 { // a centimetre for how the heights are measured
						t.Errorf("%s %s, %s: %s stands %.2f m beside the figure, wanted %.2f to %.2f", f.name, look, set, name, metres, real[0], real[1])
					}
				}
				s.Close()
			}
		}
	}
}

// While a piece acts the set does nothing on its own: no window fills and empties with the bars.
func TestTheSetIsStillWhileAPieceActs(t *testing.T) {
	for _, light := range []string{"day", "night"} {
		scenes := []PlanScene{{Set: "room", Light: light}, {Set: "street", Light: light}}
		code := "look.shot({name:'orbit'});look.shape({name:'figure',does:'wait'});look.shape({name:'clock',act:'runs-back'});"
		codes := []string{code, code}
		song, _ := staged(t, Diagram, scenes, codes)
		song.Downbeats = []float64{0, 1, 2, 3, 4, 5, 6, 7} // bars of a second, for what comes and goes with them
		pg, err := Page(Diagram, song, codes)
		if err != nil {
			t.Fatal(err)
		}
		s := session(t, pg)
		// every light of the pictures: what is filled with the accent of the light
		const lit = `JSON.stringify(Array.prototype.map.call(document.querySelectorAll('svg path[stroke="none"]'), function (p) { return p.getAttribute('fill') === '#fbf7ef' ? '' : p.getAttribute('opacity'); }).join(','))`
		for i := range scenes {
			var first, now string
			for k, at := range []float64{1.6, 2.2, 2.7, 3.3, 3.8} {
				frame(t, s, float64(i*4)+at)
				if err := s.EvalJSON(t.Context(), lit, &now); err != nil {
					t.Fatal(err)
				}
				if k == 0 {
					first = now
				} else if now != first {
					t.Errorf("%s, scene %d at %.1f s: a light of the set changed on its own:\n%s\n%s", light, i+1, at, first, now)
					break
				}
			}
		}
		s.Close()
	}
}
