package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/components"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Fragments of every built entry of the embedded source, as the packaging step writes them.
func writeFragments(t *testing.T, dir string, skip string) int {
	t.Helper()
	src, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range src.Components {
		if e.Origin != components.OriginBuilt || e.Key() == skip {
			continue
		}
		f := components.Fragment{ID: e.ID, System: e.System, Arch: e.Arch, Variant: e.Variant,
			File: strings.ReplaceAll(e.Key(), "/", "-") + ".tar.gz", SHA256: strings.Repeat("c", 64), Size: 1000}
		b, _ := json.Marshal(f)
		writeFile(t, filepath.Join(dir, f.File+"-dir", strings.TrimSuffix(f.File, ".tar.gz")+".fragment.json"), string(b))
		n++
	}
	return n
}

func TestComponentsAssembleThenCheckARelease(t *testing.T) {
	dir := t.TempDir()
	built := writeFragments(t, dir, "")
	out := filepath.Join(t.TempDir(), "components.json")
	var stdout, stderr bytes.Buffer
	code := runComponents([]string{"assemble", "--release", "components-2026.12.1", "--repo", "privadosIA/veritmo", "--fragments", dir, "--out", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("assemble exit %d: %s", code, stderr.String())
	}
	m, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(m), "https://github.com/privadosIA/veritmo/releases/download/components-2026.12.1/"); got < built {
		t.Fatalf("%d release URLs for %d built entries", got, built)
	}
	// it is a valid release manifest and agrees with the capability table
	stdout.Reset()
	stderr.Reset()
	if code = runComponents([]string{"check", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("check exit %d: %s", code, stderr.String())
	}
	// an engine of the table the manifest does not cover is named, unless it is allowed to be missing
	stdout.Reset()
	stderr.Reset()
	bad := strings.Replace(string(m), `"engine": "demucs"`, `"engine": "demucs2"`, -1)
	writeFile(t, filepath.Join(t.TempDir(), "x"), "")
	badPath := filepath.Join(t.TempDir(), "bad.json")
	writeFile(t, badPath, bad)
	if code = runComponents([]string{"check", badPath}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "lists cpu for demucs and the manifest has no entry") {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

func TestComponentsAssembleRefusesAMissingArchive(t *testing.T) {
	dir := t.TempDir()
	writeFragments(t, dir, "sd/linux/x64/cuda")
	var stdout, stderr bytes.Buffer
	code := runComponents([]string{"assemble", "--release", "components-2026.12.1", "--repo", "o/r", "--fragments", dir, "--out", filepath.Join(t.TempDir(), "c.json")}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "sd/linux/x64/cuda: no archive was built") {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

func TestComponentsCheckTheSource(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runComponents([]string{"check", "../../internal/components/components.json", "--source"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
}

func TestComponentsBadUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"nothing"}, {"assemble"}, {"verify-upstream"}, {"check"}} {
		var stdout, stderr bytes.Buffer
		if code := runComponents(args, &stdout, &stderr); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
