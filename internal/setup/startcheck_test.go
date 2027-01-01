package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/components"
	"veritmo/internal/platform/syslibs"
)

// A program that unpacked and does not start is said when the install ends, with the library it lacks and the package that brings it; the install is not "ready".
func TestInstall_AProgramThatDoesNotStartIsSaidAtTheEnd(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	bin := filepath.Join(f.dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"sd", "whisper-cli"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	was := probeProgram
	t.Cleanup(func() { probeProgram = was })
	probeProgram = func(_ context.Context, path string) *syslibs.Report {
		if filepath.Base(path) == "sd" {
			return &syslibs.Report{Problem: "error while loading shared libraries: libSM.so.6: cannot open shared object file", Libs: []string{"libSM.so.6"}, Packages: []string{"libsm6"}, Command: "sudo apt install libsm6"}
		}
		return nil
	}
	if w := call(h, s, "POST", "/setup/api/install", Choices{Dir: f.dir, Features: []string{"pictures.sd15", "lyrics.whisper"}}); w.Code != 202 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	p := waitState(t, h, s, "done")
	probs, _ := p["problems"].([]any)
	if len(probs) != 1 {
		t.Fatalf("one program does not start: %v", p["problems"])
	}
	pr := probs[0].(map[string]any)
	if pr["program"] != "sd" || pr["command"] != "sudo apt install libsm6" || !strings.Contains(pr["problem"].(string), "libSM.so.6") {
		t.Errorf("it names the program, the library and what to type: %v", pr)
	}
}

func TestCheckPrograms_OnlyWhatIsOnTheDiskIsRun(t *testing.T) {
	dir := t.TempDir()
	was := probeProgram
	t.Cleanup(func() { probeProgram = was })
	ran := 0
	probeProgram = func(context.Context, string) *syslibs.Report { ran++; return nil }
	p := Plan{Dir: dir, Items: []Item{{Kind: "archive", ID: "blender"}, {Kind: "model", ID: "sd-1-5"}}}
	if got := CheckPrograms(context.Background(), p); len(got) != 0 || ran != 0 {
		t.Errorf("nothing on the disk, nothing run: %v, ran %d", got, ran)
	}
	p.Mode = ModeDocker
	if err := os.MkdirAll(filepath.Join(dir, "bin", "blender"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "blender", "blender"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if CheckPrograms(context.Background(), p); ran != 0 {
		t.Error("an install for a container runs nothing here")
	}
	p.Mode = ModeNative
	CheckPrograms(context.Background(), p)
	if ran != 1 {
		t.Errorf("Blender is run once: %d", ran)
	}
}

// Every component of the manifest that puts a program on the disk has the real names of its executables: a new component with a program and no name here fails, and
// so does a name of the Environment report (ace-lm, audiocpp_cli, kmd-generate) that the check would not run.
func TestProgramsOf_EveryComponentWithAProgramHasItsRealNames(t *testing.T) {
	man, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, e := range man.Components {
		ids[e.ID] = true
	}
	if len(ids) < 15 {
		t.Fatalf("the manifest was not read: %d components", len(ids))
	}
	dir := t.TempDir()
	for id := range ids {
		if noProgram(id) {
			if len(programsOf(dir, id)) != 0 {
				t.Errorf("%s has no program to run, and the list names one", id)
			}
			continue
		}
		if len(programsOf(dir, id)) == 0 {
			t.Errorf("the component %q puts a program on the disk and the start check does not know its name: add it to programsOf (or to noProgram if it has none)", id)
		}
	}
	base := func(id string) map[string]bool {
		names := map[string]bool{}
		for _, candidates := range programsOf(dir, id) {
			for _, f := range candidates {
				n := strings.TrimSuffix(filepath.Base(f), ".exe")
				names[n] = true
			}
		}
		return names
	}
	for name, id := range environmentComponents {
		if noProgram(id) {
			continue
		}
		if !base(id)[name] && !(name == "chrome" || name == "blender") {
			t.Errorf("the Environment report calls %q a program of %q, and the start check would not run it: %v", name, id, base(id))
		}
	}
}
