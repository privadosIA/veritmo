package workspace

// tensorfile.go: what is checked of a model file that is given by its name, when there is no hash to compare it with (POST /api/import/drop?name=…). It is not
// a proof of what the file is, only that it is a whole file of the format its name says: a safetensors file whose header describes tensors that lie inside the
// file, or a GGUF file with its magic and a known version.

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const maxSafetensorsHeader = 100 << 20

// checkTensorFile checks that the file at path is a complete file of the format the extension of name says (.safetensors or .gguf).
func checkTensorFile(path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	switch {
	case strings.HasSuffix(strings.ToLower(name), ".gguf"):
		var head [8]byte
		if _, err := io.ReadFull(f, head[:]); err != nil {
			return errors.New("it is too short")
		}
		if string(head[:4]) != "GGUF" {
			return errors.New("it does not start with GGUF")
		}
		if v := binary.LittleEndian.Uint32(head[4:]); v < 1 || v > 3 {
			return fmt.Errorf("its version (%d) is not one Veritmo knows", v)
		}
		return nil
	case strings.HasSuffix(strings.ToLower(name), ".safetensors"):
		var n [8]byte
		if _, err := io.ReadFull(f, n[:]); err != nil {
			return errors.New("it is too short")
		}
		size := binary.LittleEndian.Uint64(n[:])
		if size == 0 || size > maxSafetensorsHeader || 8+size > uint64(fi.Size()) {
			return errors.New("its header does not fit in the file (it was cut short?)")
		}
		raw := make([]byte, size)
		if _, err := io.ReadFull(f, raw); err != nil {
			return errors.New("its header cannot be read")
		}
		var header map[string]json.RawMessage
		if err := json.Unmarshal(raw, &header); err != nil {
			return errors.New("its header is not JSON")
		}
		data := uint64(fi.Size()) - 8 - size
		var end uint64
		for k, v := range header {
			if k == "__metadata__" {
				continue
			}
			var t struct {
				Offsets []uint64 `json:"data_offsets"`
			}
			if json.Unmarshal(v, &t) != nil || len(t.Offsets) != 2 || t.Offsets[0] > t.Offsets[1] {
				return fmt.Errorf("the tensor %q is not described", k)
			}
			if t.Offsets[1] > end {
				end = t.Offsets[1]
			}
		}
		if end > data {
			return fmt.Errorf("its tensors end at %d bytes but the file holds %d (it was cut short)", end, data)
		}
		return nil
	}
	return errors.New("its format is not .safetensors or .gguf")
}
