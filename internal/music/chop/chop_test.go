package chop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/recipe"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " is not installed")
		}
	}
}

// songFile makes a stereo 44.1 kHz song of the given length: a tone that changes pitch every few seconds, with a beat every half second.
func songFile(t *testing.T, seconds float64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "song.wav")
	expr := fmt.Sprintf("sine=frequency=220:sample_rate=44100:duration=%v", seconds)
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", expr, "-af", "tremolo=f=2:d=0.7", "-ac", "2", path).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return path
}

// heardTiming is a 40 s song with a line of four words every 5 s from 2 s on, beats every half second.
func heardTiming(total float64) *videoclip.Timing {
	t := &videoclip.Timing{Sections: []videoclip.Span{{Tag: "Verse", Start: 0, End: total / 2}, {Tag: "Chorus", Start: total / 2, End: total}}}
	for b := 0.0; b < total; b += 0.5 {
		t.Beats = append(t.Beats, b)
	}
	for l := 0; 2+float64(l)*5+2 < total; l++ {
		at := 2 + float64(l)*5
		for i := 0; i < 4; i++ {
			t.Words = append(t.Words, videoclip.Word{Text: fmt.Sprintf("l%dw%d", l, i), Start: at + float64(i)*0.5, End: at + float64(i)*0.5 + 0.4, Line: l})
		}
	}
	return t
}

func readPieces(t *testing.T, dir string) Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// decodeWAV reads a WAV with ffmpeg, not with this package's own reader, so the check does not trust the code it checks.
func decodeS16(t *testing.T, path string, channels int) []byte {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-f", "s16le", "-acodec", "pcm_s16le", "-ar", "44100", "-ac", strconv.Itoa(channels), "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestChopWritesPiecesThatRebuildTheSong(t *testing.T) {
	needFFmpeg(t)
	song := songFile(t, 40)
	dir := filepath.Join(t.TempDir(), "pieces")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Cut.By != "song_map" || len(m.Pieces) < 5 || !m.Checks.Samples || !m.Checks.WAVs || m.Checks.MP4s != "ok" {
		t.Fatalf("manifest: %+v", m)
	}
	if got := readPieces(t, dir); len(got.Pieces) != len(m.Pieces) || got.Rate != 44100 || got.Channels != 2 || got.Size != "320x180" || got.FPS != 25 {
		t.Fatalf("pieces.json: %+v", got)
	}

	// the WAVs one after another are the song's audio, byte for byte (checked with ffmpeg's own decoding)
	want := decodeS16(t, song, 2)
	var joined []byte
	prev := 0
	for i, p := range m.Pieces {
		if p.FromSample != prev || p.ToSample <= p.FromSample {
			t.Fatalf("piece %d runs from %d to %d after %d: a gap or an overlap", p.N, p.FromSample, p.ToSample, prev)
		}
		// every cut is on a frame boundary (44100/25 = 1764 samples), and a piece is a whole number of frames
		if p.FromSample%1764 != 0 || (i < len(m.Pieces)-1 && p.ToSample%1764 != 0) || (i < len(m.Pieces)-1 && p.Frames*1764 != p.ToSample-p.FromSample) {
			t.Errorf("piece %d (%d-%d) is not on the frame grid: %d frames", p.N, p.FromSample, p.ToSample, p.Frames)
		}
		prev = p.ToSample
		joined = append(joined, decodeS16(t, filepath.Join(dir, p.Audio), 2)...)
		if p.File != fmt.Sprintf("%03d.mp4", i+1) || p.Audio != fmt.Sprintf("%03d.wav", i+1) {
			t.Errorf("file names: %s %s", p.File, p.Audio)
		}
		// limits of the user (4 to 8 s by default) and the cut at a line
		if p.Seconds > 8+1e-6 || (p.Seconds < 4-1e-6 && i < len(m.Pieces)-1) {
			t.Errorf("piece %d lasts %.2f s", p.N, p.Seconds)
		}
		if i > 0 && len(p.Words) > 0 && p.Cut == "line" && math.Abs(p.Words[0].Start-p.Start) > 0.16 {
			t.Errorf("piece %d starts at %.3f and its first word at %.3f", p.N, p.Start, p.Words[0].Start)
		}
	}
	if prev != m.Samples || !bytes.Equal(joined, want) {
		t.Fatalf("the WAVs (%d bytes) are not the song (%d bytes)", len(joined), len(want))
	}

	// every MP4 is black, lasts its audio, and plays (a frame can be decoded)
	for _, p := range m.Pieces {
		path := filepath.Join(dir, p.File)
		out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
		if err != nil {
			t.Fatal(err)
		}
		d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		if math.Abs(d-float64(p.Frames)/25) > 2*1024.0/44100+0.001 {
			t.Errorf("%s lasts %.4f, its %d frames %.4f", p.File, d, p.Frames, float64(p.Frames)/25)
		}
		if got := videoFrames(t, path); got != p.Frames {
			t.Errorf("%s has %d video frames, pieces.json says %d", p.File, got, p.Frames)
		}
		frame, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "gray", "-").Output()
		if err != nil || len(frame) != 320*180 {
			t.Fatalf("%s: %v %d bytes", p.File, err, len(frame))
		}
		for _, v := range frame {
			if v > 20 { // black in limited range is 16
				t.Fatalf("%s is not black (%d)", p.File, v)
			}
		}
		if sizeOf(t, path) == 0 {
			t.Errorf("%s is empty", p.File)
		}
	}

	// every word is in exactly one piece and the lines are made from them
	words := 0
	for _, p := range m.Pieces {
		words += len(p.Words)
		for _, l := range p.Lines {
			if l.Text == "" || l.End < l.Start {
				t.Errorf("piece %d line %+v", p.N, l)
			}
		}
	}
	if words != len(heardTiming(40).Words) {
		t.Errorf("%d words in the pieces, %d in the song", words, len(heardTiming(40).Words))
	}
}

