package service

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// fakeSystem records what the service asked of the system and answers like a systemd that works (or like one that does not, with fail).
type fakeSystem struct {
	calls []string
	fail  map[string]string // the start of a command line -> what it says when it fails
}

func (f *fakeSystem) run(name string, args ...string) (string, error) {
	line := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, line)
	for prefix, out := range f.fail {
		if strings.HasPrefix(line, prefix) {
			return out, errors.New("exit status 1")
		}
	}
	return "", nil
}

// golden compares text with testdata/<name>; UPDATE_GOLDEN=1 writes it instead (read the diff before committing it).
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs from the golden file:\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}

var (
	systemOpts = Options{Binary: "/usr/local/bin/veritmo", Dir: "/opt/veritmo", Addr: "0.0.0.0:4666", Token: "0123456789abcdef", System: true, User: "veritmo", Group: "veritmo"}
	userOpts   = Options{Binary: "/home/ana/bin/veritmo", Dir: "/home/ana/Veritmo", Addr: "127.0.0.1:4666"}
)

func TestTheUnitAndTheEnvironmentFileOfASystemService(t *testing.T) {
	golden(t, "system.service.golden", Unit(systemOpts, "/etc/veritmo/env"))
	golden(t, "system.env.golden", EnvFile(systemOpts))
}

func TestTheUnitAndTheEnvironmentFileOfAUserService(t *testing.T) {
	golden(t, "user.service.golden", Unit(userOpts, "/home/ana/.config/veritmo/env"))
	golden(t, "user.env.golden", EnvFile(userOpts))
}

func TestAPathWithSpacesIsQuotedInTheCommandLine(t *testing.T) {
	o := Options{Binary: "/opt/My Veritmo/veritmo", Dir: "/opt/My Veritmo", Addr: DefaultAddr, System: true}
	u := Unit(o, "/etc/veritmo/env")
	if !strings.Contains(u, `ExecStart="/opt/My Veritmo/veritmo" serve`) || !strings.Contains(u, `ExecStartPre="/opt/My Veritmo/veritmo" data migrate`) {
		t.Errorf("the program is not quoted:\n%s", u)
	}
	if !strings.Contains(u, "WorkingDirectory=/opt/My Veritmo\n") {
		t.Errorf("the working directory is written as it is:\n%s", u)
	}
}

// the files of the tests go to a folder of the test, in a path that is absolute on the system that runs them
func tempOpts(t *testing.T, o Options) (Options, string) {
	t.Helper()
	root := t.TempDir()
	o.Root = root
	o.Binary = filepath.Join(root, "bin", "veritmo")
	o.Dir = filepath.Join(root, "veritmo")
	return o, root
}

func TestInstallWritesTheFilesEnablesAndStartsTheService(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a systemd unit is for Linux: its paths are POSIX")
	}
	o, root := tempOpts(t, systemOpts)
	var sys fakeSystem
	res, err := Install(o, false, false, root, "", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(sys.calls, " | "); got != "systemctl daemon-reload | systemctl enable --now veritmo.service" {
		t.Errorf("systemctl was asked: %s", got)
	}
	unit, err := os.ReadFile(res.UnitPath)
	if err != nil || !strings.Contains(string(unit), "ExecStart="+o.Binary+" serve --addr ${VERITMO_ADDR}") {
		t.Errorf("the unit is not the one expected (%v):\n%s", err, unit)
	}
	env, err := os.ReadFile(res.EnvPath)
	if err != nil || !strings.Contains(string(env), "VERITMO_ADDR=0.0.0.0:4666") || !strings.Contains(string(env), "VERITMO_TOKEN=0123456789abcdef") {
		t.Errorf("the environment file is not the one expected (%v):\n%s", err, env)
	}
	if res.Token != "0123456789abcdef" || res.Generated || res.Kept {
		t.Errorf("result: %+v", res)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(res.EnvPath)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("the environment file holds the token and has mode %v, not 0600", fi.Mode().Perm())
		}
	}
	if !strings.HasPrefix(res.UnitPath, root) || !strings.HasSuffix(filepath.ToSlash(res.UnitPath), "/etc/systemd/system/veritmo.service") {
		t.Errorf("the unit went to %s", res.UnitPath)
	}
	// the unit names the real path of the environment file, not the folder the test wrote in
	if !strings.Contains(string(unit), "EnvironmentFile=/etc/veritmo/env\n") {
		t.Errorf("the unit does not name /etc/veritmo/env:\n%s", unit)
	}
}

