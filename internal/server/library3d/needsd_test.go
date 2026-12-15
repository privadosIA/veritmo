package library3d

import (
	"os/exec"
	"testing"
)

// needSD skips a test that needs a program this machine may not have (CI containers and a Mac without Homebrew's extras do not).
func needSD(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("sd"); err != nil {
		t.Skip("sd is not installed")
	}
}