func sizeOf(t *testing.T, path string) int64 {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size()
}

func TestChopWithoutWordsCutsOnBeatsAndSaysSo(t *testing.T) {
	needFFmpeg(t)
	dir := filepath.Join(t.TempDir(), "p")
	m, err := Chop(context.Background(), Options{Audio: songFile(t, 30), Dir: dir, Run: runner.NewExecRunner(), Size: "160x90", FPS: 5})
	if err != nil {
		t.Fatal(err)
	}
	if m.Cut.By != "beats" || len(m.Cut.Notes) == 0 || !strings.Contains(strings.Join(m.Cut.Notes, " "), "hear the words") || !m.Checks.WAVs {
		t.Fatalf("cut: %+v checks: %+v", m.Cut, m.Checks)
	}
	for i, p := range m.Pieces {
		if p.Seconds > 8+1e-6 || (p.Seconds < 4-1e-6 && i < len(m.Pieces)-1) || len(p.Words) != 0 {
			t.Errorf("piece %d: %+v", p.N, p)
		}
	}
}

func TestChopLimitsOfTheUserAndATinySong(t *testing.T) {
	needFFmpeg(t)
	m, err := Chop(context.Background(), Options{Audio: songFile(t, 30), Dir: t.TempDir(), Timing: heardTiming(30), Min: 3, Max: 5, Run: runner.NewExecRunner(), Size: "160x90", FPS: 5})
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range m.Pieces {
		if p.Seconds > 5+1e-6 || (p.Seconds < 3-1e-6 && i < len(m.Pieces)-1) {
			t.Errorf("3 to 5: piece %d lasts %.2f", p.N, p.Seconds)
		}
	}
	m, err = Chop(context.Background(), Options{Audio: songFile(t, 2.5), Dir: t.TempDir(), Run: runner.NewExecRunner(), Size: "160x90", FPS: 5})
	if err != nil || len(m.Pieces) != 1 || m.Pieces[0].ToSample != m.Samples {
		t.Fatalf("a song shorter than the minimum is one piece: %+v %v", m, err)
	}
}

