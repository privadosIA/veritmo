package folders

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"veritmo/internal/platform/media"
)

// deletable leaves a copy of the models made, the server restarted and the old folder ready to be deleted.
func deletable(t *testing.T) (*fixture, string, string) {
	t.Helper()
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "nas", "models")
	if _, err := f.change(Models, dest, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	return f, dest, v.Folders[0].Old.Dir
}

func waitRemoval(t *testing.T, m *Manager, want RemovalState) *Removal {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if rm := m.Removal(); rm != nil && rm.State == want {
			return rm
		}
		if time.Now().After(deadline) {
			t.Fatalf("the deletion never reached %s: %+v", want, m.Removal())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Deleting the old folder is a job in the background, like the copy: it answers at once, it shows its progress, and it does not depend on who asked.
func TestRemoval_IsAJobInTheBackgroundThatDoesNotDependOnWhoAsked(t *testing.T) {
	f, dest, old := deletable(t)
	slow := &slowReads{gate: make(chan struct{})}
	f.host.FS = slow
	f.m = NewManager(f.host)
	f.m.Applied(f.host.Resolved)

	ctx, cancel := context.WithCancel(context.Background())
	rm, err := f.m.StartDeleteOld(ctx, DeleteOldRequest{Role: Models, Confirm: old})
	if err != nil {
		t.Fatal(err)
	}
	if rm.State != RemovalRunning {
		t.Fatalf("it answers while it runs: %+v", rm)
	}
	cancel() // the page is closed, the client gives up: the deletion goes on
	time.Sleep(50 * time.Millisecond)
	if cur := f.m.Removal(); cur == nil || cur.State != RemovalRunning {
		t.Fatalf("closing the page does not stop it: %+v", cur)
	}
	v, _ := f.m.View(context.Background())
	if v.Removal == nil || v.Folders[0].Old == nil || v.Folders[0].Old.Removal == nil || !contains(v.Folders[0].Old.Blockers, "removing") || v.Folders[0].Old.CanDelete {
		t.Fatalf("the view shows it and the old folder cannot be deleted twice: %+v", v.Folders[0].Old)
	}
	if _, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); refusal(t, err).Reason != "job_running" {
		t.Fatal("a second one is refused while the first goes on")
	}
	if _, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: filepath.Join(f.root, "otra"), Mode: Copy}); err == nil {
		t.Fatal("no change of folder while the old one is being deleted")
	}
	close(slow.gate)
	done := waitRemoval(t, f.m, RemovalDone)
	if done.RemovedFiles != 3 || len(done.Left) != 0 {
		t.Fatalf("%+v", done)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("the old folder is gone")
	}
	if read(t, filepath.Join(dest, "sd", "a.safetensors")) != modelFiles["sd/a.safetensors"] {
		t.Fatal("the new one is whole")
	}
	// what it did stays in the view after it ended, and in the record: a page opened later sees it
	f.restart()
	if r := f.m.Removal(); r == nil || r.State != RemovalDone || r.RemovedFiles != 3 {
		t.Fatalf("it is remembered: %+v", r)
	}
}

// Cut and go on: what was deleted stays deleted, and asking again goes on with the rest.
func TestRemoval_CanBeCutAndContinued(t *testing.T) {
	f, dest, old := deletable(t)
	slow := &slowReads{gate: make(chan struct{})}
	f.host.FS = slow
	f.m = NewManager(f.host)
	f.m.Applied(f.host.Resolved)
	if _, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); err != nil {
		t.Fatal(err)
	}
	// it reads the first files, then it is held; cut it there
	time.Sleep(100 * time.Millisecond)
	cancelled := make(chan error, 1)
	go func() { _, err := f.m.CancelRemoval(); cancelled <- err }()
	time.Sleep(50 * time.Millisecond)
	close(slow.gate) // the read that was held ends, and the cut is seen at the next file
	if err := <-cancelled; err != nil {
		t.Fatal(err)
	}
	cut := waitRemoval(t, f.m, RemovalCancelled)
	if !cut.CanResume || cut.FilesDone >= cut.FilesTotal && cut.RemovedFiles == 3 {
		t.Fatalf("it stopped before the end: %+v", cut)
	}
	// go on
	f.host.FS = nil
	f.m = NewManager(f.host)
	f.m.Applied(f.host.Resolved)
	if _, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); err != nil {
		t.Fatal(err)
	}
	done := waitRemoval(t, f.m, RemovalDone)
	if done.RemovedFiles != 3 {
		t.Fatalf("what was deleted before counts: %+v", done)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("the old folder is gone")
	}
	if read(t, filepath.Join(dest, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] {
		t.Fatal("the new one is whole")
	}
}

// A server that stops while it deletes leaves it interrupted, not running for ever, and asking again goes on.
func TestRemoval_AServerThatStoppedLeavesItInterrupted(t *testing.T) {
	f, _, old := deletable(t)
	f.m.mu.Lock()
	f.m.recs[Models].Removal = &Removal{Role: Models, State: RemovalRunning, Phase: "checking", FilesTotal: 3, FilesDone: 1}
	f.m.save()
	f.m.mu.Unlock()
	f.restart()
	rm := f.m.Removal()
	if rm == nil || rm.State != RemovalInterrupted || !rm.CanResume {
		t.Fatalf("%+v", rm)
	}
	if _, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); err != nil {
		t.Fatal(err)
	}
	waitRemoval(t, f.m, RemovalDone)
}

// The old folder that was deleted is forgotten: its path leaves folders.json, so that if the folder is made again, empty, it is a new folder and not a network
// folder whose mount is off (not_mounted). One that is not gone (the person's own files are left in it) is still remembered.
func TestRemoval_ADeletedOldFolderIsForgotten(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "nas", "models")
	f.change(Models, dest, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	old := v.Folders[0].Old.Dir
	state := filepath.Join(filepath.Dir(f.db), "folders.json")
	if probs := media.Watch(state, old); len(probs) != 0 {
		t.Fatalf("the old folder was marked while it was in use: %v", probs)
	}
	if !media.Known(state, old) {
		t.Fatal("it is remembered")
	}
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatalf("the old folder is gone: %s", old)
	}
	if media.Known(state, old) {
		t.Error("its path is still in folders.json")
	}
	if err := os.MkdirAll(old, 0o755); err != nil { // made again, empty
		t.Fatal(err)
	}
	if err := media.Available(old); err != nil {
		t.Errorf("a folder made again after it was deleted on purpose is not a mount that is off: %v", err)
	}
}
