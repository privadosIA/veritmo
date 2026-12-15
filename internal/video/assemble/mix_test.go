package assemble

import (
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildMixArgs_CopiesTheVideoAndLoopsTheMusic(t *testing.T) {
	args := BuildMixArgs("tmp/v.mp4", "sources/m.mp3", "out/f.mp4", MixOptions{Volume: 0.3, Fade: 2, Ducking: true, Duration: 30})
	line := strings.Join(args, " ")
	for _, want := range []string{"-i tmp/v.mp4", "-stream_loop -1 -i sources/m.mp3", "-map 0:v", "-map [a]", "-c:v copy", "-c:a aac", "-b:a 192k", "-ar 44100", "-ac 2"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %s", want, line)
		}
	}
	if args[len(args)-1] != "out/f.mp4" {
		t.Fatal("output must be last")
	}
}

func TestTheMixKeepsTheRateItIsToldAndDefaultsTo44100(t *testing.T) {
	args := strings.Join(BuildMixArgs("v.mp4", "m.mp3", "o.mp4", MixOptions{Volume: 1, Duration: 5, SampleRate: 48000}), " ")
	if !strings.Contains(args, "-ar 48000") || !strings.Contains(args, "[1:a]aresample=48000") || !strings.Contains(args, "[0:a]aresample=48000") || strings.Contains(args, "44100") {
		t.Errorf("48 kHz: %s", args)
	}
	for _, ducking := range []bool{false, true} {
		f := MixFilter(MixOptions{Volume: 1, Ducking: ducking, Duration: 5, SampleRate: 48000})
		if strings.Count(f, "aresample=48000") != 2 || strings.Contains(f, "44100") {
			t.Errorf("ducking %v: %s", ducking, f)
		}
	}
	if def := strings.Join(BuildMixArgs("v.mp4", "m.mp3", "o.mp4", MixOptions{Duration: 5}), " "); !strings.Contains(def, "-ar 44100") || !strings.Contains(def, "aresample=44100") {
		t.Errorf("default: %s", def)
	}
	for hz, want := range map[int]bool{44100: true, 48000: true, 96000: true, 11025: false, 0: false, 47999: false} {
		if SupportedRate(hz) != want {
			t.Errorf("SupportedRate(%d) = %v", hz, !want)
		}
	}
}

func TestMixFilter(t *testing.T) {
	f := MixFilter(MixOptions{Volume: 0.3, Fade: 2, Ducking: true, Duration: 30})
	for _, want := range []string{"volume=0.3", "afade=t=in:st=0:d=2", "afade=t=out:st=28:d=2", "sidechaincompress", "asplit=2", "amix=inputs=2:duration=first:normalize=0", "loudnorm=I=-16:TP=-1.5:LRA=11"} {
		if !strings.Contains(f, want) {
			t.Errorf("missing %q in %s", want, f)
		}
	}
	plain := MixFilter(MixOptions{Volume: 0.5, Fade: 0, Ducking: false, Duration: 30})
	if strings.Contains(plain, "sidechaincompress") || strings.Contains(plain, "afade") {
		t.Errorf("no ducking and no fade: %s", plain)
	}
}

func TestMixFilter_AShortVideoNeverFadesLongerThanHalfOfItself(t *testing.T) {
	f := MixFilter(MixOptions{Volume: 0.3, Fade: 2, Duration: 3})
	if !strings.Contains(f, "afade=t=in:st=0:d=1.5") || !strings.Contains(f, "afade=t=out:st=1.5:d=1.5") {
		t.Fatal(f)
	}
}

func TestMixMusic_ReportsTheFailure(t *testing.T) {
	fr := &fakeRunner{err: context.Canceled, stderr: "boom"}
	stderr, err := MixMusic(context.Background(), fr, "v", "m", "o", MixOptions{Duration: 5})
	if err == nil || stderr != "boom" {
		t.Fatalf("%v %q", err, stderr)
	}
}

type execRunner struct{ dir string }

func (e execRunner) Run(ctx context.Context, args []string) (string, string, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	cmd.Dir = e.dir
	out, err := cmd.CombinedOutput()
	return "", string(out), err
}

