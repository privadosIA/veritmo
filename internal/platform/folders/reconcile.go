package folders

// reconcile.go: the links of the install made again at every start from the choice (spec folder-choice, "The links are made again at every start from the
// choice"). Doing it again changes nothing, so a cut between saving the choice and changing the links is healed by the next start.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"veritmo/internal/platform/media"
)

// ReconcileInput says what the links must be and what they were.
type ReconcileInput struct {
	Goos string
	// InstallDir is where models/ and voices are, ProjectsDir where the projects are.
	InstallDir, ProjectsDir string
	// Models is the folder the models are in ("" while inside the install), Media the media folder ("" when the projects are inside or whole).
	Models, Media string
	// LibraryLinks are the folders of what belongs to no project and where they go in the media folder.
	LibraryLinks []media.Link
	// From are the folders the choice replaced: a link that leads into one of them is the one to move. Aside is where what was kept in the install is put
	// when a link takes its place (never deleted); it is only used when AllowAside says the copy was checked.
	From       []string
	Aside      string
	AllowAside bool
	// UseThere says the change took the folder as it was (nothing was copied): the projects and the models that are in the install and not there are put aside
	// on purpose, with the person's say-so. What belongs to no project is never put aside without its copy.
	UseThere bool
	// Projects are the projects whose parts are linked.
	Projects []string
}

// The reasons a link was not made (Note.Reason).
const (
	NoteNotWhole       = "not_whole"       // the folder has files the destination does not (First is the first): it stays and nothing was linked
	NoteRealFolder     = "real_folder"     // a real folder or file is where the link goes and the copy was not checked to put it aside: it stays
	NoteLeadsElsewhere = "leads_elsewhere" // a link of the person's to somewhere else: left as it is
)

// Note is a link that was not made, with what a screen needs to say it in its own words.
type Note struct {
	Reason string
	// Local is the folder or file of the install that stays, Target where its link would lead, Current where it leads now (leads_elsewhere), First the first
	// file of Local that Target does not have with the same size (not_whole).
	Local, Target, Current, First string
}

// Message is the sentence for the log and for the console.
func (n Note) Message() string {
	switch n.Reason {
	case NoteNotWhole:
		return fmt.Sprintf("%s has files that are not in %s (the first: %s): it stays where it is and nothing was linked", n.Local, n.Target, n.First)
	case NoteRealFolder:
		return fmt.Sprintf("%s is a real folder or file and stays where it is", n.Local)
	case NoteLeadsElsewhere:
		return fmt.Sprintf("%s leads to %s, which is not a folder Veritmo kept: it is left as it is", n.Local, n.Current)
	}
	return ""
}

// Reconcile makes the links. It returns what it did not do and why; an error is a link that could not be made.
func Reconcile(in ReconcileInput) (notes []string, err error) {
	ns, err := ReconcileNotes(in)
	for _, n := range ns {
		notes = append(notes, n.Message())
	}
	return notes, err
}

// ReconcileNotes is Reconcile with each thing it did not do told in parts.
func ReconcileNotes(in ReconcileInput) (notes []Note, err error) {
	var errs []error
	note := func(n Note) {
		if n.Reason != "" {
			notes = append(notes, n)
		}
	}
	if in.Models != "" {
		for _, l := range []media.Link{{Local: filepath.Join(in.InstallDir, "models"), Target: in.Models}, {Local: filepath.Join(in.InstallDir, "voices"), Target: filepath.Join(in.Models, "voices")}} {
			n, e := ensureLink(in.Goos, l.Local, l.Target, in.From, filepath.Join(in.InstallDir, filepath.Base(l.Local)+".migrated"), in.AllowAside, !in.UseThere)
			note(n)
			if e != nil {
				errs = append(errs, e)
			}
		}
	}
	if in.Media != "" {
		for _, id := range in.Projects {
			dir := filepath.Join(in.ProjectsDir, id)
			for _, p := range media.Parts {
				if p.Name == "tmp" && media.LocalTemporaries() {
					continue
				}
				target := filepath.Join(media.Folder(in.Media, id), filepath.FromSlash(p.Target))
				local := filepath.Join(dir, p.Name)
				if _, e := os.Stat(target); e != nil {
					if !p.File && in.AllowAside {
						_ = os.MkdirAll(target, 0o755) // a part that was not copied (tmp, an empty cache) starts empty there
					} else {
						continue
					}
				}
				n, e := ensureLink(in.Goos, local, target, in.From, asideFor(in, filepath.Join("projects", id, p.Name)), in.AllowAside, !in.UseThere && p.Name != "tmp")
				note(n)
				if e != nil {
					errs = append(errs, e)
				}
			}
			// the backups of the scenes are plain files in the media folder next to scenes.yaml
			if in.AllowAside {
				matches, _ := filepath.Glob(filepath.Join(dir, "scenes.yaml.*"))
				for _, m := range matches {
					if fi, e := os.Lstat(m); e == nil && fi.Mode().IsRegular() {
						if _, e := os.Stat(filepath.Join(media.Folder(in.Media, id), "config", filepath.Base(m))); e == nil {
							if to := asideFor(in, filepath.Join("projects", id, filepath.Base(m))); to != "" {
								_ = os.MkdirAll(filepath.Dir(to), 0o755)
								if e := os.Rename(m, uniqueName(to)); e != nil {
									errs = append(errs, e)
								}
							}
						}
					}
				}
			}
		}
		for _, l := range in.LibraryLinks {
			if _, e := os.Stat(l.Target); e != nil && !in.AllowAside {
				continue
			}
			n, e := ensureLink(in.Goos, l.Local, l.Target, in.From, asideFor(in, filepath.Join("library", filepath.Base(l.Local))), in.AllowAside, true)
			note(n)
			if e != nil {
				errs = append(errs, e)
			}
		}
	}
	return notes, errors.Join(errs...)
}

