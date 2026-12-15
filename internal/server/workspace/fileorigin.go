package workspace

// fileorigin.go keeps, next to a model that was downloaded because a ComfyUI workflow named it, where it came from and under what licence: a hidden file
// `.<name>.origin.json` in the same folder (the listing of assets skips hidden files, so it is never listed as a model). It is what lets a client label those
// models and clear them out together, and it goes when the model is deleted.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// OriginComfyUI is the origin of a model downloaded from the address a ComfyUI workflow recorded.
const OriginComfyUI = "comfyui"

// FileOrigin is what is recorded about a downloaded file.
type FileOrigin struct {
	Origin     string    `json:"origin"`
	URL        string    `json:"url,omitempty"`
	Licence    string    `json:"licence,omitempty"`
	LicenceURL string    `json:"licence_url,omitempty"`
	At         time.Time `json:"at"`
}

// OriginPath is where the record of a file is kept.
func OriginPath(file string) string {
	return filepath.Join(filepath.Dir(file), "."+filepath.Base(file)+".origin.json")
}

// WriteFileOrigin records where a file came from. A failure is not an error of the download: the model is there and only its label is missing.
func WriteFileOrigin(file string, o FileOrigin) error {
	if o.At.IsZero() {
		o.At = time.Now().UTC()
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return os.WriteFile(OriginPath(file), raw, 0o644)
}

// ReadFileOrigin reads the record of a file (ok false when it has none).
func ReadFileOrigin(file string) (FileOrigin, bool) {
	raw, err := os.ReadFile(OriginPath(file))
	if err != nil {
		return FileOrigin{}, false
	}
	var o FileOrigin
	if json.Unmarshal(raw, &o) != nil || o.Origin == "" {
		return FileOrigin{}, false
	}
	return o, true
}

// RemoveFileOrigin deletes the record of a file; none is no error.
func RemoveFileOrigin(file string) { _ = os.Remove(OriginPath(file)) }
