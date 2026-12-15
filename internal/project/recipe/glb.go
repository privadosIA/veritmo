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

// A binary glTF 2.0 file (design D2): a 12-byte header ("glTF", version 2, total length), then chunks of [length, type, data]; the first is the JSON, the next
// the BIN with the vertices and textures. The layers live in the JSON, under asset.extras.veritmo, so the BIN (30 MB and more) is only copied.
const (
	glbMagic   = 0x46546C67 // "glTF"
	glbJSON    = 0x4E4F534A // "JSON"
	glbMaxJSON = 16 << 20   // the JSON chunk read or written is at most this
	glbKey     = "veritmo"
)

// glbKeys are the layers a GLB keeps, by the name they have in extras.veritmo.
var glbKeys = map[string]string{KeyRecipe: "recipe", KeyDataset: "dataset"}

// WriteGLB puts the recipe and the dataset in asset.extras.veritmo of the GLB at path, keeping every other key of the JSON; a "" value removes the key. The BIN
// chunk and whatever follows it are copied as they are, through a temporary file renamed over the original: a failure leaves the file untouched. Keys other
// than the recipe and the dataset (a GLB has no parameters text) are ignored.
func WriteGLB(path string, texts map[string]string) error {
	enc := map[string]string{}
	for k, name := range glbKeys {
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
		enc[name] = v
	}
	if len(enc) == 0 {
		return nil
	}
	return glbEdit(path, true, func(vt map[string]json.RawMessage) bool {
		changed := false
		for name, v := range enc {
			if v == "" {
				if _, ok := vt[name]; ok {
					delete(vt, name)
					changed = true
				}
				continue
			}
			raw := jsonString(v)
			if !bytes.Equal(vt[name], raw) {
				vt[name] = raw
				changed = true
			}
		}
		return changed
	})
}

// StripGLB removes asset.extras.veritmo; a GLB without it is left untouched.
func StripGLB(path string) error {
	return glbEdit(path, false, func(vt map[string]json.RawMessage) bool {
		if len(vt) == 0 {
			return false
		}
		for k := range vt {
			delete(vt, k)
		}
		return true
	})
}

