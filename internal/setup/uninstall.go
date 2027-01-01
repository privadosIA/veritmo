package setup

// uninstall.go: taking out what an install put in its folder. It removes only the files the record lists, inside the install folder, and leaves what the
// person made or put there (projects, the database, keys, models of their own) unless they choose to remove it too.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"veritmo/internal/launcher"
)

// ErrNoRecord means the folder has no install record (an install of a version that did not write one): nothing can be removed with precision.
var ErrNoRecord = errors.New("setup: this folder has no record of what was installed in it")

// setupFiles are the files `veritmo setup` writes in the install folder for itself; they go with the last item.
var setupFiles = []string{StateFile, RecordFile, "start-veritmo.sh", "start-veritmo.cmd", "veritmo.log"}

// KeptFile is a file the removal does not touch, and why.
type KeptFile struct {
	Path string `json:"path"`
	Why  string `json:"why"`
}

// DataEntry is something in the install folder that is not Veritmo's install: the person's. Path is relative to the folder.
type DataEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// RemovalPlan says what a removal would do: nothing is touched to make it.
type RemovalPlan struct {
	Items      []string    `json:"items"`       // the items that go
	Files      []string    `json:"files"`       // their files that will be deleted, relative to the folder
	FreedBytes int64       `json:"freed_bytes"` // what deleting them frees
	Kept       []KeptFile  `json:"kept"`        // files of those items that stay, and why
	Data       []DataEntry `json:"data"`        // the person's own data in the folder: never removed unless chosen
	Everything bool        `json:"everything"`  // every item goes: the files of setup itself go too, and the folder if it ends empty
	Icons      []string    `json:"icons"`       // the icons that go with an uninstall of everything (the app, the shortcut): they were made by the setup
}

// PlanRemoval works out what removing the items named by keys (all of them when keys is empty) would do.
func PlanRemoval(dir string, keys []string) (RemovalPlan, error) {
	rec, ok := LoadRecord(dir)
	if !ok {
		return RemovalPlan{}, ErrNoRecord
	}
	go_ := map[string]bool{}
	if len(keys) == 0 {
		for k := range rec.Items {
			go_[k] = true
		}
	}
	for _, k := range keys {
		if _, found := rec.Items[k]; !found {
			return RemovalPlan{}, fmt.Errorf("setup: %q is not an installed item", k)
		}
		go_[k] = true
	}
	// empty lists, never nil: the page reads their length (a nil slice is null in JSON)
	plan := RemovalPlan{Everything: len(go_) == len(rec.Items), Items: []string{}, Files: []string{}, Kept: []KeptFile{}, Data: []DataEntry{}}
	for k := range go_ {
		plan.Items = append(plan.Items, k)
	}
	sort.Strings(plan.Items)

	// who else holds each path: a file that an item that stays also lists is still needed
	holder := map[string]string{}
	for k, it := range rec.Items {
		if go_[k] {
			continue
		}
		for _, f := range it.Files {
			holder[f.Path] = k
		}
	}
	listed := map[string]bool{}
	seen := map[string]bool{}
	for _, k := range plan.Items {
		for _, f := range rec.Items[k].Files {
			listed[f.Path] = true
			if seen[f.Path] {
				continue
			}
			seen[f.Path] = true
			abs, err := safeJoin(dir, filepath.FromSlash(f.Path))
			if err != nil {
				plan.Kept = append(plan.Kept, KeptFile{f.Path, "it is outside the install folder"})
				continue
			}
			if other, shared := holder[f.Path]; shared {
				plan.Kept = append(plan.Kept, KeptFile{f.Path, "still needed by " + other})
				continue
			}
			if rec.SharedModels != "" && strings.HasPrefix(f.Path, "models/") {
				plan.Kept = append(plan.Kept, KeptFile{f.Path, "it is in the shared folder of the models (" + rec.SharedModels + "): other installs may use it"})
				continue
			}
			fi, err := os.Lstat(abs)
			switch {
			case errors.Is(err, os.ErrNotExist):
				continue // already gone
			case err != nil:
				plan.Kept = append(plan.Kept, KeptFile{f.Path, err.Error()})
			case fi.Mode()&os.ModeSymlink != 0:
				plan.Files = append(plan.Files, f.Path) // a link goes as a link
			case !fi.Mode().IsRegular():
				plan.Kept = append(plan.Kept, KeptFile{f.Path, "it is not a file"})
			case fi.Size() != f.Size:
				plan.Kept = append(plan.Kept, KeptFile{f.Path, "it was changed after it was installed"})
			default:
				plan.Files = append(plan.Files, f.Path)
				plan.FreedBytes += fi.Size()
			}
		}
	}
	// what in the folder is not the install: the person's. Every recorded file of every item (also of those that stay) is the install's.
	every := map[string]bool{}
	for _, it := range rec.Items {
		for _, f := range it.Files {
			every[f.Path] = true
		}
	}
	if d := dataOf(dir, every, rec.Preexisting); d != nil {
		plan.Data = d
	}
	// the icons go with the uninstall of everything, the ones that are still what the setup wrote; one the person changed stays, and it is said
	plan.Icons = []string{}
	if plan.Everything {
		for _, e := range rec.Launchers {
			if filepath.Base(e.Path) == launcher.Folder {
				continue // the folder of icons inside the install folder: it is not something to show
			}
			switch gone, why := launcher.Check(dir, e); {
			case gone:
			case why != "":
				plan.Kept = append(plan.Kept, KeptFile{e.Path, why})
			default:
				plan.Icons = append(plan.Icons, e.Path)
			}
		}
	}
	return plan, nil
}

