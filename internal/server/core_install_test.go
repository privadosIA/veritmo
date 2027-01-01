package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/platform/machine"
	"veritmo/internal/setup"
)

// installedServer is a server whose folder is an install made by the setup: a program, a model, a model of the person's own and a project.
func installedServer(t *testing.T) (*Server, string) {
	t.Helper()
	s := newAssetServer(t)
	dir := s.assetsRoot
	files := map[string]string{
		"bin/sd":                    "engine-engine",
		"models/sd15.safetensors":   "model-model",
		"models/my-own.safetensors": "mine",
		"projects/demo/scenes.yaml": "project: demo",
		"start-veritmo.sh":          "#!/bin/sh",
	}
	for rel, body := range files {
		abs := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rec := map[string]any{"version": 1, "items": map[string]any{
		"archive/sd/cuda": map[string]any{"files": []map[string]any{{"path": "bin/sd", "size": len(files["bin/sd"])}}, "at": "2026-12-05T10:00:00Z"},
		"model/sd-1-5/":   map[string]any{"files": []map[string]any{{"path": "models/sd15.safetensors", "size": len(files["models/sd15.safetensors"])}}, "at": "2026-12-05T10:00:00Z"},
	}}
	b, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(dir, setup.RecordFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func postInstall(t *testing.T, s *Server, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:50000" // the person at this machine: the removal is not for anyone else
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func codeOf(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func TestInstallSaysWhatIsInstalledInGroups(t *testing.T) {
	s, dir := installedServer(t)
	rec := call(s.Handler(), "GET", "/api/install", "")
	var out struct {
		Installed bool
		Dir       string
		Mode      string
		Groups    []struct {
			ID    string
			Items []struct{ Key, Name, Path string }
		}
		Server struct{ PID int }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !out.Installed || out.Mode != "native" || out.Server.PID != os.Getpid() || len(out.Groups) != 3 {
		t.Fatalf("%+v", out)
	}
	if out.Groups[0].ID != "programs" || out.Groups[1].ID != "models" || out.Groups[2].ID != "data" {
		t.Errorf("the order of the groups: %+v", out.Groups)
	}
	if m := out.Groups[1].Items; len(m) != 1 || m[0].Key != "model/sd-1-5/" || m[0].Name == "model/sd-1-5/" {
		t.Errorf("the model is named by the catalog: %+v", m)
	}
	if len(out.Groups[2].Items) != 1 {
		t.Errorf("the person's project (a model that was in the folder is not data, it is listed apart as found): %+v", out.Groups[2].Items)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin/sd")); err != nil {
		t.Error("asking touches nothing")
	}
}

func TestInstallOfAFolderThatIsNotAnInstall(t *testing.T) {
	s := newAssetServer(t)
	rec := call(s.Handler(), "GET", "/api/install", "")
	var out struct {
		Installed bool
		Groups    []any
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || out.Installed || len(out.Groups) != 0 {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	code, body := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "all"})
	if code != http.StatusConflict || codeOf(body) != "no-record" {
		t.Errorf("%d %v", code, body)
	}
}

func TestUninstallPlanTouchesNothingAndRefusesWhatIsInvalid(t *testing.T) {
	s, dir := installedServer(t)
	code, plan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "keep-programs"})
	if code != 200 || plan["stops_server"] != false || plan["plan_id"] == "" {
		t.Fatalf("%d %v", code, plan)
	}
	if items, _ := plan["items"].([]any); len(items) != 1 || items[0] != "model/sd-1-5/" {
		t.Errorf("only the model: %v", plan["items"])
	}
	if _, err := os.Stat(filepath.Join(dir, "models/sd15.safetensors")); err != nil {
		t.Error("a plan writes nothing")
	}
	for name, body := range map[string]map[string]any{
		"a mode that does not exist": {"mode": "wipe"},
		"data without all":           {"mode": "keep-programs", "with_data": true},
	} {
		if code, out := postInstall(t, s, "/api/install/uninstall/plan", body); code != 400 || codeOf(out) != "invalid_request" {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
}

func TestUninstallOfModelsOnlyRunsHereAndTheServerGoesOn(t *testing.T) {
	s, dir := installedServer(t)
	var stopped atomic.Bool
	s.cfg.Stop = func() { stopped.Store(true) }
	_, plan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "keep-programs"})
	code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "keep-programs", "plan_id": plan["plan_id"]})
	if code != 200 || out["state"] != "done" || out["removed_files"] != float64(1) {
		t.Fatalf("%d %v", code, out)
	}
	for rel, want := range map[string]bool{"models/sd15.safetensors": false, "bin/sd": true, "models/my-own.safetensors": true, "projects/demo/scenes.yaml": true} {
		if _, err := os.Stat(filepath.Join(dir, rel)); (err == nil) != want {
			t.Errorf("%s present=%v, want %v", rel, err == nil, want)
		}
	}
	time.Sleep(700 * time.Millisecond)
	if stopped.Load() {
		t.Error("removing models does not stop the server")
	}
}

func TestUninstallThatNeedsTheServerStoppedStartsTheHelperAndStops(t *testing.T) {
	s, dir := installedServer(t)
	var stopped atomic.Bool
	var job setup.UninstallJob
	s.cfg.Stop = func() { stopped.Store(true) }
	s.startUninstall = func(j setup.UninstallJob) (string, error) { job = j; return "/tmp/last-uninstall.json", nil }
	req := map[string]any{"mode": "all"}
	_, plan := postInstall(t, s, "/api/install/uninstall/plan", req)
	if plan["stops_server"] != true {
		t.Fatalf("%v", plan)
	}
	req["plan_id"] = plan["plan_id"]
	code, out := postInstall(t, s, "/api/install/uninstall", req)
	if code != http.StatusAccepted || out["state"] != "scheduled" || out["result_file"] == "" {
		t.Fatalf("%d %v", code, out)
	}
	if job.Dir != dir || job.Request.Mode != "all" || job.ServerPID != os.Getpid() {
		t.Errorf("the helper is told what to remove: %+v", job)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin/sd")); err != nil {
		t.Error("the server does not remove itself: the helper does it")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !stopped.Load() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !stopped.Load() {
		t.Error("the server stops after it answers")
	}
}

func TestUninstallRefusals(t *testing.T) {
	s, _ := installedServer(t)
	s.cfg.Stop = func() {}
	s.startUninstall = func(setup.UninstallJob) (string, error) { return "x", nil }
	_, plan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "all"})

	if code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "all"}); code != 400 || codeOf(out) != "invalid_request" {
		t.Errorf("without plan_id: %d %v", code, out)
	}
	_, dataPlan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "all", "with_data": true})
	if code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "all", "with_data": true, "plan_id": dataPlan["plan_id"]}); code != 400 || codeOf(out) != "confirm_required" {
		t.Errorf("data without the typed word: %d %v", code, out)
	}
	if code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "all", "with_data": true, "plan_id": dataPlan["plan_id"], "confirm_text": "yes"}); code != 400 || codeOf(out) != "confirm_required" {
		t.Errorf("data with another word: %d %v", code, out)
	}
	// the folder changes after the plan: the new plan comes back and nothing is removed
	if err := os.WriteFile(filepath.Join(s.assetsRoot, "projects", "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "all", "plan_id": plan["plan_id"]})
	if code != http.StatusConflict || codeOf(out) != "plan-changed" || out["plan"] == nil {
		t.Errorf("plan changed: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(s.assetsRoot, "bin/sd")); err != nil {
		t.Error("nothing was removed")
	}
}

func TestUninstallThatStopsTheServerNeedsAServerThatCanStop(t *testing.T) {
	s, _ := installedServer(t) // a test server has no Stop
	_, plan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "all"})
	code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "all", "plan_id": plan["plan_id"]})
	if code != http.StatusConflict || codeOf(out) != "unsupported" || !strings.Contains(out["error"].(map[string]any)["message"].(string), "veritmo setup") {
		t.Errorf("%d %v", code, out)
	}
}

