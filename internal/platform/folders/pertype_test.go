package folders

// pertype_test.go: each folder (models, media) remembers its own last change and so its own old folder (spec folder-choice).

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// both leaves the models and the projects changed, each with its restart, and returns where their old folders are.
func both(t *testing.T) (f *fixture, nasModels, nasMedia, oldModels, oldMedia string) {
	t.Helper()
	f = newFixture(t)
	f.models(modelFiles)
	f.projects(projectFiles)
	nasModels, nasMedia = filepath.Join(f.root, "nas", "models"), filepath.Join(f.root, "nas", "media")
	if _, err := f.change(Models, nasModels, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("models: %v %s", err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if _, err := f.change(Media, nasMedia, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("projects: %v %s", err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	if v.Folders[0].Old == nil || v.Folders[1].Old == nil {
		t.Fatalf("both folders show their old folder: %+v %+v", v.Folders[0].Old, v.Folders[1].Old)
	}
	return f, nasModels, nasMedia, v.Folders[0].Old.Dir, v.Folders[1].Old.Dir
}

// A change of the projects does not make the models forget their old folder, and it is deleted by its own confirmation, with the projects' one still there.
func TestPerType_BothOldFoldersAreKeptAndDeletedEachOnItsOwn(t *testing.T) {
	f, nasModels, nasMedia, oldModels, oldMedia := both(t)
	if oldModels == oldMedia || !strings.HasSuffix(oldModels, "models.migrated") {
		t.Fatalf("two different old folders: %s %s", oldModels, oldMedia)
	}
	// the confirmation of one does not delete the other
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Media, Confirm: oldModels}); refusal(t, err).Status != 422 {
		t.Fatal("the path of the other folder is not the confirmation")
	}
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: oldModels}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldModels); err == nil {
		t.Fatal("the old models are gone")
	}
	if _, err := os.Stat(oldMedia); err != nil {
		t.Fatalf("the old projects are still there: %v", err)
	}
	v, _ := f.m.View(context.Background())
	if v.Folders[0].Old != nil || v.Folders[1].Old == nil || !v.Folders[1].Old.CanDelete {
		t.Fatalf("the models have none left and the projects still have theirs: %+v %+v", v.Folders[0].Old, v.Folders[1].Old)
	}
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Media, Confirm: oldMedia}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(nasModels, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] || read(t, filepath.Join(nasMedia, "demo", "config", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Fatal("the new folders are whole")
	}
	// what it is remembered after a restart: each has its own
	f.restart()
	if f.m.RemovalOf(Models) == nil || f.m.RemovalOf(Media) == nil {
		t.Fatal("each deletion is remembered")
	}
}

// A change of one folder touches neither the record nor the manifest of the other.
func TestPerType_AChangeOfOneNeverTouchesTheOther(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	f.projects(projectFiles)
	nasModels, nasMedia := filepath.Join(f.root, "nas", "models"), filepath.Join(f.root, "nas", "media")
	if _, err := f.change(Models, nasModels, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	manifest, recBefore := f.m.manifestPath(Models), ""
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatalf("the copy of the models left its manifest: %v", err)
	}
	f.m.mu.Lock()
	b, _ := json.Marshal(f.m.recs[Models])
	recBefore = string(b)
	f.m.mu.Unlock()

	if _, err := f.change(Media, nasMedia, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	after, err := os.ReadFile(manifest)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the manifest of the models is as it was: %v", err)
	}
	if _, err := os.Stat(f.m.manifestPath(Media)); err != nil {
		t.Fatalf("the projects have their own: %v", err)
	}
	f.m.mu.Lock()
	b, _ = json.Marshal(f.m.recs[Models])
	f.m.mu.Unlock()
	if string(b) != recBefore {
		t.Fatalf("the record of the models is as it was:\n%s\n%s", recBefore, b)
	}
	// and a new change of the projects that fails does not either
	if _, err := f.change(Media, filepath.Join(f.root, "otra", "media"), Copy, CodeOldStays); err != nil {
		t.Fatal(err)
	}
	after, _ = os.ReadFile(manifest)
	if string(after) != string(before) {
		t.Fatal("the manifest of the models is still as it was")
	}
}

