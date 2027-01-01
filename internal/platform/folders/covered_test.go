package folders

import (
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/media"
)

// Reconcile never puts aside a folder that has files unless its copy is in the destination: it would take them out of the program.
func TestReconcile_ItNeverPutsAsideAFolderWhoseCopyIsNotInTheDestination(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	install, dest := filepath.Join(root, "install"), filepath.Join(root, "media")
	writeTree(t, install, map[string]string{
		"references/kit/one.json": `{"k":1}`,
		"music-kits/k1/kick.wav":  "wav",
		"models/sd/a.safetensors": "aaaa",
	})
	// the destination has one of the two, and for the other the folder exists but empty
	writeTree(t, dest, map[string]string{"_library/music-kits/k1/kick.wav": "wav"})
	if err := os.MkdirAll(filepath.Join(dest, "_library", "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	links := []media.Link{
		{Local: filepath.Join(install, "references"), Target: filepath.Join(dest, "_library", "references")},
		{Local: filepath.Join(install, "music-kits"), Target: filepath.Join(dest, "_library", "music-kits")},
		{Local: filepath.Join(install, "motions"), Target: filepath.Join(dest, "_library", "motions")}, // not there at all
	}
	writeTree(t, install, map[string]string{"motions/m1.json": "{}"})
	notes, err := Reconcile(ReconcileInput{Goos: goos(), InstallDir: install, ProjectsDir: filepath.Join(install, "projects"), Media: dest, LibraryLinks: links,
		Aside: filepath.Join(install, "projects.before-x"), AllowAside: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"references", "motions"} {
		fi, err := os.Lstat(filepath.Join(install, name))
		if err != nil || fi.Mode()&os.ModeSymlink != 0 {
			t.Errorf("%s has files that are not in the destination: it stays as it is (%v)", name, err)
		}
	}
	if read(t, filepath.Join(install, "references", "kit", "one.json")) != `{"k":1}` || read(t, filepath.Join(install, "motions", "m1.json")) != "{}" {
		t.Error("the files are where they were")
	}
	if len(notes) < 2 {
		t.Errorf("it says what it did not do: %v", notes)
	}
	// the one whose copy is whole is linked, and what it had is kept aside
	if fi, err := os.Lstat(filepath.Join(install, "music-kits")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("music-kits is a link now: %v", err)
	}
	if _, err := os.Stat(filepath.Join(install, "projects.before-x", "library", "music-kits", "k1", "kick.wav")); err != nil {
		t.Errorf("what was in it is kept aside: %v", err)
	}
}

// what was not linked comes in parts (the folder, where it would lead, the first file that is missing) so that a screen words it in its own language.
func TestReconcile_TheNotesComeInParts(t *testing.T) {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	install, dest := filepath.Join(root, "install"), filepath.Join(root, "media")
	writeTree(t, install, map[string]string{"references/kit/one.json": `{"k":1}`, "motions/m1.json": "{}"})
	writeTree(t, dest, map[string]string{"_library/motions/other.json": "{}"})
	links := []media.Link{
		{Local: filepath.Join(install, "references"), Target: filepath.Join(dest, "_library", "references")},
		{Local: filepath.Join(install, "motions"), Target: filepath.Join(dest, "_library", "motions")},
	}
	notes, err := ReconcileNotes(ReconcileInput{Goos: goos(), InstallDir: install, ProjectsDir: filepath.Join(install, "projects"), Media: dest, LibraryLinks: links,
		Aside: filepath.Join(install, "projects.before-x"), AllowAside: true})
	if err != nil || len(notes) != 2 {
		t.Fatalf("%v %v", notes, err)
	}
	for _, n := range notes {
		if n.Reason != NoteNotWhole || n.Target == "" || n.First == "" || n.Message() == "" {
			t.Errorf("%+v", n)
		}
	}
	if notes[0].Local != filepath.Join(install, "references") || notes[0].First != "kit/one.json" || notes[1].First != "m1.json" {
		t.Errorf("which folder and the first file that is missing: %+v", notes)
	}
	// the same without permission to put aside: the folder is real and stays
	n2, _ := ReconcileNotes(ReconcileInput{Goos: goos(), InstallDir: install, ProjectsDir: filepath.Join(install, "projects"), Media: dest, LibraryLinks: links})
	if len(n2) == 0 || n2[0].Reason != NoteRealFolder {
		t.Errorf("%+v", n2)
	}
}
