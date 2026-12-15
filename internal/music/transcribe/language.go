package transcribe

// language.go: detecting the language of a song where the voice is. whisper-cli's own "auto" looks at the first 30 seconds of the file and the language it
// finds holds for the whole file; those seconds are often an intro, music or a voice under the music, and the language chosen there can be wrong (an English
// guess for a Spanish voice). Here the detector runs on up to three 30-second windows of the audio that have sound, the language with the highest summed
// probability wins, and the whole file is then read in it.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"

	"veritmo/internal/platform/runner"
)

// Detection windows: how long each is (whisper's own), how many at most, how far apart (their starts) and how often the loudness is measured.
const (
	windowSeconds = 30.0
	maxWindows    = 3
	stepSeconds   = 0.5
	// silentRMS is the loudness (of 16-bit samples scaled to 1) under which a window is silence: about -50 dBFS.
	silentRMS = 0.003
)

// LanguageShare is a language the windows detected and the share of the summed probability it had.
type LanguageShare struct {
	Language string  `json:"language"`
	Share    float64 `json:"share"`
}

// Detection is the language chosen over the windows of a file.
type Detection struct {
	Language string
	// Confidence is the mean probability of the winner over the windows that detected it (0 to 1).
	Confidence float64
	// Candidates lists every language detected with its share, most likely first; empty when all the windows agree.
	Candidates []LanguageShare
	// Windows is how many windows were read.
	Windows int
}

var detectedLine = regexp.MustCompile(`auto-detected language: ([A-Za-z]{2,3}) \(p = ([0-9.]+)\)`)

