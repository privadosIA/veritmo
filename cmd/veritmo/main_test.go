package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain keeps the tests of this package off the machine that runs them. The server links the folders of models and voices into the folder it runs in
// (`models`, `voices`) when a models directory is configured, and the tests run in this one: a developer whose settings name a models directory (the variable,
// or the file of the user's configuration) used to leave links to it in the source tree, and they were committed. So the tests get a home, a configuration
// folder and a "no models directory" of their own, and the run fails if a link is left here anyway.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "veritmo-cmd-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for k, v := range map[string]string{"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": filepath.Join(home, ".config"), "VERITMO_MODELS_DIR": "off", "VERITMO_MEDIA_DIR": ""} {
		os.Setenv(k, v)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	if code == 0 {
		entries, _ := os.ReadDir(".")
		for _, e := range entries {
			if e.Type()&os.ModeSymlink != 0 {
				fmt.Fprintf(os.Stderr, "FAIL: a test left the link %s in the source folder (the server links models/voices into the folder it runs in)\n", e.Name())
				code = 1
			}
		}
	}
	os.Exit(code)
}
