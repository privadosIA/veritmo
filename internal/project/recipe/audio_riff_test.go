package recipe

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// riffFile builds a WAV from chunks (id, body); each is padded to an even size. tail is appended after the RIFF.
func riffFile(chunks [][2]string, tail string) []byte {
	var body bytes.Buffer
	body.WriteString("WAVE")
	for _, c := range chunks {
		body.Write(riffChunkBytes(c[0], []byte(c[1])))
	}
	out := append([]byte("RIFF"), 0, 0, 0, 0)
	binary.LittleEndian.PutUint32(out[4:], uint32(body.Len()))
	out = append(out, body.Bytes()...)
	return append(out, tail...)
}

const pcmFmt = "\x01\x00\x01\x00\x40\x1f\x00\x00\x80\x3e\x00\x00\x02\x00\x10\x00" // PCM, mono, 8000 Hz, 16 bits

// riffChunks lists id -> body of the chunks of a WAV, checking the RIFF size and the padding on the way.
func riffChunks(t *testing.T, data []byte) [][2]string {
	t.Helper()
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatal("not a WAV")
	}
	var out [][2]string
	pos := 12
	for pos+8 <= len(data) {
		n := int(binary.LittleEndian.Uint32(data[pos+4:]))
		if pos+8+n > len(data) {
			t.Fatalf("chunk %q runs past the end", data[pos:pos+4])
		}
		out = append(out, [2]string{string(data[pos : pos+4]), string(data[pos+8 : pos+8+n])})
		pos += 8 + n + n&1
	}
	return out
}

func chunkBody(chunks [][2]string, id string) (string, int) {
	n, body := 0, ""
	for _, c := range chunks {
		if c[0] == id {
			n++
			body = c[1]
		}
	}
	return body, n
}

func TestWAVRoundTripKeepsAudio(t *testing.T) {
	for _, size := range []int{300, 5000} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "a.wav")
			ffmpegMake(t, p, "-ar", "8000", "-ac", "1")
			if err := os.Chmod(p, 0o600); err != nil {
				t.Fatal(err)
			}
			orig := readAll(t, p)
			dataBefore, _ := chunkBody(riffChunks(t, orig), "data")
			pcm := ffmpegDecodes(t, p)

			rec, ds := audioRecipe(size), `[["s01","t","","two cats"]]`
			if err := WriteWAV(p, map[string]string{KeyRecipe: rec, KeyDataset: ds, KeyParameters: "ignored"}); err != nil {
				t.Fatal(err)
			}
			b, err := ReadWAV(p)
			if err != nil {
				t.Fatal(err)
			}
			if b.Recipe != rec || b.Dataset != ds || b.Parameters != "" {
				t.Fatalf("round trip lost it: recipe %v dataset %v", b.Recipe == rec, b.Dataset == ds)
			}
			chunks := riffChunks(t, readAll(t, p))
			if d, _ := chunkBody(chunks, "data"); sha([]byte(d)) != sha([]byte(dataBefore)) {
				t.Error("the data chunk changed")
			}
			if ffmpegDecodes(t, p) != pcm {
				t.Error("the decoded samples changed")
			}
			if _, n := chunkBody(chunks, "vrtm"); n != 1 {
				t.Errorf("%d vrtm chunks", n)
			}
			if got := probeTag(t, p, "comment"); !strings.Contains(got, "Made with Veritmo") {
				t.Errorf("the note is not an ICMT: %q", got)
			}
			if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
				t.Errorf("the mode became %v", fi.Mode().Perm())
			}
			var vr string
			vr, _ = chunkBody(chunks, "vrtm")
			if (size > 2048) != strings.Contains(vr, "deflate:") {
				t.Errorf("a %d byte layer is stored as %.60q", size, vr)
			}

			// replaced twice: one chunk, one note, the other layer kept
			for i := 0; i < 2; i++ {
				if err := WriteWAV(p, map[string]string{KeyRecipe: fmt.Sprintf(`{"v":1,"n":%d}`, i)}); err != nil {
					t.Fatal(err)
				}
			}
			b, _ = ReadWAV(p)
			if b.Recipe != `{"v":1,"n":1}` || b.Dataset != ds {
				t.Errorf("replace: %q / %q", b.Recipe, b.Dataset)
			}
			chunks = riffChunks(t, readAll(t, p))
			if _, n := chunkBody(chunks, "vrtm"); n != 1 {
				t.Errorf("%d vrtm chunks after a replace", n)
			}
			if got := bytes.Count(readAll(t, p), []byte(riffNote)); got != 1 {
				t.Errorf("%d notes after a replace", got)
			}

			// removed one by one: the chunk stays while a layer is left, and the original file comes back at the end
			if err := WriteWAV(p, map[string]string{KeyDataset: ""}); err != nil {
				t.Fatal(err)
			}
			if b, _ = ReadWAV(p); b.Dataset != "" || b.Recipe == "" {
				t.Errorf("removing the dataset left %+v", b)
			}
			if err := WriteWAV(p, map[string]string{KeyRecipe: "", KeyDataset: ""}); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(orig, readAll(t, p)) {
				t.Error("after a strip the file is not what it was")
			}
		})
	}
}

