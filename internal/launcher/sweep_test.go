package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gone(t *testing.T, p string) bool {
	t.Helper()
	_, err := os.Lstat(p)
	return err != nil
}

// An install made by an older version: its icons are in the known places, nothing lists them, and a full uninstall still takes them away.
func TestSweepTakesTheIconsOfThisInstallOnMacAndLeavesTheOnesOfAnother(t *testing.T) {
	h, dir := home(t, true)
	Install(Options{System: "darwin", Dir: dir, Binary: "/x/veritmo", Home: h})
	other := filepath.Join(t.TempDir(), "another install")
	// the install of another folder has its own app with the same name in the desktop of another person: not ours
	otherHome := filepath.Join(t.TempDir(), "h")
	os.MkdirAll(filepath.Join(otherHome, "Desktop"), 0o755)
	Install(Options{System: "darwin", Dir: other, Binary: "/x/veritmo", Home: otherHome})

	removed, left := Sweep(Options{System: "darwin", Dir: dir, Home: h})
	if len(removed) != 3 || len(left) != 0 {
		t.Fatalf("the app twice and the one that uninstalls: %v %v", removed, left)
	}
	for _, p := range []string{filepath.Join(h, "Applications", "Veritmo.app"), filepath.Join(h, "Applications", UninstallApp), filepath.Join(h, "Desktop", "Veritmo.app")} {
		if !gone(t, p) {
			t.Errorf("%s stays", p)
		}
	}
	// the same names in a place whose script opens another folder are not touched
	if removed, _ := Sweep(Options{System: "darwin", Dir: dir, Home: otherHome}); len(removed) != 0 {
		t.Errorf("it removed icons of another install: %v", removed)
	}
	if gone(t, filepath.Join(otherHome, "Applications", "Veritmo.app")) {
		t.Error("the icon of the other install is gone")
	}
}

func TestSweepTakesTheDesktopFilesOfThisInstallOnLinux(t *testing.T) {
	h, dir := home(t, true)
	run := func(name string, args ...string) ([]byte, error) {
		if name == "xdg-user-dir" {
			return []byte(filepath.Join(h, "Desktop")), nil
		}
		return nil, nil
	}
	Install(Options{System: "linux", Dir: dir, Binary: "/x/veritmo", Home: h, Run: run})
	menu, desk := filepath.Join(h, ".local", "share", "applications", "veritmo.desktop"), filepath.Join(h, "Desktop", "veritmo.desktop")
	// the one on the desktop is another install's
	os.WriteFile(desk, []byte("[Desktop Entry]\nExec=/x/veritmo open --dir /somewhere/else\n"), 0o755)
	removed, left := Sweep(Options{System: "linux", Dir: dir, Home: h, Run: run})
	if len(removed) != 1 || removed[0] != menu || len(left) != 0 || !gone(t, menu) {
		t.Fatalf("%v %v", removed, left)
	}
	if gone(t, desk) {
		t.Error("the desktop file of another install was removed")
	}
}

func TestSweepListsWhatItCannotRemoveOnLinux(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can remove anything")
	}
	h, dir := home(t, false)
	Install(Options{System: "linux", Dir: dir, Binary: "/x/veritmo", Home: h, Run: func(string, ...string) ([]byte, error) { return nil, os.ErrNotExist }})
	apps := filepath.Join(h, ".local", "share", "applications")
	if err := os.Chmod(apps, 0o555); err != nil { // the folder does not let the file go
		t.Fatal(err)
	}
	defer os.Chmod(apps, 0o755)
	removed, left := Sweep(Options{System: "linux", Dir: dir, Home: h, Run: func(string, ...string) ([]byte, error) { return nil, os.ErrNotExist }})
	if len(removed) != 0 || len(left) != 1 || !strings.HasSuffix(left[0].Path, "veritmo.desktop") || left[0].Reason == "" {
		t.Fatalf("%v %v", removed, left)
	}
}

func TestSweepAsksPowerShellOnWindowsAndReportsWhatItSays(t *testing.T) {
	_, dir := home(t, false)
	var script string
	o := Options{System: "windows", Dir: dir, Run: func(name string, args ...string) ([]byte, error) {
		script = args[len(args)-1]
		return []byte("REMOVED C:\\Users\\a\\Desktop\\Veritmo.lnk\r\nLEFT C:\\Users\\a\\Start\\Veritmo.lnk Access to the path is denied.\r\n"), nil
	}}
	removed, left := Sweep(o)
	if len(removed) != 1 || removed[0] != `C:\Users\a\Desktop\Veritmo.lnk` {
		t.Errorf("removed: %v", removed)
	}
	if len(left) != 1 || left[0].Path != `C:\Users\a\Start\Veritmo.lnk` || !strings.Contains(left[0].Reason, "denied") {
		t.Errorf("left: %v", left)
	}
	// it only touches the shortcut of this install, in the two places Windows names
	for _, want := range []string{"GetFolderPath('Desktop')", "GetFolderPath('Programs')", "Veritmo.lnk", psQuote(dir), ".ToLower()"} {
		if !strings.Contains(script, want) {
			t.Errorf("the script lacks %q", want)
		}
	}
	if strings.Contains(script, "-Recurse") {
		t.Error("it removes a shortcut, not a folder")
	}
	// PowerShell failing is said, not hidden
	_, left = Sweep(Options{System: "windows", Dir: dir, Run: func(string, ...string) ([]byte, error) { return nil, os.ErrPermission }})
	if len(left) != 1 {
		t.Errorf("a failed look is listed: %v", left)
	}
}

func TestSweepDoesNothingOnAnUnknownSystem(t *testing.T) {
	if removed, left := Sweep(Options{System: "plan9", Dir: "/x", Home: t.TempDir()}); len(removed)+len(left) != 0 {
		t.Errorf("%v %v", removed, left)
	}
}
