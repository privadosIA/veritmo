package recipe

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"

	"veritmo/internal/project/genmeta"
)

// MP3: the layers are ID3v2 `TXXX` frames whose description is the key (design D2). The tag is rewritten in the version it already has (2.3 or 2.4); every
// other frame is copied as it was and the MPEG data after the tag is never touched.

const (
	id3HeaderLen = 10
	id3MaxTag    = 64 << 20 // the largest tag that is rewritten (cover art included)
	id3MaxFrames = 4096     // frames walked by the reader
)

// layerValues keeps the layers a container stores (recipe and dataset), each ready to write: EncodeValue is applied, and an empty value stays empty, which
// means "remove it" to every audio writer. Other keys (the A1111 parameters) are not kept in audio.
func layerValues(texts map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range []string{KeyRecipe, KeyDataset} {
		v, ok := texts[k]
		if !ok {
			continue
		}
		enc, err := EncodeValue(v)
		if err != nil {
			return nil, err
		}
		out[k] = enc
	}
	return out, nil
}

// layerKey is the canonical key (veritmo.recipe, veritmo.dataset) of a tag name in any case and with "_" or ".", or "".
func layerKey(k string) string {
	k = strings.ReplaceAll(strings.ToLower(k), "_", ".")
	if k == KeyRecipe || k == KeyDataset {
		return k
	}
	return ""
}

// blobFromLayers decodes the raw values found in a container; a value that does not decode is left out.
func blobFromLayers(m map[string]string) Blob {
	var b Blob
	for k, v := range m {
		s, err := DecodeValue(v)
		if err != nil {
			continue
		}
		switch layerKey(k) {
		case KeyRecipe:
			b.Recipe = s
		case KeyDataset:
			b.Dataset = s
		}
	}
	return b
}

// parseID3Header reads the 10 bytes of an ID3v2 header: version, flags and the size of the tag without its header.
func parseID3Header(b []byte) (ver, flags byte, size int, ok bool) {
	if len(b) < id3HeaderLen || string(b[:3]) != "ID3" || b[3] == 0xFF || b[4] == 0xFF {
		return 0, 0, 0, false
	}
	size, ok = syncsafe(b[6:10])
	if !ok {
		return 0, 0, 0, false
	}
	return b[3], b[5], size, true
}

func syncsafe(b []byte) (int, bool) {
	n := 0
	for _, c := range b[:4] {
		if c&0x80 != 0 {
			return 0, false
		}
		n = n<<7 | int(c)
	}
	return n, true
}

