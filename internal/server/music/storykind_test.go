package music

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// listedKinds is the kind each project of the listing answers ("" when it has none), for the query given.
func listedKinds(t *testing.T, s *testServer, query string) (map[string]string, int) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects"+query, nil)
	if rec.Code != http.StatusOK {
		return nil, rec.Code
	}
	var list []struct {
		ID   string `json:"id"`
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	out := map[string]string{}
	for _, p := range list {
		out[p.ID] = p.Kind
	}
	return out, rec.Code
}

func TestStoryKind_AProjectWithAStoryIsListedAsAStoryAndFiltered(t *testing.T) {
	s, _, base := storyProject(t)
	createProject(t, s, "plain")

	if got, _ := listedKinds(t, s, ""); got["film"] != "" || got["plain"] != "" {
		t.Fatalf("no story yet, no kind: %v", got)
	}
	storyToCast(t, s, base) // the story is written: the treatment and the beats
	got, _ := listedKinds(t, s, "")
	if got["film"] != "story" || got["plain"] != "" {
		t.Fatalf("a project with a story is a story: %v", got)
	}
	// the filter keeps only the stories, and combines with the others
	if got, _ := listedKinds(t, s, "?kind=story"); len(got) != 1 || got["film"] != "story" {
		t.Errorf("kind=story: %v", got)
	}
	if got, _ := listedKinds(t, s, "?kind=story&client=embedded"); got["film"] != "story" {
		t.Errorf("kind=story&client=embedded: %v", got)
	}
	if got, _ := listedKinds(t, s, "?kind=story&client=other"); len(got) != 0 {
		t.Errorf("kind=story&client=other: %v", got)
	}
	if got, _ := listedKinds(t, s, "?kind=story&q=plain"); len(got) != 0 {
		t.Errorf("kind=story&q=plain: %v", got)
	}
	// a kind that does not exist is a 400 that names the valid ones
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects?kind=film", nil)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "story, videoclip, generation, image_edit, video_edit, model_generation") {
		t.Errorf("kind=film: %d %s", rec.Code, rec.Body)
	}
	// the storage listing says it too
	st := doJSON(t, s.Handler(), http.MethodGet, "/api/storage", nil)
	if !strings.Contains(st.Body.String(), `"id":"film"`) || !strings.Contains(st.Body.String(), `"kind":"story"`) {
		t.Errorf("storage: %s", st.Body)
	}

	// the kind is kept: the definition saved again, and a package that goes out and comes back in
	def := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/film", nil)
	if def.Code != http.StatusOK {
		t.Fatalf("get: %d", def.Code)
	}
	exp := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/film/export?format=zip&lang=en", nil)
	if exp.Code != http.StatusOK {
		t.Fatalf("export: %d", exp.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import/package/confirm?id=copy", bytes.NewReader(exp.Body.Bytes()))
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if got, _ := listedKinds(t, s, ""); got["copy"] != "story" || got["film"] != "story" {
		t.Errorf("the imported project and the original are stories: %v", got)
	}

	// a duplicate does not carry the story (its folder is not copied), so it is not one
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/film/duplicate", map[string]string{"new_id": "twin"}); rec.Code != http.StatusCreated {
		t.Fatalf("duplicate: %d %s", rec.Code, rec.Body)
	}
	if got, _ := listedKinds(t, s, ""); got["twin"] != "" {
		t.Errorf("a duplicate has no story: %v", got)
	}

	// starting over takes the kind away, and only from that project
	if rec := doJSON(t, s.Handler(), http.MethodDelete, base, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if got, _ := listedKinds(t, s, ""); got["film"] != "" || got["copy"] != "story" {
		t.Errorf("after starting over: %v", got)
	}
}
