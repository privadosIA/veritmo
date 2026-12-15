package chop

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/runner"
)

// pcmOf is a mono 8 kHz PCM made of stretches: each has a length in seconds and an amplitude (of full scale).
func pcmOf(stretches ...[2]float64) PCM {
	const rate = 8000
	var data []byte
	n := 0
	for _, s := range stretches {
		for i := 0; i < int(s[0]*rate); i++ {
			v := int16(s[1] * 32767 * math.Sin(2*math.Pi*440*float64(n)/rate))
			data = append(data, byte(v), byte(uint16(v)>>8))
			n++
		}
	}
	return PCM{Data: data, Rate: rate, Channels: 1}
}

func TestDetectSilenceFindsTheTailAndTheHeadOverAboutASecond(t *testing.T) {
	// 0.5 s of silence, 5 s of music, 2 s at -60 dBFS (0.001): the head is too short to count, the tail is silence
	p := pcmOf([2]float64{0.5, 0}, [2]float64{5, 0.3}, [2]float64{2, 0.001})
	head, tail := DetectSilence(p)
	if head != 0 || math.Abs(float64(tail)/8000-5.5) > 0.06 {
		t.Errorf("head %d tail %d (%.2f s)", head, tail, float64(tail)/8000)
	}
	// 1.5 s of silence at the start and 1.2 s at the end
	p = pcmOf([2]float64{1.5, 0}, [2]float64{4, 0.3}, [2]float64{1.2, 0})
	head, tail = DetectSilence(p)
	if math.Abs(float64(head)/8000-1.5) > 0.06 || math.Abs(float64(tail)/8000-5.5) > 0.06 {
		t.Errorf("head %.2f s tail %.2f s", float64(head)/8000, float64(tail)/8000)
	}
	// -40 dBFS (0.01) is not silence, nor is 0.9 s of nothing, nor is a song that is all silence
	for name, q := range map[string]PCM{
		"quiet but sound": pcmOf([2]float64{4, 0.3}, [2]float64{3, 0.01}),
		"short silence":   pcmOf([2]float64{4, 0.3}, [2]float64{0.9, 0}),
		"all silent":      pcmOf([2]float64{4, 0}),
	} {
		if h, tl := DetectSilence(q); h != 0 || tl != q.Samples() {
			t.Errorf("%s: head %d tail %d of %d", name, h, tl, q.Samples())
		}
	}
}

// a song of 12 s of sound followed by 6 s of silence
func songWithSilentTail(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "song.wav")
	args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=220:sample_rate=44100:duration=12", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
		"-filter_complex", "[0]tremolo=f=2:d=0.7[a];[a][1]concat=n=2:v=0:a=1[o]", "-map", "[o]", "-t", "18", "-ac", "2", path}
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return path
}

func TestChopLeavesTheSilentTailOutByDefault(t *testing.T) {
	needFFmpeg(t)
	song := songWithSilentTail(t)
	dir := filepath.Join(t.TempDir(), "p")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Run: runner.NewExecRunner(), Size: "160x90", FPS: 5})
	if err != nil {
		t.Fatal(err)
	}
	s := m.Cut.Silence
	if s == nil || !s.Trimmed || math.Abs(s.TailSeconds-6) > 0.1 || s.SongSamples != 18*44100 {
		t.Fatalf("silence: %+v", s)
	}
	if math.Abs(m.Seconds-12) > 0.1 || m.Samples != s.TailFromSample || !m.Checks.WAVs {
		t.Errorf("the pieces cover the sound only: %v s, %d samples, %+v", m.Seconds, m.Samples, m.Checks)
	}
	for _, p := range m.Pieces {
		if p.Outro || p.Section == "outro" {
			t.Errorf("no outro when it is trimmed: %+v", p)
		}
	}
	// a hand edit of the trimmed chop still knows which song it is
	if _, _, err := Edit(context.Background(), Options{Audio: song, Dir: dir, Run: runner.NewExecRunner()}, EditOp{Op: OpSplit, Piece: 1, At: m.Pieces[0].End / 2}); err != nil {
		t.Errorf("edit: %v", err)
	}
}

func TestChopCanKeepTheSilentTailAsAnOutro(t *testing.T) {
	needFFmpeg(t)
	song := songWithSilentTail(t)
	m, err := Chop(context.Background(), Options{Audio: song, Dir: filepath.Join(t.TempDir(), "p"), Run: runner.NewExecRunner(), Size: "160x90", FPS: 5, Tail: TailOutro})
	if err != nil {
		t.Fatal(err)
	}
	s := m.Cut.Silence
	if s == nil || s.Trimmed || m.Samples != 18*44100 || !m.Checks.WAVs {
		t.Fatalf("silence %+v, %d samples, %+v", s, m.Samples, m.Checks)
	}
	last := m.Pieces[len(m.Pieces)-1]
	if !last.Outro || last.Section != "outro" || len(last.Words) != 0 || len(last.Lines) != 0 || last.Seconds < 5.5 || last.Seconds > 8.01 {
		t.Errorf("the last piece is the outro: %+v", last)
	}
	outros := 0
	for _, p := range m.Pieces {
		if p.Outro {
			outros++
			if p.Start < 11.5 {
				t.Errorf("an outro before the silence: %+v", p)
			}
		}
	}
	if outros != 1 {
		t.Errorf("%d outro pieces", outros)
	}
	if _, err := Chop(context.Background(), Options{Audio: song, Dir: t.TempDir(), Run: runner.NewExecRunner(), Tail: "later"}); err == nil {
		t.Error(fmt.Sprint("a tail that is neither trim nor outro is refused"))
	}
}