func TestInstallRefusesToExposeTheServerWithoutAToken(t *testing.T) {
	o, root := tempOpts(t, systemOpts)
	o.Token = ""
	var sys fakeSystem
	_, err := Install(o, false, false, root, "", sys.run)
	if !errors.Is(err, ErrNoToken) {
		t.Fatalf("error %v, want ErrNoToken", err)
	}
	if len(sys.calls) != 0 {
		t.Errorf("systemctl was called: %v", sys.calls)
	}
	if _, err := os.Stat(filepath.Join(root, "etc")); err == nil {
		t.Error("something was written before the refusal")
	}
	for _, addr := range []string{"0.0.0.0:4666", ":4666", "[::]:4666", "192.168.1.5:4666", "myhost:4666"} {
		o.Addr = addr
		if _, err := Install(o, false, false, root, "", sys.run); !errors.Is(err, ErrNoToken) {
			t.Errorf("%s without a token: %v", addr, err)
		}
	}
}

func TestInstallOnLoopbackNeedsNoToken(t *testing.T) {
	o, root := tempOpts(t, systemOpts)
	o.Addr, o.Token = "127.0.0.1:4666", ""
	var sys fakeSystem
	res, err := Install(o, false, false, root, "", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	env, _ := os.ReadFile(res.EnvPath)
	if strings.Contains(string(env), "VERITMO_TOKEN") || res.Token != "" {
		t.Errorf("a token appeared out of nowhere:\n%s", env)
	}
}

func TestGenerateTokenMakesOneThatIsKeptOnTheNextInstall(t *testing.T) {
	o, root := tempOpts(t, systemOpts)
	o.Token = ""
	var sys fakeSystem
	first, err := Install(o, true, false, root, "", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Generated || !regexp.MustCompile(`^[0-9a-f]{24}$`).MatchString(first.Token) {
		t.Fatalf("the generated token: %+v", first)
	}
	if got := ReadToken(first.EnvPath); got != first.Token {
		t.Errorf("the file has %q, the result %q", got, first.Token)
	}
	// installing again (a new version of the program, another address) leaves the token as it is: the people who use it are not locked out
	o.Addr = "0.0.0.0:5000"
	second, err := Install(o, true, false, root, "", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	if second.Token != first.Token || !second.Kept || second.Generated {
		t.Errorf("the second install: %+v, first token %s", second, first.Token)
	}
	if !strings.Contains(string(mustRead(t, second.EnvPath)), "VERITMO_ADDR=0.0.0.0:5000") {
		t.Error("the address was not updated")
	}
	// a token given wins over the one in the file
	o.Token = "given"
	third, _ := Install(o, false, false, root, "", sys.run)
	if third.Token != "given" || ReadToken(third.EnvPath) != "given" {
		t.Errorf("the third install: %+v", third)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAUserServiceUsesTheUsersSystemdAndLingers(t *testing.T) {
	home := t.TempDir()
	o := userOpts
	o.Binary, o.Dir = filepath.Join(home, "bin", "veritmo"), filepath.Join(home, "Veritmo")
	var sys fakeSystem
	res, err := Install(o, false, false, home, "ana", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	want := "systemctl --user daemon-reload | systemctl --user enable --now veritmo.service | loginctl enable-linger ana"
	if got := strings.Join(sys.calls, " | "); got != want {
		t.Errorf("asked: %s\nwant:  %s", got, want)
	}
	if !res.Linger {
		t.Error("the result does not say that the account lingers")
	}
	if want := filepath.Join(home, ".config", "systemd", "user", "veritmo.service"); res.UnitPath != want {
		t.Errorf("unit at %s, want %s", res.UnitPath, want)
	}
	if u := string(mustRead(t, res.UnitPath)); strings.Contains(u, "User=") || !strings.Contains(u, "WantedBy=default.target") {
		t.Errorf("a user unit has no User= and is wanted by default.target:\n%s", u)
	}
}

func TestNoLingerLeavesTheAccountAsItIs(t *testing.T) {
	home := t.TempDir()
	o := userOpts
	o.Binary, o.Dir, o.NoLinger = filepath.Join(home, "bin", "veritmo"), filepath.Join(home, "Veritmo"), true
	var sys fakeSystem
	res, err := Install(o, false, false, home, "ana", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range sys.calls {
		if strings.HasPrefix(c, "loginctl") {
			t.Errorf("loginctl was run: %s", c)
		}
	}
	if res.Linger {
		t.Error("the result says the account lingers")
	}
}

func TestNoStartEnablesWithoutStarting(t *testing.T) {
	o, root := tempOpts(t, systemOpts)
	var sys fakeSystem
	if _, err := Install(o, false, true, root, "", sys.run); err != nil {
		t.Fatal(err)
	}
	if got := sys.calls[len(sys.calls)-1]; got != "systemctl enable veritmo.service" {
		t.Errorf("last call: %s", got)
	}
}

func TestASystemdThatFailsIsReportedWithWhatItSaid(t *testing.T) {
	o, root := tempOpts(t, systemOpts)
	sys := fakeSystem{fail: map[string]string{"systemctl enable": "Failed to connect to bus: No such file or directory"}}
	_, err := Install(o, false, false, root, "", sys.run)
	if err == nil || !strings.Contains(err.Error(), "Failed to connect to bus") {
		t.Errorf("error: %v", err)
	}
}

func TestRelativePathsAreRefused(t *testing.T) {
	var sys fakeSystem
	o := systemOpts
	o.Binary = "veritmo"
	if _, err := Install(o, false, false, t.TempDir(), "", sys.run); err == nil {
		t.Error("a relative program path was accepted")
	}
}

func TestRemoveStopsTheServiceAndDeletesBothFiles(t *testing.T) {
	o, root := tempOpts(t, systemOpts)
	var sys fakeSystem
	res, err := Install(o, false, false, root, "", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	sys.calls = nil
	removed, err := Remove(root, true, root, sys.run)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 2 {
		t.Errorf("removed %v", removed)
	}
	for _, p := range []string{res.UnitPath, res.EnvPath} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s is still there", p)
		}
	}
	if got := strings.Join(sys.calls, " | "); got != "systemctl disable --now veritmo.service | systemctl daemon-reload" {
		t.Errorf("asked: %s", got)
	}
	// a service that is not there: nothing to do, and no error
	if removed, err := Remove(root, true, root, sys.run); err != nil || len(removed) != 0 {
		t.Errorf("removing what is not there: %v %v", removed, err)
	}
}

func TestStatusAsksSystemd(t *testing.T) {
	var sys fakeSystem
	if _, err := Status(false, sys.run); err != nil {
		t.Fatal(err)
	}
	if got := sys.calls[0]; got != "systemctl --user status veritmo.service --no-pager" {
		t.Errorf("asked: %s", got)
	}
}

func TestWhichAddressesAreLoopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:4666": true, "localhost:4666": true, "[::1]:4666": true, "127.0.0.2:1": true,
		"0.0.0.0:4666": false, ":4666": false, "[::]:4666": false, "192.168.1.5:4666": false, "veritmo.example.org:4666": false, "nonsense": false,
	} {
		if got := IsLoopbackAddr(addr); got != want {
			t.Errorf("%q: %v, want %v", addr, got, want)
		}
	}
}

func TestMediaDirGoesToTheEnvironmentFileAndMustBeAbsolute(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a systemd unit is for Linux: /mnt/... is not an absolute path on Windows")
	}
	o, root := tempOpts(t, systemOpts)
	o.MediaDir = "/mnt/shared/media"
	var sys fakeSystem
	res, err := Install(o, false, false, root, "", sys.run)
	if err != nil {
		t.Fatal(err)
	}
	if env := string(mustRead(t, res.EnvPath)); !strings.Contains(env, "MEDIA_DIR=/mnt/shared/media\n") {
		t.Errorf("the environment file lacks MEDIA_DIR:\n%s", env)
	}
	// none by default: what is made stays in the install folder
	o.MediaDir = ""
	res, _ = Install(o, false, false, root, "", sys.run)
	if strings.Contains(string(mustRead(t, res.EnvPath)), "MEDIA_DIR") {
		t.Error("MEDIA_DIR appeared without being asked for")
	}
	o.MediaDir = "media"
	if _, err := Install(o, false, false, root, "", sys.run); err == nil {
		t.Error("a relative media folder was accepted")
	}
}

// A change of folder that needs a restart ends the server with status 75 (spec folder-choice, R8): the unit has to start it again on that status, which
// is a failure for systemd. If this test breaks, the panel would say "automatic" and leave the server stopped.
func TestTheUnitStartsTheServerAgainWhenItEndsWithStatus75(t *testing.T) {
	for _, system := range []bool{true, false} {
		u := Unit(Options{Binary: "/opt/veritmo/veritmo", Dir: "/opt/veritmo", Addr: DefaultAddr, System: system}, "/etc/veritmo/env")
		if !strings.Contains(u, "Restart=on-failure\n") {
			t.Errorf("system=%v: the unit has to restart on a failure status:\n%s", system, u)
		}
		for _, bad := range []string{"SuccessExitStatus", "RestartPreventExitStatus", "Restart=no", "Restart=on-abnormal", "Restart=on-success"} {
			if strings.Contains(u, bad) {
				t.Errorf("system=%v: %s would leave the server stopped after exit 75", system, bad)
			}
		}
	}
}

func TestNewTokenReplacesTheKeyAndKeepsTheRestOfTheFile(t *testing.T) {
	env := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(env, []byte("# written by us\nVERITMO_ADDR=0.0.0.0:4666\nMO_TOKEN=oldkey\nMODELS_DIR=/nas/models\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh, err := NewToken(env)
	if err != nil || len(fresh) != 24 {
		t.Fatalf("%q %v", fresh, err)
	}
	raw, _ := os.ReadFile(env)
	got := string(raw)
	if strings.Contains(got, "oldkey") || strings.Contains(got, "\nMO_TOKEN") || strings.Count(got, "TOKEN") != 1 || ReadToken(env) != fresh {
		t.Errorf("a key under a former name is replaced, not left beside the new one:\n%s", got)
	}
	for _, keep := range []string{"# written by us", "VERITMO_ADDR=0.0.0.0:4666", "MODELS_DIR=/nas/models"} {
		if !strings.Contains(got, keep) {
			t.Errorf("%q was lost:\n%s", keep, got)
		}
	}
	again, _ := NewToken(env)
	if again == fresh {
		t.Error("every call makes another key")
	}
}

func TestNewTokenWithoutAServiceIsAnError(t *testing.T) {
	if _, err := NewToken(filepath.Join(t.TempDir(), "env")); !errors.Is(err, ErrNoEnvFile) {
		t.Errorf("%v", err)
	}
}

func TestRestartAsksSystemdForTheUnitOfTheAccountOrOfTheMachine(t *testing.T) {
	var seen []string
	run := func(name string, args ...string) (string, error) {
		seen = append(seen, name+" "+strings.Join(args, " "))
		return "", nil
	}
	if err := Restart(true, run); err != nil {
		t.Fatal(err)
	}
	if err := Restart(false, run); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, "|") != "systemctl restart veritmo.service|systemctl --user restart veritmo.service" {
		t.Errorf("%v", seen)
	}
}
