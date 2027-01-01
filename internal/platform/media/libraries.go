package media

// libraries.go: what the server makes that belongs to no project (kits, 3D models, motion blocks, cloned voices...) and the models. With a media or a
// models directory, their folders in the install become links into it, so that the disk of the server holds only the server (spec container-web-setup).

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// LibraryDir is the folder of the media directory that holds them; no project can be called so (see ValidID).
const LibraryDir = "_library"

// Link is a folder of the install (Local) kept somewhere else (Target).
type Link struct{ Local, Target string }

// LinkFolders makes each Local a link to its Target when nothing is in it yet: it is missing or empty. A folder with files stays where it is (moving
// them is not done at start) and is returned in kept. A link, to wherever it goes, is left as it is.
func LinkFolders(links []Link) (kept []string, err error) {
	var errs []error
	for _, l := range links {
		if l.Local == "" || l.Target == "" {
			continue
		}
		if abs, e := filepath.Abs(l.Local); e != nil || abs == filepath.Clean(l.Target) || strings.HasPrefix(filepath.Clean(l.Target), abs+string(filepath.Separator)) {
			continue // a folder is never made a link to itself or to something inside it
		}
		fi, statErr := os.Lstat(l.Local)
		switch {
		case statErr == nil && fi.Mode()&os.ModeSymlink != 0:
			continue
		case statErr == nil && fi.IsDir():
			entries, e := os.ReadDir(l.Local)
			if e != nil || len(entries) > 0 {
				kept = append(kept, l.Local)
				continue
			}
			if e := os.Remove(l.Local); e != nil {
				errs = append(errs, e)
				continue
			}
		case statErr == nil:
			kept = append(kept, l.Local)
			continue
		case !errors.Is(statErr, fs.ErrNotExist):
			errs = append(errs, statErr)
			continue
		}
		if e := os.MkdirAll(l.Target, 0o755); e != nil {
			errs = append(errs, e)
			continue
		}
		if e := os.MkdirAll(filepath.Dir(l.Local), 0o755); e != nil {
			errs = append(errs, e)
			continue
		}
		if e := os.Symlink(l.Target, l.Local); e != nil {
			errs = append(errs, e)
		}
	}
	return kept, errors.Join(errs...)
}
