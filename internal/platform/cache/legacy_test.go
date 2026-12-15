package cache

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheOldCacheInTmpMovesToCacheAndTheManifestPointsToIt(t *testing.T) {
	base := t.TempDir()
	m := &Manifest{Scenes: map[string]SceneEntry{"a": {ImageHash: "h", PngPath: legacyDir + "/scene_a.png", Mp4Path: legacyDir + "/scene_a.mp4", AnimPath: legacyDir + "/scene_a.anim.mp4", AudioPath: legacyDir + "/track_t.mp3"}}}
	if err := SaveManifest(filepath.Join(base, legacyDir, "manifest.json"), m); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"scene_a.png", "scene_a.mp4", "scene_a.anim.mp4", "track_t.mp3", "store/ab/cd", "concat_list.txt", "video_nobgm.mp4"} {
		writeFile(t, filepath.Join(base, "tmp", f), f)
	}
	if err := MigrateLegacy(base); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"scene_a.png", "scene_a.mp4", "scene_a.anim.mp4", "track_t.mp3", "store/ab/cd", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(base, "cache", f)); err != nil {
			t.Errorf("%s did not move to cache/: %v", f, err)
		}
	}
	for _, f := range []string{"concat_list.txt", "video_nobgm.mp4"} {
		if _, err := os.Stat(filepath.Join(base, "tmp", f)); err != nil {
			t.Errorf("%s is an intermediate and must stay in tmp/: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(base, legacyDir, "manifest.json")); err == nil {
		t.Error("the old manifest is still in tmp/")
	}
	got, err := LoadManifest(filepath.Join(base, ManifestPath()))
	if err != nil {
		t.Fatal(err)
	}
	e := got.Scenes["a"]
	if e.PngPath != "cache/scene_a.png" || e.Mp4Path != "cache/scene_a.mp4" || e.AnimPath != "cache/scene_a.anim.mp4" || e.AudioPath != "cache/track_t.mp3" || e.ImageHash != "h" {
		t.Errorf("the manifest was not rewritten: %+v", e)
	}
	// running it again, or on a project with nothing old, changes nothing
	if err := MigrateLegacy(base); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacy(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}

func TestAProjectThatAlreadyHasTheNewCacheIsNotMigrated(t *testing.T) {
	base := t.TempDir()
	if err := SaveManifest(filepath.Join(base, ManifestPath()), &Manifest{Scenes: map[string]SceneEntry{"new": {}}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveManifest(filepath.Join(base, legacyDir, "manifest.json"), &Manifest{Scenes: map[string]SceneEntry{"old": {}}}); err != nil {
		t.Fatal(err)
	}
	if err := MigrateLegacy(base); err != nil {
		t.Fatal(err)
	}
	got, _ := LoadManifest(filepath.Join(base, ManifestPath()))
	if _, ok := got.Scenes["new"]; !ok || len(got.Scenes) != 1 {
		t.Errorf("the new manifest was replaced: %+v", got.Scenes)
	}
}