func asideFor(in ReconcileInput, rel string) string {
	if in.Aside == "" {
		return ""
	}
	return filepath.Join(in.Aside, rel)
}

// uniqueName gives a name that is not taken: the one given, or with .2, .3...
func uniqueName(p string) string {
	if _, err := os.Lstat(p); err != nil {
		return p
	}
	for i := 2; ; i++ {
		q := fmt.Sprintf("%s.%d", p, i)
		if _, err := os.Lstat(q); err != nil {
			return q
		}
	}
}

// ensureLink makes local a link to target. What is there decides: nothing, a link; a link to target, nothing to do; a link into one of from, moved to target; a
// link to anywhere else, left (the person's); a real file or folder, put aside under asideTo first when allowAside, and left otherwise.
func ensureLink(goos, local, target string, from []string, asideTo string, allowAside, needCopy bool) (Note, error) {
	fi, err := os.Lstat(local)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if e := os.MkdirAll(filepath.Dir(local), 0o755); e != nil {
			return Note{}, e
		}
		return Note{}, makeLink(target, local)
	case err != nil:
		return Note{}, err
	case fi.Mode()&os.ModeSymlink != 0:
		cur, e := os.Readlink(local)
		if e != nil {
			return Note{}, e
		}
		if !filepath.IsAbs(cur) {
			cur = filepath.Join(filepath.Dir(local), cur)
		}
		if sameFolder(goos, filepath.Clean(cur), filepath.Clean(target)) {
			return Note{}, nil
		}
		for _, f := range from {
			if f != "" && Within(goos, filepath.Clean(cur), f) {
				return Note{}, replaceLink(target, local)
			}
		}
		return Note{Reason: NoteLeadsElsewhere, Local: local, Target: target, Current: cur}, nil
	default:
		if !allowAside || asideTo == "" {
			return Note{Reason: NoteRealFolder, Local: local, Target: target}, nil
		}
		// a folder with files is never taken out of the program unless what is in it is in the destination: a link to a place without them loses them
		if missing := notIn(local, target); needCopy && missing != "" {
			return Note{Reason: NoteNotWhole, Local: local, Target: target, First: missing}, nil
		}
		if e := os.MkdirAll(filepath.Dir(asideTo), 0o755); e != nil {
			return Note{}, e
		}
		if e := os.Rename(local, uniqueName(asideTo)); e != nil {
			return Note{}, e
		}
		return Note{}, makeLink(target, local)
	}
}

// replaceLink makes the link lead to target in one rename, so that there is never a moment without it.
func replaceLink(target, local string) error {
	tmp := local + ".veritmo-new"
	_ = os.Remove(tmp)
	if err := makeLink(target, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, local); err != nil {
		// Windows does not rename over a link that is there
		if e := os.Remove(local); e != nil {
			_ = os.Remove(tmp)
			return err
		}
		return os.Rename(tmp, local)
	}
	return nil
}

// notIn is the first file under local that target does not have with the same size ("" when target has them all). A file is compared with the file.
func notIn(local, target string) string {
	fi, err := os.Stat(local)
	if err != nil {
		return ""
	}
	if !fi.IsDir() {
		if ti, e := os.Stat(target); e != nil || ti.Size() != fi.Size() {
			return filepath.Base(local)
		}
		return ""
	}
	first := ""
	_ = filepath.WalkDir(local, func(p string, d fs.DirEntry, err error) error {
		if err != nil || first != "" || d.IsDir() || d.Name() == media.Marker {
			return nil
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(local, p)
		if ti, e := os.Stat(filepath.Join(target, rel)); e != nil || ti.Size() != info.Size() {
			first = filepath.ToSlash(rel)
		}
		return nil
	})
	return first
}