// dataOf lists what is in dir and is neither recorded, nor a file of setup itself, nor something that was there before the first install (preexisting), one entry per top-level name (a folder counts as one, with its size);
// inside bin/ it lists the files one by one, because that folder holds the install and what the person added to it side by side. models/ is not data at all: what is in it and the record does not list was not Veritmo's to delete.
func dataOf(dir string, recorded map[string]bool, preexisting []string) []DataEntry {
	skip := map[string]bool{".partial": true, launcher.Folder: true}
	for _, n := range preexisting {
		skip[n] = true // it was there before Veritmo: not its data to offer for deletion
	}
	for _, f := range setupFiles {
		skip[f] = true
	}
	var out []DataEntry
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		name := e.Name()
		if skip[name] || strings.HasSuffix(name, ".tmp") {
			continue
		}
		if e.IsDir() && name == "models" {
			// what is in the folder of models and the record does not list was not put there by Veritmo (models that were already there, the person's own):
			// it is never offered as data, so that no uninstall, not even the one that deletes the data, takes it away. Deleting one is done from Models.
			continue
		}
		if e.IsDir() && name == "bin" {
			_ = filepath.WalkDir(filepath.Join(dir, name), func(p string, d os.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return nil
				}
				rel, _ := filepath.Rel(dir, p)
				rel = filepath.ToSlash(rel)
				if recorded[rel] {
					return nil
				}
				if fi, err := d.Info(); err == nil {
					out = append(out, DataEntry{rel, fi.Size()})
				}
				return nil
			})
			continue
		}
		if recorded[name] {
			continue
		}
		out = append(out, DataEntry{name, sizeOf(filepath.Join(dir, name))})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func sizeOf(path string) int64 {
	var n int64
	_ = filepath.WalkDir(path, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

// Remove carries out a plan: it deletes the files of the plan (never anything outside the folder, never anything the plan did not list), takes the items
// out of the record and of the state, removes the folders that are left empty, and, when every item went, the files of setup itself and the folder
// if it ends empty. withData also removes the person's data listed in the plan, but only when every item goes; without it that stays.
func Remove(ctx context.Context, dir string, plan RemovalPlan, withData bool) error {
	_, err := RemoveReport(ctx, dir, plan, withData)
	return err
}

// RemoveReport is Remove that also says which icons it found and could not take away (one the person changed or that the system would not let go): the
// removal is done, and these are what is left of it.
func RemoveReport(ctx context.Context, dir string, plan RemovalPlan, withData bool) (leftIcons []KeptFile, err error) {
	leftIcons = []KeptFile{}
	if dir == "" || dir == string(filepath.Separator) {
		return leftIcons, errors.New("setup: no install folder")
	}
	rec, ok := LoadRecord(dir)
	if !ok {
		return leftIcons, ErrNoRecord
	}
	for _, rel := range plan.Files {
		if err := ctx.Err(); err != nil {
			return leftIcons, err
		}
		abs, err := safeJoin(dir, filepath.FromSlash(rel))
		if err != nil {
			continue // the plan was made from a record that lists it; a path that leaves the folder is never removed
		}
		if err := os.Remove(abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			return leftIcons, fmt.Errorf("removing %s: %w", rel, err)
		}
		pruneEmpty(dir, filepath.Dir(abs))
	}
	st := loadState(dir)
	for _, k := range plan.Items {
		delete(rec.Items, k)
		delete(st.Items, k)
	}
	if plan.Everything {
		leftIcons = removeIcons(dir, rec) // the icons, listed or not: the app, the shortcut, the folder of icons; what the person changed stays, and is said
		if rec.Registry != "" {
			removeUninstallEntry() // the entry of Windows' list of apps, so that it does not stay pointing at what is gone
		}
		for _, f := range setupFiles {
			_ = os.Remove(filepath.Join(dir, f))
		}
		_ = os.RemoveAll(filepath.Join(dir, ".partial"))
	} else {
		if err := rec.save(dir); err != nil {
			return leftIcons, err
		}
		if err := st.save(dir); err != nil {
			return leftIcons, err
		}
	}
	if withData && plan.Everything { // the person's data goes only with an uninstall of everything: removing one item never takes it
		for _, d := range plan.Data {
			abs, err := safeJoin(dir, filepath.FromSlash(d.Path))
			if err != nil || underLink(dir, abs) {
				continue // an entry that sits behind a link (models/ moved to another disk, say) is on that other disk: not ours to empty
			}
			if fi, err := os.Lstat(abs); err == nil && fi.IsDir() { // Lstat: a link is not a folder here, it is unlinked and what it points to stays
				_ = os.RemoveAll(abs)
			} else {
				_ = os.Remove(abs)
			}
			pruneEmpty(dir, filepath.Dir(abs))
		}
	}
	if plan.Everything {
		pruneEmptyTree(dir) // the packages bring empty folders (bin/pkgconfig…): no file lists them, and they would keep the folder alive
		_ = os.Remove(dir)  // only if it is empty: os.Remove refuses a folder that holds anything
	}
	return leftIcons, nil
}

// removeIcons takes away the icons of the install in dir: the ones its record lists and, for an install made by an older version, the ones that are in the
// known places and open this folder though nothing lists them. It returns what it found and could not remove.
func removeIcons(dir string, rec Record) []KeptFile {
	out := []KeptFile{}
	_, left := launcher.Remove(dir, rec.Launchers)
	var keep []string
	for _, l := range left {
		out = append(out, KeptFile{l.Path, l.Reason})
		keep = append(keep, l.Path)
	}
	_, swept := sweepIcons(dir, keep) // what was just left stays, though it still opens this folder
	for _, l := range swept {
		out = append(out, KeptFile{l.Path, l.Reason})
	}
	return out
}

// sweepIcons looks for the icons of the install in the known places of this system (a variable so that a test does not touch the real home folder).
var sweepIcons = func(dir string, keep []string) ([]string, []launcher.Left) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil
	}
	return launcher.Sweep(launcher.Options{System: runtime.GOOS, Dir: dir, Home: home, Keep: keep})
}

