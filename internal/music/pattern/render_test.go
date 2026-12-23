package pattern

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"veritmo/internal/project/config"
)

// tick is a one-shot of four samples.
var tick = []float32{0.5, 0.25, -0.25, 0}

func at(seconds float64) int { return int(math.Round(seconds * Rate)) }

func TestRenderPlacesEachHitWhereItFalls(t *testing.T) {
	g := Grid{BPM: 120} // 2 s a bar, 0.125 s a 1/16 step
	row := config.PatternRow{Sound: "t", Cells: cells(16, 0, 4)}
	r, err := Render(pat(1, 2, row), g, map[string][]float32{"t": tick}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Left) != 2*Rate || len(r.Right) != 2*Rate || r.Hits != 2 || r.Gain != 1 || r.Seconds() != 2 {
		t.Fatalf("%d %d hits %d gain %v", len(r.Left), len(r.Right), r.Hits, r.Gain)
	}
	// golden: the first hit at 0 s and the second at step 5 (0.5 s), the rest silent
	for i, v := range tick {
		if r.Left[i] != v || r.Right[i] != v || r.Left[at(0.5)+i] != v || r.Right[at(0.5)+i] != v {
			t.Fatalf("sample %d: %v %v | %v %v", i, r.Left[i], r.Right[i], r.Left[at(0.5)+i], r.Right[at(0.5)+i])
		}
	}
	for i := range r.Left {
		if (i >= 4 && i < at(0.5)) || i >= at(0.5)+4 {
			if r.Left[i] != 0 || r.Right[i] != 0 {
				t.Fatalf("sound where there should be none at %d", i)
			}
		}
	}
}

func TestRenderVelocityVolumePanAndTheLimit(t *testing.T) {
	g := Grid{BPM: 120}
	half, left := 0.5, -1.0
	c := cells(16, 0)
	c[0].Velocity = &half
	vol := 0.5
	row := config.PatternRow{Sound: "t", Cells: c, Volume: &vol, Pan: &left}
	r, err := Render(pat(1, 2, row), g, map[string][]float32{"t": tick}, 1)
	if err != nil {
		t.Fatal(err)
	}
	// velocity 0.5 x volume 0.5 = 0.25; panned hard left the right channel is silent
	if r.Left[0] != 0.125 || r.Left[1] != 0.0625 || r.Right[0] != 0 || r.Right[1] != 0 {
		t.Errorf("%v %v | %v %v", r.Left[0], r.Left[1], r.Right[0], r.Right[1])
	}
	// half-right: the left side falls to half and the right keeps its level
	right := 0.5
	row.Pan = &right
	row.Volume = nil
	c[0].Velocity = nil
	row.Cells = c
	r, _ = Render(pat(1, 2, row), g, map[string][]float32{"t": tick}, 1)
	if r.Left[0] != 0.25 || r.Right[0] != 0.5 {
		t.Errorf("pan: %v %v", r.Left[0], r.Right[0])
	}
	// three rows with the same sound on the same step add up past full scale: brought down as a whole to the ceiling
	loud := config.PatternRow{Sound: "t", Cells: cells(16, 0)}
	r, _ = Render(pat(1, 2, loud, loud, loud), g, map[string][]float32{"t": tick}, 1)
	if math.Abs(float64(r.Left[0])-Ceiling) > 1e-6 || math.Abs(r.Gain-Ceiling/1.5) > 1e-9 || math.Abs(float64(r.Left[1])-Ceiling/2) > 1e-6 {
		t.Errorf("limit: %v gain %v %v", r.Left[0], r.Gain, r.Left[1])
	}
}

