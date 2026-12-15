package recipe

import (
	"bytes"
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/genmeta"
)

// ---- WebP files made by hand ----

func webpChunkBytes(fourcc string, payload []byte) []byte {
	b := append([]byte(fourcc), binary.LittleEndian.AppendUint32(nil, uint32(len(payload)))...)
	b = append(b, payload...)
	if len(payload)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func webpRIFF(chunks ...[]byte) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c...)
	}
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

// vp8Chunk is a lossy frame header (start code and size) followed by filler; it does not decode, it is only walked.
func vp8Chunk(w, h int, odd bool) []byte {
	p := []byte{0x10, 0x02, 0x00, 0x9d, 0x01, 0x2a, byte(w), byte(w >> 8), byte(h), byte(h >> 8), 1, 2, 3, 4}
	if odd {
		p = append(p, 5)
	}
	return webpChunkBytes("VP8 ", p)
}

func vp8lChunk(w, h int, alpha bool) []byte {
	bits := uint32(w-1) | uint32(h-1)<<14
	if alpha {
		bits |= 1 << 28
	}
	return webpChunkBytes("VP8L", append([]byte{0x2f}, binary.LittleEndian.AppendUint32(append([]byte(nil), 1, 2), bits)[2:]...))
}

func vp8xChunk(flags byte, w, h int) []byte {
	p := []byte{flags, 0, 0, 0, byte(w - 1), byte((w - 1) >> 8), byte((w - 1) >> 16), byte(h - 1), byte((h - 1) >> 8), byte((h - 1) >> 16)}
	return webpChunkBytes("VP8X", p)
}

type webpInfo struct {
	fourccs []string
	flags   byte
	w, h    int
}

// inspectWebP lists the chunks and checks the RIFF size and the padding.
func inspectWebP(t *testing.T, p string) webpInfo {
	t.Helper()
	data := mustRead(t, p)
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		t.Fatal("not a WebP")
	}
	if int(binary.LittleEndian.Uint32(data[4:8])) != len(data)-8 {
		t.Fatalf("RIFF size %d, file %d", binary.LittleEndian.Uint32(data[4:8]), len(data))
	}
	var in webpInfo
	for pos := 12; pos < len(data); {
		n := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		if pos+8+n > len(data) {
			t.Fatal("chunk past the end")
		}
		in.fourccs = append(in.fourccs, string(data[pos:pos+4]))
		if string(data[pos:pos+4]) == "VP8X" {
			pl := data[pos+8 : pos+8+n]
			in.flags = pl[0]
			in.w = (int(pl[4]) | int(pl[5])<<8 | int(pl[6])<<16) + 1
			in.h = (int(pl[7]) | int(pl[8])<<8 | int(pl[9])<<16) + 1
		}
		pos += 8 + n + n%2
	}
	return in
}

