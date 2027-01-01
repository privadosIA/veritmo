package launcher

// sweep.go: the icons of an install that the install record does not list. A full uninstall takes away what the record says it made, but an install made by an
// older version, or one whose record was lost, can have icons that nothing lists: the known names in the known places are looked for and taken away when they
// belong to this install (they open this folder). One that opens another install is not ours and stays, without a word.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// names of what the launcher has written in the places of each system, in every version: the user's own folders only.
var (
	darwinApps       = []string{Name + ".app", UninstallApp}
	linuxDesktopFile = "veritmo.desktop"
)

// Sweep takes away the icons of the install in o.Dir that are in the known places of the system, listed or not by the record: it returns what it removed and what
// it found and could not remove. o.System, o.Dir and o.Home say where; o.Run is how PowerShell is asked on Windows (the tests give their own).
func Sweep(o Options) (removed []string, left []Left) {
	removed, left = []string{}, []Left{}
	if o.System == "macos" {
		o.System = "darwin"
	}
	switch o.System {
	case "darwin":
		for _, root := range []string{filepath.Join(o.Home, "Applications"), filepath.Join(o.Home, "Desktop")} {
			for _, name := range darwinApps {
				if root == filepath.Join(o.Home, "Desktop") && name == UninstallApp {
					continue // it was never put on the desktop
				}
				sweepOne(o, filepath.Join(root, name), func(p string) bool { return appOpens(p, o.Dir) }, &removed, &left)
			}
		}
	case "linux":
		paths := []string{filepath.Join(o.Home, ".local", "share", "applications", linuxDesktopFile)}
		if d := linuxDesktopDir(o); d != "" {
			paths = append(paths, filepath.Join(d, linuxDesktopFile))
		}
		for _, p := range paths {
			sweepOne(o, p, func(p string) bool { return fileMentions(p, o.Dir) }, &removed, &left)
		}
	case "windows":
		sweepWindows(o, &removed, &left)
	}
	return removed, left
}

// sweepOne removes path when it is there and opens this install; one that cannot be removed is listed.
func sweepOne(o Options, path string, ours func(string) bool, removed *[]string, left *[]Left) {
	if _, err := os.Lstat(path); err != nil || o.keeps(path) || !ours(path) {
		return
	}
	if err := os.RemoveAll(path); err != nil {
		*left = append(*left, Left{path, reason(err)})
		return
	}
	*removed = append(*removed, path)
}

// appOpens says whether a macOS app is one of ours that opens the install in dir: its script names the folder.
func appOpens(app, dir string) bool {
	entries, err := os.ReadDir(filepath.Join(app, "Contents", "MacOS"))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if fileMentions(filepath.Join(app, "Contents", "MacOS", e.Name()), dir) {
			return true
		}
	}
	return false
}

// fileMentions says whether a small text file names the folder (quoted for sh, escaped for a .desktop, or as it is).
func fileMentions(path, dir string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > 1<<20 {
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	text := string(b)
	for _, form := range []string{dir, shellQuote(dir), strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(dir)} {
		if strings.Contains(text, form) {
			return true
		}
	}
	return false
}

// sweepWindows asks PowerShell, which knows where the desktop and the Start menu of this person are (they may be redirected to OneDrive), to remove each
// Veritmo.lnk that opens the install in dir. It prints "REMOVED <path>" or "LEFT <path> <why>" for each one it found.
func sweepWindows(o Options, removed *[]string, left *[]Left) {
	keep := make([]string, len(o.Keep))
	for i, k := range o.Keep {
		keep[i] = psQuote(k)
	}
	script := `$ErrorActionPreference = 'Continue'
$ws = New-Object -ComObject WScript.Shell
$dir = ` + psQuote(o.Dir) + `
$keep = @(` + strings.Join(keep, ",") + `)
foreach ($f in @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('Programs'))) {
  if (-not $f) { continue }
  $path = Join-Path $f 'Veritmo.lnk'
  if ($keep -contains $path -or -not (Test-Path -LiteralPath $path)) { continue }
  try {
    $s = $ws.CreateShortcut($path)
    if ((($s.Arguments + ' ' + $s.WorkingDirectory).ToLower()).Contains($dir.ToLower())) {
      Remove-Item -LiteralPath $path -Force -ErrorAction Stop
      Write-Output ('REMOVED ' + $path)
    }
  } catch { Write-Output ('LEFT ' + $path + ' ' + $_.Exception.Message) }
}
`
	out, err := o.run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	if err != nil {
		*left = append(*left, Left{"Veritmo.lnk", "PowerShell could not look for the shortcuts: " + reason(err)})
		return
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "REMOVED "):
			*removed = append(*removed, strings.TrimPrefix(line, "REMOVED "))
		case strings.HasPrefix(line, "LEFT "):
			rest := strings.TrimPrefix(line, "LEFT ")
			path, why := rest, "it could not be removed"
			if i := strings.Index(rest, ".lnk "); i >= 0 {
				path, why = rest[:i+4], strings.TrimSpace(rest[i+5:])
			}
			*left = append(*left, Left{path, why})
		}
	}
}

// keeps says whether path is one the sweep was told to leave.
func (o Options) keeps(path string) bool {
	return slices.ContainsFunc(o.Keep, func(k string) bool { return filepath.Clean(k) == filepath.Clean(path) })
}
