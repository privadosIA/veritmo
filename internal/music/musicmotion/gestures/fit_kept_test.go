package gestures

// The fitting on the motions kept on a machine, when asked for: they are not in the repository.
//
//	VERITMO_KIMODO_TAKES  a folder with demo-output and movs.log: the motions the takes of the house were made from
//	VERITMO_GESTURE_TRIAL the datos folder of a run of trials/gestures: its attempts and what was understood of each sentence

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/looks/skeleton"
)

func TestTheKeptTakesOfTheHouse(t *testing.T) {
	dir := os.Getenv("VERITMO_KIMODO_TAKES")
	if dir == "" {
		t.Skip("set VERITMO_KIMODO_TAKES")
	}
	ids := map[string]string{} // "name seed" -> folder
	f, err := os.Open(filepath.Join(dir, "movs.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for lines := bufio.NewScanner(f); lines.Scan(); {
		if p := strings.Fields(lines.Text()); len(p) >= 4 && p[3] == "ready" {
			ids[p[0]+" "+p[1]] = p[2]
		}
	}
	raw, err := os.ReadFile(filepath.Join("..", "looks", "figure.json"))
	if err != nil {
		t.Fatal(err)
	}
	var there map[string]Take
	if err := json.Unmarshal(raw, &there); err != nil {
		t.Fatal(err)
	}
	// how each was chosen by hand, as trials/maniqui/chosen.go says it
	chosen, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "trials", "maniqui", "chosen.go"))
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`\{name: "([a-z0-9-]+)",(?: from: "([a-z-]+)",)? seed: (\d), yaw: (\d+)([^}]*)\}`)
	compared, worst := 0, 0.0
	for _, c := range line.FindAllStringSubmatch(string(chosen), -1) {
		name, from := c[1], c[2]
		if from == "" {
			from = name
		}
		id := ids[from+" "+c[3]]
		if id == "" || there[name].Data == "" {
			t.Logf("%-16s no motion kept", name)
			continue
		}
		yaw, _ := strconv.ParseFloat(c[4], 64)
		motion := read(t, filepath.Join(dir, "demo-output", id, "root_positions.f32"), filepath.Join(dir, "demo-output", id, "local_rotations_xyzw.f32"))
		m := motion.poses()
		switch {
		case strings.Contains(c[5], "travels"):
			way := m[len(m)-1].P[skeleton.Hips].Sub(m[0].P[skeleton.Hips])
			turn(m, yaw-math.Atan2(way[0], way[2])*180/math.Pi)
		case strings.Contains(c[5], "atEnd"):
			turn(m, yaw-heading(m[len(m)-1]))
		default:
			turn(m, yaw-heading(m[len(m)/3]))
		}
		skeleton.Ground(m, MotionFPS)
		lift(m)
		var seated []skeleton.Pose
		if strings.Contains(c[5], "chair") {
			for _, p := range m {
				if p.P[skeleton.Hips][1] < .72 {
					seated = append(seated, p)
				}
			}
		}
		if len(seated) > 0 {
			var at skeleton.Vec
			for _, p := range seated {
				at = at.Add(p.P[skeleton.Hips])
			}
			at = over(at.Mul(1 / float64(len(seated))))
			for f := range m {
				m[f].Place(m[f].P[0].Sub(at))
			}
		} else if strings.Contains(c[5], "travels") {
			spot(m, len(m)-30, len(m))
		} else {
			spot(m, 0, len(m))
		}
		got, err := skeleton.Decode(skeleton.Encode(halved(m)))
		if err != nil {
			t.Fatal(name, err)
		}
		want, err := skeleton.Decode(there[name].Data)
		if err != nil {
			t.Fatal(name, err)
		}
		most := math.Inf(1)
		if len(got) == len(want) {
			most = 0
			for f := range got {
				for j := range skeleton.Joints {
					most = math.Max(most, got[f].P[j].Sub(want[f].P[j]).Len())
				}
			}
		}
		compared++
		worst = math.Max(worst, most)
		t.Logf("%-16s %4.0f mm", name, most*1000)
		if most > .01 {
			t.Errorf("%s: a joint is %.0f mm from where figure.json has it", name, most*1000)
		}
	}
	t.Logf("%d takes compared, the farthest joint %.0f mm", compared, worst*1000)
}

// floorDepth is how far the take goes under the floor, in mm.
func floorDepth(t *testing.T, take Take) float64 {
	t.Helper()
	poses, err := skeleton.Decode(take.Data)
	if err != nil {
		t.Fatal(err)
	}
	deep := 0.0
	for _, p := range poses {
		for _, leg := range skeleton.Legs {
			_, at := skeleton.Lowest(p, leg)
			deep = math.Max(deep, -at[1])
		}
		for j, r := range thickness {
			deep = math.Max(deep, r-p.P[j][1])
		}
	}
	return deep * 1000
}

func TestTheAttemptsOfTheTrial(t *testing.T) {
	dir := os.Getenv("VERITMO_GESTURE_TRIAL")
	if dir == "" {
		t.Skip("set VERITMO_GESTURE_TRIAL")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "entendido.json"))
	if err != nil {
		t.Fatal(err)
	}
	var understood []struct{ Said, EN string }
	if err := json.Unmarshal(raw, &understood); err != nil {
		t.Fatal(err)
	}
	n, thrown := 0, 0
	var slideBefore, slide, deepest float64
	for i, u := range understood {
		for k := 1; k <= 3; k++ {
			at := filepath.Join(dir, fmt.Sprintf("%02d-%d", i+1, k))
			motion, err := readMotion(at)
			if err != nil {
				t.Log(err)
				continue
			}
			take, m, err := Fit(motion)
			if err != nil {
				t.Fatal(at, err)
			}
			n++
			deep := floorDepth(t, take)
			slideBefore, slide, deepest = math.Max(slideBefore, m.SlideBefore), math.Max(slide, m.Slide), math.Max(deepest, deep)
			why := m.Wrong(u.EN)
			if why != "" {
				thrown++
			}
			t.Logf("%02d-%d %-34.34s slide %4.0f->%4.0f mm, under %3.0f mm, hips %.2f, air %.1f s, travels %.1f, held %-5v %s",
				i+1, k, u.Said, m.SlideBefore, m.Slide, deep, m.LowestHips, m.InTheAir, m.Travels, m.Held, why)
		}
	}
	t.Logf("%d attempts, %d thrown away; the worst slide %.0f mm before and %.0f mm after; the deepest under the floor %.0f mm", n, thrown, slideBefore, slide, deepest)
}
