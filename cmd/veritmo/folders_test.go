package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/settings"
)

// inFreshInstall moves the test into an install folder of its own, with nothing of the person's config in reach.
func inFreshInstall(t *testing.T) (install, outside string) {
	t.Helper()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "home", ".config"))
	t.Setenv("MODELS_DIR", "")
	t.Setenv("MEDIA_DIR", "")
	t.Setenv("VERITMO_FOLDERS_LOCK", "")
	install = filepath.Join(root, "install")
	for rel, body := range map[string]string{"models/sd/a.safetensors": strings.Repeat("a", 4000), "models/llm/b.gguf": strings.Repeat("b", 2000)} {
		p := filepath.Join(install, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(install, "projects"), 0o755)
	old, _ := os.Getwd()
	if err := os.Chdir(install); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return install, filepath.Join(root, "outside")
}

func runF(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	args = append(args, "--server", "http://127.0.0.1:1")
	code := runFolders(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestFolders_ChangeCheckedAndUndoneWithTheServerStopped(t *testing.T) {
	install, dest := inFreshInstall(t)

	if code, _, errs := runF(t, "check", "models", "relativa"); code != 2 || !strings.Contains(errs, "not_absolute") {
		t.Fatalf("a relative folder is refused: %d %s", code, errs)
	}
	if code, out, _ := runF(t, "check", "models", dest); code != 0 || !strings.Contains(out, "can be used") {
		t.Fatalf("check: %d %s", code, out)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Fatal("checking changes nothing")
	}
	// no way is chosen: asked again
	if code, _, _ := runF(t, "set", "models", dest); code != 2 {
		t.Fatalf("--use or --copy is needed: %d", code)
	}
	code, out, errs := runF(t, "set", "models", dest, "--copy")
	if code != 0 || !strings.Contains(out, "restart-pending") || !strings.Contains(out, "revert") {
		t.Fatalf("set: %d\n%s\n%s", code, out, errs)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "llm", "b.gguf")); err != nil || len(b) != 2000 {
		t.Fatalf("the models were copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(install, "models", "llm", "b.gguf")); err != nil {
		t.Fatal("what was in the install is untouched until the server starts")
	}
	if code, out, _ := runF(t, "job"); code != 0 || !strings.Contains(out, "restart-pending") {
		t.Fatalf("job: %d %s", code, out)
	}
	if code, _, errs := runF(t, "set", "models", filepath.Join(filepath.Dir(dest), "otro"), "--copy"); code != 2 || !strings.Contains(errs, "waiting for the server to restart") {
		t.Fatalf("a second change waits: %d %s", code, errs)
	}
	if code, out, _ := runF(t, "revert"); code != 0 || !strings.Contains(out, "undone") || !strings.Contains(out, filepath.Join(install, "models")) {
		t.Fatalf("revert: %d %s", code, out)
	}
	if code, _, errs := runF(t, "revert"); code != 2 || !strings.Contains(errs, "no change is waiting") {
		t.Fatalf("nothing to revert: %d %s", code, errs)
	}
}

func TestFolders_AskedBadlyIsUsage(t *testing.T) {
	inFreshInstall(t)
	if code, _, _ := runF(t, "check", "models"); code != 2 {
		t.Fatal("the folder is needed")
	}
	if code, _, errs := runF(t, "set", "models", "/x", "--use", "--copy"); code != 2 || !strings.Contains(errs, "choose one") {
		t.Fatalf("%d %s", code, errs)
	}
	if code, _, _ := runF(t, "delete-old", "models"); code != 2 {
		t.Fatal("the path is typed to delete")
	}
}

func TestFolders_TheFoldersGivenToServiceInstallAreTheChoice(t *testing.T) {
	install, outside := inFreshInstall(t)
	models, mediaDir := filepath.Join(outside, "models"), filepath.Join(outside, "media")
	if err := recordFolderChoice(install, models, mediaDir, false); err != nil {
		t.Fatal(err)
	}
	// what the environment file says is older than the choice: the choice wins, so a second install with other folders has to write it too
	t.Setenv("MODELS_DIR", filepath.Join(outside, "from-env"))
	res := foldersResolve(install)
	if res.Models.Dir != models || res.Media.Dir != mediaDir || res.Media.Layout != "links" {
		t.Fatalf("the choice is what the server uses: %+v %+v", res.Models, res.Media)
	}
	other := filepath.Join(outside, "otros")
	if err := recordFolderChoice(install, other, "", false); err != nil {
		t.Fatal(err)
	}
	if res := foldersResolve(install); res.Models.Dir != other || res.Media.Dir != mediaDir || res.Choice.Previous["models"] != models {
		t.Fatalf("a second time changes only what it is given and keeps the previous: %+v", res)
	}
}

// C6, from the service order: a choice file that cannot be read is kept aside, not overwritten in silence.
func TestFolders_ServiceInstallKeepsAnUnreadableChoiceAside(t *testing.T) {
	install, outside := inFreshInstall(t)
	db := filepath.Join(install, ".orchestrator", "orchestrator.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folders.ChoicePath(db), []byte("{ broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	models := filepath.Join(outside, "models")
	if err := recordFolderChoice(install, models, "", false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(folders.ChoicePath(db) + ".unreadable")
	if err != nil || string(b) != "{ broken" {
		t.Fatalf("what it said is kept: %q %v", b, err)
	}
	if c, err := folders.ReadChoice(db); err != nil || c.Models == nil || c.Models.Dir != models {
		t.Fatalf("the new choice is written: %+v %v", c, err)
	}
}

// With the server stopped, the console copies what the server would: what belongs to no project (references, movements, kits...) goes with the projects.
func TestFolders_TheConsoleCopiesTheLibraryToo(t *testing.T) {
	install, dest := inFreshInstall(t)
	if err := os.MkdirAll(filepath.Join(install, "projects", "demo", "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(install, "projects", "demo", "out", "a.mp4"), []byte("video"), 0o644)
	_ = os.WriteFile(filepath.Join(install, "projects", "demo", "scenes.yaml"), []byte("scenes: []\n"), 0o644)
	refs := filepath.Join(settings.Dir(), "references")
	if err := os.MkdirAll(filepath.Join(refs, "kit"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(refs, "kit", "one.json"), []byte(`{"k":1}`), 0o644)
	_ = os.MkdirAll(filepath.Join(install, "music-kits", "k1"), 0o755)
	_ = os.WriteFile(filepath.Join(install, "music-kits", "k1", "kick.wav"), []byte("wav"), 0o644)

	code, out, errs := runF(t, "set", "media", dest, "--copy")
	if code != 0 {
		t.Fatalf("set: %d\n%s\n%s", code, out, errs)
	}
	for rel, want := range map[string]string{"demo/out/a.mp4": "video", "demo/config/scenes.yaml": "scenes: []\n", "_library/references/kit/one.json": `{"k":1}`, "_library/music-kits/k1/kick.wav": "wav"} {
		if b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel))); err != nil || string(b) != want {
			t.Errorf("%s was not copied by the console: %q %v", rel, b, err)
		}
	}
}

// the order that is written for deleting the old folder names the folder: it is the one that is typed, and the one that is refused if it is missing
func TestFolders_TheDeleteHintNamesTheFolder(t *testing.T) {
	got := deleteHint(folders.Media, folders.OldFolder{Dir: "/old/projects", CanDelete: true})
	if !strings.Contains(got, "delete-old media --confirm /old/projects") {
		t.Fatalf("%s", got)
	}
	// and what it writes is accepted by the command: the role and the confirmation are there
	if code, _, _ := runF(t, "delete-old", "--confirm", "/x"); code != 2 {
		t.Fatal("without the folder it is a usage error: that is why the hint names it")
	}
}

// fakeRemoval is a backend that deletes in three steps.
type fakeRemoval struct {
	foldersBackend
	polls    int
	end      folders.RemovalState
	refusal  error
	canceled bool
}

func (f *fakeRemoval) StartDeleteOld(ctx context.Context, req folders.DeleteOldRequest) (folders.Removal, error) {
	if f.refusal != nil {
		return folders.Removal{}, f.refusal
	}
	return folders.Removal{Role: req.Role, State: folders.RemovalRunning, FilesTotal: 3}, nil
}
func (f *fakeRemoval) Removal(ctx context.Context) (*folders.Removal, error) {
	f.polls++
	if f.polls < 2 {
		return &folders.Removal{Role: folders.Models, State: folders.RemovalRunning, FilesTotal: 3, FilesDone: f.polls}, nil
	}
	return &folders.Removal{Role: folders.Models, State: f.end, FilesTotal: 3, FilesDone: 3, RemovedFiles: 3, RemovedBytes: 12000, Left: []string{"x.bin (differs from the new folder)"}}, nil
}
func (f *fakeRemoval) CancelRemoval(ctx context.Context) (folders.Removal, error) {
	f.canceled = true
	return folders.Removal{}, nil
}

// the console waits for the job, which goes on in the server, instead of holding one request until it ends
func TestFolders_DeleteOldFollowsTheJobUntilItEnds(t *testing.T) {
	var out, errb bytes.Buffer
	fo := &foldersOut{w: &out, e: &errb}
	if code := deleteOld(context.Background(), &fakeRemoval{end: folders.RemovalDone}, fo, &out, &errb, folders.DeleteOldRequest{Role: folders.Models, Confirm: "/old"}); code != 0 || !strings.Contains(out.String(), "Deleted 3 files") || !strings.Contains(out.String(), "x.bin") {
		t.Fatalf("done: %d\n%s\n%s", code, out.String(), errb.String())
	}
	out.Reset()
	if code := deleteOld(context.Background(), &fakeRemoval{end: folders.RemovalCancelled}, fo, &out, &errb, folders.DeleteOldRequest{Role: folders.Models, Confirm: "/old"}); code != 1 || !strings.Contains(out.String(), "again to go on") {
		t.Fatalf("cut: %d %s", code, out.String())
	}
	if code := deleteOld(context.Background(), &fakeRemoval{refusal: &folders.Refusal{Status: 409, Code: "conflict", Reason: "in_use", Message: "still in use"}}, fo, &out, &errb, folders.DeleteOldRequest{Role: folders.Models, Confirm: "/old"}); code != 2 {
		t.Fatalf("refused: %d", code)
	}
}

func TestFolders_TheViewPrintsWhatTheStartDidNotDo(t *testing.T) {
	var out bytes.Buffer
	o := &foldersOut{w: &out}
	o.view(folders.View{Folders: []folders.Folder{}, Notes: []folders.Problem{{Code: folders.CodeLinkNote, Message: "/x/references is a real folder or file and stays where it is"}}})
	if !strings.Contains(out.String(), "NOTE: /x/references is a real folder or file and stays where it is") {
		t.Errorf("the console shows it, not only the log: %q", out.String())
	}
}
