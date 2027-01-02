package folders

// manager.go: the change of a folder, from the request to the restart (spec folder-choice). One change at a time. What it keeps about it is in
// folders-job.json next to the database, so that a cut, a crash or a restart leaves it where it was and the same request goes on. It keeps the last change
// of EACH folder (models, media): the old folder of one is not forgotten because the other was changed afterwards, and a change of one never touches the
// record nor the manifest of the other.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"veritmo/internal/platform/disk"
	"veritmo/internal/platform/media"
)

// JobFile is kept next to the database, with the last change of each folder. ManifestFile is what 0.8.0 kept (one for the only change it remembered): it is
// adopted by the folder its record belonged to; from then on each folder has its own (ManifestFileOf).
const (
	JobFile      = "folders-job.json"
	ManifestFile = "folders-job.manifest"
)

// ManifestFileOf is the name of the manifest of the changes of a folder.
func ManifestFileOf(role Role) string { return "folders-job." + string(role) + ".manifest" }

// Host is what the manager needs from the server it lives in. Every function may be nil: it then answers as if there was nothing.
type Host struct {
	DBPath     string
	InstallDir string
	Hostname   string
	// Resolved is what `serve` resolved at start; ProjectsDir the projects directory it was given (already moved by a whole choice).
	Resolved    Resolved
	ProjectsDir string
	FS          FS
	Now         func() time.Time
	// Env is the knowledge of this machine for the check (the manager adds the room a copy needs and the conflicts).
	Env func() Env
	// LocalLibrary are the folders of what belongs to no project that are in the install, by name (music-kits, motions...).
	LocalLibrary func() map[string]string
	// Projects are the ids of the projects the database knows.
	Projects func() []string
	// Busy lists what has to end first: runs, downloads, generations.
	Busy func() []Busy
	// StopEngines stops the services that have models open; it returns their names.
	StopEngines func(ctx context.Context) []string
	// CatalogSHA gives the digest the catalog has for a model file, by its path in the models folder.
	CatalogSHA func(rel string, size int64) string
	// ScanDB looks for the old folder in the database; ScanRoots are the settings folders to look in besides the projects.
	ScanDB    func(needles []string) []Reference
	ScanRoots func() []string
	// Restart says how this server would restart (the manager fills the rest); Exit asks the process to end with the status.
	Restart func() Restart
	Exit    func(code int)
	// Refresh resolves the folders again. Only a process that is not the server gives it (the command line): the server shows what it runs with until it restarts.
	Refresh func() Resolved
}

// record is what is kept of a change.
type record struct {
	Job       Job      `json:"job"`
	Accept    []string `json:"accept,omitempty"`
	DstLayout Layout   `json:"dst_layout,omitempty"`
	Projects  []string `json:"projects,omitempty"`
	// What the change replaced, for going back and for deleting it.
	PrevPick     *Pick     `json:"prev_pick,omitempty"`
	PrevPrevious string    `json:"prev_previous,omitempty"`
	OldWhere     *Where    `json:"old_where,omitempty"`
	OldFrom      []string  `json:"old_from,omitempty"`
	Aside        string    `json:"aside,omitempty"`
	Switched     bool      `json:"switched,omitempty"`
	SwitchedAt   time.Time `json:"switched_at,omitempty"`
	Applied      bool      `json:"applied,omitempty"`
	Reconciled   bool      `json:"reconciled,omitempty"`
	Reverted     bool      `json:"reverted,omitempty"`
	NewPresent   []string  `json:"new_present,omitempty"`
	OldDeleted   bool      `json:"old_deleted,omitempty"`
	// Removal is the last deletion of the old folder.
	Removal *Removal `json:"removal,omitempty"`
}

// jobFile is what folders-job.json holds: the last change of each folder. The file of 0.8.0 was one record (it has "job" at its top) and is read as the
// record of the folder it belongs to.
type jobFile struct {
	Models *record `json:"models,omitempty"`
	Media  *record `json:"media,omitempty"`
}

// Manager changes the folders.
type Manager struct {
	h  Host
	mu sync.Mutex
	// recs is the last change of each folder and last the folder of the one that was started last (the one Job shows); cancel ends the change that runs (there
	// is one at a time); done is closed when the goroutine that runs it ends.
	recs   map[Role]*record
	last   Role
	cancel context.CancelFunc
	done   chan struct{}
	live   Progress
	// rmCancel ends the deletion of an old folder that runs (one at a time), rmRole is the folder whose old one it is; rmDone is closed when the goroutine that
	// runs it ends.
	rmCancel context.CancelFunc
	rmRole   Role
	rmDone   chan struct{}
	saved    time.Time
	// notes are what the links of the last start did not do (a folder that was not set aside because its files are not all in the new one): they are shown
	// by the view and by `veritmo folders`, not only logged. They are made again at every start.
	notes []Problem
}

// NewManager reads what a change left. A change that was going when the server stopped is interrupted.
func NewManager(h Host) *Manager {
	m := &Manager{h: h, recs: map[Role]*record{}}
	if m.h.FS == nil {
		m.h.FS = osFS{}
	}
	if m.h.Now == nil {
		m.h.Now = time.Now
	}
	m.load()
	return m
}

