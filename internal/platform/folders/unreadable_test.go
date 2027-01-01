package folders

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// C6: with a folders-choice.json that cannot be read the server starts with the folders that the flags and the variables say, which may not be the ones
// the person chose: it says so, and nothing is written until the person chooses (a run would write in a folder that may be the wrong one).
func TestUnreadableChoice_ItIsSaidAndNothingIsWrittenUntilThePersonChooses(t *testing.T) {
	f := newFixture(t)
	f.models(modelFiles)
	if err := os.WriteFile(ChoicePath(f.db), []byte("{ this is not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.restart()
	if f.host.Resolved.Warning == nil {
		t.Fatal("the file cannot be read")
	}
	g := f.m.Gate()
	if !g.Projects || !g.Models || g.Reason == "" {
		t.Fatalf("no runs and no downloads until the person chooses: %+v", g)
	}
	v, _ := f.m.View(context.Background())
	if v.ChoiceProblem == nil || v.ChoiceProblem.Code != CodeChoiceUnreadable || v.ChoiceProblem.Detail == nil || v.ChoiceProblem.Detail.Path == "" || v.ChoiceProblem.Detail.Command != "" {
		t.Fatalf("the panel is told, with the file: %+v", v.ChoiceProblem)
	}
	// the person chooses: the folder that is in use is a valid choice, and the file is written again
	dest := filepath.Join(f.root, "nas", "models")
	if _, err := f.change(Models, dest, Copy, CodeForeign); err != nil {
		t.Fatal(err)
	}
	if c, err := ReadChoice(f.db); err != nil || c.Models == nil || c.Models.Dir != dest {
		t.Fatalf("the choice is written again: %+v %v", c, err)
	}
	f.restart()
	f.m.ReconcileAtStart(nil)
	if g := f.m.Gate(); g.Projects || g.Models {
		t.Fatalf("after the restart it reads: %+v", g)
	}
	if v, _ := f.m.View(context.Background()); v.ChoiceProblem != nil {
		t.Fatalf("nothing to tell now: %+v", v.ChoiceProblem)
	}
}

// the same folder that the server uses can be chosen again, to write the file: it is not "the folder in use already"
func TestUnreadableChoice_TheFolderInUseCanBeChosenAgain(t *testing.T) {
	f := newFixture(t)
	nas := filepath.Join(f.root, "nas")
	writeTree(t, nas, map[string]string{"sd/a.safetensors": "x"})
	f.host.Resolved.Models = FolderSetting{Dir: nas, Source: FromFlag}
	f.host.Resolved.Warning = os.ErrInvalid
	f.m = NewManager(f.host)
	v, err := f.m.Check(context.Background(), CheckRequest{Role: Models, Dir: nas, Mode: UseThere})
	if err != nil || !v.OK || has(v.Problems, CodeSame) {
		t.Fatalf("%+v %v", v, err)
	}
}
