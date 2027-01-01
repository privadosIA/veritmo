package folders

// old.go: the folder that a change left (spec folder-choice, "The old folder is never deleted by the change"). Deleting it is another act: it asks for the
// path to be typed, it needs the copy to have been checked, it looks again at every file before removing it, and it removes only what was copied.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"veritmo/internal/platform/media"
)

// oldDirs are the folders that hold what the change left, to show and to delete.
func oldDirs(r *record) []string {
	w := r.OldWhere
	if w == nil {
		return nil
	}
	if r.Aside != "" {
		return []string{r.Aside}
	}
	dirs := []string{w.Root}
	if w.Role == Models {
		names := make([]string, 0, len(w.Library))
		for n := range w.Library {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if _, err := os.Stat(w.Library[n]); err == nil && !isUnder(resolvedRoot(w.Library[n]), resolvedRoot(w.Root)) {
				dirs = append(dirs, w.Library[n])
			}
		}
	}
	return dirs
}

// displayOld is the path the person types to confirm.
func displayOld(r *record) string {
	if d := oldDirs(r); len(d) > 0 {
		return d[0]
	}
	return ""
}

func treeSize(dir string) (bytes int64, files int) {
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == media.Marker {
			return nil // the mark of the folder is Veritmo's, not a file of the person's
		}
		if fi, e := d.Info(); e == nil && fi.Mode().IsRegular() {
			bytes += fi.Size()
			files++
		}
		return nil
	})
	return
}

// oldFolder describes the old folder of a record; the caller holds the lock.
func (m *Manager) oldFolder(r *record) *OldFolder {
	dirs := oldDirs(r)
	if len(dirs) == 0 {
		return nil
	}
	of := &OldFolder{Dir: dirs[0], Verified: r.Job.Mode == Copy && r.Job.Verified, References: len(r.Job.References)}
	for _, d := range dirs {
		b, n := treeSize(d)
		of.Bytes += b
		of.Files += n
	}
	if rm := m.removalCopy(); rm != nil && rm.State == RemovalRunning {
		of.Removal = rm
	}
	of.Blockers = m.blockers(r, dirs)
	of.CanDelete = len(of.Blockers) == 0
	if others, known := OthersUsing(dirs[0], InstallID(m.h.Hostname, m.h.InstallDir), r.Job.Role); known {
		for _, o := range others {
			of.SharedBy = append(of.SharedBy, User{Host: o.Host, InstallDir: o.InstallDir, LastSeen: o.LastSeen})
		}
	}
	return of
}

// blockers are why the old folder cannot be deleted now. "shared" is a blocker that is accepted, not one that cannot be lifted.
func (m *Manager) blockers(r *record, dirs []string) []string {
	var b []string
	switch {
	case r.Job.Mode != Copy:
		b = append(b, "not_copied")
	case !r.Job.Verified:
		b = append(b, "not_verified")
	}
	if m.cancel != nil {
		b = append(b, "job_running")
	}
	if m.rmCancel != nil {
		b = append(b, "removing")
	}
	if r.Job.State != StateDone {
		b = append(b, "in_use")
	}
	if len(r.Job.References) > 0 {
		b = append(b, "references")
	}
	if len(dirs) > 0 {
		if others, known := OthersUsing(dirs[0], InstallID(m.h.Hostname, m.h.InstallDir), r.Job.Role); !known || len(others) > 0 {
			b = append(b, "shared")
		}
	}
	return b
}

