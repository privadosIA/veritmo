package kit

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"veritmo/internal/platform/runner"
)

// Decode reads an audio file (WAV, MP3, FLAC...) as mono samples at Rate. With maxSeconds above zero it reads at most a second more than that and says so
// when the file is longer, so a long file is never decoded whole; zero reads it all (the drums of a song).
func Decode(ctx context.Context, run runner.CommandRunner, path string, maxSeconds float64) ([]float32, error) {
	args := []string{"-v", "error"}
	if maxSeconds > 0 {
		args = append(args, "-t", strconv.FormatFloat(maxSeconds+1, 'f', -1, 64))
	}
	raw, err := run.Run(ctx, "ffmpeg", append(args, "-i", path, "-vn", "-ac", "1", "-ar", strconv.Itoa(Rate), "-f", "f32le", "-"))
	if err != nil {
		return nil, fmt.Errorf("the file cannot be read as audio: %w", err)
	}
	n := len(raw) / 4
	if n == 0 {
		return nil, errors.New("the file has no audio")
	}
	if maxSeconds > 0 && float64(n)/Rate > maxSeconds {
		return nil, fmt.Errorf("the file is longer than %.0f s: a sound of a kit is a hit", maxSeconds)
	}
	out := make([]float32, n)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return out, nil
}

// Prepared is a sound ready to be kept: its entry and its samples.
type Prepared struct {
	Sound   Sound
	Samples []float32
}

// ErrNoHit is returned when there is no hit in the audio (silence or a click).
var ErrNoHit = errors.New("no hit was found in the audio")

// Upload makes a sound of a kit from a file's samples: cut to its hit as its kind asks, faded and evened.
func Upload(x []float32, name string, kind Kind) (Prepared, error) {
	if err := CheckName(name); err != nil {
		return Prepared{}, err
	}
	h := Cut(x, kind)
	if h == nil {
		return Prepared{}, ErrNoHit
	}
	return Prepared{Sound: describe(name, kind, OriginUploaded, h), Samples: h}, nil
}

// Generated makes a sound of a kit from the audio a model wrote for a prompt: cut to its hit and kept only when it is one hit. ok is false when the
// audio has more than one (or none), so the route can offer only the clean ones.
func Generated(x []float32, name string, kind Kind, model, prompt string) (p Prepared, ok bool) {
	if CheckName(name) != nil || Hits(x) != 1 {
		return Prepared{}, false
	}
	h := Cut(x, kind)
	if h == nil || Hits(h) != 1 {
		return Prepared{}, false
	}
	s := describe(name, kind, OriginGenerated, h)
	s.Model, s.Prompt = model, prompt
	return Prepared{Sound: s, Samples: h}, true
}

// SongKit cuts the drums of a song and keeps the cleanest kick, snare and hat found (the names are the kinds). song says where it came from.
func SongKit(drums []float32, song string) []Prepared {
	best := Cleanest(FromDrums(drums, 64))
	var out []Prepared
	for _, k := range []Kind{Kick, Snare, Hat} {
		if c, ok := best[k]; ok {
			s := describe(string(k), k, OriginSong, c.Samples)
			s.Song = song
			out = append(out, Prepared{Sound: s, Samples: c.Samples})
		}
	}
	return out
}

func describe(name string, kind Kind, origin string, x []float32) Sound {
	return Sound{Name: name, Kind: kind, Origin: origin, Seconds: math.Round(float64(len(x))/Rate*1000) / 1000, Peak: math.Round(PeakDB(x)*10) / 10}
}

// Wording is what the server adds to the prompt of a sound so the model writes one hit and not a note or a pattern.
const Wording = "one shot, single hit, tight, studio"

// Prompt adds Wording to what the person asked for, unless it is already there.
func Prompt(asked string) string {
	if containsFold(asked, Wording) {
		return asked
	}
	if asked == "" {
		return Wording
	}
	return asked + ", " + Wording
}

func containsFold(s, sub string) bool { return strings.Contains(strings.ToLower(s), sub) }
