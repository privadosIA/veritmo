package workspace

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// putStory writes the file a story leaves in the folder of a project, as the story routes do.
func putStory(t *testing.T, projects, id string) {
	t.Helper()
	dir := filepath.Join(projects, id, "story")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "story.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func kindsListed(t *testing.T, s *testServer, query string) map[string]string {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %s: %d %s", query, rec.Code, rec.Body)
	}
	body := rec.Body.String()
	out := map[string]string{}
	for _, id := range []string{"historia", "plano", "cambia", "api-gen-1"} {
		if i := strings.Index(body, `"id":"`+id+`"`); i >= 0 {
			rest := body[i:]
			if end := strings.Index(rest, "}"); end >= 0 {
				rest = rest[:end]
			}
			out[id] = ""
			if strings.Contains(rest, `"kind":"story"`) {
				out[id] = "story"
			} else if strings.Contains(rest, `"kind":"generation"`) {
				out[id] = "generation"
			}
		}
	}
	return out
}

func TestStoryKind_TheStartOfTheServerBringsTheColumnUpToDate(t *testing.T) {
	s, projects := newProjectsServer(t)
	for _, id := range []string{"historia", "plano", "cambia"} {
		createProject(t, s, id)
	}
	// a project that had a story before the column existed, and one whose story was thrown away outside the server
	putStory(t, projects, "historia")
	putStory(t, projects, "cambia")
	s.projects.SetHasStory("cambia", true)
	os.RemoveAll(filepath.Join(projects, "cambia", "story"))
	s.projects.SetHasStory("historia", false)

	if got := kindsListed(t, s, ""); got["historia"] != "" {
		t.Fatalf("the column does not know yet: %v", got)
	}
	s.syncStories()
	got := kindsListed(t, s, "")
	if got["historia"] != "story" || got["plano"] != "" || got["cambia"] != "" {
		t.Errorf("after the start: %v", got)
	}
	// running it again changes nothing
	s.syncStories()
	if again := kindsListed(t, s, ""); again["historia"] != "story" {
		t.Errorf("a second pass: %v", again)
	}
}

func TestStoryKind_SavingTheDefinitionKeepsItAndTheFilterTakesManagedKinds(t *testing.T) {
	s, projects := newProjectsServer(t)
	createProject(t, s, "historia")
	createProject(t, s, "plano")
	putStory(t, projects, "historia")
	s.SyncStory("historia")
	// a definition saved again (a new version) does not touch the kind
	if err := s.SaveProjectDefinition("historia", []byte(packageYAML), "save"); err != nil {
		t.Fatal(err)
	}
	if got := kindsListed(t, s, "?kind=story"); got["historia"] != "story" || len(got) != 1 {
		t.Errorf("kept after a save: %v", got)
	}
	// SyncStory of a project that is not there is nothing
	s.SyncStory("no-existe")

	// a managed kind asked for by name lists the managed projects without managed=include; combined with story it is an OR
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects?kind=generation", nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"id":"historia"`) {
		t.Errorf("kind=generation lists no ordinary project: %d %s", rec.Code, rec.Body)
	}
	both := doJSON(t, s.Handler(), http.MethodGet, "/api/projects?kind=story,generation,image_edit", nil)
	if both.Code != http.StatusOK || !strings.Contains(both.Body.String(), `"id":"historia"`) || strings.Contains(both.Body.String(), `"id":"plano"`) {
		t.Errorf("story,generation,image_edit: %d %s", both.Code, both.Body)
	}
	// repeats are fine, an unknown value is a 400 that names the valid ones
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects?kind=story,story", nil); rec.Code != http.StatusOK {
		t.Errorf("a repeated kind: %d", rec.Code)
	}
	for _, bad := range []string{"film", "story,", "music_motion", "animation"} {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects?kind="+bad, nil)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "model_generation") {
			t.Errorf("kind=%q: %d %s", bad, rec.Code, rec.Body)
		}
	}
}

// A project made from a song is a videoclip, and one that also has a story stays a story.
func TestVideoclipKind_ComesFromTheSongTheProjectWasMadeFrom(t *testing.T) {
	s, projects := newProjectsServer(t)
	for _, id := range []string{"clip", "plano", "historia"} {
		createProject(t, s, id)
	}
	song := packageYAML + "song_source: {project: canciones, track: pista_1, variant: 0}\n"
	for _, id := range []string{"clip", "historia"} {
		if err := s.SaveProjectDefinition(id, []byte(song), "save"); err != nil {
			t.Fatal(err)
		}
	}
	putStory(t, projects, "historia")
	s.SyncStory("historia")
	// the projects that were there before the column existed have it NULL, not false (it was added with no default)
	if err := s.projects.db.DB.Exec("UPDATE projects SET has_story = NULL WHERE id IN ('clip', 'plano')").Error; err != nil {
		t.Fatal(err)
	}

	kinds := func(query string) map[string]string {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects"+query, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var list []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, p := range list {
			out[p.ID] = p.Kind
		}
		return out
	}
	if got := kinds(""); got["clip"] != "videoclip" || got["plano"] != "" || got["historia"] != "story" {
		t.Errorf("listing: %v", got)
	}
	if got := kinds("?kind=videoclip"); len(got) != 1 || got["clip"] != "videoclip" {
		t.Errorf("kind=videoclip: %v", got)
	}
	if got := kinds("?kind=story,videoclip"); len(got) != 2 || got["historia"] != "story" || got["clip"] != "videoclip" {
		t.Errorf("kind=story,videoclip: %v", got)
	}
}