func ffmpegWebP(t *testing.T, args ...string) []byte {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil
	}
	p := filepath.Join(t.TempDir(), "src.webp")
	a := append([]string{"-y", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=16x16:d=1:r=5"}, args...)
	a = append(a, p)
	if out, err := exec.Command("ffmpeg", a...).CombinedOutput(); err != nil {
		t.Logf("ffmpeg could not make a WebP: %v %s", err, out)
		return nil
	}
	return mustRead(t, p)
}

func webpDecodes(t *testing.T, name, p string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil || !strings.HasPrefix(name, "ffmpeg") {
		return
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-i", p, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
		t.Fatalf("ffmpeg cannot decode it: %v %s", err, out)
	}
}

// webpSamples are the files the tests run on: made by hand and, when ffmpeg is there, made by it.
func webpSamples(t *testing.T) map[string][]byte {
	s := map[string][]byte{
		"hand lossy":    webpRIFF(vp8Chunk(40, 30, false)),
		"hand odd":      webpRIFF(vp8Chunk(40, 30, true)),
		"hand lossless": webpRIFF(vp8lChunk(300, 200, false)),
		"hand alpha":    webpRIFF(vp8lChunk(300, 200, true)),
		"hand vp8x":     webpRIFF(vp8xChunk(0x10, 64, 48), webpChunkBytes("ALPH", []byte{1, 2, 3}), vp8Chunk(64, 48, false)),
		"hand animated": webpRIFF(vp8xChunk(0x12, 64, 48), webpChunkBytes("ANIM", make([]byte, 6)), webpChunkBytes("ANMF", make([]byte, 31)), webpChunkBytes("ANMF", make([]byte, 20))),
	}
	if b := ffmpegWebP(t, "-frames:v", "1"); b != nil {
		s["ffmpeg lossy"] = b
	}
	if b := ffmpegWebP(t, "-frames:v", "1", "-lossless", "1"); b != nil {
		s["ffmpeg lossless"] = b
	}
	if b := ffmpegWebP(t, "-frames:v", "3", "-loop", "0"); b != nil {
		s["ffmpeg animated"] = b
	}
	return s
}

const webpParams = "a red cat, \"quoted\" & <tagged>\nNegative prompt: blur\nSteps: 20, Sampler: euler, CFG scale: 7, Seed: 5, Size: 16x16, Model: m"

func TestWebPRoundTripOnEverySample(t *testing.T) {
	big := `{"v":1,"note":"` + strings.Repeat("a long, \"odd\"\nline & <more> ", 300) + `"}`
	for name, src := range webpSamples(t) {
		t.Run(name, func(t *testing.T) {
			p := writeTemp(t, "x.webp", src)
			before := inspectWebP(t, p)
			must(t, WriteWebP(p, map[string]string{KeyParameters: webpParams, KeyRecipe: big, KeyDataset: `[{"a":"b"}]`}))
			b, err := ReadWebP(p)
			if err != nil {
				t.Fatal(err)
			}
			if b.Parameters != webpParams || b.Recipe != big || b.Dataset != `[{"a":"b"}]` {
				t.Fatalf("read back %+v", b)
			}
			in := inspectWebP(t, p)
			if in.fourccs[0] != "VP8X" || in.fourccs[len(in.fourccs)-2] != "EXIF" || in.fourccs[len(in.fourccs)-1] != "XMP " {
				t.Fatalf("chunk order %v", in.fourccs)
			}
			if in.flags&0x0C != 0x0C {
				t.Fatalf("flags %#x", in.flags)
			}
			if before.fourccs[0] == "VP8X" && in.flags&^0x0C != before.flags&^0x0C {
				t.Fatalf("other flags changed: %#x -> %#x", before.flags, in.flags)
			}
			if before.fourccs[0] != "VP8X" {
				wantW, wantH := map[string]int{"hand lossy": 40, "hand odd": 40, "hand lossless": 300, "hand alpha": 300}[name], map[string]int{"hand lossy": 30, "hand odd": 30, "hand lossless": 200, "hand alpha": 200}[name]
				if strings.HasPrefix(name, "ffmpeg") {
					wantW, wantH = 16, 16
				}
				if in.w != wantW || in.h != wantH {
					t.Fatalf("canvas %dx%d, want %dx%d", in.w, in.h, wantW, wantH)
				}
				if (name == "hand alpha") != (in.flags&0x10 != 0) {
					t.Fatalf("alpha flag %#x", in.flags)
				}
			}
			// what the generation-metadata reader sees
			m := genmeta.FromBytes(mustRead(t, p))
			if m.Prompt != "a red cat, \"quoted\" & <tagged>" || m.NegativePrompt != "blur" || m.Seed == nil || *m.Seed != 5 {
				t.Fatalf("genmeta read %+v", m)
			}
			webpDecodes(t, name, p)

			// replace one layer, remove another; the third stays
			must(t, WriteWebP(p, map[string]string{KeyRecipe: `{"v":2}`, KeyDataset: ""}))
			b, _ = ReadWebP(p)
			if b.Recipe != `{"v":2}` || b.Dataset != "" || b.Parameters != webpParams {
				t.Fatalf("after replace %+v", b)
			}
			// remove everything of ours: no EXIF, no XMP, flags clear, still the same image chunks
			must(t, WriteWebP(p, map[string]string{KeyParameters: "", KeyRecipe: "", KeyDataset: ""}))
			b, _ = ReadWebP(p)
			in = inspectWebP(t, p)
			if !b.Empty() || in.flags&0x0C != 0 {
				t.Fatalf("after remove %+v flags %#x", b, in.flags)
			}
			for _, f := range in.fourccs {
				if f == "EXIF" || f == "XMP " {
					t.Fatalf("chunk %q left: %v", f, in.fourccs)
				}
			}
			webpDecodes(t, name, p)
		})
	}
}

func TestWebPKeepsTheImageChunksByteForByte(t *testing.T) {
	src := webpSamples(t)["hand animated"]
	p := writeTemp(t, "a.webp", src)
	must(t, WriteWebP(p, map[string]string{KeyRecipe: `{"v":1}`}))
	out := mustRead(t, p)
	// the original chunks after the VP8X are all there, in the same order, untouched
	if !bytes.Contains(out, src[12+18:]) {
		t.Fatal("the ANIM and ANMF chunks changed")
	}
	must(t, StripWebP(p, false))
	if got := mustRead(t, p); !bytes.Equal(got[20:], src[20:]) {
		t.Fatal("the image chunks changed through a write and a strip")
	}
}

func TestWebPStripAndUntouched(t *testing.T) {
	for name, src := range webpSamples(t) {
		t.Run(name, func(t *testing.T) {
			p := writeTemp(t, "s.webp", src)
			must(t, StripWebP(p, false))
			must(t, StripWebP(p, true))
			must(t, WriteWebP(p, map[string]string{KeyRecipe: "", KeyParameters: ""}))
			if !bytes.Equal(mustRead(t, p), src) {
				t.Fatal("a file with nothing of ours was rewritten")
			}
			must(t, WriteWebP(p, map[string]string{KeyParameters: webpParams, KeyRecipe: `{"v":1}`}))
			must(t, StripWebP(p, false))
			b, _ := ReadWebP(p)
			in := inspectWebP(t, p)
			if !b.Empty() || in.flags&0x0C != 0 || len(in.fourccs) > 0 && in.fourccs[len(in.fourccs)-1] == "XMP " {
				t.Fatalf("strip left %+v %v", b, in.fourccs)
			}
			must(t, WriteWebP(p, map[string]string{KeyParameters: webpParams, KeyRecipe: `{"v":1}`}))
			must(t, StripWebP(p, true))
			if in = inspectWebP(t, p); in.flags&0x0C != 0 {
				t.Fatalf("flags %#x", in.flags)
			}
			webpDecodes(t, name, p)
		})
	}
}

// otherTools' metadata: a big-endian EXIF with a camera make and a copyright, and an XMP with a creator and an old copy of our attributes.
func foreignEXIF() []byte {
	be := binary.BigEndian
	b := []byte("MM\x00\x2a\x00\x00\x00\x08")
	// IFD0: Make (ASCII "Canon\0", 6 bytes, at offset), Exif IFD pointer, ISO-like SHORT in the Exif IFD
	b = be.AppendUint16(b, 2)
	b = be.AppendUint16(b, 0x010F)
	b = be.AppendUint16(b, 2)
	b = be.AppendUint32(b, 6)
	b = be.AppendUint32(b, 8+2+24+4+2+12+4) // data after the Exif IFD
	b = be.AppendUint16(b, 0x8769)
	b = be.AppendUint16(b, 4)
	b = be.AppendUint32(b, 1)
	b = be.AppendUint32(b, 8+2+24+4)
	b = be.AppendUint32(b, 0)
	// Exif IFD: ISOSpeedRatings (0x8827) SHORT 400
	b = be.AppendUint16(b, 1)
	b = be.AppendUint16(b, 0x8827)
	b = be.AppendUint16(b, 3)
	b = be.AppendUint32(b, 1)
	b = append(b, 0x01, 0x90, 0, 0)
	b = be.AppendUint32(b, 0)
	return append(b, "Canon\x00"...)
}

func foreignXMP(ours string) []byte {
	return []byte(`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?><x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
		`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:veritmo="` + xmpNS + `"` + ours + `><dc:creator><rdf:Seq><rdf:li>Someone &gt; else</rdf:li></rdf:Seq></dc:creator></rdf:Description>` +
		`</rdf:RDF></x:xmpmeta><?xpacket end="w"?>`)
}

func TestWebPKeepsOtherToolsMetadata(t *testing.T) {
	src := webpRIFF(vp8xChunk(0x0C, 40, 30), vp8Chunk(40, 30, false),
		webpChunkBytes("EXIF", foreignEXIF()),
		webpChunkBytes("XMP ", foreignXMP(` veritmo:recipe="{&quot;v&quot;:0}" veritmo:dataset="old"`)))
	p := writeTemp(t, "f.webp", src)
	b, _ := ReadWebP(p)
	if b.Recipe != `{"v":0}` || b.Dataset != "old" {
		t.Fatalf("read of the foreign file: %+v", b)
	}
	must(t, WriteWebP(p, map[string]string{KeyParameters: webpParams, KeyRecipe: `{"v":1}`}))
	data := mustRead(t, p)
	if !bytes.Contains(data, []byte("<dc:creator>")) || !strings.Contains(string(data), "Someone &gt; else") || strings.Count(string(data), "xmlns:veritmo") != 1 {
		t.Fatalf("the XMP of the other tool was lost or our namespace repeated: %s", data)
	}
	b, _ = ReadWebP(p)
	if b.Parameters != webpParams || b.Recipe != `{"v":1}` || b.Dataset != "old" {
		t.Fatalf("%+v", b)
	}
	// the EXIF of the other tool is still there, now with our UserComment next to it
	var exif []byte
	for pos := 12; pos+8 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[pos+4:]))
		if string(data[pos:pos+4]) == "EXIF" {
			exif = data[pos+8 : pos+8+n]
		}
		pos += 8 + n + n%2
	}
	doc, ok := parseExif(exif)
	if !ok || !doc.safe {
		t.Fatal("the rewritten EXIF cannot be read")
	}
	var make_, iso, comment bool
	for _, e := range doc.ifd0 {
		make_ = make_ || e.tag == 0x010F && string(e.val) == "Canon\x00"
	}
	for _, e := range doc.sub {
		iso = iso || e.tag == 0x8827 && len(e.val) == 2 && binary.LittleEndian.Uint16(e.val) == 400
		comment = comment || e.tag == 0x9286
	}
	if !make_ || !iso || !comment {
		t.Fatalf("EXIF lost something: make=%v iso=%v comment=%v", make_, iso, comment)
	}
	// removing ours keeps the rest
	must(t, StripWebP(p, false))
	data = mustRead(t, p)
	if !bytes.Contains(data, []byte("<dc:creator>")) || strings.Contains(string(data), "veritmo:") || bytes.Contains(data, []byte("ASCII")) {
		t.Fatalf("strip: %s", data)
	}
	if !bytes.Contains(data, []byte("Canon")) {
		t.Fatal("strip removed the camera make")
	}
	in := inspectWebP(t, p)
	if in.flags&0x0C != 0x0C {
		t.Fatalf("flags %#x: EXIF and XMP are still there", in.flags)
	}
	must(t, StripWebP(p, true))
	if in = inspectWebP(t, p); len(in.fourccs) != 2 || in.flags&0x0C != 0 {
		t.Fatalf("strip all left %v flags %#x", in.fourccs, in.flags)
	}
}

func TestWebPUnparsableMetadataIsReplacedOrLeft(t *testing.T) {
	gps := []byte("II*\x00\x08\x00\x00\x00\x01\x00\x25\x88\x04\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00") // a GPS IFD pointer: offsets we cannot move
	src := webpRIFF(vp8xChunk(0x0C, 40, 30), vp8Chunk(40, 30, false), webpChunkBytes("EXIF", gps), webpChunkBytes("XMP ", []byte("not xml at all")))
	p := writeTemp(t, "u.webp", src)
	// stripping our layers from what we cannot read leaves it alone: it is not ours to rewrite
	must(t, StripWebP(p, false))
	if !bytes.Equal(mustRead(t, p), src) {
		t.Fatal("unreadable metadata was touched by a strip of ours")
	}
	must(t, WriteWebP(p, map[string]string{KeyParameters: "x Steps: 3", KeyRecipe: `{"v":1}`}))
	b, _ := ReadWebP(p)
	if b.Parameters != "x Steps: 3" || b.Recipe != `{"v":1}` {
		t.Fatalf("%+v", b)
	}
	if bytes.Contains(mustRead(t, p), []byte("not xml")) {
		t.Fatal("the unreadable XMP should have been replaced")
	}
}

func TestWebPHostileInputs(t *testing.T) {
	good := webpRIFF(vp8xChunk(0x0C, 40, 30), vp8Chunk(40, 30, false), webpChunkBytes("EXIF", foreignEXIF()), webpChunkBytes("XMP ", foreignXMP(` veritmo:recipe="{}"`)))
	mut := func(f func(b []byte) []byte) []byte { return f(append([]byte(nil), good...)) }
	cases := map[string][]byte{
		"empty":       nil,
		"not riff":    mut(func(b []byte) []byte { b[0] = 'X'; return b }),
		"not webp":    mut(func(b []byte) []byte { b[8] = 'X'; return b }),
		"chunk big":   mut(func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:], 0xFFFFFFF0); return b }),
		"riff small":  mut(func(b []byte) []byte { binary.LittleEndian.PutUint32(b[4:], 14); return b }),
		"truncated":   good[:len(good)-9],
		"vp8x short":  webpRIFF(webpChunkBytes("VP8X", []byte{1, 2}), vp8Chunk(4, 4, false)),
		"no chunks":   webpRIFF(),
		"junk image":  webpRIFF(webpChunkBytes("JUNK", []byte("abcd"))),
		"bad vp8":     webpRIFF(webpChunkBytes("VP8 ", []byte("short"))),
		"bad exif":    webpRIFF(vp8xChunk(0x08, 40, 30), vp8Chunk(40, 30, false), webpChunkBytes("EXIF", []byte("II*\x00\xff\xff\xff\xff"))),
		"exif count":  webpRIFF(vp8xChunk(0x08, 40, 30), vp8Chunk(40, 30, false), webpChunkBytes("EXIF", []byte("II*\x00\x08\x00\x00\x00\xff\xff"))),
		"exif offset": webpRIFF(vp8xChunk(0x08, 40, 30), vp8Chunk(40, 30, false), webpChunkBytes("EXIF", []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x92\x86\x00\x07\xff\xff\xff\xff\x7f\xff\xff\xff\x00\x00\x00\x00"))),
	}
	var many []byte
	for i := 0; i < webpMaxChunks+10; i++ {
		many = append(many, webpChunkBytes("JUNK", []byte{1, 2})...)
	}
	cases["too many chunks"] = webpRIFF(append([][]byte{vp8Chunk(4, 4, false)}, many)...)
	for name, data := range cases {
		p := writeTemp(t, "h.webp", data)
		_, _ = ReadWebP(p) // no panic
		err := WriteWebP(p, map[string]string{KeyRecipe: `{"v":1}`, KeyParameters: "p"})
		if err != nil && !bytes.Equal(mustRead(t, p), data) {
			t.Errorf("%s: a failed write touched the file", name)
		}
		_ = StripWebP(p, true)
	}
	for _, name := range []string{"not riff", "not webp", "empty", "chunk big", "truncated", "no chunks", "vp8x short", "bad vp8", "junk image", "too many chunks"} {
		p := writeTemp(t, "e.webp", cases[name])
		if err := WriteWebP(p, map[string]string{KeyRecipe: `{"v":1}`}); err == nil {
			t.Errorf("%s: write gave no error", name)
		}
	}
	// every truncation of a valid file reads without a panic
	for n := 0; n < len(good); n++ {
		p := writeTemp(t, "t.webp", good[:n])
		_, _ = ReadWebP(p)
	}
	// a big XMP is not read
	huge := webpRIFF(vp8xChunk(0x04, 40, 30), vp8Chunk(40, 30, false), webpChunkBytes("XMP ", bytes.Repeat([]byte{'a'}, webpMaxMeta+2)))
	if b, err := ReadWebP(writeTemp(t, "big.webp", huge)); err != nil || !b.Empty() {
		t.Fatalf("%+v %v", b, err)
	}
}

func TestXMPAttributesAreEscaped(t *testing.T) {
	v := "line1\nline2\t\"q\" 'a' & <b> \r end\x01"
	x := xmpWith(nil, map[string]string{"recipe": v})
	if strings.ContainsAny(strings.SplitN(string(x), `veritmo:recipe="`, 2)[1][:len(`line1`)+5], "\n") || strings.Contains(string(x), "\x01") {
		t.Fatalf("not escaped: %s", x)
	}
	got := xmpValues(x)["recipe"]
	if got != "line1\nline2\t\"q\" 'a' & <b> \r end" {
		t.Fatalf("got %q", got)
	}
	if xmpWith(x, map[string]string{"recipe": ""}) != nil {
		t.Fatal("an XMP of only our attributes should disappear when they do")
	}
}