func TestWAVShapes(t *testing.T) {
	pcm := "\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0a"
	vrtm := func(body string) [2]string { return [2]string{"vrtm", body} }
	for _, c := range []struct {
		name   string
		chunks [][2]string
		tail   string
		mutate func([]byte) []byte
	}{
		{"vrtm in the middle", [][2]string{{"fmt ", pcmFmt}, vrtm(`{"veritmo.recipe":"old","veritmo.dataset":"older"}`), {"data", pcm}}, "", nil},
		{"vrtm last", [][2]string{{"fmt ", pcmFmt}, {"data", pcm}, vrtm(`{"veritmo.recipe":"old"}`)}, "", nil},
		{"odd data chunk", [][2]string{{"fmt ", pcmFmt}, {"data", pcm[:9]}}, "", nil},
		{"odd data chunk without its pad byte", [][2]string{{"fmt ", pcmFmt}, {"data", pcm[:9]}}, "", func(b []byte) []byte { return b[:len(b)-1] }},
		{"stuff after the RIFF", [][2]string{{"fmt ", pcmFmt}, {"data", pcm}, vrtm(`{"veritmo.recipe":"old"}`)}, "ID3\x04\x00\x00\x00\x00\x00\x00", nil},
		{"stuff after the RIFF, no vrtm", [][2]string{{"fmt ", pcmFmt}, {"data", pcm}}, "TAGxxxx", nil},
		{"streamed size", [][2]string{{"fmt ", pcmFmt}, {"data", pcm}}, "", func(b []byte) []byte { copy(b[4:], "\xff\xff\xff\xff"); return b }},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := riffFile(c.chunks, c.tail)
			if c.mutate != nil {
				data = c.mutate(data)
			}
			p := filepath.Join(t.TempDir(), "a.wav")
			os.WriteFile(p, data, 0o644)
			wantData, _ := chunkBody(riffChunks(t, data), "data")
			for round, texts := range []map[string]string{
				{KeyRecipe: `{"v":1}`, KeyDataset: "[2]"}, {KeyRecipe: `{"v":2}`}, {KeyRecipe: "", KeyDataset: ""},
			} {
				if err := WriteWAV(p, texts); err != nil {
					t.Fatalf("round %d: %v", round, err)
				}
				got := readAll(t, p)
				chunks := riffChunks(t, got[:8+int(binary.LittleEndian.Uint32(got[4:8]))]) // the RIFF alone: its size must be right
				if d, _ := chunkBody(chunks, "data"); d != wantData {
					t.Errorf("round %d: the data chunk changed", round)
				}
				if f, _ := chunkBody(chunks, "fmt "); f != pcmFmt {
					t.Errorf("round %d: the fmt chunk changed", round)
				}
				if c.tail != "" && !bytes.HasSuffix(got, []byte(c.tail)) {
					t.Errorf("round %d: what followed the RIFF was lost", round)
				}
				b, err := ReadWAV(p)
				if err != nil {
					t.Fatal(err)
				}
				switch round {
				case 0:
					if b.Recipe != `{"v":1}` || b.Dataset != "[2]" {
						t.Errorf("read %+v", b)
					}
				case 1:
					if b.Recipe != `{"v":2}` || b.Dataset != "[2]" {
						t.Errorf("read %+v", b)
					}
				case 2:
					if !b.Empty() {
						t.Errorf("strip left %+v", b)
					}
					if _, n := chunkBody(chunks, "vrtm"); n != 0 || bytes.Contains(got, []byte(riffNote)) {
						t.Error("the chunk or the note is still there")
					}
				}
			}
		})
	}
}