// A deletion that was cut goes on after a change of the other folder, and after a restart.
func TestPerType_ACutDeletionGoesOnAfterAChangeOfTheOther(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	f.projects(projectFiles)
	nasModels, nasMedia := filepath.Join(f.root, "nas", "models"), filepath.Join(f.root, "nas", "media")
	if _, err := f.change(Models, nasModels, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	old := v.Folders[0].Old.Dir
	// the server stopped in the middle of the deletion
	f.m.mu.Lock()
	f.m.recs[Models].Removal = &Removal{Role: Models, State: RemovalRunning, Phase: "checking", FilesTotal: 3, FilesDone: 1, RemovedFiles: 1}
	f.m.save()
	f.m.mu.Unlock()
	f.restart()
	if _, err := f.change(Media, nasMedia, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ = f.m.View(context.Background())
	if v.Removal == nil || v.Removal.State != RemovalInterrupted || !v.Removal.CanResume || v.Removal.Role != Models {
		t.Fatalf("the cut deletion is still shown: %+v", v.Removal)
	}
	if v.Folders[0].Old == nil || v.Folders[0].Old.Dir != old {
		t.Fatalf("and its old folder: %+v", v.Folders[0].Old)
	}
	if _, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); err != nil {
		t.Fatal(err)
	}
	done := waitRemoval(t, f.m, RemovalDone)
	if done.Role != Models || done.RemovedFiles < 3 {
		t.Fatalf("it went on: %+v", done)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("the old models are gone")
	}
	if v, _ = f.m.View(context.Background()); v.Folders[1].Old == nil {
		t.Fatal("the old folder of the projects was not touched")
	}
}

// The warning old_stays is for a second change of the SAME folder, which does forget the old one; a change that goes back to it does not.
func TestPerType_OldStaysOnlyForASecondChangeOfTheSameFolder(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
	if _, err := f.change(Models, a, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	oldModels := filepath.Join(f.install, "models.migrated")
	check := func(role Role, dir string, mode Mode) *Problem {
		v, err := f.m.Check(context.Background(), CheckRequest{Role: role, Dir: dir, Mode: mode})
		if err != nil || !v.OK {
			t.Fatalf("%+v %v", v, err)
		}
		for i := range v.Warnings {
			if v.Warnings[i].Code == CodeOldStays {
				return &v.Warnings[i]
			}
		}
		return nil
	}
	if w := check(Media, filepath.Join(f.root, "m"), Copy); w != nil {
		t.Fatalf("not for the other folder: %+v", w)
	}
	w := check(Models, b, Copy)
	if w == nil || w.Detail == nil || w.Detail.Other != oldModels || w.Detail.Role != Models || w.Detail.Files != 3 || !strings.Contains(w.Message, "by hand") {
		t.Fatalf("the second change of the models forgets their old folder: %+v", w)
	}
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: b, Mode: Copy})
	if r := refusal(t, err); r.Status != 422 || len(r.Warnings) == 0 || r.Warnings[0].Code != CodeOldStays {
		t.Fatalf("it has to be accepted: %+v", r)
	}
	if _, err := f.change(Models, b, Copy, CodeOldStays); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if v, _ := f.m.View(context.Background()); v.Folders[0].Old == nil || v.Folders[0].Old.Dir != a {
		t.Fatalf("the old folder is now the one of the last change: %+v", v.Folders[0].Old)
	}
	if _, err := os.Stat(oldModels); err != nil {
		t.Fatal("what it warned about stays where it was")
	}
	// deleted, there is nothing to forget
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: a}); err != nil {
		t.Fatal(err)
	}
	if w := check(Models, filepath.Join(f.root, "c"), Copy); w != nil {
		t.Fatalf("nothing to warn about: %+v", w)
	}
}

// ---- the file of 0.8.0: one record, whatever the folder was ----

