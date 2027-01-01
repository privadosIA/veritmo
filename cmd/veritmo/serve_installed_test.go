package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSomethingInstalled(t *testing.T) {
	dir := t.TempDir()
	if somethingInstalled(dir) {
		t.Error("an empty folder")
	}
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if somethingInstalled(dir) {
		t.Error("an empty bin/")
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "sd"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !somethingInstalled(dir) {
		t.Error("a program in bin/")
	}
}
