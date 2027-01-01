package setup

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/folders"
)

func TestFolderChoice_UnattendedWritesTheChoiceOfTheInstall(t *testing.T) {
	shared, media := t.TempDir(), filepath.Join(t.TempDir(), "media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeEnv{mach: nvidia8GB, free: 3 * gb, freeAt: map[string]uint64{shared: 800 * gb, media: 800 * gb}}
	out, code := unattended(t, f, UnattendedOptions{ShareModels: shared, MediaDir: media})
	if code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	ch, err := folders.ReadChoice(filepath.Join(f.dir, ".orchestrator", "orchestrator.db"))
	if err != nil || ch.Models == nil || !sameFile(ch.Models.Dir, shared) || ch.Media == nil || !sameFile(ch.Media.Dir, media) || ch.Media.Layout != folders.LayoutLinks {
		t.Fatalf("the choice of the install: %+v %v", ch, err)
	}
	if _, err := os.Stat(media); err != nil {
		t.Errorf("the media folder is made: %v", err)
	}
}

func TestFolderChoice_AFolderThatCannotBeUsedStopsTheInstallBeforeAnything(t *testing.T) {
	inside := filepath.Join(t.TempDir(), "veritmo")
	f2 := &fakeEnv{mach: nvidia8GB, free: 500 * gb, dir: inside}
	out, code := unattended(t, f2, UnattendedOptions{MediaDir: filepath.Join(inside, "bin", "media")})
	if code != ExitFailed || !strings.Contains(out, "folder") || f2.ran.Load() != 0 {
		t.Fatalf("a media folder inside the programs of the install is refused: %d ran=%d\n%s", code, f2.ran.Load(), out)
	}
}

func TestFolderChoice_ThePlanSaysTheRoomOfEachDiskAndWhetherTheyShareOne(t *testing.T) {
	models, media := t.TempDir(), filepath.Join(t.TempDir(), "media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeEnv{mach: nvidia8GB, free: 3 * gb, freeAt: map[string]uint64{models: 800 * gb, media: 100 * gb}}
	s, h := newTestServer(t, f)
	w := call(h, s, "POST", "/setup/api/plan", map[string]any{"mode": "native", "dir": f.dir, "features": []string{"pictures.sd15"},
		"models_dir": models, "models_dir_use": "home", "media_dir": media})
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var p Plan
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if !sameFile(p.SharedModels, models) || p.ModelsFreeBytes != 800*gb || !sameFile(p.MediaDir, media) || p.MediaFreeBytes != 100*gb {
		t.Fatalf("room per disk: %+v", p)
	}
	if p.FolderChecks == nil || p.FolderChecks.Models == nil || p.FolderChecks.Media == nil {
		t.Fatalf("the verdicts: %+v", p.FolderChecks)
	}
	for _, b := range p.Blockers {
		if strings.HasPrefix(b.Code, "folder") {
			t.Errorf("nothing should stop this: %+v", b)
		}
	}
}

func TestFolderChoice_AFolderOfModelsThatIsReadOrKeptStaysTheOlderBehaviour(t *testing.T) {
	models := t.TempDir()
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb}
	s, h := newTestServer(t, f)
	for use, keep := range map[string]bool{"read": false, "keep": true} {
		w := call(h, s, "POST", "/setup/api/plan", map[string]any{"mode": "native", "dir": f.dir, "features": []string{"pictures.sd15"}, "models_dir": models, "models_dir_use": use})
		var p Plan
		_ = json.Unmarshal(w.Body.Bytes(), &p)
		if p.LocalModels == nil || p.LocalModels.Keep != keep || p.SharedModels != "" {
			t.Errorf("%s: %+v shared=%q", use, p.LocalModels, p.SharedModels)
		}
	}
}

func TestFolderChoice_TheCheckOfAFolderDoesNotChangeAnything(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb}
	s, h := newTestServer(t, f)
	dest := filepath.Join(t.TempDir(), "nuevo")
	w := call(h, s, "POST", "/setup/api/folders/check", map[string]any{"role": "models", "dir": dest, "install_dir": f.dir, "needed_bytes": 10 * gb})
	var v folders.Verdict
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if w.Code != 200 || !v.OK || v.NeededBytes != 10*gb {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("the check made the folder")
	}
	w = call(h, s, "POST", "/setup/api/folders/check", map[string]any{"role": "models", "dir": "models"})
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	if v.OK || len(v.Problems) == 0 || v.Problems[0].Code != folders.CodeNotAbsolute {
		t.Fatalf("a relative path: %+v", v)
	}
	if w := call(h, s, "POST", "/setup/api/folders/check", map[string]any{"role": "otro", "dir": "/x"}); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad role: %d", w.Code)
	}
}

