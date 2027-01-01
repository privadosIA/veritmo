package videoclip

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func sung() []LyricsPiece {
	return []LyricsPiece{
		{Mode: LyricsKaraoke, Start: 0, End: 4, Words: []Word{
			{Text: "hello", Start: 0.5, End: 1.0, Line: 0}, {Text: "bright", Start: 1.37, End: 1.9, Line: 0}, {Text: "world", Start: 2.04, End: 2.6, Line: 0},
		}},
		{Mode: LyricsNone, Start: 4, End: 8, Words: []Word{{Text: "hidden", Start: 4.5, End: 5.0, Line: 1}}},
		{Mode: LyricsSubtitle, Start: 8, End: 12, Words: []Word{
			{Text: "second", Start: 8.2, End: 8.6, Line: 2}, {Text: "line", Start: 8.7, End: 9.1, Line: 2},
			{Text: "third", Start: 10.0, End: 10.5, Line: 3},
		}},
	}
}

func TestASSDrawsOnlyThePiecesThatAskForText(t *testing.T) {
	out := ASS(sung(), LyricsStyle{Width: 1280, Height: 720})
	if strings.Contains(out, "hidden") {
		t.Errorf("a piece set to none shows text:\n%s", out)
	}
	if n := strings.Count(out, "Dialogue:"); n != 3 {
		t.Errorf("%d dialogues, want 3 (one karaoke line, two subtitle lines):\n%s", n, out)
	}
	if !strings.Contains(out, "second line") || !strings.Contains(out, "third") || !strings.Contains(out, "PlayResX: 1280") {
		t.Errorf("subtitles:\n%s", out)
	}
	// a line stays a moment after its last word, never past the next line or the end of its piece
	if !strings.Contains(out, "Dialogue: 0,0:00:08.20,0:00:09.45,") || !strings.Contains(out, "Dialogue: 0,0:00:10.00,0:00:10.85,") {
		t.Errorf("times of the subtitles:\n%s", out)
	}
	if got := ASS(nil, LyricsStyle{}); strings.Contains(got, "Dialogue:") {
		t.Error("no pieces, text anyway")
	}
}

var kTag = regexp.MustCompile(`\{\\k(\d+)\}([^{]*)`)

func TestKaraokeTagsLightEachWordOnItsOwnTime(t *testing.T) {
	out := ASS(sung()[:1], LyricsStyle{})
	var line string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "Dialogue:") {
			line = l
		}
	}
	tags := kTag.FindAllStringSubmatch(line, -1)
	if len(tags) != 3 {
		t.Fatalf("%q", line)
	}
	// the word is lit when its slot starts: the slots add up from the line's start (the first word's)
	want := []struct {
		word string
		at   float64
	}{{"hello", 0.5}, {"bright", 1.37}, {"world", 2.04}}
	at := 0.5
	for i, m := range tags {
		cs, _ := strconv.Atoi(m[1])
		if strings.TrimSpace(m[2]) != want[i].word || math.Abs(at-want[i].at) > 0.0101 {
			t.Errorf("word %d %q is lit at %.3f, want %q at %.3f", i, m[2], at, want[i].word, want[i].at)
		}
		at += float64(cs) / 100
	}
	if strings.Contains(out, "{\\k-") {
		t.Error("a negative duration")
	}
}

func TestASSTextCannotInjectTags(t *testing.T) {
	out := ASS([]LyricsPiece{{Mode: LyricsSubtitle, Start: 0, End: 2, Words: []Word{{Text: `{\fs200}boo\N`, Start: 0, End: 1, Line: 0}}}}, LyricsStyle{})
	if strings.Contains(out, `{\fs200}`) || strings.Contains(out, `\N`) {
		t.Errorf("%s", out)
	}
}

// pixels renders the ASS over black and gives the number of pixels near a colour in the frame at t.
func litPixels(t *testing.T, ass string, at float64, r, g, b int) int {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "l.ass")
	if err := os.WriteFile(f, []byte(ass), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=640x360:r=25:d=6", "-vf", "ass="+f, "-ss", strconv.FormatFloat(at, 'f', 3, 64),
		"-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "-")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil || len(raw) != 640*360*3 {
		t.Fatalf("ffmpeg: %v %s (%d bytes)", err, stderr.String(), len(raw))
	}
	n := 0
	for i := 0; i < len(raw); i += 3 {
		if abs(int(raw[i])-r) < 40 && abs(int(raw[i+1])-g) < 40 && abs(int(raw[i+2])-b) < 40 {
			n++
		}
	}
	return n
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// libass really lights the word at its time: the picture a frame before has it unlit and the one a frame after has it lit.
func TestKaraokeIsLitByLibassWithinAFrameOfTheWord(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if out, _ := exec.Command("ffmpeg", "-hide_banner", "-filters").Output(); !strings.Contains(string(out), " ass ") {
		t.Skip("this ffmpeg has no libass (the ass filter), as the one of Homebrew: the karaoke cannot be lit with it")
	}
	style := LyricsStyle{Width: 640, Height: 360, Lit: "#ff0000", Unlit: "#00ff00"}
	ass := ASS(sung()[:1], style)
	probe := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=64x36:d=0.1", "-vf", "ass=/dev/null", "-frames:v", "1", "-f", "null", "-")
	_ = probe
	const frame = 0.04
	var litBefore, litAfter [3]int
	for i, at := range []float64{0.5, 1.37, 2.04} {
		litBefore[i] = litPixels(t, ass, at-frame, 255, 0, 0)
		litAfter[i] = litPixels(t, ass, at+frame, 255, 0, 0)
	}
	// word 1 is lit by 0.54 and not by 0.46 (the line starts at 0.5, so before it there is nothing at all)
	if litBefore[0] != 0 || litAfter[0] == 0 {
		t.Errorf("first word: %d lit pixels a frame before and %d a frame after", litBefore[0], litAfter[0])
	}
	// each next word adds lit pixels between the frame before its time and the frame after
	if litAfter[1] <= litBefore[1] || litAfter[2] <= litBefore[2] {
		t.Errorf("lit pixels before/after: %v / %v", litBefore, litAfter)
	}
	// and a frame before the second word is still the same as long after the first: the second is not lit early
	if litBefore[1] != litAfter[0] && abs(litBefore[1]-litAfter[0]) > litAfter[0]/50 {
		t.Errorf("the second word was lit early: %d lit pixels before its time, %d with only the first word lit", litBefore[1], litAfter[0])
	}
}
