package setup

// location.go: where to install (openspec add-install-location). The disks the person has with their free space, a check of the folder they typed or
// picked (nothing is written to make it), and the native dialog to pick a folder. The page used to have a text box and nothing else.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Volume is a disk (or the place of one) where Veritmo can be installed.
type Volume struct {
	Name    string `json:"name"`
	Path    string `json:"path"`    // the root of the disk
	Suggest string `json:"suggest"` // the folder that is proposed on it
	Free    uint64 `json:"free_bytes"`
	Total   uint64 `json:"total_bytes"`
	Boot    bool   `json:"boot,omitempty"` // the disk the system runs from
}

// VolumeSource is where the disks are read from; the zero value reads the real machine.
type VolumeSource struct {
	GOOS        string
	Home        string
	VolumesDir  string // macOS: /Volumes
	MountsFile  string // Linux: /proc/mounts
	SystemDrive string // Windows: C:
	Exists      func(path string) bool
	FreeDisk    func(path string) (free, total uint64, err error)
}

func (v VolumeSource) defaults() VolumeSource {
	if v.GOOS == "" {
		v.GOOS = runtime.GOOS
	}
	if v.Home == "" {
		v.Home, _ = os.UserHomeDir()
	}
	if v.VolumesDir == "" {
		v.VolumesDir = "/Volumes"
	}
	if v.MountsFile == "" {
		v.MountsFile = "/proc/mounts"
	}
	if v.SystemDrive == "" {
		v.SystemDrive = os.Getenv("SystemDrive")
		if v.SystemDrive == "" {
			v.SystemDrive = "C:"
		}
	}
	if v.Exists == nil {
		v.Exists = func(p string) bool { _, err := os.Stat(p); return err == nil }
	}
	return v
}

