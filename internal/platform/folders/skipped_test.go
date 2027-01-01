package folders

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A2: what the copy does not copy is said. A link to a folder of outside the old one is made again at the destination; one that leads into the old folder
// is copied as a folder; a link that leads nowhere is a warning that has to be accepted; a file that cannot be read is a failure, not a warning.
func TestSkipped_ALinkToAFolderOutsideTheOldOneIsMadeAgainAtTheDestination(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	shared := filepath.Join(f.root, "shared-loras")
	writeTree(t, shared, map[string]string{"one.safetensors": "lora"})
	if err := os.Symlink(shared, filepath.Join(f.install, "models", "loras")); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(f.root, "nas", "models")
	if _, err := f.change(Models, dest, Copy); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	got, err := os.Readlink(filepath.Join(dest, "loras"))
	if err != nil || got != realPath(shared) {
		t.Fatalf("the link is made again at the destination, to the same folder: %q %v", got, err)
	}
	if read(t, filepath.Join(dest, "loras", "one.safetensors")) != "lora" {
		t.Fatal("it leads where it led")
	}
}

func TestSkipped_ALinkToAFolderInsideTheOldOneIsCopiedAsAFolder(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	if err := os.Symlink(filepath.Join(f.install, "models", "llm"), filepath.Join(f.install, "models", "alias")); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(f.root, "nas", "models")
	if _, err := f.change(Models, dest, Copy); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	p := filepath.Join(dest, "alias", "b.gguf")
	if isLink(t, filepath.Join(dest, "alias")) || read(t, p) != modelFiles["llm/b.gguf"] {
		t.Fatal("what the link showed is in the new folder as files, not as a link to the old one")
	}
}

func TestSkipped_ALinkThatLeadsNowhereIsAWarningToAccept(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	if err := os.Symlink(filepath.Join(f.root, "not-there"), filepath.Join(f.install, "models", "gone")); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(f.root, "nas", "models")
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: dest, Mode: Copy})
	r := refusal(t, err)
	if r.Status != 422 || !has(r.Warnings, CodeNotCopied) || r.Warnings[0].Detail == nil || r.Warnings[0].Detail.Examples[0] != "gone" {
		t.Fatalf("what would not be copied is a warning that names it: %+v", r)
	}
	if v, _ := f.m.Check(context.Background(), CheckRequest{Role: Models, Dir: dest, Mode: Copy}); !v.OK || !has(v.Warnings, CodeNotCopied) {
		t.Fatalf("the check says it too: %+v", v)
	}
	if _, err := f.change(Models, dest, Copy, CodeNotCopied); err != nil {
		t.Fatal(err)
	}
	j, _ := f.m.Job(context.Background())
	if j.State != StateRestartPending || len(j.NotCopied) != 1 || j.NotCopied[0] != "gone" {
		t.Fatalf("what was left is in the job: %+v", j)
	}
}

func TestSkipped_AFileThatCannotBeReadIsAFailureOfTheCopy(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads everything")
	}
	f := newFixture(t)
	f.models(modelFiles)
	secret := filepath.Join(f.install, "models", "llm", "b.gguf")
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o644) })
	dest := filepath.Join(f.root, "nas", "models")
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: dest, Mode: Copy, Accept: []string{CodeNotCopied, CodeForeign}})
	r := refusal(t, err)
	if r.Status != 422 || !has(r.Problems, CodeUnreadable) || !strings.Contains(r.Problems[0].Detail.Examples[0], "b.gguf") {
		t.Fatalf("it is a problem, whatever is accepted: %+v", r)
	}
	if c, _ := ReadChoice(f.db); c.Models != nil {
		t.Fatal("nothing changed")
	}
}

