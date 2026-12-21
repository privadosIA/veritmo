package workspace

// importpictures.go: the pictures that travel with a dataset import. A dataset has the lines `Image: subject.png`, `Edit from: subject.png` and `Refresh:
// subject.png` and not the files, so the preview and the confirmation of an import take them in `pictures`, by name, in base64. See specs/project-import.

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"veritmo/internal/project/config"
)

// The most pictures an import carries, and what they add up to once decoded.
const (
	maxImportPictures     = 20
	maxImportPicturesBody = 48 << 20 // the base64 of the pictures, over the body of the dataset itself
)

// decodeImportPictures reads the pictures of an import: plain names of pictures, valid base64, none empty or larger than a source may be.
func decodeImportPictures(in map[string]string) (map[string][]byte, error) {
	if len(in) > maxImportPictures {
		return nil, fmt.Errorf("pictures has %d files, the most is %d", len(in), maxImportPictures)
	}
	out := make(map[string][]byte, len(in))
	for name, b64 := range in {
		if !config.ValidImageName(name) {
			return nil, fmt.Errorf("picture name %q must be a plain file name ending in .png, .jpg, .jpeg or .webp", name)
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, fmt.Errorf("the picture %s is not base64: %v", name, err)
		}
		if len(raw) == 0 || len(raw) > config.MaxSourceBytes {
			return nil, fmt.Errorf("the picture %s is empty or larger than %d MB", name, config.MaxSourceBytes>>20)
		}
		out[name] = raw
	}
	return out, nil
}

// importPictureNames are the pictures the scenes of a project start from, sorted: `image`, `retouch` and `refresh`.
func importPictureNames(cfg *config.Config) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range cfg.Scenes {
		for _, name := range []string{s.Image, s.Retouch, s.Refresh} {
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// importPictureProblems says which pictures the scenes name that the import does not carry, and which it carries that no scene names.
func importPictureProblems(cfg *config.Config, pictures map[string][]byte) (missing, unused []string) {
	named := map[string]bool{}
	for _, name := range importPictureNames(cfg) {
		named[name] = true
		if _, ok := pictures[name]; !ok {
			missing = append(missing, name)
		}
	}
	for name := range pictures {
		if !named[name] {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	return missing, unused
}

// storeImportPictures writes the pictures of an import to the sources of the project.
func (h *Handler) storeImportPictures(id string, pictures map[string][]byte) error {
	if len(pictures) == 0 {
		return nil
	}
	dir := h.SourcesDir(id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, data := range pictures {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return fmt.Errorf("cannot save %s: %w", name, err)
		}
	}
	return nil
}
