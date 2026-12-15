package recipe

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// vorbisBlock is a Vorbis comment block: vendor, then the fields.
func vorbisBlock(fields ...string) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 5)
	b = append(b, "Veri1"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(fields)))
	for _, f := range fields {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(f)))
		b = append(b, f...)
	}
	return b
}

// flacFile is a FLAC stream with a STREAMINFO, the given comment block and a little padding, and a fake frame at the end.
func flacFile(comment []byte) []byte {
	out := []byte("fLaC")
	out = append(out, 0, 0, 0, 34)
	out = append(out, make([]byte, 34)...)
	if comment != nil {
		out = append(out, 4, byte(len(comment)>>16), byte(len(comment)>>8), byte(len(comment)))
		out = append(out, comment...)
	}
	out = append(out, 0x81, 0, 0, 8)
	out = append(out, make([]byte, 8)...)
	return append(out, 0xFF, 0xF8, 1, 2, 3, 4)
}

var oggCRCTable = func() (t [256]uint32) {
	for i := range t {
		r := uint32(i) << 24
		for k := 0; k < 8; k++ {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return
}()

// oggPage is one valid Ogg page (CRC included).
func oggPage(serial, seq uint32, flags byte, table []byte, body []byte) []byte {
	p := []byte("OggS\x00")
	p = append(p, flags)
	p = append(p, make([]byte, 8)...) // granule
	p = binary.LittleEndian.AppendUint32(p, serial)
	p = binary.LittleEndian.AppendUint32(p, seq)
	p = append(p, 0, 0, 0, 0) // CRC
	p = append(p, byte(len(table)))
	p = append(p, table...)
	p = append(p, body...)
	var crc uint32
	for _, c := range p {
		crc = crc<<8 ^ oggCRCTable[byte(crc>>24)^c]
	}
	binary.LittleEndian.PutUint32(p[22:], crc)
	return p
}

// oggStream puts every packet in pages of at most 100 segments, one packet ending on a page boundary at most, a long packet continuing over pages.
func oggStream(serial uint32, packets ...[]byte) []byte {
	var out []byte
	seq := uint32(0)
	for i, pk := range packets {
		var segs []byte
		for rest := len(pk); ; rest -= 255 {
			if rest >= 255 {
				segs = append(segs, 255)
				continue
			}
			segs = append(segs, byte(rest))
			break
		}
		pos, cont := 0, false
		for len(segs) > 0 {
			n := min(len(segs), 100)
			table, segs2 := segs[:n], segs[n:]
			size := 0
			for _, l := range table {
				size += int(l)
			}
			var flags byte
			if cont {
				flags |= 1
			}
			if i == 0 {
				flags |= 2
			}
			out = append(out, oggPage(serial, seq, flags, table, pk[pos:pos+size])...)
			seq++
			pos += size
			segs, cont = segs2, true
		}
	}
	return out
}

func vorbisPackets(fields ...string) [][]byte {
	return [][]byte{append([]byte("\x01vorbis"), make([]byte, 23)...), append(append([]byte("\x03vorbis"), vorbisBlock(fields...)...), 1), []byte("\x05vorbis-setup")}
}

func opusPackets(fields ...string) [][]byte {
	return [][]byte{append([]byte("OpusHead\x01\x01"), make([]byte, 9)...), append([]byte("OpusTags"), vorbisBlock(fields...)...)}
}

func TestReadersFindTheLayersWhateverTheCase(t *testing.T) {
	dir := t.TempDir()
	big := audioRecipe(5000)
	enc, err := EncodeValue(big)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range [][]string{
		{"TITLE=x", "VERITMO_RECIPE=" + enc, "VERITMO_DATASET=[1]"},
		{"veritmo_recipe=" + enc, "Veritmo.Dataset=[1]", "NOEQUALS"},
		{"VERITMO.RECIPE=" + enc, "veritmo.dataset=[1]"},
	} {
		type reader struct {
			name string
			data []byte
			read func(string) (Blob, error)
		}
		for _, r := range []reader{
			{"flac", flacFile(vorbisBlock(f...)), ReadFLAC},
			{"flac with an ID3 tag in front", append([]byte("ID3\x04\x00\x00\x00\x00\x00\x04abcd"), flacFile(vorbisBlock(f...))...), ReadFLAC},
			{"ogg vorbis", oggStream(7, vorbisPackets(f...)...), ReadOgg},
			{"ogg opus", oggStream(7, opusPackets(f...)...), ReadOgg},
			{"ogg with another stream first", append(oggPage(9, 0, 2, []byte{3}, []byte("abc")), oggStream(7, opusPackets(f...)...)...), ReadOgg},
		} {
			p := filepath.Join(dir, "x")
			os.WriteFile(p, r.data, 0o644)
			b, err := r.read(p)
			if err != nil {
				t.Fatalf("%s: %v", r.name, err)
			}
			if r.name == "ogg with another stream first" {
				if !b.Empty() { // the first stream is the one read: here it has no comment packet
					t.Errorf("%s: %+v", r.name, b)
				}
				continue
			}
			if b.Recipe != big || b.Dataset != "[1]" {
				t.Errorf("%s %v: recipe %v dataset %q", r.name, f[0], b.Recipe == big, b.Dataset)
			}
		}
	}
}

func TestReadersOnFilesWithNoLayers(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x")
	for name, c := range map[string]struct {
		data []byte
		read func(string) (Blob, error)
	}{
		"flac no comment":   {flacFile(nil), ReadFLAC},
		"flac other fields": {flacFile(vorbisBlock("TITLE=a", "ARTIST=b")), ReadFLAC},
		"ogg other fields":  {oggStream(1, opusPackets("TITLE=a")...), ReadOgg},
		"ogg only header":   {oggStream(1, opusPackets()[0]), ReadOgg},
		"not flac":          {[]byte("RIFF....WAVE"), ReadFLAC},
		"not ogg":           {[]byte("fLaC"), ReadOgg},
		"empty":             {nil, ReadOgg},
		"empty flac":        {nil, ReadFLAC},
	} {
		os.WriteFile(p, c.data, 0o644)
		if b, err := c.read(p); err != nil || !b.Empty() {
			t.Errorf("%s: %+v, %v", name, b, err)
		}
	}
	if _, err := ReadFLAC(p + ".missing"); err == nil {
		t.Error("a missing file read without an error")
	}
	if _, err := ReadOgg(p + ".missing"); err == nil {
		t.Error("a missing file read without an error")
	}
}

func TestVorbisReadersSurviveDamage(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x")
	good := map[string][]byte{
		"flac": flacFile(vorbisBlock("VERITMO_RECIPE="+audioRecipe(1500), "VERITMO_DATASET=[1]")),
		"ogg":  oggStream(3, vorbisPackets("VERITMO_RECIPE="+audioRecipe(1500), "VERITMO_DATASET=[1]")...),
	}
	check := func(name string, data []byte) {
		os.WriteFile(p, data, 0o644)
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("%s: panic %v", name, r)
			}
		}()
		_, _ = ReadFLAC(p)
		_, _ = ReadOgg(p)
		_, _ = ReadAudio(context.Background(), nil, p)
	}
	rnd := rand.New(rand.NewSource(3))
	for kind, g := range good {
		for n := 0; n < len(g); n += 3 {
			check(fmt.Sprintf("%s cut at %d", kind, n), g[:n])
		}
		for i := 0; i < 200; i++ {
			flip := append([]byte(nil), g...)
			flip[rnd.Intn(len(flip))] ^= byte(1 + rnd.Intn(255))
			check(kind+" flipped", flip)
		}
	}
	for i := 0; i < 50; i++ {
		junk := make([]byte, 500)
		rnd.Read(junk)
		check("random", junk)
		copy(junk, "fLaC")
		check("random after fLaC", junk)
		copy(junk, "OggS\x00")
		check("random after OggS", junk)
	}
	// declared lengths: a vendor of 4 GiB, 4 billion fields, a field of 4 GiB, a FLAC block of 16 MiB, an Ogg stream of endless empty pages
	for name, blk := range map[string][]byte{
		"vendor": {0xff, 0xff, 0xff, 0xff, 'a', 'b'},
		"count":  append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 0), 0xffffffff), 1, 0, 0, 0, 'x'),
		"field":  append(binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 0), 1), 0xff, 0xff, 0xff, 0xff, 'x'),
	} {
		check("flac "+name, flacFile(blk))
		os.WriteFile(p, flacFile(blk), 0o644)
		if b, _ := ReadFLAC(p); !b.Empty() {
			t.Errorf("%s: read %+v", name, b)
		}
	}
	check("big flac block", append([]byte("fLaC\x84\xff\xff\xff"), make([]byte, 100)...))
	var pages []byte
	for i := 0; i < 400; i++ {
		pages = append(pages, oggPage(1, uint32(i), 0, []byte{255, 255, 255, 255}, make([]byte, 1020))...) // a packet that never ends
	}
	os.WriteFile(p, pages, 0o644)
	if b, err := ReadOgg(p); err != nil || !b.Empty() {
		t.Errorf("an endless packet: %+v, %v", b, err)
	}
	// a comment packet over 1 MiB of pages is not looked at
	os.WriteFile(p, oggStream(1, vorbisPackets("VERITMO_RECIPE="+strings.Repeat("a", 1100000))...), 0o644)
	if b, _ := ReadOgg(p); !b.Empty() {
		t.Error("the header pages were read past the bound")
	}
	// the good ones still read
	os.WriteFile(p, good["ogg"], 0o644)
	if b, _ := ReadOgg(p); b.Dataset != "[1]" {
		t.Error("the good Ogg does not read")
	}
}

