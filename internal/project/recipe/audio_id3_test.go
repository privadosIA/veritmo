package recipe

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

// ---------------------------------------------------------------------------
// Helpers shared by the audio tests.
// ---------------------------------------------------------------------------

func audioRunner(t *testing.T) runner.CommandRunner {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	return runner.NewExecRunner()
}

// ffmpegMake runs ffmpeg to make an audio file from a sine; it skips the test when the encoder is missing.
func ffmpegMake(t *testing.T, out string, args ...string) {
	t.Helper()
	audioRunner(t)
	a := append([]string{"-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1"}, args...)
	a = append(a, out)
	if b, err := exec.Command("ffmpeg", a...).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg cannot make %s: %v %s", filepath.Base(out), err, b)
	}
}

// ffmpegDecodes fails the test when ffmpeg cannot decode the whole file; it returns the md5 of the decoded samples.
func ffmpegDecodes(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:a", "-f", "md5", "-").CombinedOutput()
	if err != nil || bytes.Contains(out, []byte("rror")) {
		t.Fatalf("ffmpeg cannot decode %s: %v %s", filepath.Base(path), err, out)
	}
	return strings.TrimSpace(string(out))
}

// ffmpegPackets is the md5 of the compressed packets of the audio stream: a stream copy of Vorbis can end the decoded audio a few samples apart, the
// packets are what must not change.
func ffmpegPackets(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-map", "0:a", "-c", "copy", "-f", "md5", "-").CombinedOutput()
	if err != nil || bytes.Contains(out, []byte("rror")) {
		t.Fatalf("ffmpeg cannot read the packets of %s: %v %s", filepath.Base(path), err, out)
	}
	return strings.TrimSpace(string(out))
}

// probeTag is a tag of a file (of its container or its first stream) as ffprobe shows it ("" when there is none).
func probeTag(t *testing.T, path, key string) string {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format_tags="+key+":stream_tags="+key, "-of", "default=nw=1:nk=1", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", filepath.Base(path), err)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return first
}

// audioRecipe is a recipe-like JSON text, big when n is: its words differ so that it does not shrink to nothing.
func audioRecipe(n int) string {
	var b strings.Builder
	b.WriteString(`{"v":1,"kind":"song","settings":{"lyrics":"`)
	rnd := rand.New(rand.NewSource(int64(n)))
	for b.Len() < n {
		fmt.Fprintf(&b, "w%x ", rnd.Int63())
	}
	b.WriteString(`ñ é \"quoted\" <b>"}}`)
	return b.String()
}

func sha(b []byte) string { h := sha256.Sum256(b); return fmt.Sprintf("%x", h) }