// load reads what the changes left: the file with a record for each folder, or the one record 0.8.0 kept.
func (m *Manager) load() {
	b, err := os.ReadFile(m.jobPath())
	if err != nil {
		return
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(b, &top) != nil {
		return
	}
	if _, old := top["job"]; old { // the file of 0.8.0: one record, whatever folder it was about
		var r record
		if json.Unmarshal(b, &r) == nil && r.Job.Role.Valid() {
			m.recs[r.Job.Role] = normalized(&r)
			m.adoptManifest(r.Job.Role)
		}
	} else {
		var f jobFile
		if json.Unmarshal(b, &f) == nil {
			for role, r := range map[Role]*record{Models: f.Models, Media: f.Media} {
				if r != nil && r.Job.Role == role {
					m.recs[role] = normalized(r)
				}
			}
		}
	}
	// the one that was started last is the one with the latest news
	var at time.Time
	for _, role := range []Role{Models, Media} {
		if r := m.recs[role]; r != nil && (m.last == "" || r.Job.UpdatedAt.After(at)) {
			m.last, at = role, r.Job.UpdatedAt
		}
	}
}

// normalized says what a server that stopped leaves: a change that was going is interrupted, and so is a deletion that was going.
func normalized(r *record) *record {
	switch r.Job.State {
	case StateChecking, StateWaiting, StateCopying, StateVerifying, StateSwitching:
		r.Job.State = StateInterrupted
	}
	if r.Removal != nil && r.Removal.State == RemovalRunning {
		r.Removal.State, r.Removal.CanResume = RemovalInterrupted, true // the server stopped while it deleted: asking again goes on
	}
	return r
}

// adoptManifest gives the manifest of 0.8.0 to the folder whose record it was kept for (the file is renamed, not read: what it says is not touched).
func (m *Manager) adoptManifest(role Role) {
	legacy := filepath.Join(filepath.Dir(m.h.DBPath), ManifestFile)
	if _, err := os.Stat(legacy); err != nil {
		return
	}
	if _, err := os.Stat(m.manifestPath(role)); err == nil {
		return // it has one already: the old one is not put over it
	}
	_ = os.Rename(legacy, m.manifestPath(role))
}

func (m *Manager) jobPath() string { return filepath.Join(filepath.Dir(m.h.DBPath), JobFile) }
func (m *Manager) manifestPath(role Role) string {
	return filepath.Join(filepath.Dir(m.h.DBPath), ManifestFileOf(role))
}
func (m *Manager) statePath() string { return filepath.Join(filepath.Dir(m.h.DBPath), "folders.json") }

// lastRec is the change that was started last (the one Job shows); the caller holds the lock.
func (m *Manager) lastRec() *record { return m.recs[m.last] }

// activeRec is the change that is going or waits for the restart: there is one at most; the caller holds the lock.
func (m *Manager) activeRec() *record {
	for _, role := range []Role{Models, Media} {
		if r := m.recs[role]; r != nil && r.active() {
			return r
		}
	}
	return nil
}

// pendingRec is the change that waits for the restart; the caller holds the lock.
func (m *Manager) pendingRec() *record {
	for _, role := range []Role{Models, Media} {
		if r := m.recs[role]; r != nil && r.Job.State == StateRestartPending {
			return r
		}
	}
	return nil
}

// save writes the records of both folders; the caller holds the lock.
func (m *Manager) save() {
	f := jobFile{Models: m.recs[Models], Media: m.recs[Media]}
	if f.Models == nil && f.Media == nil {
		return
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(m.jobPath()), 0o755)
	tmp := m.jobPath() + ".tmp"
	if os.WriteFile(tmp, append(b, '\n'), 0o644) == nil {
		_ = os.Rename(tmp, m.jobPath())
	}
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---- what is going on ----

// Bind sets the parts of the host that only exist once the server is built. It is called once, before the server answers.
func (m *Manager) Bind(f func(h *Host)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f(&m.h)
}

// Gate says what the change in hand forbids. Projects: nothing writes in the projects (every write, run and background job). Models: nothing is downloaded or
// imported. Reading goes on.
type Gate struct {
	Projects bool
	Models   bool
	Reason   string
}

// Gate is asked by every request that writes.
func (m *Manager) Gate() Gate {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.activeRec()
	if r == nil {
		if m.h.Resolved.Warning != nil {
			return Gate{Projects: true, Models: true, Reason: "the file with the folders you chose cannot be read, so the folders in use may not be the ones you chose: choose them again (veritmo folders set, or the panel) and restart"}
		}
		return Gate{}
	}
	switch r.Job.State {
	case StateChecking, StateWaiting, StateCopying, StateVerifying, StateSwitching:
		g := Gate{Reason: fmt.Sprintf("the folder of the %s is being changed to %s", roleName(r.Job.Role), r.Job.To)}
		g.Projects, g.Models = r.Job.Role == Media, r.Job.Role == Models
		return g
	case StateRestartPending:
		g := Gate{Reason: fmt.Sprintf("the folder of the %s was changed to %s: restart the server to apply it (writing now would write in the old one)", roleName(r.Job.Role), r.Job.To)}
		g.Projects, g.Models = r.Job.Role == Media, r.Job.Role == Models
		return g
	}
	return Gate{}
}

// active says whether a change is going or waits for the restart.
func (r *record) active() bool {
	switch r.Job.State {
	case StateChecking, StateWaiting, StateCopying, StateVerifying, StateSwitching, StateRestartPending:
		return true
	}
	return false
}

func roleName(r Role) string {
	if r == Models {
		return "models"
	}
	return "projects"
}

// job is the record's job with what is live; the caller holds the lock.
func (m *Manager) job() *Job {
	r := m.lastRec()
	if r == nil {
		return nil
	}
	j := r.Job
	if (j.State == StateCopying || j.State == StateVerifying) && m.live.FilesTotal > 0 {
		j.FilesTotal, j.FilesDone, j.BytesTotal, j.BytesDone, j.CurrentFile, j.Rate = m.live.FilesTotal, m.live.FilesDone, m.live.BytesTotal, m.live.BytesDone, m.live.Current, m.live.Rate
		if j.Rate > 0 && j.BytesTotal > j.BytesDone && j.State == StateCopying {
			j.ETASeconds = int((j.BytesTotal - j.BytesDone) / j.Rate)
		}
	}
	switch j.State {
	case StateWaiting, StateCopying, StateVerifying, StateSwitching, StateRestartPending:
		j.WritesBlocked = j.Role == Media
	}
	j.CanResume = !r.Switched && (j.State == StateInterrupted || j.State == StateCancelled || j.State == StateFailed)
	return &j
}

// Job is the last change.
func (m *Manager) Job(ctx context.Context) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.job(), nil
}

// ---- where the folders are now ----

func (m *Manager) installModels() string { return filepath.Join(m.h.InstallDir, "models") }
func (m *Manager) installVoices() string { return filepath.Join(m.h.InstallDir, "voices") }

// where is what the role holds now.
func (m *Manager) where(role Role) Where {
	res := m.h.Resolved
	if role == Models {
		root := res.Models.Dir
		if root == "" {
			root = m.installModels()
		}
		return Where{Role: Models, Root: root, Library: map[string]string{"voices": m.installVoices()}}
	}
	w := Where{Role: Media}
	switch {
	case res.ProjectsDir != "":
		w.Layout, w.Root = LayoutWhole, res.ProjectsDir
	case res.Media.Dir != "":
		w.Layout, w.Root = LayoutLinks, res.Media.Dir
	default:
		w.Layout, w.Root = LayoutInside, m.h.ProjectsDir
		if m.h.LocalLibrary != nil {
			w.Library = m.h.LocalLibrary()
		}
	}
	return w
}

func (m *Manager) tree(w Where, dstLayout Layout) (Tree, error) {
	return BuildTree(m.h.FS, w, dstLayout, ProjectIDs(w.Layout, w.Root), m.h.CatalogSHA)
}

func (m *Manager) env() Env {
	var e Env
	if m.h.Env != nil {
		e = m.h.Env()
	} else {
		e = DefaultEnv(m.h.InstallDir, m.h.DBPath)
	}
	if e.InstallDir == "" {
		e.InstallDir = m.h.InstallDir
	}
	if e.StatePath == "" {
		e.StatePath = m.statePath()
	}
	if e.Host == "" {
		e.Host = m.h.Hostname
	}
	if e.ID == "" {
		e.ID = InstallID(m.h.Hostname, m.h.InstallDir)
	}
	if e.Current == nil {
		cur := map[Role]string{}
		if d := m.h.Resolved.Models.Dir; d != "" {
			cur[Models] = d
		}
		switch {
		case m.h.Resolved.ProjectsDir != "":
			cur[Media] = m.h.Resolved.ProjectsDir
		case m.h.Resolved.Media.Dir != "":
			cur[Media] = m.h.Resolved.Media.Dir
		}
		e.Current = cur
	}
	if m.h.Resolved.Warning != nil && e.Unsure == nil {
		e.Unsure = map[Role]bool{Models: true, Media: true}
	}
	canLink := e.withDefaults().CanLink
	// one walk of what a copy would take, shared by what the check asks about it
	type walked struct {
		t   Tree
		err error
	}
	memo := map[Role]*walked{}
	treeOf := func(role Role) (Tree, error) {
		if w, ok := memo[role]; ok {
			return w.t, w.err
		}
		layout := LayoutLinks
		if role == Models {
			layout = ""
		} else if !canLink(m.h.InstallDir) {
			layout = LayoutWhole
		}
		t, err := m.tree(m.where(role), layout)
		memo[role] = &walked{t, err}
		return t, err
	}
	e.Need = func(role Role, dst string) (int64, int64) {
		t, err := treeOf(role)
		if err != nil {
			return 0, 0
		}
		c := &Copier{FS: m.h.FS, Dst: dst, Guard: guardsOfWhere(m.where(role))}
		return t.Bytes, c.alreadyThere(t)
	}
	e.NotCopied = func(role Role) ([]string, []string) {
		t, err := treeOf(role)
		if err != nil {
			return nil, nil
		}
		return t.Skipped, t.Unreadable
	}
	e.Conflicts = func(role Role, dst string) (int, []string) {
		t, err := treeOf(role)
		if err != nil {
			return 0, nil
		}
		var names []string
		for _, en := range t.Entries {
			if fi, err := m.h.FS.Stat(filepath.Join(dst, filepath.FromSlash(en.Rel))); err == nil && !fi.IsDir() && fi.Size() != en.Size {
				names = append(names, en.Rel)
			}
		}
		cp := &Copier{FS: m.h.FS, Dst: dst, Tree: t, Guard: guardsOfWhere(m.where(role))}
		names = append(names, cp.LinkConflicts()...)
		sort.Strings(names)
		return len(names), first(names, 10)
	}
	return e
}

// ---- the views ----

// View is the folders, the job and the restart.
func (m *Manager) View(ctx context.Context) (View, error) {
	v := View{Folders: []Folder{}, Locked: m.h.Resolved.Locked, LockedBy: m.h.Resolved.LockedBy, Container: m.env().Container}
	for _, role := range []Role{Models, Media} {
		v.Folders = append(v.Folders, m.folder(role))
	}
	m.mu.Lock()
	v.Job = m.job()
	v.Removal = m.removalCopy()
	pending := m.pendingRec() != nil
	v.Notes = append([]Problem(nil), m.notes...)
	m.mu.Unlock()
	v.Restart = m.restartInfo(pending)
	if w := m.h.Resolved.Warning; w != nil {
		v.ChoiceProblem = &Problem{Code: CodeChoiceUnreadable,
			Message: "the file with the folders you chose cannot be read, so the folders in use may not be the ones you chose: nothing is written until you choose them again (" + w.Error() + ")",
			Detail:  &Detail{Path: absOr(ChoicePath(m.h.DBPath))}}
	}
	return v, nil
}

func (m *Manager) restartInfo(pending bool) Restart {
	r := Restart{How: "none"}
	if m.h.Restart != nil {
		r = m.h.Restart()
	}
	r.Pending = pending
	if !pending {
		r.How, r.Text, r.Command = "none", nil, ""
	}
	return r
}

func (m *Manager) folder(role Role) Folder {
	res := m.h.Resolved
	w := m.where(role)
	f := Folder{Role: role, Dir: w.Root, Locked: res.Locked, LockedBy: res.LockedBy}
	if role == Models {
		f.Source = res.Models.Source
	} else {
		f.Source, f.Layout = res.Media.Source, w.Layout
		if res.ProjectsDir != "" {
			f.Source = FromChoice
		}
	}
	if f.Source == "" {
		f.Source = FromInstall
	}
	if err := media.Available(w.Root); err != nil {
		f.Problem = err.Error()
		switch {
		case errors.Is(err, media.ErrNotMounted):
			f.ProblemCode = CodeNotMounted
		case strings.Contains(err.Error(), "does not answer"):
			f.ProblemCode = CodeNoAnswer
		case strings.Contains(err.Error(), "is not there"):
			f.ProblemCode = CodeNotFound
		default:
			f.ProblemCode = CodeNotWritable
		}
	} else {
		f.Available = true
		f.Network = media.IsNetwork(w.Root)
		f.FreeBytes, f.TotalBytes, _ = disk.Free(w.Root)
	}
	f.Previous = res.Choice.Previous[role]
	if others, known := OthersUsing(w.Root, InstallID(m.h.Hostname, m.h.InstallDir), role); known {
		for _, o := range others {
			f.SharedBy = append(f.SharedBy, User{Host: o.Host, InstallDir: o.InstallDir, LastSeen: o.LastSeen})
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.recs[role]; r != nil && r.Switched && !r.Reverted && !r.OldDeleted && r.OldWhere != nil && r.Job.State == StateDone {
		f.Old = m.oldFolder(r)
	}
	return f
}

// ---- change ----

func accepted(accept []string, code string) bool {
	for _, a := range accept {
		if a == code {
			return true
		}
	}
	return false
}

func busyRefusal(b []Busy) *Refusal {
	return conflict("busy", "something is going on that has to end first: a change of folder is not made with runs, downloads or generations in progress", b...)
}

// Change starts a change of a folder, or goes on with the one that was cut.
func (m *Manager) Change(ctx context.Context, req ChangeRequest) (Job, error) {
	if m.h.Resolved.Locked {
		return Job{}, conflict("locked", fmt.Sprintf("the folders are fixed from outside (%s): the change is not offered", m.h.Resolved.LockedBy))
	}
	m.mu.Lock()
	if m.cancel != nil {
		m.mu.Unlock()
		return Job{}, conflict("job_running", "another change of folder is in progress")
	}
	if m.rmCancel != nil {
		m.mu.Unlock()
		return Job{}, conflict("job_running", "the old folder is being deleted: wait for it, or cut it")
	}
	if m.pendingRec() != nil {
		m.mu.Unlock()
		return Job{}, conflict("job_running", "a change is waiting for the server to restart: restart it, or undo it with POST /api/folders/revert")
	}
	prev := m.recs[req.Role] // the last change of this folder: the other folder's is not looked at, and is not touched
	m.mu.Unlock()

	if m.h.Busy != nil {
		if b := m.h.Busy(); len(b) > 0 {
			return Job{}, busyRefusal(b)
		}
	}
	env := m.env()
	v := Check(env, Request{Role: req.Role, Dir: req.Dir, Mode: req.Mode})
	if !v.OK {
		return Job{}, invalid("the folder cannot be used", v.Problems, v.Warnings)
	}
	warnings := append(append([]Problem{}, v.Warnings...), m.extraWarnings(req, v)...)
	var unaccepted []Problem
	for _, w := range warnings {
		if !accepted(req.Accept, w.Code) {
			unaccepted = append(unaccepted, w)
		}
	}
	if len(unaccepted) > 0 {
		return Job{}, invalid("there are warnings to accept first", nil, unaccepted)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return Job{}, conflict("job_running", "another change of folder is in progress")
	}
	resume := prev != nil && prev.Job.To == v.Dir && prev.Job.Mode == req.Mode && !prev.Switched &&
		(prev.Job.State == StateInterrupted || prev.Job.State == StateCancelled || prev.Job.State == StateFailed)
	rec := &record{}
	if resume {
		rec = prev
		rec.Job.Error, rec.Job.Conflicts, rec.Job.References = nil, nil, nil
	} else {
		rec.Job = Job{ID: newID(), Role: req.Role, From: m.where(req.Role).Root, To: v.Dir, Mode: req.Mode, StartedAt: m.h.Now()}
		if req.Role == Media {
			rec.DstLayout = v.Layout
		}
		_ = os.Remove(m.manifestPath(req.Role)) // a new change does not trust what an older one copied (of this folder: the other one's stays)
	}
	rec.Accept = req.Accept
	rec.Job.State, rec.Job.UpdatedAt, rec.Job.Verified = StateChecking, m.h.Now(), false
	m.recs[req.Role], m.last = rec, req.Role
	m.save()
	ctx2, cancel := context.WithCancel(context.Background())
	m.cancel, m.done = cancel, make(chan struct{})
	go m.run(ctx2, rec)
	return *m.job(), nil
}

// extraWarnings are the warnings only the manager can make: projects that the database knows and the new folder does not have, and what was made since
// the last change when the person goes back.
func (m *Manager) extraWarnings(req ChangeRequest, v Verdict) []Problem {
	var out []Problem
	if req.Role == Media && req.Mode == UseThere && m.h.Projects != nil {
		there := map[string]bool{}
		layout := LayoutLinks
		if v.Layout == LayoutWhole {
			layout = LayoutWhole
		}
		for _, id := range ProjectIDs(layout, v.Dir) {
			there[id] = true
		}
		var missing []string
		for _, id := range m.h.Projects() {
			if !there[id] {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			out = append(out, Problem{Code: CodeMissingProj, Message: fmt.Sprintf("%d projects of the database are not in %s: they stay where they are and are not moved there", len(missing), v.Dir),
				Detail: &Detail{Count: len(missing), Examples: first(missing, 10)}})
		}
	}
	if w := m.oldThatStays(req.Role, v.Dir); w != nil {
		out = append(out, *w)
	}
	if prev := m.h.Resolved.Choice.Previous[req.Role]; prev != "" && sameFolder(goos(), prev, v.Dir) && req.Mode == UseThere {
		if n, ex := m.createdSince(req.Role, v.Dir); n > 0 {
			out = append(out, Problem{Code: CodeCreatedSince, Message: fmt.Sprintf("%d things were made or changed since the change and %s does not have them as they are now", n, v.Dir), Detail: &Detail{Count: n, Examples: ex}})
		}
	}
	return out
}

// createdSince lists what the folder in use has and the one the person goes back to does not, and what it has that was changed after the last change: going
// back would show the version the other folder has, which is an older one.
func (m *Manager) createdSince(role Role, target string) (int, []string) {
	cur := m.where(role)
	var since time.Time
	m.mu.Lock()
	if r := m.recs[role]; r != nil && r.Switched {
		since = r.SwitchedAt
	}
	m.mu.Unlock()
	changed := func(mt time.Time) bool { return !since.IsZero() && mt.After(since) }
	var names []string
	if role == Media {
		there := map[string]bool{}
		for _, id := range ProjectIDs(LayoutLinks, target) {
			there[id] = true
		}
		for _, id := range ProjectIDs(cur.Layout, cur.Root) {
			if !there[id] {
				names = append(names, id)
				continue
			}
			// a project the other folder has too: is what it has here newer than the change?
			if t, err := BuildTree(m.h.FS, cur, LayoutLinks, []string{id}, nil); err == nil {
				for _, e := range t.Entries {
					if changed(e.MTime) {
						names = append(names, id+" (changed since the change: "+e.Rel+")")
						break
					}
				}
			}
		}
	} else if t, err := m.tree(cur, ""); err == nil {
		for _, e := range t.Entries {
			fi, err := os.Stat(filepath.Join(target, filepath.FromSlash(e.Rel)))
			switch {
			case err != nil:
				names = append(names, e.Rel)
			case changed(e.MTime) && (fi.Size() != e.Size || !sameTime(fi.ModTime(), e.MTime)):
				names = append(names, e.Rel+" (changed since the change)")
			}
		}
	}
	sort.Strings(names)
	return len(names), first(names, 10)
}

// Resume goes on with a change that was cut or interrupted.
func (m *Manager) Resume(ctx context.Context) (Job, error) {
	m.mu.Lock()
	r := m.lastRec() // what Job shows
	m.mu.Unlock()
	if r == nil || r.Switched || !(r.Job.State == StateInterrupted || r.Job.State == StateCancelled || r.Job.State == StateFailed) {
		return Job{}, conflict("nothing_to_resume", "there is no change that stopped half way")
	}
	return m.Change(ctx, ChangeRequest{Role: r.Job.Role, Dir: r.Job.To, Mode: r.Job.Mode, Accept: r.Accept})
}

// Cancel cuts the copy that is going.
func (m *Manager) Cancel(ctx context.Context) (Job, error) {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	m.mu.Unlock()
	if cancel == nil {
		return Job{}, conflict("nothing_running", "there is no change in progress")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
	case <-ctx.Done():
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return *m.job(), nil
}

// Wait blocks until the change in hand has ended (tests, and the command line).
func (m *Manager) Wait() {
	m.mu.Lock()
	d := m.done
	m.mu.Unlock()
	if d != nil {
		<-d
	}
}

func (m *Manager) setState(r *record, s State) {
	m.mu.Lock()
	r.Job.State, r.Job.UpdatedAt = s, m.h.Now()
	m.save()
	m.mu.Unlock()
}

func (m *Manager) fail(r *record, code, msg string, examples []string) {
	m.mu.Lock()
	r.Job.State, r.Job.Error, r.Job.UpdatedAt = StateFailed, &JobError{Code: code, Message: msg}, m.h.Now()
	if code == CodeConflicts {
		r.Job.Conflicts = examples
	} else if code == "verify_failed" {
		r.Job.LeftInOld = nil
	}
	m.save()
	m.mu.Unlock()
}

func (m *Manager) finish(r *record) {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	m.cancel = nil
	if m.live.FilesTotal > 0 {
		// a job that stops (cut, failed) keeps how far it got: what was copied stays in the new folder and the screen says it
		switch j := &r.Job; j.State {
		case StateCancelled, StateFailed, StateInterrupted:
			j.FilesTotal, j.BytesTotal, j.FilesDone, j.BytesDone = m.live.FilesTotal, m.live.BytesTotal, m.live.FilesDone, m.live.BytesDone
			if m.live.Phase == "verifying" { // everything was copied, the check was going on
				j.FilesDone, j.BytesDone = j.FilesTotal, j.BytesTotal
			}
			j.CurrentFile = ""
		}
	}
	m.live = Progress{}
	m.save()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		close(done)
	}
}

// run does the change: copy, check, switch.
func (m *Manager) run(ctx context.Context, r *record) {
	defer m.finish(r)
	if r.Job.Mode == Copy {
		if !m.copyPhase(ctx, r) {
			return
		}
	}
	m.switchPhase(ctx, r)
}

func (m *Manager) copyPhase(ctx context.Context, r *record) bool {
	role, to := r.Job.Role, r.Job.To
	from := m.where(role)
	layout := r.DstLayout
	if role == Models {
		layout = ""
	}
	tree, err := m.tree(from, layout)
	if err != nil {
		m.fail(r, "copy_failed", err.Error(), nil)
		return false
	}
	if len(tree.Unreadable) > 0 { // a file that cannot be read cannot be copied: it is a failure of the copy, whatever was accepted
		m.fail(r, CodeUnreadable, fmt.Sprintf("%d files cannot be read, so nothing was copied: fix their permissions or take them out (first: %s)", len(tree.Unreadable), strings.Join(first(tree.Unreadable, 3), ", ")), nil)
		return false
	}
	m.mu.Lock()
	r.Job.FilesTotal, r.Job.BytesTotal = len(tree.Entries), tree.Bytes
	r.Job.NotCopied = tree.Skipped
	m.mu.Unlock()
	m.setState(r, StateWaiting)

	// the folder is marked before anything is put in it: a copy that finds the mark gone knows the disk went away
	if err := m.h.FS.MkdirAll(to, 0o755); err != nil {
		m.fail(r, "destination_lost", err.Error(), nil)
		return false
	}
	_ = RegisterUse(to, Install{ID: InstallID(m.h.Hostname, m.h.InstallDir), Host: m.h.Hostname, InstallDir: m.h.InstallDir, Role: role}, m.h.Now())
	man, err := OpenManifest(m.manifestPath(role))
	if err != nil {
		m.fail(r, "copy_failed", err.Error(), nil)
		return false
	}
	defer func() { _ = man.Close() }()
	c := &Copier{FS: m.h.FS, Dst: to, Tree: tree, Manifest: man, Replace: accepted(r.Accept, CodeConflicts), HashAll: role == Media, ExpectMark: true, Guard: guardsOfWhere(from)}
	c.Progress = func(p Progress) {
		m.mu.Lock()
		m.live = p
		if time.Since(m.saved) > 2*time.Second {
			m.saved = time.Now()
			r.Job.FilesTotal, r.Job.BytesTotal, r.Job.FilesDone, r.Job.BytesDone = p.FilesTotal, p.BytesTotal, p.FilesDone, p.BytesDone
			r.Job.UpdatedAt = m.h.Now()
			m.save()
		}
		m.mu.Unlock()
	}
	m.setState(r, StateCopying)
	if !m.runCopy(ctx, r, c) {
		return false
	}
	// the check: what is wrong is copied again, once
	m.setState(r, StateVerifying)
	bad, err := c.Verify(ctx)
	if err != nil {
		m.stopped(r, err)
		return false
	}
	if len(bad) > 0 {
		var rels []string
		for _, b := range bad {
			rels = append(rels, b.Rel)
			_ = m.h.FS.Remove(filepath.Join(to, filepath.FromSlash(b.Rel)))
		}
		man.Forget(rels...)
		m.setState(r, StateCopying)
		if !m.runCopy(ctx, r, c) {
			return false
		}
		m.setState(r, StateVerifying)
		if bad, err = c.Verify(ctx); err != nil {
			m.stopped(r, err)
			return false
		}
		if len(bad) > 0 {
			ex := make([]string, 0, len(bad))
			for _, b := range bad {
				ex = append(ex, b.Rel+": "+b.Reason)
			}
			m.fail(r, "verify_failed", fmt.Sprintf("%d files are not what they should be after the copy; nothing was changed: %s", len(bad), strings.Join(first(ex, 3), "; ")), nil)
			return false
		}
	}
	m.mu.Lock()
	r.Job.Verified = true
	r.Job.FilesDone, r.Job.BytesDone = r.Job.FilesTotal, r.Job.BytesTotal
	r.Job.CurrentFile = ""
	m.save()
	m.mu.Unlock()

	// absolute paths that name the old folder
	if refs := m.scanRefs(r, from.Root, to); len(refs) > 0 {
		m.mu.Lock()
		r.Job.References = refs
		m.mu.Unlock()
		if !accepted(r.Accept, CodeReferences) {
			m.fail(r, "references_found", fmt.Sprintf("%d files or rows name the old folder with an absolute path; accept to go on (they keep working until the old folder is deleted, and it will not be deleted while they remain)", len(refs)), nil)
			return false
		}
	}
	return true
}

// runCopy runs the copier and turns what it says into the state of the job.
func (m *Manager) runCopy(ctx context.Context, r *record, c *Copier) bool {
	err := c.Run(ctx)
	switch {
	case err == nil:
		return true
	case errors.Is(err, ErrConflict):
		m.fail(r, CodeConflicts, fmt.Sprintf("%d files of the destination have the name of a file to copy and other content: nothing was copied; accept to keep them beside the new ones", len(c.ConflictNames())), first(c.ConflictNames(), 10))
	case errors.Is(err, ErrNoRoom):
		m.fail(r, CodeNoRoom, "the destination ran out of room: nothing was changed and what was copied stays for the next try", nil)
	case errors.Is(err, ErrLost):
		m.fail(r, "destination_lost", "the destination is not there any more (a disk or a network folder that went away?): nothing was changed", nil)
	default:
		m.stopped(r, err)
	}
	return false
}

func (m *Manager) stopped(r *record, err error) {
	if errors.Is(err, context.Canceled) {
		m.setState(r, StateCancelled)
		return
	}
	m.fail(r, "copy_failed", err.Error(), nil)
}

func (m *Manager) scanRefs(r *record, old, to string) []Reference {
	var roots []string
	if r.Job.Role == Media {
		roots = append(roots, to)
	}
	if m.h.ScanRoots != nil {
		roots = append(roots, m.h.ScanRoots()...)
	}
	return ScanReferences(goos(), old, roots, func(n []string) []Reference {
		if m.h.ScanDB == nil {
			return nil
		}
		return m.h.ScanDB(n)
	}, 20*time.Second)
}

// switchPhase writes the choice. Nothing before it has changed what the server uses.
func (m *Manager) switchPhase(ctx context.Context, r *record) {
	m.setState(r, StateSwitching)
	// something may have started while the copy ran (a run that only reads the models)
	for waited := 0; m.h.Busy != nil; waited++ {
		if len(m.h.Busy()) == 0 {
			break
		}
		if waited > 120 {
			m.fail(r, "busy", "something is still going on and the change was not switched; nothing was changed", nil)
			return
		}
		select {
		case <-ctx.Done():
			m.setState(r, StateCancelled)
			return
		case <-time.After(time.Second):
		}
	}
	if ctx.Err() != nil {
		m.setState(r, StateCancelled)
		return
	}
	if m.h.StopEngines != nil {
		m.h.StopEngines(ctx)
	}
	role, to := r.Job.Role, r.Job.To
	from := m.where(role)
	layout := r.DstLayout
	if role == Models {
		layout = ""
	}
	if role == Media && layout == "" {
		layout = LayoutLinks
	}

	ch, _ := ReadChoice(m.h.DBPath)
	m.mu.Lock()
	r.PrevPick = pickOf(ch, role)
	r.PrevPrevious = ch.Previous[role]
	r.NewPresent = nil
	if role == Media {
		r.NewPresent = ProjectIDs(layout, to)
	}
	old := from
	r.OldFrom = []string{from.Root}
	r.Aside = ""
	switch {
	case role == Media && from.Layout == LayoutInside:
		// what is kept in the install is put aside, whole, when the links take its place at the restart
		r.Aside = filepath.Join(m.h.InstallDir, "projects.before-"+r.Job.ID[:8])
		old = Where{Role: Media, Layout: LayoutInside, Root: filepath.Join(r.Aside, "projects"), Library: map[string]string{}}
		for n, local := range from.Library {
			old.Library[n] = filepath.Join(r.Aside, "library", filepath.Base(local)) // as Reconcile names what it puts aside
		}
	case role == Models && sameFolder(goos(), from.Root, m.installModels()):
		old = Where{Role: Models, Root: uniqueName(filepath.Join(m.h.InstallDir, "models.migrated")), Library: map[string]string{"voices": uniqueName(filepath.Join(m.h.InstallDir, "voices.migrated"))}}
	}
	r.OldWhere = &old
	m.mu.Unlock()

	ch.Set(role, to, layout, m.h.Now())
	if err := ch.Write(m.h.DBPath); err != nil {
		m.fail(r, "choice_not_saved", "the choice could not be saved: "+err.Error()+"; nothing was changed", nil)
		return
	}
	// the folder is remembered and marked, so that from now on an unmounted disk is not taken for an empty folder
	media.Watch(m.statePath(), to)
	_ = RegisterUse(to, Install{ID: InstallID(m.h.Hostname, m.h.InstallDir), Host: m.h.Hostname, InstallDir: m.h.InstallDir, Role: role}, m.h.Now())

	m.mu.Lock()
	r.Switched, r.SwitchedAt, r.Applied, r.Reconciled, r.Reverted = true, m.h.Now(), false, false, false
	m.mu.Unlock()
	m.setState(r, StateRestartPending)
}

func pickOf(c Choice, role Role) *Pick {
	p := c.Media
	if role == Models {
		p = c.Models
	}
	if p == nil {
		return nil
	}
	cp := *p
	return &cp
}

// Revert puts the choice back while a change waits for the restart.
func (m *Manager) Revert(ctx context.Context, role Role) (View, error) {
	m.mu.Lock()
	r := m.pendingRec()
	if r == nil || (role != "" && r.Job.Role != role) {
		m.mu.Unlock()
		return View{}, conflict("nothing_to_revert", "no change is waiting for the restart")
	}
	ch, _ := ReadChoice(m.h.DBPath)
	switch {
	case r.PrevPick != nil && r.Job.Role == Models:
		ch.Models = r.PrevPick
	case r.PrevPick != nil:
		ch.Media = r.PrevPick
	case r.Job.Role == Models:
		ch.Models = nil
	default:
		ch.Media = nil
	}
	if r.PrevPrevious != "" {
		if ch.Previous == nil {
			ch.Previous = map[Role]string{}
		}
		ch.Previous[r.Job.Role] = r.PrevPrevious
	} else {
		delete(ch.Previous, r.Job.Role)
	}
	if err := ch.Write(m.h.DBPath); err != nil {
		m.mu.Unlock()
		return View{}, err
	}
	r.Reverted = true
	r.Job.State, r.Job.UpdatedAt = StateCancelled, m.h.Now()
	r.Job.Error = &JobError{Code: "reverted", Message: "the change was undone before the restart"}
	m.save()
	if m.h.Refresh != nil {
		m.h.Resolved = m.h.Refresh()
	}
	m.mu.Unlock()
	return m.View(ctx)
}

// ---- restart ----

// Restart applies a switched change: as a service the process ends with status 75 and its manager starts it again.
func (m *Manager) Restart(ctx context.Context) (Restart, bool, error) {
	m.mu.Lock()
	pending := m.pendingRec() != nil
	m.mu.Unlock()
	if !pending {
		return Restart{}, false, conflict("nothing_pending", "no change is waiting for the restart")
	}
	r := m.restartInfo(true)
	if r.How == "automatic" && m.h.Exit != nil {
		go func() {
			time.Sleep(400 * time.Millisecond) // after the answer is out
			m.h.Exit(75)
		}()
		return r, true, nil
	}
	return r, false, nil
}

// Applied is called at start with what was resolved: a change that waited for the restart is applied when the folder in use is the one it chose.
func (m *Manager) Applied(res Resolved) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.pendingRec()
	if r == nil {
		return
	}
	got := res.Models.Dir
	if r.Job.Role == Media {
		got = res.Media.Dir
		if res.ProjectsDir != "" {
			got = res.ProjectsDir
		}
	}
	if sameFolder(goos(), got, r.Job.To) {
		r.Job.State, r.Applied, r.Job.UpdatedAt = StateDone, true, m.h.Now()
	} else {
		r.Job.State, r.Job.UpdatedAt = StateFailed, m.h.Now()
		r.Job.Error = &JobError{Code: "not_applied", Message: fmt.Sprintf("the server started with %s, not with the folder that was chosen: the folders may be fixed from outside (the flags or the environment)", got)}
	}
	m.save()
}

// ---- links at every start ----

// ReconcileAtStart makes the links the choice asks for. It is called at every start, after Applied, and doing it again changes nothing. The first start
// after a switched change may put what was kept in the install aside; the next ones never do.
func (m *Manager) ReconcileAtStart(libraryLinks []media.Link) []string {
	m.mu.Lock()
	// the changes that were applied and whose links are not made yet: one, or one of each folder when a start did not get to make the links of the first
	var firsts []*record
	for _, role := range []Role{Models, Media} {
		if r := m.recs[role]; r != nil && r.Switched && !r.Reverted && !r.Reconciled && r.Applied {
			firsts = append(firsts, r)
		}
	}
	first := len(firsts) > 0
	in := ReconcileInput{Goos: goos(), InstallDir: m.h.InstallDir, ProjectsDir: m.h.ProjectsDir, Models: m.h.Resolved.Models.Dir, Media: m.h.Resolved.Media.Dir, LibraryLinks: libraryLinks}
	if first {
		in.AllowAside, in.UseThere = true, true
		for _, r := range firsts {
			in.From = append(in.From, r.OldFrom...)
			if r.Job.Role == Media {
				in.Aside, in.Projects = r.Aside, r.NewPresent
			}
			in.UseThere = in.UseThere && r.Job.Mode == UseThere // a copy that is not whole is never put aside for one that was taken as it is
		}
	}
	for _, p := range m.h.Resolved.Choice.Previous {
		in.From = append(in.From, p)
	}
	m.mu.Unlock()
	if len(in.Projects) == 0 && in.Media != "" {
		in.Projects = ProjectIDs(LayoutLinks, in.Media)
	}

	parts, err := ReconcileNotes(in)
	var notes []string
	m.mu.Lock()
	m.notes = m.notes[:0:0]
	for _, n := range parts {
		notes = append(notes, n.Message())
		m.notes = append(m.notes, Problem{Code: CodeLinkNote, Message: n.Message(), Detail: &Detail{Reason: n.Reason, Folder: n.Local, Target: n.Target, Current: n.Current, FirstMissing: n.First}})
	}
	if err != nil {
		notes = append(notes, "links: "+err.Error())
		m.notes = append(m.notes, Problem{Code: CodeLinkNote, Message: "links: " + err.Error(), Detail: &Detail{Reason: "error"}})
	}
	m.mu.Unlock()
	if first && err == nil {
		m.mu.Lock()
		for _, r := range firsts {
			r.Reconciled = true
		}
		m.save()
		m.mu.Unlock()
	}
	return notes
}

// Check says whether a folder would do, changing nothing. It adds what only the manager knows (the projects the folder lacks, what was made since).
func (m *Manager) Check(ctx context.Context, req CheckRequest) (Verdict, error) {
	mode := req.Mode
	if mode == "" {
		mode = Copy
	}
	v := Check(m.env(), Request{Role: req.Role, Dir: req.Dir, Mode: mode})
	if v.OK {
		v.Warnings = append(v.Warnings, m.extraWarnings(ChangeRequest{Role: req.Role, Dir: req.Dir, Mode: mode}, v)...)
	}
	if v.Problems == nil {
		v.Problems = []Problem{}
	}
	if v.Warnings == nil {
		v.Warnings = []Problem{}
	}
	return v, nil
}

// guardsOfWhere are the folders a copy of this place takes things out of.
func guardsOfWhere(w Where) []string {
	g := []string{w.Root}
	for _, l := range w.Library {
		g = append(g, l)
	}
	return g
}

// absOr is the absolute form of a path, or the path as it is.
func absOr(p string) string {
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}
