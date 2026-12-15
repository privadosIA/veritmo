package setup

import (
	"strings"
	"testing"

	"veritmo/internal/capability"
)

// The page opens the machine-report form with an address of its own (it is JavaScript): it must be the one `veritmo machine` gives.
func TestSetupPageOpensTheSameMachineReportAddressAsTheInvitation(t *testing.T) {
	js, err := webFS.ReadFile("web/setup.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), "const MACHINE_REPORT_URL = '"+capability.MachineReportURL+"';") {
		t.Errorf("web/setup.js does not name %s", capability.MachineReportURL)
	}
}
