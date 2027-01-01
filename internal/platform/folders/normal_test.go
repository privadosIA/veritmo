package folders

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/media"
)

// the most ordinary thing: an install with everything inside, the models taken to the NAS and then the projects. Nothing may get out of sight: the second change
// says before it starts that the old folder of the first stays where it is (with its path and its size) and has to be deleted by hand, and it asks to be
// accepted; afterwards every folder is where it should be, and what was set aside is still on the disk.
func TestNormalCase_ModelsToTheNASThenProjectsWithARestartBetween(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	f.projects(projectFiles)
	nasModels, nasMedia := filepath.Join(f.root, "nas", "models"), filepath.Join(f.root, "nas", "media")

	if _, err := f.change(Models, nasModels, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("models: %v %s", err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	oldModels := filepath.Join(f.install, "models.migrated")
	if _, err := os.Stat(oldModels); err != nil {
		t.Fatalf("the old models were put aside: %v", err)
	}

	// before the second change: the old folder of the first is said, with its size
	v, err := f.m.Check(context.Background(), CheckRequest{Role: Media, Dir: nasMedia, Mode: Copy})
	if err != nil || !v.OK {
		t.Fatalf("%+v %v", v, err)
	}
	var w *Problem
	for i := range v.Warnings {
		if v.Warnings[i].Code == CodeOldStays {
			w = &v.Warnings[i]
		}
	}
	if w == nil || w.Detail == nil || w.Detail.Other != oldModels || w.Detail.Role != Models || w.Detail.Bytes < 12000 || w.Detail.Files != 3 ||
		!strings.Contains(w.Message, oldModels) || !strings.Contains(w.Message, "by hand") {
		t.Fatalf("the warning of the old folder that stays: %+v", w)
	}
	// and it has to be accepted: nothing starts without it
	_, err = f.m.Change(context.Background(), ChangeRequest{Role: Media, Dir: nasMedia, Mode: Copy})
	if r := refusal(t, err); r.Status != 422 || len(r.Warnings) == 0 || r.Warnings[0].Code != CodeOldStays {
		t.Fatalf("the change asks to accept it: %+v", r)
	}
	if _, err := f.change(Media, nasMedia, Copy, CodeOldStays); err != nil || f.state() != StateRestartPending {
		t.Fatalf("projects: %v %s", err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)

	// where everything is now
	if got, err := os.Readlink(filepath.Join(f.install, "models")); err != nil || got != nasModels {
		t.Errorf("models leads to the NAS: %q %v", got, err)
	}
	if read(t, filepath.Join(nasModels, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] {
		t.Error("the models are whole on the NAS")
	}
	if read(t, filepath.Join(nasMedia, "demo", "config", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Error("the projects are whole on the NAS")
	}
	if read(t, filepath.Join(oldModels, "sd", "a.safetensors")) != modelFiles["sd/a.safetensors"] {
		t.Error("the old models are still where the warning said: nothing was deleted behind the person's back")
	}
	aside, _ := filepath.Glob(filepath.Join(f.install, "projects.before-*"))
	if len(aside) != 1 {
		t.Fatalf("the old projects were put aside: %v", aside)
	}
	// the screen shows the old folder of the last change; the one of the models is the one the warning named
	view, _ := f.m.View(context.Background())
	if o := view.Folders[1].Old; o == nil || o.Dir != aside[0] || !o.CanDelete {
		t.Errorf("the old folder of the projects: %+v", o)
	}
	if c, _ := ReadChoice(f.db); c.Models == nil || c.Models.Dir != nasModels || c.Media == nil || c.Media.Dir != nasMedia {
		t.Errorf("both choices are saved: %+v", c)
	}
}

// the same without restarting between the two: the second change is refused with the reason, and nothing is lost; once the server restarts it goes on.
func TestNormalCase_ProjectsBeforeTheRestartOfTheModelsAreRefusedAndNothingIsLost(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	f.projects(projectFiles)
	nasModels, nasMedia := filepath.Join(f.root, "nas", "models"), filepath.Join(f.root, "nas", "media")
	if _, err := f.change(Models, nasModels, Copy); err != nil || f.state() != StateRestartPending {
		t.Fatalf("%v %s", err, f.state())
	}
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Media, Dir: nasMedia, Mode: Copy})
	r := refusal(t, err)
	if r.Reason != "job_running" || !strings.Contains(strings.ToLower(r.Message), "restart") {
		t.Fatalf("it says why and what to do: %+v", r)
	}
	if _, err := os.Stat(nasMedia); !os.IsNotExist(err) {
		t.Error("nothing was written for the refused change")
	}
	if c, _ := ReadChoice(f.db); c.Models == nil || c.Media != nil {
		t.Errorf("the first choice stays and the second was not made: %+v", c)
	}
	// the check of the second folder still works and already says what will stay
	v, _ := f.m.Check(context.Background(), CheckRequest{Role: Media, Dir: nasMedia, Mode: Copy})
	if !v.OK {
		t.Errorf("%+v", v)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if _, err := f.change(Media, nasMedia, Copy, CodeOldStays); err != nil || f.state() != StateRestartPending {
		t.Fatalf("after the restart it goes on: %v %s", err, f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	for _, p := range []string{filepath.Join(nasModels, "sd", "a.safetensors"), filepath.Join(nasMedia, "demo", "config", "scenes.yaml"), filepath.Join(f.install, "models.migrated", "sd", "a.safetensors")} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s is missing: %v", p, err)
		}
	}
}

// when the start does not set a folder aside because its copy is not whole, the person is told by the view of the panel and by `veritmo folders`, not only by
// the log; the note goes away when it is no longer true.
func TestNotes_AFolderThatWasNotSetAsideBecauseTheCopyIsNotWholeIsShownNotOnlyLogged(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	nas := filepath.Join(f.root, "nas", "media")
	if _, err := f.change(Media, nas, Copy); err != nil {
		t.Fatal(err)
	}
	f.restart()
	local := filepath.Join(f.install, "references")
	writeTree(t, f.install, map[string]string{"references/kit/one.json": `{"k":1}`})
	links := []media.Link{{Local: local, Target: filepath.Join(nas, "_library", "references")}}
	if notes := f.m.ReconcileAtStart(links); len(notes) == 0 {
		t.Fatalf("the start says it did not link it: %v", notes)
	}
	v, _ := f.m.View(context.Background())
	if len(v.Notes) == 0 || v.Notes[0].Detail == nil || v.Notes[0].Detail.Reason != NoteNotWhole || v.Notes[0].Detail.Folder != local || v.Notes[0].Detail.Target == "" || v.Notes[0].Detail.FirstMissing != "kit/one.json" {
		t.Fatalf("the note carries its parts: %+v", v.Notes)
	}
	if len(v.Notes) == 0 || v.Notes[0].Code != CodeLinkNote || !strings.Contains(v.Notes[0].Message, local) || !strings.Contains(v.Notes[0].Message, "stays where it is") {
		t.Fatalf("the view carries the note: %+v", v.Notes)
	}
	// the notes are made again at every start: when the folder is not there any more, there is nothing to say
	if err := os.RemoveAll(local); err != nil {
		t.Fatal(err)
	}
	if notes := f.m.ReconcileAtStart(links); len(notes) != 0 {
		t.Fatalf("%v", notes)
	}
	if v, _ := f.m.View(context.Background()); len(v.Notes) != 0 {
		t.Errorf("no note when there is nothing to say: %+v", v.Notes)
	}
}