// A comment packet that spans several pages is put together.
func TestOggCommentOverManyPages(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.ogg")
	rec := audioRecipe(60000)
	enc, _ := EncodeValue(rec)
	os.WriteFile(p, oggStream(5, vorbisPackets("VERITMO_RECIPE="+enc)...), 0o644)
	if len(enc) < 20000 {
		t.Fatalf("the test layer is only %d bytes", len(enc))
	}
	if b, err := ReadOgg(p); err != nil || b.Recipe != rec {
		t.Errorf("a comment over many pages: %v %v", b.Recipe == rec, err)
	}
}

// ---------------------------------------------------------------------------
// Writing through ffmpeg
// ---------------------------------------------------------------------------

func TestWriteVorbisRoundTrips(t *testing.T) {
	r := audioRunner(t)
	ctx := context.Background()
	for _, c := range []struct {
		ext  string
		args []string
		read func(string) (Blob, error)
	}{
		{".flac", []string{"-c:a", "flac"}, ReadFLAC},
		{".ogg", []string{"-c:a", "libvorbis"}, ReadOgg},
		{".opus", []string{"-c:a", "libopus"}, ReadOgg},
	} {
		for _, size := range []int{300, 5000} {
			t.Run(fmt.Sprintf("%s/%d", c.ext, size), func(t *testing.T) {
				p := filepath.Join(t.TempDir(), "a"+c.ext)
				ffmpegMake(t, p, append([]string{"-metadata", "title=Song X"}, c.args...)...)
				if err := os.Chmod(p, 0o600); err != nil {
					t.Fatal(err)
				}
				pcm := ffmpegPackets(t, p)
				ffmpegDecodes(t, p)
				rec, ds := audioRecipe(size), `[["s01","t","","two cats"]]`
				if err := WriteVorbis(ctx, r, p, map[string]string{KeyRecipe: rec, KeyDataset: ds, KeyParameters: "ignored"}); err != nil {
					t.Fatal(err)
				}
				b, err := c.read(p)
				if err != nil {
					t.Fatal(err)
				}
				if b.Recipe != rec || b.Dataset != ds || b.Parameters != "" {
					t.Fatalf("round trip lost it: recipe %v dataset %v", b.Recipe == rec, b.Dataset == ds)
				}
				if got, err := ReadAudio(ctx, r, p); err != nil || got != b {
					t.Errorf("ReadAudio read %v, %v", got.Empty(), err)
				}
				if probeTag(t, p, "title") != "Song X" {
					t.Error("the title did not survive")
				}
				if probeTag(t, p, "VERITMO_RECIPE") == "" {
					t.Error("ffprobe does not show the recipe")
				}
				if ffmpegDecodes(t, p); ffmpegPackets(t, p) != pcm {
					t.Error("the audio packets changed")
				}
				if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
					t.Errorf("the mode became %v", fi.Mode().Perm())
				}

				if err := WriteVorbis(ctx, r, p, map[string]string{KeyRecipe: `{"v":1,"kind":"clip"}`}); err != nil {
					t.Fatal(err)
				}
				if b, _ = c.read(p); b.Recipe != `{"v":1,"kind":"clip"}` || b.Dataset != ds {
					t.Errorf("replace: %q / %q", b.Recipe, b.Dataset)
				}

				if err := StripAudio(ctx, r, p); err != nil {
					t.Fatal(err)
				}
				if b, _ = c.read(p); !b.Empty() {
					t.Errorf("strip left %+v", b)
				}
				if probeTag(t, p, "title") != "Song X" || ffmpegPackets(t, p) != pcm {
					t.Error("the strip changed the title or the audio")
				}
				before := readAll(t, p)
				if err := StripAudio(ctx, r, p); err != nil || !bytes.Equal(before, readAll(t, p)) {
					t.Errorf("stripping a file with nothing to strip: %v", err)
				}
				if entries, _ := os.ReadDir(filepath.Dir(p)); len(entries) != 1 {
					t.Errorf("a temporary file is left: %v", entries)
				}
			})
		}
	}
}