// StartDeleteOld starts, in the background, the deletion of the old folder that the last change left. What can be refused is refused here, at once; what
// takes long (reading the files to be sure that each has its copy) goes on whoever asked: closing the page or the console does not stop it. Asking again for
// one that was cut or interrupted goes on with what is left.
func (m *Manager) StartDeleteOld(ctx context.Context, req DeleteOldRequest) (Removal, error) {
	m.mu.Lock()
	r := m.rec
	if r == nil || r.Job.Role != req.Role || !r.Switched || r.Reverted || r.OldDeleted || r.OldWhere == nil {
		m.mu.Unlock()
		return Removal{}, conflict("not_verified", "there is no old folder left by a change of this folder")
	}
	dirs := oldDirs(r)
	typed := filepath.Clean(strings.TrimSpace(req.Confirm))
	if len(dirs) == 0 || !sameFolder(goos(), typed, filepath.Clean(dirs[0])) {
		m.mu.Unlock()
		return Removal{}, &Refusal{Status: 422, Code: "validation_failed", Message: "confirm must be the old path typed as it is: " + displayOld(r)}
	}
	blockers := m.blockers(r, dirs)
	rec := *r
	m.mu.Unlock()

	for _, b := range blockers {
		switch b {
		case "not_copied", "not_verified":
			return Removal{}, conflict("not_verified", "the copy was not checked, or there was none: the old folder is not deleted")
		case "job_running":
			return Removal{}, conflict("job_running", "a change is in progress")
		case "removing":
			return Removal{}, conflict("job_running", "the old folder is being deleted already")
		case "in_use":
			return Removal{}, conflict("in_use", "the old folder is still the one in use until the server has restarted with the new one")
		}
	}
	// the paths that name the old folder, looked for again now: one that was made since would break
	if refs := m.scanRefs(&rec, rec.Job.From, rec.Job.To); len(refs) > 0 {
		m.mu.Lock()
		r.Job.References = refs
		m.save()
		m.mu.Unlock()
		return Removal{}, conflict("references", fmt.Sprintf("%d files or rows still name the old folder: deleting it would break them (first: %s)", len(refs), refs[0].Where))
	}
	for _, b := range blockers {
		if b == "shared" && !accepted(req.Accept, "shared") {
			msg := "another install uses this folder, or who uses it cannot be known (its mark cannot be read): deleting it could break that install"
			if others, known := OthersUsing(dirs[0], InstallID(m.h.Hostname, m.h.InstallDir), rec.Job.Role); known && len(others) > 0 {
				names := []string{}
				for _, o := range others {
					names = append(names, strings.TrimSpace(o.Host+" "+o.InstallDir))
				}
				msg = "this folder is used by another install: " + strings.Join(names, ", ") + ". Deleting it would break that install"
			}
			return Removal{}, conflict("shared", msg)
		}
	}

	m.mu.Lock()
	if m.rmCancel != nil { // somebody asked in between
		m.mu.Unlock()
		return Removal{}, conflict("job_running", "the old folder is being deleted already")
	}
	r.Job.References = nil
	now := m.h.Now()
	rm := &Removal{Role: r.Job.Role, State: RemovalRunning, Phase: "checking", Left: []string{}, StartedAt: now, UpdatedAt: now}
	if p := r.Removal; p != nil && (p.State == RemovalCancelled || p.State == RemovalInterrupted || p.State == RemovalFailed) {
		rm.RemovedFiles, rm.RemovedBytes = p.RemovedFiles, p.RemovedBytes // what was deleted before counts
	}
	r.Removal = rm
	rctx, cancel := context.WithCancel(context.Background()) // not the request's: the work does not end with it
	m.rmCancel, m.rmDone = cancel, make(chan struct{})
	done := m.rmDone
	m.save()
	snap := *rm
	m.mu.Unlock()

	go func() {
		defer close(done)
		out, err := m.removeCopied(rctx, &rec, dirs)
		m.mu.Lock()
		defer m.mu.Unlock()
		rm.RemovedFiles += out.Files
		rm.RemovedBytes += out.Bytes
		rm.Left, rm.LeftMore, rm.Phase, rm.Current = out.Left, out.LeftMore, "", ""
		rm.UpdatedAt = m.h.Now()
		switch {
		case err == nil:
			rm.State, rm.CanResume = RemovalDone, false
			r.OldDeleted = true
			_ = os.Remove(m.manifestPath())
		case errors.Is(err, context.Canceled):
			rm.State, rm.CanResume = RemovalCancelled, true
		default:
			rm.State, rm.CanResume = RemovalFailed, true
			rm.Error = &JobError{Code: "delete_failed", Message: err.Error()}
		}
		m.rmCancel = nil
		m.save()
	}()
	return snap, nil
}

// Removal is the last deletion of an old folder, or nil when there was none.
func (m *Manager) Removal() *Removal {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rec == nil || m.rec.Removal == nil {
		return nil
	}
	x := *m.rec.Removal
	return &x
}

// CancelRemoval cuts the deletion that goes on: what was deleted stays deleted, and asking again goes on.
func (m *Manager) CancelRemoval() (Removal, error) {
	m.mu.Lock()
	cancel, done := m.rmCancel, m.rmDone
	m.mu.Unlock()
	if cancel == nil {
		return Removal{}, conflict("nothing_to_cancel", "the old folder is not being deleted")
	}
	cancel()
	<-done
	return *m.Removal(), nil
}

// WaitRemoval waits for the deletion that goes on to end (for tests and for the command line, which stays until it is done).
func (m *Manager) WaitRemoval() {
	m.mu.Lock()
	done := m.rmDone
	m.mu.Unlock()
	if done != nil {
		<-done
	}
}

