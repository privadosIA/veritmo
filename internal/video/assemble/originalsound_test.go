package assemble

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type execFFmpeg struct{}

func (execFFmpeg) Run(ctx context.Context, args []string) (string, string, error) {
	out, err := exec.CommandContext(ctx, "ffmpeg", append([]string{"-v", "error"}, args...)...).CombinedOutput()
	return "", string(out), err
}

// audioHash is the hash of the packets of the first audio stream of a file, as they are (nothing is decoded or encoded).
func audioHash(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:a:0", "-c", "copy", "-f", "md5", "-").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestContainerTakesAudio(t *testing.T) {
	for codec, want := range map[string]bool{"aac": true, "mp3": true, "opus": true, "alac": true, "flac": true, "AAC": true, "pcm_s16le": false, "vorbis": false, "ac3": false} {
		if got := ContainerTakesAudio(codec); got != want {
			t.Errorf("%s: %v", codec, got)
		}
	}
}

// The sound of the person's video goes under the picture as it is: the audio packets of the result hash the same as the source's, and the file lasts what the
// picture does. A sound the container does not take is encoded once.
func TestUseOriginalSoundCopiesTheSourceStream(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("ffmpeg", append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	source := filepath.Join(dir, "source.mp4") // 2 s of picture and of AAC sound at 48 kHz
	run("-f", "lavfi", "-i", "testsrc=d=2:s=64x64:r=25", "-f", "lavfi", "-i", "sine=d=2:r=48000", "-c:v", "libx264", "-c:a", "aac", "-shortest", source)
	picture := filepath.Join(dir, "picture.mp4") // 3 s of picture with no sound: longer than the sound, so nothing is cut
	run("-f", "lavfi", "-i", "testsrc=d=3:s=64x64:r=25", "-c:v", "libx264", picture)

	out := filepath.Join(dir, "out.mp4")
	if stderr, err := UseOriginalSound(context.Background(), execFFmpeg{}, picture, source, out, 3, true); err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	if got, want := audioHash(t, out), audioHash(t, source); got != want {
		t.Errorf("the audio packets changed: %s, want %s", got, want)
	}

	// a stream the container does not take (Vorbis in an .mkv) is encoded, once
	if enc, _ := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output(); !strings.Contains(string(enc), "libvorbis") {
		t.Skip("this ffmpeg has no libvorbis encoder (the one of Homebrew has none): a Vorbis stream cannot be made to test the re-encoding")
	}
	mkv := filepath.Join(dir, "vorbis.mkv")
	run("-f", "lavfi", "-i", "sine=d=2:r=44100", "-c:a", "libvorbis", mkv)
	enc := filepath.Join(dir, "encoded.mp4")
	if stderr, err := UseOriginalSound(context.Background(), execFFmpeg{}, picture, mkv, enc, 3, false); err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	info, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name", "-of", "csv=p=0", enc).Output()
	if err != nil || strings.TrimSpace(string(info)) != "aac" {
		t.Errorf("the stream the container does not take: %q, %v", info, err)
	}
}

func TestBuildOriginalSoundArgs(t *testing.T) {
	args := strings.Join(BuildOriginalSoundArgs("v.mp4", "s.mp4", "o.mp4", 12.5, true), " ")
	for _, want := range []string{"-map 0:v:0", "-map 1:a:0", "-c:v copy", "-c:a copy", "-t 12.5"} {
		if !strings.Contains(args, want) {
			t.Errorf("%q is not in %q", want, args)
		}
	}
	if enc := strings.Join(BuildOriginalSoundArgs("v.mp4", "s.mp4", "o.mp4", 0, false), " "); !strings.Contains(enc, "-c:a aac -b:a 320k") || !strings.Contains(enc, "-shortest") {
		t.Errorf("encoded: %s", enc)
	}
}
