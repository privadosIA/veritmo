package folders

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/media"
)

var projectFiles = map[string]string{
	"demo/scenes.yaml":      "scenes:\n  - id: 1\n",
	"demo/scenes.yaml.bak1": "scenes: []\n",
	"demo/sources/a.png":    strings.Repeat("p", 2000),
	"demo/out/final.mp4":    strings.Repeat("v", 6000),
	"demo/cache/x.bin":      strings.Repeat("c", 500),
	"demo/tmp/t.tmp":        "temporary",
	"two/scenes.yaml":       "scenes:\n  - id: 2\n",
	"two/out/b.mp4":         strings.Repeat("w", 1000),
}

func (f *fixture) library() []media.Link { return nil }

func TestManager_ProjectsGoFromTheInstallToAMediaFolderWithLinks(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	refs := filepath.Join(f.install, "refs")
	writeTree(t, refs, map[string]string{"kit/one.json": `{"k":1}`})
	f.host.LocalLibrary = func() map[string]string { return map[string]string{"references": refs} }
	f.m = NewManager(f.host)
	dest := filepath.Join(f.root, "media")

	if _, err := f.change(Media, dest, Copy); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	// what the person reads and writes in a project is held from now until the restart
	if g := f.m.Gate(); !g.Projects || g.Reason == "" {
		t.Errorf("writes are held: %+v", g)
	}
	for rel, want := range map[string]string{
		"demo/config/scenes.yaml":          projectFiles["demo/scenes.yaml"],
		"demo/config/scenes.yaml.bak1":     projectFiles["demo/scenes.yaml.bak1"],
		"demo/config/sources/a.png":        projectFiles["demo/sources/a.png"],
		"demo/out/final.mp4":               projectFiles["demo/out/final.mp4"],
		"demo/cache/x.bin":                 projectFiles["demo/cache/x.bin"],
		"two/config/scenes.yaml":           projectFiles["two/scenes.yaml"],
		"_library/references/kit/one.json": `{"k":1}`,
	} {
		if got := read(t, filepath.Join(dest, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s: %q", rel, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "demo", "tmp")); err == nil {
		t.Error("what a run leaves in tmp/ is not copied")
	}
	c, _ := ReadChoice(f.db)
	if c.Media == nil || c.Media.Dir != dest || c.Media.Layout != LayoutLinks {
		t.Fatalf("choice: %+v", c)
	}

	// the start after the restart: the links are made from the choice
	f.restart()
	link := []media.Link{{Local: refs, Target: filepath.Join(dest, media.LibraryDir, "references")}}
	if notes := f.m.ReconcileAtStart(link); len(notes) != 0 {
		t.Fatalf("notes: %v", notes)
	}
	if !media.Linked(filepath.Join(f.install, "projects", "demo"), dest, "demo") || !media.Linked(filepath.Join(f.install, "projects", "two"), dest, "two") {
		t.Fatal("the projects are linked into the media folder")
	}
	if read(t, filepath.Join(f.install, "projects", "demo", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Error("the project reads the same scenes.yaml through the link")
	}
	if got, _ := os.Readlink(refs); got != filepath.Join(dest, media.LibraryDir, "references") {
		t.Errorf("the library folder is a link now: %q", got)
	}
	v, _ := f.m.View(context.Background())
	old := v.Folders[1].Old
	if old == nil || !strings.Contains(old.Dir, "projects.before-") || old.Bytes < 9000 {
		t.Fatalf("what was kept in the install was put aside, and it is said how much it takes: %+v", old)
	}
	if read(t, filepath.Join(old.Dir, "projects", "demo", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Error("the old project is whole in the aside folder")
	}
	// a second start changes nothing
	if notes := f.m.ReconcileAtStart(link); len(notes) != 0 {
		t.Errorf("again: %v", notes)
	}

	out, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Media, Confirm: old.Dir})
	if err != nil {
		t.Fatal(err)
	}
	if out.Files < 7 || len(out.Left) != 1 || !strings.HasSuffix(out.Left[0], "tmp/t.tmp") {
		t.Fatalf("the files that were copied go; the temporary one that was not copied is left and named: %+v", out)
	}
	if read(t, filepath.Join(f.install, "projects", "demo", "out", "final.mp4")) != projectFiles["demo/out/final.mp4"] {
		t.Error("the projects still read")
	}
}

func TestManager_PathsThatNameTheOldFolderAreReportedAndStopTheDeletion(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	// a manifest of a project names a file of the old folder with its absolute path
	abs := filepath.Join(f.install, "projects", "demo", "out", "final.mp4")
	writeTree(t, f.install, map[string]string{"projects/demo/out/manifest.json": `{"file": "` + abs + `"}`})
	dest := filepath.Join(f.root, "media")

	if _, err := f.change(Media, dest, Copy); err != nil {
		t.Fatal(err)
	}
	j, _ := f.m.Job(context.Background())
	if j.State != StateFailed || j.Error.Code != "references_found" || len(j.References) != 1 || j.References[0].Count != 1 || !strings.HasSuffix(j.References[0].Where, "manifest.json") {
		t.Fatalf("the reference is found before anything is switched: %+v", j)
	}
	if c, _ := ReadChoice(f.db); c.Media != nil {
		t.Fatal("nothing was switched")
	}
	if _, err := f.change(Media, dest, Copy, CodeReferences); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		t.Fatalf("accepted, it goes on: %s", f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	old := v.Folders[1].Old
	if old == nil || old.CanDelete || old.References != 1 {
		t.Fatalf("the old folder cannot be deleted while a path names it: %+v", old)
	}
	_, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Media, Confirm: old.Dir})
	if r := refusal(t, err); r.Reason != "references" {
		t.Fatalf("%+v", r)
	}
}

func TestManager_ProjectsMoveFromOneMediaFolderToAnotherAndTheLinksFollow(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	a, b := filepath.Join(f.root, "a"), filepath.Join(f.root, "b")
	f.change(Media, a, Copy)
	f.restart()
	f.m.ReconcileAtStart(nil)
	f.change(Media, b, Copy, CodeOldStays)
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	if read(t, filepath.Join(b, "demo", "config", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Error("copied from a to b")
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if !media.Linked(filepath.Join(f.install, "projects", "demo"), b, "demo") {
		t.Fatal("the links lead to b now")
	}
	if media.Linked(filepath.Join(f.install, "projects", "demo"), a, "demo") {
		t.Fatal("and no longer to a")
	}
	if read(t, filepath.Join(a, "demo", "config", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Error("a is untouched")
	}
	v, _ := f.m.View(context.Background())
	if o := v.Folders[1].Old; o == nil || o.Dir != a || !o.CanDelete {
		t.Fatalf("the old one is a: %+v", o)
	}
}

func TestManager_WhereLinksCannotBeMadeTheProjectsFolderMovesWhole(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	f.host.Env = func() Env {
		e, _ := testEnvAt(t, f.root, f.install)
		e.CanLink = func(string) bool { return false }
		return e
	}
	f.m = NewManager(f.host)
	dest := filepath.Join(f.root, "Mis proyectos")
	if _, err := f.change(Media, dest, Copy); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	if read(t, filepath.Join(dest, "demo", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] || read(t, filepath.Join(dest, "demo", "out", "final.mp4")) != projectFiles["demo/out/final.mp4"] {
		t.Error("the projects are moved whole, with the names they have")
	}
	if _, err := os.Stat(filepath.Join(dest, "demo", "config")); err == nil {
		t.Error("no config/ layout: it is the projects folder itself")
	}
	f.restart()
	if f.host.Resolved.ProjectsDir != dest || f.host.ProjectsDir != dest {
		t.Fatalf("the server takes it as its projects directory: %+v", f.host.Resolved)
	}
	if f.state() != StateDone {
		t.Fatalf("%s", f.state())
	}
	if ids := ProjectIDs(LayoutWhole, f.host.ProjectsDir); len(ids) != 2 {
		t.Errorf("the projects are in it: %v", ids)
	}
	// the old projects folder of the install is not touched
	if read(t, filepath.Join(f.install, "projects", "demo", "scenes.yaml")) != projectFiles["demo/scenes.yaml"] {
		t.Error("the old projects stay")
	}
}

func TestManager_UseWhatIsThereAsksForTheProjectsThatAreNotThere(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	dest := filepath.Join(f.root, "media")
	writeTree(t, dest, map[string]string{"demo/config/scenes.yaml": "scenes: [from the media folder]\n", "demo/out/x.mp4": "x"})
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Media, Dir: dest, Mode: UseThere})
	r := refusal(t, err)
	if r.Status != 422 || len(r.Warnings) == 0 || !has(r.Warnings, CodeMissingProj) {
		t.Fatalf("the projects that the database knows and the folder does not have are listed: %+v", r)
	}
	var w Problem
	for _, x := range r.Warnings {
		if x.Code == CodeMissingProj {
			w = x
		}
	}
	if w.Detail.Count != 1 || w.Detail.Examples[0] != "two" {
		t.Fatalf("which one: %+v", w)
	}
	if _, err := f.change(Media, dest, UseThere, CodeMissingProj, CodeForeign); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		t.Fatalf("%s", f.state())
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if !media.Linked(filepath.Join(f.install, "projects", "demo"), dest, "demo") {
		t.Error("the project that is there is linked")
	}
	if read(t, filepath.Join(f.install, "projects", "demo", "scenes.yaml")) != "scenes: [from the media folder]\n" {
		t.Error("it reads what the folder has")
	}
	if fi, _ := os.Lstat(filepath.Join(f.install, "projects", "two", "scenes.yaml")); fi == nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Error("the project that is not there stays where it was")
	}
	v, _ := f.m.View(context.Background())
	if o := v.Folders[1].Old; o == nil || o.CanDelete || !contains(o.Blockers, "not_copied") {
		t.Fatalf("a change by use copied nothing: the old folder cannot be deleted by this path: %+v", o)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func TestManager_AFolderAnotherInstallUsesIsNotDeletedWithoutSayingSo(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	nas := filepath.Join(f.root, "nas")
	// a models folder on a NAS that another install uses
	a, b := filepath.Join(nas, "a"), filepath.Join(nas, "b")
	f.change(Models, a, Copy)
	if err := RegisterUse(a, Install{ID: "otra", Host: "portatil", InstallDir: "/home/x/veritmo", Role: Models}, f.host.Now()); err != nil {
		t.Fatal(err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	f.change(Models, b, Copy, CodeOldStays)
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	old := v.Folders[0].Old
	if old == nil || old.Dir != a || len(old.SharedBy) != 1 || old.SharedBy[0].Host != "portatil" || !contains(old.Blockers, "shared") {
		t.Fatalf("the other install is named: %+v", old)
	}
	_, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: a})
	r := refusal(t, err)
	if r.Reason != "shared" || !strings.Contains(r.Message, "portatil") {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(a, "sd", "a.safetensors")); err != nil {
		t.Fatal("nothing was deleted")
	}
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: a, Accept: []string{"shared"}}); err != nil {
		t.Fatalf("accepted: %v", err)
	}
	// and a mark that cannot be read counts as "cannot be known"
}

func TestManager_TwoInstallsOnOneProjectsFolderNeedToAcceptIt(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	dest := filepath.Join(f.root, "media")
	_ = os.MkdirAll(dest, 0o755)
	if err := RegisterUse(dest, Install{ID: "otra", Host: "otro", InstallDir: "/srv/v", Role: Media}, f.host.Now()); err != nil {
		t.Fatal(err)
	}
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Media, Dir: dest, Mode: Copy})
	r := refusal(t, err)
	if r.Status != 422 || !has(r.Warnings, CodeInUseBy) || !strings.Contains(r.Warnings[0].Message, "both would write") {
		t.Fatalf("%+v", r)
	}
	if _, err := f.change(Media, dest, Copy, CodeInUseBy); err != nil {
		t.Fatal(err)
	}
}