// DeleteOld deletes the old folder and waits for it: for what cannot show progress. A deletion that stops before its end is an error.
func (m *Manager) DeleteOld(ctx context.Context, req DeleteOldRequest) (Removed, error) {
	if _, err := m.StartDeleteOld(ctx, req); err != nil {
		return Removed{}, err
	}
	m.WaitRemoval()
	rm := m.Removal()
	if rm == nil || rm.State != RemovalDone {
		msg := "the deletion did not end"
		if rm != nil && rm.Error != nil {
			msg = rm.Error.Message
		}
		return Removed{}, errors.New(msg)
	}
	return Removed{Files: rm.RemovedFiles, Bytes: rm.RemovedBytes, Left: rm.Left, LeftMore: rm.LeftMore}, nil
}

// removeCopied removes from the old folder the files whose copy in the new one is the same, then the folders left empty.
func (m *Manager) removeCopied(ctx context.Context, r *record, dirs []string) (Removed, error) {
	var out Removed
	layout := r.DstLayout
	if r.Job.Role == Models {
		layout = ""
	}
	tree, err := BuildTree(m.h.FS, *r.OldWhere, layout, ProjectIDs(r.OldWhere.Layout, r.OldWhere.Root), m.h.CatalogSHA)
	if err != nil {
		return out, err
	}
	c := &Copier{FS: m.h.FS, Dst: r.Job.To, HashAll: r.Job.Role == Media, Guard: guardsOf(r, dirs)}
	if man, err := OpenManifest(m.manifestPath()); err == nil {
		c.Manifest = man
		defer func() { _ = man.Close() }()
	}
	m.progressRemoval(func(x *Removal) {
		x.FilesTotal, x.BytesTotal, x.FilesDone, x.BytesDone = len(tree.Entries), tree.Bytes, 0, 0
	})
	var left []string
	for _, e := range tree.Entries {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		m.progressRemoval(func(x *Removal) { x.Current = e.Rel })
		step := func() { m.progressRemoval(func(x *Removal) { x.FilesDone++; x.BytesDone += e.Size }) }
		dst := filepath.Join(r.Job.To, filepath.FromSlash(e.Rel))
		if c.leads(dst, e) { // looked at again before each deletion: a link to this very file is not a copy of it
			left = append(left, e.Rel+" (the new one is a link to the old one: it is not a copy)")
			step()
			continue
		}
		fi, err := m.h.FS.Stat(dst)
		if err != nil {
			left = append(left, e.Rel+" (not in the new folder)")
			step()
			continue
		}
		same, err := c.same(ctx, e, dst, fi)
		if err != nil || !same {
			left = append(left, e.Rel+" (differs from the new folder)")
			step()
			continue
		}
		// a model the catalog has no digest for cannot be downloaded again: the size and the time are not enough to delete the only one that can be
		// read; its content is compared with what the copy wrote
		if r.Job.Role == Models && e.SHA256 == "" {
			if ok, why := m.sameContent(ctx, c, e, dst); !ok {
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				left = append(left, e.Rel+" ("+why+")")
				step()
				continue
			}
		}
		if err := m.h.FS.Remove(e.Src); err != nil && !errors.Is(err, fs.ErrNotExist) {
			left = append(left, e.Rel+" ("+err.Error()+")")
			step()
			continue
		}
		step()
		out.Files++
		out.Bytes += e.Size
	}
	m.progressRemoval(func(x *Removal) { x.Phase, x.Current = "deleting", "" })
	for _, d := range dirs {
		// what is still there that the copy did not have: the person's, or made since
		_ = filepath.WalkDir(d, func(p string, de fs.DirEntry, err error) error {
			if err == nil && !de.IsDir() && de.Name() != media.Marker {
				rel, _ := filepath.Rel(d, p)
				left = append(left, filepath.ToSlash(rel))
			}
			return nil
		})
		_ = ReleaseUse(d, InstallID(m.h.Hostname, m.h.InstallDir), r.Job.Role)
		removeEmptyDirs(d)
		if _, err := os.Lstat(d); errors.Is(err, fs.ErrNotExist) { // the folder is gone: its mark is not missing, so it is forgotten (made again, empty, it is not a mount that is off)
			media.Forget(m.statePath(), d)
		}
	}
	sort.Strings(left)
	left = slices.Compact(left)
	out.Left = first(left, 20)
	if len(left) > 20 {
		out.LeftMore = len(left) - 20
	}
	if out.Left == nil {
		out.Left = []string{}
	}
	return out, nil
}