// Volumes lists the disks, the one the system runs from first and then by free space.
func Volumes(src VolumeSource) []Volume {
	src = src.defaults()
	var out []Volume
	add := func(name, path, suggest string, boot bool) {
		if src.FreeDisk == nil {
			return
		}
		free, total, err := src.FreeDisk(path)
		if err != nil || total == 0 {
			return
		}
		out = append(out, Volume{Name: name, Path: path, Suggest: suggest, Free: free, Total: total, Boot: boot})
	}
	boot := filepath.Join(src.Home, "Veritmo")
	switch src.GOOS {
	case "darwin", "macos":
		bootName := "Este Mac"
		entries, _ := os.ReadDir(src.VolumesDir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(src.VolumesDir, e.Name())
			if resolved, err := filepath.EvalSymlinks(p); err == nil && resolved == "/" {
				bootName = e.Name() // the volume the system runs from is a link to /
				continue
			}
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				add(e.Name(), p, filepath.Join(p, "Veritmo"), false)
			}
		}
		add(bootName, src.Home, boot, true)
	case "windows":
		for l := 'C'; l <= 'Z'; l++ {
			root := string(l) + `:\`
			if !src.Exists(root) {
				continue
			}
			isBoot := strings.EqualFold(string(l)+":", src.SystemDrive)
			sug := root + "Veritmo"
			if isBoot {
				sug = boot
			}
			add(string(l)+":", root, sug, isBoot)
		}
	default:
		for _, mp := range linuxMounts(src.MountsFile) {
			if mp == "/" {
				add("Este equipo", src.Home, boot, true)
				continue
			}
			add(filepath.Base(mp), mp, filepath.Join(mp, "Veritmo"), false)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Boot != out[j].Boot {
			return out[i].Boot
		}
		return out[i].Free > out[j].Free
	})
	if out == nil {
		out = []Volume{}
	}
	return out
}

var diskFS = map[string]bool{"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "f2fs": true, "zfs": true, "ntfs": true, "ntfs3": true,
	"fuseblk": true, "exfat": true, "vfat": true, "jfs": true, "reiserfs": true}

// linuxMounts are the mount points of real disks in a /proc/mounts: where a person would put Veritmo, not /boot, /snap or the system's own.
func linuxMounts(file string) []string {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || !diskFS[f[2]] {
			continue
		}
		mp := strings.NewReplacer(`\040`, " ", `\011`, "\t").Replace(f[1])
		skip := false
		for _, bad := range []string{"/boot", "/snap", "/var", "/sys", "/proc", "/dev", "/usr", "/etc", "/efi"} {
			if mp == bad || strings.HasPrefix(mp, bad+"/") {
				skip = true
			}
		}
		if strings.HasPrefix(mp, "/run/") && !strings.HasPrefix(mp, "/run/media/") {
			skip = true
		}
		if skip || seen[mp] {
			continue
		}
		seen[mp] = true
		out = append(out, mp)
	}
	return out
}

// LocationProblem is something about a folder the person should know. Severity is error (it cannot be installed there), warn (it can, but think) or info.
type LocationProblem struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
}

// Location is what is known about a folder, found out without writing anything.
type Location struct {
	Dir        string            `json:"dir"`
	Exists     bool              `json:"exists"`
	Empty      bool              `json:"empty"`
	HasInstall bool              `json:"has_install"`
	Writable   bool              `json:"writable"`
	Free       uint64            `json:"free_bytes"`
	Total      uint64            `json:"total_bytes"`
	Need       uint64            `json:"need_bytes"`
	Problems   []LocationProblem `json:"problems"`
}

// LocationCheck holds what CheckLocation needs; the zero value reads the real machine.
type LocationCheck struct {
	GOOS     string
	Home     string
	FreeDisk func(path string) (free, total uint64, err error)
}

// the folders of a person that are not a place to put a program: everything unrecorded in the install folder is theirs when Veritmo is removed with its data,
// so the install folder must never be one of these (or the home itself).
var userFolders = []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Movies", "Videos", "Library", "Applications", "Public", "Escritorio", "Documentos", "Descargas"}

var systemRoots = map[string][]string{
	"unix":    {"/bin", "/sbin", "/usr", "/etc", "/System", "/Library", "/dev", "/proc", "/sys", "/boot", "/lib", "/lib64", "/Applications"},
	"windows": {`\windows`, `\program files`, `\program files (x86)`, `\programdata`, `\users`},
}

var syncedMarks = []string{"/mobile documents/", "/onedrive", "/dropbox", "/google drive", "/googledrive", "/icloud", "/library/cloudstorage"}

// CheckLocation looks at a folder for an install that needs need bytes. It writes nothing: not the folder, not a test file.
func CheckLocation(dir string, need uint64, c LocationCheck) Location {
	if c.GOOS == "" {
		c.GOOS = runtime.GOOS
	}
	if c.Home == "" {
		c.Home, _ = os.UserHomeDir()
	}
	loc := Location{Need: need, Problems: []LocationProblem{}}
	add := func(code, sev string) { loc.Problems = append(loc.Problems, LocationProblem{code, sev}) }
	dir = strings.TrimSpace(dir)
	if strings.HasPrefix(dir, "~") && c.Home != "" {
		dir = filepath.Join(c.Home, strings.TrimLeft(strings.TrimPrefix(dir, "~"), `/\`))
	}
	loc.Dir = dir
	if dir == "" {
		add("empty", "error")
		return loc
	}
	if !filepath.IsAbs(dir) {
		add("relative", "error")
		return loc
	}
	dir = filepath.Clean(dir)
	loc.Dir = dir

	switch {
	case isDiskRoot(dir):
		add("root", "error")
	case sameDir(dir, c.Home):
		add("home", "error")
	case isUserFolder(dir, c.Home), isSystemFolder(dir, c.GOOS, c.Home):
		add("system", "error")
	}
	lower := strings.ToLower(filepath.ToSlash(dir)) + "/"
	for _, m := range syncedMarks {
		if strings.Contains(lower, m) {
			add("synced", "warn")
			break
		}
	}

	st, err := os.Stat(dir)
	switch {
	case err == nil && !st.IsDir():
		add("not-a-folder", "error")
		return loc
	case err == nil:
		loc.Exists = true
		if entries, err := os.ReadDir(dir); err == nil {
			loc.Empty = len(entries) == 0
		}
		if _, ok := LoadRecord(dir); ok {
			loc.HasInstall = true
			add("has-install", "info")
		} else if !loc.Empty && !onlyOurPreparation(dir) {
			add("not-empty", "warn")
		}
	}
	// the nearest folder that exists is where the space and the permission are read
	probe := dir
	for probe != filepath.Dir(probe) {
		if _, err := os.Stat(probe); err == nil {
			break
		}
		probe = filepath.Dir(probe)
	}
	loc.Writable = writableDir(probe)
	if !loc.Writable {
		add("not-writable", "error")
	}
	if c.FreeDisk != nil {
		if free, total, err := c.FreeDisk(probe); err == nil {
			loc.Free, loc.Total = free, total
			switch {
			case need > 0 && need > free:
				add("no-space", "error")
			case need > 0 && free < need+need/10:
				add("tight", "warn")
			}
		}
	}
	return loc
}

func isDiskRoot(dir string) bool { return filepath.Dir(dir) == dir }

func isUserFolder(dir, home string) bool {
	if home == "" || !sameDir(filepath.Dir(dir), home) {
		return false
	}
	for _, f := range userFolders {
		if strings.EqualFold(filepath.Base(dir), f) {
			return true
		}
	}
	return false
}

func isSystemFolder(dir, goos, home string) bool {
	lower := strings.ToLower(filepath.ToSlash(dir))
	if goos == "windows" {
		rest := strings.ToLower(strings.TrimPrefix(filepath.ToSlash(dir), filepath.VolumeName(dir)))
		for _, r := range systemRoots["windows"] {
			r = strings.ReplaceAll(r, `\`, "/")
			if rest == r || (strings.HasPrefix(rest, r+"/") && r != "/users") {
				return true
			}
		}
		return false
	}
	for _, r := range systemRoots["unix"] {
		lr := strings.ToLower(r)
		if lower == lr || strings.HasPrefix(lower, lr+"/") {
			if home != "" && strings.HasPrefix(dir, home+string(filepath.Separator)) {
				return false // inside the home of the person it is theirs, whatever it is called
			}
			return true
		}
	}
	return false
}

// PickFolder is the folder to propose for what the person picked in the dialog: the same one when it is new or empty (they made it for this), and a Veritmo
// folder inside it when it holds things (so that Veritmo does not get mixed with them). appended says it did.
func PickFolder(picked string) (dir string, appended bool) {
	picked = filepath.Clean(strings.TrimSpace(picked))
	entries, err := os.ReadDir(picked)
	if err != nil || len(entries) == 0 {
		return picked, false
	}
	if _, ok := LoadRecord(picked); ok {
		return picked, false // it is an install of Veritmo already: the person picked it to manage it
	}
	return filepath.Join(picked, "Veritmo"), true
}

// ErrNoDialog is returned when the system has nothing to ask a folder with.
var ErrNoDialog = errors.New("setup: this system has no folder dialog this program can open")

// browseCommand is the program that shows the dialog of the system to pick a folder, and what it is given; ok is false when there is none here.
func browseCommand(goos, start string, lookPath func(string) (string, error)) (name string, args []string, ok bool) {
	switch goos {
	case "darwin", "macos":
		script := `POSIX path of (choose folder with prompt "Elige dónde instalar Veritmo"`
		if start != "" {
			script += ` default location POSIX file "` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(start) + `"`
		}
		return "osascript", []string{"-e", script + ")"}, true
	case "windows":
		ps := `Add-Type -AssemblyName System.Windows.Forms; $f = New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description = 'Elige dónde instalar Veritmo'; $f.ShowNewFolderButton = $true; ` +
			`if ($f.ShowDialog() -eq 'OK') { Write-Output $f.SelectedPath }`
		return "powershell", []string{"-NoProfile", "-STA", "-Command", ps}, true
	}
	if p, err := lookPath("zenity"); err == nil {
		a := []string{"--file-selection", "--directory", "--title=Elige dónde instalar Veritmo"}
		if start != "" {
			a = append(a, "--filename="+strings.TrimRight(start, "/")+"/")
		}
		return p, a, true
	}
	if p, err := lookPath("kdialog"); err == nil {
		a := []string{"--getexistingdirectory"}
		if start != "" {
			a = append(a, start)
		}
		return p, a, true
	}
	return "", nil, false
}

// CanBrowse says whether this machine has a dialog to pick a folder with.
func CanBrowse() bool {
	_, _, ok := browseCommand(runtime.GOOS, "", exec.LookPath)
	return ok
}

// BrowseFolder shows the dialog of the system and returns what was picked ("" when the person cancelled).
func BrowseFolder(ctx context.Context, start string) (string, error) {
	name, args, ok := browseCommand(runtime.GOOS, start, exec.LookPath)
	if !ok {
		return "", ErrNoDialog
	}
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ctx.Err() == nil { // cancelling the dialog ends the program with a code
			return "", nil
		}
		return "", err
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), `/\`) + trailingRoot(strings.TrimSpace(string(out))), nil
}

// trailingRoot keeps the separator of a disk root ("/" or "C:\") that trimming would have taken.
func trailingRoot(p string) string {
	if p == "/" || (len(p) == 3 && p[1] == ':') {
		return p[len(p)-1:]
	}
	return ""
}

// onlyOurPreparation says the folder holds nothing but what the Proxmox script (or `veritmo setup --unattended --share-models`) leaves in it before the install: the
// link `models` to the shared folder of the models. That folder is Veritmo's own, and "it already has things" would be a false alarm about it.
func onlyOurPreparation(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return false
	}
	for _, e := range entries {
		if e.Name() != "models" || e.Type()&os.ModeSymlink == 0 {
			return false
		}
	}
	return true
}
