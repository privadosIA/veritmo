package launcher

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func home(t *testing.T, withDesktop bool) (home, install string) {
	t.Helper()
	root := t.TempDir()
	home = filepath.Join(root, "home")
	install = filepath.Join(root, "install with 'quote'")
	for _, d := range []string{home, install} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if withDesktop {
		if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return home, install
}

func TestTheIconsAreRealImages(t *testing.T) {
	if p := asset("veritmo.png"); !bytes.HasPrefix(p, []byte("\x89PNG")) {
		t.Error("png")
	}
	if i := asset("veritmo.ico"); !bytes.HasPrefix(i, []byte{0, 0, 1, 0}) {
		t.Error("ico")
	}
	if c := asset("veritmo.icns"); !bytes.HasPrefix(c, []byte("icns")) {
		t.Error("icns")
	}
}

func TestMacGetsAnAppInApplicationsAndOnTheDesktop(t *testing.T) {
	h, dir := home(t, true)
	res := Install(Options{System: "darwin", Dir: dir, Binary: "/opt/ver itmo/it's veritmo", Home: h})
	if len(res.Failed) != 0 || len(res.Made) != 3 { // the app twice and the app that uninstalls
		t.Fatalf("%+v", res)
	}
	for _, app := range []string{filepath.Join(h, "Applications", "Veritmo.app"), filepath.Join(h, "Desktop", "Veritmo.app")} {
		for _, f := range []string{"Contents/Info.plist", "Contents/MacOS/Veritmo", "Contents/Resources/veritmo.icns"} {
			if _, err := os.Stat(filepath.Join(app, filepath.FromSlash(f))); err != nil {
				t.Errorf("%s: %v", app, err)
			}
		}
		script, _ := os.ReadFile(filepath.Join(app, "Contents", "MacOS", "Veritmo"))
		if !strings.Contains(string(script), `'/opt/ver itmo/it'\''s veritmo' open --dir`) {
			t.Errorf("a binary with a space and a quote is quoted: %s", script)
		}
		if runtime.GOOS != "windows" {
			if out, err := exec.Command("sh", "-n", filepath.Join(app, "Contents", "MacOS", "Veritmo")).CombinedOutput(); err != nil {
				t.Errorf("the script is valid sh: %v %s", err, out)
			}
		}
		plist, _ := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
		if !strings.Contains(string(plist), "<key>CFBundleIconFile</key><string>veritmo</string>") {
			t.Error("the plist names the icon")
		}
	}
	for _, e := range res.Made {
		want := "Contents/MacOS/Veritmo"
		if filepath.Base(e.Path) == UninstallApp {
			want = "Contents/MacOS/Uninstall"
		}
		if e.SHA256 == "" || e.Check != want {
			t.Errorf("each one can be recognised later: %+v", e)
		}
	}
}

// macOS has no list of installed apps with an Uninstall button: a second app, in Applications only, opens the removal of the install.
func TestMacGetsAnAppThatUninstalls(t *testing.T) {
	h, dir := home(t, true)
	res := Install(Options{System: "darwin", Dir: dir, Binary: "/opt/it's/veritmo", Home: h})
	un := filepath.Join(h, "Applications", UninstallApp)
	found := false
	for _, e := range res.Made {
		found = found || e.Path == un
		if e.Path == filepath.Join(h, "Desktop", UninstallApp) {
			t.Error("the app that uninstalls is not left on the desktop")
		}
	}
	if !found {
		t.Fatalf("%+v", res)
	}
	script, err := os.ReadFile(filepath.Join(un, "Contents", "MacOS", "Uninstall"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), `'/opt/it'\''s/veritmo' setup --uninstall --dir `) {
		t.Errorf("it runs the uninstall of this install: %s", script)
	}
	if out, err := exec.Command("sh", "-n", filepath.Join(un, "Contents", "MacOS", "Uninstall")).CombinedOutput(); err != nil {
		t.Errorf("the script is valid sh: %v %s", err, out)
	}
	plist, _ := os.ReadFile(filepath.Join(un, "Contents", "Info.plist"))
	for _, want := range []string{"<key>CFBundleDisplayName</key><string>Desinstalar Veritmo</string>", "local.veritmo.uninstaller", "<key>CFBundleExecutable</key><string>Uninstall</string>"} {
		if !strings.Contains(string(plist), want) {
			t.Errorf("missing %q in the plist", want)
		}
	}
	// it goes with the rest of the icons, only if it is still what was written
	removed, left := Remove(dir, res.Made)
	if len(left) != 0 || len(removed) != len(res.Made) {
		t.Errorf("removed %v left %v", removed, left)
	}
	if _, err := os.Stat(un); err == nil {
		t.Error("the app that uninstalls is removed with the install")
	}
}

func TestWithoutADesktopFolderMacOnlyGetsTheApplicationsOne(t *testing.T) {
	h, dir := home(t, false)
	res := Install(Options{System: "darwin", Dir: dir, Binary: "/x/veritmo", Home: h})
	if len(res.Failed) != 0 || len(res.Made) != 2 || !strings.HasSuffix(res.Made[0].Path, filepath.Join("Applications", "Veritmo.app")) { // it and the app that uninstalls
		t.Errorf("%+v", res)
	}
}

func TestAnUnwritableFolderIsAFailureAndTheOtherIconIsStillMade(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions are not enforced here")
	}
	h, dir := home(t, true)
	if err := os.Chmod(filepath.Join(h, "Desktop"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(h, "Desktop"), 0o755) })
	res := Install(Options{System: "darwin", Dir: dir, Binary: "/x/veritmo", Home: h})
	if len(res.Made) != 2 || len(res.Failed) != 1 || !strings.Contains(res.Failed[0].Path, "Desktop") {
		t.Errorf("the desktop is named as the one that failed: %+v", res)
	}
}

