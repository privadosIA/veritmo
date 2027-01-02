package folders

// inuse_test.go: the old folder of one folder is not deleted while the folder in use of the other one is, holds or is inside it.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// twice changes a folder two times, with a restart after each, so that its old folder is the first one (a) and the one in use is the second (b).
func twice(t *testing.T, f *fixture, role Role, a, b string) {
	t.Helper()
	if _, err := f.change(role, a, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("%s to a: %v %s", role, err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if _, err := f.change(role, b, Copy, CodeOldStays); err != nil || f.state() != StateRestartPending {
		t.Fatalf("%s to b: %v %s", role, err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
}

// takeInto makes the other folder use dir, as it is ("use what is there"), accepting what the check says about it.
func takeInto(t *testing.T, f *fixture, role Role, dir string) {
	t.Helper()
	j, err := f.change(role, dir, UseThere, CodeForeign, CodeMissingProj, CodeOldStays, CodeCreatedSince)
	if err != nil || j.State != StateRestartPending && f.state() != StateRestartPending {
		t.Fatalf("%s into %s: %v %s", role, dir, err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
}

func inUseRefusal(t *testing.T, f *fixture, role Role, old string) {
	t.Helper()
	v, _ := f.m.View(context.Background())
	o := v.Folders[map[Role]int{Models: 0, Media: 1}[role]].Old
	if o == nil || o.Dir != old || o.CanDelete || !contains(o.Blockers, "in_use") {
		t.Fatalf("the screen says it is in use: %+v", o)
	}
	_, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: role, Confirm: old})
	if r := refusal(t, err); r.Reason != "in_use" {
		t.Fatalf("it is refused as in use: %+v", r)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("and nothing was deleted: %v", err)
	}
}

func TestInUse_TheOldModelsAreNotDeletedWhileTheProjectsUseThatFolderOrOneInsideIt(t *testing.T) {
	for _, inside := range []string{"", "proyectos"} {
		name := "same folder"
		if inside != "" {
			name = "a folder inside it"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.models(modelFiles)
			a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
			twice(t, f, Models, a, b)
			// the old models are in a: they can be deleted now
			if v, _ := f.m.View(context.Background()); v.Folders[0].Old == nil || v.Folders[0].Old.Dir != a || !v.Folders[0].Old.CanDelete {
				t.Fatalf("they can be deleted: %+v", v.Folders[0].Old)
			}
			dir := filepath.Join(a, inside)
			writeTree(t, dir, map[string]string{"demo/scenes.yaml": "scenes: []\n"})
			takeInto(t, f, Media, dir)
			inUseRefusal(t, f, Models, a)
			if read(t, filepath.Join(a, "sd", "a.safetensors")) != modelFiles["sd/a.safetensors"] {
				t.Fatal("the old models are whole")
			}
		})
	}
}

func TestInUse_TheOldProjectsAreNotDeletedWhileTheModelsUseThatFolderOrOneInsideIt(t *testing.T) {
	for _, inside := range []string{"", "modelos"} {
		name := "same folder"
		if inside != "" {
			name = "a folder inside it"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.projects(projectFiles)
			a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
			twice(t, f, Media, a, b)
			if v, _ := f.m.View(context.Background()); v.Folders[1].Old == nil || v.Folders[1].Old.Dir != a || !v.Folders[1].Old.CanDelete {
				t.Fatalf("they can be deleted: %+v", v.Folders[1].Old)
			}
			dir := filepath.Join(a, inside)
			writeTree(t, dir, map[string]string{"sd/a.safetensors": "weights"})
			takeInto(t, f, Models, dir)
			inUseRefusal(t, f, Media, a)
		})
	}
}

// One that goes the other way: the folder in use is above the old one, or the old one is above it.
func TestInUse_TheOldFolderInsideTheOneInUseIsRefusedToo(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	root := filepath.Join(f.root, "nas")
	a, b := filepath.Join(root, "models-a"), filepath.Join(f.root, "b")
	twice(t, f, Models, a, b)
	// the projects go to the folder that holds the old models
	takeInto(t, f, Media, root)
	inUseRefusal(t, f, Models, a)
}

// A deletion that was cut is not gone on into the folder the other one uses now, and the refusal does not depend on how it started.
func TestInUse_ACutDeletionDoesNotGoOnIntoAFolderTheOtherUses(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
	twice(t, f, Models, a, b)
	f.m.mu.Lock()
	f.m.recs[Models].Removal = &Removal{Role: Models, State: RemovalCancelled, Phase: "deleting", FilesTotal: 3, FilesDone: 1, RemovedFiles: 1, CanResume: true}
	f.m.save()
	f.m.mu.Unlock()
	writeTree(t, a, map[string]string{"demo/scenes.yaml": "scenes: []\n"})
	takeInto(t, f, Media, a)
	_, err := f.m.StartDeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: a})
	if r := refusal(t, err); r.Reason != "in_use" {
		t.Fatalf("resuming is refused too: %+v", r)
	}
	if rm := f.m.Removal(); rm == nil || rm.State != RemovalCancelled || rm.RemovedFiles != 1 {
		t.Fatalf("the cut deletion stays as it was: %+v", rm)
	}
}

// The normal case, each in its own folder, is deleted as before; and the old place that is a link to the new copy is not a reason to refuse.
func TestInUse_SeparateFoldersAreDeletedAsBefore(t *testing.T) {
	f, _, _, oldModels, oldMedia := both(t)
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: oldModels}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Media, Confirm: oldMedia}); err != nil {
		t.Fatal(err)
	}
}

func TestInUse_AnOldPlaceThatIsNowALinkToTheNewCopyIsNotRefused(t *testing.T) {
	f, nasModels, _, oldModels, _ := both(t)
	// the old place of the models is a link to the copy, and the projects are in the same folder as the copy
	if err := os.RemoveAll(oldModels); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(nasModels, oldModels); err != nil {
		t.Skip("no links here")
	}
	f.m.mu.Lock()
	dirs := oldDirs(f.m.recs[Models])
	got := f.m.usedByTheOther(f.m.recs[Models], dirs)
	f.m.mu.Unlock()
	if got != "" {
		t.Fatalf("a link to the new copy is where the copy is: %s", got)
	}
}
