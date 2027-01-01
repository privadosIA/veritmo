package setup

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func free(f uint64) func(string) (uint64, uint64, error) {
	return func(string) (uint64, uint64, error) { return f, f * 2, nil }
}

func codes(l Location) string {
	var out []string
	for _, p := range l.Problems {
		out = append(out, p.Code+":"+p.Severity)
	}
	return strings.Join(out, ",")
}

func TestAFolderThatIsFineHasNoProblems(t *testing.T) {
	home := t.TempDir()
	l := CheckLocation(filepath.Join(home, "Veritmo"), 10<<30, LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(100 << 30)})
	if len(l.Problems) != 0 || !l.Writable || l.Exists || l.Free != 100<<30 || l.Need != 10<<30 {
		t.Errorf("%+v", l)
	}
	if _, err := os.Stat(filepath.Join(home, "Veritmo")); err == nil {
		t.Error("looking at a folder does not create it")
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 {
		t.Errorf("nor writes anything beside it: %v", entries)
	}
}

func TestTheFoldersThatAreNotAPlaceForAProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("this test simulates another system with POSIX paths, which Windows reads as relative; it runs on Linux and macOS")
	}
	home := t.TempDir()
	c := LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(100 << 30)}
	for dir, want := range map[string]string{
		"":                               "empty:error",
		"Veritmo":                        "relative:error",
		"/":                              "root:error",
		home:                             "home:error",
		filepath.Join(home, "Documents"): "system:error",
		filepath.Join(home, "Descargas"): "system:error",
		filepath.Join(home, "Desktop"):   "system:error",
		"/usr/local/veritmo":             "system:error",
		"/System/Library/x":              "system:error",
	} {
		if got := codes(CheckLocation(dir, 1, c)); !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want %q", dir, got, want)
		}
	}
	// a folder inside Documents is fine: it is the person's own choice, and it is not the folder of the documents
	if got := codes(CheckLocation(filepath.Join(home, "Documents", "Veritmo"), 1, c)); got != "" {
		t.Errorf("%q", got)
	}
}

func TestAnUninstallWithDataWouldDeleteEverythingInAFolderSoAFolderWithThingsIsWarnedAbout(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "stuff")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("x"), 0o644)
	l := CheckLocation(dir, 1, LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(1 << 30)})
	if codes(l) != "not-empty:warn" || l.Empty || !l.Exists {
		t.Errorf("%q %+v", codes(l), l)
	}
	empty := filepath.Join(home, "empty")
	_ = os.MkdirAll(empty, 0o755)
	if l := CheckLocation(empty, 1, LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(1 << 30)}); len(l.Problems) != 0 || !l.Empty {
		t.Errorf("an empty folder is the best case: %+v", l)
	}
	// one that already has Veritmo says so, and is not a warning about mixing
	inst := installFolder(t, twoFiles, twoItems)
	if got := codes(CheckLocation(inst, 1, LocationCheck{GOOS: "linux", Home: t.TempDir(), FreeDisk: free(1 << 30)})); got != "has-install:info" {
		t.Errorf("%q", got)
	}
}

func TestAFolderThatHoldsOnlyTheLinkOfTheModelsTheScriptLeftIsNotWarnedAbout(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "veritmo")
	_ = os.MkdirAll(dir, 0o755)
	if err := os.Symlink(filepath.Join(home, "shared"), filepath.Join(dir, "models")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	c := LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(1 << 30)}
	if got := codes(CheckLocation(dir, 1, c)); got != "" {
		t.Errorf("the link the script made is Veritmo's own: %q", got)
	}
	_ = os.WriteFile(filepath.Join(dir, "mine.txt"), []byte("x"), 0o644)
	if got := codes(CheckLocation(dir, 1, c)); got != "not-empty:warn" {
		t.Errorf("anything else in it is the person's: %q", got)
	}
}