// TestMixMusic_RealFFmpeg proves the graph is accepted by ffmpeg and yields a
// video with its original duration and one stereo audio stream.
func TestMixMusic_RealFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	r := execRunner{dir: dir}
	gen := func(args ...string) {
		t.Helper()
		if _, e, err := r.Run(context.Background(), args); err != nil {
			t.Fatalf("%v: %s", err, e)
		}
	}
	// 6 s video with a "narration" tone only in the first 2 s, 3 s of music (shorter: must loop).
	gen("-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=6:r=10", "-f", "lavfi", "-i", "sine=f=440:d=2", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-filter_complex", "[2:a][1:a]amix=inputs=2:duration=longest[a]", "-map", "0:v", "-map", "[a]", "-t", "6", "-c:v", "libx264", "-c:a", "aac", "-ar", "44100", "-ac", "2", "v.mp4")
	gen("-y", "-f", "lavfi", "-i", "sine=f=220:d=3", "-ar", "48000", "m.wav")
	for _, ducking := range []bool{true, false} {
		out := filepath.Join(dir, "out.mp4")
		if stderr, err := MixMusic(context.Background(), r, "v.mp4", "m.wav", "out.mp4", MixOptions{Volume: 0.4, Fade: 1, Ducking: ducking, Duration: 6}); err != nil {
			t.Fatalf("ducking=%v: %v\n%s", ducking, err, stderr)
		}
		cmd := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_type,codec_name,channels,sample_rate:format=duration", "-of", "default=nw=1", out)
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, b)
		}
		got := string(b)
		for _, want := range []string{"codec_name=h264", "codec_name=aac", "channels=2", "sample_rate=44100"} {
			if !strings.Contains(got, want) {
				t.Errorf("ducking=%v: missing %s in %s", ducking, want, got)
			}
		}
		if !strings.Contains(got, "duration=6.") && !strings.Contains(got, "duration=5.9") {
			t.Errorf("ducking=%v: the video length must be kept: %s", ducking, got)
		}
	}
}

// TestFitAndRotate_RealFFmpeg proves ffmpeg accepts the fit and the rotation
// graphs and that the clip keeps the configured resolution.
func TestFitAndRotate_RealFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	r := execRunner{dir: dir}
	run := func(args ...string) {
		t.Helper()
		if _, e, err := r.Run(context.Background(), args); err != nil {
			t.Fatalf("%v: %s", err, e)
		}
	}
	run("-y", "-f", "lavfi", "-i", "testsrc=s=800x600:d=1", "-frames:v", "1", "photo.jpg")
	run(BuildFitImageArgs("photo.jpg", 320, 180, "fit.png")...)
	run("-y", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=stereo", "-t", "1", "a.wav")
	for _, mt := range []string{"rotate_cw", "rotate_ccw"} {
		scene := Scene{ID: "s", ImagePath: "fit.png", AudioPath: "a.wav", Duration: 1, MotionType: mt, MotionIntensity: 1, Width: 320, Height: 180}
		run(BuildClipArgs(scene, 10, mt+".mp4")...)
		out, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "csv=p=0", filepath.Join(dir, mt+".mp4")).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "320,180" {
			t.Fatalf("%s: %v %q", mt, err, out)
		}
	}
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=width,height", "-of", "csv=p=0", filepath.Join(dir, "fit.png")).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "320,180" {
		t.Fatalf("fit: %v %q", err, out)
	}
}

func TestBuildMixArgs_CutsTheAudioAtTheLengthOfTheVideo(t *testing.T) {
	args := strings.Join(BuildMixArgs("v.mp4", "m.mp3", "o.mp4", MixOptions{Duration: 5.64}), " ")
	if !strings.HasSuffix(args, "-t 5.64 o.mp4") {
		t.Errorf("the length is not set before the output: %s", args)
	}
	if strings.Contains(strings.Join(BuildMixArgs("v.mp4", "m.mp3", "o.mp4", MixOptions{}), " "), "-t ") {
		t.Error("without a length nothing is cut")
	}
}

func TestMixFilter_ASongMasterIsTheSongAloneAtItsRate(t *testing.T) {
	// the options of a normal mix do not matter: volume, fade, ducking and the audio of the video are not applied
	o := MixOptions{Volume: 0.25, Fade: 2, Ducking: true, Duration: 30, SampleRate: 48000, SongMaster: true}
	f := MixFilter(o)
	if f != "[1:a]aresample=48000[a]" {
		t.Errorf("the master is the song and nothing else: %s", f)
	}
	for _, not := range []string{"loudnorm", "afade", "amix", "volume", "sidechain", "[0:a]"} {
		if strings.Contains(f, not) {
			t.Errorf("%s in a song master: %s", not, f)
		}
	}
	line := strings.Join(BuildMixArgs("v.mp4", "song.wav", "o.mp4", o), " ")
	if strings.Contains(line, "-stream_loop") || !strings.Contains(line, "-b:a 256k") || !strings.Contains(line, "-ar 48000") || !strings.Contains(line, "-t 30") || !strings.Contains(line, "-c:v copy") {
		t.Errorf("a song is not looped, is encoded at 256k at its rate and cut to the video: %s", line)
	}
	if got := strings.Join(BuildMixArgs("v.mp4", "s.wav", "o.mp4", MixOptions{SongMaster: true, AudioBitrate: "320k", Duration: 3}), " "); !strings.Contains(got, "-b:a 320k") {
		t.Errorf("the bitrate of the project: %s", got)
	}
	// with the sound of a clip kept, it goes under the song as it comes
	under := MixFilter(MixOptions{SongMaster: true, Under: true, SampleRate: 48000})
	if !strings.Contains(under, "[0:a]aresample=48000") || !strings.Contains(under, "amix=inputs=2:duration=first:normalize=0") || strings.Contains(under, "loudnorm") || strings.Contains(under, "afade") {
		t.Errorf("under: %s", under)
	}
}

