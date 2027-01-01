package folders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/media"
)

func testEnv(t *testing.T) (Env, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	install := filepath.Join(root, "install")
	if err := os.MkdirAll(filepath.Join(install, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	return Env{
		GOOS: runtime.GOOS, Home: filepath.Join(root, "home"), InstallDir: install,
		ContainProgram: []string{install}, InsideProgram: []string{filepath.Join(install, "bin")},
		StatePath: filepath.Join(root, "folders.json"),
		Free:      func(string) (uint64, uint64, error) { return 100 << 30, 200 << 30, nil },
		Mounts:    func() Mounts { return Mounts{Mounted: map[string]bool{}, Expected: map[string]bool{}} },
		CanLink:   func(string) bool { return true },
		IsNetwork: func(string) bool { return false },
		Host:      "pc-a", ID: "me",
	}, root
}

func codes(ps []Problem) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Code)
	}
	return out
}

func has(ps []Problem, code string) bool {
	for _, p := range ps {
		if p.Code == code {
			return true
		}
	}
	return false
}

func TestCheck_RefusesWhatCannotBeAFolder(t *testing.T) {
	env, root := testEnv(t)
	file := filepath.Join(root, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ dir, code string }{
		{"models", CodeNotAbsolute},
		{"./a/b", CodeNotAbsolute},
		{"", CodeNotAbsolute},
		{"/", CodeRoot},
		{"/etc/veritmo", CodeSystem},
		{env.InstallDir, CodeProgram},
		{root, CodeProgram}, // it holds the install
		{filepath.Join(env.InstallDir, "bin", "x"), CodeProgram},
		{file, CodeNotAFolder},
	} {
		v := Check(env, Request{Role: Models, Dir: c.dir, Mode: Copy})
		if v.OK || !has(v.Problems, c.code) {
			t.Errorf("%q: want %s, got %v", c.dir, c.code, codes(v.Problems))
		}
	}
}