func putSyncsafe(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// id3FrameSize is the size of the data of a frame whose header is h, in the way the tag version writes it.
func id3FrameSize(ver byte, h []byte) (int, bool) {
	if ver == 4 {
		return syncsafe(h[4:8])
	}
	n := binary.BigEndian.Uint32(h[4:8])
	return int(n), n <= 1<<31
}

func validFrameID(id []byte) bool {
	for _, c := range id {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// WriteMP3 puts the layers in the ID3v2 tag of the MP3 at path (a file without a tag gets a new 2.4 one); a key whose value is "" is removed. The other
// frames and the audio are kept byte for byte. A tag that cannot be rewritten safely (unsynchronisation, extended header, footer, version 2.2) is an
// error and the file stays as it was. The file is replaced through a temporary file next to it.
func WriteMP3(path string, texts map[string]string) error {
	layers, err := layerValues(texts)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if len(layers) == 0 {
		return nil
	}
	fail := func(format string, a ...any) error {
		return fmt.Errorf("%s: %s", filepath.Base(path), fmt.Sprintf(format, a...))
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	head := make([]byte, id3HeaderLen)
	n, _ := io.ReadFull(f, head)
	head = head[:n]

	ver, audioStart := byte(4), int64(0)
	var kept []byte
	touched := false
	if v, flags, size, ok := parseID3Header(head); ok {
		switch {
		case v != 3 && v != 4:
			return fail("ID3v2.%d tags are not rewritten", v)
		case flags&0x80 != 0:
			return fail("the ID3 tag is unsynchronised: not rewritten")
		case flags&0x40 != 0:
			return fail("the ID3 tag has an extended header: not rewritten")
		case flags&0x10 != 0:
			return fail("the ID3 tag has a footer: not rewritten")
		case size > id3MaxTag || int64(id3HeaderLen+size) > fi.Size():
			return fail("the ID3 tag is truncated or too large")
		}
		body := make([]byte, size)
		if _, err := f.ReadAt(body, id3HeaderLen); err != nil {
			return fail("the ID3 tag is truncated")
		}
		kept, touched, err = keepID3Frames(body, v, layers)
		if err != nil {
			return fail("%v", err)
		}
		ver, audioStart = v, int64(id3HeaderLen+size)
	} else if len(head) < 2 || head[0] != 0xFF || head[1]&0xE0 != 0xE0 {
		return fail("not an MP3 (no ID3 tag, no MPEG frame)")
	}

	var added []byte
	keys := make([]string, 0, len(layers))
	for k, v := range layers {
		if v != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		added = append(added, id3TXXX(ver, k, layers[k])...)
	}
	if len(added) == 0 && !touched {
		return nil // nothing to remove, nothing to add
	}
	frames := append(kept, added...)
	if len(frames) > 0x0FFFFFFF {
		return fail("the ID3 tag would be too large")
	}

	mode := fi.Mode().Perm()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".recipe-*"+filepath.Ext(path))
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // a no-op once renamed
	w := bufio.NewWriterSize(tmp, 1<<20)
	if len(frames) > 0 { // a tag with no frame left is not written at all
		w.WriteString("ID3")
		w.Write([]byte{ver, 0, 0})
		w.Write(putSyncsafe(len(frames)))
		w.Write(frames)
	}
	if _, err := f.Seek(audioStart, io.SeekStart); err != nil {
		tmp.Close()
		return err
	}
	if _, err := io.Copy(w, f); err != nil {
		tmp.Close()
		return err
	}
	if err := w.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// keepID3Frames walks the frames of a tag body and returns every frame as it was, without the TXXX frames of the layers being written (touched says whether
// there was one). The padding after the last frame is dropped. A body that does not parse is an error.
func keepID3Frames(body []byte, ver byte, layers map[string]string) (kept []byte, touched bool, err error) {
	pos := 0
	for count := 0; pos+id3HeaderLen <= len(body) && body[pos] != 0; count++ {
		if count >= id3MaxFrames {
			return nil, false, errors.New("the ID3 tag lists too many frames")
		}
		h := body[pos : pos+id3HeaderLen]
		size, ok := id3FrameSize(ver, h)
		if !ok || !validFrameID(h[:4]) {
			return nil, false, errors.New("the ID3 tag has a damaged frame header")
		}
		end := pos + id3HeaderLen + size
		if end > len(body) || end < pos {
			return nil, false, errors.New("the ID3 tag has a frame past its end")
		}
		if string(h[:4]) == "TXXX" {
			if desc, _, ok := id3SplitTXXX(body[pos+id3HeaderLen : end]); ok {
				if _, mine := layers[desc]; mine && (desc == KeyRecipe || desc == KeyDataset) {
					touched = true
					pos = end
					continue
				}
			}
		}
		kept = append(kept, body[pos:end]...)
		pos = end
	}
	return kept, touched, nil
}

// id3TXXX makes the frame of one layer, in the text encoding the version favours: UTF-8 in 2.4, UTF-16 with a BOM in 2.3.
func id3TXXX(ver byte, desc, value string) []byte {
	var body []byte
	if ver == 4 {
		body = append(body, 3)
		body = append(body, desc...)
		body = append(body, 0)
		body = append(body, value...)
	} else {
		body = append(body, 1)
		body = append(body, utf16Bytes(desc)...)
		body = append(body, 0, 0)
		body = append(body, utf16Bytes(value)...)
	}
	h := make([]byte, id3HeaderLen)
	copy(h, "TXXX")
	if ver == 4 {
		copy(h[4:8], putSyncsafe(len(body)))
	} else {
		binary.BigEndian.PutUint32(h[4:8], uint32(len(body)))
	}
	return append(h, body...)
}

// utf16Bytes is s as UTF-16 little endian with a BOM.
func utf16Bytes(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2, 2+2*len(u))
	out[0], out[1] = 0xFF, 0xFE
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// id3SplitTXXX reads the data of a TXXX frame: text encoding, description, value.
func id3SplitTXXX(b []byte) (desc, value string, ok bool) {
	if len(b) < 2 {
		return "", "", false
	}
	enc, rest := b[0], b[1:]
	switch enc {
	case 0, 3:
		i := bytes.IndexByte(rest, 0)
		if i < 0 {
			return "", "", false
		}
		return id3Text(enc, rest[:i]), id3Text(enc, rest[i+1:]), true
	case 1, 2:
		i := -1
		for j := 0; j+1 < len(rest); j += 2 {
			if rest[j] == 0 && rest[j+1] == 0 {
				i = j
				break
			}
		}
		if i < 0 {
			return "", "", false
		}
		return id3Text(enc, rest[:i]), id3Text(enc, rest[i+2:]), true
	}
	return "", "", false
}

// id3Text decodes one string of a frame (UTF-16 with or without BOM, Latin-1, UTF-8) and cuts it at the first NUL.
func id3Text(enc byte, b []byte) string {
	var s string
	switch enc {
	case 0:
		r := make([]rune, len(b))
		for i, c := range b {
			r[i] = rune(c)
		}
		s = string(r)
	case 1, 2:
		le := enc == 1
		if len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE {
			le, b = true, b[2:]
		} else if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
			le, b = false, b[2:]
		}
		u := make([]uint16, len(b)/2)
		for i := range u {
			if le {
				u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
			} else {
				u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
			}
		}
		s = string(utf16.Decode(u))
	default:
		s = strings.ToValidUTF8(string(b), "")
	}
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return s
}

// ReadMP3 reads the layers of an MP3 from its ID3v2 tag with the bounds of an untrusted file: frames are walked by seeking (a cover picture is never read),
// at most genmeta.MaxInspect bytes of TXXX frames are looked at, and a file with no tag, or one that does not parse, yields an empty blob.
func ReadMP3(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Blob{}, err
	}
	head := make([]byte, id3HeaderLen)
	if n, _ := io.ReadFull(f, head); n < id3HeaderLen {
		return Blob{}, nil
	}
	ver, flags, size, ok := parseID3Header(head)
	if !ok || (ver != 3 && ver != 4) || flags&0x80 != 0 {
		return Blob{}, nil
	}
	pos, end := int64(id3HeaderLen), int64(id3HeaderLen+size)
	if end > fi.Size() {
		end = fi.Size()
	}
	if flags&0x40 != 0 { // an extended header is skipped
		var h [4]byte
		if _, err := f.ReadAt(h[:], pos); err != nil {
			return Blob{}, nil
		}
		if ver == 4 {
			n, ok := syncsafe(h[:])
			if !ok || n < 6 {
				return Blob{}, nil
			}
			pos += int64(n)
		} else {
			pos += 4 + int64(binary.BigEndian.Uint32(h[:]))
		}
	}
	found := map[string]string{}
	budget := int64(genmeta.MaxInspect)
	for count := 0; count < id3MaxFrames && pos+id3HeaderLen <= end; count++ {
		h := make([]byte, id3HeaderLen)
		if _, err := f.ReadAt(h, pos); err != nil || h[0] == 0 {
			break
		}
		size, ok := id3FrameSize(ver, h)
		next := pos + id3HeaderLen + int64(size)
		if !ok || !validFrameID(h[:4]) || next > end {
			break
		}
		// a frame with a format flag (compression, encryption, its own unsynchronisation) is not one this package wrote
		if string(h[:4]) == "TXXX" && h[9] == 0 && size > 1 && int64(size) <= budget {
			budget -= int64(size)
			data := make([]byte, size)
			if _, err := f.ReadAt(data, pos+id3HeaderLen); err != nil {
				break
			}
			if desc, val, ok := id3SplitTXXX(data); ok && layerKey(desc) != "" {
				found[desc] = val
			}
		}
		pos = next
	}
	return blobFromLayers(found), nil
}
