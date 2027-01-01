package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/machine"
	"veritmo/internal/server/workspace"
)

func foldersCall(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func foldersServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: filepath.Join(dir, "projects"), DBPath: filepath.Join(dir, "state", "orchestrator.db"), Sampler: workspace.NoHardware()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return quiet(s), dir
}

func waitFolderJob(t *testing.T, h http.Handler, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		code, job := foldersCall(t, h, http.MethodGet, "/api/folders/job", "")
		if code == 200 && job["state"] == want {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("the job never reached %s: %v", want, job)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestFoldersAPI_SeeCheckChangeHoldWritesRevert(t *testing.T) {
	s, dir := foldersServer(t)
	h := s.Handler()

	code, view := foldersCall(t, h, http.MethodGet, "/api/folders", "")
	list, _ := view["folders"].([]any)
	if code != 200 || len(list) != 2 || view["locked"] != false {
		t.Fatalf("GET /api/folders: %d %v", code, view)
	}
	models := list[0].(map[string]any)
	if models["role"] != "models" || models["source"] != "install" || models["available"] != true {
		t.Fatalf("the models folder: %v", models)
	}
	if code, _ := foldersCall(t, h, http.MethodGet, "/api/folders/job", ""); code != http.StatusNotFound {
		t.Fatalf("no change was made: %d", code)
	}

	dest := filepath.Join(dir, "nuevo-modelos")
	_, verdict := foldersCall(t, h, http.MethodPost, "/api/folders/check", `{"role":"models","dir":"`+dest+`"}`)
	if verdict["ok"] != true {
		t.Fatalf("check: %v", verdict)
	}
	if _, v := foldersCall(t, h, http.MethodPost, "/api/folders/check", `{"role":"models","dir":"relativa"}`); v["ok"] != false {
		t.Fatalf("a relative path is refused: %v", v)
	}
	if code, _ := foldersCall(t, h, http.MethodPost, "/api/folders/check", `{"role":"otro","dir":"/x"}`); code != 422 {
		t.Fatalf("bad role: %d", code)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Fatal("checking changes nothing")
	}

	code, body := foldersCall(t, h, http.MethodPost, "/api/folders/change", `{"role":"models","dir":"`+dest+`","mode":"copy"}`)
	if code != http.StatusAccepted {
		t.Fatalf("change: %d %v", code, body)
	}
	waitFolderJob(t, h, "restart-pending")

	// until the restart nothing is downloaded; reading goes on; the folders and the settings stay open
	if code, e := foldersCall(t, h, http.MethodPost, "/api/downloads", `{}`); code != http.StatusConflict || e["error"].(map[string]any)["reason"] != "folders_busy" {
		t.Fatalf("a download is held: %d %v", code, e)
	}
	if code, _ := foldersCall(t, h, http.MethodGet, "/api/health", ""); code != 200 {
		t.Fatal("reading goes on")
	}
	if code, _ := foldersCall(t, h, http.MethodPost, "/api/folders/change", `{"role":"models","dir":"`+filepath.Join(dir, "otro")+`","mode":"copy"}`); code != http.StatusConflict {
		t.Fatalf("a second change waits: %d", code)
	}
	_, view = foldersCall(t, h, http.MethodGet, "/api/folders", "")
	if rs := view["restart"].(map[string]any); rs["pending"] != true || rs["how"] != "manual" {
		t.Fatalf("the restart is said: %v", rs)
	}

	code, _ = foldersCall(t, h, http.MethodPost, "/api/folders/revert", "")
	if code != 200 {
		t.Fatalf("revert: %d", code)
	}
	if code, e := foldersCall(t, h, http.MethodPost, "/api/downloads", `{}`); code == http.StatusConflict && e["error"].(map[string]any)["reason"] == "folders_busy" {
		t.Fatal("the gate is lifted")
	}
	if c, _ := folders.ReadChoice(s.cfg.DBPath); c.Models != nil {
		t.Fatalf("the choice is as it was: %+v", c.Models)
	}
	if code, e := foldersCall(t, h, http.MethodPost, "/api/folders/revert", ""); code != http.StatusConflict || e["error"].(map[string]any)["reason"] != "nothing_to_revert" {
		t.Fatalf("nothing to revert: %d %v", code, e)
	}
}

func TestFoldersAPI_LockedFoldersAreNotChanged(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: filepath.Join(dir, "p"), DBPath: filepath.Join(dir, "s", "orchestrator.db"), Sampler: workspace.NoHardware(),
		Folders: folders.Resolved{Locked: true, LockedBy: folders.LockEnv + "=1"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := quiet(s).Handler()
	code, e := foldersCall(t, h, http.MethodPost, "/api/folders/change", `{"role":"models","dir":"`+filepath.Join(dir, "m")+`","mode":"copy"}`)
	if code != http.StatusConflict || e["error"].(map[string]any)["reason"] != "locked" {
		t.Fatalf("%d %v", code, e)
	}
	if _, v := foldersCall(t, h, http.MethodGet, "/api/folders", ""); v["locked"] != true || v["locked_by"] != folders.LockEnv+"=1" {
		t.Fatalf("the view says it: %v", v)
	}
}

func TestFoldersRestart_TheUnitIsFoundInTheCgroup(t *testing.T) {
	for cg, want := range map[string]struct {
		unit string
		user bool
	}{
		"0::/system.slice/veritmo.service\n":                                           {"veritmo.service", false},
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/veritmo.service\n": {"veritmo.service", true},
		"0::/user.slice/user-1000.slice/session-3.scope\n":                             {"", false},
		"": {"", false},
	} {
		if unit, user := serviceUnitOf(cg); unit != want.unit || user != want.user {
			t.Errorf("%q: %q %v", cg, unit, user)
		}
	}
}

// A choice file that cannot be read: the panel is told, and nothing is written (no runs, no downloads) until the person chooses.
func TestFoldersAPI_AnUnreadableChoiceIsToldAndHoldsWrites(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "state", "orchestrator.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folders.ChoicePath(db), []byte("{ not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := folders.Resolve(folders.Inputs{DBPath: db, Getenv: func(string) string { return "" }})
	s, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: filepath.Join(dir, "projects"), DBPath: db, Sampler: workspace.NoHardware(), Folders: res})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := quiet(s).Handler()
	_, view := foldersCall(t, h, http.MethodGet, "/api/folders", "")
	cp, _ := view["choice_problem"].(map[string]any)
	if cp["code"] != "choice_unreadable" {
		t.Fatalf("the view says it: %v", view)
	}
	code, body := foldersCall(t, h, http.MethodPost, "/api/downloads", `{}`)
	if code != http.StatusConflict {
		t.Fatalf("writes are held: %d %v", code, body)
	}
	if code, _ := foldersCall(t, h, http.MethodGet, "/api/health", ""); code != 200 {
		t.Fatalf("it still answers: %d", code)
	}
}

// Deleting the old folder is a job in the background: DELETE answers 202 at once, GET /api/folders/old/job shows it, POST .../cancel cuts it, and it is in
// GET /api/folders after it ended.
func TestFoldersAPI_DeletingTheOldFolderIsAJobInTheBackground(t *testing.T) {
	s, dir := foldersServer(t)
	h := s.Handler()
	// a model in the folder in use (the models folder of the install is the working directory's)
	src := filepath.Join(dir, "src-models")
	if err := os.MkdirAll(filepath.Join(src, "sd"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(src, "sd", "a.safetensors"), []byte(strings.Repeat("a", 5000)), 0o644)
	dest := filepath.Join(dir, "nuevo-modelos")
	// the server starts with the models in src (as if chosen by a flag), and the person moves them
	s.Close()
	db := filepath.Join(dir, "state", "orchestrator.db")
	res := folders.Resolve(folders.Inputs{DBPath: db, ModelsFlag: src, Getenv: func(string) string { return "" }})
	s1, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: filepath.Join(dir, "projects"), DBPath: db, ModelsDir: src, Sampler: workspace.NoHardware(), Folders: res})
	if err != nil {
		t.Fatal(err)
	}
	h = quiet(s1).Handler()
	if code, body := foldersCall(t, h, http.MethodPost, "/api/folders/change", `{"role":"models","dir":"`+dest+`","mode":"copy"}`); code != http.StatusAccepted {
		t.Fatalf("change: %d %v", code, body)
	}
	waitFolderJob(t, h, "restart-pending")
	s1.Close()

	// the restart: the choice is read, the old folder is the one that was in use
	res2 := folders.Resolve(folders.Inputs{DBPath: db, Getenv: func(string) string { return "" }})
	s2, err := New(Config{Addr: "127.0.0.1:0", ProjectsDir: filepath.Join(dir, "projects"), DBPath: db, ModelsDir: dest, Sampler: workspace.NoHardware(), Folders: res2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s2.Close)
	h = quiet(s2).Handler()
	_, view := foldersCall(t, h, http.MethodGet, "/api/folders", "")
	old, _ := view["folders"].([]any)[0].(map[string]any)["old_folder"].(map[string]any)
	if old == nil || old["can_delete"] != true {
		t.Fatalf("the old folder can be deleted: %v", view)
	}
	if code, _ := foldersCall(t, h, http.MethodGet, "/api/folders/old/job", ""); code != http.StatusNotFound {
		t.Fatalf("there is none yet: %d", code)
	}
	if code, e := foldersCall(t, h, http.MethodDelete, "/api/folders/old", `{"role":"models","confirm":"nope"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("a wrong confirmation is refused at once: %d %v", code, e)
	}
	code, rm := foldersCall(t, h, http.MethodDelete, "/api/folders/old", `{"role":"models","confirm":"`+old["dir"].(string)+`"}`)
	if code != http.StatusAccepted || rm["role"] != "models" || (rm["state"] != "running" && rm["state"] != "done") {
		t.Fatalf("it answers 202 with the job: %d %v", code, rm)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		code, rm = foldersCall(t, h, http.MethodGet, "/api/folders/old/job", "")
		if code == 200 && rm["state"] == "done" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("it never ended: %d %v", code, rm)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if rm["removed_files"].(float64) != 1 {
		t.Fatalf("%v", rm)
	}
	_, view = foldersCall(t, h, http.MethodGet, "/api/folders", "")
	if r, _ := view["removal"].(map[string]any); r == nil || r["state"] != "done" {
		t.Fatalf("the view remembers it: %v", view["removal"])
	}
	if code, e := foldersCall(t, h, http.MethodPost, "/api/folders/old/job/cancel", ""); code != http.StatusConflict {
		t.Fatalf("nothing to cut: %d %v", code, e)
	}
	if _, err := os.Stat(src); err == nil {
		if _, err := os.Stat(filepath.Join(src, "sd", "a.safetensors")); err == nil {
			t.Fatal("the old file is gone")
		}
	}
}

// Whatever is under /api/folders stays open while a folder is changed, also what is two levels down: cancelling and resuming the change itself, and the job of
// deleting the old folder (a gate that held them would stop the copy from being stopped).
func TestFoldersAPI_TheGateLeavesOpenEverythingUnderFolders(t *testing.T) {
	for _, route := range []string{"/api/folders", "/api/folders/change", "/api/folders/job/cancel", "/api/folders/job/resume", "/api/folders/old", "/api/folders/old/job/cancel", "/api/settings", "/api/estimate/x"} {
		if !gateStaysOpen(route) {
			t.Errorf("%s must stay open", route)
		}
	}
	for _, route := range []string{"/api/downloads", "/api/projects", "/api/foldersx"} {
		if gateStaysOpen(route) {
			t.Errorf("%s writes: the gate holds it", route)
		}
	}
}

// choosing a folder of models says what its models do on THIS machine, in a line and with the detail, and refuses nothing for it.
func TestFoldersAPI_CheckSummarisesWhatTheModelsOfTheFolderDoHere(t *testing.T) {
	s, dir := foldersServer(t)
	s.look = func(n string) (string, error) { return "/bin/" + n, nil }
	mb := 6144
	s.machineOf = func(context.Context) machine.Machine {
		return machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 20 * 1024, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &mb, Backend: machine.BackendCUDA}}}
	}
	nas := filepath.Join(dir, "nas")
	put := func(id string, size func(want int64) int64) {
		for _, m := range SetupCatalog() {
			if m.ID != id {
				continue
			}
			rel, _ := strings.CutPrefix(m.Dest, "models")
			for _, f := range m.Files {
				p := filepath.Join(nas, rel, f.Name)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				w, err := os.Create(p)
				if err != nil {
					t.Fatal(err)
				}
				want := f.Size
				if want == 0 && len(m.Files) == 1 {
					want = m.SizeBytes
				}
				_ = w.Truncate(max(size(want), 1))
				w.Close()
			}
		}
	}
	whole := func(w int64) int64 { return w }
	put("sd-1-5", whole)
	put("image-edit-flux-kontext-q4", whole)
	put("video-minimax-h3-fl2va-q4", whole) // its family shares files with the Ref2VA: that one is not «incomplete», it was never there
	put("lora-lcm-sd15", func(w int64) int64 { return w / 2 })
	if err := os.WriteFile(filepath.Join(nas, "mine.safetensors"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, v := foldersCall(t, s.Handler(), http.MethodPost, "/api/folders/check", `{"role":"models","dir":"`+nas+`"}`)
	sum, _ := v["models_summary"].(map[string]any)
	if sum == nil {
		t.Fatalf("no summary: %v", v)
	}
	if sum["total"] != float64(4) || sum["incomplete"] != float64(1) || sum["unfit"] != float64(2) || sum["others"] != float64(1) || sum["ready"].(float64)+sum["tight"].(float64) != 1 {
		t.Errorf("the counts: %v", sum)
	}
	text := sum["text"].(map[string]any)
	if !strings.Contains(text["es"].(string), "4 modelos") || !strings.Contains(text["en"].(string), "4 models") || !strings.Contains(text["es"].(string), "no caben") {
		t.Errorf("the line: %v", text)
	}
	if items, _ := sum["items"].([]any); len(items) != 4 {
		t.Errorf("the detail: %v", sum["items"])
	}
	// the media folder has no models summary
	if _, v := foldersCall(t, s.Handler(), http.MethodPost, "/api/folders/check", `{"role":"media","dir":"`+filepath.Join(dir, "m")+`"}`); v["models_summary"] != nil {
		t.Errorf("only for models: %v", v)
	}
}