// removeEmptyDirs removes the folders under root that hold nothing, then root itself when only its mark is left in it.
func removeEmptyDirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		if d == root {
			if entries, err := os.ReadDir(d); err == nil && len(entries) == 1 && entries[0].Name() == media.Marker {
				_ = os.Remove(filepath.Join(d, media.Marker))
			}
		}
		_ = os.Remove(d) // fails when it is not empty, which is what is wanted
	}
}

// guardsOf are the folders a copy took things out of: where they are now, and where they were before they were put aside.
func guardsOf(r *record, dirs []string) []string {
	g := append([]string{}, dirs...)
	g = append(g, r.OldFrom...)
	g = append(g, r.Job.From)
	if r.OldWhere != nil {
		g = append(g, r.OldWhere.Root)
		for _, l := range r.OldWhere.Library {
			g = append(g, l)
		}
	}
	// the place the old one was at is a link to the new one once the server has restarted: that is not the old folder, it is where the copy is
	to := realPath(r.Job.To)
	out := g[:0]
	for _, x := range g {
		if x != "" && !Within(goos(), realPath(x), to) {
			out = append(out, x)
		}
	}
	return out
}

func (m *Manager) progressRemoval(f func(*Removal)) {
	m.mu.Lock()
	if m.rec != nil && m.rec.Removal != nil && m.rec.Removal.State == RemovalRunning {
		f(m.rec.Removal)
		m.rec.Removal.UpdatedAt = m.h.Now()
	}
	m.mu.Unlock()
}

// sameContent says whether the file at dst has the content the old one has: the digest the copy wrote in the manifest when the old file has not changed
// since, and otherwise the digest of the old file read now. The new file is always read.
func (m *Manager) sameContent(ctx context.Context, c *Copier, e Entry, dst string) (bool, string) {
	want := ""
	if d, ok := c.manifestKnows(e.Rel); ok && d.SrcSize == e.Size && sameTime(d.SrcMTime, e.MTime) {
		want = d.SHA256
	}
	if want == "" {
		w, err := hashFile(ctx, m.h.FS, e.Src)
		if err != nil {
			return false, "cannot be read: " + err.Error()
		}
		want = w
	}
	got, err := hashFile(ctx, m.h.FS, dst)
	if err != nil {
		return false, "the new one cannot be read: " + err.Error()
	}
	if got != want {
		return false, "its content differs from the new one"
	}
	return true, ""
}

// removalCopy is the last deletion as the view shows it; the caller holds the lock.
func (m *Manager) removalCopy() *Removal {
	if m.rec == nil || m.rec.Removal == nil {
		return nil
	}
	x := *m.rec.Removal
	return &x
}

// oldThatStays is the warning for a change of one folder that is about to start while the folder that the last change of the OTHER one left is still there: a
// change keeps one old folder, so the next one makes Veritmo forget this one. It stays where it is, with what it holds, and nobody offers to delete it: it has to be deleted by hand. nil when
// there is none (it was deleted, or the last change was gone back on, or it is not there any more).
func (m *Manager) oldThatStays(changing Role) *Problem {
	m.mu.Lock()
	r := m.rec
	if r == nil || r.Job.Role == changing || !r.Switched || r.Reverted || r.OldDeleted || r.OldWhere == nil || r.Job.State != StateDone {
		m.mu.Unlock()
		return nil
	}
	dirs, role := oldDirs(r), r.Job.Role
	m.mu.Unlock()
	if len(dirs) == 0 {
		return nil
	}
	if _, err := os.Stat(dirs[0]); err != nil {
		return nil
	}
	// the size is read for the message, but a folder that does not answer must not hold the check back
	type size struct {
		bytes int64
		files int
	}
	got := make(chan size, 1)
	go func() {
		var s size
		for _, d := range dirs {
			b, n := treeSize(d)
			s.bytes, s.files = s.bytes+b, s.files+n
		}
		got <- s
	}()
	var s size
	select {
	case s = <-got:
	case <-time.After(3 * time.Second):
	}
	what := "of the projects"
	if role == Models {
		what = "of the models"
	}
	msg := fmt.Sprintf("the old folder %s (%s) stays where it is: this change makes Veritmo forget it, and it will have to be deleted by hand", what, dirs[0])
	if s.bytes > 0 {
		msg = fmt.Sprintf("the old folder %s (%s, %s in %d files) stays where it is: this change makes Veritmo forget it, and it will have to be deleted by hand", what, dirs[0], human(s.bytes), s.files)
	}
	return &Problem{Code: CodeOldStays, Message: msg, Detail: &Detail{Other: dirs[0], Role: role, Bytes: s.bytes, Files: s.files}}
}