func TestManager_ConflictsInTheDestinationStopTheCopyUntilAccepted(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	dest := filepath.Join(f.root, "dest")
	writeTree(t, dest, map[string]string{"sd/a.safetensors": "another content entirely", "mine.txt": "keep"})
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: dest, Mode: Copy, Accept: []string{CodeForeign}})
	r := refusal(t, err)
	if r.Status != 422 || !has(r.Warnings, CodeConflicts) || r.Warnings[0].Detail.Examples[0] != "sd/a.safetensors" {
		t.Fatalf("the conflict is a warning that is named: %+v", r)
	}
	if _, err := f.change(Models, dest, Copy, CodeForeign, CodeConflicts); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	if read(t, filepath.Join(dest, "sd", "a.safetensors")) != modelFiles["sd/a.safetensors"] ||
		read(t, filepath.Join(dest, "sd", "a.safetensors"+ReplacedSuffix)) != "another content entirely" ||
		read(t, filepath.Join(dest, "mine.txt")) != "keep" {
		t.Error("the file that was there is kept beside the new one, and the others are not touched")
	}
}

func TestManager_TheCopyEndsInAConflictTheCheckCouldNotSeeAndNothingChanges(t *testing.T) {
	f := newFixture(t)
	f.models(map[string]string{"a.safetensors": strings.Repeat("a", 4000)})
	dest := filepath.Join(f.root, "dest")
	// same size, other content: the quick check sees nothing; the copy compares the content
	writeTree(t, dest, map[string]string{"a.safetensors": strings.Repeat("z", 4000)})
	if err := os.Chtimes(filepath.Join(dest, "a.safetensors"), f.host.Now().Add(-1e9*3600), f.host.Now().Add(-1e9*3600)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(Models, dest, Copy, CodeForeign); err != nil {
		t.Fatal(err)
	}
	j, _ := f.m.Job(context.Background())
	if j.State != StateFailed || j.Error.Code != CodeConflicts || len(j.Conflicts) != 1 {
		t.Fatalf("%+v", j)
	}
	if read(t, filepath.Join(dest, "a.safetensors")) != strings.Repeat("z", 4000) {
		t.Fatal("not overwritten")
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Fatal("nothing changed")
	}
}

// C5: going back also warns of the projects that were changed after the change, not only of the ones that were made: the old folder has the old version of them.
func TestManager_GoingBackWarnsOfProjectsChangedSinceTheChange(t *testing.T) {
	f := newFixture(t)
	f.projects(projectFiles)
	a, b := filepath.Join(f.root, "media-a"), filepath.Join(f.root, "media-b")
	for _, dir := range []string{a, b} {
		if _, err := f.change(Media, dir, Copy, CodeOldStays); err != nil {
			t.Fatal(err)
		}
		if f.state() != StateRestartPending {
			j, _ := f.m.Job(context.Background())
			t.Fatalf("%+v", j)
		}
		f.restart()
		f.m.ReconcileAtStart(nil)
	}
	// the person works on a project that is in both folders: the file is changed after the change
	scenes := filepath.Join(b, "demo", "config", "scenes.yaml")
	if err := os.WriteFile(scenes, []byte("scenes:\n  - id: 99\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(scenes, later, later); err != nil {
		t.Fatal(err)
	}
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Media, Dir: a, Mode: UseThere})
	r := refusal(t, err)
	if r.Status != 422 || !has(r.Warnings, CodeCreatedSince) {
		t.Fatalf("going back says the project was changed: %+v", r)
	}
	w := r.Warnings[0]
	if w.Detail == nil || len(w.Detail.Examples) != 1 || !strings.HasPrefix(w.Detail.Examples[0], "demo") || !strings.Contains(w.Message, "changed") {
		t.Fatalf("it names the project: %+v", w)
	}
	// nothing changed since: no warning
	if err := os.Chtimes(scenes, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.m.Check(context.Background(), CheckRequest{Role: Media, Dir: a, Mode: UseThere}); has(v.Warnings, CodeCreatedSince) {
		t.Fatalf("untouched projects do not warn: %+v", v.Warnings)
	}
}
