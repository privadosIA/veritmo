package folders

// plan.go: which files a change copies and where they go (spec folder-choice). The models are a folder copied as it is. The projects are kept in three
// ways (inside the install, in a media folder with links into it, moved whole where links cannot be made), and a change between two of them maps the pieces
// of each project from the layout it is in to the layout it goes to.

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"veritmo/internal/platform/media"
)

// Where is the folder a role is kept in now.
type Where struct {
	Role   Role
	Layout Layout // of the projects
	// Root is the models folder, or the projects folder (inside, whole) or the media folder (links).
	Root string
	// Library are the folders of what belongs to no project, by name, when they are kept outside any media folder (the layout inside): they are
	// moved into _library/<name> when the projects go to a media folder.
	Library map[string]string
}

// ErrNoLayoutChange is a change of the projects between layouts that is not made.
var ErrNoLayoutChange = errors.New("the projects cannot go back inside the installation from here: choose another folder")

func resolvedRoot(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// partSrc is where a piece of a project is in the layout it is kept in.
func partSrc(layout Layout, root, id string, p media.Part) string {
	if layout == LayoutLinks {
		return filepath.Join(root, id, filepath.FromSlash(p.Target))
	}
	return filepath.Join(root, id, p.Name)
}

// partDst is where it goes, relative to the destination.
func partDst(layout Layout, id string, p media.Part) string {
	if layout == LayoutLinks {
		return id + "/" + p.Target
	}
	return id + "/" + p.Name
}

// BuildTree lists what a change from `from` to a folder with the layout dstLayout copies. catalogSHA gives the digest the catalog knows for a model
// file, by its path in the models folder ("" when it does not say).
func BuildTree(fsys FS, from Where, dstLayout Layout, projects []string, catalogSHA func(rel string, size int64) string) (Tree, error) {
	var t Tree
	t.guard = []string{from.Root}
	for _, l := range from.Library {
		t.guard = append(t.guard, l)
	}
	switch from.Role {
	case Models:
		if err := WalkTree(fsys, resolvedRoot(from.Root), relTo(resolvedRoot(from.Root), ""), &t); err != nil {
			return t, err
		}
		for i := range t.Entries {
			if catalogSHA != nil {
				t.Entries[i].SHA256 = catalogSHA(t.Entries[i].Rel, t.Entries[i].Size)
			}
		}
		// the voices of the install (voices/) are kept in the models folder, in voices/
		names := make([]string, 0, len(from.Library))
		for n := range from.Library {
			names = append(names, n)
		}
		sort.Strings(names)
		models := resolvedRoot(from.Root)
		for _, n := range names {
			base := resolvedRoot(from.Library[n])
			if _, err := fsys.Stat(base); err != nil || isUnder(base, models) {
				continue // not there, or already inside the models folder that was walked
			}
			if err := WalkTree(fsys, base, relTo(base, n), &t); err != nil {
				return t, err
			}
		}
		return t, nil
	}
	if dstLayout == LayoutInside || (from.Layout == LayoutLinks && dstLayout == LayoutInside) {
		return t, ErrNoLayoutChange
	}
	ids := append([]string(nil), projects...)
	sort.Strings(ids)
	for _, id := range ids {
		for _, p := range media.Parts {
			if p.Name == "tmp" {
				continue // what a run leaves is not kept
			}
			src := partSrc(from.Layout, from.Root, id, p)
			if _, err := fsys.Stat(src); err != nil {
				continue
			}
			base := resolvedRoot(src)
			if err := WalkTree(fsys, base, relTo(base, partDst(dstLayout, id, p)), &t); err != nil {
				return t, err
			}
		}
		// scenes.yaml.* (the backups of the scenes) are plain files next to scenes.yaml
		dir := filepath.Join(from.Root, id)
		if from.Layout == LayoutLinks {
			dir = filepath.Join(dir, "config")
		}
		matches, _ := filepath.Glob(filepath.Join(dir, "scenes.yaml.*"))
		for _, m := range matches {
			fi, err := fsys.Stat(m)
			if err != nil || !fi.Mode().IsRegular() {
				continue
			}
			rel := id + "/" + filepath.Base(m)
			if dstLayout == LayoutLinks {
				rel = id + "/config/" + filepath.Base(m)
			}
			t.Entries = append(t.Entries, Entry{Rel: rel, Src: m, Size: fi.Size(), MTime: fi.ModTime(), Mode: fi.Mode().Perm()})
			t.Bytes += fi.Size()
		}
	}
	// what belongs to no project goes with them where it can be linked from
	if dstLayout == LayoutLinks {
		lib := map[string]string{}
		for n, d := range from.Library {
			lib[n] = d
		}
		if from.Layout == LayoutLinks {
			if entries, err := os.ReadDir(filepath.Join(from.Root, media.LibraryDir)); err == nil {
				for _, e := range entries {
					if e.IsDir() {
						lib[e.Name()] = filepath.Join(from.Root, media.LibraryDir, e.Name())
					}
				}
			}
		}
		names := make([]string, 0, len(lib))
		for n := range lib {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			base := resolvedRoot(lib[n])
			if _, err := fsys.Stat(base); err != nil {
				continue
			}
			if err := WalkTree(fsys, base, relTo(base, media.LibraryDir+"/"+n), &t); err != nil {
				return t, err
			}
		}
	} else if from.Layout == LayoutLinks || len(from.Library) > 0 {
		t.Skipped = append(t.Skipped, media.LibraryDir+" (what belongs to no project stays where it is: this system cannot make links)")
	}
	return t, nil
}

// relTo names the files under base as prefix/<their path under base> ("" prefix: their path alone). base itself is prefix (a folder: made; a file: it).
func relTo(base, prefix string) func(string) string {
	return func(p string) string {
		r, err := filepath.Rel(base, p)
		if err != nil {
			return ""
		}
		r = filepath.ToSlash(r)
		switch {
		case r == ".":
			return prefix
		case prefix == "":
			return r
		}
		return prefix + "/" + r
	}
}

// ProjectIDs are the projects of a folder: the folders with a scenes.yaml (a file or a link), at the root of the projects folder or, with links, of the
// media folder (where they hold it in config/).
func ProjectIDs(layout Layout, root string) []string {
	if layout != LayoutLinks {
		return media.Projects(root)
	}
	entries, _ := os.ReadDir(root)
	var out []string
	for _, e := range entries {
		if !e.IsDir() || e.Name() == media.LibraryDir || !media.ValidID(e.Name()) {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), "config", "scenes.yaml")); err == nil {
			out = append(out, e.Name())
		}
	}
	return out
}

// Paths are the destination names of the files of the tree.
func (t Tree) Paths() []string {
	out := make([]string, 0, len(t.Entries))
	for _, e := range t.Entries {
		out = append(out, e.Rel)
	}
	return out
}

func isUnder(p, root string) bool {
	r, err := filepath.Rel(root, p)
	return err == nil && (r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))))
}