// A link to a folder that is inside the new one is already in its place: it is not a conflict, nothing is renamed and no link is made to itself.
func TestSkipped_ALinkToAFolderInsideTheNewOneIsAlreadyThere(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	nas := filepath.Join(f.root, "nas", "veritmo-models")
	writeTree(t, nas, map[string]string{"video/wan.safetensors": "wan-wan-wan", "video/sub/x.bin": "x"})
	// models/video is a link to the folder that is going to be the new one's own video/
	if err := os.Symlink(filepath.Join(nas, "video"), filepath.Join(f.install, "models", "video")); err != nil {
		t.Fatal(err)
	}
	// and a loose file of the old folder is a link to a file the new one has
	if err := os.Symlink(filepath.Join(nas, "video", "wan.safetensors"), filepath.Join(f.install, "models", "llm", "wan-link.safetensors")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(Models, nas, Copy, CodeForeign, CodeConflicts); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	if fi, err := os.Lstat(filepath.Join(nas, "video")); err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		t.Fatalf("video stays the real folder it was, not a link to itself: %v", err)
	}
	if read(t, filepath.Join(nas, "video", "wan.safetensors")) != "wan-wan-wan" || read(t, filepath.Join(nas, "video", "sub", "x.bin")) != "x" {
		t.Fatal("what was there is untouched")
	}
	matches, _ := filepath.Glob(filepath.Join(nas, "*replaced-by-veritmo*"))
	if len(matches) != 0 {
		t.Fatalf("nothing was put aside: %v", matches)
	}
	j, _ := f.m.Job(context.Background())
	if !j.Verified {
		t.Fatalf("the check accepts it: %+v", j)
	}
	// the rest of the models were copied
	if read(t, filepath.Join(nas, "llm", "b.gguf")) != modelFiles["llm/b.gguf"] {
		t.Fatal("the others are copied")
	}
	// the loose file that was a link to a file inside is not copied onto itself
	if read(t, filepath.Join(nas, "video", "wan.safetensors")) != "wan-wan-wan" {
		t.Fatal("not copied onto itself")
	}
}

// the other way: a real folder with the name of a link that leads elsewhere is a real conflict, and it is told
func TestSkipped_ALinkToAFolderOutsideWithARealFolderOfThatNameInTheNewOneIsAConflict(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	shared := filepath.Join(f.root, "shared-video")
	writeTree(t, shared, map[string]string{"one.bin": "1"})
	if err := os.Symlink(shared, filepath.Join(f.install, "models", "video")); err != nil {
		t.Fatal(err)
	}
	nas := filepath.Join(f.root, "nas", "models")
	writeTree(t, nas, map[string]string{"video/other.bin": "other"})
	_, err := f.m.Change(context.Background(), ChangeRequest{Role: Models, Dir: nas, Mode: Copy, Accept: []string{CodeForeign}})
	r := refusal(t, err)
	if r.Status != 422 || !has(r.Warnings, CodeConflicts) {
		t.Fatalf("a real folder where a link goes is a conflict to accept: %+v", r)
	}
}

// a loose file of the old folder that is a link to the file the new one has at the same place is not copied onto itself, and deleting the old one loses nothing
func TestSkipped_ALooseFileThatIsALinkToTheSameFileOfTheNewOneIsCopiedAlready(t *testing.T) {
	f := newFixture(t)
	f.models(map[string]string{"sd/a.safetensors": strings.Repeat("a", 4000)})
	nas := filepath.Join(f.root, "nas", "models")
	writeTree(t, nas, map[string]string{"llm/big.gguf": strings.Repeat("g", 5000)})
	if err := os.MkdirAll(filepath.Join(f.install, "models", "llm"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(nas, "llm", "big.gguf"), filepath.Join(f.install, "models", "llm", "big.gguf")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.change(Models, nas, Copy, CodeForeign); err != nil {
		t.Fatal(err)
	}
	if f.state() != StateRestartPending {
		j, _ := f.m.Job(context.Background())
		t.Fatalf("%+v", j)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	v, _ := f.m.View(context.Background())
	if _, err := f.m.DeleteOld(context.Background(), DeleteOldRequest{Role: Models, Confirm: v.Folders[0].Old.Dir}); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(nas, "llm", "big.gguf")) != strings.Repeat("g", 5000) || read(t, filepath.Join(nas, "sd", "a.safetensors")) != strings.Repeat("a", 4000) {
		t.Fatal("what is in the new folder is whole")
	}
}
