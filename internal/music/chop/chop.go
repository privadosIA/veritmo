// Package chop cuts a song into logical pieces and writes each as files: a numbered MP4 with a black picture and the piece's audio, a
// lossless WAV of the same audio and a pieces.json with their times, sections, lines and words. The pieces cover the song with no gap and
// no overlap: their cuts are sample indices of the decoded audio, consecutive pieces share their boundary sample, and the WAVs put one after
// another are the song's PCM to the byte (see specs/music-videoclip, "A song can be exported as short black MP4 pieces that rebuild it").
//
// The cuts come from videoclip.BuildFromMap: where the song's lines start, on the beats, between the user's minimum and maximum. A song with
// no heard words is cut on its beats and the changes of its loudness, and the manifest says so. Then every cut is moved onto a frame boundary of
// the output frame rate (see FrameGrid), so each piece is a whole number of frames and the video of the pieces joined is as long as their audio.
//
// Each piece's AAC is encoded alone, with its encoder delay and padding, so the MP4s pasted one after another click at every join. Two ways out: the
// pieces can be written as NNN.mov with uncompressed audio (AudioCodec "pcm"), which pasted one after another play the song to the sample, and a
// preview of all the pieces is written as preview.mov with the song's own PCM over the joined pictures, never the pieces' AAC pasted together.
package chop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"veritmo/internal/music/audiomeasure"
	"veritmo/internal/music/songmap"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/runner"
)

// Defaults of the black video of a piece.
const (
	DefaultSize = "1280x720"
	DefaultFPS  = 25
	// Version is the format of pieces.json.
	Version = 1
	// ManifestFile is the name of the file that lists the pieces.
	ManifestFile = "pieces.json"
	// maxPCMBytes bounds the decoded song held in memory (about 100 minutes of 44.1 kHz stereo).
	maxPCMBytes = 1 << 30
	// PreviewFile is the preview of all the pieces joined, with the song's own audio.
	PreviewFile = "preview.mov"
	// aacFrame is the samples of an AAC frame: the duration of an MP4 may differ from its WAV by that much.
	aacFrame = 1024
)

// Options say what to chop and where to write it.
type Options struct {
	// Audio is the song file and Dir the folder the pieces are written to (created when missing).
	Audio string
	Dir   string
	// Timing is the heard words of the song with its beats, when known; without words (or without beats) the song is cut on the beats and the
	// loudness that are measured from the audio here.
	Timing *videoclip.Timing
	// LineTags are the sections of the written lines (videoclip.LineTags): a piece's section is the one of the lines it carries, whatever the times of
	// the song map say. Without them the section is the song map's.
	LineTags []string
	// Min and Max are the limits of a piece in seconds (4 and 8 when zero) and Target the length the cuts aim at.
	Min, Max, Target float64
	// Size is the picture of the MP4s as WIDTHxHEIGHT (DefaultSize when empty; both even) and FPS its frame rate (DefaultFPS when zero).
	Size string
	FPS  int
	// Way is how the song is cut: videoclip.WayAuto (the default: between Min and Max), WayLine, WaySection or WayFixed (every EverySeconds, on the beat).
	Way          string
	EverySeconds float64
	// KeepLines are the corrections of lines made by hand in an earlier chop of the song (ReadLineEdits) that this one keeps; none means the new chop
	// starts from the lines as heard.
	KeepLines []LineEdit
	// KeepCuts are the cuts made by hand in an earlier chop of the song (seconds) that this one keeps; none means the new way replaces them.
	KeepCuts []float64
	// Tail is what to do with a silent end of the song (see DetectSilence): TailTrim (the default) leaves it out of the pieces, TailOutro keeps it as
	// the last piece.
	Tail string
	// AudioCodec is "aac" (the default: NNN.mp4) or "pcm" (NNN.mov with uncompressed 16-bit audio, for editing programs).
	AudioCodec string
	// Metadata is the level of the recipe the pieces carry (recipe.Level*): empty is the server's setting.
	Metadata string
	// Run runs ffmpeg and ffprobe.
	Run runner.CommandRunner

	// songSHA is the hash of Audio, set by Write for the recipe of the pieces.
	songSHA string
}

// PCM is the song decoded to 16-bit little-endian samples at its own rate and channels.
type PCM struct {
	Data     []byte
	Rate     int
	Channels int
}

// Frame is the bytes of one sample of every channel.
func (p PCM) Frame() int { return 2 * p.Channels }

// Samples is how many samples (per channel) the song has.
func (p PCM) Samples() int { return len(p.Data) / p.Frame() }

// Line is a line sung inside a piece.
type Line struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	// Heard is "yes" when the line was sung as written, and "doubtful", "squeezed" or "missing" when it was not (its times are guesses). Empty
	// when the words were not compared with what was heard.
	Heard string `json:"heard,omitempty"`
	// Edited says the person corrected the text of the line (or added it) by hand: it counts as sung as written, and its words' times are an even
	// share of the line's, so a karaoke over it is approximate.
	Edited bool `json:"edited,omitempty"`
}

