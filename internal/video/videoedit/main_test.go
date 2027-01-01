package videoedit

import (
	"os"
	"testing"

	"veritmo/internal/platform/agegate/gatetest"
)

// The tools here run with fake programs; age_test.go and the tests of motion control are about who checks the age.
func TestMain(m *testing.M) {
	release := gatetest.Install()
	code := m.Run()
	release()
	os.Exit(code)
}