func TestRenderFollowsADriftingSong(t *testing.T) {
	var beats []float64
	t0 := 0.0
	for b := 0; b < 30; b++ {
		beats = append(beats, t0)
		t0 += 0.5
		if b >= 4 {
			t0 -= 0.1 // the song speeds up after the first bar
		}
	}
	g := Grid{BPM: 120, Beats: beats}
	r, err := Render(pat(1, 3, config.PatternRow{Sound: "t", Cells: cells(16, 0)}), g, map[string][]float32{"t": tick}, 5)
	if err != nil {
		t.Fatal(err)
	}
	// bar 2 starts at beat 4 (2 s): where the beat map has it, not where a fixed 2 s would
	if r.Left[0] != 0.5 || r.Left[at(g.BarTime(2))] != 0.5 {
		t.Errorf("bar 2 at %v: %v", g.BarTime(2), r.Left[at(g.BarTime(2))])
	}
	// and the last bars would not line up with a steady 120 BPM
	if g.BeatTime(8) == 4 {
		t.Error("the grid does not follow the song")
	}
}

func TestRenderRefusals(t *testing.T) {
	g := Grid{BPM: 120}
	row := config.PatternRow{Sound: "t", Cells: cells(16, 0)}
	sounds := map[string][]float32{"t": tick}
	if _, err := Render(pat(1, 2, row), Grid{}, sounds, 2); !errors.Is(err, ErrNoGrid) {
		t.Errorf("no grid: %v", err)
	}
	if _, err := Render(pat(1, 2, row), g, sounds, 0); err == nil {
		t.Error("a song of no length")
	}
	if _, err := Render(pat(1, 2, row), g, sounds, MaxSeconds+1); err == nil {
		t.Error("a song that is too long")
	}
	if _, err := Render(pat(1, 2, row), g, map[string][]float32{}, 2); err == nil {
		t.Error("a sound that is not in the kit")
	}
	muted := row
	muted.Mute = true
	if _, err := Render(pat(1, 2, muted), g, sounds, 2); !errors.Is(err, ErrNothingToPlay) {
		t.Errorf("muted: %v", err)
	}
	// bars after the end of the song
	if _, err := Render(pat(50, 52, row), g, sounds, 2); !errors.Is(err, ErrNothingToPlay) {
		t.Errorf("past the end: %v", err)
	}
}

func TestEncodeWAVIsStereo16Bit(t *testing.T) {
	r := Rendered{Left: []float32{1, -1, 0.5}, Right: []float32{0, 0.25, -2}}
	b := r.EncodeWAV()
	if string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" || binary.LittleEndian.Uint16(b[22:]) != 2 || binary.LittleEndian.Uint32(b[24:]) != Rate || binary.LittleEndian.Uint16(b[34:]) != 16 || len(b) != 44+3*4 {
		t.Fatalf("header: %v", b[:44])
	}
	l := func(i int) int16 { return int16(binary.LittleEndian.Uint16(b[44+i*4:])) }
	rt := func(i int) int16 { return int16(binary.LittleEndian.Uint16(b[46+i*4:])) }
	if l(0) != 32767 || l(1) != -32767 || rt(0) != 0 || rt(2) != -32767 || l(2) != 16384 {
		t.Errorf("samples: %d %d %d | %d %d", l(0), l(1), l(2), rt(0), rt(2))
	}
}

func TestKeyChangesWithWhatChangesTheAudio(t *testing.T) {
	g := Grid{BPM: 120}
	p := pat(1, 2, config.PatternRow{Sound: "t", Cells: cells(16, 0)})
	sums := map[string]string{"t": "aa"}
	k := Key(p, g, 10, sums)
	if k != Key(p, g, 10, map[string]string{"t": "aa"}) {
		t.Error("the same render has the same key")
	}
	q := p
	q.ToBar = 3
	for name, other := range map[string]string{
		"the pattern": Key(q, g, 10, sums),
		"the tempo":   Key(p, Grid{BPM: 121}, 10, sums),
		"the beats":   Key(p, Grid{BPM: 120, Beats: []float64{0, 0.5}}, 10, sums),
		"the length":  Key(p, g, 11, sums),
		"the sound":   Key(p, g, 10, map[string]string{"t": "bb"}),
	} {
		if other == k {
			t.Errorf("the key does not change with %s", name)
		}
	}
	if Sum(p) == Sum(q) || Sum(p) != Sum(p) {
		t.Error("sum")
	}
}