func TestUninstallWaitsForARunAndForASetupThatInstalls(t *testing.T) {
	s, dir := installedServer(t)
	_, plan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "keep-programs"})
	req := map[string]any{"mode": "keep-programs", "plan_id": plan["plan_id"]}

	s.installSeams.busy = func() (string, bool) { return "project demo", true }
	if code, out := postInstall(t, s, "/api/install/uninstall", req); code != http.StatusConflict || codeOf(out) != "busy" {
		t.Errorf("a run is going on: %d %v", code, out)
	}
	s.installSeams.busy = func() (string, bool) { return "", false }
	s.installSeams.activeIn = func(string) (setup.Active, bool) { return setup.Active{PID: 4242, Dir: dir}, true }
	if code, out := postInstall(t, s, "/api/install/uninstall", req); code != http.StatusConflict || codeOf(out) != "busy" {
		t.Errorf("veritmo setup is installing: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "models/sd15.safetensors")); err != nil {
		t.Error("nothing was removed while it was busy")
	}
	s.installSeams.activeIn = func(string) (setup.Active, bool) { return setup.Active{}, false }
	if code, out := postInstall(t, s, "/api/install/uninstall", req); code != 200 {
		t.Errorf("free again: %d %v", code, out)
	}
}

// theSmallestCatalogModel is a model of the catalog with one file of a known size, and the path of that file in a folder of models.
func theSmallestCatalogModel(t *testing.T) (setup.Model, string, int64) {
	t.Helper()
	var best setup.Model
	var rel string
	var size int64
	for _, m := range SetupCatalog() {
		if len(m.Files) != 1 || m.Files[0].Size <= 0 || m.Files[0].Convert != "" || !strings.HasPrefix(m.Dest+"/", "models/") && m.Dest != "models" {
			continue
		}
		if size == 0 || m.Files[0].Size < size {
			best, size = m, m.Files[0].Size
			rel = strings.TrimPrefix(strings.TrimPrefix(m.Dest, "models"), "/")
			rel = filepath.Join(rel, m.Files[0].Name)
		}
	}
	if size == 0 {
		t.Skip("no catalog model of one file with a known size")
	}
	return best, rel, size
}

