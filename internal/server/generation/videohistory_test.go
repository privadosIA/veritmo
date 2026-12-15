package generation

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"veritmo/internal/server/workspace"
)

// seedHistory keeps a generation or a video edit as the creation routes leave it (the record and its run), one minute apart.
func seedHistory(t *testing.T, s *testServer, n int, kind workspace.ManagedKind, prefix string, request map[string]any) string {
	t.Helper()
	return seedHistoryAs(t, s, n, kind, prefix, false, request)
}

// seedHistoryAs is seedHistory for a project that is, or is not, labelled for adults.
func seedHistoryAs(t *testing.T, s *testServer, n int, kind workspace.ManagedKind, prefix string, adult bool, request map[string]any) string {
	t.Helper()
	id := fmt.Sprintf("%s20261201-10%02d00-%06d", prefix, n, n)
	raw, _ := json.Marshal(request)
	created := time.Date(2026, 12, 1, 10, n, 0, 0, time.UTC)
	if err := s.Workspace.SeedProjectRow(id, adult); err != nil {
		t.Fatal(err)
	}
	run := &workspace.Run{ID: "run-" + id, Project: id, State: workspace.StateQueued, CreatedAt: created}
	if err := s.Workspace.SeedRun(run); err != nil {
		t.Fatal(err)
	}
	info := &workspace.ManagedInfo{ID: id, Kind: kind, RunID: run.ID, CreatedAt: created, Request: raw}
	if err := s.Workspace.PutManaged(info); err != nil {
		t.Fatal(err)
	}
	return id
}

type historyItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Tool string `json:"tool"`
}

func getHistory(t *testing.T, s *testServer, query string) ([]historyItem, string, int) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/video/history"+query, nil)
	var items []historyItem
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
	}
	return items, rec.Header().Get("X-Total-Count"), rec.Code
}

func TestVideoHistory_GenerationsAndEditsInOneListThatPagesSearchesAndFilters(t *testing.T) {
	s := videoEditServer(t)
	g1 := seedHistory(t, s, 1, workspace.KindGeneration, genPrefix, map[string]any{"prompt": "A red fox runs in the Snow", "client": "lab"})
	e2 := seedHistory(t, s, 2, workspace.KindVideoEdit, videoPrefix, map[string]any{"tool": "scale", "client": "video-studio", "instruction": "make it bigger"})
	g3 := seedHistory(t, s, 3, workspace.KindGeneration, genPrefix, map[string]any{"prompt": "a blue whale", "client": "video-studio"})
	e4 := seedHistory(t, s, 4, workspace.KindVideoEdit, videoPrefix, map[string]any{"tool": "reverse", "client": "lab"})

	ids := func(items []historyItem) string {
		var out []string
		for _, i := range items {
			out = append(out, i.ID)
		}
		return strings.Join(out, ",")
	}
	// both kinds together, newest first, each with its kind and the body of its own route
	all, total, code := getHistory(t, s, "")
	if code != 200 || total != "4" || ids(all) != strings.Join([]string{e4, g3, e2, g1}, ",") {
		t.Fatalf("all: %d %q %s", code, total, ids(all))
	}
	for _, it := range all {
		wantKind := map[bool]string{true: "generation", false: "video_edit"}[strings.HasPrefix(it.ID, genPrefix)]
		if it.Kind != wantKind {
			t.Errorf("%s says kind %q", it.ID, it.Kind)
		}
	}
	if all[0].Tool != "reverse" {
		t.Errorf("a video edit keeps its own body (tool): %+v", all[0])
	}
	// one offset over the one order, with the total of both kinds
	if page, total, _ := getHistory(t, s, "?limit=2&offset=1"); ids(page) != strings.Join([]string{g3, e2}, ",") || total != "4" {
		t.Fatalf("page: %s %q", ids(page), total)
	}
	// the kind, the clients and the search
	if got, total, _ := getHistory(t, s, "?kind=video_edit"); ids(got) != strings.Join([]string{e4, e2}, ",") || total != "2" {
		t.Fatalf("kind=video_edit: %s %q", ids(got), total)
	}
	if got, _, _ := getHistory(t, s, "?kind=generation&client=lab"); ids(got) != g1 {
		t.Fatalf("a kind of a client: %s", ids(got))
	}
	if got, total, _ := getHistory(t, s, "?client=lab,video-studio&limit=3"); len(got) != 3 || total != "4" {
		t.Fatalf("two clients: %d %q", len(got), total)
	}
	if got, total, _ := getHistory(t, s, "?q=SNOW"); ids(got) != g1 || total != "1" {
		t.Fatalf("q in a prompt, without regard to case: %s %q", ids(got), total)
	}
	if got, total, _ := getHistory(t, s, "?q=bigger"); ids(got) != e2 || total != "1" {
		t.Fatalf("q in an instruction: %s %q", ids(got), total)
	}
	if got, total, _ := getHistory(t, s, "?q=50%25"); len(got) != 0 || total != "0" {
		t.Fatalf("a percent sign is not a wildcard: %s %q", ids(got), total)
	}
	for _, bad := range []string{"?kind=image_edit", "?client=Bad%20Name", "?limit=0", "?sort=client"} {
		if _, _, code := getHistory(t, s, bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
}

func TestVideoHistory_WhatAServerThatHidesAdultContentDoesNotShowIsNeitherListedNorCounted(t *testing.T) {
	s := videoEditServer(t)
	plain := seedHistory(t, s, 1, workspace.KindGeneration, genPrefix, map[string]any{"prompt": "a fox"})
	adult := seedHistoryAs(t, s, 2, workspace.KindGeneration, genPrefix, true, map[string]any{"prompt": "a fox, for adults"})
	editAdult := seedHistoryAs(t, s, 3, workspace.KindVideoEdit, videoPrefix, true, map[string]any{"tool": "scale"})

	got, total, _ := getHistory(t, s, "?limit=10")
	if len(got) != 1 || got[0].ID != plain || total != "1" {
		t.Fatalf("a censored server shows one: %v %q", got, total)
	}
	if got, total, _ := getHistory(t, s, "?q=fox"); len(got) != 1 || total != "1" {
		t.Fatalf("the search does not find what is hidden: %v %q", got, total)
	}
	s.Adult = true
	got, total, _ = getHistory(t, s, "?limit=10")
	if len(got) != 3 || total != "3" || got[0].ID != editAdult || got[1].ID != adult {
		t.Fatalf("the server that shows everything lists the three: %v %q", got, total)
	}
}
