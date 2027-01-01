package edition

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// These tests look at the source tree, not at behaviour.

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, rel))
	return err == nil
}

var skipDirs = map[string]bool{".git": true, "node_modules": true, "third_party": true, "dist": true, ".angular": true, "test-results": true, "bin": true, "projects": true, "models": true}

// walk calls fn for every file of the tree that is source (not dependencies or build output).
func walk(t *testing.T, root string, fn func(rel string)) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		fn(filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Nothing of the age check may depend on how the program was built.
func TestAgeCheckHasNoEditionBranch(t *testing.T) {
	root := repoRoot(t)
	b, err := os.ReadFile(filepath.Join(root, "internal/assistant/describe/describe.go"))
	if err != nil {
		t.Skip("no describe package in this tree")
	}
	src := string(b)
	i := strings.Index(src, "func (d *Describer) checkPeople(")
	if i < 0 {
		t.Fatal("checkPeople is gone: update this test")
	}
	body := src[i:]
	if j := strings.Index(body[1:], "\nfunc "); j >= 0 {
		body = body[:j+1]
	}
	if strings.Contains(body, "edition.") {
		t.Error("checkPeople depends on the edition")
	}
	for _, c := range []string{"ageSystem", "ageDoubtSystem", "ErrMinor"} {
		if !strings.Contains(src, c) {
			t.Errorf("describe.go lost %s", c)
		}
	}
	k := strings.Index(src, "var ageSystem")
	if k < 0 {
		k = strings.Index(src, "const ageSystem")
	}
	if k < 0 {
		t.Fatal("ageSystem is gone: update this test")
	}
	text := src[k:]
	if e := strings.Index(text[1:], "\n\n"); e >= 0 {
		text = text[:e+1]
	}
	if strings.Contains(text, "edition.") {
		t.Error("the age question depends on the edition")
	}
}

// AllowProviderHostsForTest widens the public list: only test files and the
// edition files may mention it.
func TestTestHookIsOnlyUsedByTests(t *testing.T) {
	root := repoRoot(t)
	walk(t, root, func(rel string) {
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || strings.HasPrefix(rel, "internal/platform/edition/edition_") {
			return
		}
		if b, err := os.ReadFile(filepath.Join(root, rel)); err == nil && strings.Contains(string(b), "AllowProviderHostsForTest") {
			t.Errorf("%s calls AllowProviderHostsForTest, which is for tests only", rel)
		}
	})
}
