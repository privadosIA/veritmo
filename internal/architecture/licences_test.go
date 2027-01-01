package architecture_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Everything of other people's that travels inside the program has its licence text: the script that a release and an image run to gather them does not
// fail on this tree (a new font, library or Go module without one stops it).
func TestEverythingOfOthersCarriesItsLicence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script is a bash one")
	}
	out := t.TempDir()
	cmd := exec.Command("bash", "scripts/collect-licences.sh", "--out", out, "--tags", licenceTags)
	cmd.Dir = "../.."
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	for _, f := range []string{"fonts/inter.txt", "three.js.txt", "go/go.txt", "go/modules/gorm.io_gorm/LICENSE"} {
		if st, err := os.Stat(filepath.Join(out, f)); err != nil || st.Size() == 0 {
			t.Errorf("%s: %v", f, err)
		}
	}
}