func TestChopReplacesItsOwnFilesAndNothingElse(t *testing.T) {
	needFFmpeg(t)
	dir := t.TempDir()
	keep := filepath.Join(dir, "notes.txt")
	os.WriteFile(keep, []byte("mine"), 0o644)
	stale := filepath.Join(dir, "099.mp4")
	os.WriteFile(stale, []byte("old"), 0o644)
	if _, err := Chop(context.Background(), Options{Audio: songFile(t, 12), Dir: dir, Run: runner.NewExecRunner(), Size: "160x90", FPS: 5}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "mine" {
		t.Error("a file that is not a piece was touched")
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("a piece of an earlier chop stayed")
	}
}

func TestChopRefusesWhatCannotBeDone(t *testing.T) {
	run := runner.NewExecRunner()
	for name, o := range map[string]Options{
		"no song":        {Dir: "x", Run: run},
		"no folder":      {Audio: "x", Run: run},
		"no runner":      {Audio: "x", Dir: "y"},
		"odd size":       {Audio: "x", Dir: "y", Run: run, Size: "321x180"},
		"bad size":       {Audio: "x", Dir: "y", Run: run, Size: "big"},
		"bad frame rate": {Audio: "x", Dir: "y", Run: run, FPS: 500},
	} {
		if _, err := Chop(context.Background(), o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	needFFmpeg(t)
	if _, err := Chop(context.Background(), Options{Audio: filepath.Join(t.TempDir(), "missing.mp3"), Dir: t.TempDir(), Run: run}); err == nil {
		t.Error("a missing song")
	}
}

// videoFrames counts the frames of the video of an MP4 by decoding it.
func videoFrames(t *testing.T, path string) int {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-count_frames", "-select_streams", "v:0", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("frames of %s: %q", path, out)
	}
	return n
}

func TestFrameGridMovesCutsToFrameBoundariesNeverAfterTheirWord(t *testing.T) {
	const rate, fps = 48000, 25 // a frame is 1920 samples (40 ms)
	at := func(sec float64) int { return int(math.Round(sec * rate)) }
	total := at(80)
	for _, tc := range []struct {
		name string
		cut  float64
		word float64 // start of a word, or -1
		want float64
	}{
		{"on a boundary stays", 12.0, -1, 12.0},
		{"nearest boundary below", 12.01, -1, 12.0},
		{"nearest boundary above", 12.03, -1, 12.04},
		{"a tie goes up when no word is in the way", 5.66, -1, 5.68},
		{"a tie goes down when a word starts at the cut", 5.66, 5.66, 5.64},
		{"23.02 with its word goes to 23.00", 23.02, 23.02, 23.00},
		{"23.02 with no word goes to 23.04", 23.02, -1, 23.04},
		{"a word after the nearest boundary does not matter", 12.03, 12.05, 12.04},
		{"a word between the cut and the boundary moves it before", 12.03, 12.035, 12.00},
	} {
		var words []int
		if tc.word >= 0 {
			words = []int{at(tc.word)}
		}
		got := FrameGrid([]int{0, at(tc.cut), total}, rate, fps, words)
		if len(got) != 3 || got[0] != 0 || got[2] != total || got[1] != at(tc.want) {
			t.Errorf("%s: cut %.3f -> %v, want %d (%.3f)", tc.name, tc.cut, got, at(tc.want), tc.want)
		}
		if got[1] > at(tc.cut) && tc.word >= 0 && got[1] > at(tc.word) {
			t.Errorf("%s: the cut %d is after its word %d", tc.name, got[1], at(tc.word))
		}
	}
	// two cuts less than a frame apart collapse into one; the result is strictly increasing
	got := FrameGrid([]int{0, at(10.001), at(10.005), at(20), total}, rate, fps, nil)
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatalf("not increasing: %v", got)
		}
	}
	if len(got) != 4 {
		t.Errorf("cuts 10.001 and 10.005 should become one: %v", got)
	}
	// 44.1 kHz at 24 fps: a frame is 1837.5 samples, the boundaries are the nearest samples
	g := FrameGrid([]int{0, 44100*10 + 700, 44100 * 30}, 44100, 24, nil)
	if g[1] != 441000+1838 && g[1] != 441000 && g[1] != 441000+1837 {
		t.Errorf("44.1 kHz/24 fps: %v", g)
	}
}

