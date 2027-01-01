package setup

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"veritmo/internal/launcher"
)

// a setup server of an install folder with a record, whose icons are the real ones of Linux in a temporary home with a desktop
func iconServer(t *testing.T) (s *Server, h http.Handler, dir, home string, made *int) {
	t.Helper()
	dir = installFolder(t, twoFiles, twoItems)
	home = filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	n := 0
	made = &n
	f := &fakeEnv{mach: nvidia8GB, dir: dir, free: 500 * gb}
	deps := f.deps(t)
	deps.Launcher = func(d string) launcher.Result {
		n++
		return launcher.Install(launcher.Options{System: "linux", Dir: d, Binary: "/x/veritmo", Home: home, Run: func(name string, args ...string) ([]byte, error) {
			if name == "xdg-user-dir" {
				return []byte(filepath.Join(home, "Desktop")), nil
			}
			return nil, nil
		}})
	}
	var err error
	if s, err = New(deps); err != nil {
		t.Fatal(err)
	}
	return s, s.Handler(), dir, home, made
}

func has(t *testing.T, path string) bool {
	t.Helper()
	_, err := os.Lstat(path)
	return err == nil
}

func TestTheIconIsLeftWhenTheInstallEndsAndItIsNotMadeTwice(t *testing.T) {
	s, h, dir, home, made := iconServer(t)
	call(h, s, "POST", "/setup/api/install", Choices{Dir: dir, Features: []string{"pictures.sd15"}})
	waitState(t, h, s, "done")
	var fin struct {
		Launcher LauncherAnswer `json:"launcher"`
	}
	decode(t, call(h, s, "POST", "/setup/api/finish", nil), &fin)
	menu, desk := filepath.Join(home, ".local", "share", "applications", "veritmo.desktop"), filepath.Join(home, "Desktop", "veritmo.desktop")
	if len(fin.Launcher.Icons) != 2 || len(fin.Launcher.Failed) != 0 || !has(t, menu) || !has(t, desk) {
		t.Fatalf("the menu and the desktop: %+v", fin.Launcher)
	}
	rec, _ := LoadRecord(dir)
	if len(rec.Launchers) != 3 { // the two and the folder of icons
		t.Errorf("they are recorded, so that the uninstall can find them: %+v", rec.Launchers)
	}
	var m ManageState
	decode(t, call(h, s, "GET", "/setup/api/manage", nil), &m)
	if len(m.Icons) != 2 {
		t.Errorf("the management screen knows where they are: %v", m.Icons)
	}
	call(h, s, "POST", "/setup/api/finish", nil)
	if *made != 1 {
		t.Errorf("a second finish does not make them again: %d", *made)
	}
}

func TestOpeningFromTheManagementScreenMakesTheIconIfItIsMissing(t *testing.T) {
	s, h, dir, home, made := iconServer(t)
	serverAnswering(t)
	call(h, s, "POST", "/setup/api/manage/open", map[string]string{})
	if *made != 1 || !has(t, filepath.Join(home, "Desktop", "veritmo.desktop")) {
		t.Fatalf("an install from before the icons gets it with Open Veritmo: %d", *made)
	}
	call(h, s, "POST", "/setup/api/manage/open", map[string]string{})
	if *made != 1 {
		t.Errorf("and only once: %d", *made)
	}
	if err := os.Remove(filepath.Join(home, "Desktop", "veritmo.desktop")); err != nil {
		t.Fatal(err)
	}
	call(h, s, "POST", "/setup/api/manage/open", map[string]string{})
	if *made != 2 || !has(t, filepath.Join(home, "Desktop", "veritmo.desktop")) {
		t.Errorf("the person deleted the one on the desktop: it comes back: %d", *made)
	}
	rec, _ := LoadRecord(dir)
	if len(rec.Launchers) != 3 {
		t.Errorf("without listing anything twice: %+v", rec.Launchers)
	}
	var ans struct {
		Launcher LauncherAnswer `json:"launcher"`
	}
	decode(t, call(h, s, "POST", "/setup/api/manage/launcher", map[string]string{}), &ans)
	if *made != 3 || len(ans.Launcher.Icons) != 2 {
		t.Errorf("the button makes them again whatever is there: %d %+v", *made, ans)
	}
}

func TestWithoutAnIconMakerTheSetupSaysSoAndMakesNone(t *testing.T) {
	s, h, _ := manageServer(t, twoFiles, twoItems)
	if w := call(h, s, "POST", "/setup/api/manage/launcher", map[string]string{}); w.Code != http.StatusNotImplemented {
		t.Errorf("%d", w.Code)
	}
}