// ReadGLB reads the layers of a GLB with the bounds of an untrusted file (a JSON chunk of at most 16 MiB; a layer of at most MaxEncoded / MaxInflated). A GLB
// without them yields an empty blob; a file that is not a GLB, or is damaged, an error.
func ReadGLB(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	_, js, err := glbReadJSON(f)
	if err != nil {
		return Blob{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	root, ok := jsonObject(js)
	if !ok {
		return Blob{}, fmt.Errorf("%s: the glTF JSON is not an object", filepath.Base(path))
	}
	asset, _ := jsonObject(root["asset"])
	extras, _ := jsonObject(asset["extras"])
	vt, _ := jsonObject(extras[glbKey])
	var b Blob
	for k, name := range glbKeys {
		var s string
		if json.Unmarshal(vt[name], &s) != nil || s == "" {
			continue
		}
		dec, err := DecodeValue(s)
		if err != nil {
			continue
		}
		if k == KeyRecipe {
			b.Recipe = dec
		} else {
			b.Dataset = dec
		}
	}
	return b, nil
}

// glbHead is what the header and the first chunk say.
type glbHead struct {
	total    int64 // the length the header declares
	jsonSize int64 // the declared size of the JSON chunk, padding included
}

// glbReadJSON checks the header and reads the JSON chunk; everything is checked against the size of the file.
func glbReadJSON(f *os.File) (glbHead, []byte, error) {
	var h glbHead
	fi, err := f.Stat()
	if err != nil {
		return h, nil, err
	}
	var hdr [20]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return h, nil, errors.New("not a GLB: too short")
	}
	if binary.LittleEndian.Uint32(hdr[0:4]) != glbMagic {
		return h, nil, errors.New("not a GLB: bad magic")
	}
	if v := binary.LittleEndian.Uint32(hdr[4:8]); v != 2 {
		return h, nil, fmt.Errorf("the GLB is version %d, only 2 is known", v)
	}
	h.total = int64(binary.LittleEndian.Uint32(hdr[8:12]))
	h.jsonSize = int64(binary.LittleEndian.Uint32(hdr[12:16]))
	if h.total < 20 || h.total > fi.Size() {
		return h, nil, fmt.Errorf("the GLB declares %d bytes and the file has %d", h.total, fi.Size())
	}
	if binary.LittleEndian.Uint32(hdr[16:20]) != glbJSON {
		return h, nil, errors.New("the first chunk of the GLB is not the JSON")
	}
	if h.jsonSize > glbMaxJSON || 20+h.jsonSize > h.total {
		return h, nil, fmt.Errorf("the JSON chunk of the GLB declares %d bytes (at most %d, and it must fit the file)", h.jsonSize, glbMaxJSON)
	}
	js := make([]byte, h.jsonSize)
	if _, err := io.ReadFull(f, js); err != nil {
		return h, nil, errors.New("the GLB is truncated")
	}
	return h, js, nil
}

// glbEdit reads the JSON chunk, lets change edit the map at asset.extras.veritmo and, when it says it changed something, writes the file again. With create
// false a GLB that has no such map is left alone.
func glbEdit(path string, create bool, change func(vt map[string]json.RawMessage) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	name := filepath.Base(path)
	h, js, err := glbReadJSON(f)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	root, ok := jsonObject(js)
	if !ok {
		return fmt.Errorf("%s: the glTF JSON is not an object", name)
	}
	assetRaw, hasAsset := root["asset"]
	asset, ok := jsonObject(assetRaw)
	if !hasAsset || !ok {
		if create {
			return fmt.Errorf("%s: the glTF has no asset object", name)
		}
		return nil
	}
	extrasRaw, hasExtras := asset["extras"]
	extras, ok := jsonObject(extrasRaw)
	if hasExtras && !ok && !bytes.Equal(bytes.TrimSpace(extrasRaw), []byte("null")) {
		if create {
			return fmt.Errorf("%s: asset.extras is not an object", name)
		}
		return nil
	}
	if extras == nil {
		extras = map[string]json.RawMessage{}
	}
	vt, ok := jsonObject(extras[glbKey])
	if !ok {
		if _, has := extras[glbKey]; has && !create {
			return nil
		}
		vt = map[string]json.RawMessage{}
	}
	if !change(vt) {
		return nil
	}
	if len(vt) == 0 {
		delete(extras, glbKey)
	} else {
		extras[glbKey] = jsonMarshal(vt)
	}
	if len(extras) > 0 || hasExtras {
		asset["extras"] = jsonMarshal(extras)
	}
	root["asset"] = jsonMarshal(asset)
	out := jsonMarshal(root)
	pad := (4 - len(out)%4) % 4
	newSize := int64(len(out) + pad)
	if newSize > glbMaxJSON {
		return fmt.Errorf("%s: the JSON chunk would be %d bytes, over the %d allowed", name, newSize, glbMaxJSON)
	}
	total := h.total - h.jsonSize + newSize
	if total > 1<<32-1 {
		return fmt.Errorf("%s: the GLB would be over 4 GiB", name)
	}
	if _, err := f.Seek(20+h.jsonSize, io.SeekStart); err != nil {
		return err
	}
	return streamReplace(path, func(w io.Writer) error {
		var hdr [20]byte
		binary.LittleEndian.PutUint32(hdr[0:4], glbMagic)
		binary.LittleEndian.PutUint32(hdr[4:8], 2)
		binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
		binary.LittleEndian.PutUint32(hdr[12:16], uint32(newSize))
		binary.LittleEndian.PutUint32(hdr[16:20], glbJSON)
		if _, err := w.Write(hdr[:]); err != nil {
			return err
		}
		if _, err := w.Write(out); err != nil {
			return err
		}
		if _, err := w.Write(bytes.Repeat([]byte{' '}, pad)); err != nil {
			return err
		}
		_, err := io.Copy(w, f) // the BIN chunk and what follows, never held in memory
		return err
	})
}

// streamReplace writes what fill produces to a temporary file next to path and renames it over path, keeping the permissions; on any failure the original stays.
func streamReplace(path string, fill func(w io.Writer) error) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".recipe-*"+filepath.Ext(path))
	if err != nil {
		return err
	}
	name := tmp.Name()
	bw := bufio.NewWriterSize(tmp, 1<<20)
	err = fill(bw)
	if err == nil {
		err = bw.Flush()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}

// jsonObject decodes raw as an object whose values stay as written, so what is not ours is not touched.
func jsonObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	raw = bytes.Trim(raw, " \t\r\n\x00")
	if len(raw) == 0 || raw[0] != '{' {
		return nil, false
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

// jsonMarshal encodes v without the HTML escaping json.Marshal adds.
func jsonMarshal(v any) json.RawMessage {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // maps of raw messages and strings do not fail
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func jsonString(s string) json.RawMessage { return jsonMarshal(s) }
