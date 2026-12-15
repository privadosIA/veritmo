package media

import "testing"

func TestReservedNameIsWhatWindowsKeepsForItsDevices(t *testing.T) {
	for _, name := range []string{"con", "CON", "Con", "prn", "aux", "nul", "NUL", "com1", "COM9", "lpt1", "LPT9", "nul.txt", "aux.yaml", "con.backup.old"} {
		if !ReservedName(name) {
			t.Errorf("%q should be reserved", name)
		}
	}
	for _, name := range []string{"console", "conf", "auxiliary", "null", "com", "com0", "com10", "lpt0", "lpt", "my-con", "con-1", "a.con", "studio", ""} {
		if ReservedName(name) {
			t.Errorf("%q should not be reserved", name)
		}
	}
}

func TestValidIDRefusesTheReservedNames(t *testing.T) {
	if ValidID("con") || ValidID("nul.txt") {
		t.Error("a reserved name cannot name a project folder")
	}
	if !ValidID("studio") || !ValidID("video-1.final") {
		t.Error("an ordinary id is valid")
	}
}