// The icon disappears when Veritmo does: planning shows it and touches nothing, removing everything takes it, removing one item does not.
func TestTheIconDisappearsWithAnUninstallOfEverything(t *testing.T) {
	s, h, dir, home, _ := iconServer(t)
	serverAnswering(t)
	call(h, s, "POST", "/setup/api/manage/open", map[string]string{})
	menu, desk := filepath.Join(home, ".local", "share", "applications", "veritmo.desktop"), filepath.Join(home, "Desktop", "veritmo.desktop")

	one, err := PlanRemoval(dir, []string{"archive/sd/metal"})
	if err != nil || len(one.Icons) != 0 {
		t.Fatalf("one item is not the uninstall: %+v %v", one, err)
	}
	if err := Remove(context.Background(), dir, one, false); err != nil {
		t.Fatal(err)
	}
	if !has(t, menu) || !has(t, desk) {
		t.Fatal("removing one item leaves the icon: Veritmo is still there")
	}

	plan, err := PlanRemoval(dir, nil)
	if err != nil || !plan.Everything || len(plan.Icons) != 2 {
		t.Fatalf("the plan says which icons go: %+v %v", plan, err)
	}
	if !has(t, menu) || !has(t, desk) || !has(t, filepath.Join(dir, launcher.Folder)) {
		t.Fatal("planning deletes nothing")
	}
	for _, d := range plan.Data {
		if strings.HasPrefix(d.Path, launcher.Folder) {
			t.Errorf("the folder of icons is not the person's data: %+v", d)
		}
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if has(t, menu) || has(t, desk) || has(t, filepath.Join(dir, launcher.Folder)) {
		t.Errorf("the icons are gone: %v %v %v", has(t, menu), has(t, desk), has(t, filepath.Join(dir, launcher.Folder)))
	}
}

func TestAnIconThePersonChangedStaysAndTheUninstallSaysSo(t *testing.T) {
	s, h, dir, home, _ := iconServer(t)
	serverAnswering(t)
	call(h, s, "POST", "/setup/api/manage/open", map[string]string{})
	desk := filepath.Join(home, "Desktop", "veritmo.desktop")
	if err := os.WriteFile(desk, []byte("[Desktop Entry]\nName=My own\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	plan, _ := PlanRemoval(dir, nil)
	if len(plan.Icons) != 1 {
		t.Errorf("only the one that is still ours goes: %v", plan.Icons)
	}
	said := false
	for _, k := range plan.Kept {
		said = said || (k.Path == desk && strings.Contains(k.Why, "changed"))
	}
	if !said {
		t.Errorf("it says why it stays: %+v", plan.Kept)
	}
	if err := Remove(context.Background(), dir, plan, false); err != nil {
		t.Fatal(err)
	}
	if !has(t, desk) {
		t.Error("the file of the person is still there")
	}
}

// An icon the person edited may still open this folder: the sweep for icons nothing lists must not take what was just reported as left.
func TestAnIconThePersonEditedIsNotSweptAway(t *testing.T) {
	s, h, dir, home, _ := iconServer(t)
	serverAnswering(t)
	old := sweepIcons
	sweepIcons = func(d string, keep []string) ([]string, []launcher.Left) { // the real sweep, over the test's home
		return launcher.Sweep(launcher.Options{System: "linux", Dir: d, Home: home, Keep: keep, Run: func(string, ...string) ([]byte, error) { return nil, nil }})
	}
	t.Cleanup(func() { sweepIcons = old })
	call(h, s, "POST", "/setup/api/manage/open", map[string]string{})
	desk := filepath.Join(home, "Desktop", "veritmo.desktop")
	made, err := os.ReadFile(desk)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(desk, append(made, []byte("# mine now\n")...), 0o755); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanRemoval(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	left, err := RemoveReport(context.Background(), dir, plan, false)
	if err != nil {
		t.Fatal(err)
	}
	if !has(t, desk) {
		t.Errorf("the edited icon was reported as left and deleted all the same: %+v", left)
	}
	if len(left) != 1 || left[0].Path != desk {
		t.Errorf("it is listed once as left: %+v", left)
	}
}

func TestOpenProductNeedsAnInstallAndDoesNotStartASecondServer(t *testing.T) {
	if _, _, err := OpenProduct(context.Background(), t.TempDir(), "linux", "/x/veritmo"); !errors.Is(err, ErrNoRecord) {
		t.Errorf("a folder with no install: %v", err)
	}
	dir := installFolder(t, twoFiles, twoItems)
	serverAnswering(t)
	url, started, err := OpenProduct(context.Background(), dir, "linux", "/does/not/exist")
	if err != nil || started || url != "http://127.0.0.1:4666/" {
		t.Errorf("a server answers: it is used, nothing is started: %q %v %v", url, started, err)
	}
}

// What the person is told once it is installed: the address, the folder, the script that starts it and the log, for when there is no icon.
func TestTheSetupSaysWhereEverythingIs(t *testing.T) {
	s, h, dir, _, _ := iconServer(t)
	script, _ := StartScript(runtime.GOOS, dir, "", false)
	log := filepath.Join(dir, "veritmo.log")
	var m ManageState
	decode(t, call(h, s, "GET", "/setup/api/manage", nil), &m)
	if m.Where.URL != "http://127.0.0.1:4666/" || m.Where.Dir != dir || m.Where.StartScript != "" || m.Where.Log != "" {
		t.Errorf("what is not there is not promised: %+v", m.Where)
	}
	for _, f := range []string{script, "veritmo.log"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m = ManageState{}
	decode(t, call(h, s, "GET", "/setup/api/manage", nil), &m)
	if m.Where.StartScript != filepath.Join(dir, script) || m.Where.Log != log {
		t.Errorf("the script that starts it and the log are named: %+v", m.Where)
	}
	call(h, s, "POST", "/setup/api/install", Choices{Dir: dir, Features: []string{"pictures.sd15"}})
	waitState(t, h, s, "done")
	var fin struct {
		Where WhereInfo `json:"where"`
	}
	decode(t, call(h, s, "POST", "/setup/api/finish", nil), &fin)
	if fin.Where.URL == "" || fin.Where.Dir != dir || fin.Where.StartScript == "" {
		t.Errorf("the end of the install says it too: %+v", fin.Where)
	}
}
