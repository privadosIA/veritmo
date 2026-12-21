package main

import (
	"math"
	"testing"
)

func tone(freq float64, seconds float64) []float64 {
	n := int(seconds * sampleRate)
	s := make([]float64, n)
	for i := range s {
		s[i] = 0.5 * math.Sin(2*math.Pi*freq*float64(i)/sampleRate)
	}
	return s
}

func mix(a, b []float64) []float64 {
	out := make([]float64, len(a))
	for i := range a {
		out[i] = a[i] + b[i]
	}
	return out
}

func peakBand(p []float64) int {
	best := 0
	for i, v := range p {
		if v > p[best] {
			best = i
		}
	}
	return best
}

func TestProfileBands(t *testing.T) {
	low, high := profile(tone(100, 2)), profile(tone(8000, 2))
	if peakBand(low) >= peakBand(high) {
		t.Errorf("a low tone peaks in band %d and a high one in band %d", peakBand(low), peakBand(high))
	}
	edges := bandEdges()
	if len(edges) != bands+1 || math.Abs(edges[0]-lowHz) > 1e-9 || math.Abs(edges[bands]-highHz) > 1e-6 {
		t.Errorf("edges %v", edges)
	}
	// the profile is centred: a level change does not move it
	louder := tone(100, 2)
	for i := range louder {
		louder[i] *= 0.25
	}
	if d := distance(profile(tone(100, 2)), profile(louder)); d > 0.1 {
		t.Errorf("a level change moved the profile by %.2f dB", d)
	}
}

func TestVerdict(t *testing.T) {
	part := profile(tone(100, 2))                      // the part alone: low
	whole := profile(mix(tone(100, 2), tone(4000, 2))) // the song: low and high
	if v, _, _ := verdict(whole, whole, part); v != "whole" {
		t.Errorf("the song itself: %s", v)
	}
	if v, _, _ := verdict(part, whole, part); v != "part-only" {
		t.Errorf("the part itself: %s", v)
	}
	half := profile(mix(tone(100, 2), func() []float64 {
		x := tone(4000, 2)
		for i := range x {
			x[i] *= 0.1
		}
		return x
	}()))
	if v, _, _ := verdict(half, whole, part); v == "" {
		t.Error("no verdict")
	}
}