func TestInstallListsWhatWasAlreadyInTheFolderOfModelsApartAndNeverAsOwn(t *testing.T) {
	s, dir := installedServer(t)
	m, rel, size := theSmallestCatalogModel(t)
	abs := filepath.Join(dir, "models", rel)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(abs, 0); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	f, err := os.Create(abs)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil { // a sparse file: the size is the catalog's and nothing is written
		t.Fatal(err)
	}
	f.Close()
	read := func() (found map[string]any, groups []any, total float64) {
		rec := call(s.Handler(), "GET", "/api/install", "")
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		found, _ = out["found"].(map[string]any)
		groups, _ = out["groups"].([]any)
		total, _ = out["total_bytes"].(float64)
		return
	}
	found, groups, total := read()
	items, _ := found["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["id"] != m.ID || int64(items[0].(map[string]any)["size_bytes"].(float64)) != size {
		t.Fatalf("found: %v", found)
	}
	if found["others_count"].(float64) != 2 { // my-own.safetensors and the fixture's sd15.safetensors are no file of the catalog
		t.Errorf("the others: %v", found)
	}
	if n, _ := found["note"].(map[string]any); n["es"] == "" || n["en"] == "" {
		t.Errorf("the note says it in both languages: %v", found["note"])
	}
	for _, g := range groups { // never among what Veritmo installed
		for _, it := range g.(map[string]any)["items"].([]any) {
			if k, _ := it.(map[string]any)["key"].(string); k == "model/"+m.ID+"/" {
				t.Errorf("a model that was in the folder is in the record's group: %v", g)
			}
		}
	}
	if int64(total) != int64(len("engine-engine")+len("model-model")+len("project: demo")) && total == 0 {
		t.Errorf("total: %v", total)
	}
	// a file with another size is not that model
	if err := os.Truncate(abs, size-1); err != nil {
		t.Fatal(err)
	}
	found, _, _ = read()
	if items, _ := found["items"].([]any); len(items) != 0 {
		t.Errorf("a file of another size is not the model: %v", found)
	}
	if inc, _ := found["incomplete"].([]any); len(inc) != 1 {
		t.Errorf("it is said incomplete: %v", found)
	}
	// and an uninstall of everything, even with the data, leaves it
	_, plan := postInstall(t, s, "/api/install/uninstall/plan", map[string]any{"mode": "keep-programs"})
	if code, out := postInstall(t, s, "/api/install/uninstall", map[string]any{"mode": "keep-programs", "plan_id": plan["plan_id"]}); code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if _, err := os.Stat(abs); err != nil || exists(t, dir, "models/my-own.safetensors") == false {
		t.Errorf("uninstalling the models took away one that was already there: %v", err)
	}
}

