package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/cache"
)

func put(t *testing.T, base, rel string, size int) {
	t.Helper()
	p := filepath.Join(base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(base, rel string) bool {
	_, err := os.Lstat(filepath.Join(base, filepath.FromSlash(rel)))
	return err == nil
}

// a project folder with a cache of two scenes (one of them gone from the definition), the files that are not a scene's and what must never be touched
func cacheProject(t *testing.T) string {
	base := t.TempDir()
	for _, f := range []string{
		"cache/scene_keep.png", "cache/scene_keep.mp4", "cache/scene_keep.anim.mp4", "cache/scene_keep_v2.png",
		"cache/scene_gone.png", "cache/scene_gone.mp4", "cache/scene_gone.wav",
		"cache/manifest.json", "cache/track_bgm_soundtrack.mp3", "cache/store/abc.png", "cache/store/def.wav",
		"tmp/video_nobgm.mp4",
		"out/video.mp4", "out/clips/scene_keep.mp4", "sources/song.mp3", "sources/clip.mp4", "scenes.yaml", ".reviews/r1/a.json",
	} {
		put(t, base, f, 10)
	}
	return base
}

var untouchable = []string{"out/video.mp4", "out/clips/scene_keep.mp4", "sources/song.mp3", "sources/clip.mp4", "scenes.yaml", ".reviews/r1/a.json"}

func TestCleanCacheUnusedKeepsWhatTheProjectUsesAndRemovesTheRest(t *testing.T) {
	base := cacheProject(t)
	res := CleanCache(base, map[string]bool{"keep": true}, true)
	if res.Files != 3 || res.FreedBytes != 30 {
		t.Errorf("%+v", res)
	}
	for _, f := range []string{"cache/scene_gone.png", "cache/scene_gone.mp4", "cache/scene_gone.wav"} {
		if exists(base, f) {
			t.Errorf("%s is not used and stays", f)
		}
	}
	for _, f := range append([]string{"cache/scene_keep.png", "cache/scene_keep.mp4", "cache/scene_keep.anim.mp4", "cache/scene_keep_v2.png", "cache/manifest.json", "cache/track_bgm_soundtrack.mp3", "cache/store/abc.png", "cache/store/def.wav", "tmp/video_nobgm.mp4"}, untouchable...) {
		if !exists(base, f) {
			t.Errorf("%s was removed and the project uses it", f)
		}
	}
}

func TestCleanCacheEmptiesTheCacheAndNeverTouchesTheResultsOrTheInputs(t *testing.T) {
	base := cacheProject(t)
	before := CacheBytes(base)
	if before != 12*10 {
		t.Errorf("the cache takes %d bytes", before)
	}
	res := CleanCache(base, map[string]bool{"keep": true}, false)
	if res.Files != 12 || res.FreedBytes != 120 || CacheBytes(base) != 0 {
		t.Errorf("%+v, %d left", res, CacheBytes(base))
	}
	for _, d := range []string{cache.Dir, "tmp"} {
		if fi, err := os.Stat(filepath.Join(base, d)); err != nil || !fi.IsDir() {
			t.Errorf("the folder %s must stay for the next run: %v", d, err)
		}
	}
	if exists(base, "cache/store") {
		t.Error("the empty folder of the store stays")
	}
	for _, f := range untouchable {
		if !exists(base, f) {
			t.Errorf("%s was removed", f)
		}
	}
	// again: nothing to do, and a project with no cache is not an error
	if res := CleanCache(base, nil, false); res.Files != 0 {
		t.Errorf("%+v", res)
	}
	if res := CleanCache(t.TempDir(), nil, true); res.Files != 0 {
		t.Errorf("%+v", res)
	}
}

// a project kept in the media directory has cache/ as a link: the clean works on what it points to, and never follows a link inside it
func TestCleanCacheWorksThroughTheLinkOfAProjectInTheMediaDirectory(t *testing.T) {
	base, media, outside := t.TempDir(), t.TempDir(), t.TempDir()
	put(t, media, "cache/scene_a.png", 7)
	put(t, outside, "precious.txt", 5)
	if err := os.Symlink(filepath.Join(media, "cache"), filepath.Join(base, "cache")); err != nil {
		t.Skip("symbolic links are not available")
	}
	if err := os.Symlink(outside, filepath.Join(media, "cache", "link-out")); err != nil {
		t.Fatal(err)
	}
	if CacheBytes(base) != 7 {
		t.Errorf("%d bytes", CacheBytes(base))
	}
	res := CleanCache(base, nil, false)
	if res.Files != 1 || exists(media, "cache/scene_a.png") || !exists(outside, "precious.txt") || !exists(media, "cache/link-out") {
		t.Errorf("%+v", res)
	}
}