func readAll(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mp3Audio is the MPEG data of an MP3: what follows its ID3v2 tag.
func mp3Audio(t *testing.T, path string) []byte {
	t.Helper()
	b := readAll(t, path)
	if _, _, size, ok := parseID3Header(b); ok {
		return b[id3HeaderLen+size:]
	}
	return b
}

// id3Flags sets the flags byte of the ID3 header of a file made by ffmpeg.
func id3Flags(t *testing.T, path string, flags byte) {
	t.Helper()
	b := readAll(t, path)
	b[5] = flags
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// ---------------------------------------------------------------------------
// MP3
// ---------------------------------------------------------------------------

var mp3Variants = []struct {
	name string
	args []string
	ver  byte // the ID3 version after writing (0: no tag before)
}{
	{"v2.4 with a title", []string{"-metadata", "title=Song X", "-metadata", "artist=Someone"}, 4},
	{"v2.3 with a title", []string{"-metadata", "title=Song X", "-id3v2_version", "3"}, 3},
	{"no tag", []string{"-write_id3v2", "0", "-write_xing", "0"}, 0},
}

func TestMP3RoundTripKeepsAudioAndOtherTags(t *testing.T) {
	for _, v := range mp3Variants {
		for _, size := range []int{300, 5000} { // under and over the 2 KiB where values are deflated
			t.Run(fmt.Sprintf("%s/%d", v.name, size), func(t *testing.T) {
				p := filepath.Join(t.TempDir(), "a.mp3")
				ffmpegMake(t, p, v.args...)
				if err := os.Chmod(p, 0o600); err != nil {
					t.Fatal(err)
				}
				before := sha(mp3Audio(t, p))
				pcm := ffmpegDecodes(t, p)
				rec, ds := audioRecipe(size), `[["s01","t","","two cats"]]`
				if err := WriteMP3(p, map[string]string{KeyRecipe: rec, KeyDataset: ds, KeyParameters: "ignored"}); err != nil {
					t.Fatal(err)
				}
				b, err := ReadMP3(p)
				if err != nil {
					t.Fatal(err)
				}
				if b.Recipe != rec || b.Dataset != ds || b.Parameters != "" {
					t.Fatalf("round trip lost it: recipe %v dataset %v parameters %q", b.Recipe == rec, b.Dataset == ds, b.Parameters)
				}
				if got := sha(mp3Audio(t, p)); got != before {
					t.Error("the MPEG data changed")
				}
				if got := ffmpegDecodes(t, p); got != pcm {
					t.Error("the decoded audio changed")
				}
				raw := probeTag(t, p, KeyRecipe)
				if raw == "" {
					t.Fatal("ffprobe does not show veritmo.recipe")
				}
				if (size > 2048) != strings.HasPrefix(raw, "deflate:") {
					t.Errorf("a %d byte layer is stored as %.20q", size, raw)
				}
				if v.ver != 0 && probeTag(t, p, "title") != "Song X" {
					t.Error("the title did not survive")
				}
				if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
					t.Errorf("the mode became %v", fi.Mode().Perm())
				}
				wantVer := v.ver
				if wantVer == 0 {
					wantVer = 4 // a file with no tag gets a 2.4 one
				}
				if h := readAll(t, p); string(h[:3]) != "ID3" || h[3] != wantVer {
					t.Errorf("tag version %d, wanted %d", h[3], wantVer)
				}

				// replaced: one frame, the new text; the dataset stays
				if err := WriteMP3(p, map[string]string{KeyRecipe: `{"v":1,"kind":"clip"}`}); err != nil {
					t.Fatal(err)
				}
				b, _ = ReadMP3(p)
				if b.Recipe != `{"v":1,"kind":"clip"}` || b.Dataset != ds {
					t.Errorf("replace: %q / %q", b.Recipe, b.Dataset)
				}
				if n := bytes.Count(readAll(t, p), []byte("veritmo.recipe")) + bytes.Count(readAll(t, p), utf16Bytes("veritmo.recipe")[2:]); n != 1 {
					t.Errorf("%d recipe frames after a replace", n)
				}

				// removed
				if err := WriteMP3(p, map[string]string{KeyRecipe: "", KeyDataset: ""}); err != nil {
					t.Fatal(err)
				}
				b, _ = ReadMP3(p)
				if !b.Empty() {
					t.Errorf("strip left %+v", b)
				}
				if got := sha(mp3Audio(t, p)); got != before {
					t.Error("the MPEG data changed after the strip")
				}
				if v.ver != 0 && probeTag(t, p, "title") != "Song X" {
					t.Error("the title did not survive the strip")
				}
				if got := ffmpegDecodes(t, p); got != pcm {
					t.Error("the decoded audio changed after the strip")
				}
			})
		}
	}
}

func TestMP3NothingToDoLeavesTheFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.mp3")
	ffmpegMake(t, p, "-metadata", "title=T")
	before := readAll(t, p)
	for _, texts := range []map[string]string{nil, {}, {KeyParameters: "x"}, {KeyRecipe: ""}} {
		if err := WriteMP3(p, texts); err != nil {
			t.Errorf("%v: %v", texts, err)
		}
	}
	if !bytes.Equal(before, readAll(t, p)) {
		t.Error("the file changed")
	}
	if b, err := ReadMP3(p); err != nil || !b.Empty() {
		t.Errorf("a file with no recipe read as %+v, %v", b, err)
	}
}

func TestMP3WriteRefusesATagItCannotRewrite(t *testing.T) {
	for _, c := range []struct {
		name  string
		flags byte
		ver   string
	}{{"unsynchronised", 0x80, "4"}, {"extended header", 0x40, "4"}, {"footer", 0x10, "4"}, {"v2.2", 0, "2"}} {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "a.mp3")
			ffmpegMake(t, p, "-metadata", "title=T")
			b := readAll(t, p)
			b[5] = c.flags
			if c.ver == "2" {
				b[3] = 2
			}
			if err := os.WriteFile(p, b, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := WriteMP3(p, map[string]string{KeyRecipe: "{}"}); err == nil {
				t.Fatal("it was written")
			}
			if !bytes.Equal(b, readAll(t, p)) {
				t.Error("the file was touched")
			}
			entries, _ := os.ReadDir(filepath.Dir(p))
			if len(entries) != 1 {
				t.Errorf("a temporary file is left: %v", entries)
			}
		})
	}
}

func TestMP3WriteRefusesWhatIsNotAnMP3(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.mp3")
	junk := bytes.Repeat([]byte("not audio "), 100)
	os.WriteFile(p, junk, 0o644)
	if err := WriteMP3(p, map[string]string{KeyRecipe: "{}"}); err == nil {
		t.Error("a text file was tagged")
	}
	if err := WriteMP3(filepath.Join(t.TempDir(), "missing.mp3"), map[string]string{KeyRecipe: "{}"}); err == nil {
		t.Error("a missing file was tagged")
	}
	if !bytes.Equal(junk, readAll(t, p)) {
		t.Error("the file was touched")
	}
}