func TestWAVKeepsOtherKeysOfTheChunk(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.wav")
	os.WriteFile(p, riffFile([][2]string{{"fmt ", pcmFmt}, {"data", "\x00\x00"}, {"vrtm", `{"x.other":"kept","veritmo.recipe":"old"}`}}, ""), 0o644)
	if err := WriteWAV(p, map[string]string{KeyRecipe: ""}); err != nil {
		t.Fatal(err)
	}
	body, n := chunkBody(riffChunks(t, readAll(t, p)), "vrtm")
	if n != 1 || body != `{"x.other":"kept"}` {
		t.Errorf("vrtm is %q (%d)", body, n)
	}
}

func TestWAVWriteRefuses(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"RF64", append([]byte("RF64\xff\xff\xff\xffWAVE"), make([]byte, 40)...)},
		{"not RIFF", bytes.Repeat([]byte("hello "), 50)},
		{"RIFF but not WAVE", append([]byte("RIFF\x04\x00\x00\x00AVI "), 0)},
		{"truncated chunk", riffFile([][2]string{{"fmt ", pcmFmt}, {"data", strings.Repeat("x", 100)}}, "")[:80]},
		{"empty", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "a.wav")
			os.WriteFile(p, c.data, 0o644)
			if err := WriteWAV(p, map[string]string{KeyRecipe: "{}"}); err == nil {
				t.Error("it was written")
			}
			if !bytes.Equal(c.data, readAll(t, p)) {
				t.Error("the file was touched")
			}
			if entries, _ := os.ReadDir(filepath.Dir(p)); len(entries) != 1 {
				t.Errorf("a temporary file is left: %v", entries)
			}
		})
	}
	// nothing asked, nothing done, even to a file that is not a WAV
	p := filepath.Join(t.TempDir(), "a.wav")
	os.WriteFile(p, []byte("x"), 0o644)
	if err := WriteWAV(p, map[string]string{KeyParameters: "x"}); err != nil {
		t.Error(err)
	}
}

func TestWAVReaderSurvivesDamage(t *testing.T) {
	dir := t.TempDir()
	good := riffFile([][2]string{{"fmt ", pcmFmt}, {"data", strings.Repeat("\x01\x02", 50)}}, "")
	p := filepath.Join(dir, "g.wav")
	os.WriteFile(p, good, 0o644)
	if err := WriteWAV(p, map[string]string{KeyRecipe: audioRecipe(3000)}); err != nil {
		t.Fatal(err)
	}
	good = readAll(t, p)
	q := filepath.Join(dir, "q.wav")
	check := func(name string, data []byte) {
		os.WriteFile(q, data, 0o644)
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: panic %v", name, r)
			}
		}()
		_, _ = ReadWAV(q)
		if err := WriteWAV(q, map[string]string{KeyRecipe: "{}"}); err != nil && !bytes.Equal(data, readAll(t, q)) {
			t.Errorf("%s: it failed and still changed the file", name)
		}
	}
	for n := 0; n < len(good); n++ {
		check(fmt.Sprintf("cut at %d", n), good[:n])
	}
	rnd := rand.New(rand.NewSource(2))
	for i := 0; i < 50; i++ {
		junk := make([]byte, 600)
		rnd.Read(junk)
		check("random", junk)
		copy(junk, "RIFF\x00\x01\x00\x00WAVE")
		check("random chunks", junk)
		flip := append([]byte(nil), good...)
		flip[rnd.Intn(len(flip))] ^= byte(1 + rnd.Intn(255))
		check("flipped", flip)
	}
	// a vrtm chunk declared at 4 GiB, one at 9 MiB with its body there, and 5000 empty chunks
	check("huge vrtm", append(append([]byte(nil), good[:12]...), "vrtm\xff\xff\xff\xff"...))
	big := riffFile([][2]string{{"fmt ", pcmFmt}, {"vrtm", strings.Repeat("a", 9<<20)}}, "")
	os.WriteFile(q, big, 0o644)
	if _, err := ReadWAV(q); err == nil {
		t.Error("a 9 MiB vrtm chunk was read")
	}
	var many [][2]string
	for i := 0; i < 5000; i++ {
		many = append(many, [2]string{"junk", ""})
	}
	many = append(many, [2]string{"vrtm", `{"veritmo.recipe":"late"}`})
	os.WriteFile(q, riffFile(many, ""), 0o644)
	if b, err := ReadWAV(q); err != nil || b.Recipe != "" {
		t.Errorf("the reader walked past 4096 chunks: %+v %v", b, err)
	}
	if err := WriteWAV(q, map[string]string{KeyRecipe: "{}"}); err == nil {
		t.Error("a file of 5000 chunks was rewritten")
	}
}
