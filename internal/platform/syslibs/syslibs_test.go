package syslibs

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestExplain_NamesTheLibraryAndThePackage(t *testing.T) {
	dir := t.TempDir()
	osRelease = filepath.Join(dir, "os-release")
	t.Cleanup(func() { osRelease = "/etc/os-release" })
	if err := os.WriteFile(osRelease, []byte("ID=ubuntu\nID_LIKE=debian\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Explain("", "exit status 127: /x/blender: error while loading shared libraries: libSM.so.6: cannot open shared object file: No such file or directory")
	if !reflect.DeepEqual(r.Libs, []string{"libSM.so.6"}) || !reflect.DeepEqual(r.Packages, []string{"libsm6"}) || r.Command != "sudo apt install libsm6" {
		t.Errorf("one library, one package, one command: %+v", r)
	}
	if r.Problem == "" || r.Problem[:5] != "error" {
		t.Errorf("the problem is the line that tells the cause: %q", r.Problem)
	}
	// another system: the library is named, the command is not guessed
	if err := os.WriteFile(osRelease, []byte("ID=arch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := Explain("", "error while loading shared libraries: libSM.so.6: cannot open"); r.Command != "" || len(r.Libs) != 1 {
		t.Errorf("a system whose package manager is not known gets no command: %+v", r)
	}
}

func TestCheck_ASystemLibraryThatIsMissingIsNotAMissingProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no shell")
	}
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken")
	script := "#!/bin/sh\necho \"$0: error while loading shared libraries: libICE.so.6: cannot open shared object file\" >&2\nexit 127\n"
	if err := os.WriteFile(broken, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := Check(context.Background(), broken, "--version")
	if r == nil || len(r.Libs) == 0 || r.Libs[0] != "libICE.so.6" || len(r.Packages) == 0 || r.Packages[0] != "libice6" {
		t.Fatalf("it names the library and its package: %+v", r)
	}
	fine := filepath.Join(dir, "fine")
	if err := os.WriteFile(fine, []byte("#!/bin/sh\necho 1.0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := Check(context.Background(), fine, "--version"); r != nil {
		t.Errorf("a program that starts has nothing to say: %+v", r)
	}
	other := filepath.Join(dir, "other")
	if err := os.WriteFile(other, []byte("#!/bin/sh\necho unknown option >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := Check(context.Background(), other, "--version"); r != nil {
		t.Errorf("a program that fails for another reason (no --version) is not one that does not start: %+v", r)
	}
}

// The package that brings a library is told by the release: where the libraries that changed their time_t were renamed (Ubuntu 24.04, Debian 13) the old name is no
// package that can be installed, and the table is checked against the names veritmo-lxc.sh installs.
func TestPackageOf_FollowsTheReleaseOfTheSystem(t *testing.T) {
	cases := []struct {
		name                        string
		id, like, version, codename string
		debian, t64                 bool
	}{
		{"Ubuntu 22.04", "ubuntu", "debian", "22.04", "", true, false},
		{"Ubuntu 24.04", "ubuntu", "debian", "24.04", "noble", true, true},
		{"Ubuntu 25.10", "ubuntu", "debian", "25.10", "questing", true, true},
		{"Debian 12", "debian", "", "12", "", true, false},
		{"Debian 13", "debian", "", "13", "", true, true},
		{"Debian sid", "debian", "", "", "", true, true},
		{"Linux Mint 22 (Ubuntu 24.04)", "linuxmint", "ubuntu debian", "22", "noble", true, true},
		{"Linux Mint 21 (Ubuntu 22.04)", "linuxmint", "ubuntu debian", "21", "jammy", true, false},
		{"Arch", "arch", "", "", "", false, false},
	}
	for _, c := range cases {
		s := SystemOf(c.id, c.like, c.version, c.codename)
		if s.Debian != c.debian || s.T64 != c.t64 {
			t.Errorf("%s: %+v", c.name, s)
		}
	}
	old, new := SystemOf("ubuntu", "debian", "22.04", ""), SystemOf("ubuntu", "debian", "24.04", "noble")
	for lib, want := range map[string][2]string{
		"libasound.so.2":         {"libasound2", "libasound2t64"},
		"libcups.so.2":           {"libcups2", "libcups2t64"},
		"libatk-bridge-2.0.so.0": {"libatk-bridge2.0-0", "libatk-bridge2.0-0t64"},
		"libatk-1.0.so.0":        {"libatk1.0-0", "libatk1.0-0t64"},
		"libglib-2.0.so.0":       {"libglib2.0-0", "libglib2.0-0t64"},
		"libgtk-3.so.0":          {"libgtk-3-0", "libgtk-3-0t64"},
		"libSM.so.6":             {"libsm6", "libsm6"}, // never renamed
		"libnss3.so":             {"libnss3", "libnss3"},
	} {
		if got := old.PackageOf(lib); got != want[0] {
			t.Errorf("%s on 22.04: %q, want %q", lib, got, want[0])
		}
		if got := new.PackageOf(lib); got != want[1] {
			t.Errorf("%s on 24.04: %q, want %q", lib, got, want[1])
		}
	}
	// the command an Explain gives is the one of the system it runs on
	dir := t.TempDir()
	osRelease = filepath.Join(dir, "os-release")
	t.Cleanup(func() { osRelease = "/etc/os-release" })
	for version, want := range map[string]string{"22.04": "sudo apt install libasound2", "24.04": "sudo apt install libasound2t64"} {
		if err := os.WriteFile(osRelease, []byte("ID=ubuntu\nID_LIKE=debian\nVERSION_ID=\""+version+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if r := Explain("", "error while loading shared libraries: libasound.so.2: cannot open"); r.Command != want {
			t.Errorf("Ubuntu %s: %q, want %q", version, r.Command, want)
		}
	}
}
