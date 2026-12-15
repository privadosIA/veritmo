package workspace

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

type cacheCleanAnswer struct {
	ID         string `json:"id"`
	Files      int    `json:"files"`
	FreedBytes int64  `json:"freed_bytes"`
	CacheBytes int64  `json:"cache_bytes"`
	Projects   []struct {
		ID         string `json:"id"`
		Files      int    `json:"files"`
		FreedBytes int64  `json:"freed_bytes"`
	} `json:"projects"`
	Skipped []struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	} `json:"skipped"`
}

func cacheClean(t *testing.T, s *testServer, path string, body any, want int) cacheCleanAnswer {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, path, body)
	if rec.Code != want {
		t.Fatalf("%s: %d %s, want %d", path, rec.Code, rec.Body, want)
	}
	var a cacheCleanAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	return a
}

// the size of the cache of a project as the listing of projects shows it
func listedCache(t *testing.T, s *testServer, id string) (int64, bool) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects", nil)
	var list []struct {
		ID         string `json:"id"`
		CacheBytes *int64 `json:"cache_bytes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if p.ID == id {
			if p.CacheBytes == nil {
				return 0, false
			}
			return *p.CacheBytes, true
		}
	}
	t.Fatalf("project %s is not listed", id)
	return 0, false
}

func present(projects, id, rel string) bool {
	_, err := os.Lstat(filepath.Join(projects, id, filepath.FromSlash(rel)))
	return err == nil
}

func TestCacheClean_UnusedKeepsWhatTheProjectUsesAndNeverTouchesTheResults(t *testing.T) {
	s, projects := storageProject(t) // cache: scene_escena_1.png (10, used), manifest.json (5), scene_old.anim.avi (1000, the scene is gone)
	getStorage(t, s, "p")            // the size is measured and kept with the project
	if n, ok := listedCache(t, s, "p"); !ok || n != 1015 {
		t.Fatalf("the listing says the cache takes %d (known %v), want 1015", n, ok)
	}
	a := cacheClean(t, s, "/api/projects/p/cache/clean", map[string]any{"unused": true}, http.StatusOK)
	if a.Files != 1 || a.FreedBytes != 1000 || a.CacheBytes != 15 {
		t.Errorf("%+v", a)
	}
	if n, _ := listedCache(t, s, "p"); n != 15 {
		t.Errorf("the listing follows the clean: %d", n)
	}
	if present(projects, "p", "cache/scene_old.anim.avi") || !present(projects, "p", "cache/scene_escena_1.png") || !present(projects, "p", "cache/manifest.json") {
		t.Error("only the unused artifact goes")
	}
	// everything
	a = cacheClean(t, s, "/api/projects/p/cache/clean", nil, http.StatusOK)
	if a.Files != 2 || a.FreedBytes != 15 || a.CacheBytes != 0 {
		t.Errorf("%+v", a)
	}
	if n, ok := listedCache(t, s, "p"); !ok || n != 0 {
		t.Errorf("the listing says %d (known %v)", n, ok)
	}
	for _, f := range []string{"out/p.mp4", "out/clips/escena_1.mp4", "out/clips/escena_1.anim.mp4", "sources/photo.png", ".reviews/rev-1/f1.png", "voices-ignored.txt"} {
		if !present(projects, "p", f) {
			t.Errorf("%s was removed: a cache clean never touches the results or the inputs", f)
		}
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/nope/cache/clean", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown project: %d", rec.Code)
	}
}

func TestCacheClean_AllNeedsToBeAskedAndLeavesAloneTheProjectsWithARun(t *testing.T) {
	s, projects := storageProject(t)
	createProject(t, s, "q")
	put(t, projects, "q", "cache/scene_a.png", 40)
	put(t, projects, "q", "out/x.mp4", 123)
	// an empty request must not empty every cache
	for _, body := range []any{nil, map[string]any{}, map[string]any{"unused": true}} {
		cacheClean(t, s, "/api/cache/clean", body, http.StatusBadRequest)
	}
	if !present(projects, "q", "cache/scene_a.png") {
		t.Fatal("a refused request removed something")
	}
	a := cacheClean(t, s, "/api/cache/clean", map[string]any{"all": true}, http.StatusOK)
	if a.Files != 4 || a.FreedBytes != 1055 || len(a.Projects) != 2 || len(a.Skipped) != 0 {
		t.Errorf("%+v", a)
	}
	if present(projects, "q", "cache/scene_a.png") || !present(projects, "q", "out/x.mp4") || !present(projects, "p", "out/p.mp4") {
		t.Error("the caches go, the results stay")
	}
}

func TestCacheClean_AProjectWithAnActiveRunIsLeftAlone(t *testing.T) {
	s, fe := launchServer(t)
	runID, _ := launchRun(t, s, "demo", map[string]any{})
	<-fe.started
	defer func() { fe.chanFor(runID) <- true }()
	cacheClean(t, s, "/api/projects/demo/cache/clean", nil, http.StatusConflict)
	a := cacheClean(t, s, "/api/cache/clean", map[string]any{"all": true}, http.StatusOK)
	if len(a.Skipped) != 1 || a.Skipped[0].ID != "demo" {
		t.Errorf("%+v", a)
	}
}
