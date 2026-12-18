package recipe

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

// WritePNG puts the layers in the PNG at path: every key is an iTXt chunk (the A1111 "parameters" a tEXt one, as stable-diffusion.cpp writes it), placed before the
// first IDAT; a chunk with the same keyword that was there is replaced. The file is rewritten through a temporary file and renamed, so a failure leaves the
// original untouched. Nothing is written for an empty map.
func WritePNG(path string, texts map[string]string) error {
	if len(texts) == 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := InsertPNG(data, texts)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return replaceFile(path, out)
}

// InsertPNG is WritePNG on bytes.
func InsertPNG(data []byte, texts map[string]string) ([]byte, error) {
	if len(data) < 8 || string(data[:8]) != pngSignature {
		return nil, errors.New("not a PNG")
	}
	keys := make([]string, 0, len(texts))
	for k := range texts {
		if k == "" || len(k) > 79 || strings.ContainsRune(k, 0) {
			return nil, fmt.Errorf("%q is not a PNG keyword", k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var added bytes.Buffer
	for _, k := range keys {
		chunk, err := textChunk(k, texts[k])
		if err != nil {
			return nil, err
		}
		added.Write(chunk)
	}
	var out bytes.Buffer
	out.Grow(len(data) + added.Len())
	out.WriteString(pngSignature)
	pos, inserted := 8, false
	for pos+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		typ := string(data[pos+4 : pos+8])
		end := pos + 8 + n + 4
		if n < 0 || end < pos || end > len(data) {
			return nil, errors.New("the PNG is truncated")
		}
		if (typ == "IDAT" || typ == "IEND") && !inserted {
			out.Write(added.Bytes())
			inserted = true
		}
		if replaced(typ, data[pos+8:pos+8+n], texts) {
			pos = end
			continue
		}
		out.Write(data[pos:end])
		pos = end
		if typ == "IEND" {
			break
		}
	}
	if !inserted {
		return nil, errors.New("the PNG has no image data")
	}
	return out.Bytes(), nil
}

// replaced says whether a text chunk has one of the keywords being written.
func replaced(typ string, body []byte, texts map[string]string) bool {
	if typ != "tEXt" && typ != "iTXt" && typ != "zTXt" {
		return false
	}
	i := bytes.IndexByte(body, 0)
	if i <= 0 {
		return false
	}
	_, ok := texts[string(body[:i])]
	return ok
}

// textChunk makes the chunk of one key. The text is kept as UTF-8: a tEXt chunk is Latin-1 by the book but readers (and stable-diffusion.cpp) write UTF-8.
func textChunk(key, text string) ([]byte, error) {
	var body bytes.Buffer
	typ := "iTXt"
	if key == KeyParameters {
		typ = "tEXt"
		body.WriteString(key)
		body.WriteByte(0)
		body.WriteString(text)
	} else {
		body.WriteString(key)
		body.Write([]byte{0, 1, 0, 0, 0}) // NUL, compressed, deflate, empty language tag, empty translated keyword
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		if _, err := io.WriteString(w, text); err != nil {
			return nil, err
		}
		if err := w.Close(); err != nil {
			return nil, err
		}
		if z.Len() > MaxEncoded {
			return nil, fmt.Errorf("%s is %d bytes compressed, over the %d allowed", key, z.Len(), MaxEncoded)
		}
		body.Write(z.Bytes())
	}
	var c bytes.Buffer
	_ = binary.Write(&c, binary.BigEndian, uint32(body.Len()))
	c.WriteString(typ)
	c.Write(body.Bytes())
	crc := crc32.NewIEEE()
	crc.Write([]byte(typ))
	crc.Write(body.Bytes())
	_ = binary.Write(&c, binary.BigEndian, crc.Sum32())
	return c.Bytes(), nil
}

// ReadPNG reads the layers of a PNG with the bounds of an untrusted file: a file that is not a PNG, or carries none, yields an empty blob and no error.
func ReadPNG(path string) (Blob, error) {
	f, err := os.Open(path)
	if err != nil {
		return Blob{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 64<<20))
	if err != nil {
		return Blob{}, err
	}
	return BlobFromPNG(data), nil
}

// BlobFromPNG is ReadPNG on bytes.
func BlobFromPNG(data []byte) Blob {
	var b Blob
	if len(data) < 8 || string(data[:8]) != pngSignature {
		return b
	}
	pos := 8
	for pos+8 <= len(data) {
		n := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		typ := string(data[pos+4 : pos+8])
		start := pos + 8
		end := start + n
		if n < 0 || end < start || end > len(data) {
			break
		}
		if (typ == "iTXt" || typ == "tEXt" || typ == "zTXt") && n <= MaxEncoded+256 {
			if key, text, ok := pngText(typ, data[start:end]); ok {
				switch key {
				case KeyParameters:
					if b.Parameters == "" {
						b.Parameters = text
					}
				case KeyDataset:
					b.Dataset = text
				case KeyRecipe:
					b.Recipe = text
				case "prompt":
					if strings.HasPrefix(strings.TrimSpace(text), "{") && b.Comfy == "" {
						b.Comfy = text
					}
				case "workflow":
					if strings.HasPrefix(strings.TrimSpace(text), "{") && b.Workflow == "" {
						b.Workflow = text
					}
				case "invokeai_metadata":
					if strings.HasPrefix(strings.TrimSpace(text), "{") && b.Invoke == "" {
						b.Invoke = text
					}
				case "invokeai_graph":
					if strings.HasPrefix(strings.TrimSpace(text), "{") && b.InvokeGraph == "" {
						b.InvokeGraph = text
					}
				}
			}
		}
		if typ == "IEND" {
			break
		}
		pos = end + 4
	}
	return b
}

func pngText(typ string, b []byte) (key, text string, ok bool) {
	i := bytes.IndexByte(b, 0)
	if i <= 0 || i > 79 {
		return "", "", false
	}
	key, rest := string(b[:i]), b[i+1:]
	switch typ {
	case "tEXt":
		return key, strings.ToValidUTF8(string(rest), ""), len(rest) <= MaxInflated
	case "zTXt":
		if len(rest) < 1 || rest[0] != 0 {
			return "", "", false
		}
		out, ok := inflateBounded(rest[1:])
		return key, strings.ToValidUTF8(string(out), ""), ok
	}
	if len(rest) < 2 {
		return "", "", false
	}
	compressed, method := rest[0], rest[1]
	rest = rest[2:]
	for k := 0; k < 2; k++ { // language tag, translated keyword
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			return "", "", false
		}
		rest = rest[j+1:]
	}
	if compressed == 1 {
		if method != 0 {
			return "", "", false
		}
		out, ok := inflateBounded(rest)
		return key, strings.ToValidUTF8(string(out), ""), ok
	}
	return key, strings.ToValidUTF8(string(rest), ""), len(rest) <= MaxInflated
}

func inflateBounded(b []byte) ([]byte, bool) {
	r, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, false
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, MaxInflated+1))
	if err != nil || len(out) > MaxInflated {
		return nil, false
	}
	return out, true
}

// replaceFile writes data over path through a temporary file next to it, keeping the permissions.
func replaceFile(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".recipe-*"+filepath.Ext(path))
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, mode); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
