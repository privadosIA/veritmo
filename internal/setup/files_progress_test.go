package setup

import (
	"testing"

	"veritmo/internal/components"
)

func TestTheFilesOfAModelFollowTheFileBeingDownloaded(t *testing.T) {
	it := Item{Files: []ModelFile{{Name: "a.gguf", Size: 100}, {Name: "b.gguf", Size: 200}, {Name: "c.gguf"}}}
	files := filesOf(it)
	if len(files) != 3 || files[0].State != "waiting" || files[1].Total != 200 {
		t.Fatalf("the files are listed before the start: %+v", files)
	}
	files = foldFiles(files, Progress{Phase: PhaseDownload, Step: StepDownload, File: "b.gguf", Done: 50, Total: 200})
	if files[0].State != "done" || files[0].Done != 100 || files[1].State != "downloading" || files[1].Done != 50 || files[2].State != "waiting" {
		t.Fatalf("a file before the current one is done and the one after waits: %+v", files)
	}
	files = foldFiles(files, Progress{Phase: PhaseDone})
	for _, f := range files {
		if f.State != "done" {
			t.Fatalf("when the item ends every file is done: %+v", files)
		}
	}
	if len(filesOf(Item{Files: []ModelFile{{Name: "x"}}})) != 0 {
		t.Fatal("an item with one file has nothing to unfold")
	}
}

func TestThePackagesOfANuGetItemAreItsFiles(t *testing.T) {
	files := filesOf(Item{Packages: []components.Package{{ID: "libtorch-cuda", Size: 900}, {ID: "libtorch-cpu", Size: 100}}})
	if len(files) != 2 || files[0].Name != "libtorch-cuda" || files[0].Total != 900 {
		t.Fatalf("the packages are listed: %+v", files)
	}
}
