package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// an install folder with one program, a project of the person, and the record that lists what the setup put there
func installForRemoval(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dir, "bin"), 0o755))
	must(os.MkdirAll(filepath.Join(dir, "projects", "mi"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "bin", "sd"), []byte("abc"), 0o755))
	must(os.WriteFile(filepath.Join(dir, "projects", "mi", "scenes.yaml"), []byte("project: mi"), 0o644))
	must(os.WriteFile(filepath.Join(dir, "install-record.json"), []byte(`{"version":1,"items":{"archive/sd/cpu":{"files":[{"path":"bin/sd","size":3}],"at":"2026-12-09T00:00:00Z"}}}`), 0o644))
	return dir
}

func setupArgs(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	isolate(t)
	var out, errb bytes.Buffer
	code := runSetup(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestSetupRemoveAllTakesTheInstallAndKeepsTheDataOfThePerson(t *testing.T) {
	dir := installForRemoval(t)
	code, out, errOut := setupArgs(t, "--remove-all", "--dir", dir)
	if code != 0 || !strings.Contains(out, "Removed 1 files") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err == nil {
		t.Error("the program is still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "install-record.json")); err == nil {
		t.Error("the record is still there: the setup's own files go with the last item")
	}
	if _, err := os.Stat(filepath.Join(dir, "projects", "mi", "scenes.yaml")); err != nil {
		t.Error("the person's data stays unless they say otherwise")
	}
	// the uninstaller of the system must be able to run twice
	if code, out, _ := setupArgs(t, "--remove-all", "--dir", dir); code != 0 || !strings.Contains(out, "nothing to remove") {
		t.Errorf("again: %d %q", code, out)
	}
}

func TestSetupRemoveAllWithDataAlsoTakesTheData(t *testing.T) {
	dir := installForRemoval(t)
	if code, _, e := setupArgs(t, "--remove-all", "--with-data", "--dir", dir); code != 0 {
		t.Fatalf("%d %s", code, e)
	}
	if _, err := os.Stat(filepath.Join(dir, "projects")); err == nil {
		t.Error("the data was asked to go")
	}
}

func TestSetupRemoveFlagsAreCheckedBeforeAnythingIsTouched(t *testing.T) {
	dir := installForRemoval(t)
	for _, args := range [][]string{{"--with-data", "--dir", dir}, {"--remove-all", "--remove-icons", "--dir", dir}} {
		if code, _, _ := setupArgs(t, args...); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err != nil {
		t.Error("a refused command removed something")
	}
}

func TestSetupRemoveIconsLeavesTheInstallAsItIs(t *testing.T) {
	dir := installForRemoval(t)
	code, out, errOut := setupArgs(t, "--remove-icons", "--dir", dir)
	if code != 0 || !strings.Contains(out, "icons") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err != nil {
		t.Error("the install must stay")
	}
}
