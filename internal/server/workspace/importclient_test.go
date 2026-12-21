package workspace

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// listedClient is the client the listing shows for a project ("" when it is not listed).
func listedClient(t *testing.T, s *testServer, id string) string {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects", nil)
	var list []struct {
		ID     string `json:"id"`
		Client string `json:"client"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	for _, p := range list {
		if p.ID == id {
			return p.Client
		}
	}
	return ""
}

func previewOfDataset(t *testing.T, s *testServer, project string) string {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/preview", map[string]any{"content": fixture(t, "demo_prompts.json"), "project": project})
	var resp previewResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &resp) != nil {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	return resp.YAML
}

func TestImportClient_ADatasetCanSayWhoMadeIt(t *testing.T) {
	s, projects := newProjectsServer(t)
	yamlText := previewOfDataset(t, s, "hecho-por")

	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "hecho-por", "yaml": yamlText, "client": "dashboard-full"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if got := listedClient(t, s, "hecho-por"); got != "dashboard-full" {
		t.Errorf("client = %q, want dashboard-full", got)
	}
	onDisk, _ := os.ReadFile(filepath.Join(projects, "hecho-por", "scenes.yaml"))
	if !strings.HasPrefix(string(onDisk), "client: dashboard-full\n") {
		t.Errorf("scenes.yaml does not start with the client line: %.60q", onDisk)
	}

	// without it the project is embedded, as it always was
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "sin-client", "yaml": yamlText}); rec.Code != http.StatusCreated {
		t.Fatalf("confirm without client: %d %s", rec.Code, rec.Body)
	}
	if got := listedClient(t, s, "sin-client"); got != "embedded" {
		t.Errorf("client = %q, want embedded", got)
	}
}

func TestImportClient_ABadNameIsRefusedAndNothingIsCreated(t *testing.T) {
	s, projects := newProjectsServer(t)
	yamlText := previewOfDataset(t, s, "mal")
	for _, bad := range []string{"Dashboard Full", "", strings.Repeat("a", 33)} {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/import/confirm", map[string]any{"id": "mal", "yaml": yamlText, "client": bad})
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "a-z0-9-") {
			t.Errorf("client %q: %d %s, want 422 naming the rule", bad, rec.Code, rec.Body)
		}
	}
	if _, err := os.Stat(filepath.Join(projects, "mal")); err == nil {
		t.Error("a project was created for a bad client")
	}
}

// the package of a project made for a client, to confirm again under another id
func packageOfProject(t *testing.T, s *testServer, id, client string) []byte {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects", map[string]string{"id": id, "client": client})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	exp := call(s.Handler(), http.MethodGet, "/api/projects/"+id+"/export?format=zip&lang=en", "")
	if exp.Code != http.StatusOK {
		t.Fatalf("export: %d", exp.Code)
	}
	return exp.Body.Bytes()
}

func TestImportClient_APackageKeepsItsClientUnlessOneIsNamed(t *testing.T) {
	s, projects := newProjectsServer(t)
	pkg := packageOfProject(t, s, "origen", "claude-test")

	if rec := post(s.Handler(), "/api/import/package/confirm?id=igual", pkg); rec.Code != http.StatusCreated {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if got := listedClient(t, s, "igual"); got != "claude-test" {
		t.Errorf("a package with a client and none named: %q, want claude-test", got)
	}
	if rec := post(s.Handler(), "/api/import/package/confirm?id=otro&client=dashboard-full", pkg); rec.Code != http.StatusCreated {
		t.Fatalf("confirm with client: %d %s", rec.Code, rec.Body)
	}
	if got := listedClient(t, s, "otro"); got != "dashboard-full" {
		t.Errorf("a client named: %q, want dashboard-full", got)
	}
	onDisk, _ := os.ReadFile(filepath.Join(projects, "otro", "scenes.yaml"))
	if strings.Count(string(onDisk), "client:") != 1 {
		t.Errorf("the client line must be there once:\n%s", onDisk)
	}
}

func TestImportClient_APackageWithABadClientCreatesNothing(t *testing.T) {
	s, projects := newProjectsServer(t)
	pkg := packageOfProject(t, s, "origen", "claude-test")
	rec := post(s.Handler(), "/api/import/package/confirm?id=nuevo&client=Not+A+Name", pkg)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d %s, want 422", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(projects, "nuevo")); err == nil {
		t.Error("a project was created for a bad client")
	}
}
