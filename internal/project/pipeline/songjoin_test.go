package pipeline

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	mprobe "veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/video/assemble"
)

// The video of a chopped song is the pieces joined and the song put under them: it must last the song to the frame and the song must be the only thing heard.
func TestTheJoinedPiecesLastTheSongToTheFrameAndOnlyTheSongIsHeard(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " is not installed")
		}
	}
	chdirTemp(t)
	for _, d := range []string{"tmp", "out", "sources"} {
		os.MkdirAll(d, 0o755)
	}
	const fps = 25
	frames := []int{47, 61, 33} // pieces of whole frames that do not add up to a round number of seconds
	total := 0
	var clips []string
	for i, n := range frames {
		total += n
		name := "tmp/p" + strconv.Itoa(i) + ".mp4"
		secs := strconv.FormatFloat(float64(n)/fps, 'f', 6, 64)
		// a clip as the generated ones are: a picture and a silent track of the same length
		if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=gray:s=320x180:r=25", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo",
			"-frames:v", strconv.Itoa(n), "-t", secs, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", name).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		clips = append(clips, filepath.Base(name)) // the list is read from its own folder
	}
	song := float64(total) / fps
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "sine=f=440:r=48000:d="+strconv.FormatFloat(song, 'f', 6, 64), "sources/song.wav").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	list, err := assemble.WriteConcatList("tmp", clips)
	if err != nil {
		t.Fatal(err)
	}
	_ = list
	list = "tmp/concat_list.txt"
	exec2 := runner.NewExecRunner()
	r := assembleRunnerAdapter{r: exec2}
	// the song is a 48 kHz file and the clips are 44.1 kHz: the mix keeps the song's rate, as mixBGM asks for it
	hz, err := mprobe.SampleRate(context.Background(), exec2, "sources/song.wav")
	if err != nil || hz != 48000 {
		t.Fatalf("the song's rate: %d %v", hz, err)
	}
	if stderr, err := assemble.ConcatClips(context.Background(), r, list, "tmp/joined.mp4"); err != nil {
		t.Fatalf("%v %s", err, stderr)
	}
	if stderr, err := assemble.MixMusic(context.Background(), r, "tmp/joined.mp4", "sources/song.wav", "out/v.mp4",
		assemble.MixOptions{Volume: 1, Fade: 0, Ducking: false, Duration: song, SampleRate: hz}); err != nil {
		t.Fatalf("%v %s", err, stderr)
	}
	// DUMP_VIDEOS_DIR keeps the joined video and its pieces for looking at them (the shared folder); a normal run leaves nothing behind
	if dir := os.Getenv("DUMP_VIDEOS_DIR"); dir != "" {
		os.MkdirAll(dir, 0o755)
		for _, f := range append([]string{"out/v.mp4", "tmp/joined.mp4", "sources/song.wav"}, "tmp/p0.mp4", "tmp/p1.mp4", "tmp/p2.mp4") {
			if out, err := exec.Command("cp", f, filepath.Join(dir, filepath.Base(f))).CombinedOutput(); err != nil {
				t.Errorf("%v: %s", err, out)
			}
		}
	}
	probe := func(sel, entry string) float64 {
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", sel, "-show_entries", entry, "-of", "csv=p=0", "out/v.mp4").Output()
		if err != nil {
			t.Fatal(err)
		}
		d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
		return d
	}
	frame := 1.0 / fps
	for _, c := range []struct{ name, sel, entry string }{{"video", "v:0", "stream=duration"}, {"audio", "a:0", "stream=duration"}} {
		if d := probe(c.sel, c.entry); d < song-frame || d > song+frame {
			t.Errorf("the %s lasts %.3f s, the song lasts %.3f s", c.name, d, song)
		}
	}
	if out, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "a", "-show_entries", "stream=index", "-of", "csv=p=0", "out/v.mp4").Output(); len(strings.Fields(string(out))) != 1 {
		t.Errorf("the video has audio streams %q, it must have only the song's", out)
	}
	if rate := probe("a:0", "stream=sample_rate"); rate != 48000 {
		t.Errorf("the audio of the video is at %v Hz, the song's own rate is 48000", rate)
	}
	if n := probe("v:0", "stream=nb_frames"); int(n) != total {
		t.Errorf("the video has %v frames, the pieces add up to %d", n, total)
	}
}