func TestFramesOfLastPieceCoverItsAudio(t *testing.T) {
	if got := framesOf(48000*80, 48000, 25, true); got != 2000 {
		t.Errorf("80 s: %d", got)
	}
	if got := framesOf(48000*80+1, 48000, 25, true); got != 2001 {
		t.Errorf("one sample more: %d", got)
	}
	if got := framesOf(1920*7, 48000, 25, false); got != 7 {
		t.Errorf("7 frames: %d", got)
	}
}

// The pieces joined with ffmpeg's concat (copying the streams) have a video and an audio of the same length, and the video has the sum of the frames.
func TestChoppedMP4sJoinedHaveVideoAndAudioOfTheSameLength(t *testing.T) {
	needFFmpeg(t)
	song := songFile(t, 40)
	dir := filepath.Join(t.TempDir(), "pieces")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180"})
	if err != nil {
		t.Fatal(err)
	}
	var list strings.Builder
	frames := 0
	for _, p := range m.Pieces {
		fmt.Fprintf(&list, "file '%s'\n", filepath.Join(dir, p.File))
		frames += p.Frames
	}
	lst := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(lst, []byte(list.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	joined := filepath.Join(t.TempDir(), "joined.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", lst, "-c", "copy", joined).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if got := videoFrames(t, joined); got != frames {
		t.Errorf("the joined video has %d frames, the pieces add up to %d", got, frames)
	}
	dur := func(stream string) float64 {
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", stream, "-show_entries", "stream=duration", "-of", "csv=p=0", joined).Output()
		if err != nil {
			t.Fatal(err)
		}
		d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		return d
	}
	v, a := dur("v:0"), dur("a:0")
	if math.Abs(v-float64(frames)/25) > 0.001 {
		t.Errorf("video lasts %.4f s, %d frames are %.4f s", v, frames, float64(frames)/25)
	}
	// the audio carries the AAC priming of the first piece once (about 23 ms), not a bit more for every piece: it stays within a frame of the video
	if math.Abs(a-v) > 1.0/25 {
		t.Errorf("the joined audio lasts %.4f s and the video %.4f s", a, v)
	}
	t.Logf("joined: video %.4f s, audio %.4f s, song %.4f s", v, a, m.Seconds)
}

// With the audio "pcm" the pieces are NNN.mov with uncompressed audio: pasted one after another with ffmpeg's concat (copying the streams) they play
// the song to the sample.
func TestChopPCMPiecesPastedGiveTheSongToTheSample(t *testing.T) {
	needFFmpeg(t)
	song := songFile(t, 40)
	dir := filepath.Join(t.TempDir(), "pieces")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180", AudioCodec: "pcm"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Container != "mov" || m.AudioCodec != "pcm_s16le" || m.Preview != PreviewFile || m.Checks.Preview != "ok" || m.Checks.MP4s != "ok" {
		t.Fatalf("manifest: %+v", m)
	}
	if got := readPieces(t, dir); got.Container != "mov" || got.AudioCodec != "pcm_s16le" || got.Preview != PreviewFile {
		t.Fatalf("pieces.json: %+v", got)
	}
	var list strings.Builder
	for i, p := range m.Pieces {
		if p.File != fmt.Sprintf("%03d.mov", i+1) {
			t.Errorf("piece file %s", p.File)
		}
		fmt.Fprintf(&list, "file '%s'\n", filepath.Join(dir, p.File))
	}
	lst := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(lst, []byte(list.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	joined := filepath.Join(t.TempDir(), "joined.mov")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", lst, "-c", "copy", joined).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if got, want := decodeS16(t, joined, 2), decodeS16(t, song, 2); !bytes.Equal(got, want) {
		t.Errorf("the pasted .mov pieces play %d bytes, the song is %d bytes", len(got), len(want))
	}
	// the preview too: the song's own audio over the joined pictures, and nothing else of the previous chop is left
	if got, want := decodeS16(t, filepath.Join(dir, PreviewFile), 2), decodeS16(t, song, 2); !bytes.Equal(got, want) {
		t.Errorf("the preview plays %d bytes, the song is %d bytes", len(got), len(want))
	}
	m2, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180"})
	if err != nil {
		t.Fatal(err)
	}
	if m2.Container != "mp4" || m2.AudioCodec != "aac" {
		t.Errorf("the default is mp4 with aac: %+v", m2)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, "*.mov")); len(matches) != 1 || filepath.Base(matches[0]) != PreviewFile {
		t.Errorf("the .mov pieces of the earlier chop were not replaced: %v", matches)
	}
}

func TestChopRefusesAnAudioThatIsNeitherAACNorPCM(t *testing.T) {
	o := Options{Audio: "a.wav", Dir: t.TempDir(), Run: runner.NewExecRunner(), AudioCodec: "flac"}
	if err := o.Validate(); err == nil || !strings.Contains(err.Error(), "aac or pcm") {
		t.Errorf("flac: %v", err)
	}
}

// Lines that were not sung as written are not cut at, their pieces are marked and the result names them and how to fix it.
func TestChopMarksThePiecesOverLinesNotSungAsWritten(t *testing.T) {
	needFFmpeg(t)
	song := songFile(t, 40)
	tm := heardTiming(40)
	tm.Checked = true
	for i := range tm.Words {
		if l := tm.Words[i].Line; l == 3 || l == 4 { // 17 s and 22 s
			tm.Words[i].Doubt = videoclip.DoubtMissing
		}
	}
	tm.Onsets = []float64{2, 7, 12, 19.5, 23.5, 27, 32, 37}
	dir := filepath.Join(t.TempDir(), "pieces")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: tm, Run: runner.NewExecRunner(), Size: "320x180"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Cut.NotHeard) != 2 || m.Cut.NotHeard[0].Line != 3 || m.Cut.Onsets == nil || m.Cut.Onsets.Cuts != len(m.Pieces)-1 {
		t.Fatalf("cut: %+v", m.Cut)
	}
	note := strings.Join(m.Cut.Notes, "\n")
	for _, want := range []string{"lines 4 (missing), 5 (missing) were not heard as written", "karaoke off by default", "hear the words again", "move the cuts by hand"} {
		if !strings.Contains(note, want) {
			t.Errorf("the notes do not say %q: %s", want, note)
		}
	}
	doubtful := 0
	for _, p := range m.Pieces {
		touches := p.Start < 24.9 && p.End > 17
		if p.Doubtful != touches {
			t.Errorf("piece %d (%.2f-%.2f): doubtful=%v", p.N, p.Start, p.End, p.Doubtful)
		}
		if p.Doubtful {
			doubtful++
		}
		for _, l := range p.Lines {
			want := "yes"
			if l.Start >= 17 && l.End < 25 {
				want = videoclip.DoubtMissing
			}
			if l.Heard != want {
				t.Errorf("piece %d line %q (%.1f s): heard %q, want %q", p.N, l.Text, l.Start, l.Heard, want)
			}
		}
	}
	if doubtful == 0 {
		t.Error("no piece is marked doubtful")
	}
	raw, _ := os.ReadFile(filepath.Join(dir, ManifestFile))
	if !strings.Contains(string(raw), `"not_heard"`) || !strings.Contains(string(raw), `"voice_onsets"`) || !strings.Contains(string(raw), `"doubtful": true`) {
		t.Error("pieces.json lacks not_heard, voice_onsets or doubtful")
	}
	// a song whose words were never compared says nothing of the kind
	plain, err := Chop(context.Background(), Options{Audio: song, Dir: filepath.Join(t.TempDir(), "plain"), Timing: heardTiming(40), Run: runner.NewExecRunner(), Size: "320x180"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range plain.Pieces {
		for _, l := range p.Lines {
			if p.Doubtful || l.Heard != "" {
				t.Errorf("piece %d: %+v", p.N, p)
			}
		}
	}
	if len(plain.Cut.NotHeard) != 0 || plain.Cut.Onsets != nil {
		t.Errorf("cut: %+v", plain.Cut)
	}
}

func TestASectionIsTheOneOfTheWrittenLinesAPieceCarriesNotTheSongMapsTimes(t *testing.T) {
	tags := []string{"Verse 1", "Verse 1", "Chorus", "Verse 2"}
	w := func(line int) videoclip.Word { return videoclip.Word{Text: "x", Line: line} }
	// "Los barcos regresan despacio" is line 3, written under [Verse 2], whatever the times say
	if got := sectionOfWords([]videoclip.Word{w(3), w(3), w(3)}, tags); got != "Verse 2" {
		t.Errorf("%q", got)
	}
	// a piece with words of two sections takes the one most of them belong to (the first on a tie)
	if got := sectionOfWords([]videoclip.Word{w(1), w(2), w(2)}, tags); got != "Chorus" {
		t.Errorf("%q", got)
	}
	if got := sectionOfWords([]videoclip.Word{w(1), w(2)}, tags); got != "Verse 1" {
		t.Errorf("a tie: %q", got)
	}
	// no words, or lines without a tag: the song map's section stays
	if sectionOfWords(nil, tags) != "" || sectionOfWords([]videoclip.Word{w(9)}, tags) != "" || sectionOfWords([]videoclip.Word{w(1)}, nil) != "" {
		t.Error("a section was made up")
	}
}

func TestChopGivesEveryPieceItsRecipeAndTheLevelNoneGivesNone(t *testing.T) {
	needFFmpeg(t)
	song := songFile(t, 20)
	r := runner.NewExecRunner()
	dir := filepath.Join(t.TempDir(), "pieces")
	m, err := Chop(context.Background(), Options{Audio: song, Dir: dir, Timing: heardTiming(20), Run: r, Size: "160x90", Metadata: "full"})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range m.Pieces {
		for _, name := range []string{p.Audio, p.File} {
			b, err := recipe.ReadFile(context.Background(), r, filepath.Join(dir, name))
			if err != nil || b.Recipe == "" {
				t.Fatalf("%s carries %+v (%v)", name, b, err)
			}
			rec, err := recipe.Parse(b.Recipe)
			if err != nil || rec.Kind != "piece" || len(rec.References) != 1 || rec.References[0].Role != "song" || rec.Project.Piece != strings.TrimSuffix(p.Audio, ".wav") {
				t.Fatalf("%s: %+v (%v)", name, rec, err)
			}
			if strings.Contains(b.Recipe, dir) || strings.Contains(b.Recipe, song) {
				t.Errorf("%s: a path reached the recipe", name)
			}
		}
	}
	dir2 := filepath.Join(t.TempDir(), "pieces")
	m, err = Chop(context.Background(), Options{Audio: song, Dir: dir2, Timing: heardTiming(20), Run: r, Size: "160x90", Metadata: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := recipe.ReadFile(context.Background(), r, filepath.Join(dir2, m.Pieces[0].Audio)); b.Recipe != "" {
		t.Error("level none still wrote a recipe")
	}
}