func TestSpaceIsErrorWhenItDoesNotFitAndWarningWhenItIsTight(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "V")
	for need, want := range map[uint64]string{150 << 30: "no-space:error", 95 << 30: "tight:warn", 50 << 30: "", 10 << 30: "", 0: ""} {
		if got := codes(CheckLocation(dir, need, LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(100 << 30)})); got != want {
			t.Errorf("need %d GB: %q, want %q", need>>30, got, want)
		}
	}
	// the space is read where the folder will be, on the nearest folder that exists
	var asked string
	CheckLocation(filepath.Join(home, "a", "b", "c"), 1, LocationCheck{GOOS: "linux", Home: home, FreeDisk: func(p string) (uint64, uint64, error) { asked = p; return 1 << 40, 1 << 40, nil }})
	if asked != home {
		t.Errorf("asked %q, want %q", asked, home)
	}
}

func TestAFolderTheSystemWillNotLetThePersonWriteInIsAnError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	home := t.TempDir()
	ro := filepath.Join(home, "ro")
	_ = os.MkdirAll(ro, 0o755)
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o755) })
	for _, dir := range []string{ro, filepath.Join(ro, "Veritmo")} {
		l := CheckLocation(dir, 1, LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(1 << 30)})
		if l.Writable || !strings.Contains(codes(l), "not-writable:error") {
			t.Errorf("%s: %q", dir, codes(l))
		}
	}
}

func TestAFolderInACloudSyncedPlaceIsWarnedAbout(t *testing.T) {
	home := t.TempDir()
	for _, p := range []string{"Library/Mobile Documents/com~apple~CloudDocs/V", "OneDrive/V", "Dropbox/V"} {
		l := CheckLocation(filepath.Join(home, p), 1, LocationCheck{GOOS: "linux", Home: home, FreeDisk: free(1 << 30)})
		if !strings.Contains(codes(l), "synced:warn") {
			t.Errorf("%s: %q", p, codes(l))
		}
	}
}

func TestPickingAFolderThatHoldsThingsProposesAFolderInsideIt(t *testing.T) {
	empty := t.TempDir()
	if d, ap := PickFolder(empty); d != empty || ap {
		t.Errorf("an empty one is used as it is: %q %v", d, ap)
	}
	if d, ap := PickFolder(filepath.Join(empty, "new")); d != filepath.Join(empty, "new") || ap {
		t.Errorf("one that does not exist yet: %q %v", d, ap)
	}
	full := t.TempDir()
	_ = os.WriteFile(filepath.Join(full, "a.txt"), []byte("x"), 0o644)
	if d, ap := PickFolder(full); d != filepath.Join(full, "Veritmo") || !ap {
		t.Errorf("one with things: %q %v", d, ap)
	}
	inst := installFolder(t, twoFiles, twoItems)
	if d, ap := PickFolder(inst); d != inst || ap {
		t.Errorf("an install of Veritmo is picked to be managed: %q %v", d, ap)
	}
}

