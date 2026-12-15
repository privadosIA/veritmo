package recipe

import (
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// A WebP is a RIFF file: "RIFF", the size, "WEBP" and chunks [fourcc, LE size, payload, a pad byte when the size is odd] (design D2). The A1111 text goes in an
// EXIF chunk (UserComment, as genmeta reads it) and the recipe and the dataset in an XMP chunk, as attributes of the veritmo namespace. Metadata needs the
// extended format: a simple file (VP8 or VP8L first) gets a VP8X chunk in front of it, and its flags say which of EXIF and XMP are there.
const (
	webpMaxChunks = 4096    // chunks walked at most
	webpMaxMeta   = 4 << 20 // an EXIF or XMP chunk read at most
	webpFlagAlpha = 0x10
	webpFlagExif  = 0x08
	webpFlagXMP   = 0x04
	xmpNS         = "https://veritmo.dev/ns/1.0/"
)

type webpChunk struct {
	fourcc string
	off    int64 // of the payload
	size   int64
}

// webpWalk lists the chunks of a RIFF/WEBP file. On a damaged file it returns the chunks found before the damage and an error.
func webpWalk(r io.ReaderAt, size int64) ([]webpChunk, error) {
	var h [12]byte
	if _, err := r.ReadAt(h[:], 0); err != nil || string(h[:4]) != "RIFF" || string(h[8:12]) != "WEBP" {
		return nil, errors.New("not a WebP")
	}
	limit := size
	if l := 8 + int64(binary.LittleEndian.Uint32(h[4:8])); l < limit {
		limit = l
	}
	var out []webpChunk
	for pos := int64(12); pos+8 <= limit; {
		if len(out) >= webpMaxChunks {
			return out, fmt.Errorf("the WebP has more than %d chunks", webpMaxChunks)
		}
		var ch [8]byte
		if _, err := r.ReadAt(ch[:], pos); err != nil {
			return out, errors.New("the WebP is truncated")
		}
		n := int64(binary.LittleEndian.Uint32(ch[4:8]))
		if pos+8+n > limit {
			return out, errors.New("the WebP is truncated")
		}
		out = append(out, webpChunk{string(ch[:4]), pos + 8, n})
		pos += 8 + n + n%2
	}
	return out, nil
}

// ReadWebP reads the layers of a WebP with the bounds of an untrusted file (at most 4096 chunks walked, an EXIF or XMP chunk of at most 4 MiB). A file with
// none yields an empty blob; one that is not a WebP, an error.
func ReadWebP(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Blob{}, err
	}
	chunks, err := webpWalk(f, fi.Size())
	if len(chunks) == 0 && err != nil {
		return Blob{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	var b Blob
	for _, c := range chunks {
		if c.size > webpMaxMeta || (c.fourcc != "EXIF" && c.fourcc != "XMP ") {
			continue
		}
		data := make([]byte, c.size)
		if _, err := f.ReadAt(data, c.off); err != nil {
			continue
		}
		if c.fourcc == "EXIF" && b.Parameters == "" {
			b.Parameters = exifParameters(data)
			continue
		}
		if c.fourcc == "XMP " {
			for name, v := range xmpValues(data) {
				if s, err := DecodeValue(v); err == nil {
					if name == "recipe" && b.Recipe == "" {
						b.Recipe = s
					} else if name == "dataset" && b.Dataset == "" {
						b.Dataset = s
					}
				}
			}
		}
	}
	return b, nil
}

// WriteWebP puts the layers in the WebP at path: the parameters in an EXIF UserComment, the recipe and the dataset in XMP attributes. A key with a "" value is
// removed; a key left out is not touched. The EXIF and XMP of other tools are kept when they can be read safely and replaced when they cannot. The file is
// rewritten through a temporary file and renamed; on any failure it stays as it was.
func WriteWebP(path string, texts map[string]string) error {
	attrs := map[string]string{}
	for k, name := range map[string]string{KeyRecipe: "recipe", KeyDataset: "dataset"} {
		v, ok := texts[k]
		if !ok {
			continue
		}
		if v != "" {
			e, err := EncodeValue(v)
			if err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(path), err)
			}
			v = e
		}
		attrs[name] = v
	}
	params, hasParams := texts[KeyParameters]
	if len(attrs) == 0 && !hasParams {
		return nil
	}
	if len(params) > webpMaxMeta/2 {
		return fmt.Errorf("%s: the parameters text is %d bytes, over the %d allowed", filepath.Base(path), len(params), webpMaxMeta/2)
	}
	return webpRewrite(path, func(exif, xmp []byte) webpEdit {
		var e webpEdit
		if hasParams {
			e.setExif, e.exif = true, exifWithComment(exif, params)
		}
		if len(attrs) > 0 {
			e.setXMP, e.xmp = true, xmpWith(xmp, attrs)
		}
		return e
	})
}

