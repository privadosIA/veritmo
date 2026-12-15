package pipeline

// cacheclean.go: the one way a project's cache is emptied (`veritmo cache clean` and `POST /api/cache/clean`). The cache in cache/ lives between runs and no
// run deletes it, so this is how its space is given back. It only ever touches cache/ (and tmp/, the intermediates of a run that kept them and the cache of a
// project not yet migrated): never out/, sources/, the definition or anything else of the project.

import (
	"io/fs"
	"os"
	"path/filepath"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/media"
)

// CacheClean is what a clean did to one project.
type CacheClean struct {
	// Files and FreedBytes are the files removed and the space they took.
	Files      int   `json:"files"`
	FreedBytes int64 `json:"freed_bytes"`
}

// cacheFolders are the folders of a project the clean works in, as the project's own path says them (a project kept in the media directory has them as
// links, which are resolved here).
func cacheFolders(base string) []string {
	return []string{media.Real(filepath.Join(base, cache.Dir)), media.Real(filepath.Join(base, "tmp"))}
}

// CacheBytes is the space the cache of the project takes: everything in cache/ and tmp/, links not followed.
func CacheBytes(base string) int64 {
	var total int64
	for _, dir := range cacheFolders(base) {
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !d.Type().IsRegular() {
				return nil
			}
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
			return nil
		})
	}
	return total
}

// CleanCache removes files of the cache of the project in base. With unusedOnly it removes what the project no longer uses: the artifacts of scenes that
// ids (the scenes of its current definition) does not have; the manifest, the store by hash, the soundtracks and the other scenes' files stay. Without it,
// every file of cache/ and tmp/ goes, and the folders themselves stay (the next run needs them). A symbolic link is never followed and never removed.
func CleanCache(base string, ids map[string]bool, unusedOnly bool) CacheClean {
	return cleanCache(base, ids, unusedOnly, false)
}

// CountCache is what CleanCache would remove, without removing anything.
func CountCache(base string, ids map[string]bool, unusedOnly bool) CacheClean {
	return cleanCache(base, ids, unusedOnly, true)
}

func cleanCache(base string, ids map[string]bool, unusedOnly, dry bool) CacheClean {
	var res CacheClean
	remove := func(path string, d fs.DirEntry) {
		if !d.Type().IsRegular() {
			return
		}
		fi, err := d.Info()
		if err != nil {
			return
		}
		if dry || os.Remove(path) == nil {
			res.Files++
			res.FreedBytes += fi.Size()
		}
	}
	for i, dir := range cacheFolders(base) {
		if unusedOnly {
			if i != 0 { // tmp/ holds nothing that belongs to a scene
				continue
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}
			for _, e := range entries {
				if !e.IsDir() && IsLeftover(e.Name(), ids) {
					remove(filepath.Join(dir, e.Name()), e)
				}
			}
			continue
		}
		var folders []string
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if p != dir {
					folders = append(folders, p)
				}
				return nil
			}
			remove(p, d)
			return nil
		})
		for k := len(folders) - 1; k >= 0 && !dry; k-- { // the folders a clean left empty (the store's), deepest first; a folder with a link in it stays
			_ = os.Remove(folders[k])
		}
	}
	return res
}
