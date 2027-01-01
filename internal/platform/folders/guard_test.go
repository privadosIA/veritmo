package folders

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isLink(t *testing.T, p string) bool {
	t.Helper()
	fi, err := os.Lstat(p)
	if err != nil {
		t.Fatalf("%s: %v", p, err)
	}
	return fi.Mode()&os.ModeSymlink != 0
}

// A1: what the destination holds as a link to the old folder is not a copy: the old folder is the only place the data is in.
func TestGuard_AFileOrFolderOfTheDestinationThatLeadsToTheOldFolderIsCopiedForReal(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	old := filepath.Join(f.install, "models")
	dest := filepath.Join(f.root, "nas", "models")
	if err := os.MkdirAll(filepath.Join(dest, "llm"), 0o755); err != nil {
		t.Fatal(err)
	}
	// a file that is a link to the file of the old folder, and a folder that is a link to the folder of the old one
	if err := os.Symlink(filepath.Join(old, "llm", "b.gguf"), filepath.Join(dest, "llm", "b.gguf")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(old, "sd"), filepath.Join(dest, "sd")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(Models, dest, Copy, CodeForeign); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	for _, rel := range []string{"llm/b.gguf", "sd/a.safetensors"} {
		p := filepath.Join(dest, filepath.FromSlash(rel))
		if isLink(t, p) || isLink(t, filepath.Dir(p)) && filepath.Base(filepath.Dir(p)) == "sd" {
			t.Errorf("%s still leads to the old folder", rel)
		}
		if read(t, p) != modelFiles[rel] {
			t.Errorf("%s was not copied", rel)
		}
	}
	// the old folder was not written through the link
	for rel, body := range modelFiles {
		if read(t, filepath.Join(old, filepath.FromSlash(rel))) != body {
			t.Errorf("the old %s changed", rel)
		}
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: v.Folders[0].Old.Dir}); err != nil {
		t.Fatal(err)
	}
	for rel, body := range modelFiles {
		if read(t, filepath.Join(dest, filepath.FromSlash(rel))) != body {
			t.Errorf("after deleting the old folder %s is gone: the only copy was the old one", rel)
		}
	}
}

// A1: a link that appears after the copy, and leads to the old file, is checked again before each deletion.
func TestGuard_TheDeletionChecksAgainThatTheCopyIsNotALinkToTheFileItDeletes(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "nas", "models")
	f.change(Models, dest, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	old := v.Folders[0].Old.Dir
	// somebody replaces the good copy with a link to the old file
	target := filepath.Join(dest, "llm", "b.gguf")
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(old, "llm", "b.gguf"), target); err != nil {
		t.Fatal(err)
	}
	out, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(old, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] {
		t.Fatal("the only file there was is gone")
	}
	left := strings.Join(out.Left, " ")
	if !strings.Contains(left, "llm/b.gguf") {
		t.Errorf("it is said that it was not deleted: %v", out.Left)
	}
}

// A1: a hard link is a copy: deleting one name loses nothing, and that is proved.
func TestGuard_AHardLinkIsACopyAndDeletingTheOldNameLosesNothing(t *testing.T) {
	f := newFixture(t)
	f.models(map[string]string{"a.safetensors": strings.Repeat("a", 4000)})
	dest := filepath.Join(f.root, "nas", "models")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(f.install, "models", "a.safetensors"), filepath.Join(dest, "a.safetensors")); err != nil {
		t.Skip("no hard links here")
	}
	if _, err := f.change(Models, dest, Copy, CodeForeign); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: v.Folders[0].Old.Dir}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dest, "a.safetensors")) != strings.Repeat("a", 4000) {
		t.Fatal("the content survived the deletion of the other name")
	}
}
