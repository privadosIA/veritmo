package workspace

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func runIDs(t *testing.T, s *testServer, query string) ([]string, int, string) {
	t.Helper()
	rec := call(s.Handler(), http.MethodGet, "/api/runs"+query, "")
	var runs []RunView
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
			t.Fatalf("%s: %v %s", query, err, rec.Body)
		}
	}
	ids := make([]string, 0, len(runs))
	for _, r := range runs {
		ids = append(ids, r.ID)
	}
	return ids, rec.Code, rec.Header().Get("X-Total-Count")
}

// runsServer has three projects of three modes and runs of several clients, one every minute so the order is the one of the ids.
func runsServer(t *testing.T) *testServer {
	t.Helper()
	s, _ := newProjectsServer(t)
	for id, mode := range map[string]string{"clip": "video", "canciones": "music"} {
		createProject(t, s, id)
		data, err := s.ProjectDefinition(id)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if strings.Contains(text, "mode:") {
			text = regexp.MustCompile(`(?m)^(\s*)mode:.*$`).ReplaceAllString(text, "${1}mode: "+mode)
		} else {
			text = strings.Replace(text, "output:", "output:\n  mode: "+mode, 1)
		}
		if err := s.SaveProjectDefinition(id, []byte(text), "save"); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, r := range []statRun{
		{id: "r1", project: "canciones", client: "music-studio"},
		{id: "r2", project: "canciones", client: "video-studio"},
		{id: "r3", project: "clip", client: ""}, // a run of the dashboard of the server itself
		{id: "r4", project: "canciones", client: "music-studio"},
		{id: "r5", project: "api-gen-20261201-000000-aaaaaa", client: ""}, // the API, no client given
		{id: "r6", project: "canciones", client: "music-studio"},
	} {
		r.state, r.created = StateSucceeded, base.Add(time.Duration(i)*time.Minute)
		seedStat(t, s, r)
	}
	return s
}

func TestRuns_APageIsTheDatabasesWithItsTotalAndItsFilters(t *testing.T) {
	s := runsServer(t)

	// the whole list, by the old path and the new one: the same runs in the same order
	old, code, _ := runIDs(t, s, "")
	paged, code2, total := runIDs(t, s, "?offset=0")
	if code != 200 || code2 != 200 || strings.Join(old, ",") != strings.Join(paged, ",") || total != "6" || strings.Join(old, ",") != "r6,r5,r4,r3,r2,r1" {
		t.Fatalf("old %v (%d), page %v (%d, total %q)", old, code, paged, code2, total)
	}
	// pages
	if got, _, total := runIDs(t, s, "?limit=2&offset=2"); strings.Join(got, ",") != "r4,r3" || total != "6" {
		t.Fatalf("second page: %v %q", got, total)
	}
	if got, _, total := runIDs(t, s, "?offset=100"); len(got) != 0 || total != "6" {
		t.Fatalf("beyond the end: %v %q", got, total)
	}
	if got, _, _ := runIDs(t, s, "?sort=created_at&limit=2"); strings.Join(got, ",") != "r1,r2" {
		t.Fatalf("oldest first: %v", got)
	}
	if got, _, _ := runIDs(t, s, "?sort=-created_at&limit=1"); strings.Join(got, ",") != "r6" {
		t.Fatalf("newest first: %v", got)
	}
	// the music runs of one dashboard, and of two
	if got, _, total := runIDs(t, s, "?mode=music&client=music-studio&limit=20"); strings.Join(got, ",") != "r6,r4,r1" || total != "3" {
		t.Fatalf("music of music-studio: %v %q", got, total)
	}
	if got, _, total := runIDs(t, s, "?mode=music&client=music-studio,video-studio"); strings.Join(got, ",") != "r6,r4,r2,r1" || total != "4" {
		t.Fatalf("two clients: %v %q", got, total)
	}
	// the clients nobody named: the API with no client is unknown, an ordinary project is embedded
	if got, _, _ := runIDs(t, s, "?client=unknown"); strings.Join(got, ",") != "r5" {
		t.Fatalf("unknown: %v", got)
	}
	if got, _, _ := runIDs(t, s, "?client=embedded"); strings.Join(got, ",") != "r3" {
		t.Fatalf("embedded: %v", got)
	}
	if got, _, _ := runIDs(t, s, "?client=unknown,video-studio"); strings.Join(got, ",") != "r5,r2" {
		t.Fatalf("a named one and unknown: %v", got)
	}
	if got, _, total := runIDs(t, s, "?project=canciones&client=music-studio&limit=1&offset=1"); strings.Join(got, ",") != "r4" || total != "3" {
		t.Fatalf("a project: %v %q", got, total)
	}
	for _, bad := range []string{"?client=Bad%20Name", "?mode=lava&offset=0", "?limit=0&offset=1", "?limit=501&offset=0", "?offset=-1", "?sort=state"} {
		if _, code, _ := runIDs(t, s, bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
}

func TestRuns_AProjectTheServerDoesNotShowIsNeitherInThePageNorInTheTotal(t *testing.T) {
	s := runsServer(t)
	hidden := map[string]bool{"canciones": true}
	s.rm.hist.visible = func(project string) bool { return !hidden[project] }
	got, _, total := runIDs(t, s, "?offset=0")
	if strings.Join(got, ",") != "r5,r3" || total != "2" {
		t.Fatalf("a hidden project leaves its runs out: %v total %q", got, total)
	}
	if got, _, total := runIDs(t, s, "?mode=music&offset=0"); len(got) != 0 || total != "0" {
		t.Fatalf("every music run is hidden: %v %q", got, total)
	}
	// the count is the number of runs shown, the page is a page of them
	if got, _, total := runIDs(t, s, "?limit=1&offset=1"); strings.Join(got, ",") != "r3" || total != strconv.Itoa(2) {
		t.Fatalf("%v %q", got, total)
	}
}
