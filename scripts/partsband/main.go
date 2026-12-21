// partsband measures what the output of an ACE-Step `add` (lego) or `complete` holds: the whole song with the new part in it, or the part alone
// (change add-song-parts, design D6). It is a one-off measurement tool, not part of the product, and never starts the engine.
//
//	go run ./scripts/partsband <output.mp3> <whole.mp3> <part-only.mp3>
//
// Each file is reduced to its long-term spectrum in ten bands from 40 Hz to 16 kHz (dB, centred on its mean, so the shape and not the level is compared).
// The output is judged nearer to the whole song or to the part-only file by the distance between the profiles; the verdict needs a margin of 25 % of the
// distance between the two controls, otherwise it is "unknown".
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/cmplx"
	"os"
	"os/exec"
)

const (
	sampleRate = 44100
	fftSize    = 4096
	hop        = 2048
	lowHz      = 40.0
	highHz     = 16000.0
	bands      = 10
	margin     = 0.25
)

// bandEdges are the bands+1 edges, log-spaced from lowHz to highHz.
func bandEdges() []float64 {
	e := make([]float64, bands+1)
	for i := range e {
		e[i] = lowHz * math.Pow(highHz/lowHz, float64(i)/bands)
	}
	return e
}

// fft is an in-place radix-2 transform; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(l)))
		for i := 0; i < n; i += l {
			wn := complex(1, 0)
			for k := 0; k < l/2; k++ {
				u, v := x[i+k], x[i+k+l/2]*wn
				x[i+k], x[i+k+l/2] = u+v, u-v
				wn *= w
			}
		}
	}
}

// profile is the long-term spectrum of mono samples in the ten bands, in dB and centred on its mean.
func profile(samples []float64) []float64 {
	edges := bandEdges()
	power := make([]float64, bands)
	frames := 0
	win := make([]float64, fftSize)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1))
	}
	buf := make([]complex128, fftSize)
	for start := 0; start+fftSize <= len(samples); start += hop {
		for i := 0; i < fftSize; i++ {
			buf[i] = complex(samples[start+i]*win[i], 0)
		}
		fft(buf)
		for k := 1; k < fftSize/2; k++ {
			f := float64(k) * sampleRate / fftSize
			if f < edges[0] || f >= edges[bands] {
				continue
			}
			for b := 0; b < bands; b++ {
				if f >= edges[b] && f < edges[b+1] {
					a := cmplx.Abs(buf[k])
					power[b] += a * a
					break
				}
			}
		}
		frames++
	}
	out := make([]float64, bands)
	mean := 0.0
	for b := range out {
		out[b] = 10 * math.Log10(power[b]/math.Max(float64(frames), 1)+1e-30)
		mean += out[b] / bands
	}
	for b := range out {
		out[b] -= mean
	}
	return out
}

// distance is the root mean square difference of two profiles, in dB.
func distance(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		d := a[i] - b[i]
		s += d * d
	}
	return math.Sqrt(s / float64(len(a)))
}

// verdict says whether the output is nearer the whole song or the part-only control, with the margin of the design.
func verdict(out, whole, part []float64) (string, float64, float64) {
	dw, dp := distance(out, whole), distance(out, part)
	gap := distance(whole, part)
	switch {
	case dp-dw >= margin*gap:
		return "whole", dw, dp
	case dw-dp >= margin*gap:
		return "part-only", dw, dp
	}
	return "unknown", dw, dp
}

func decode(path string) ([]float64, error) {
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", path, "-ac", "1", "-ar", fmt.Sprint(sampleRate), "-f", "f32le", "-")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg %s: %v: %s", path, err, errb.String())
	}
	n := out.Len() / 4
	s := make([]float64, n)
	for i := range s {
		s[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(out.Bytes()[i*4:])))
	}
	return s, nil
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: partsband <output> <whole> <part-only>")
		os.Exit(2)
	}
	var p [3][]float64
	for i, f := range os.Args[1:] {
		s, err := decode(f)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		p[i] = profile(s)
		fmt.Printf("%-14s", []string{"output", "whole", "part-only"}[i])
		for _, v := range p[i] {
			fmt.Printf(" %6.1f", v)
		}
		fmt.Println()
	}
	v, dw, dp := verdict(p[0], p[1], p[2])
	fmt.Printf("distance to whole %.2f dB, to part-only %.2f dB, between the controls %.2f dB: %s\n", dw, dp, distance(p[1], p[2]), v)
}