// DetectLanguage reads up to three 30-second windows of a 16 kHz mono wav that have sound and gives the language they vote for. A file of less than 30 seconds is
// read whole, once. It is an error when the file cannot be read as 16 kHz mono PCM, has no sound, or whisper-cli says no language: callers then let whisper
// detect it on its own.
func (t Tool) DetectLanguage(ctx context.Context, wav string) (Detection, error) {
	pcm, err := readMono16k(wav)
	if err != nil {
		return Detection{}, err
	}
	starts := detectionWindows(pcm)
	if len(starts) == 0 {
		return Detection{}, fmt.Errorf("the file has no sound to detect a language in")
	}
	dir, err := os.MkdirTemp("", "whisper-lang-*")
	if err != nil {
		return Detection{}, err
	}
	defer os.RemoveAll(dir)
	win := int(windowSeconds * wavRate)
	sum := map[string]float64{}
	count := map[string]int{}
	total, read := 0.0, 0
	for i, from := range starts {
		slice := wav
		if len(pcm) > win { // a shorter file is the window itself
			to := from + win
			if to > len(pcm) {
				to = len(pcm)
			}
			slice = filepath.Join(dir, "w"+strconv.Itoa(i)+".wav")
			if err := os.WriteFile(slice, monoWAV(pcm[from:to]), 0o644); err != nil {
				return Detection{}, err
			}
		}
		var errOut bytes.Buffer
		if _, err := t.Runner.Run(ctx, t.Binary, []string{"-m", t.Model, "-f", slice, "-dl", "-t", strconv.Itoa(threads())}, runner.WithStderr(&errOut)); err != nil {
			return Detection{}, fmt.Errorf("whisper-cli failed: %w", err)
		}
		m := detectedLine.FindStringSubmatch(errOut.String())
		if m == nil {
			return Detection{}, fmt.Errorf("whisper-cli did not say which language it detected")
		}
		p, _ := strconv.ParseFloat(m[2], 64)
		lang := lower(m[1])
		sum[lang] += p
		count[lang]++
		total += p
		read++
	}
	langs := make([]string, 0, len(sum))
	for l := range sum {
		langs = append(langs, l)
	}
	sort.Slice(langs, func(a, b int) bool {
		if sum[langs[a]] != sum[langs[b]] {
			return sum[langs[a]] > sum[langs[b]]
		}
		return langs[a] < langs[b]
	})
	win0 := langs[0]
	d := Detection{Language: win0, Confidence: math.Round(sum[win0]/float64(count[win0])*1000) / 1000, Windows: read}
	if len(langs) > 1 {
		for _, l := range langs {
			share := 0.0
			if total > 0 {
				share = sum[l] / total
			}
			d.Candidates = append(d.Candidates, LanguageShare{Language: l, Share: math.Round(share*1000) / 1000})
		}
	}
	return d, nil
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// wavRate is the sample rate the detection reads: what the transcription feeds whisper.
const wavRate = 16000

// detectionWindows are the start samples of up to three windows of 30 seconds with sound: those with the highest mean loudness, their starts at least 30 seconds
// apart, none in silence. A file of 30 seconds or less is one window from sample 0 (none when it is silent).
func detectionWindows(pcm []int16) []int {
	step := int(stepSeconds * wavRate)
	n := len(pcm) / step
	if n == 0 {
		return nil
	}
	energy := make([]float64, n) // mean square of each 0.5 s step
	for i := 0; i < n; i++ {
		var s float64
		for _, v := range pcm[i*step : (i+1)*step] {
			f := float64(v) / 32768
			s += f * f
		}
		energy[i] = s / float64(step)
	}
	width := int(windowSeconds / stepSeconds)
	loud := func(from, to int) float64 { // RMS over steps [from, to)
		var s float64
		for _, e := range energy[from:to] {
			s += e
		}
		return math.Sqrt(s / float64(to-from))
	}
	if n <= width {
		if loud(0, n) < silentRMS {
			return nil
		}
		return []int{0}
	}
	type cand struct {
		at    int
		score float64
	}
	var cands []cand
	for at := 0; at+width <= n; at++ {
		cands = append(cands, cand{at, loud(at, at+width)})
	}
	sort.SliceStable(cands, func(a, b int) bool { return cands[a].score > cands[b].score })
	var picked []int
	for _, c := range cands {
		if c.score < silentRMS || len(picked) == maxWindows {
			break
		}
		far := true
		for _, p := range picked {
			if abs(c.at-p) < width {
				far = false
			}
		}
		if far {
			picked = append(picked, c.at)
		}
	}
	sort.Ints(picked)
	starts := make([]int, len(picked))
	for i, p := range picked {
		starts[i] = p * step
	}
	return starts
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// readMono16k reads a PCM WAV of 16 kHz, one channel, 16 bits.
func readMono16k(path string) ([]int16, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s is not a WAV file", filepath.Base(path))
	}
	le := binary.LittleEndian
	ok := false
	for p := 12; p+8 <= len(raw); {
		id, size := string(raw[p:p+4]), int(le.Uint32(raw[p+4:p+8]))
		body := p + 8
		if id == "fmt " && body+16 <= len(raw) {
			ok = le.Uint16(raw[body:]) == 1 && le.Uint16(raw[body+2:]) == 1 && le.Uint32(raw[body+4:]) == wavRate && le.Uint16(raw[body+14:]) == 16
		}
		if id == "data" {
			if !ok {
				return nil, fmt.Errorf("%s is not 16 kHz mono 16-bit PCM", filepath.Base(path))
			}
			end := body + size
			if end > len(raw) || size == 0 || size == 0xFFFFFFFF {
				end = len(raw)
			}
			out := make([]int16, (end-body)/2)
			for i := range out {
				out[i] = int16(le.Uint16(raw[body+2*i:]))
			}
			return out, nil
		}
		p = body + size + size%2
	}
	return nil, fmt.Errorf("%s has no audio data", filepath.Base(path))
}

// monoWAV is a 16 kHz mono 16-bit PCM WAV of the samples.
func monoWAV(pcm []int16) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	n := len(pcm) * 2
	b.WriteString("RIFF")
	_ = binary.Write(&b, le, uint32(36+n))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, le, uint32(16))
	_ = binary.Write(&b, le, uint16(1))
	_ = binary.Write(&b, le, uint16(1))
	_ = binary.Write(&b, le, uint32(wavRate))
	_ = binary.Write(&b, le, uint32(wavRate*2))
	_ = binary.Write(&b, le, uint16(2))
	_ = binary.Write(&b, le, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, le, uint32(n))
	_ = binary.Write(&b, le, pcm)
	return b.Bytes()
}