func exists(t *testing.T, dir, rel string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

// the server gives the catalog the machine it reads (total RAM, the cards) and the status of every model on it comes in GET /api/assets/catalog.
func TestAssetsCatalogCarriesTheStatusOfEachModelOnThisMachine(t *testing.T) {
	s := newAssetServer(t)
	mb := 6144
	s.machineOf = func(context.Context) machine.Machine {
		return machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 20 * 1024, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &mb, Backend: machine.BackendCUDA}}}
	}
	rec := call(s.Handler(), "GET", "/api/assets/catalog", "")
	var out struct {
		Entries []struct {
			ID  string `json:"id"`
			Fit *struct {
				Status  string `json:"status"`
				Reasons []struct {
					Code   string         `json:"code"`
					Detail map[string]any `json:"detail"`
				} `json:"reasons"`
			} `json:"fit"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range out.Entries {
		if e.Fit == nil {
			t.Fatalf("%s has no fit", e.ID)
		}
		if e.ID == "video-minimax-h3-fl2va-q4" { // 14 GB of video memory and 24 GB of RAM (advised, not measured: ram_advised, not no_ram), on a 6 GB card and 20 GB of RAM (a container)
			found = true
			got := map[string]any{}
			for _, r := range e.Fit.Reasons {
				got[r.Code] = r.Detail
			}
			if e.Fit.Status != "unfit" || got["ram_advised"] == nil || got["no_ram"] != nil || got["no_vram"] == nil || got["ram_advised"].(map[string]any)["have_gb"] != float64(20) {
				t.Errorf("%+v", e.Fit)
			}
		}
	}
	if !found {
		t.Fatal("the entry is not in the catalog")
	}
}

// What the page paints of a licence with conditions is read in Spanish for every model of the catalog that has one: the English line, the territory, the policy
// and the request each have their Spanish where the English is there (the page reads these fields when it is in Spanish, and shows the English only where
// there is no Spanish).
func TestEveryLicenceThePageShowsHasItsSpanish(t *testing.T) {
	seen := 0
	for _, m := range SetupCatalog() {
		if m.Licence == nil {
			continue
		}
		seen++
		n := setup.NoteOfLicence(*m.Licence)
		for _, p := range []struct{ name, en, es string }{{"summary", n.Summary, n.SummaryES}, {"territory", n.Territory, n.TerritoryES}, {"policy", n.Policy, n.PolicyES}, {"request", n.Request, n.RequestES}} {
			if p.en != "" && p.es == "" {
				t.Errorf("%s (%s): the %s is only in English: %q", m.ID, m.Licence.Name, p.name, p.en)
			}
		}
	}
	if seen < 20 {
		t.Errorf("only %d models with a licence with conditions: the catalog was not read", seen)
	}
}
