package setup

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"context"
)

func TestLinkSharedModelsMakesTheLinkAndIsSafeToRepeat(t *testing.T) {
	shared := t.TempDir()
	install := filepath.Join(t.TempDir(), "veritmo") // not there yet: the install makes it
	if err := LinkSharedModels(install, shared); err != nil {
		t.Fatal(err)
	}
	if got, err := filepath.EvalSymlinks(filepath.Join(install, "models")); err != nil || got != mustEval(t, shared) {
		t.Fatalf("models/ leads to %q (%v), not to %s", got, err, shared)
	}
	if err := LinkSharedModels(install, shared); err != nil {
		t.Errorf("repeating it: %v", err)
	}
	// what is installed through the link lands in the shared folder
	if err := os.WriteFile(filepath.Join(install, "models", "m.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(shared, "m.gguf")); err != nil {
		t.Errorf("the model did not land in the shared folder: %v", err)
	}
}

func mustEval(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestLinkSharedModelsReplacesAnEmptyFolderAndRefusesOneWithFiles(t *testing.T) {
	shared := t.TempDir()
	install := t.TempDir()
	if err := os.Mkdir(filepath.Join(install, "models"), 0o755); err != nil { // the empty one that the install folder starts with
		t.Fatal(err)
	}
	if err := LinkSharedModels(install, shared); err != nil {
		t.Fatalf("an empty models/: %v", err)
	}
	if fi, _ := os.Lstat(filepath.Join(install, "models")); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the empty folder was not replaced by the link")
	}

	full := t.TempDir()
	os.MkdirAll(filepath.Join(full, "models"), 0o755)
	os.WriteFile(filepath.Join(full, "models", "own.bin"), []byte("mine"), 0o644)
	if err := LinkSharedModels(full, shared); !errors.Is(err, ErrModelsNotEmpty) {
		t.Errorf("a models/ with files: %v", err)
	}
	if _, err := os.Stat(filepath.Join(full, "models", "own.bin")); err != nil {
		t.Error("a file of the person was touched")
	}

	elsewhere := t.TempDir()
	other := t.TempDir()
	os.Symlink(other, filepath.Join(elsewhere, "models"))
	if err := LinkSharedModels(elsewhere, shared); err == nil || !strings.Contains(err.Error(), "somewhere else") {
		t.Errorf("a link that goes elsewhere: %v", err)
	}
}

func TestTheSharedFolderMustBeThereAndWritable(t *testing.T) {
	if err := CheckSharedFolder(filepath.Join(t.TempDir(), "nope")); err == nil || !strings.Contains(err.Error(), "not there") {
		t.Errorf("a folder that is not there: %v", err)
	}
	file := filepath.Join(t.TempDir(), "f")
	os.WriteFile(file, nil, 0o644)
	if err := CheckSharedFolder(file); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Errorf("a file: %v", err)
	}
	if os.Geteuid() != 0 && runtime.GOOS != "windows" { // root writes anywhere, and Windows does not honour the permission bits
		ro := t.TempDir()
		os.Chmod(ro, 0o555)
		defer os.Chmod(ro, 0o755)
		if err := CheckSharedFolder(ro); err == nil || !strings.Contains(err.Error(), "another user") {
			t.Errorf("a folder that cannot be written: %v", err)
		}
	}
}

// the light container: a small disk for the install, and a shared folder with room for the models
func TestTheModelsAreMeasuredAgainstTheSharedFolderNotTheSmallDisk(t *testing.T) {
	shared := t.TempDir()
	small := &fakeEnv{mach: nvidia8GB, free: 3 * gb, freeAt: map[string]uint64{shared: 800 * gb}}
	// the same install without the shared folder does not fit in 3 GB
	if out, code := unattended(t, &fakeEnv{mach: nvidia8GB, free: 3 * gb}, UnattendedOptions{}); code != ExitFailed || !strings.Contains(out, "does not fit") {
		t.Fatalf("without the shared folder: %d\n%s", code, out)
	}
	out, code := unattended(t, small, UnattendedOptions{ShareModels: shared})
	if code != 0 {
		t.Fatalf("with the shared folder: status %d\n%s", code, out)
	}
	if !strings.Contains(out, "Models: about") || !strings.Contains(out, shared) {
		t.Errorf("it does not say where the models go:\n%s", out)
	}
	if fi, err := os.Lstat(filepath.Join(small.dir, "models")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("models/ of the install is not the link to the shared folder: %v", err)
	}
}

func TestTheSharedFolderNeedsRoomToo(t *testing.T) {
	shared := t.TempDir()
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb, freeAt: map[string]uint64{shared: 1 * gb}}
	out, code := unattended(t, f, UnattendedOptions{ShareModels: shared})
	if code != ExitFailed || !strings.Contains(out, "shared folder of the models") {
		t.Fatalf("status %d\n%s", code, out)
	}
	if f.ran.Load() != 0 {
		t.Error("it ran")
	}
	if _, err := os.Lstat(filepath.Join(f.dir, "models")); err == nil {
		t.Error("the link was made before the refusal")
	}
}

