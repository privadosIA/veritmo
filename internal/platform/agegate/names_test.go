package agegate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyTheNameIsKept(t *testing.T) {
	for in, want := range map[string]string{
		"ana.jpg":                       "ana.jpg",
		"/home/ana/Fotos/playa.png":     "playa.png",
		`C:\Users\ana\Desktop\yo.jpeg`:  "yo.jpeg",
		"../../etc/passwd":              "passwd",
		"a\nb\u202e.jpg":                "ab.jpg",
		"..":                            "",
		"/":                             "",
		strings.Repeat("á", 300) + ".j": strings.Repeat("á", 198) + ".j",
	} {
		if got := CleanName(in); got != want {
			t.Errorf("CleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

// A refusal says the name the person gave the file, not the one it is stored under.
func TestARefusalNamesTheFileAsThePersonDoes(t *testing.T) {
	dir := t.TempDir()
	f := picture(t, dir, "inicio.png", "somebody")
	if err := Called(f, "/tmp/x/verano 2024.png"); err != nil {
		t.Fatal(err)
	}
	g := newGate(&fakeDetector{score: 1}, &fakeJudge{verdict: Unsure})
	_, err := g.Files(context.Background(), f)
	if err == nil || !strings.Contains(err.Error(), `the picture "verano 2024.png"`) || strings.Contains(err.Error(), "/tmp/x") {
		t.Fatalf("err = %v", err)
	}
	// the second time the answer comes from the record: the same name
	_, err = g.Files(context.Background(), f)
	if err == nil || !strings.Contains(err.Error(), "verano 2024.png") {
		t.Errorf("err = %v", err)
	}
	// another file under the same stored name, with no name of its own, forgets it
	if err := Called(f, ""); err != nil {
		t.Fatal(err)
	}
	if got := NameOf(f); got != "inicio.png" {
		t.Errorf("NameOf = %q", got)
	}
	if got := NameOf(filepath.Join(dir, "none.png")); got != "none.png" {
		t.Errorf("NameOf = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, namesFile)); err != nil {
		t.Error(err)
	}
}
