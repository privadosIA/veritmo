package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/server/workspace"
	"veritmo/internal/setup"
)

// The server cannot import setup (the layers of internal/ forbid it), so it names the install record by itself: this keeps the two names equal.
func TestTheServerAndSetupNameTheInstallRecordTheSame(t *testing.T) {
	if workspace.InstallRecordFile != setup.RecordFile {
		t.Errorf("the server looks for %q and setup writes %q", workspace.InstallRecordFile, setup.RecordFile)
	}
}

// The assistant puts each model in the folder the server looks in for its kind: the music ones in models/music, the video ones in models/video. It put
// them all in models/ once, and the Models screen showed the music and video models as not installed.
func TestTheCatalogOfTheInstallerGoesToTheFolderOfEachKind(t *testing.T) {
	want := map[string]string{
		"sd-1-5":                     "models",
		"image-edit-flux-kontext-q4": "models",
		"music-acestep-1-7b-turbo":   "models/music",
		"video-wan-2-2-ti2v-5b-q4":   "models/video",
		"video-animatediff-sd15-v3":  "models/video",
	}
	got := map[string]string{}
	for _, m := range setupCatalog() {
		got[m.ID] = m.Dest
	}
	for id, dest := range want {
		if got[id] != dest && !(dest == "models" && got[id] == "") {
			t.Errorf("%s goes to %q, want %q", id, got[id], dest)
		}
	}
	for id, dest := range got {
		if strings.HasPrefix(dest, "/") || strings.Contains(dest, `\`) || strings.Contains(dest, "..") {
			t.Errorf("%s: %q is not a relative folder with slashes", id, dest)
		}
	}
}

// `veritmo setup --status` and `--cancel` with nothing running say so and succeed; they never start the page. The notes live in the configuration
// folder, which the test points to an empty one.
func TestSetupStatusAndCancelWithNoInstallRunning(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	for _, flagName := range []string{"--status", "--cancel"} {
		var out, errb bytes.Buffer
		if code := runSetup([]string{flagName}, &out, &errb); code != 0 {
			t.Fatalf("%s: %d %s", flagName, code, errb.String())
		}
		if !strings.Contains(out.String(), "No install is running") {
			t.Errorf("%s: %q", flagName, out.String())
		}
	}
}

// `veritmo setup --uninstall-run <job>` is the helper the dashboard's uninstall starts: it removes what the job says and leaves its result.
func TestSetupUninstallRunRemovesWhatTheJobSays(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	dir := filepath.Join(t.TempDir(), "veritmo")
	if err := os.MkdirAll(filepath.Join(dir, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models", "m.bin"), []byte("model"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec := `{"version":1,"items":{"model/m/":{"files":[{"path":"models/m.bin","size":5}],"at":"2026-12-05T10:00:00Z"}}}`
	if err := os.WriteFile(filepath.Join(dir, setup.RecordFile), []byte(rec), 0o644); err != nil {
		t.Fatal(err)
	}
	job := filepath.Join(t.TempDir(), "job.json")
	body, _ := json.Marshal(setup.UninstallJob{Dir: dir, Request: setup.UninstallRequest{Mode: setup.ModeKeepPrograms}})
	if err := os.WriteFile(job, body, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runSetup([]string{"--uninstall-run", job}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "models", "m.bin")); err == nil {
		t.Error("the model was removed")
	}
	if b, err := os.ReadFile(setup.ResultFile()); err != nil || !strings.Contains(string(b), `"removed_files": 1`) {
		t.Errorf("the result: %s %v", b, err)
	}
}

// `veritmo setup --uninstall` on a folder with no install (it was removed by hand, or the entry of Windows' list of apps was left behind) says so and exits
// well, without opening a page.
func TestSetupUninstallOfAFolderWithNoInstallSaysSo(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runSetup([]string{"--uninstall", "--dir", t.TempDir()}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "nothing to remove") {
		t.Errorf("%q", out.String())
	}
}

// The files of the catalog that carry a size and a SHA-256 reach the installer with them, which then checks what it downloads against them.
func TestTheSetupCatalogCarriesTheSizeAndTheHashOfThePinnedFiles(t *testing.T) {
	for _, m := range setupCatalog() {
		if m.ID != "music-acestep-8gb" {
			continue
		}
		if len(m.Files) != 4 {
			t.Fatalf("files: %+v", m.Files)
		}
		for _, f := range m.Files {
			if f.SHA256 == "" || f.Size <= 0 {
				t.Errorf("%s reaches the installer without its size or SHA-256: %+v", f.Name, f)
			}
		}
		return
	}
	t.Error("music-acestep-8gb is not in the catalog the setup reads")
}