func TestLinuxGetsAMenuEntryAndADesktopOneThatIsTrusted(t *testing.T) {
	h, dir := home(t, true)
	var calls []string
	run := func(name string, args ...string) ([]byte, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		if name == "xdg-user-dir" {
			return []byte(filepath.Join(h, "Desktop") + "\n"), nil
		}
		return nil, nil
	}
	res := Install(Options{System: "linux", Dir: dir, Binary: `/opt/my "veritmo"`, Home: h, Run: run})
	if len(res.Failed) != 0 || len(res.Made) != 3 { // the folder of icons and two entries
		t.Fatalf("%+v", res)
	}
	menu := filepath.Join(h, ".local", "share", "applications", "veritmo.desktop")
	b, err := os.ReadFile(menu)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Name=Veritmo", `Exec="/opt/my \"veritmo\"" open --dir "`, "Icon=" + filepath.Join(dir, Folder, "veritmo.png"), "Terminal=false"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %q in\n%s", want, b)
		}
	}
	if _, err := os.Stat(filepath.Join(h, "Desktop", "veritmo.desktop")); err != nil {
		t.Error("the desktop one")
	}
	if _, err := os.Stat(filepath.Join(dir, Folder, "veritmo.png")); err != nil {
		t.Error("the icon is in the install folder")
	}
	trusted := 0
	for _, c := range calls {
		if strings.HasPrefix(c, "gio set") {
			trusted++
			if !strings.Contains(c, filepath.Join("Desktop", "veritmo.desktop")) {
				t.Errorf("only the desktop copy is marked: %s", c)
			}
		}
	}
	if trusted != 1 {
		t.Errorf("gio calls: %v", calls)
	}
}

func TestLinuxWithoutADesktopStillGetsTheMenuEntryAndNoFailure(t *testing.T) {
	h, dir := home(t, false)
	run := func(name string, args ...string) ([]byte, error) { return nil, errors.New("no such program") }
	res := Install(Options{System: "linux", Dir: dir, Binary: "/x/veritmo", Home: h, Run: run})
	if len(res.Failed) != 0 || len(res.Made) != 2 {
		t.Errorf("a server with no desktop is not a failure: %+v", res)
	}
}

