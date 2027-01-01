package tty

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestIsTerminal_AFileAPipeAndABufferAreNot(t *testing.T) {
	if IsTerminal(&bytes.Buffer{}) {
		t.Error("a buffer is not a terminal")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if IsTerminal(f) {
		t.Error("a file is not a terminal")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if IsTerminal(w) {
		t.Error("a pipe (what the journal of systemd and a container's log are) is not a terminal")
	}
	var nilFile *os.File
	if IsTerminal(nilFile) {
		t.Error("nothing is not a terminal")
	}
	if null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		defer null.Close()
		if IsTerminal(null) {
			t.Error("the null device is not a terminal")
		}
	}
}