// A tag in ID3v2.3 that another tool wrote: Latin-1 and UTF-16 frames, a picture and padding. Everything but the layers is kept.
func TestMP3KeepsEveryFrameItDoesNotOwn(t *testing.T) {
	frame := func(id string, body []byte) []byte {
		h := append([]byte(id), byte(len(body)>>24), byte(len(body)>>16), byte(len(body)>>8), byte(len(body)), 0, 0)
		return append(h, body...)
	}
	pic := append([]byte{0}, bytes.Repeat([]byte{0xFF, 0x00, 0x80}, 5000)...) // bytes that look like unsynchronisation, left alone
	var frames []byte
	frames = append(frames, frame("TIT2", append([]byte{0}, "caf\xe9"...))...)
	frames = append(frames, frame("APIC", pic)...)
	frames = append(frames, frame("TXXX", append([]byte{0}, "other\x00value"...))...)
	frames = append(frames, frame("TXXX", append([]byte{0}, "veritmo.dataset\x00old"...))...) // Latin-1 and ours: replaced
	tag := append([]byte("ID3\x03\x00\x00"), putSyncsafe(len(frames)+64)...)
	tag = append(append(tag, frames...), make([]byte, 64)...)
	audio := []byte{0xFF, 0xFB, 0x90, 0x00, 1, 2, 3, 4, 5, 6, 7, 8}
	p := filepath.Join(t.TempDir(), "a.mp3")
	os.WriteFile(p, append(tag, audio...), 0o644)

	if b, _ := ReadMP3(p); b.Dataset != "old" {
		t.Fatalf("the Latin-1 frame was not read: %q", b.Dataset)
	}
	if err := WriteMP3(p, map[string]string{KeyDataset: "[1]", KeyRecipe: "{}"}); err != nil {
		t.Fatal(err)
	}
	got := readAll(t, p)
	for _, want := range [][]byte{frames[:len(frames)-len(frame("TXXX", append([]byte{0}, "veritmo.dataset\x00old"...)))], audio} {
		if !bytes.Contains(got, want) {
			t.Errorf("a part of the file was not kept byte for byte (%d bytes)", len(want))
		}
	}
	if b, _ := ReadMP3(p); b.Dataset != "[1]" || b.Recipe != "{}" {
		t.Errorf("read back %+v", b)
	}
	if !bytes.HasSuffix(got, audio) {
		t.Error("the audio is not at the end, unchanged")
	}
}

func TestMP3ReaderSurvivesDamage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.mp3")
	ffmpegMake(t, p, "-metadata", "title=T")
	if err := WriteMP3(p, map[string]string{KeyRecipe: audioRecipe(4000), KeyDataset: "[1]"}); err != nil {
		t.Fatal(err)
	}
	good := readAll(t, p)
	check := func(name string, data []byte) {
		q := filepath.Join(dir, "q.mp3")
		os.WriteFile(q, data, 0o644)
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: panic %v", name, r)
			}
		}()
		b, err := ReadMP3(q)
		_ = b
		_ = err
		if err2 := WriteMP3(q, map[string]string{KeyRecipe: "{}"}); err2 != nil && !bytes.Equal(data, readAll(t, q)) {
			t.Errorf("%s: it failed and still changed the file", name)
		}
	}
	for n := 0; n < 400 && n < len(good); n += 7 {
		check(fmt.Sprintf("cut at %d", n), good[:n])
	}
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 30; i++ {
		junk := make([]byte, 2000)
		rnd.Read(junk)
		check("random", junk)
		copy(junk, "ID3\x04\x00\x00\x00\x00\x07\x00") // a tag header over random frames
		check("random frames", junk)
		flip := append([]byte(nil), good[:600]...)
		flip[rnd.Intn(len(flip))] ^= byte(1 + rnd.Intn(255))
		check("flipped", flip)
	}
	// a declared frame of 256 MiB in a tag of 20 bytes, and a tag declared at 256 MiB in a small file
	check("huge frame", append(append([]byte("ID3\x04\x00\x00\x00\x00\x00\x14TXXX\x7f\x7f\x7f\x7f\x00\x00"), 3, 'a', 0, 'b'), make([]byte, 40)...))
	check("huge tag", append([]byte("ID3\x04\x00\x00\x7f\x7f\x7f\x7fTXXX"), make([]byte, 40)...))
	b, _ := ReadMP3(p)
	if b.Dataset != "[1]" || len(b.Recipe) < 4000 {
		t.Errorf("the good file does not read: %d %q", len(b.Recipe), b.Dataset)
	}
}