// pcm decodes the audio of a file to mono 16-bit samples at 48 kHz.
func pcm(t *testing.T, dir, name string) []float64 {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-v", "error", "-i", name, "-vn", "-ac", "1", "-ar", "48000", "-f", "s16le", "-")
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("decoding %s: %v", name, err)
	}
	out := make([]float64, len(b)/2)
	for i := range out {
		out[i] = float64(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	return out
}

func rmsDB(x []float64) float64 {
	var sum float64
	for _, v := range x {
		sum += v * v
	}
	return 10 * math.Log10(sum/float64(len(x))+1e-20)
}

// TestMixMusic_ASongMasterComesOutAsTheSongRealFFmpeg: the video's audio is a loud tone that must go away, and the song, with a level at its first and
// last seconds that a fade or a loudness normalisation would change, comes out as it went in (correlation and level), at its own rate.
func TestMixMusic_ASongMasterComesOutAsTheSongRealFFmpeg(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " not installed")
		}
	}
	dir := t.TempDir()
	r := execRunner{dir: dir}
	gen := func(args ...string) {
		t.Helper()
		if _, e, err := r.Run(context.Background(), args); err != nil {
			t.Fatalf("%v: %s", err, e)
		}
	}
	// an 8 s song at 48 kHz (two tones and some noise, quiet at the start of the loud part) and a video whose own audio is a loud 1 kHz tone at 44.1 kHz
	gen("-y", "-f", "lavfi", "-i", "sine=f=330:r=48000:d=8", "-f", "lavfi", "-i", "sine=f=523:r=48000:d=8", "-f", "lavfi", "-i", "anoisesrc=r=48000:a=0.08:d=8:seed=7",
		"-filter_complex", "[0][1][2]amix=inputs=3:normalize=0,volume=0.5,aformat=channel_layouts=stereo[a]", "-map", "[a]", "-c:a", "pcm_s16le", "song.wav")
	gen("-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=8:r=10", "-f", "lavfi", "-i", "sine=f=1000:r=44100:d=8", "-map", "0:v", "-map", "1:a", "-ac", "2",
		"-c:v", "libx264", "-c:a", "aac", "v.mp4")
	if stderr, err := MixMusic(context.Background(), r, "v.mp4", "song.wav", "out.mp4", MixOptions{SongMaster: true, Duration: 8, SampleRate: 48000}); err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	probe := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=sample_rate,bit_rate,codec_name", "-of", "default=nw=1", "out.mp4")
	probe.Dir = dir
	if b, err := probe.CombinedOutput(); err != nil || !strings.Contains(string(b), "sample_rate=48000") || !strings.Contains(string(b), "codec_name=aac") {
		t.Fatalf("%v %s", err, b)
	}
	song, got := pcm(t, dir, "song.wav"), pcm(t, dir, "out.mp4")
	// the encoder delays the audio by a few hundred samples: find the lag on the first second
	best, bestLag := -2.0, 0
	for lag := -3000; lag <= 3000; lag += 1 {
		var dot, na, nb float64
		for i := 5000; i < 5000+24000; i++ {
			if j := i + lag; j >= 0 && j < len(got) {
				dot += song[i] * got[j]
				na += song[i] * song[i]
				nb += got[j] * got[j]
			}
		}
		if c := dot / math.Sqrt(na*nb+1e-20); c > best {
			best, bestLag = c, lag
		}
	}
	n := len(song) - 3000
	var dot, na, nb float64
	for i := 3000; i < n; i++ {
		if j := i + bestLag; j >= 0 && j < len(got) {
			dot += song[i] * got[j]
			na += song[i] * song[i]
			nb += got[j] * got[j]
		}
	}
	if corr := dot / math.Sqrt(na*nb); corr < 0.99 {
		t.Errorf("the audio of the video is not the song: correlation %.4f (lag %d)", corr, bestLag)
	}
	const three = 3 * 48000
	for _, c := range []struct {
		name         string
		from, length int
	}{{"first 3 s", 0, three}, {"last 3 s", len(song) - three - 2000, three}} {
		a, b := rmsDB(song[c.from:c.from+c.length]), rmsDB(got[c.from+bestLag:c.from+bestLag+c.length])
		if math.Abs(a-b) > 0.5 {
			t.Errorf("%s: the song is %.2f dB and the video's audio %.2f dB: the level changed", c.name, a, b)
		}
	}
}