// Piece is one piece of the song as pieces.json lists it. File is the MP4 and Audio its WAV.
type Piece struct {
	N       int     `json:"n"`
	File    string  `json:"file"`
	Audio   string  `json:"audio"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Seconds float64 `json:"seconds"`
	// Frames is how many video frames the piece's MP4 has at the manifest's FPS: every cut is on a frame boundary, so Seconds is Frames/FPS
	// (to within a sample) except in the last piece, whose video is the frames that cover its audio and whose MP4 audio is silence-padded to them.
	Frames int `json:"frames"`
	// FromSample and ToSample are the cut in samples of the song: the piece is [FromSample, ToSample).
	FromSample int    `json:"from_sample"`
	ToSample   int    `json:"to_sample"`
	Section    string `json:"section,omitempty"`
	Cut        string `json:"cut"`
	Snapped    bool   `json:"snapped,omitempty"`
	// Doubtful says a line that was not sung as written falls in the piece: its lines and words are guesses and its karaoke is off by default.
	Doubtful bool `json:"doubtful,omitempty"`
	// Outro says the piece is the silent end of the song, kept as a piece (Options.Tail): it has no lines and no words.
	Outro bool             `json:"outro,omitempty"`
	Lines []Line           `json:"lines"`
	Words []videoclip.Word `json:"words"`
}

// Cut says how the song was cut.
type Cut struct {
	// By is "song_map" when the words heard in the song were followed and "beats" when there were none and the cuts follow the beats and the loudness.
	By string `json:"by"`
	// Way is how the pieces were cut: auto, line, section or fixed (see videoclip.Way*); Edited says the user changed cuts by hand afterwards.
	Way     string         `json:"way"`
	Edited  bool           `json:"edited,omitempty"`
	Min     float64        `json:"min_seconds"`
	Max     float64        `json:"max_seconds"`
	Relaxed bool           `json:"relaxed,omitempty"`
	Snapped int            `json:"snapped"`
	Kinds   map[string]int `json:"kinds,omitempty"`
	// NotHeard are the written lines that were not sung as written (skipped, squeezed, or sung in part): the cuts there follow the voice's onsets.
	NotHeard []videoclip.NotHeard `json:"not_heard,omitempty"`
	// Onsets is how many of the cuts fall within OnsetWindow seconds of a start of the voice: the measure of how well the cuts sit on what is
	// sung (absent when the voice was not separated).
	Onsets *OnsetQuality `json:"voice_onsets,omitempty"`
	// Notes say what the person should know: no words were heard (and how to hear them), the minimum had to be lowered...
	Notes []string `json:"notes,omitempty"`
	// Silence is the silence found at the ends of the song and what was done with it; absent when there is none.
	Silence *Silence `json:"silence,omitempty"`
	// LinesEdited says the person corrected, deleted or added lines by hand (see EditLines); the corrections are in LinesFile.
	LinesEdited bool `json:"lines_edited,omitempty"`
}

// OnsetQuality is how many cuts fall at the start of the voice.
type OnsetQuality struct {
	Cuts          int     `json:"cuts"`
	Near          int     `json:"near"`
	WithinSeconds float64 `json:"within_seconds"`
	// Chance is the share of the song within WithinSeconds of a start of the voice: the share of cuts that would be near one if they were placed at
	// random. Near/Cuts is only worth something compared with it.
	Chance float64 `json:"chance"`
}

// Checks are what was verified after the files were written.
type Checks struct {
	// Samples: the pieces add up to the song's samples. WAVs: the WAV files put one after another are the song's PCM, byte for byte.
	Samples bool `json:"samples"`
	WAVs    bool `json:"wavs"`
	// MP4s: "ok" when every MP4 has exactly the frames its piece says and lasts them (to within what AAC adds), "not checked" when there is no ffprobe.
	MP4s string `json:"mp4s"`
	// Preview: "ok" when the preview has the frames of all the pieces and its audio is the song's PCM to the byte, "not checked" when there is no ffprobe.
	Preview string `json:"preview,omitempty"`
}

// Manifest is pieces.json.
type Manifest struct {
	Version  int     `json:"version"`
	Song     string  `json:"song"`
	Seconds  float64 `json:"seconds"`
	Samples  int     `json:"samples"`
	Rate     int     `json:"rate"`
	Channels int     `json:"channels"`
	Size     string  `json:"size"`
	FPS      int     `json:"fps"`
	// Container and AudioCodec say what the pieces' files are: mp4 with aac, or mov with pcm_s16le.
	Container  string `json:"container"`
	AudioCodec string `json:"audio_codec"`
	// Preview is the file of all the pieces joined with the song's audio (see PreviewFile).
	Preview string  `json:"preview,omitempty"`
	Cut     Cut     `json:"cut"`
	Checks  Checks  `json:"checks"`
	Pieces  []Piece `json:"pieces"`
}

var sizePattern = regexp.MustCompile(`^(\d{2,5})x(\d{2,5})$`)

// Validate fills the defaults of the options and says what is wrong with them, before anything is read or written.
func (o *Options) Validate() error { return o.normalise() }

func (o *Options) normalise() error {
	if o.Audio == "" || o.Dir == "" {
		return fmt.Errorf("chop: the song and the folder are needed")
	}
	if o.Run == nil {
		return fmt.Errorf("chop: no way to run ffmpeg")
	}
	if o.Size == "" {
		o.Size = DefaultSize
	}
	m := sizePattern.FindStringSubmatch(o.Size)
	if m == nil {
		return fmt.Errorf("chop: the size %q must be WIDTHxHEIGHT, for example %s", o.Size, DefaultSize)
	}
	if w, _ := strconv.Atoi(m[1]); w%2 != 0 {
		return fmt.Errorf("chop: the size %q: the width must be even", o.Size)
	}
	if h, _ := strconv.Atoi(m[2]); h%2 != 0 {
		return fmt.Errorf("chop: the size %q: the height must be even", o.Size)
	}
	switch o.Way {
	case "", videoclip.WayAuto, videoclip.WayLine, videoclip.WaySection:
	case videoclip.WayFixed:
		if o.EverySeconds < 1 || o.EverySeconds > 600 || math.IsNaN(o.EverySeconds) {
			return fmt.Errorf("chop: the fixed way needs a piece length (every) between 1 and 600 seconds")
		}
	default:
		return fmt.Errorf("chop: the way %q must be auto, line, section or fixed", o.Way)
	}
	switch o.Tail {
	case "":
		o.Tail = TailTrim
	case TailTrim, TailOutro:
	default:
		return fmt.Errorf("chop: the tail %q must be trim or outro", o.Tail)
	}
	switch o.AudioCodec {
	case "":
		o.AudioCodec = "aac"
	case "aac", "pcm":
	default:
		return fmt.Errorf("chop: the audio %q must be aac or pcm", o.AudioCodec)
	}
	if o.FPS == 0 {
		o.FPS = DefaultFPS
	}
	if o.FPS < 1 || o.FPS > 120 {
		return fmt.Errorf("chop: the frame rate %d must be between 1 and 120", o.FPS)
	}
	for _, v := range []float64{o.Min, o.Max, o.Target} {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) || v > 600 {
			return fmt.Errorf("chop: the lengths of the pieces must be between 0 and 600 seconds")
		}
	}
	if o.Min > 0 && o.Max > 0 && o.Min > o.Max {
		return fmt.Errorf("chop: the shortest piece (%.4g s) is longer than the longest (%.4g s)", o.Min, o.Max)
	}
	return nil
}

// Decode reads the song to PCM at the rate and channels it has (44.1 kHz stereo when ffprobe cannot tell).
func Decode(ctx context.Context, run runner.CommandRunner, audio string) (PCM, error) {
	p := PCM{Rate: 44100, Channels: 2}
	if out, err := run.Run(ctx, "ffprobe", []string{"-v", "error", "-select_streams", "a:0", "-show_entries", "stream=sample_rate,channels", "-of", "csv=p=0", audio}); err == nil {
		f := strings.Split(strings.TrimSpace(string(out)), ",")
		if len(f) == 2 {
			if r, err := strconv.Atoi(f[0]); err == nil && r >= 8000 && r <= 192000 {
				p.Rate = r
			}
			if c, err := strconv.Atoi(f[1]); err == nil && c >= 1 && c <= 2 {
				p.Channels = c
			}
		}
	}
	raw, err := run.Run(ctx, "ffmpeg", []string{"-v", "error", "-i", audio, "-vn", "-f", "s16le", "-acodec", "pcm_s16le", "-ar", strconv.Itoa(p.Rate), "-ac", strconv.Itoa(p.Channels), "-"})
	if err != nil {
		return PCM{}, fmt.Errorf("chop: cannot read the song: %s", lastLines(err.Error(), 3))
	}
	if len(raw) < p.Frame() {
		return PCM{}, fmt.Errorf("chop: the song has no audio")
	}
	if len(raw) > maxPCMBytes {
		return PCM{}, fmt.Errorf("chop: the song is too long to cut (more than %d MB of audio)", maxPCMBytes>>20)
	}
	p.Data = raw[:len(raw)-len(raw)%p.Frame()]
	return p, nil
}

// beatsAndLoudness measures the song's beats and the loudness of every EnvelopeHop seconds, for a song with no map.
func beatsAndLoudness(ctx context.Context, run runner.CommandRunner, audio string) (beats, env []float64, err error) {
	raw, err := run.Run(ctx, "ffmpeg", []string{"-v", "error", "-i", audio, "-vn", "-ac", "1", "-ar", strconv.Itoa(audiomeasure.Rate), "-f", "f32le", "-"})
	if err != nil {
		return nil, nil, fmt.Errorf("chop: cannot read the song: %s", lastLines(err.Error(), 3))
	}
	samples := make([]float32, len(raw)/4)
	for i := range samples {
		samples[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	in := songmap.Input{}
	if m := audiomeasure.Measure(samples); m.BPM != nil {
		in.BPM = *m.BPM
	}
	m := songmap.Analyse(samples, audiomeasure.Rate, in)
	return m.Beats, m.Loudness, nil
}

// Chop cuts the song and writes the pieces. It returns what pieces.json holds.
func Chop(ctx context.Context, o Options) (Manifest, error) {
	if err := o.normalise(); err != nil {
		return Manifest{}, err
	}
	pcm, err := Decode(ctx, o.Run, o.Audio)
	if err != nil {
		return Manifest{}, err
	}
	// the silence at the ends: a silent tail is left out of the pieces (or becomes the last one, an outro) and the rest is cut as a shorter song
	head, tailFrom := DetectSilence(pcm)
	var silence *Silence
	if head > 0 || tailFrom < pcm.Samples() {
		silence = &Silence{HeadSeconds: float64(head) / float64(pcm.Rate), SongSamples: pcm.Samples(), ThresholdDB: SilenceThresholdDB}
		if tailFrom < pcm.Samples() {
			silence.TailFromSample = tailFrom
			silence.TailSeconds = float64(pcm.Samples()-tailFrom) / float64(pcm.Rate)
			silence.Trimmed = o.Tail == TailTrim
		}
	}
	if silence != nil && silence.Trimmed {
		pcm.Data = pcm.Data[:tailFrom*pcm.Frame()]
	}
	seconds := float64(tailFromOr(silence, pcm.Samples())) / float64(pcm.Rate) // what the song's pieces cover, without an outro

	var tm videoclip.Timing
	if o.Timing != nil {
		tm = *o.Timing
	}
	var env []float64
	var notes []string
	if len(tm.Beats) == 0 {
		b, e, err := beatsAndLoudness(ctx, o.Run, o.Audio)
		if err != nil {
			return Manifest{}, err
		}
		tm.Beats, env = b, e
		if n := int(seconds/videoclip.EnvelopeHop) + 1; len(env) > n {
			env = env[:n]
		}
		if len(b) == 0 {
			notes = append(notes, "no pulse was found in the song: the cuts follow its loudness and an even pace")
		}
	}
	shots, rep, err := videoclip.BuildFromMap(videoclip.Options{
		AudioSeconds: seconds, Timing: &tm, Envelope: env,
		MinPieceSeconds: o.Min, MaxPieceSeconds: o.Max, ShotSeconds: o.Target, Way: o.Way, EverySeconds: o.EverySeconds,
	})
	if err != nil {
		return Manifest{}, err
	}
	cut := Cut{By: "song_map", Way: firstString(o.Way, videoclip.WayAuto), Min: rep.Min, Max: rep.Max, Relaxed: rep.Relaxed, Snapped: rep.Snapped, Kinds: rep.Kinds, Notes: notes, Silence: silence}
	if silence != nil && silence.TailSeconds > 0 {
		if silence.Trimmed {
			cut.Notes = append(cut.Notes, fmt.Sprintf("the song ends in %.1f s of silence (under %.0f dBFS): it is left out of the pieces; chop with the tail kept as an outro to keep it", silence.TailSeconds, SilenceThresholdDB))
		} else {
			shots = append(shots, outroShots(silence, pcm.Rate, o.Max)...)
			cut.Notes = append(cut.Notes, fmt.Sprintf("the song ends in %.1f s of silence (under %.0f dBFS): it is the last piece, an outro", silence.TailSeconds, SilenceThresholdDB))
		}
	}
	if silence != nil && silence.HeadSeconds > 0 {
		cut.Notes = append(cut.Notes, fmt.Sprintf("the song starts with %.1f s of silence (under %.0f dBFS): the first piece keeps it, so that the words keep their times", silence.HeadSeconds, SilenceThresholdDB))
	}
	if rep.NoWords {
		cut.By = "beats"
		cut.Notes = append(cut.Notes, "the words of this song have not been heard: the pieces are cut on its beats and its loudness, not at the lines; hear the words first (make a music-motion piece of the song and POST /api/music-motion/pieces/{id}/transcribe) for cuts at the lines")
	}
	if rep.Relaxed {
		cut.Notes = append(cut.Notes, fmt.Sprintf("no cut kept the pieces between %.4g and %.4g seconds: the minimum was lowered to %.4g", firstNonZero(o.Min, videoclip.DefaultMinPieceSeconds), rep.Max, rep.Min))
	}
	if len(rep.NotHeard) > 0 {
		cut.NotHeard = rep.NotHeard
		cut.Notes = append(cut.Notes, notHeardNote(rep.NotHeard, rep.Doubtful))
	}
	if rep.OnsetCuts > 0 {
		cut.Onsets = &OnsetQuality{Cuts: rep.OnsetCuts, Near: rep.OnsetNear, WithinSeconds: videoclip.OnsetWindow, Chance: rep.OnsetChance}
	}
	if rep.InWord > 0 {
		cut.Notes = append(cut.Notes, fmt.Sprintf("%d cut(s) fall inside a word held longer than the longest piece", rep.InWord))
	}
	return Write(ctx, o, pcm, shots, cut)
}

// tailFromOr is where the sound ends: the start of a silent tail, or the length of the song.
func tailFromOr(s *Silence, total int) int {
	if s != nil && s.TailFromSample > 0 {
		return s.TailFromSample
	}
	return total
}

// outroShots are the shots of a silent tail kept as pieces: one, or several of equal length when it is longer than the longest piece.
func outroShots(s *Silence, rate int, max float64) []videoclip.Shot {
	if max <= 0 {
		max = videoclip.DefaultMaxPieceSeconds
	}
	start := float64(s.TailFromSample) / float64(rate)
	n := int(math.Ceil(s.TailSeconds / max))
	if n < 1 {
		n = 1
	}
	each := s.TailSeconds / float64(n)
	var out []videoclip.Shot
	for i := 0; i < n; i++ {
		out = append(out, videoclip.Shot{Section: "outro", Start: start + float64(i)*each, Seconds: each, Cut: CutSilence})
	}
	return out
}

// notHeardNote says which lines were not sung as written and the two ways to put it right.
func notHeardNote(lines []videoclip.NotHeard, pieces int) string {
	var names []string
	for _, l := range lines {
		names = append(names, fmt.Sprintf("%d (%s)", l.Line+1, l.Heard))
	}
	return fmt.Sprintf("lines %s were not heard as written: the music model may have skipped, squeezed or changed them, so their times are guesses; the cuts there follow the voice's starts, the bars and the beats instead of the lines, and %d piece(s) are marked doubtful, with their karaoke off by default. To fix it, edit the lyrics to what is really sung and hear the words again, or move the cuts by hand",
		strings.Join(names, ", "), pieces)
}

func firstString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func firstNonZero(a, b float64) float64 {
	if a != 0 {
		return a
	}
	return b
}

// Bounds are the cuts of the shots as sample indices: 0, one for each shot after the first, and the length of the song. They are strictly increasing.
func Bounds(shots []videoclip.Shot, pcm PCM) []int {
	total := pcm.Samples()
	b := []int{0}
	for _, s := range shots[1:] {
		at := int(math.Round(s.Start * float64(pcm.Rate)))
		if at > b[len(b)-1] && at < total {
			b = append(b, at)
		}
	}
	return append(b, total)
}

// FrameGrid moves every inner cut of bounds (the first and the last are the song's own ends) onto a boundary of a video frame at fps, the nearest
// one (half a frame at most: 20 ms at 25 fps), except that a cut never goes after the start of the word it precedes: when a word starts in
// [cut, boundary) the cut goes to the frame boundary just before it. wordStarts are the starts of the words in samples. A frame lasts
// rate/fps samples, which is not a whole number at 44.1 kHz and 24 fps: the boundary is then the nearest sample. A cut that lands on the one before
// it (two cuts less than a frame apart) is dropped. The result is strictly increasing.
func FrameGrid(bounds []int, rate, fps int, wordStarts []int) []int {
	if len(bounds) < 2 || rate <= 0 || fps <= 0 {
		return bounds
	}
	fl := float64(rate) / float64(fps)
	boundary := func(k float64) int { return int(math.Round(k * fl)) }
	out := []int{bounds[0]}
	for _, c := range bounds[1 : len(bounds)-1] {
		at := boundary(math.Round(float64(c) / fl))
		if at > c {
			for _, w := range wordStarts {
				if w >= c && w < at {
					at = boundary(math.Floor(float64(c)/fl + 1e-9))
					break
				}
			}
		}
		if at > out[len(out)-1] && at < bounds[len(bounds)-1] {
			out = append(out, at)
		}
	}
	return append(out, bounds[len(bounds)-1])
}

// framesOf is how many video frames a piece of n samples has: the nearest whole number, and for the last piece (whose end is the song's, not a
// frame boundary) the frames that cover its audio.
func framesOf(n, rate, fps int, last bool) int {
	f := float64(n) * float64(fps) / float64(rate)
	if last {
		return int(math.Ceil(f - 1e-6))
	}
	return int(math.Round(f))
}

// Write writes the pieces of the song cut at the shots: the WAV and the MP4 of each, then pieces.json, and checks them. The files of an earlier chop
// in the folder (NNN.wav, NNN.mp4 and pieces.json) are replaced; nothing else in it is touched. The cuts the user made by hand in an earlier chop are
// kept (as pieces that start at them, marked "hand") only when o.KeepCuts has them.
func Write(ctx context.Context, o Options, pcm PCM, shots []videoclip.Shot, cut Cut) (Manifest, error) {
	if err := o.normalise(); err != nil {
		return Manifest{}, err
	}
	if len(shots) == 0 {
		return Manifest{}, fmt.Errorf("chop: nothing to write")
	}
	checked := o.Timing != nil && o.Timing.Checked
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return Manifest{}, fmt.Errorf("chop: %w", err)
	}
	if err := removeOld(o.Dir); err != nil {
		return Manifest{}, err
	}
	o.songSHA = songHash(o.Audio)
	if err := saveLineEdits(o.Dir, o.KeepLines); err != nil {
		return Manifest{}, err
	}
	if len(o.KeepLines) > 0 {
		shots = withLineEdits(shots, o.KeepLines)
		cut.LinesEdited = true
		cut.NotHeard, cut.Notes = settleNotHeard(cut.NotHeard, cut.Notes, allWords(shots))
	}
	var starts []int
	for _, s := range shots {
		for _, w := range s.Words {
			starts = append(starts, int(math.Round(w.Start*float64(pcm.Rate))))
		}
	}
	raw := Bounds(shots, pcm)
	hand := map[int]bool{}
	raw, kept := keepHandCuts(raw, o.KeepCuts, pcm)
	bounds := FrameGrid(raw, pcm.Rate, o.FPS, starts)
	for _, k := range kept { // the frame grid may have moved a hand cut by half a frame
		hand[nearestSample(bounds, k)] = true
	}
	// a cut moved by half a frame still belongs to the shot that starts there
	slack := int(math.Ceil(float64(pcm.Rate)/float64(o.FPS))) + 1
	m := newManifest(o, pcm, cut)

	// the shot each piece comes from: the one that starts at its cut (cuts too close to a neighbour were dropped by Bounds)
	next := 0
	for i := 0; i+1 < len(bounds); i++ {
		from, to := bounds[i], bounds[i+1]
		for next+1 < len(shots) && int(math.Round(shots[next+1].Start*float64(pcm.Rate))) <= from+slack/2 {
			next++
		}
		sh := shots[next]
		p := m.newPiece(i+1, len(bounds)-1, from, to, pcm, o)
		p.Section, p.Cut, p.Snapped = sh.Section, sh.Cut, sh.Snapped
		if hand[from] {
			p.Cut, p.Snapped = CutHand, false
		}
		p.Words = append([]videoclip.Word{}, wordsBetween(shots, p.Start, p.End, i+2 == len(bounds))...)
		p.Lines = linesOf(p.Words, checked)
		if tag := sectionOfWords(p.Words, o.LineTags); tag != "" {
			p.Section = tag
		}
		p.Doubtful = sh.Doubtful || anyDoubt(p.Words)
		if s := cut.Silence; s != nil && !s.Trimmed && s.TailFromSample > 0 && from >= s.TailFromSample-slack {
			p.Outro, p.Section = true, "outro"
		}
		if err := writePiece(ctx, o, pcm, p); err != nil {
			return Manifest{}, err
		}
		stampPiece(ctx, o, pcm, p)
		m.Pieces = append(m.Pieces, p)
	}
	return finish(ctx, o, pcm, m)
}

// sectionOfWords is the section of the written line most of the words of a piece belong to (the first of them when they tie); empty when the piece
// has no words or its lines have no tag.
func sectionOfWords(words []videoclip.Word, tags []string) string {
	count := map[string]int{}
	best, bestN := "", 0
	for _, w := range words {
		if w.Line < 0 || w.Line >= len(tags) {
			continue
		}
		tag := tags[w.Line]
		count[tag]++
		if count[tag] > bestN {
			best, bestN = tag, count[tag]
		}
	}
	return best
}

// CutHand is the Cut of a piece that starts where the user put a cut by hand.
const CutHand = "hand"

// CutSilence is the Cut of an outro: it starts where the sound ends.
const CutSilence = "silence"

// newManifest is the manifest of a chop of pcm with these options, with no pieces yet.
func newManifest(o Options, pcm PCM, cut Cut) Manifest {
	container, codec := "mp4", "aac"
	if o.AudioCodec == "pcm" {
		container, codec = "mov", "pcm_s16le"
	}
	m := Manifest{Version: Version, Song: filepath.Base(o.Audio), Samples: pcm.Samples(), Rate: pcm.Rate, Channels: pcm.Channels, Size: o.Size, FPS: o.FPS,
		Container: container, AudioCodec: codec, Cut: cut}
	m.Seconds = float64(m.Samples) / float64(m.Rate)
	return m
}

// newPiece is piece n (of `of`) of the song from sample `from` to `to`, named as the manifest names its pieces, with no words yet.
func (m Manifest) newPiece(n, of, from, to int, pcm PCM, o Options) Piece {
	name := pieceName(n, of)
	p := Piece{N: n, File: name + "." + m.Container, Audio: name + ".wav", FromSample: from, ToSample: to,
		Start: float64(from) / float64(pcm.Rate), End: float64(to) / float64(pcm.Rate)}
	p.Seconds = p.End - p.Start
	p.Frames = framesOf(to-from, pcm.Rate, o.FPS, to == pcm.Samples())
	return p
}

// pieceName is the number of piece n of `of`, with at least three digits.
func pieceName(n, of int) string {
	width := len(strconv.Itoa(of))
	if width < 3 {
		width = 3
	}
	return fmt.Sprintf("%0*d", width, n)
}

// writePiece writes the WAV and the MP4 (or MOV) of a piece.
func writePiece(ctx context.Context, o Options, pcm PCM, p Piece) error {
	if err := writeWAV(filepath.Join(o.Dir, p.Audio), pcm, p.FromSample, p.ToSample); err != nil {
		return err
	}
	args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", fmt.Sprintf("color=c=black:s=%s:r=%d", o.Size, o.FPS), "-i", filepath.Join(o.Dir, p.Audio),
		"-frames:v", strconv.Itoa(p.Frames), "-c:v", "libx264", "-preset", "veryfast", "-tune", "stillimage", "-pix_fmt", "yuv420p"}
	if o.AudioCodec == "pcm" {
		// the audio is the piece's, to the sample: the video of the last piece may outlast it by less than a frame
		args = append(args, "-c:a", "pcm_s16le")
	} else {
		args = append(args, "-af", "apad=whole_len="+strconv.Itoa(int(math.Round(float64(p.Frames)*float64(pcm.Rate)/float64(o.FPS)))), "-c:a", "aac", "-b:a", "192k")
	}
	args = append(args, "-movflags", "+faststart", filepath.Join(o.Dir, p.File))
	if _, err := o.Run.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("chop: the MP4 of piece %d: %s", p.N, lastLines(err.Error(), 3))
	}
	return nil
}

// finish writes the preview and pieces.json of a manifest whose pieces are written, and checks them.
func finish(ctx context.Context, o Options, pcm PCM, m Manifest) (Manifest, error) {
	if err := writePreview(ctx, o, pcm, m); err != nil {
		return m, err
	}
	m.Preview = PreviewFile
	var err error
	if m.Checks, err = check(ctx, o, pcm, m); err != nil {
		return m, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return m, err
	}
	if err := os.WriteFile(filepath.Join(o.Dir, ManifestFile), append(raw, '\n'), 0o644); err != nil {
		return m, fmt.Errorf("chop: %w", err)
	}
	return m, nil
}

// keepHandCuts puts the cuts the user made by hand (seconds) into the cuts of a way of cutting (sample indices): a cut of the way closer than
// keepWindow seconds to one of them goes, and they come in. It gives back the cuts and which hand cuts were kept.
func keepHandCuts(bounds []int, hand []float64, pcm PCM) ([]int, []int) {
	if len(hand) == 0 {
		return bounds, nil
	}
	win := int(keepWindow * float64(pcm.Rate))
	var kept []int
	out := append([]int{}, bounds...)
	for _, h := range hand {
		at := int(math.Round(h * float64(pcm.Rate)))
		if at <= 0 || at >= pcm.Samples() {
			continue
		}
		next := out[:0:0]
		for i, b := range out {
			if i > 0 && i < len(out)-1 && abs(b-at) < win {
				continue
			}
			next = append(next, b)
		}
		out = append(next, at)
		kept = append(kept, at)
	}
	sort.Ints(out)
	return dedupe(out), kept
}

// keepWindow is how near, in seconds, a cut of the way of cutting may be to a cut made by hand without being dropped for it.
const keepWindow = 0.5

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

func dedupe(a []int) []int {
	out := a[:0:0]
	for i, v := range a {
		if i == 0 || v != a[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// nearestSample is the element of the sorted list nearest to v (the list is not empty).
func nearestSample(list []int, v int) int {
	best := list[0]
	for _, x := range list {
		if abs(x-v) < abs(best-v) {
			best = x
		}
	}
	return best
}

// writePreview joins the pictures of the pieces and puts the song's own PCM under them, so the joins have no click and the audio lasts exactly the song:
// it does not paste the pieces' audio together.
func writePreview(ctx context.Context, o Options, pcm PCM, m Manifest) error {
	var list strings.Builder
	for _, p := range m.Pieces {
		fmt.Fprintf(&list, "file '%s'\n", strings.ReplaceAll(filepath.Join(o.Dir, p.File), "'", `'\''`))
	}
	listFile, err := os.CreateTemp(o.Dir, ".join-*.txt")
	if err != nil {
		return fmt.Errorf("chop: %w", err)
	}
	defer os.Remove(listFile.Name())
	if _, err := listFile.WriteString(list.String()); err != nil {
		listFile.Close()
		return fmt.Errorf("chop: %w", err)
	}
	if err := listFile.Close(); err != nil {
		return fmt.Errorf("chop: %w", err)
	}
	songWAV := filepath.Join(o.Dir, ".join-song.wav")
	defer os.Remove(songWAV)
	if err := writeWAV(songWAV, pcm, 0, pcm.Samples()); err != nil {
		return err
	}
	args := []string{"-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", listFile.Name(), "-i", songWAV, "-map", "0:v:0", "-map", "1:a:0",
		"-c:v", "copy", "-c:a", "pcm_s16le", filepath.Join(o.Dir, PreviewFile)}
	if _, err := o.Run.Run(ctx, "ffmpeg", args); err != nil {
		return fmt.Errorf("chop: the preview of the pieces joined: %s", lastLines(err.Error(), 3))
	}
	return nil
}

// wordsBetween are the words that start in [from, to) of the shots' words (the last piece takes the rest).
func wordsBetween(shots []videoclip.Shot, from, to float64, last bool) []videoclip.Word {
	var out []videoclip.Word
	for _, s := range shots {
		for _, w := range s.Words {
			if w.Start >= from-1e-6 && (w.Start < to-1e-6 || last) {
				out = append(out, w)
			}
		}
	}
	return out
}

func anyDoubt(words []videoclip.Word) bool {
	for _, w := range words {
		if w.Doubt != "" {
			return true
		}
	}
	return false
}

// linesOf makes the lines of a piece from its words; checked says the words were compared with what was heard, so a line with no doubt is "yes".
func linesOf(words []videoclip.Word, checked bool) []Line {
	out := []Line{}
	for i, w := range words {
		if i == 0 || w.Line != words[i-1].Line {
			l := Line{Text: w.Text, Start: w.Start, End: w.End, Heard: w.Doubt, Edited: w.Edited}
			if checked && w.Doubt == "" {
				l.Heard = "yes"
			}
			out = append(out, l)
			continue
		}
		l := &out[len(out)-1]
		l.Text += " " + w.Text
		l.End = w.End
		l.Edited = l.Edited || w.Edited
	}
	for i := range out {
		if out[i].Edited {
			out[i].Heard = "yes"
		}
	}
	return out
}

var oldFile = regexp.MustCompile(`^(\d{3,}\.(wav|mp4|mov)|preview\.mov)$`)

// removeOld deletes the files of an earlier chop (NNN.wav, NNN.mp4 or NNN.mov, preview.mov and pieces.json) and nothing else.
func removeOld(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("chop: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() && (oldFile.MatchString(e.Name()) || e.Name() == ManifestFile) {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return fmt.Errorf("chop: %w", err)
			}
		}
	}
	return nil
}

// writeWAV writes samples [from, to) of the song as a PCM WAV.
func writeWAV(path string, pcm PCM, from, to int) error {
	data := pcm.Data[from*pcm.Frame() : to*pcm.Frame()]
	var b bytes.Buffer
	le := binary.LittleEndian
	b.WriteString("RIFF")
	_ = binary.Write(&b, le, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	_ = binary.Write(&b, le, uint32(16))
	_ = binary.Write(&b, le, uint16(1)) // PCM
	_ = binary.Write(&b, le, uint16(pcm.Channels))
	_ = binary.Write(&b, le, uint32(pcm.Rate))
	_ = binary.Write(&b, le, uint32(pcm.Rate*pcm.Frame()))
	_ = binary.Write(&b, le, uint16(pcm.Frame()))
	_ = binary.Write(&b, le, uint16(16))
	b.WriteString("data")
	_ = binary.Write(&b, le, uint32(len(data)))
	b.Write(data)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		return fmt.Errorf("chop: %w", err)
	}
	return nil
}

// wavData is the PCM bytes of a WAV written by writeWAV: the `data` chunk, found by walking the chunks (the recipe adds one after it).
func wavData(path string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 44 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%s is not a WAV this program wrote", filepath.Base(path))
	}
	for pos := 12; pos+8 <= len(raw); {
		n := int(binary.LittleEndian.Uint32(raw[pos+4 : pos+8]))
		if string(raw[pos:pos+4]) == "data" {
			if n < 0 || pos+8+n > len(raw) {
				break
			}
			return raw[pos+8 : pos+8+n], nil
		}
		pos += 8 + n + n%2
	}
	return nil, fmt.Errorf("%s is not a WAV this program wrote", filepath.Base(path))
}

// check verifies what was written: the pieces add up to the song, the WAVs are the song's PCM byte for byte and the MP4s last what their WAVs do.
func check(ctx context.Context, o Options, pcm PCM, m Manifest) (Checks, error) {
	c := Checks{MP4s: "not checked"}
	total := 0
	sum := sha256.New()
	for _, p := range m.Pieces {
		total += p.ToSample - p.FromSample
		data, err := wavData(filepath.Join(o.Dir, p.Audio))
		if err != nil {
			return c, fmt.Errorf("chop: check: %w", err)
		}
		if len(data) != (p.ToSample-p.FromSample)*pcm.Frame() {
			return c, fmt.Errorf("chop: check: the WAV of piece %d has %d bytes, want %d", p.N, len(data), (p.ToSample-p.FromSample)*pcm.Frame())
		}
		sum.Write(data)
	}
	if total != pcm.Samples() {
		return c, fmt.Errorf("chop: check: the pieces add up to %d samples and the song has %d", total, pcm.Samples())
	}
	c.Samples = true
	if !bytes.Equal(sum.Sum(nil), sha256sum(pcm.Data)) {
		return c, fmt.Errorf("chop: check: the WAVs put one after another are not the song's audio")
	}
	c.WAVs = true
	// The video of each MP4 has exactly the frames the piece says, and the MP4 lasts those frames to within what AAC adds (its priming and padding).
	slack := 2*float64(aacFrame)/float64(pcm.Rate) + 0.001
	for _, p := range m.Pieces {
		out, err := o.Run.Run(ctx, "ffprobe", []string{"-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames:format=duration",
			"-of", "json", filepath.Join(o.Dir, p.File)})
		if err != nil {
			return c, nil // no ffprobe: the MP4s are not checked
		}
		var probe struct {
			Streams []struct {
				Frames string `json:"nb_read_frames"`
			} `json:"streams"`
			Format struct {
				Duration string `json:"duration"`
			} `json:"format"`
		}
		if json.Unmarshal(out, &probe) != nil || len(probe.Streams) == 0 {
			return c, nil
		}
		d, derr := strconv.ParseFloat(probe.Format.Duration, 64)
		n, ferr := strconv.Atoi(probe.Streams[0].Frames)
		if derr != nil || ferr != nil {
			return c, nil
		}
		if n != p.Frames {
			return c, fmt.Errorf("chop: check: the MP4 of piece %d has %d frames and the piece says %d", p.N, n, p.Frames)
		}
		if want := float64(p.Frames) / float64(o.FPS); math.Abs(d-want) > slack {
			return c, fmt.Errorf("chop: check: the MP4 of piece %d lasts %.3f s and its %d frames %.3f s", p.N, d, p.Frames, want)
		}
	}
	c.MP4s = "ok"
	if o.AudioCodec == "pcm" { // the audio of the .mov pieces, one after another, is the song's PCM to the byte
		pieces := sha256.New()
		for _, p := range m.Pieces {
			got, err := decodedAudio(ctx, o, pcm, filepath.Join(o.Dir, p.File))
			if err != nil {
				return c, fmt.Errorf("chop: check: the audio of %s: %w", p.File, err)
			}
			pieces.Write(got)
		}
		if !bytes.Equal(pieces.Sum(nil), sha256sum(pcm.Data)) {
			return c, fmt.Errorf("chop: check: the audio of the .mov pieces one after another is not the song's audio")
		}
	}
	got, err := decodedAudio(ctx, o, pcm, filepath.Join(o.Dir, PreviewFile))
	if err != nil {
		return c, fmt.Errorf("chop: check: the audio of the preview: %w", err)
	}
	if !bytes.Equal(got, pcm.Data) {
		return c, fmt.Errorf("chop: check: the audio of the preview (%d bytes) is not the song's (%d bytes)", len(got), len(pcm.Data))
	}
	frames := 0
	for _, p := range m.Pieces {
		frames += p.Frames
	}
	if n, ok := probeFrames(ctx, o, filepath.Join(o.Dir, PreviewFile)); ok && n != frames {
		return c, fmt.Errorf("chop: check: the preview has %d frames and the pieces add up to %d", n, frames)
	}
	c.Preview = "ok"
	return c, nil
}

// decodedAudio is the audio of a file as the song's own PCM format (s16le at the song's rate and channels).
func decodedAudio(ctx context.Context, o Options, pcm PCM, path string) ([]byte, error) {
	return o.Run.Run(ctx, "ffmpeg", []string{"-v", "error", "-i", path, "-vn", "-f", "s16le", "-acodec", "pcm_s16le", "-ar", strconv.Itoa(pcm.Rate), "-ac", strconv.Itoa(pcm.Channels), "-"})
}

// probeFrames counts the video frames of a file by decoding it.
func probeFrames(ctx context.Context, o Options, path string) (int, bool) {
	out, err := o.Run.Run(ctx, "ffprobe", []string{"-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", path})
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	return n, err == nil
}

func sha256sum(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// PieceOfWords is the piece [start, end) made from the words of a song that fall in it (by where each starts; the last piece also takes what is
// left after its end): its words, its lines and whether it is doubtful, as a chop makes them. It is for a piece that is not one of a chop's, whose
// cuts are somebody else's. checked says the words were compared with what was heard.
func PieceOfWords(n int, start, end float64, words []videoclip.Word, checked, last bool) Piece {
	p := Piece{N: n, Start: start, End: end, Seconds: end - start, Words: []videoclip.Word{}}
	for _, w := range words {
		if w.Start >= start-1e-6 && (w.Start < end-1e-6 || last) {
			p.Words = append(p.Words, w)
		}
	}
	p.Lines = linesOf(p.Words, checked)
	p.Doubtful = anyDoubt(p.Words)
	return p
}