func TestWriteVorbisFailureLeavesTheFile(t *testing.T) {
	r := audioRunner(t)
	p := filepath.Join(t.TempDir(), "a.flac")
	junk := []byte("this is not audio at all")
	os.WriteFile(p, junk, 0o644)
	if err := WriteVorbis(context.Background(), r, p, map[string]string{KeyRecipe: "{}"}); err == nil {
		t.Error("ffmpeg tagged a text file")
	}
	if !bytes.Equal(junk, readAll(t, p)) {
		t.Error("the file was touched")
	}
	if entries, _ := os.ReadDir(filepath.Dir(p)); len(entries) != 1 {
		t.Errorf("temporary files are left: %v", entries)
	}
	if err := WriteVorbis(context.Background(), r, p, map[string]string{KeyParameters: "x"}); err != nil {
		t.Errorf("nothing to write: %v", err)
	}
	// an Ogg header cannot hold more than the reader looks at
	big := map[string]string{KeyRecipe: audioRecipe(3 << 20)}
	if err := WriteVorbis(context.Background(), r, filepath.Join(t.TempDir(), "a.opus"), big); err == nil {
		t.Error("a layer too large for an Ogg header was accepted")
	}
}

// ReadAudio and StripAudio choose by content, not by name.
func TestAudioDispatchesByContent(t *testing.T) {
	r := audioRunner(t)
	ctx := context.Background()
	dir := t.TempDir()
	mk := func(name string, args ...string) string {
		p := filepath.Join(dir, name)
		ffmpegMake(t, p, args...)
		return p
	}
	files := map[string]string{
		"mp3 as .bin":  mk("a.mp3", "-metadata", "title=T"),
		"wav as .dat":  mk("b.wav", "-ar", "8000"),
		"flac as .raw": mk("c.flac"),
	}
	for name, src := range files {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_"))
		if err := os.Rename(src, p); err != nil {
			t.Fatal(err)
		}
		if b, err := ReadAudio(ctx, r, p); err != nil || !b.Empty() {
			t.Fatalf("%s: a file with no recipe read as %+v, %v", name, b, err)
		}
		if err := StripAudio(ctx, r, p); err != nil {
			t.Fatalf("%s: strip with nothing to take out: %v", name, err)
		}
		var werr error
		switch {
		case strings.HasPrefix(name, "mp3"):
			werr = WriteMP3(p, map[string]string{KeyRecipe: "{}", KeyDataset: "[1]"})
		case strings.HasPrefix(name, "wav"):
			werr = WriteWAV(p, map[string]string{KeyRecipe: "{}", KeyDataset: "[1]"})
		default:
			werr = WriteVorbis(ctx, r, p, map[string]string{KeyRecipe: "{}", KeyDataset: "[1]"})
		}
		if werr != nil {
			t.Fatalf("%s: %v", name, werr)
		}
		if b, err := ReadAudio(ctx, r, p); err != nil || b.Recipe != "{}" || b.Dataset != "[1]" {
			t.Errorf("%s: ReadAudio read %+v, %v", name, b, err)
		}
		if err := StripAudio(ctx, r, p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b, err := ReadAudio(ctx, r, p); err != nil || !b.Empty() {
			t.Errorf("%s: after the strip, %+v, %v", name, b, err)
		}
	}
	// hand-built Ogg, and what is no audio at all
	p := filepath.Join(dir, "h.opus")
	os.WriteFile(p, oggStream(1, opusPackets("VERITMO_DATASET=[7]")...), 0o644)
	if b, err := ReadAudio(ctx, r, p); err != nil || b.Dataset != "[7]" {
		t.Errorf("Ogg: %+v, %v", b, err)
	}
	p = filepath.Join(dir, "text.mp3")
	os.WriteFile(p, []byte("just some text"), 0o644)
	if b, err := ReadAudio(ctx, r, p); err != nil || !b.Empty() {
		t.Errorf("text: %+v, %v", b, err)
	}
	if err := StripAudio(ctx, r, p); err != nil {
		t.Errorf("strip of text: %v", err)
	}
	if _, err := ReadAudio(ctx, r, filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing file read without an error")
	}
}