// removeUninstallEntry takes the entry of Windows' list of installed apps away (a variable so that a test does not need Windows). Best effort: a key that
// cannot be removed leaves an entry whose button says there is nothing to remove, which is harmless.
var removeUninstallEntry = func() {
	_ = launcher.UnregisterUninstall(launcher.Options{System: runtime.GOOS})
}

// underLink says whether a folder between root and path (path itself not counted) is a symbolic link: what is under it is somewhere else.
func underLink(root, path string) bool {
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || rel == "." {
		return false
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		if fi, err := os.Lstat(cur); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// pruneEmptyTree removes every folder under root that holds nothing, the deepest first (root stays). os.Remove refuses a folder with anything in it, so a
// file of the person is never touched, and the folders that hold one stay.
func pruneEmptyTree(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != root && d.Type()&os.ModeSymlink == 0 {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		_ = os.Remove(d)
	}
}

// pruneEmpty removes dir and its parents while they are empty, up to (not including) root.
func pruneEmpty(root, dir string) {
	for dir != root && strings.HasPrefix(dir, root+string(filepath.Separator)) {
		if err := os.Remove(dir); err != nil { // fails when it is not empty: that is the stop
			return
		}
		dir = filepath.Dir(dir)
	}
}

// RemoveIcons takes away the icons and the entry of the list of apps that an install made by the archive left (the app and the shortcuts of the launcher), and
// forgets them in the record: the desktop app has its own icon and entry, and two for one Veritmo would be one too many. What the record lists and what the
// known places hold for this folder both go; one the person changed stays and is returned. The install itself is not touched. A folder with no record has
// nothing to do.
func RemoveIcons(dir string) (removed int, left []KeptFile, err error) {
	rec, ok := LoadRecord(dir)
	if !ok {
		return 0, nil, nil
	}
	gone, listed := launcher.Remove(dir, rec.Launchers)
	removed = len(gone)
	for _, l := range listed {
		left = append(left, KeptFile{l.Path, l.Reason})
	}
	swept, sweptLeft := sweepIcons(dir, nil)
	removed += len(swept)
	for _, l := range sweptLeft {
		left = append(left, KeptFile{l.Path, l.Reason})
	}
	if rec.Registry != "" {
		removeUninstallEntry() // the entry of Windows' list of apps that the archive's setup wrote
		removed++
	}
	if len(rec.Launchers) == 0 && rec.Registry == "" {
		return removed, left, nil
	}
	rec.Launchers, rec.Registry = nil, ""
	return removed, left, rec.save(dir)
}
