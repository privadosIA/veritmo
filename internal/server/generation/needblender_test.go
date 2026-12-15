package generation

import (
	"os/exec"
	"testing"
)

// needBlender skips a test that needs a program this machine may not have (CI containers and a Mac without Homebrew's extras do not).
func needBlender(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("blender"); err != nil {
		t.Skip("blender is not installed")
	}
}
