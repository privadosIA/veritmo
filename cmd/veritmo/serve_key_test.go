package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/service"
)

const keyForTheTests = "0123456789abcdef01234567"

// asATerminal makes the output count as a terminal (or not) for the length of a test.
func asATerminal(t *testing.T, yes bool) {
	t.Helper()
	old := outputIsTerminal
	outputIsTerminal = func(io.Writer) bool { return yes }
	t.Cleanup(func() { outputIsTerminal = old })
}

// A server that listens beyond this machine started with an output that is not a terminal (a service, a container, a file): the key is nowhere in it, the
// address of the setup page is, and a line says where the key is.
func TestServe_WithoutATerminalTheKeyIsNotWrittenAnywhere(t *testing.T) {
	t.Setenv("VERITMO_TOKEN", "")
	isolate(t)
	asATerminal(t, false)
	var out, errb bytes.Buffer
	runServe([]string{"--addr", "192.0.2.1:1", "--token", keyForTheTests, "--projects-dir", t.TempDir(), "--db", migrated(t)}, &out, &errb)
	if strings.Contains(out.String()+errb.String(), keyForTheTests) {
		t.Fatalf("the key is in the output:\n%s%s", out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "/setup/ (manage this install)") || strings.Contains(out.String(), "?t=") {
		t.Errorf("the address of the setup page has to be there, with no key: %q", out.String())
	}
	if !strings.Contains(out.String(), "access key: not written here") {
		t.Errorf("a line says where the key is: %q", out.String())
	}
}

func TestServe_OnATerminalTheSetupAddressCarriesTheKey(t *testing.T) {
	t.Setenv("VERITMO_TOKEN", "")
	isolate(t)
	asATerminal(t, true)
	var out, errb bytes.Buffer
	runServe([]string{"--addr", "192.0.2.1:1", "--token", keyForTheTests, "--projects-dir", t.TempDir(), "--db", migrated(t)}, &out, &errb)
	if !strings.Contains(out.String(), "/setup/?t="+keyForTheTests) {
		t.Errorf("a person at a terminal gets the address as it opens: %q", out.String())
	}
	if strings.Contains(out.String(), "access key: not written here") {
		t.Errorf("nothing is left out on a terminal: %q", out.String())
	}
}

// The same with a real process, and its output a pipe (what the journal of systemd and the log of a container are) and a file: not a terminal. It fails if
// the key appears anywhere in what the server wrote.
func TestServe_AStartWithoutATerminalNeverWritesTheKey(t *testing.T) {
	if os.Getenv("VERITMO_HELPER_SERVE") == "1" {
		os.Exit(runServe(strings.Split(os.Getenv("VERITMO_HELPER_ARGS"), "\x1f"), os.Stdout, os.Stderr))
	}
	t.Setenv("VERITMO_TOKEN", "")
	isolate(t)
	args := strings.Join([]string{"--addr", "192.0.2.1:1", "--token", keyForTheTests, "--projects-dir", t.TempDir(), "--db", migrated(t)}, "\x1f")
	start := func(stdout, stderr any) {
		t.Helper()
		cmd := exec.Command(os.Args[0], "-test.run=^TestServe_AStartWithoutATerminalNeverWritesTheKey$")
		cmd.Env = append(os.Environ(), "VERITMO_HELPER_SERVE=1", "VERITMO_HELPER_ARGS="+args)
		switch o := stdout.(type) {
		case *bytes.Buffer:
			cmd.Stdout, cmd.Stderr = o, stderr.(*bytes.Buffer)
		case *os.File:
			cmd.Stdout, cmd.Stderr = o, stderr.(*os.File)
		}
		_ = cmd.Run() // it fails to bind on purpose, after printing what it prints at the start
	}
	var piped, pipedErr bytes.Buffer
	start(&piped, &pipedErr)
	file, err := os.Create(filepath.Join(t.TempDir(), "veritmo.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	start(file, file)
	logged, _ := os.ReadFile(file.Name())
	for name, got := range map[string]string{"a pipe": piped.String() + pipedErr.String(), "a file": string(logged)} {
		if !strings.Contains(got, "setup page: http://") {
			t.Fatalf("%s: the server did not get to print its address, the test would prove nothing:\n[%s]", name, got)
		}
		if strings.Contains(got, keyForTheTests) {
			t.Errorf("%s: the key is in the output:\n%s", name, got)
		}
	}
}

func TestPageToPrint_TheKeyOfThePageOnlyWhereAPersonSeesIt(t *testing.T) {
	const page = "http://127.0.0.1:5000/?t=abc123&view=uninstall"
	asATerminal(t, true)
	if got := pageToPrint(page, io.Discard, false); got != page {
		t.Errorf("on a terminal: %q", got)
	}
	asATerminal(t, false)
	got := pageToPrint(page, io.Discard, false)
	if strings.Contains(got, "abc123") || !strings.HasPrefix(got, "http://127.0.0.1:5000/?view=uninstall") || !strings.Contains(got, "not a terminal") {
		t.Errorf("not on a terminal: %q", got)
	}
	if got := pageToPrint(page, io.Discard, true); got != page {
		t.Errorf("the dashboard asks for it: %q", got)
	}
	if got := pageToPrint("http://127.0.0.1:5000/", io.Discard, false); got != "http://127.0.0.1:5000/" {
		t.Errorf("an address with no key stays as it is: %q", got)
	}
}

func TestServiceToken_ShowsTheKeyOnlyOnATerminalAndSaysWhereItIs(t *testing.T) {
	home := t.TempDir()
	_, env := service.Paths("", false, home)
	if err := os.MkdirAll(filepath.Dir(env), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env, []byte("VERITMO_ADDR=0.0.0.0:4666\nVERITMO_TOKEN="+keyForTheTests+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	asATerminal(t, false)
	if code := runServiceToken(false, false, home, nil, &out, &errb); code != 0 || strings.Contains(out.String(), keyForTheTests) || !strings.Contains(out.String(), env) {
		t.Errorf("without a terminal: %d %q %q", code, out.String(), errb.String())
	}
	out.Reset()
	asATerminal(t, true)
	if code := runServiceToken(false, false, home, nil, &out, &errb); code != 0 || !strings.Contains(out.String(), keyForTheTests) {
		t.Errorf("on a terminal: %d %q", code, out.String())
	}
	out.Reset()
	if code := runServiceToken(false, false, t.TempDir(), nil, &out, &errb); code != 1 || !strings.Contains(errb.String(), "holds no access key") {
		t.Errorf("no service: %d %q", code, errb.String())
	}
}

func TestServiceToken_NewChangesItRestartsTheServiceAndShowsItOnce(t *testing.T) {
	home := t.TempDir()
	_, env := service.Paths("", false, home)
	if err := os.MkdirAll(filepath.Dir(env), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(env, []byte("VERITMO_ADDR=0.0.0.0:4666\nVERITMO_TOKEN="+keyForTheTests+"\nMEDIA_DIR=/data/media\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var seen []string
	run := func(name string, args ...string) (string, error) {
		seen = append(seen, name+" "+strings.Join(args, " "))
		return "", nil
	}
	var out, errb bytes.Buffer
	if code := runServiceToken(true, false, home, run, &out, &errb); code != 0 {
		t.Fatalf("%d %q", code, errb.String())
	}
	fresh := service.ReadToken(env)
	if fresh == "" || fresh == keyForTheTests || len(fresh) != 24 {
		t.Fatalf("the file has the key %q", fresh)
	}
	raw, _ := os.ReadFile(env)
	if strings.Contains(string(raw), keyForTheTests) || !strings.Contains(string(raw), "VERITMO_ADDR=0.0.0.0:4666") || !strings.Contains(string(raw), "MEDIA_DIR=/data/media") {
		t.Errorf("the old key goes and the rest stays:\n%s", raw)
	}
	if strings.Count(out.String(), fresh) != 1 || strings.Contains(out.String(), keyForTheTests) {
		t.Errorf("the new key is shown once and the old one not at all: %q", out.String())
	}
	if len(seen) != 1 || seen[0] != "systemctl --user restart veritmo.service" {
		t.Errorf("the service restarts: %v", seen)
	}
	if fi, _ := os.Stat(env); fi.Mode().Perm() != 0o600 {
		t.Errorf("the file stays private: %v", fi.Mode())
	}
}

func TestServiceToken_NewWithoutAServiceSaysSo(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runServiceToken(true, false, t.TempDir(), nil, &out, &errb); code != 1 || !strings.Contains(errb.String(), "no Veritmo service here") || out.Len() != 0 {
		t.Errorf("%d %q %q", code, out.String(), errb.String())
	}
}
