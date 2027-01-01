package folders

// path.go: what a path is, for each system, without touching the disk, so that the rules of Windows run in the tests of any machine.

import (
	"path"
	"strings"
)

// Windows and Unix say which rules apply; the real system is runtime.GOOS and the tests give either.
const (
	windows = "windows"
	darwin  = "darwin"
)

// PathKind is what ParsePath understood.
type PathKind int

// The shapes a path can have.
const (
	PathRelative PathKind = iota // not absolute
	PathAbsolute
	PathUNC // \\server\share\...
)

// ParsePath cleans p for the system goos and says whether it is absolute and whether it is the root of a disk. On Windows it knows drives (`C:\x`, `C:/x`),
// refuses `C:` and `C:x` (relative to a current folder of the drive) and `\x` (no drive), and accepts a network path `\\server\share[\x]`. The answer is in
// the system's own separators.
func ParsePath(goos, p string) (clean string, kind PathKind, root bool) {
	if strings.ContainsRune(p, 0) {
		return p, PathRelative, false
	}
	if goos == windows {
		s := strings.ReplaceAll(p, "/", `\`)
		switch {
		case strings.HasPrefix(s, `\\.\`), strings.HasPrefix(s, `\\?\`):
			return s, PathRelative, false // device paths: never a folder to keep files in
		case strings.HasPrefix(s, `\\`):
			parts := splitNonEmpty(s[2:], `\`)
			if len(parts) < 2 {
				return s, PathRelative, false // \\server alone is not a folder
			}
			return `\\` + strings.Join(cleanParts(parts), `\`), PathUNC, false
		case len(s) >= 3 && isLetter(s[0]) && s[1] == ':' && s[2] == '\\':
			parts := cleanParts(splitNonEmpty(s[3:], `\`))
			drive := strings.ToUpper(s[:1]) + `:`
			if len(parts) == 0 {
				return drive + `\`, PathAbsolute, true
			}
			return drive + `\` + strings.Join(parts, `\`), PathAbsolute, false
		}
		return s, PathRelative, false
	}
	if !strings.HasPrefix(p, "/") {
		return p, PathRelative, false
	}
	c := path.Clean(p)
	return c, PathAbsolute, c == "/"
}

func isLetter(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }

func splitNonEmpty(s, sep string) []string {
	var out []string
	for _, f := range strings.Split(s, sep) {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// cleanParts resolves "." and ".." among the parts of an absolute path (a ".." at the top stays at the top).
func cleanParts(parts []string) []string {
	var out []string
	for _, f := range parts {
		switch f {
		case ".":
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, f)
		}
	}
	return out
}

// foldCase is how two paths are compared: Windows and macOS keep the case of a name but do not tell two names apart by it.
func foldCase(goos, p string) string {
	if goos == windows || goos == darwin {
		return strings.ToLower(p)
	}
	return p
}

// sep is the separator of the system.
func sep(goos string) string {
	if goos == windows {
		return `\`
	}
	return "/"
}

// Within says whether child is parent or is inside it (both clean and absolute, in the separators of goos).
func Within(goos, child, parent string) bool {
	c, p := foldCase(goos, child), foldCase(goos, parent)
	if c == p {
		return true
	}
	if !strings.HasSuffix(p, sep(goos)) {
		p += sep(goos)
	}
	return strings.HasPrefix(c, p)
}

// systemRoots are the folders that are the system's: a folder cannot be one of them or inside one. Exact are the ones that only are refused themselves
// (what is inside is a person's: /home/ana, C:\Users\Ana).
func systemFolders(goos, home string) (inside, exact []string) {
	switch goos {
	case windows:
		return []string{`C:\Windows`, `C:\Program Files`, `C:\Program Files (x86)`, `C:\ProgramData`, `C:\System Volume Information`, `C:\$Recycle.Bin`, `C:\Recovery`},
			[]string{`C:\Users`, home}
	case darwin:
		return []string{"/System", "/bin", "/sbin", "/usr", "/etc", "/dev", "/cores", "/private/etc", "/private/var/db", "/Library/Apple"},
			[]string{"/Library", "/Applications", "/Users", "/Volumes", "/private", "/var", "/tmp", "/opt", home}
	}
	return []string{"/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32", "/boot", "/dev", "/proc", "/sys", "/etc", "/usr", "/run", "/snap"},
		[]string{"/var", "/tmp", "/opt", "/mnt", "/media", "/srv", "/home", "/root", home}
}

// IsSystemFolder says whether p (clean, absolute) is a folder of the system.
func IsSystemFolder(goos, p, home string) bool {
	inside, exact := systemFolders(goos, home)
	for _, s := range inside {
		if s != "" && Within(goos, p, s) {
			return true
		}
	}
	for _, s := range exact {
		if s != "" && foldCase(goos, p) == foldCase(goos, s) {
			return true
		}
	}
	return false
}