func TestVolumesOfEachSystem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("this test simulates another system with POSIX paths, which Windows reads as relative; it runs on Linux and macOS")
	}
	// macOS: /Volumes has the boot volume as a link to /, and the disks of the person
	vols := t.TempDir()
	_ = os.Symlink("/", filepath.Join(vols, "Macintosh HD"))
	_ = os.MkdirAll(filepath.Join(vols, "Disco externo"), 0o755)
	_ = os.MkdirAll(filepath.Join(vols, ".hidden"), 0o755)
	f := func(p string) (uint64, uint64, error) {
		if strings.Contains(p, "externo") {
			return 900 << 30, 1000 << 30, nil
		}
		return 50 << 30, 500 << 30, nil
	}
	got := Volumes(VolumeSource{GOOS: "macos", Home: "/Users/x", VolumesDir: vols, FreeDisk: f})
	if len(got) != 2 || !got[0].Boot || got[0].Name != "Macintosh HD" || got[0].Suggest != "/Users/x/Veritmo" || got[1].Name != "Disco externo" || got[1].Suggest != filepath.Join(vols, "Disco externo", "Veritmo") {
		t.Errorf("the system disk first, named as the system names it, and the external one with its own folder: %+v", got)
	}
	// Linux: only real disks, not /boot or the snaps
	mounts := filepath.Join(t.TempDir(), "mounts")
	_ = os.WriteFile(mounts, []byte("/dev/sda2 / ext4 rw 0 0\n/dev/sda1 /boot/efi vfat rw 0 0\n/dev/sdb1 /media/ana/DATOS ntfs rw 0 0\n/dev/loop0 /snap/core/1 squashfs ro 0 0\ntmpfs /run/user/1000 tmpfs rw 0 0\n/dev/sdc1 /mnt/disco\\040grande ext4 rw 0 0\n"), 0o644)
	lin := Volumes(VolumeSource{GOOS: "linux", Home: "/home/ana", MountsFile: mounts, FreeDisk: f})
	names := []string{}
	for _, v := range lin {
		names = append(names, v.Name)
	}
	if len(lin) != 3 || !lin[0].Boot || lin[0].Suggest != "/home/ana/Veritmo" || strings.Join(names[1:], ",") != "disco grande,DATOS" && strings.Join(names[1:], ",") != "DATOS,disco grande" {
		t.Errorf("%v %+v", names, lin)
	}
	// Windows: the letters that exist, C: first
	win := Volumes(VolumeSource{GOOS: "windows", Home: `C:\Users\ana`, SystemDrive: "C:", FreeDisk: f, Exists: func(p string) bool { return p == `C:\` || p == `D:\` || p == `E:\` }})
	if len(win) != 3 || win[0].Name != "C:" || !win[0].Boot || win[1].Suggest != win[1].Path+"Veritmo" {
		t.Errorf("%+v", win)
	}
	// a disk that cannot be read is left out
	if n := len(Volumes(VolumeSource{GOOS: "windows", SystemDrive: "C:", Exists: func(string) bool { return true }, FreeDisk: func(string) (uint64, uint64, error) { return 0, 0, os.ErrNotExist }})); n != 0 {
		t.Errorf("%d", n)
	}
}

func TestTheDialogOfEachSystem(t *testing.T) {
	none := func(string) (string, error) { return "", os.ErrNotExist }
	if name, args, ok := browseCommand("darwin", `/Users/x/it's "d"`, none); !ok || name != "osascript" || !strings.Contains(args[1], `default location POSIX file "/Users/x/it's \"d\""`) {
		t.Errorf("%s %v", name, args)
	}
	if name, _, ok := browseCommand("windows", "", none); !ok || name != "powershell" {
		t.Error("windows")
	}
	if _, _, ok := browseCommand("linux", "", none); ok {
		t.Error("a Linux without zenity or kdialog has no dialog, and says so (the button is not shown)")
	}
	only := func(w string) func(string) (string, error) {
		return func(n string) (string, error) {
			if n == w {
				return "/usr/bin/" + n, nil
			}
			return "", os.ErrNotExist
		}
	}
	if name, args, ok := browseCommand("linux", "/home/x", only("zenity")); !ok || name != "/usr/bin/zenity" || !strings.Contains(strings.Join(args, " "), "--filename=/home/x/") {
		t.Errorf("%s %v", name, args)
	}
	if name, _, ok := browseCommand("linux", "", only("kdialog")); !ok || name != "/usr/bin/kdialog" {
		t.Error("kdialog")
	}
}

func TestTheAPIGivesTheDisksTheCheckOfAFolderAndThePickedOne(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, dir: t.TempDir(), free: 80 * gb}
	deps := f.deps(t)
	deps.Volumes = func() []Volume {
		return []Volume{{Name: "Este Mac", Path: "/Users/x", Suggest: "/Users/x/Veritmo", Free: 80 * gb, Total: 500 * gb, Boot: true}}
	}
	home := t.TempDir()
	full := filepath.Join(home, "full")
	_ = os.MkdirAll(full, 0o755)
	_ = os.WriteFile(filepath.Join(full, "a"), []byte("x"), 0o644)
	picks := []string{full, "", home + "/new"}
	deps.Browse = func(ctx context.Context, start string) (string, error) {
		p := picks[0]
		picks = picks[1:]
		return p, nil
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()

	var v struct {
		Volumes   []Volume `json:"volumes"`
		CanBrowse bool     `json:"can_browse"`
	}
	decode(t, call(h, s, "GET", "/setup/api/volumes", nil), &v)
	if len(v.Volumes) != 1 || v.Volumes[0].Suggest != "/Users/x/Veritmo" || !v.CanBrowse {
		t.Errorf("%+v", v)
	}
	var l Location
	decode(t, call(h, s, "GET", "/setup/api/location?dir="+url.QueryEscape(filepath.Join(home, "V"))+"&need="+strconv.FormatUint(200*gb, 10), nil), &l)
	if !strings.Contains(codes(l), "no-space:error") || l.Need != 200*gb || l.Free != 80*gb {
		t.Errorf("the page can ask whether it fits: %q %+v", codes(l), l)
	}
	var b struct {
		Cancelled bool   `json:"cancelled"`
		Dir       string `json:"dir"`
		Appended  bool   `json:"appended"`
	}
	decode(t, call(h, s, "POST", "/setup/api/browse", map[string]string{"start": home}), &b)
	if b.Cancelled || b.Dir != filepath.Join(full, "Veritmo") || !b.Appended {
		t.Errorf("a folder with things gets a Veritmo folder inside: %+v", b)
	}
	b = struct {
		Cancelled bool   `json:"cancelled"`
		Dir       string `json:"dir"`
		Appended  bool   `json:"appended"`
	}{}
	decode(t, call(h, s, "POST", "/setup/api/browse", map[string]string{}), &b)
	if !b.Cancelled || b.Dir != "" {
		t.Errorf("cancelling the dialog picks nothing: %+v", b)
	}
	// without a dialog the page is told so and does not offer the button
	s2, h2, _ := manageServer(t, twoFiles, twoItems)
	if w := call(h2, s2, "POST", "/setup/api/browse", map[string]string{}); w.Code != http.StatusNotImplemented {
		t.Errorf("%d", w.Code)
	}
	var v2 struct {
		CanBrowse bool `json:"can_browse"`
	}
	decode(t, call(h2, s2, "GET", "/setup/api/volumes", nil), &v2)
	if v2.CanBrowse {
		t.Error("no dialog: no button")
	}
}

// The page lets the person say where: the disks with their free space, the box with a check as they type, and the dialog to pick a folder.
func TestThePageLetsThePersonChooseWhereToInstall(t *testing.T) {
	root := t.TempDir()
	f := &fakeEnv{mach: nvidia8GB, dir: filepath.Join(root, "Veritmo"), free: 500 * gb}
	deps := f.deps(t)
	deps.Volumes = func() []Volume {
		return []Volume{
			{Name: "Macintosh HD", Path: root, Suggest: filepath.Join(root, "Veritmo"), Free: 300 * gb, Total: 500 * gb, Boot: true},
			{Name: "Disco externo", Path: "/Volumes/ext", Suggest: filepath.Join(root, "ext", "Veritmo"), Free: 900 * gb, Total: 1000 * gb},
		}
	}
	full := filepath.Join(root, "full")
	_ = os.MkdirAll(full, 0o755)
	_ = os.WriteFile(filepath.Join(full, "a"), []byte("x"), 0o644)
	deps.Browse = func(ctx context.Context, start string) (string, error) { return full, nil }
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the first screen", `document.querySelector('#btn-continue') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the how screen", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the location panel with the disks", `document.querySelectorAll('button.vol').length == 2 ? 'yes' : ''`)
	if v := pg.eval(`document.querySelector('#volumes').innerText`); !strings.Contains(v, "Macintosh HD") || !strings.Contains(v, "disco del sistema") || !strings.Contains(v, "libres") || !strings.Contains(v, "Disco externo") {
		t.Errorf("the disks with their free space: %q", v)
	}
	pg.waitFor("a folder that is fine", `document.querySelector('#loc-ok') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#btn-browse') ? 'yes' : ''`) != "yes" {
		t.Error("the button to pick a folder, because this setup can")
	}
	if _, err := os.Stat(filepath.Join(root, "Veritmo")); err == nil {
		t.Fatal("looking at the folder wrote it")
	}

	// a folder that is no place for a program: said as it is typed, and the install is not possible
	pg.eval(`(() => { const i = document.querySelector('#dir'); i.value = '/usr/local/veritmo'; i.dispatchEvent(new Event('input')); })()`)
	pg.waitFor("the system folder said", `document.querySelector('.loc-system') ? 'yes' : ''`)
	if pg.eval(`String(document.querySelector('#btn-install').disabled)`) != "true" {
		t.Error("it cannot be installed there")
	}
	pg.eval(`(() => { const i = document.querySelector('#dir'); i.value = 'relative/path'; i.dispatchEvent(new Event('input')); })()`)
	pg.waitFor("the relative path said", `document.querySelector('.loc-relative') && !document.querySelector('.loc-system') ? 'yes' : ''`)

	// pick a disk: the box takes the folder proposed on it
	pg.click(`button.vol[data-suggest$="ext/Veritmo"]`)
	pg.waitFor("the disk chosen", `document.querySelector('#dir') && document.querySelector('#dir').value.endsWith('ext/Veritmo') ? 'yes' : ''`)
	pg.waitFor("the disk marked", `document.querySelector('button.vol.on') && document.querySelector('button.vol.on').innerText.indexOf('Disco externo') >= 0 ? 'yes' : ''`)

	// pick a folder with the dialog: one that holds things gets a Veritmo folder inside, and the person is told why
	pg.click("#btn-browse")
	pg.waitFor("the folder picked", `document.querySelector('#dir') && document.querySelector('#dir').value.endsWith('full/Veritmo') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelector('#location-status').innerText`); !strings.Contains(n, "subcarpeta «Veritmo»") {
		t.Errorf("it says why the folder is not the one picked: %q", n)
	}
	if pg.eval(`String(document.querySelector('#btn-install').disabled)`) != "false" {
		t.Error("and that one can be installed in")
	}
}

// A folder that the desktop app's own dialog picked goes through the same treatment as one picked here, with no dialog of the setup shown.
func TestBrowseWithAPickedFolderShowsNoDialogAndTreatsItTheSame(t *testing.T) {
	f := &fakeEnv{free: 500 * gb}
	deps := f.deps(t)
	deps.Browse = func(context.Context, string) (string, error) {
		t.Error("no dialog of the setup is needed")
		return "", nil
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	home := t.TempDir()
	full := filepath.Join(home, "full")
	_ = os.MkdirAll(full, 0o755)
	_ = os.WriteFile(filepath.Join(full, "a"), []byte("x"), 0o644)
	var b struct {
		Cancelled bool   `json:"cancelled"`
		Picked    string `json:"picked"`
		Dir       string `json:"dir"`
		Appended  bool   `json:"appended"`
	}
	decode(t, call(h, s, "POST", "/setup/api/browse", map[string]any{"picked": full}), &b)
	if b.Cancelled || b.Picked != full || !b.Appended || b.Dir != filepath.Join(full, "Veritmo") {
		t.Errorf("a folder with things gets a Veritmo folder inside: %+v", b)
	}
	decode(t, call(h, s, "POST", "/setup/api/browse", map[string]any{"picked": full, "raw": true}), &b)
	if b.Appended || b.Dir != full {
		t.Errorf("raw: %+v", b)
	}
	// without a dialog and without a folder, as before
	deps2 := f.deps(t)
	s2, _ := New(deps2)
	if w := call(s2.Handler(), s2, "POST", "/setup/api/browse", map[string]any{}); w.Code != http.StatusNotImplemented {
		t.Errorf("%d", w.Code)
	}
}
