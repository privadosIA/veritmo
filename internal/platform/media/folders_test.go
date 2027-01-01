package media

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A folder that was marked and is now empty is the folder under a mount that is missing: it is not available, also for a server that starts anew.
func TestAMarkedFolderThatLostItsMarkIsNotThere(t *testing.T) {
	root := t.TempDir()
	dir, state := filepath.Join(root, "nas"), filepath.Join(root, "install", "folders.json")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if p := Watch(state, dir); len(p) != 0 {
		t.Fatalf("a folder that is there: %v", p)
	}
	if !Known(state, dir) {
		t.Error("it is not remembered")
	}
	if _, err := os.Stat(filepath.Join(dir, Marker)); err != nil {
		t.Fatal("no mark was left")
	}
	if err := os.Remove(filepath.Join(dir, Marker)); err != nil {
		t.Fatal(err)
	}
	if err := Available(dir); !errors.Is(err, ErrNotMounted) {
		t.Errorf("Available = %v", err)
	}
	rememberedMu.Lock()
	remembered = map[string]bool{} // a new start: what it knows is in the file
	rememberedMu.Unlock()
	if p := Watch(state, dir); !errors.Is(p[dir], ErrNotMounted) {
		t.Errorf("after a restart: %v", p)
	}
	if _, err := os.Stat(filepath.Join(dir, Marker)); err == nil {
		t.Error("the mark was written again, under the missing mount")
	}
}

func TestAFolderThatIsMissingOrDoesNotAnswer(t *testing.T) {
	root := t.TempDir()
	gone := filepath.Join(root, "gone")
	p := Watch(filepath.Join(root, "folders.json"), gone, "")
	if len(p) != 1 || p[gone] == nil {
		t.Errorf("problems = %v", p)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("watching a folder created it")
	}
	old := answerWithin
	answerWithin = 20 * time.Millisecond
	defer func() { answerWithin = old }()
	err := answering(root, func() error { time.Sleep(time.Second); return nil })
	if err == nil || !strings.Contains(err.Error(), "does not answer") {
		t.Errorf("err = %v", err)
	}
}