// asLegacy leaves what 0.8.0 kept of the last change of a folder: its record alone in folders-job.json and its manifest with the old name.
func asLegacy(t *testing.T, f *fixture, role Role, withManifest bool) {
	t.Helper()
	f.m.mu.Lock()
	r := *f.m.recs[role]
	f.m.mu.Unlock()
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.m.jobPath(), append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(filepath.Dir(f.db), ManifestFile)
	_ = os.Remove(f.m.manifestPath(Models))
	_ = os.Remove(f.m.manifestPath(Media))
	if withManifest {
		if err := os.WriteFile(legacy, []byte("legacy manifest"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegacyFile_AFinishedChangeKeepsItsOldFolderAndItsManifest(t *testing.T) {
	for _, role := range []Role{Models, Media} {
		t.Run(string(role), func(t *testing.T) {
			f := newFixture(t)
			f.models(modelFiles)
			f.projects(projectFiles)
			dir := filepath.Join(f.root, "nas", string(role))
			if _, err := f.change(role, dir, Copy); err != nil {
				t.Fatal(err)
			}
			f.restart()
			f.m.ReconcileAtStart(nil)
			v, _ := f.m.View(context.Background())
			idx := map[Role]int{Models: 0, Media: 1}[role]
			old := v.Folders[idx].Old
			if old == nil {
				t.Fatal("it has an old folder")
			}
			asLegacy(t, f, role, true)
			f.restart()
			f.m.ReconcileAtStart(nil)
			v, _ = f.m.View(context.Background())
			if got := v.Folders[idx].Old; got == nil || got.Dir != old.Dir || got.Files != old.Files || !got.Verified || !got.CanDelete {
				t.Fatalf("the old folder of 0.8.0 is there: %+v (was %+v)", got, old)
			}
			if v.Folders[1-idx].Old != nil {
				t.Fatal("and only for its folder")
			}
			if j, _ := f.m.Job(context.Background()); j == nil || j.Role != role || j.State != StateDone || !j.Verified {
				t.Fatalf("%+v", j)
			}
			if b, err := os.ReadFile(f.m.manifestPath(role)); err != nil || string(b) != "legacy manifest" {
				t.Fatalf("its manifest is now the one of its folder: %v", err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(f.db), ManifestFile)); err == nil {
				t.Fatal("the old name is not left behind")
			}
			// the other folder is changed afterwards: the old folder of 0.8.0 is not forgotten
			other := Models
			if role == Models {
				other = Media
			}
			if _, err := f.change(other, filepath.Join(f.root, "nas", string(other)), Copy); err != nil {
				t.Fatal(err)
			}
			f.restart()
			f.m.ReconcileAtStart(nil)
			v, _ = f.m.View(context.Background())
			if got := v.Folders[idx].Old; got == nil || got.Dir != old.Dir {
				t.Fatalf("still there after a change of the other: %+v", got)
			}
			if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: role, Confirm: old.Dir}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLegacyFile_AChangeWaitingForTheRestartIsStillWaiting(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dir := filepath.Join(f.root, "nas", "models")
	if _, err := f.change(Models, dir, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("%v %s", err, f.state())
	}
	asLegacy(t, f, Models, true)
	m := NewManager(f.host) // the server has not restarted yet
	if j, _ := m.Job(context.Background()); j == nil || j.State != StateRestartPending || j.Role != Models || j.To != dir {
		t.Fatalf("%+v", j)
	}
	if g := m.Gate(); !g.Models || g.Projects {
		t.Fatalf("it still holds the models: %+v", g)
	}
	if _, err := m.Change(context.Background(), ChangeRequest{Role: Media, Dir: filepath.Join(f.root, "nas", "media"), Mode: Copy}); refusal(t, err).Reason != "job_running" {
		t.Fatal("nothing else is changed until the restart")
	}
	if _, err := m.Revert(context.Background(), Models); err != nil {
		t.Fatalf("it can still be undone: %v", err)
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Fatalf("%+v", c)
	}
}

func TestLegacyFile_AChangeThatWasHalfWayGoesOn(t *testing.T) {
	for _, role := range []Role{Models, Media} {
		t.Run(string(role), func(t *testing.T) {
			f := newFixture(t)
			f.models(modelFiles)
			f.projects(projectFiles)
			dir := filepath.Join(f.root, "nas", string(role))
			f.m.mu.Lock()
			f.m.recs[role] = &record{Job: Job{ID: "abc123abc123", Role: role, From: f.m.where(role).Root, To: dir, Mode: Copy, State: StateCopying}}
			if role == Media {
				f.m.recs[role].DstLayout = LayoutLinks
			}
			f.m.mu.Unlock()
			asLegacy(t, f, role, false)
			f.restart()
			j, _ := f.m.Job(context.Background())
			if j == nil || j.Role != role || j.State != StateInterrupted || !j.CanResume {
				t.Fatalf("%+v", j)
			}
			if _, err := f.m.Resume(context.Background()); err != nil {
				t.Fatal(err)
			}
			f.m.Wait()
			if f.state() != StateRestartPending {
				j, _ := f.m.Job(context.Background())
				t.Fatalf("%+v", j)
			}
		})
	}
}

func TestLegacyFile_ACutDeletionGoesOn(t *testing.T) {
	f, _, old := deletable(t)
	f.m.mu.Lock()
	f.m.recs[Models].Removal = &Removal{Role: Models, State: RemovalCancelled, Phase: "deleting", FilesTotal: 3, FilesDone: 1, RemovedFiles: 1, CanResume: true}
	f.m.mu.Unlock()
	asLegacy(t, f, Models, true)
	f.restart()
	if rm := f.m.Removal(); rm == nil || rm.State != RemovalCancelled || !rm.CanResume || rm.RemovedFiles != 1 {
		t.Fatalf("the cut deletion of 0.8.0: %+v", rm)
	}
	if _, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: old}); err != nil {
		t.Fatal(err)
	}
	if done := waitRemoval(t, f.m, RemovalDone); done.RemovedFiles < 3 {
		t.Fatalf("what was deleted before counts: %+v", done)
	}
	// from the first save on, the file is the new one, and it reads again
	b, _ := os.ReadFile(f.m.jobPath())
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil || top["models"] == nil || top["job"] != nil {
		t.Fatalf("the file of both folders: %s", b)
	}
	f.restart()
	if rm := f.m.Removal(); rm == nil || rm.State != RemovalDone {
		t.Fatalf("%+v", rm)
	}
}
