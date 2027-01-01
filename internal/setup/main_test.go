package setup

import (
	"os"
	"path/filepath"
	"testing"

	"veritmo/internal/launcher"
)

// The notes of the installs that run (active.go) go to a folder of the test, never to the configuration folder of whoever runs the tests.
func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "veritmo-setup-active-")
	if err != nil {
		panic(err)
	}
	activeRoot = func() string { return filepath.Join(root, "setup-active") }
	installsFile = func() string { return filepath.Join(root, "installs.json") }
	sweepIcons = func(string, []string) ([]string, []launcher.Left) { return nil, nil } // the real home folder is nobody's business here
	code := m.Run()
	stopSharedBrowser() // the one browser of the browser tests, if one was started
	os.RemoveAll(root)
	os.Exit(code)
}