// The warnings and the refusals of the folders are said in the two languages, by their code: the Spanish page does not show English.
func TestFolderChoice_TheCheckIsSaidInBothLanguagesByItsCode(t *testing.T) {
	foreign := t.TempDir()
	if err := os.WriteFile(filepath.Join(foreign, "vacaciones.txt"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	small := filepath.Join(t.TempDir(), "pequena")
	if err := os.MkdirAll(small, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb, freeAt: map[string]uint64{foreign: 800 * gb, small: 1 * gb}}
	s, h := newTestServer(t, f)
	for name, c := range map[string]map[string]any{
		"foreign":  {"media_dir": foreign},
		"no room":  {"models_dir": small, "models_dir_use": "home"},
		"relative": {"media_dir": "relativa/aqui"},
	} {
		body := map[string]any{"mode": "native", "dir": f.dir, "features": []string{"pictures.sd15"}}
		for k, v := range c {
			body[k] = v
		}
		w := call(h, s, "POST", "/setup/api/plan", body)
		var p Plan
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found := false
		for _, b := range p.Blockers {
			if !strings.HasPrefix(b.Code, "folder") {
				continue
			}
			found = true
			if b.Text.ES == "" || b.Text.EN == "" || b.Text.ES == b.Text.EN {
				t.Errorf("%s: %s is said in one language only: %+v", name, b.Code, b.Text)
			}
		}
		if !found && name != "relative" {
			t.Errorf("%s: no folder blocker: %+v", name, p.Blockers)
		}
	}
	// every code the check can give has its text in the two languages
	for _, code := range []string{folders.CodeNotAbsolute, folders.CodeRoot, folders.CodeSystem, folders.CodeNested, folders.CodeProgram, folders.CodeNotWritable, folders.CodeNoRoom,
		folders.CodeNotMounted, folders.CodeNoLinks, folders.CodeNotFound, folders.CodeNotAFolder, folders.CodeSame, folders.CodeInUseBy, folders.CodeForeign, folders.CodeMissingProj,
		folders.CodeCreatedSince, folders.CodeReferences, folders.CodeNotVisible, folders.CodeContainerDisk, folders.CodeNoAnswer, folders.CodeConflicts, folders.CodeNotCopied, folders.CodeUnreadable} {
		tx := folderText(folders.Problem{Code: code, Message: "english message", Detail: &folders.Detail{Count: 3, Examples: []string{"a", "b"}, NeededBytes: 5 << 30, FreeBytes: 1 << 30}})
		if tx.ES == "" || tx.EN == "" || tx.ES == tx.EN || tx.ES == "english message" {
			t.Errorf("%s has no Spanish text: %+v", code, tx)
		}
	}
}

// An install that already has its folders, added to with the two fields left empty (the page shows them as text, not as fields, and sends nothing): the link of
// models/ and the choice of the install stay exactly as they were. An empty field is "not chosen", never "back to the default".
func TestFolderChoice_AddingToAnInstallWithTheFoldersEmptyChangesNothing(t *testing.T) {
	shared, media := t.TempDir(), filepath.Join(t.TempDir(), "media")
	if err := os.MkdirAll(media, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeEnv{mach: nvidia8GB, free: 3 * gb, freeAt: map[string]uint64{shared: 800 * gb, media: 800 * gb}}
	if out, code := unattended(t, f, UnattendedOptions{ShareModels: shared, MediaDir: media}); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	db := filepath.Join(f.dir, ".orchestrator", "orchestrator.db")
	before, err := os.ReadFile(folders.ChoicePath(db))
	if err != nil {
		t.Fatalf("the choice of the first install: %v", err)
	}
	linkBefore, err := os.Readlink(filepath.Join(f.dir, "models"))
	if err != nil {
		t.Fatalf("models/ is a link to the shared folder: %v", err)
	}

	// the same folder, again, with no folder chosen
	if out, code := unattended(t, f, UnattendedOptions{}); code != 0 {
		t.Fatalf("%d\n%s", code, out)
	}
	after, err := os.ReadFile(folders.ChoicePath(db))
	if err != nil || string(after) != string(before) {
		t.Errorf("the choice of the install changed:\n%s\n%s (%v)", before, after, err)
	}
	if linkAfter, err := os.Readlink(filepath.Join(f.dir, "models")); err != nil || linkAfter != linkBefore {
		t.Errorf("models/ pointed to %q and now %q (%v)", linkBefore, linkAfter, err)
	}
	if _, err := os.Stat(media); err != nil {
		t.Errorf("the media folder is still there: %v", err)
	}
}
