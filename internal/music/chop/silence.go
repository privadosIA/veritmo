package chop

// silence.go: the silence at the ends of a song. A song that ends in more than a second of silence would give a piece of black or of invented text, and one
// that starts in it a first piece with nothing to show: the chop measures both and, by default, leaves the silent tail out of the pieces.

import "math"

// What the chop does with a silent tail (Options.Tail).
const (
	// TailTrim removes it: the pieces end where the sound ends (the default).
	TailTrim = "trim"
	// TailOutro keeps it as the last piece, marked Outro, which has no lines and no words.
	TailOutro = "outro"
)

// Silence is a stretch of the song that is quieter than SilenceThresholdDB (dBFS, measured in windows of SilenceWindow seconds) for longer than
// SilenceMinSeconds.
const (
	SilenceThresholdDB = -50.0
	SilenceMinSeconds  = 1.0
	SilenceWindow      = 0.05
)

// Silence is what the chop found at the ends of the song, in Cut.Silence (absent when the song has no silence there).
type Silence struct {
	// HeadSeconds is the silence the song starts with (reported only: the pieces keep it, so that the words keep their times).
	HeadSeconds float64 `json:"head_seconds,omitempty"`
	// TailSeconds is the silence it ends with and TailFromSample where it starts.
	TailSeconds    float64 `json:"tail_seconds,omitempty"`
	TailFromSample int     `json:"tail_from_sample,omitempty"`
	// Trimmed says the tail was left out of the pieces (they add up to TailFromSample samples, not to SongSamples).
	Trimmed bool `json:"trimmed,omitempty"`
	// SongSamples are the samples of the whole song, the silent tail included.
	SongSamples int     `json:"song_samples"`
	ThresholdDB float64 `json:"threshold_db"`
}

// DetectSilence measures the silence at the head and at the tail of the song: the samples of the head, and the sample the tail starts at (the song's
// length when there is none). A stretch of less than SilenceMinSeconds is not silence, and a song that is silent all through has none.
func DetectSilence(pcm PCM) (headSamples, tailFrom int) {
	total := pcm.Samples()
	win := int(math.Round(SilenceWindow * float64(pcm.Rate)))
	if win < 1 || total < win {
		return 0, total
	}
	limit := math.Pow(10, SilenceThresholdDB/20) // linear, of full scale
	silent := func(from, to int) bool {
		var sum float64
		n := 0
		for i := from; i < to; i++ {
			for c := 0; c < pcm.Channels; c++ {
				o := (i*pcm.Channels + c) * 2
				v := float64(int16(uint16(pcm.Data[o])|uint16(pcm.Data[o+1])<<8)) / 32768
				sum += v * v
				n++
			}
		}
		return n > 0 && math.Sqrt(sum/float64(n)) < limit
	}
	min := int(math.Round(SilenceMinSeconds * float64(pcm.Rate)))
	windows := (total + win - 1) / win
	head := 0
	for head < windows && silent(head*win, min2(total, (head+1)*win)) {
		head++
	}
	if head == windows {
		return 0, total // all of it is silent: there is nothing to cut
	}
	tail := 0
	for tail < windows && silent((windows-1-tail)*win, min2(total, (windows-tail)*win)) {
		tail++
	}
	headSamples = min2(total, head*win)
	if headSamples < min {
		headSamples = 0
	}
	tailFrom = total
	if from := (windows - tail) * win; total-from >= min {
		tailFrom = from
	}
	return headSamples, tailFrom
}

func min2(a, b int) int {
	if a < b {
		return a
	}
	return b
}
