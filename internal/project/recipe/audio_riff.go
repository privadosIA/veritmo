package recipe

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// WAV: the layers are a RIFF chunk `vrtm` holding a JSON object of strings, with a LIST/INFO `ICMT` note that says where the recipe is (design D2). Players
// skip chunks they do not know; `fmt ` and `data` are never touched, and the file is never read whole (a WAV can be hundreds of megabytes).

const (
	riffNote      = "Made with Veritmo: the recipe is in the vrtm chunk"
	riffMaxChunks = 4096    // chunks walked
	riffMaxVrtm   = 8 << 20 // the largest vrtm chunk read or written
)

var (
	errNotWAV         = errors.New("not a WAV file")
	errRIFFTruncated  = errors.New("the WAV is truncated")
	errRIFFTooManyChk = errors.New("the WAV lists too many chunks")
)

// riffChunk is a chunk by the offset of its header. padded is false for the last chunk of a file that lacks the pad byte of an odd size.
type riffChunk struct {
	id     string
	off    int64
	size   int64
	padded bool
}

func (c riffChunk) end() int64 {
	e := c.off + 8 + c.size
	if c.size&1 == 1 && c.padded {
		e++
	}
	return e
}

// walkRIFF lists the chunks of a WAV by reading only their headers. end is where the last chunk ends (what follows, an ID3 tag or stray bytes, is outside
// the RIFF). On errRIFFTruncated and errRIFFTooManyChk the chunks found so far are returned too.
func walkRIFF(f io.ReaderAt, fileSize int64) (chunks []riffChunk, end int64, err error) {
	var h [12]byte
	if n, _ := f.ReadAt(h[:], 0); n < 12 {
		return nil, 0, errNotWAV
	}
	switch string(h[:4]) {
	case "RIFF":
	case "RF64", "BW64":
		return nil, 0, errors.New("RF64 WAV files are not supported")
	default:
		return nil, 0, errNotWAV
	}
	if string(h[8:12]) != "WAVE" {
		return nil, 0, errNotWAV
	}
	limit := fileSize
	if declared := int64(binary.LittleEndian.Uint32(h[4:8])) + 8; declared >= 12 && declared < fileSize {
		limit = declared // something follows the RIFF
	}
	pos := int64(12)
	for pos+8 <= limit {
		if len(chunks) >= riffMaxChunks {
			return chunks, pos, errRIFFTooManyChk
		}
		var ch [8]byte
		if _, err := f.ReadAt(ch[:], pos); err != nil {
			return chunks, pos, errRIFFTruncated
		}
		size := int64(binary.LittleEndian.Uint32(ch[4:8]))
		if pos+8+size > limit {
			return chunks, pos, errRIFFTruncated
		}
		c := riffChunk{id: string(ch[:4]), off: pos, size: size, padded: true}
		if size&1 == 1 && pos+8+size+1 > limit {
			c.padded = false
		}
		chunks = append(chunks, c)
		pos = c.end()
	}
	return chunks, pos, nil
}

// riffChunkBytes is a chunk with its header and pad byte.
func riffChunkBytes(id string, body []byte) []byte {
	out := make([]byte, 8, 9+len(body))
	copy(out, id)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(body)))
	out = append(out, body...)
	if len(body)&1 == 1 {
		out = append(out, 0)
	}
	return out
}

// riffNoteChunk is the LIST/INFO chunk with the ICMT note, which is written whole and found again by its exact bytes.
func riffNoteChunk() []byte {
	sub := riffChunkBytes("ICMT", append([]byte(riffNote), 0))
	return riffChunkBytes("LIST", append([]byte("INFO"), sub...))
}

