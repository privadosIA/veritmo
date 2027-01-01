package library3d

import (
	"os"
	"testing"

	"veritmo/internal/platform/agegate/gatetest"
)

// The generations here run with a fake service; the age check has its own tests.
func TestMain(m *testing.M) {
	release := gatetest.Install()
	code := m.Run()
	release()
	os.Exit(code)
}