func TestAnUnknownSharedFolderIsAUsageErrorBeforeAnything(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	out, code := unattended(t, f, UnattendedOptions{ShareModels: filepath.Join(t.TempDir(), "not-mounted")})
	if code != ExitUsage || !strings.Contains(out, "--share-models") || f.ran.Load() != 0 {
		t.Errorf("status %d, ran %d\n%s", code, f.ran.Load(), out)
	}
}

func TestTheRecordSaysTheModelsAreSharedAndAnUninstallLeavesThemWhereTheyAre(t *testing.T) {
	shared := t.TempDir()
	env := &fakeEnv{mach: nvidia8GB, free: 500 * gb, freeAt: map[string]uint64{shared: 500 * gb}}
	env.dir = filepath.Join(t.TempDir(), "veritmo")
	d := env.deps(t)
	d.Run = func(ctx context.Context, p Plan, o Options) error {
		// what Run does of the install: the files through models/ (the link), and the record of them
		os.MkdirAll(filepath.Join(p.Dir, "bin"), 0o755)
		os.WriteFile(filepath.Join(p.Dir, "bin", "sd"), []byte("engine"), 0o755)
		if err := os.WriteFile(filepath.Join(p.Dir, "models", "sd15.safetensors"), []byte("model"), 0o644); err != nil {
			return err
		}
		rec := Record{Version: 1, Items: map[string]RecordedItem{
			"archive/sd/cpu": {Files: []RecordedFile{{Path: "bin/sd", Size: 6}}},
			"model/sd-1-5/":  {Files: []RecordedFile{{Path: "models/sd15.safetensors", Size: 5}}},
		}}
		return rec.save(p.Dir)
	}
	s, err := New(d)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := s.RunUnattended(context.Background(), UnattendedOptions{Dir: env.dir, ShareModels: shared, Features: "pictures.sd15"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	rec, ok := LoadRecord(env.dir)
	if !ok || rec.SharedModels != shared {
		t.Fatalf("the record: %+v %v", rec, ok)
	}
	plan, err := PlanRemoval(env.dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !contains(plan.Files, "bin/sd") || contains(plan.Files, "models/sd15.safetensors") {
		t.Errorf("what goes: %v", plan.Files)
	}
	var kept string
	for _, k := range plan.Kept {
		if k.Path == "models/sd15.safetensors" {
			kept = k.Why
		}
	}
	if !strings.Contains(kept, "shared folder of the models") {
		t.Errorf("the model is not kept for being shared: %q", kept)
	}
	if err := Remove(context.Background(), env.dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(shared, "sd15.safetensors")); err != nil {
		t.Error("an uninstall deleted a model of the shared folder: other installs use it")
	}
	if _, err := os.Stat(filepath.Join(env.dir, "bin", "sd")); err == nil {
		t.Error("the engine of this install stays")
	}
}

// The container of the Proxmox script: 16 GB of disk with 10 free, the models on a NAS. The page measures against the install folder only what goes in it
// (the programs), so what it asks the server for the folder (install_bytes) is not the total with the models.
func TestWithTheModelsOutsideTheInstallFolderOnlyTheProgramsAreMeasuredThere(t *testing.T) {
	shared := mustEval(t, t.TempDir()) // the plan reads the link resolved
	f := &fakeEnv{mach: nvidia8GB, free: 1 * gb, freeAt: map[string]uint64{shared: 800 * gb}}
	s, h := newTestServer(t, f)
	if err := LinkSharedModels(f.dir, shared); err != nil {
		t.Fatal(err)
	}
	choices := Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}}
	var p Plan
	decode(t, call(h, s, "POST", "/setup/api/plan", choices), &p)
	if p.SharedModels == "" || !p.Confirmable() {
		t.Fatalf("shared %q, blockers %+v", p.SharedModels, p.Blockers)
	}
	if p.NeededBytes <= p.ProgramBytes || p.InstallBytes != p.ProgramBytes {
		t.Errorf("the install folder gets %d of %d bytes, and the programs are %d", p.InstallBytes, p.NeededBytes, p.ProgramBytes)
	}
	if uint64(p.NeededBytes) <= p.FreeBytes {
		t.Fatalf("the test means nothing: the whole install (%d) fits in the disk of the container (%d)", p.NeededBytes, p.FreeBytes)
	}
	// and without the link the whole install is what is measured there
	lone := &fakeEnv{mach: nvidia8GB, free: 500 * gb}
	s2, h2 := newTestServer(t, lone)
	var q Plan
	decode(t, call(h2, s2, "POST", "/setup/api/plan", Choices{Mode: ModeNative, Dir: lone.dir, Features: []string{"pictures.sd15"}}), &q)
	if q.SharedModels != "" || q.InstallBytes != q.NeededBytes {
		t.Errorf("no shared folder: install %d, needed %d", q.InstallBytes, q.NeededBytes)
	}
}