// WriteWAV puts the layers in the WAV at path as the JSON of a `vrtm` chunk at the end of the file, with a LIST/INFO `ICMT` note beside it (added once, only
// while a layer is written); a key whose value is "" is removed, and the chunk and the note with the last one. A `vrtm` chunk at the end is replaced in
// place; any other is rewritten through a temporary file. RF64 and files that are not WAV are an error, and the file stays as it was.
func WriteWAV(path string, texts map[string]string) error {
	layers, err := layerValues(texts)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if len(layers) == 0 {
		return nil
	}
	fail := func(err error) error { return fmt.Errorf("%s: %w", filepath.Base(path), err) }
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	size := fi.Size()
	chunks, end, err := walkRIFF(f, size)
	if err != nil {
		return fail(err)
	}

	merged := map[string]string{}
	note := riffNoteChunk()
	remove := make([]bool, len(chunks))
	noteAt := -1
	for i, c := range chunks {
		switch {
		case c.id == "vrtm":
			remove[i] = true
			if c.size > riffMaxVrtm {
				return fail(errors.New("the vrtm chunk is too large"))
			}
			body := make([]byte, c.size)
			if _, err := f.ReadAt(body, c.off+8); err != nil {
				return fail(errRIFFTruncated)
			}
			var old map[string]string
			if json.Unmarshal(body, &old) == nil { // a chunk that is not ours is replaced
				for k, v := range old {
					merged[k] = v
				}
			}
		case c.id == "LIST" && c.size == int64(len(note)-8):
			body := make([]byte, c.size)
			if _, err := f.ReadAt(body, c.off+8); err == nil && bytes.Equal(body, note[8:]) {
				if noteAt < 0 {
					noteAt = i
				} else {
					remove[i] = true // never two notes
				}
			}
		}
	}
	for k, v := range layers {
		if v == "" {
			delete(merged, k)
		} else {
			merged[k] = v
		}
	}
	want := len(merged) > 0
	if !want && noteAt >= 0 {
		remove[noteAt] = true
	}
	var added []byte
	if want {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(merged); err != nil {
			return fail(err)
		}
		body := bytes.TrimRight(buf.Bytes(), "\n")
		if len(body) > riffMaxVrtm {
			return fail(errors.New("the vrtm chunk would be too large"))
		}
		if noteAt < 0 {
			added = append(added, note...)
		}
		added = append(added, riffChunkBytes("vrtm", body)...)
	}
	first := len(chunks) // the first chunk to remove
	for i := len(chunks) - 1; i >= 0; i-- {
		if remove[i] {
			first = i
		}
	}
	if first == len(chunks) && len(added) == 0 {
		return nil // nothing to remove, nothing to add
	}

	// In place when what goes is a run of chunks at the very end of the file.
	suffix := end == size
	for i := first; i < len(chunks); i++ {
		suffix = suffix && remove[i]
	}
	if suffix {
		cut, pad := end, int64(0)
		if first < len(chunks) {
			cut = chunks[first].off
		} else if n := len(chunks); n > 0 && !chunks[n-1].padded {
			pad = 1 // the last chunk had no pad byte
		}
		total := cut + pad + int64(len(added))
		if total-8 > 0xFFFFFFFF {
			return fail(errors.New("the WAV would be over 4 GiB"))
		}
		if cut < size {
			if err := f.Truncate(cut); err != nil {
				return err
			}
		}
		out := append(make([]byte, pad), added...)
		if len(out) > 0 {
			if _, err := f.WriteAt(out, cut); err != nil {
				return err
			}
		}
		var sz [4]byte
		binary.LittleEndian.PutUint32(sz[:], uint32(total-8))
		if _, err := f.WriteAt(sz[:], 4); err != nil {
			return err
		}
		return f.Close()
	}

	// Otherwise the file is written again: kept chunks, the new ones, whatever followed the RIFF.
	total := int64(12) + int64(len(added))
	for i, c := range chunks {
		if !remove[i] {
			total += 8 + c.size + c.size&1
		}
	}
	if total-8 > 0xFFFFFFFF {
		return fail(errors.New("the WAV would be over 4 GiB"))
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".recipe-*"+filepath.Ext(path))
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	w := bufio.NewWriterSize(tmp, 1<<20)
	hdr := make([]byte, 12)
	copy(hdr, "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(total-8))
	copy(hdr[8:], "WAVE")
	w.Write(hdr)
	for i, c := range chunks {
		if remove[i] {
			continue
		}
		if _, err := io.Copy(w, io.NewSectionReader(f, c.off, 8+c.size)); err != nil {
			tmp.Close()
			return err
		}
		if c.size&1 == 1 {
			w.WriteByte(0)
		}
	}
	w.Write(added)
	if size > end {
		if _, err := io.Copy(w, io.NewSectionReader(f, end, size-end)); err != nil {
			tmp.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, fi.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// ReadWAV reads the layers of the `vrtm` chunk of a WAV with the bounds of an untrusted file: at most 4096 chunks are walked by their headers, a chunk over
// 8 MiB is an error, and a `vrtm` chunk that is not a JSON object of strings yields an empty blob.
func ReadWAV(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Blob{}, err
	}
	chunks, _, err := walkRIFF(f, fi.Size())
	if err != nil && len(chunks) == 0 {
		return Blob{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	var found map[string]string
	for _, c := range chunks {
		if c.id != "vrtm" {
			continue
		}
		if c.size > riffMaxVrtm {
			return Blob{}, fmt.Errorf("%s: the vrtm chunk is too large", filepath.Base(path))
		}
		body := make([]byte, c.size)
		if _, err := f.ReadAt(body, c.off+8); err != nil {
			continue
		}
		var m map[string]string
		if json.Unmarshal(body, &m) == nil {
			found = m
		}
	}
	return blobFromLayers(found), nil
}
