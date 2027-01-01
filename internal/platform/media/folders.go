package media

// folders.go: whether a folder of the models or of the results is really there (spec container-web-setup, "a folder that is not there stops writing").
// A network folder that is not mounted leaves an ordinary, empty, writable folder at its mount point, and writing there fills the local disk. So the
// server leaves its mark in each configured folder and remembers that it did: a remembered folder without the mark is not the folder it was.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Marker is the file the server leaves in a folder it keeps models or results in.
const Marker = ".veritmo-folder"

// answerWithin is how long a folder has to answer: a network folder whose server is gone may never do.
var answerWithin = 8 * time.Second

var (
	rememberedMu sync.Mutex
	remembered   = map[string]bool{}
)

func isRemembered(dir string) bool {
	rememberedMu.Lock()
	defer rememberedMu.Unlock()
	return remembered[filepath.Clean(dir)]
}

func remember(dir string) {
	rememberedMu.Lock()
	defer rememberedMu.Unlock()
	remembered[filepath.Clean(dir)] = true
}

// Watch marks the folders that are there and remembers, in the file statePath, the ones it marked, so that from then on Available tells them from
// the empty folder under a mount that is missing. A folder that was marked before stays remembered whether or not it is there now. It returns what
// is wrong with each folder that is not available, by folder.
func Watch(statePath string, dirs ...string) map[string]error {
	var known []string
	if b, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(b, &known)
	}
	for _, d := range known {
		remember(d)
	}
	problems := map[string]error{}
	changed := false
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if err := Available(dir); err != nil {
			problems[dir] = err
			continue
		}
		if err := answering(dir, func() error { return writeMarker(dir) }); err != nil {
			problems[dir] = err
			continue
		}
		if !isRemembered(dir) {
			remember(dir)
			known = append(known, filepath.Clean(dir))
			changed = true
		}
	}
	if changed {
		if b, err := json.Marshal(known); err == nil {
			_ = os.MkdirAll(filepath.Dir(statePath), 0o755)
			_ = os.WriteFile(statePath, b, 0o644)
		}
	}
	return problems
}

// Forget takes the folders out of the ones that were marked before (the file statePath and what this process remembers): a folder that was deleted on purpose is
// not "a network folder that is not mounted", so that if it is made again, empty, it is a new folder and not a missing mount.
func Forget(statePath string, dirs ...string) {
	gone := map[string]bool{}
	for _, d := range dirs {
		if d != "" {
			gone[filepath.Clean(d)] = true
		}
	}
	rememberedMu.Lock()
	for d := range gone {
		delete(remembered, d)
	}
	rememberedMu.Unlock()
	var known []string
	b, err := os.ReadFile(statePath)
	if err != nil || json.Unmarshal(b, &known) != nil {
		return
	}
	kept := known[:0]
	for _, d := range known {
		if !gone[filepath.Clean(d)] {
			kept = append(kept, d)
		}
	}
	if len(kept) == len(known) {
		return
	}
	if out, err := json.Marshal(kept); err == nil {
		_ = os.WriteFile(statePath, out, 0o644)
	}
}

// Known says whether the folder was marked before: it is then never created again, only waited for.
func Known(statePath, dir string) bool {
	var known []string
	if b, err := os.ReadFile(statePath); err == nil {
		_ = json.Unmarshal(b, &known)
	}
	for _, d := range known {
		if d == filepath.Clean(dir) {
			return true
		}
	}
	return false
}

func writeMarker(dir string) error {
	p := filepath.Join(dir, Marker)
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	return os.WriteFile(p, []byte("Veritmo keeps files in this folder. If it is missing, Veritmo takes the folder for not being mounted.\n"), 0o644)
}

// answering runs a look at a folder and gives up when the folder does not answer.
func answering(dir string, look func() error) error {
	done := make(chan error, 1)
	go func() { done <- look() }()
	select {
	case err := <-done:
		return err
	case <-time.After(answerWithin):
		return fmt.Errorf("the folder %s does not answer (a network folder whose server is off?)", dir)
	}
}

// ErrNotMounted is the folder that is there without the mark it was given: what is mounted on it is missing.
var ErrNotMounted = errors.New("its mark is missing: the network folder is probably not mounted (if you emptied it on purpose, delete folders.json next to the database)")

// probe is the look itself: a folder, with its mark when it was given one, that can be written.
func probe(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return fmt.Errorf("%s is not there", dir)
	}
	if isRemembered(dir) {
		if _, err := os.Stat(filepath.Join(dir, Marker)); err != nil {
			return fmt.Errorf("%s: %w", dir, ErrNotMounted)
		}
	}
	f, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return fmt.Errorf("%s cannot be written: %w", dir, err)
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// AnswerWithin is how long a folder has to answer before it counts as not available.
func AnswerWithin() time.Duration { return answerWithin }
