package architecture_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A variable of the server is read through legacyname, which also hears it by the name it had (MO_*): reading VERITMO_* directly leaves an old deploy
// unheard.
func TestNoVariableOfTheServerIsReadPastItsFormerName(t *testing.T) {
	direct := regexp.MustCompile(`(Getenv|LookupEnv)\("VERITMO_[A-Z0-9_]+"\)`)
	for _, root := range []string{"../../cmd", "../../internal"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, m := range direct.FindAllString(string(b), -1) {
				t.Errorf("%s: %s: use legacyname.Getenv", p, m)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
