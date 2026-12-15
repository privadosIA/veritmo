package cache

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// legacyDir is where the cache lived before it had its own folder: a run that did not keep tmp/ deleted it.
const legacyDir = "tmp"

// isCacheFile says whether a file of the old tmp/ belongs to the cache (the manifest and what it describes) and not to the intermediates of a run.
func isCacheFile(name string) bool {
	return name == "manifest.json" || name == "store" || name == "track.mp4" || strings.HasPrefix(name, "scene_") || strings.HasPrefix(name, "track_")
}

// MigrateLegacy moves the cache of a project that still has it in tmp/ to cache/: the manifest, the artifacts it describes and the store. The paths the
// manifest holds are rewritten to the new folder, so what was made is reused and nothing is made again. A project that already has cache/manifest.json,
// or has no old manifest, is left as it is. base is the project folder. A file that cannot be moved stays where it is (its scene is made again).
func MigrateLegacy(base string) error {
	newManifest := filepath.Join(base, filepath.FromSlash(ManifestPath()))
	if _, err := os.Stat(newManifest); err == nil {
		return nil
	}
	oldDir := filepath.Join(base, legacyDir)
	oldManifest := filepath.Join(oldDir, "manifest.json")
	if _, err := os.Stat(oldManifest); err != nil {
		return nil
	}
	m, err := LoadManifest(oldManifest)
	if err != nil {
		return err
	}
	newDir := filepath.Join(base, Dir)
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		return fmt.Errorf("cache: cannot create %s: %w", newDir, err)
	}
	entries, err := os.ReadDir(oldDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == "manifest.json" || !isCacheFile(e.Name()) {
			continue
		}
		// a file that cannot be moved (another file system) stays: its scene is made again
		_ = os.Rename(filepath.Join(oldDir, e.Name()), filepath.Join(newDir, e.Name()))
	}
	moved := func(p string) string {
		if rest, ok := strings.CutPrefix(p, legacyDir+"/"); ok && isCacheFile(strings.SplitN(rest, "/", 2)[0]) {
			return path.Join(Dir, rest)
		}
		return p
	}
	for id, e := range m.Scenes {
		e.WavPath, e.PngPath, e.Mp4Path, e.AnimPath = moved(e.WavPath), moved(e.PngPath), moved(e.Mp4Path), moved(e.AnimPath)
		e.ComposePath, e.AudioPath = moved(e.ComposePath), moved(e.AudioPath)
		m.Scenes[id] = e
	}
	if err := SaveManifest(newManifest, m); err != nil {
		return err
	}
	return os.Remove(oldManifest)
}
