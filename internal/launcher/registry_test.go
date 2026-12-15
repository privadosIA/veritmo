package launcher

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsRegistersTheEntryOfTheListOfApps(t *testing.T) {
	_, dir := home(t, false)
	var scripts []string
	run := func(name string, args ...string) ([]byte, error) {
		scripts = append(scripts, args[len(args)-1])
		return []byte(""), nil
	}
	res := Install(Options{System: "windows", Dir: dir, Binary: `C:\Program Files\it's\veritmo.exe`, Version: "v0.1.0", SizeBytes: 5 << 20, Run: run})
	if len(res.Failed) != 0 || res.Registry != UninstallKey {
		t.Fatalf("%+v", res)
	}
	var reg string
	for _, s := range scripts {
		if strings.Contains(s, "New-Item") {
			reg = s
		}
	}
	for _, want := range []string{
		`$k = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Veritmo'`,
		`DisplayName = 'Veritmo'`, `DisplayVersion = 'v0.1.0'`,
		`UninstallString = '"C:\Program Files\it''s\veritmo.exe" setup --uninstall --dir "` + strings.ReplaceAll(dir, "'", "''") + `"'`,
		`InstallLocation = '` + strings.ReplaceAll(dir, "'", "''") + `'`,
		`veritmo.ico'`, "NoModify -Value 1", "NoRepair -Value 1", "EstimatedSize -Value 5120",
	} {
		if !strings.Contains(reg, want) {
			t.Errorf("missing %q in\n%s", want, reg)
		}
	}
	if strings.Contains(reg, "HKLM") {
		t.Error("only the hive of the user: no administrator rights")
	}
}

func TestTheEntryOfTheListOfAppsCanFailWithoutLosingTheShortcuts(t *testing.T) {
	_, dir := home(t, false)
	run := func(name string, args ...string) ([]byte, error) {
		if strings.Contains(args[len(args)-1], "New-Item") {
			return nil, errors.New("access denied")
		}
		return []byte(""), nil
	}
	res := Install(Options{System: "windows", Dir: dir, Binary: "v", Run: run})
	if res.Registry != "" || len(res.Failed) != 1 || !strings.Contains(res.Failed[0].Reason, "access denied") {
		t.Errorf("%+v", res)
	}
}

func TestOnlyWindowsHasAnEntryAndOnlyOneKeyIsEverRemoved(t *testing.T) {
	called := 0
	run := func(string, ...string) ([]byte, error) { called++; return nil, nil }
	for _, system := range []string{"darwin", "linux"} {
		if err := RegisterUninstall(Options{System: system, Run: run}, "i"); err != nil {
			t.Error(err)
		}
		if err := UnregisterUninstall(Options{System: system, Run: run}); err != nil {
			t.Error(err)
		}
	}
	if called != 0 {
		t.Error("nothing is run outside Windows")
	}
	var script string
	if err := UnregisterUninstall(Options{System: "windows", Run: func(_ string, args ...string) ([]byte, error) { script = args[len(args)-1]; return nil, nil }}); err != nil {
		t.Fatal(err)
	}
	if want := `Remove-Item -LiteralPath 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Veritmo' -Recurse -Force -ErrorAction SilentlyContinue`; script != want {
		t.Errorf("only that key, and not an error when it is gone: %s", script)
	}
}

// The icon of Linux carries an action in its right-click menu that starts the uninstall; the first Exec= (the one of the icon itself) stays the opening.
func TestTheLinuxIconHasAnUninstallAction(t *testing.T) {
	h, dir := home(t, false)
	Install(Options{System: "linux", Dir: dir, Binary: "/opt/it's/veritmo", Home: h, Run: func(string, ...string) ([]byte, error) { return nil, errors.New("none") }})
	b, err := os.ReadFile(filepath.Join(h, ".local", "share", "applications", "veritmo.desktop"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"Actions=Uninstall;", "[Desktop Action Uninstall]", "Name[en]=Uninstall Veritmo", "Exec=" + desktopQuote("/opt/it's/veritmo") + " setup --uninstall --dir " + desktopQuote(dir)} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if i := strings.Index(got, "Exec="); !strings.HasPrefix(got[i:], `Exec="/opt/it's/veritmo" open --dir`) {
		t.Error("the main Exec= opens Veritmo")
	}
}
