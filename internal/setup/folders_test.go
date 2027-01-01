package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The page says which models the folder already has, and a folder that cannot be used says why.
func TestFolderStatus(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "loras"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "loras", "a.safetensors"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog := []Model{
		{ID: "here", Dest: "models/loras", Files: []ModelFile{{Name: "a.safetensors"}}},
		{ID: "half", Dest: "models/loras", Files: []ModelFile{{Name: "a.safetensors"}, {Name: "b.safetensors"}}},
		{ID: "elsewhere", Dest: "voices", Files: []ModelFile{{Name: "a.safetensors"}}},
	}
	free := func(string) (uint64, uint64, error) { return 10, 20, nil }
	f := folderStatus("models", dir, free, catalog)
	if f.Problem != "" || f.FreeBytes != 10 || len(f.Models) != 1 || f.Models[0] != "here" {
		t.Errorf("%+v", f)
	}
	f = folderStatus("results", filepath.Join(dir, "gone"), free, catalog)
	if !strings.Contains(f.Problem, "is not there") || f.FreeBytes != 0 {
		t.Errorf("%+v", f)
	}
}

func TestNoCardReason(t *testing.T) {
	none := func(string) bool { return false }
	if got := noCardReason("", none); got.ES != "" {
		t.Errorf("outside a container: %q", got.ES)
	}
	if got := noCardReason("lxc", func(p string) bool { return p == "/dev/nvidia0" }); !strings.Contains(got.EN, "different versions") {
		t.Errorf("driver mismatch: %q", got.EN)
	}
	if got := noCardReason("lxc", none); !strings.Contains(got.EN, "No card reached") || !strings.Contains(got.ES, "máquina virtual") {
		t.Errorf("lxc: %q", got.EN)
	}
	if got := noCardReason("docker", none); !strings.Contains(got.EN, "NVIDIA Container Toolkit") {
		t.Errorf("docker: %q", got.EN)
	}
}
