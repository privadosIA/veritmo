package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"veritmo/internal/service"
)

// serviceFaked says that the test already has a fake systemd (and its temporary home).
var serviceFaked bool

func runSvc(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	if os.Getenv("VERITMO_TEST_SYSTEMD") != "1" && !serviceFaked {
		fakeSystemd(t) // whatever the test, it never reaches the systemd (or the home) of the machine
	}
	var o, e bytes.Buffer
	code = runService(args, &o, &e)
	return code, o.String(), e.String()
}

func TestServiceWithoutASubcommandOrWithAnUnknownOneShowsTheUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"start"}, {"install", "extra"}} {
		code, _, errOut := runSvc(t, args...)
		if code != 2 || !strings.Contains(errOut, "veritmo service install") {
			t.Errorf("%v: %d %q", args, code, errOut)
		}
	}
}

func TestServiceInstallRefusesToExposeTheServerWithoutAToken(t *testing.T) {
	t.Setenv("VERITMO_TOKEN", "")
	for _, addr := range []string{"0.0.0.0:4666", ":4666", "192.168.1.5:4666"} {
		code, _, errOut := runSvc(t, "install", "--dir", t.TempDir(), "--addr", addr)
		if code != 2 || !strings.Contains(errOut, "without an access token") {
			t.Errorf("%s: %d %q", addr, code, errOut)
		}
	}
}

func TestServiceInstallTokenAndGenerateTokenExcludeEachOther(t *testing.T) {
	code, _, errOut := runSvc(t, "install", "--dir", t.TempDir(), "--token", "a", "--generate-token")
	if code != 2 || !strings.Contains(errOut, "exclude each other") {
		t.Errorf("%d %q", code, errOut)
	}
}

// fakeSystemd keeps a test of `veritmo service` away from the systemd of the machine: the unit goes to a temporary home and systemctl and loginctl are
// recorded, not run. It returns the home and a function with the commands seen so far.
func fakeSystemd(t *testing.T) (home string, calls func() string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("veritmo service is for Linux with systemd: the command refuses anywhere else")
	}
	home = t.TempDir()
	var seen []string
	oldHome, oldLook, oldCmd := serviceHomeDir, serviceLookPath, serviceCommand
	serviceHomeDir = home
	serviceFaked = true
	serviceLookPath = func(string) (string, error) { return "/fake/systemctl", nil }
	serviceCommand = func(name string, args ...string) (string, error) {
		seen = append(seen, name+" "+strings.Join(args, " "))
		return "", nil
	}
	t.Cleanup(func() {
		serviceHomeDir, serviceLookPath, serviceCommand, serviceFaked = oldHome, oldLook, oldCmd, false
	})
	return home, func() string { return strings.Join(seen, "\n") }
}

func TestServiceInstallTakesTheTokenFromTheEnvironmentToo(t *testing.T) {
	// with VERITMO_TOKEN set the refusal does not apply, and the unit is written in a temporary home with the token in its environment file
	t.Setenv("VERITMO_TOKEN", "from-the-environment")
	home, calls := fakeSystemd(t)
	code, out, errOut := runSvc(t, "install", "--dir", t.TempDir(), "--addr", "0.0.0.0:4666", "--no-linger")
	if strings.Contains(errOut, "without an access token") || code != 0 {
		t.Fatalf("the token of the environment was not seen: %d %q", code, errOut)
	}
	if !strings.Contains(out, home) {
		t.Errorf("the unit is not under the temporary home %s: %q", home, out)
	}
	if !strings.Contains(calls(), "enable") {
		t.Errorf("the unit was not enabled (through the fake systemctl): %q", calls())
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "systemd", "user", "veritmo.service")); err != nil {
		t.Errorf("no unit in the temporary home: %v", err)
	}
}

func TestServiceRemoveOnlyRemovesWhatIsInTheTemporaryHome(t *testing.T) {
	t.Setenv("VERITMO_TOKEN", "t")
	home, calls := fakeSystemd(t)
	if code, _, errOut := runSvc(t, "install", "--dir", t.TempDir(), "--no-linger"); code != 0 {
		t.Fatalf("install: %d %q", code, errOut)
	}
	code, out, errOut := runSvc(t, "remove")
	if code != 0 || !strings.Contains(out, home) {
		t.Errorf("remove: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "systemd", "user", "veritmo.service")); err == nil {
		t.Error("the unit is still in the temporary home")
	}
	if !strings.Contains(calls(), "disable") {
		t.Errorf("no disable in the fake systemctl: %q", calls())
	}
}

// The real installation, on the systemd of this machine: it makes and removes a unit of the current user, so it only runs when asked for.
func TestServiceInstallOnTheRealSystemd(t *testing.T) {
	if os.Getenv("VERITMO_TEST_SYSTEMD") != "1" {
		t.Skip("touches the real systemd of the machine: set VERITMO_TEST_SYSTEMD=1 to run it")
	}
	t.Setenv("VERITMO_TOKEN", "from-the-environment")
	t.Cleanup(func() { runSvc(t, "remove") })
	if code, _, errOut := runSvc(t, "install", "--dir", t.TempDir(), "--no-start", "--no-linger"); code != 0 {
		t.Fatalf("install: %d %q", code, errOut)
	}
}

// The token under the names it had before (project-identity): `service install` reads them as `serve` does, and writes it under today's.
func TestServiceInstallReadsTheTokenUnderItsFormerNames(t *testing.T) {
	for _, name := range []string{"MO_TOKEN", "ORCHESTRATOR_TOKEN"} {
		t.Setenv("VERITMO_TOKEN", "")
		t.Setenv("MO_TOKEN", "")
		t.Setenv("ORCHESTRATOR_TOKEN", "")
		t.Setenv(name, "from-"+name)
		home, _ := fakeSystemd(t)
		if code, _, errOut := runSvc(t, "install", "--dir", t.TempDir(), "--addr", "0.0.0.0:4666", "--no-linger"); code != 0 {
			t.Fatalf("%s: %d %q", name, code, errOut)
		}
		_, envPath := service.Paths("", false, home)
		raw, err := os.ReadFile(envPath)
		if err != nil || !strings.Contains(string(raw), "VERITMO_TOKEN=from-"+name+"\n") {
			t.Errorf("%s: %v %q", name, err, raw)
		}
	}
}

// An environment file that still names the token the old way keeps it when the service is installed again.
func TestServiceInstallKeepsATokenNamedTheOldWayInTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "veritmo.env")
	if err := os.WriteFile(path, []byte("VERITMO_ADDR=0.0.0.0:4666\nMO_TOKEN=kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := service.ReadToken(path); got != "kept" {
		t.Errorf("token %q", got)
	}
}

// The help never prints the token the environment holds.
func TestServiceHelpDoesNotPrintTheToken(t *testing.T) {
	t.Setenv("VERITMO_TOKEN", "do-not-print-me")
	_, out, errOut := runSvc(t, "install", "--help")
	if strings.Contains(out+errOut, "do-not-print-me") {
		t.Error("the usage shows the token of the environment")
	}
}