func TestCheck_WindowsShapesAreRefusedOnAnyMachine(t *testing.T) {
	env, _ := testEnv(t)
	env.GOOS = windows
	env.Home = `C:\Users\Ana`
	for _, c := range []struct{ dir, code string }{
		{`C:`, CodeNotAbsolute}, {`\data`, CodeNotAbsolute}, {`models`, CodeNotAbsolute},
		{`D:\`, CodeRoot}, {`C:\Windows\System32`, CodeSystem}, {`C:\Program Files\Veritmo`, CodeSystem}, {`C:\Users\Ana`, CodeSystem},
	} {
		v := Check(env, Request{Role: Models, Dir: c.dir})
		if v.OK || !has(v.Problems, c.code) {
			t.Errorf("%q: want %s, got %v", c.dir, c.code, codes(v.Problems))
		}
	}
}

func TestCheck_OneInsideTheOtherAndTheSameFolder(t *testing.T) {
	env, root := testEnv(t)
	models := filepath.Join(root, "models")
	media := filepath.Join(root, "projects")
	for _, d := range []string{models, media, filepath.Join(models, "sub")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env.Current = map[Role]string{Models: models, Media: media}
	for name, c := range map[string]struct {
		role      Role
		dir, code string
	}{
		"projects inside models": {Media, filepath.Join(models, "sub"), CodeNested},
		"projects around models": {Media, root, CodeProgram}, // root holds the install too
		"models inside itself":   {Models, filepath.Join(models, "sub"), CodeNested},
		"models is the same":     {Models, models, CodeSame},
		"through a link":         {Media, mustLink(t, root, filepath.Join(models, "sub")), CodeNested},
	} {
		v := Check(env, Request{Role: c.role, Dir: c.dir})
		if v.OK || !has(v.Problems, c.code) {
			t.Errorf("%s: want %s, got %v", name, c.code, codes(v.Problems))
		}
	}
}

func mustLink(t *testing.T, root, target string) string {
	t.Helper()
	l := filepath.Join(root, "link-"+filepath.Base(target))
	if err := os.Symlink(target, l); err != nil {
		t.Skip("no symbolic links here")
	}
	return l
}

func TestCheck_NotWritableAndNoRoomAndOk(t *testing.T) {
	env, root := testEnv(t)
	good := filepath.Join(root, "ok")
	if err := os.MkdirAll(good, 0o755); err != nil {
		t.Fatal(err)
	}
	env.Need = func(Role, string) (int64, int64) { return 40 << 30, 0 }
	v := Check(env, Request{Role: Models, Dir: good, Mode: Copy})
	if !v.OK || v.NeededBytes != 40<<30 || v.FreeBytes != 100<<30 {
		t.Fatalf("a folder with room: %+v", v)
	}

	env.Free = func(string) (uint64, uint64, error) { return 10 << 30, 200 << 30, nil }
	v = Check(env, Request{Role: Models, Dir: good, Mode: Copy})
	if v.OK || !has(v.Problems, CodeNoRoom) || v.Problems[0].Detail.NeededBytes != 40<<30 || v.Problems[0].Detail.FreeBytes != 10<<30 {
		t.Fatalf("no room must say how much is needed and how much is free: %+v", v.Problems)
	}
	if v = Check(env, Request{Role: Models, Dir: good, Mode: UseThere}); !v.OK {
		t.Errorf("using what is there copies nothing and needs no room: %+v", v.Problems)
	}

	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		ro := filepath.Join(root, "ro")
		if err := os.MkdirAll(ro, 0o500); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(ro, 0o700) }()
		env.Free = func(string) (uint64, uint64, error) { return 100 << 30, 200 << 30, nil }
		if v = Check(env, Request{Role: Models, Dir: ro}); v.OK || !has(v.Problems, CodeNotWritable) {
			t.Errorf("a folder that cannot be written: %v", codes(v.Problems))
		}
	}
}

func TestCheck_TwoFoldersOnOneDiskAddUp(t *testing.T) {
	env, root := testEnv(t)
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, d := range []string{a, b} {
		_ = os.MkdirAll(d, 0o755)
	}
	env.Free = func(string) (uint64, uint64, error) { return 50 << 30, 100 << 30, nil }
	env.Need = func(Role, string) (int64, int64) { return 30 << 30, 0 }
	v := Check(env, Request{Role: Models, Dir: a, Mode: Copy, Also: b, AlsoNeeded: 30 << 30})
	if v.OK || !v.SameDisk || !has(v.Problems, CodeNoRoom) {
		t.Fatalf("30 + 30 GB do not fit in 50 GB on one disk: %+v", v)
	}
	env.Device = func(p string) (uint64, bool) {
		if strings.HasPrefix(p, b) {
			return 2, true
		}
		return 1, true
	}
	if v = Check(env, Request{Role: Models, Dir: a, Mode: Copy, Also: b, AlsoNeeded: 30 << 30}); !v.OK || v.SameDisk {
		t.Fatalf("on two disks each one has its room: %+v", v)
	}
}

func TestCheck_ADiskThatIsNotMountedIsNeverAnEmptyFolder(t *testing.T) {
	env, root := testEnv(t)
	nas := filepath.Join(root, "mnt", "nas")
	if err := os.MkdirAll(nas, 0o755); err != nil { // the empty folder a missing mount leaves
		t.Fatal(err)
	}
	env.Mounts = func() Mounts {
		return Mounts{Mounted: map[string]bool{}, Expected: map[string]bool{nas: true}}
	}
	for _, d := range []string{nas, filepath.Join(nas, "veritmo")} {
		if v := Check(env, Request{Role: Models, Dir: d}); v.OK || !has(v.Problems, CodeNotMounted) {
			t.Errorf("%s under an expected mount that is not there: %v", d, codes(v.Problems))
		}
	}
	env.Mounts = func() Mounts {
		return Mounts{Mounted: map[string]bool{nas: true}, Expected: map[string]bool{nas: true}}
	}
	if v := Check(env, Request{Role: Models, Dir: filepath.Join(nas, "veritmo")}); !v.OK {
		t.Errorf("a mounted disk is fine: %v", codes(v.Problems))
	}
}

func TestCheck_AFolderThatWasMarkedAndLostItsMarkIsNotMounted(t *testing.T) {
	env, root := testEnv(t)
	d := filepath.Join(root, "datos")
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal([]string{d})
	if err := os.WriteFile(env.StatePath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if v := Check(env, Request{Role: Models, Dir: d}); v.OK || !has(v.Problems, CodeNotMounted) {
		t.Fatalf("remembered and without its mark: %v", codes(v.Problems))
	}
	if err := os.WriteFile(filepath.Join(d, media.Marker), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := Check(env, Request{Role: Models, Dir: d}); !v.OK {
		t.Fatalf("with its mark it is there: %v", codes(v.Problems))
	}
}

func TestCheck_InAContainerOnlyWhatIsSeenFromInsideCounts(t *testing.T) {
	env, root := testEnv(t)
	env.Container = "lxc"
	inside := filepath.Join(root, "no", "esta")
	v := Check(env, Request{Role: Models, Dir: inside})
	if v.OK || !has(v.Problems, CodeNotVisible) {
		t.Fatalf("a folder that is not inside: %+v", v.Problems)
	}
	// the command is only the command, with <markers> for what the server does not know, and the facts come apart
	d := v.Problems[0].Detail
	if d.Command != "pct set <CTID> -mp<N> <host-path>,mp="+inside || strings.ContainsAny(d.Command, "\n(") || strings.Contains(d.Command, "On the Proxmox host") {
		t.Fatalf("the command alone: %q", d.Command)
	}
	if d.Container != "lxc" || d.RunOn != "host" || d.MountAt != inside || d.Change != "mount_point" || strings.Join(d.FillIn, ",") != "CTID,N,host-path" {
		t.Fatalf("its parts: %+v", d)
	}
	env.Container = "docker"
	v = Check(env, Request{Role: Models, Dir: inside})
	if d := v.Problems[0].Detail; d.Command != "<host-path>:"+inside || d.Container != "docker" || d.RunOn != "host" || d.Change != "bind_mount" || d.MountAt != inside || strings.Join(d.FillIn, ",") != "host-path" {
		t.Fatalf("docker gets the volume alone and the data apart: %+v", d)
	}
	// a folder that is there but on the container's own disk is accepted with a warning
	here := filepath.Join(root, "aqui")
	_ = os.MkdirAll(here, 0o755)
	env.Mounts = func() Mounts { return Mounts{Mounted: map[string]bool{"/": true}, Expected: map[string]bool{}} }
	v = Check(env, Request{Role: Models, Dir: here})
	if !v.OK || !has(v.Warnings, CodeContainerDisk) || has(v.Warnings, CodeNotVisible) {
		t.Fatalf("on the container's disk: ok with a warning of its own (container_disk, not the problem's code), got %+v", v)
	}
	// the warning carries the command to mount a folder of the host, as a recommendation, apart from the explanation
	if d := v.Warnings[0].Detail; d == nil || d.Command == "" || d.Change != "bind_mount" || d.Container != "docker" {
		t.Fatalf("the warning brings the command and its parts: %+v", v.Warnings[0].Detail)
	}
}

func TestCheck_OtherFilesOtherInstallsAndConflictsAreWarnings(t *testing.T) {
	env, root := testEnv(t)
	d := filepath.Join(root, "dest")
	_ = os.MkdirAll(d, 0o755)
	for _, n := range []string{"fotos.zip", "notas.txt", ".DS_Store"} {
		_ = os.WriteFile(filepath.Join(d, n), []byte("x"), 0o644)
	}
	v := Check(env, Request{Role: Models, Dir: d})
	if !v.OK || !has(v.Warnings, CodeForeign) || v.Warnings[0].Detail.Count != 2 {
		t.Fatalf("a folder with other files is a warning that counts them: %+v", v)
	}
	// with a model in it, it is what it is for
	_ = os.WriteFile(filepath.Join(d, "a.safetensors"), []byte("x"), 0o644)
	if v = Check(env, Request{Role: Models, Dir: d}); has(v.Warnings, CodeForeign) {
		t.Errorf("a folder with models is not foreign: %v", codes(v.Warnings))
	}
	// another install in the mark
	if err := RegisterUse(d, Install{ID: "otra", Host: "nas", InstallDir: "/srv/v", Role: Models}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if v = Check(env, Request{Role: Models, Dir: d}); !has(v.Warnings, CodeInUseBy) {
		t.Errorf("another install uses it: %v", codes(v.Warnings))
	}
	env.Conflicts = func(Role, string) (int, []string) { return 3, []string{"a", "b", "c"} }
	if v = Check(env, Request{Role: Models, Dir: d, Mode: Copy}); !has(v.Warnings, CodeConflicts) {
		t.Errorf("conflicts: %v", codes(v.Warnings))
	}
}

func TestCheck_WhereLinksCannotBeMadeTheProjectsMoveWhole(t *testing.T) {
	env, root := testEnv(t)
	d := filepath.Join(root, "p")
	_ = os.MkdirAll(d, 0o755)
	env.CanLink = func(string) bool { return false }
	if v := Check(env, Request{Role: Media, Dir: d}); !v.OK || v.Layout != LayoutWhole {
		t.Errorf("projects: whole layout: %+v", v)
	}
	if v := Check(env, Request{Role: Models, Dir: d}); v.OK || !has(v.Problems, CodeNoLinks) {
		t.Errorf("models need the link (outside Windows): %+v", v)
	}
	env.CanLink = func(string) bool { return true }
	if v := Check(env, Request{Role: Media, Dir: d}); v.Layout != LayoutLinks {
		t.Errorf("with links: %+v", v)
	}
}

func TestMark_ListsWhoUsesAFolderAndReadsTheOldSentence(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, media.Marker), []byte("Veritmo keeps files in this folder.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, exists, err := ReadMark(d)
	if err != nil || !exists || len(m.Installs) != 0 {
		t.Fatalf("the old sentence is a mark with no installs: %+v %v %v", m, exists, err)
	}
	now := time.Now()
	_ = RegisterUse(d, Install{ID: "a", Host: "h", InstallDir: "/x", Role: Models}, now)
	_ = RegisterUse(d, Install{ID: "b", Host: "h2", InstallDir: "/y", Role: Models}, now)
	_ = RegisterUse(d, Install{ID: "a", Host: "h", InstallDir: "/x", Role: Models}, now.Add(time.Hour))
	if others, known := OthersUsing(d, "a", Models); !known || len(others) != 1 || others[0].ID != "b" {
		t.Fatalf("others: %+v %v", others, known)
	}
	_ = ReleaseUse(d, "b", Models)
	if others, _ := OthersUsing(d, "a", Models); len(others) != 0 {
		t.Fatalf("released: %+v", others)
	}
	if os.Getuid() != 0 && runtime.GOOS != "windows" {
		_ = os.Chmod(filepath.Join(d, media.Marker), 0o000)
		defer func() { _ = os.Chmod(filepath.Join(d, media.Marker), 0o644) }()
		if _, known := OthersUsing(d, "a", Models); known {
			t.Error("a mark that cannot be read means that nobody can say who uses it")
		}
	}
}

// the folder that a change put aside in the install (projects.before-<id>) is the old one: going back to it is allowed, while the install itself and its
// program folders still are not.
func TestCheck_AFolderTheChangePutAsideCanBeChosenAgain(t *testing.T) {
	env, _ := testEnv(t)
	// the real environment also lists the folder of the database, which is the install itself
	env.InsideProgram = append(env.InsideProgram, env.InstallDir)
	aside := filepath.Join(env.InstallDir, "projects.before-1a2b3c4d")
	if err := os.MkdirAll(filepath.Join(aside, "projects"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{aside, filepath.Join(aside, "projects")} {
		if v := Check(env, Request{Role: Media, Dir: dir, Mode: UseThere}); has(v.Problems, CodeProgram) {
			t.Errorf("%s: put aside by Veritmo, not the program: %v", dir, codes(v.Problems))
		}
	}
	for _, dir := range []string{env.InstallDir, filepath.Join(env.InstallDir, "bin"), filepath.Join(env.InstallDir, "other")} {
		if v := Check(env, Request{Role: Media, Dir: dir, Mode: UseThere}); !has(v.Problems, CodeProgram) {
			t.Errorf("%s stays refused: %v", dir, codes(v.Problems))
		}
	}
}