// StripWebP removes from a WebP the layers of this program (the XMP attributes and the UserComment text); with all, every EXIF and XMP chunk goes. The file is
// rewritten only when something was removed.
func StripWebP(path string, all bool) error {
	return webpRewrite(path, func(exif, xmp []byte) webpEdit {
		if all {
			return webpEdit{setExif: true, setXMP: true}
		}
		return webpEdit{
			setExif: exif != nil, exif: exifWithComment(exif, ""),
			setXMP: xmp != nil, xmp: xmpWith(xmp, map[string]string{"recipe": "", "dataset": ""}),
		}
	})
}

// webpEdit says what the EXIF and XMP chunks become: a chunk set keeps the payload given (nil: none), one not set is copied as it is.
type webpEdit struct {
	setExif, setXMP bool
	exif, xmp       []byte
}

// webpRewrite reads the chunks of the file at path, asks edit for the new EXIF and XMP payloads (nil when the chunk is absent or larger than the bound) and
// rewrites the file when anything differs: VP8X first, the image chunks as they were, then EXIF, then XMP.
func webpRewrite(path string, edit func(exif, xmp []byte) webpEdit) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	name := filepath.Base(path)
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	chunks, err := webpWalk(f, fi.Size())
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if len(chunks) == 0 {
		return fmt.Errorf("%s: the WebP has no chunks", name)
	}
	var vp8x *webpChunk
	var exifs, xmps, rest []webpChunk
	for i := range chunks {
		c := chunks[i]
		switch {
		case c.fourcc == "VP8X" && i == 0:
			vp8x = &chunks[i]
		case c.fourcc == "EXIF":
			exifs = append(exifs, c)
		case c.fourcc == "XMP ":
			xmps = append(xmps, c)
		default:
			rest = append(rest, c)
		}
	}
	var oldExif, oldXMP []byte
	load := func(cs []webpChunk) []byte {
		if len(cs) == 0 || cs[0].size > webpMaxMeta {
			return nil
		}
		b := make([]byte, cs[0].size)
		if _, err := f.ReadAt(b, cs[0].off); err != nil {
			return nil
		}
		return b
	}
	oldExif, oldXMP = load(exifs), load(xmps)
	e := edit(oldExif, oldXMP)

	// what changes?
	same := func(set bool, cs []webpChunk, old, nu []byte) bool {
		if !set {
			return true
		}
		if nu == nil {
			return len(cs) == 0
		}
		return len(cs) == 1 && old != nil && string(old) == string(nu)
	}
	changed := !same(e.setExif, exifs, oldExif, e.exif) || !same(e.setXMP, xmps, oldXMP, e.xmp)
	hasExif := len(exifs) > 0
	if e.setExif {
		hasExif = e.exif != nil
	}
	hasXMP := len(xmps) > 0
	if e.setXMP {
		hasXMP = e.xmp != nil
	}
	flagBits := byte(0)
	if hasExif {
		flagBits |= webpFlagExif
	}
	if hasXMP {
		flagBits |= webpFlagXMP
	}

	var head []byte // the VP8X payload written, nil when the file stays simple
	switch {
	case vp8x != nil:
		if vp8x.size < 10 {
			return fmt.Errorf("%s: the VP8X chunk is %d bytes", name, vp8x.size)
		}
		head = make([]byte, vp8x.size)
		if _, err := f.ReadAt(head, vp8x.off); err != nil {
			return fmt.Errorf("%s: the WebP is truncated", name)
		}
		nf := head[0]&^(webpFlagExif|webpFlagXMP) | flagBits
		if nf != head[0] {
			changed = true
		}
		head[0] = nf
	case flagBits != 0:
		var err error
		if head, err = webpCanvas(f, rest[0], flagBits); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		changed = true
	}
	if !changed {
		return nil
	}

	// the order and the size
	type part struct {
		c    webpChunk
		data []byte // when set, the chunk is made here and not copied
	}
	var parts []part
	if head != nil {
		parts = append(parts, part{c: webpChunk{"VP8X", 0, int64(len(head))}, data: head})
	}
	for _, c := range rest {
		parts = append(parts, part{c: c})
	}
	addMeta := func(set bool, fourcc string, cs []webpChunk, nu []byte) {
		if set {
			if nu != nil {
				parts = append(parts, part{c: webpChunk{fourcc, 0, int64(len(nu))}, data: nu})
			}
			return
		}
		for _, c := range cs {
			parts = append(parts, part{c: c})
		}
	}
	addMeta(e.setExif, "EXIF", exifs, e.exif)
	addMeta(e.setXMP, "XMP ", xmps, e.xmp)
	riff := int64(4)
	for _, p := range parts {
		riff += 8 + p.c.size + p.c.size%2
	}
	if riff > 1<<32-2 {
		return fmt.Errorf("%s: the WebP would be over 4 GiB", name)
	}
	return streamReplace(path, func(w io.Writer) error {
		hdr := make([]byte, 12)
		copy(hdr, "RIFF")
		binary.LittleEndian.PutUint32(hdr[4:8], uint32(riff))
		copy(hdr[8:], "WEBP")
		if _, err := w.Write(hdr); err != nil {
			return err
		}
		for _, p := range parts {
			var ch [8]byte
			copy(ch[:4], p.c.fourcc)
			binary.LittleEndian.PutUint32(ch[4:8], uint32(p.c.size))
			if _, err := w.Write(ch[:]); err != nil {
				return err
			}
			if p.data != nil {
				if _, err := w.Write(p.data); err != nil {
					return err
				}
			} else if _, err := io.Copy(w, io.NewSectionReader(f, p.c.off, p.c.size)); err != nil {
				return err
			}
			if p.c.size%2 == 1 {
				if _, err := w.Write([]byte{0}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// webpCanvas makes the VP8X payload of a simple file from its image chunk: the flags, then the canvas size minus one (24 bits each, little endian).
func webpCanvas(r io.ReaderAt, img webpChunk, flags byte) ([]byte, error) {
	var p [10]byte
	n, _ := r.ReadAt(p[:min(int64(len(p)), img.size)], img.off)
	var w, h int
	switch img.fourcc {
	case "VP8 ":
		if n < 10 || p[3] != 0x9d || p[4] != 0x01 || p[5] != 0x2a {
			return nil, errors.New("the VP8 frame has no start code")
		}
		w = int(binary.LittleEndian.Uint16(p[6:8]) & 0x3fff)
		h = int(binary.LittleEndian.Uint16(p[8:10]) & 0x3fff)
	case "VP8L":
		if n < 5 || p[0] != 0x2f {
			return nil, errors.New("the VP8L frame has no signature")
		}
		bits := binary.LittleEndian.Uint32(p[1:5])
		w, h = int(bits&0x3fff)+1, int(bits>>14&0x3fff)+1
		if bits>>28&1 == 1 {
			flags |= webpFlagAlpha
		}
	default:
		return nil, fmt.Errorf("the first chunk is %q: not a WebP image", img.fourcc)
	}
	if w < 1 || h < 1 {
		return nil, errors.New("the WebP has no size")
	}
	out := make([]byte, 10)
	out[0] = flags
	out[4], out[5], out[6] = byte(w-1), byte((w-1)>>8), byte((w-1)>>16)
	out[7], out[8], out[9] = byte(h-1), byte((h-1)>>8), byte((h-1)>>16)
	return out, nil
}

// ---------------------------------------------------------------------------
// XMP
// ---------------------------------------------------------------------------

var (
	xmpValueRe  = regexp.MustCompile(`veritmo:(recipe|dataset)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	xmpDescRe   = regexp.MustCompile(`<rdf:Description[\s/>]`)
	xmpNSRe     = regexp.MustCompile(`\s+xmlns:veritmo\s*=\s*(?:"[^"]*"|'[^']*')`)
	xmpEmptyRe  = regexp.MustCompile(`(?s)^\s*(?:<\?xpacket[^>]*\?>)?\s*<x:xmpmeta[^>]*>\s*<rdf:RDF[^>]*>\s*<rdf:Description\s+rdf:about=(?:""|'')\s*/?>\s*(?:</rdf:Description>)?\s*</rdf:RDF>\s*</x:xmpmeta>\s*(?:<\?xpacket[^>]*\?>)?\s*$`)
	xmpAttrRe   = map[string]*regexp.Regexp{}
	xmpEscaper  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;", "\n", "&#10;", "\r", "&#13;", "\t", "&#9;")
	xmpValueSet = []string{"recipe", "dataset"}
)

func init() {
	for _, n := range xmpValueSet {
		xmpAttrRe[n] = regexp.MustCompile(`\s+veritmo:` + n + `\s*=\s*(?:"[^"]*"|'[^']*')`)
	}
}

// xmpValues returns the veritmo attributes of an XMP packet, unescaped.
func xmpValues(x []byte) map[string]string {
	out := map[string]string{}
	for _, m := range xmpValueRe.FindAllSubmatch(x, -1) {
		v := m[2]
		if v == nil {
			v = m[3]
		}
		if _, ok := out[string(m[1])]; !ok {
			out[string(m[1])] = html.UnescapeString(string(v))
		}
	}
	return out
}

// xmpAttrEscape escapes a value for a double-quoted XML attribute; control characters XML cannot hold are dropped.
func xmpAttrEscape(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\n' && r != '\r' && r != '\t' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	return xmpEscaper.Replace(s)
}

// xmpWith sets (non-empty value) or removes ("") the named veritmo attributes of an XMP packet, leaving the rest of it as it was. A packet with no
// rdf:Description to put them on is replaced. It returns nil when nothing of use is left.
func xmpWith(old []byte, attrs map[string]string) []byte {
	x := string(old)
	var add strings.Builder
	for _, n := range xmpValueSet {
		if v := attrs[n]; v != "" {
			add.WriteString(` veritmo:` + n + `="` + xmpAttrEscape(v) + `"`)
		}
	}
	if x != "" && !xmpDescRe.MatchString(x) {
		if add.Len() == 0 {
			return old // not a packet this can edit safely, and nothing of ours to take out of it
		}
		x = "" // replaced
	}
	if x == "" {
		if add.Len() == 0 {
			return nil
		}
		return []byte(`<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description rdf:about="" xmlns:veritmo="` +
			xmpNS + `"` + add.String() + `/></rdf:RDF></x:xmpmeta>`)
	}
	for n := range attrs {
		if re := xmpAttrRe[n]; re != nil {
			x = re.ReplaceAllString(x, "")
		}
	}
	if add.Len() > 0 {
		const tag = "<rdf:Description"
		i := strings.Index(x, tag)
		decl := ` xmlns:veritmo="` + xmpNS + `"`
		if strings.Contains(xmpStartTag(x[i:]), "xmlns:veritmo") {
			decl = ""
		}
		x = x[:i+len(tag)] + decl + add.String() + x[i+len(tag):]
	}
	if !strings.Contains(x, "veritmo:") {
		x = xmpNSRe.ReplaceAllString(x, "")
	}
	if xmpEmptyRe.MatchString(x) {
		return nil
	}
	return []byte(x)
}

// xmpStartTag returns the start tag at the beginning of s, up to the '>' that is outside the quotes.
func xmpStartTag(s string) string {
	var q byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case q != 0:
			if c == q {
				q = 0
			}
		case c == '"' || c == '\'':
			q = c
		case c == '>':
			return s[:i+1]
		}
	}
	return s
}

// ---------------------------------------------------------------------------
// EXIF
// ---------------------------------------------------------------------------

type exifEntry struct {
	tag, typ uint16
	count    uint32
	val      []byte // little endian whatever the file's order
}

type exifDoc struct {
	bo        binary.ByteOrder
	ifd0, sub []exifEntry // the first IFD without its pointer to the Exif IFD, and the Exif IFD
	safe      bool        // false when something in it holds offsets that rebuilding would break (GPS, a thumbnail, a maker note)
}

// exifTypeSize is the size of one value of each TIFF type, and elem the unit that is byte-swapped.
var exifTypeSize = map[uint16][2]int{1: {1, 1}, 2: {1, 1}, 3: {2, 2}, 4: {4, 4}, 5: {8, 4}, 6: {1, 1}, 7: {1, 1}, 8: {2, 2}, 9: {4, 4}, 10: {8, 4}, 11: {4, 4}, 12: {8, 8}}

func parseExif(b []byte) (exifDoc, bool) {
	b = []byte(strings.TrimPrefix(string(b), "Exif\x00\x00"))
	var d exifDoc
	if len(b) < 8 {
		return d, false
	}
	switch string(b[:2]) {
	case "II":
		d.bo = binary.LittleEndian
	case "MM":
		d.bo = binary.BigEndian
	default:
		return d, false
	}
	if d.bo.Uint16(b[2:4]) != 42 {
		return d, false
	}
	d.safe = true
	subOff := -1
	list, next, ok := exifIFD(b, int(d.bo.Uint32(b[4:8])), d.bo, &d.safe)
	if !ok {
		return d, false
	}
	if next != 0 {
		d.safe = false
	}
	for _, e := range list {
		if e.tag == 0x8769 {
			if len(e.val) == 4 {
				subOff = int(binary.LittleEndian.Uint32(e.val))
			}
			continue
		}
		d.ifd0 = append(d.ifd0, e)
	}
	if subOff >= 0 {
		sub, next, ok := exifIFD(b, subOff, d.bo, &d.safe)
		if !ok {
			d.safe = false
		}
		if next != 0 {
			d.safe = false
		}
		d.sub = sub
	}
	return d, true
}

// exifIFD reads one IFD; offsets-bearing tags clear *safe.
func exifIFD(b []byte, off int, bo binary.ByteOrder, safe *bool) (list []exifEntry, next uint32, ok bool) {
	if off < 0 || off+2 > len(b) {
		return nil, 0, false
	}
	n := int(bo.Uint16(b[off : off+2]))
	if n > 256 || off+2+n*12+4 > len(b) {
		return nil, 0, false
	}
	next = bo.Uint32(b[off+2+n*12:])
	for i := 0; i < n; i++ {
		p := off + 2 + i*12
		e := exifEntry{tag: bo.Uint16(b[p:]), typ: bo.Uint16(b[p+2:]), count: bo.Uint32(b[p+4:])}
		switch e.tag {
		case 0x8825, 0xA005, 0x014A, 0x927C, 0x0201, 0x0202, 0x0111, 0x0117:
			*safe = false
		}
		ts, known := exifTypeSize[e.typ]
		if !known || uint64(e.count)*uint64(ts[0]) > uint64(len(b)) {
			*safe = false
			continue
		}
		size := int(e.count) * ts[0]
		var raw []byte
		if size <= 4 {
			raw = b[p+8 : p+8+size]
		} else {
			vo := int(bo.Uint32(b[p+8:]))
			if vo < 0 || vo+size > len(b) {
				*safe = false
				continue
			}
			raw = b[vo : vo+size]
		}
		e.val = append([]byte(nil), raw...)
		if bo != binary.ByteOrder(binary.LittleEndian) && ts[1] > 1 {
			for j := 0; j+ts[1] <= len(e.val); j += ts[1] {
				for a, z := j, j+ts[1]-1; a < z; a, z = a+1, z-1 {
					e.val[a], e.val[z] = e.val[z], e.val[a]
				}
			}
		}
		list = append(list, e)
	}
	return list, next, true
}

// exifBuild writes a little-endian TIFF with the first IFD (plus the pointer to the Exif IFD when there is one) and the Exif IFD.
func exifBuild(ifd0, sub []exifEntry) []byte {
	ifd0 = append([]exifEntry(nil), ifd0...)
	if len(sub) > 0 {
		ifd0 = append(ifd0, exifEntry{tag: 0x8769, typ: 4, count: 1, val: make([]byte, 4)})
	}
	sort.SliceStable(ifd0, func(i, j int) bool { return ifd0[i].tag < ifd0[j].tag })
	sub = append([]exifEntry(nil), sub...)
	sort.SliceStable(sub, func(i, j int) bool { return sub[i].tag < sub[j].tag })
	size := func(n int) int {
		if n == 0 {
			return 0
		}
		return 2 + n*12 + 4
	}
	subOff := 8 + size(len(ifd0))
	dataOff := subOff + size(len(sub))
	var data []byte
	table := func(es []exifEntry) []byte {
		t := make([]byte, 0, size(len(es)))
		t = binary.LittleEndian.AppendUint16(t, uint16(len(es)))
		for _, e := range es {
			t = binary.LittleEndian.AppendUint16(t, e.tag)
			t = binary.LittleEndian.AppendUint16(t, e.typ)
			t = binary.LittleEndian.AppendUint32(t, e.count)
			val := e.val
			if e.tag == 0x8769 {
				val = binary.LittleEndian.AppendUint32(nil, uint32(subOff))
			}
			if len(val) <= 4 {
				t = append(t, val...)
				t = append(t, make([]byte, 4-len(val))...)
				continue
			}
			t = binary.LittleEndian.AppendUint32(t, uint32(dataOff+len(data)))
			data = append(data, val...)
			if len(val)%2 == 1 {
				data = append(data, 0)
			}
		}
		return binary.LittleEndian.AppendUint32(t, 0)
	}
	out := []byte("II*\x00\x08\x00\x00\x00")
	out = append(out, table(ifd0)...)
	out = append(out, table(sub)...)
	return append(out, data...)
}

// exifWithComment returns the EXIF payload with its UserComment set to text ("" removes it), keeping the rest of what was there when it can be read safely and
// replacing it when it cannot. nil means no EXIF is left; an EXIF with nothing to remove, or one that cannot be edited, is returned as it was.
func exifWithComment(old []byte, text string) []byte {
	doc, ok := parseExif(old)
	if old != nil && (!ok || !doc.safe) {
		if text == "" {
			return old
		}
		doc = exifDoc{}
	}
	var sub []exifEntry
	found := false
	for _, e := range doc.sub {
		if e.tag == 0x9286 {
			found = true
			continue
		}
		sub = append(sub, e)
	}
	if text == "" && old != nil && !found {
		return old
	}
	if text != "" {
		v := append([]byte("ASCII\x00\x00\x00"), text...)
		sub = append(sub, exifEntry{tag: 0x9286, typ: 7, count: uint32(len(v)), val: v})
	}
	if len(doc.ifd0) == 0 && len(sub) == 0 {
		return nil
	}
	return exifBuild(doc.ifd0, sub)
}

// exifParameters returns the generation text of an EXIF payload: the UserComment, or an ImageDescription that looks like one.
func exifParameters(b []byte) string {
	doc, ok := parseExif(b)
	if !ok {
		return ""
	}
	for _, e := range doc.sub {
		if e.tag == 0x9286 && len(e.val) >= 8 {
			code, body := string(e.val[:8]), e.val[8:]
			switch {
			case strings.HasPrefix(code, "UNICODE"):
				order := doc.bo
				if len(body) >= 2 && body[0] == 0xFF && body[1] == 0xFE {
					order, body = binary.LittleEndian, body[2:]
				} else if len(body) >= 2 && body[0] == 0xFE && body[1] == 0xFF {
					order, body = binary.BigEndian, body[2:]
				}
				u := make([]uint16, len(body)/2)
				for i := range u {
					u[i] = order.Uint16(body[2*i:])
				}
				return strings.TrimRight(string(utf16.Decode(u)), "\x00")
			case strings.HasPrefix(code, "ASCII"), strings.HasPrefix(code, "\x00\x00\x00\x00"):
				return strings.TrimRight(strings.ToValidUTF8(string(body), ""), "\x00")
			}
		}
	}
	for _, e := range doc.ifd0 {
		if e.tag == 0x010E {
			if s := strings.TrimRight(strings.ToValidUTF8(string(e.val), ""), "\x00"); strings.Contains(s, "Steps:") {
				return s
			}
		}
	}
	return ""
}