func TestWindowsMakesShortcutsWithPowerShellAndReportsWhatItDid(t *testing.T) {
	_, dir := home(t, false)
	desktop, start := filepath.Join(t.TempDir(), "Desktop", "Veritmo.lnk"), filepath.Join(t.TempDir(), "Programs", "Veritmo.lnk")
	for _, p := range []string{desktop, start} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("lnk"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var script string
	run := func(name string, args ...string) ([]byte, error) {
		if name != "powershell" || args[len(args)-2] != "-Command" {
			t.Errorf("%s %v", name, args)
		}
		if strings.Contains(args[len(args)-1], "CreateShortcut") { // the other call is the entry of the list of apps (registry_test.go)
			script = args[len(args)-1]
		}
		return []byte(desktop + "\r\n" + start + "\r\n"), nil
	}
	res := Install(Options{System: "windows", Dir: dir, Binary: `C:\Program Files\it's\veritmo.exe`, Home: "C:\\Users\\x", Run: run})
	if len(res.Failed) != 0 || len(res.Made) != 3 {
		t.Fatalf("%+v", res)
	}
	for _, want := range []string{`$s.TargetPath = 'C:\Program Files\it''s\veritmo.exe'`, `'open --dir "' + '`, ".IconLocation = '", `veritmo.ico,0'`, "$s.WindowStyle = 7", "GetFolderPath('Desktop')", "GetFolderPath('Programs')"} {
		if !strings.Contains(script, want) {
			t.Errorf("missing %q in\n%s", want, script)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, Folder, "veritmo.ico")); err != nil {
		t.Error("the icon is in the install folder")
	}
	res = Install(Options{System: "windows", Dir: dir, Binary: "v", Run: func(string, ...string) ([]byte, error) {
		return []byte("ERROR C:\\x\\Veritmo.lnk access denied\r\n"), nil
	}})
	if len(res.Failed) != 1 || !strings.Contains(res.Failed[0].Reason, "access denied") {
		t.Errorf("%+v", res)
	}
	res = Install(Options{System: "windows", Dir: dir, Binary: "v", Run: func(string, ...string) ([]byte, error) { return nil, errors.New("not found") }})
	if len(res.Failed) != 1 || !strings.Contains(res.Failed[0].Reason, "PowerShell") {
		t.Errorf("%+v", res)
	}
}

// The icon disappears with the install: what the launcher wrote goes, what the person put in its place or anything else does not.
func TestRemovingTakesAwayWhatWasWrittenAndOnlyThat(t *testing.T) {
	h, dir := home(t, true)
	res := Install(Options{System: "linux", Dir: dir, Binary: "/x/veritmo", Home: h, Run: func(n string, a ...string) ([]byte, error) {
		if n == "xdg-user-dir" {
			return []byte(filepath.Join(h, "Desktop")), nil
		}
		return nil, nil
	}})
	menu := filepath.Join(h, ".local", "share", "applications", "veritmo.desktop")
	desktop := filepath.Join(h, "Desktop", "veritmo.desktop")
	// the person replaced the one of the desktop with their own
	if err := os.WriteFile(desktop, []byte("[Desktop Entry]\nName=Mine\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// and there is something else around that is not recorded
	other := filepath.Join(h, "Desktop", "other.txt")
	_ = os.WriteFile(other, []byte("x"), 0o644)
	removed, left := Remove(dir, res.Made)
	if _, err := os.Stat(menu); err == nil {
		t.Error("the menu entry goes")
	}
	if _, err := os.Stat(filepath.Join(dir, Folder)); err == nil {
		t.Error("the folder of icons goes")
	}
	if _, err := os.Stat(desktop); err != nil {
		t.Error("the file the person put in its place stays")
	}
	if _, err := os.Stat(other); err != nil {
		t.Error("and anything else")
	}
	if len(removed) != 2 || len(left) != 1 || !strings.Contains(left[0].Reason, "changed") {
		t.Errorf("the one that was changed is said: removed %v left %v", removed, left)
	}
	// nothing is removed twice, nothing fails when it is already gone
	if r, l := Remove(dir, res.Made); len(r) != 0 || len(l) != 1 {
		t.Errorf("%v %v", r, l)
	}
}

func TestRemovingRefusesWhatTheLauncherDoesNotWrite(t *testing.T) {
	h, dir := home(t, false)
	victim := filepath.Join(h, "Documents")
	_ = os.MkdirAll(victim, 0o755)
	otherLauncher := filepath.Join(h, Folder) // a folder called like ours, but not in the install folder
	_ = os.MkdirAll(otherLauncher, 0o755)
	_, left := Remove(dir, []Entry{{Path: victim, Check: "-"}, {Path: otherLauncher, Check: "-"}, {Path: "relative/Veritmo.app", Check: "-"}})
	if len(left) != 3 {
		t.Errorf("%v", left)
	}
	for _, p := range []string{victim, otherLauncher} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s was removed", p)
		}
	}
}

// The setup says "macos" (the name of the packages) where Go says "darwin": both make the app. It said "icons are not made for macos" on a Mac.
func TestMacOSAndDarwinAreTheSameSystem(t *testing.T) {
	for _, system := range []string{"macos", "darwin"} {
		h, dir := home(t, true)
		res := Install(Options{System: system, Dir: dir, Binary: "/x/veritmo", Home: h})
		if len(res.Failed) != 0 || len(res.Made) != 3 {
			t.Errorf("%s: %+v", system, res)
		}
	}
	if res := Install(Options{System: "plan9", Dir: t.TempDir(), Binary: "/x/veritmo", Home: t.TempDir()}); len(res.Failed) != 1 || len(res.Made) != 0 {
		t.Errorf("a system it does not know says so: %+v", res)
	}
}

// What the app that uninstalls runs is the program of the install with `setup --uninstall --dir <folder>`: a stub program records what it is given.
func TestTheAppThatUninstallsRunsTheUninstallOfItsFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a sh script")
	}
	h, dir := home(t, false)
	log := filepath.Join(t.TempDir(), "args.txt")
	stub := filepath.Join(t.TempDir(), "veritmo stub")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nfor a in \"$@\"; do echo \"$a\" >> "+shellQuote(log)+"; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	Install(Options{System: "darwin", Dir: dir, Binary: stub, Home: h})
	if out, err := exec.Command("sh", filepath.Join(h, "Applications", UninstallApp, "Contents", "MacOS", "Uninstall")).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	b, _ := os.ReadFile(log)
	if got := strings.Fields(strings.ReplaceAll(string(b), "\n", " ")); len(got) < 4 || got[0] != "setup" || got[1] != "--uninstall" || got[2] != "--dir" || !strings.HasSuffix(strings.Join(got[3:], " "), strings.Fields(filepath.Base(dir))[len(strings.Fields(filepath.Base(dir)))-1]) {
		t.Errorf("what the stub was given: %q", b)
	}
}
