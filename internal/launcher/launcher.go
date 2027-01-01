// Package launcher leaves an icon that opens Veritmo: an app on macOS, a shortcut on Windows, a .desktop on Linux (openspec add-install-launcher). They only
// call `veritmo open --dir <install>`; the work is there. Everything is written in the user's folders (no administrator rights) and every path is returned
// so that the install record can list it and the uninstall can take it away.
package launcher

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed assets/veritmo.png assets/veritmo.ico assets/veritmo.icns
var assets embed.FS

// Name is what the icon says.
const Name = "Veritmo"

// Folder is where, inside the install folder, the icons of Windows and Linux live (macOS keeps it inside the app).
const Folder = "launcher"

// Entry is something the launcher wrote. Check says how to know it is still the one that was written: a file inside Path (relative to it) whose hash is
// SHA256, "" for Path itself, "-" when there is nothing to check (a folder that is only ours).
type Entry struct {
	Path   string `json:"path"`
	Check  string `json:"check,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// Failure is an icon that could not be made, and why.
type Failure struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Result is what Install did.
type Result struct {
	Made   []Entry   `json:"made"`
	Failed []Failure `json:"failed"`
	// Registry is the key of the list of installed apps of Windows that was written (UninstallKey), "" when none was.
	Registry string `json:"registry,omitempty"`
}

// Options say where and how.
type Options struct {
	System string // darwin, windows or linux
	Dir    string // the install folder
	Binary string // the veritmo program
	Home   string // the home folder of the person
	// Version and SizeBytes are what the entry of Windows' list of apps says (Version is the release, SizeBytes what the install takes; either may be empty/0).
	Version   string
	SizeBytes int64
	// Keep are paths Sweep must not take: the ones Remove has just left because the person changed them.
	Keep []string
	// Run runs a program and gives what it wrote; nil runs the real one. The tests replace it.
	Run func(name string, args ...string) ([]byte, error)
}

func (o Options) run(name string, args ...string) ([]byte, error) {
	if o.Run != nil {
		return o.Run(name, args...)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

// Install makes the icons of the system. A folder it cannot write is a Failure, not an error: the others are still made.
func Install(o Options) Result {
	if o.System == "macos" { // the setup names it like the packages do; the system calls it darwin
		o.System = "darwin"
	}
	switch o.System {
	case "darwin":
		return installDarwin(o)
	case "windows":
		return installWindows(o)
	case "linux":
		return installLinux(o)
	}
	return Result{Made: []Entry{}, Failed: []Failure{{Reason: "icons are not made for " + o.System}}}
}

func hashFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// entryOf lists a thing made, with what is needed to know later that it is still ours.
func entryOf(path, check string) Entry {
	e := Entry{Path: path, Check: check}
	if check == "-" {
		return e
	}
	target := path
	if check != "" {
		target = filepath.Join(path, filepath.FromSlash(check))
	}
	e.SHA256 = hashFile(target)
	return e
}

// shellQuote quotes for sh with single quotes.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func writeFile(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, mode)
}

func asset(name string) []byte {
	b, _ := assets.ReadFile("assets/" + name)
	return b
}

// isDir says whether a folder exists.
func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func reason(err error) string { return fmt.Sprint(err) }

// allowed are the names the launcher writes: Remove touches nothing else.
var allowed = map[string]bool{"Veritmo.app": true, "Desinstalar Veritmo.app": true, "Veritmo.lnk": true, "veritmo.desktop": true}

// Left is something Remove did not take, and why.
type Left struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Check says whether an entry can be removed, without touching it: gone is true when there is nothing there any more, and reason is not empty when it
// must stay (it is not something the launcher writes, or it was changed after it was made). installDir is the install folder, where the folder of icons is
// allowed.
func Check(installDir string, e Entry) (gone bool, reason string) {
	base := filepath.Base(e.Path)
	ours := allowed[base] || (base == Folder && installDir != "" && filepath.Clean(filepath.Dir(e.Path)) == filepath.Clean(installDir))
	if !filepath.IsAbs(e.Path) || !ours {
		return false, "it is not something the launcher writes"
	}
	if _, err := os.Lstat(e.Path); err != nil {
		return true, ""
	}
	if e.Check != "-" {
		target := e.Path
		if e.Check != "" {
			target = filepath.Join(e.Path, filepath.FromSlash(e.Check))
		}
		if e.SHA256 == "" || hashFile(target) != e.SHA256 {
			return false, "it was changed after it was made"
		}
	}
	return false, ""
}

// Remove deletes what Install made, only if it is still what was written: a file the person replaced with their own is theirs. It never fails for something
// that is already gone.
func Remove(installDir string, entries []Entry) (removed []string, left []Left) {
	removed, left = []string{}, []Left{}
	for _, e := range entries {
		gone, why := Check(installDir, e)
		switch {
		case gone:
		case why != "":
			left = append(left, Left{e.Path, why})
		default:
			if err := os.RemoveAll(e.Path); err != nil {
				left = append(left, Left{e.Path, reason(err)})
				continue
			}
			removed = append(removed, e.Path)
		}
	}
	return removed, left
}