// the sound of the part of a clip a scene uses is taken as a WAV of the length asked, and goes under the silent scene at -18 dB
func TestBuildClipAudioArgs_TakesThePartAndItGoesUnderTheSceneRealFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	dir := t.TempDir()
	r := execRunner{dir: dir}
	run := func(args ...string) {
		t.Helper()
		if _, e, err := r.Run(context.Background(), args); err != nil {
			t.Fatalf("%v: %s", err, e)
		}
	}
	run("-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=4:r=10", "-f", "lavfi", "-i", "sine=f=440:r=44100:d=4", "-c:v", "libx264", "-c:a", "aac", "clip.mp4")
	run(BuildClipAudioArgs("clip.mp4", 1, 2, "part.wav")...)
	part := pcm(t, dir, "part.wav")
	if n := len(part); n < 95000 || n > 97000 { // 2 s at 48 kHz (decoded again at that rate)
		t.Errorf("the part is %d samples, want 2 s", n)
	}
	sc := Scene{ID: "s", ImagePath: "", AudioPath: "", Duration: 2, Silent: true, AnimatedPath: "clip.mp4", AnimatedDuration: 4, AmbientPath: "part.wav", Width: 64, Height: 64}
	run(append([]string{}, BuildClipArgs(sc, 10, "scene.mp4")...)...)
	scene := pcm(t, dir, "scene.mp4")
	a, b := rmsDB(part), rmsDB(scene)
	if math.Abs((a-b)-18) > 1.5 {
		t.Errorf("the clip's sound should go under the scene at -18 dB: part %.1f dB, scene %.1f dB", a, b)
	}
}

// a song that lasts more than the video (its silent end was left out) is cut where the video ends, with a short fade so that the cut does not click
func TestMixMusic_ASongCutAtTheVideoFadesOutItsLast50msRealFFmpeg(t *testing.T) {
	for _, b := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skip(b + " not installed")
		}
	}
	if f := MixFilter(MixOptions{SongMaster: true, Duration: 6, CutFade: 0.05, SampleRate: 48000}); f != "[1:a]aresample=48000,afade=t=out:st=5.95:d=0.05[a]" {
		t.Errorf("%s", f)
	}
	if f := MixFilter(MixOptions{SongMaster: true, Duration: 6, SampleRate: 48000}); strings.Contains(f, "afade") {
		t.Errorf("a song that ends with the video is not faded: %s", f)
	}
	dir := t.TempDir()
	r := execRunner{dir: dir}
	run := func(args ...string) {
		t.Helper()
		if _, e, err := r.Run(context.Background(), args); err != nil {
			t.Fatalf("%v: %s", err, e)
		}
	}
	run("-y", "-f", "lavfi", "-i", "sine=f=330:r=48000:d=9,volume=0.5", "-ac", "2", "-c:a", "pcm_s16le", "song.wav")
	run("-y", "-f", "lavfi", "-i", "color=c=black:s=64x64:d=6:r=10", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "6", "-c:v", "libx264", "-c:a", "aac", "v.mp4")
	if stderr, err := MixMusic(context.Background(), r, "v.mp4", "song.wav", "out.mp4", MixOptions{SongMaster: true, Duration: 6, SampleRate: 48000, CutFade: 0.05}); err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	got := pcm(t, dir, "out.mp4")
	if n := len(got); n < 6*48000-1500 || n > 6*48000+1500 {
		t.Fatalf("the audio lasts %d samples, want 6 s", n)
	}
	last := got[len(got)-480-100 : len(got)-100] // the 10 ms before the end
	before := got[len(got)-48000 : len(got)-48000+480]
	if rmsDB(last) > rmsDB(before)-12 { // the last 10 ms of a 50 ms linear fade are at most 0.2 of the level: 14 dB down
		t.Errorf("the end of the cut is %.1f dB and the song %.1f dB: it did not fade", rmsDB(last), rmsDB(before))
	}
}
