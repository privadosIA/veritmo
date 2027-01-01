package folders

// check.go: whether a folder can be the folder of the models or of the projects, with the reason when it cannot (spec folder-choice, "A new folder is
// checked, without changing anything, and refused with a reason"). It writes nothing in the folder: the only thing it makes is a file that it removes at
// once to know that the folder can be written.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"veritmo/internal/platform/disk"
	"veritmo/internal/platform/media"
)

// Env is what the check knows about this machine and this install. The server fills it from the real ones (NewEnv); a test fills what it uses.
type Env struct {
	GOOS string
	Home string
	// InstallDir is the install folder. ContainProgram are folders of the program that a chosen folder cannot be or contain; InsideProgram those it cannot be
	// or be inside (bin/, web/, the database...).
	InstallDir     string
	ContainProgram []string
	InsideProgram  []string
	// Current is the folder in use for each role ("" while it is inside the install); Layout the way the projects are kept.
	Current map[Role]string
	// Unsure says that what is in use for the role may not be what the person chose (the choice file cannot be read): the same folder can be chosen again.
	Unsure map[Role]bool
	// StatePath is folders.json: the folders that were marked before (media.Known).
	StatePath string
	// Container is "lxc", "docker"... or "" outside one.
	Container string
	// Host and ID say who this install is in a mark.
	Host, ID string

	// Need says how many bytes a copy of the role to dst holds in all, and how many of them are in dst already (equal to their source).
	Need func(role Role, dst string) (total, already int64)
	// NotCopied says what a copy of the role would not copy: the links that lead nowhere (a warning), and the files that cannot be read (a problem).
	NotCopied func(role Role) (skipped, unreadable []string)
	// Free is the free and the total space of the disk that holds dir.
	Free func(dir string) (free, total uint64, err error)
	// Device names the disk of dir, to know whether two folders share one.
	Device func(dir string) (uint64, bool)
	// Mounts is the table of disks; CanLink says whether the system can make the symbolic links the projects folder needs, in dir.
	Mounts  func() Mounts
	CanLink func(dir string) bool
	// IsNetwork says whether dir is a folder of another machine.
	IsNetwork func(dir string) bool
	// Conflicts says how many files of dst have the name of a file that would be copied there and another size or content, and a few names (nil: none).
	Conflicts func(role Role, dst string) (int, []string)
}

// withDefaults fills what was left out with the real things.
func (e Env) withDefaults() Env {
	if e.GOOS == "" {
		e.GOOS = goos()
	}
	if e.Free == nil {
		e.Free = disk.Free
	}
	if e.Device == nil {
		e.Device = deviceOf
	}
	if e.Mounts == nil {
		e.Mounts = LoadMounts
	}
	if e.CanLink == nil {
		e.CanLink = canSymlink
	}
	if e.IsNetwork == nil {
		e.IsNetwork = media.IsNetwork
	}
	if e.Need == nil {
		e.Need = func(Role, string) (int64, int64) { return 0, 0 }
	}
	if e.Current == nil {
		e.Current = map[Role]string{}
	}
	return e
}

// Request is one question to Check.
type Request struct {
	Role Role
	Dir  string
	Mode Mode
	// Also is another folder that is being chosen at the same time (the setup page chooses both), and AlsoNeeded the bytes it will hold: when it is on the
	// same disk the room is what both need.
	Also       string
	AlsoNeeded int64
}

const headroom = 64 << 20 // a copy that leaves less than this free is a copy that fills the disk

func problem(code, msg string, d *Detail) Problem {
	return Problem{Code: code, Message: msg, Detail: d}
}

// Check looks at dir. It never returns an error: what is wrong is in the verdict.
func Check(env Env, req Request) Verdict {
	env = env.withDefaults()
	v := Verdict{Problems: []Problem{}, Warnings: []Problem{}, Container: env.Container}
	if req.Mode == "" {
		req.Mode = Copy
	}
	dir := strings.TrimSpace(req.Dir)
	if strings.HasPrefix(dir, "~") && env.Home != "" {
		dir = filepath.Join(env.Home, strings.TrimLeft(strings.TrimPrefix(dir, "~"), `/\`))
	}
	clean, kind, root := ParsePath(env.GOOS, dir)
	v.Dir = clean
	switch {
	case kind == PathRelative:
		v.Problems = append(v.Problems, problem(CodeNotAbsolute, notAbsoluteMessage(env.GOOS, dir), nil))
		return v
	case root:
		v.Problems = append(v.Problems, problem(CodeRoot, fmt.Sprintf("%s is the root of a disk: choose a folder inside it", clean), nil))
		return v
	case IsSystemFolder(env.GOOS, clean, env.Home):
		v.Problems = append(v.Problems, problem(CodeSystem, fmt.Sprintf("%s is a folder of the system", clean), nil))
		return v
	}
	if p, ok := programFolder(env, clean); ok {
		v.Problems = append(v.Problems, problem(CodeProgram, fmt.Sprintf("%s is, holds or is inside a folder of the program (%s)", clean, p), &Detail{Other: p}))
		return v
	}

	// the folder as the disk has it: links followed, so that a link into the other folder is seen for what it is
	real, exists, isDir := resolve(clean)
	if exists && !isDir {
		v.Problems = append(v.Problems, problem(CodeNotAFolder, fmt.Sprintf("%s is a file, not a folder", clean), nil))
		return v
	}

	// the same folder, one inside the other, the other folder
	cur := env.Current[req.Role]
	others := []string{}
	if o := env.Current[otherRole(req.Role)]; o != "" {
		others = append(others, o)
	}
	if req.Also != "" {
		others = append(others, req.Also)
	}
	if cur != "" && env.Unsure[req.Role] {
		// the choice file could not be read, so what is in use may not be what the person chose: choosing it again is how the file is written
		cur = ""
	}
	if cur != "" {
		switch {
		case sameFolder(env.GOOS, clean, cur) || sameFolder(env.GOOS, real, resolvedOr(cur)):
			v.Problems = append(v.Problems, problem(CodeSame, fmt.Sprintf("%s is the folder in use already", clean), &Detail{Other: cur}))
			return v
		case nestedEither(env.GOOS, clean, cur) || nestedEither(env.GOOS, real, resolvedOr(cur)):
			v.Problems = append(v.Problems, problem(CodeNested, fmt.Sprintf("%s and the folder in use (%s) are one inside the other: a copy would copy into itself", clean, cur), &Detail{Other: cur}))
			return v
		}
	}
	for _, o := range others {
		if nestedEither(env.GOOS, clean, o) || nestedEither(env.GOOS, real, resolvedOr(o)) || sameFolder(env.GOOS, clean, o) {
			v.Problems = append(v.Problems, problem(CodeNested, fmt.Sprintf("%s and %s are one inside the other (or the same): the models and the projects need folders of their own", clean, o), &Detail{Other: o}))
			return v
		}
	}

	// where it stands: its nearest folder that is there
	anc := real
	if !exists {
		anc = nearestExisting(real)
	}
	mounts := env.Mounts()
	if mp, off := mounts.NotMounted(anc); off {
		v.Problems = append(v.Problems, notMounted(env, clean, mp))
		return v
	}
	if env.Container != "" && !exists {
		v.Problems = append(v.Problems, notVisible(env, clean))
		return v
	}
	if !exists && req.Mode == UseThere {
		v.Problems = append(v.Problems, problem(CodeNotFound, fmt.Sprintf("%s is not there: there is nothing to use", clean), nil))
		return v
	}
	if exists {
		if media.Known(env.StatePath, clean) {
			if _, err := os.Stat(filepath.Join(clean, media.Marker)); err != nil {
				v.Problems = append(v.Problems, notMounted(env, clean, clean))
				return v
			}
		}
		if err := writable(clean); err != nil {
			v.Problems = append(v.Problems, answerProblem(clean, err))
			return v
		}
	} else if err := writable(anc); err != nil {
		v.Problems = append(v.Problems, answerProblem(anc, err))
		return v
	}

	// the room, measured on the disk of this folder
	free, total, ferr := env.Free(anc)
	_ = total
	if ferr == nil {
		v.FreeBytes = int64(min(free, 1<<62))
	}
	need, whole := int64(0), int64(0)
	if req.Mode == Copy {
		var already int64
		whole, already = env.Need(req.Role, clean)
		need = max(whole-already, 0)
		v.TotalBytes, v.AlreadyBytes = whole, already
	}
	v.NeededBytes = need
	devAnc, haveDev := env.Device(anc)
	if req.Also != "" && haveDev && req.AlsoNeeded > 0 {
		if d2, ok := env.Device(nearestExisting(req.Also)); ok && d2 == devAnc {
			need += req.AlsoNeeded
			v.SameDisk = true
			v.NeededBytes = need
		}
	}
	if o := env.Current[otherRole(req.Role)]; o != "" && haveDev {
		if d2, ok := env.Device(nearestExisting(o)); ok && d2 == devAnc {
			v.SameDisk = true
		}
	}
	if ferr == nil && need > 0 && int64(free) < need+headroom {
		v.Problems = append(v.Problems, problem(CodeNoRoom, fmt.Sprintf("%s has %s free and the change needs %s", clean, human(int64(free)), human(need)), &Detail{NeededBytes: need, FreeBytes: int64(free)}))
		return v
	}

	// how the projects are kept there, and whether the system can
	switch req.Role {
	case Media:
		v.Layout = LayoutLinks
		if !env.CanLink(env.InstallDir) {
			v.Layout = LayoutWhole
		}
	case Models:
		if !env.CanLink(env.InstallDir) && env.GOOS != windows {
			v.Problems = append(v.Problems, problem(CodeNoLinks, "this system cannot make the link that models/ needs", nil))
			return v
		}
	}
	v.Network = exists && env.IsNetwork(clean)
	if v.Network || env.IsNetwork(anc) {
		v.Network = true
	}

	// what a copy would leave: a file that cannot be read stops it, a link that leads nowhere has to be accepted
	if req.Mode == Copy && env.NotCopied != nil {
		skipped, unreadable := env.NotCopied(req.Role)
		if len(unreadable) > 0 {
			v.Problems = append(v.Problems, problem(CodeUnreadable, fmt.Sprintf("%d files cannot be read, so they cannot be copied: fix their permissions or take them out", len(unreadable)), &Detail{Count: len(unreadable), Examples: first(unreadable, 10)}))
		}
		if len(skipped) > 0 {
			v.Warnings = append(v.Warnings, problem(CodeNotCopied, fmt.Sprintf("%d links lead nowhere and are not copied", len(skipped)), &Detail{Count: len(skipped), Examples: first(skipped, 10)}))
		}
	}

	// warnings
	if env.Container != "" && exists && mounts.OnRootOnly(real) {
		v.Warnings = append(v.Warnings, problem(CodeContainerDisk, fmt.Sprintf("%s is on the container's own disk: it goes with the container if the container is deleted; a folder of the host is mounted into it", clean), mountDetail(env.Container, clean, &Detail{})))
	}
	if exists {
		if others, known := OthersUsing(clean, env.ID, req.Role); !known {
			v.Warnings = append(v.Warnings, problem(CodeInUseBy, "who else uses this folder cannot be known (its mark cannot be read)", nil))
		} else if len(others) > 0 {
			ex := []string{}
			for _, o := range others {
				ex = append(ex, strings.TrimSpace(o.Host+" "+o.InstallDir))
			}
			msg := "another install uses this folder"
			if req.Role == Media {
				msg = "another install uses this folder for its projects: both would write in it"
			}
			v.Warnings = append(v.Warnings, problem(CodeInUseBy, msg, &Detail{Count: len(others), Examples: first(ex, 10)}))
		}
		if n, ex := foreignFiles(req.Role, clean); n > 0 {
			v.Warnings = append(v.Warnings, problem(CodeForeign, fmt.Sprintf("%s has files that are neither models nor projects of Veritmo (%d)", clean, n), &Detail{Count: n, Examples: ex}))
		}
		if req.Mode == Copy && env.Conflicts != nil {
			if n, ex := env.Conflicts(req.Role, clean); n > 0 {
				v.Warnings = append(v.Warnings, problem(CodeConflicts, fmt.Sprintf("%d files of %s have the name of a file to copy and other content: nothing is overwritten unless you accept it", n, clean), &Detail{Count: n, Examples: ex}))
			}
		}
	}
	rate := int64(600 << 20)
	if v.Network {
		rate = 100 << 20
	}
	if whole > 0 {
		v.VerifySecs = int(whole/rate) + 1
	}
	v.OK = len(v.Problems) == 0
	return v
}

func goos() string { return runtimeGOOS }

func otherRole(r Role) Role {
	if r == Models {
		return Media
	}
	return Models
}

func notAbsoluteMessage(goos, p string) string {
	if goos == windows {
		return fmt.Sprintf("%q is not a full path: write the drive and the folders (D:\\Veritmo\\models) or a network path (\\\\server\\share\\models)", p)
	}
	return fmt.Sprintf("%q is not an absolute path: it must start with / (for example /srv/veritmo/models)", p)
}

func notMounted(env Env, dir, mountPoint string) Problem {
	msg := fmt.Sprintf("%s is on a disk that is not mounted now (%s): a folder made there would fill this machine's disk instead", dir, mountPoint)
	d := &Detail{Other: mountPoint}
	if env.Container != "" {
		// the disk has to be mounted where it is mounted (on the host, for a mount point of a container): there is no one line to paste for that, so no command
		d.Container, d.RunOn, d.MountAt, d.Change, d.Path = env.Container, "host", dir, "mount_disk", mountPoint
	}
	return problem(CodeNotMounted, msg, d)
}

func notVisible(env Env, dir string) Problem {
	return problem(CodeNotVisible, fmt.Sprintf("%s is not seen from inside this container: only the folders that are mounted into it are", dir), mountDetail(env.Container, dir, &Detail{}))
}

// mountDetail says how a folder is put in a container, seen from inside at this path: the command alone, with <host-path> for what only the person knows
// (where the folder is on the machine that holds the container), and its parts (see Detail).
func mountDetail(kind, inside string, d *Detail) *Detail {
	d.Container, d.RunOn, d.MountAt = kind, "host", inside
	if kind == "docker" {
		d.Change = "bind_mount"
		d.Command = "<host-path>:" + inside
		d.FillIn = []string{"host-path"}
		return d
	}
	d.Change = "mount_point"
	d.Command = "pct set <CTID> -mp<N> <host-path>,mp=" + inside
	d.FillIn = []string{"CTID", "N", "host-path"}
	return d
}

func answerProblem(dir string, err error) Problem {
	switch {
	case errors.Is(err, media.ErrNotMounted):
		return problem(CodeNotMounted, err.Error(), nil)
	case strings.Contains(err.Error(), "does not answer"):
		return problem(CodeNoAnswer, err.Error(), nil)
	}
	return problem(CodeNotWritable, fmt.Sprintf("%s cannot be written: %v", dir, err), nil)
}

// writable makes a file in dir and removes it. A folder that does not answer within the time media gives is not available.
func writable(dir string) error {
	err := make(chan error, 1)
	go func() {
		f, e := os.CreateTemp(dir, ".write-check-*")
		if e != nil {
			err <- e
			return
		}
		name := f.Name()
		_ = f.Close()
		err <- os.Remove(name)
	}()
	select {
	case e := <-err:
		return e
	case <-time.After(media.AnswerWithin()):
		return fmt.Errorf("the folder %s does not answer (a network folder whose server is off?)", dir)
	}
}

// programFolder says whether dir is, holds or is inside a folder of the program.
func programFolder(env Env, dir string) (string, bool) {
	for _, p := range env.ContainProgram {
		if p != "" && (Within(env.GOOS, dir, p) && foldCase(env.GOOS, dir) == foldCase(env.GOOS, p) || Within(env.GOOS, p, dir)) {
			return p, true
		}
	}
	for _, p := range env.InsideProgram {
		if p != "" && (Within(env.GOOS, dir, p) || Within(env.GOOS, p, dir)) {
			if setAside(env.GOOS, dir, p) {
				continue // what Veritmo itself put aside in the install when a folder was changed: going back to it is a choice like any other
			}
			return p, true
		}
	}
	return "", false
}

// setAside is whether dir is inside one of the folders that a change leaves in the install (projects.before-<id>, models.migrated, voices.migrated): they are
// the old folder, and the person may want it back.
func setAside(goos, dir, install string) bool {
	for _, pat := range []string{"projects.before-*", "models.migrated*", "voices.migrated*"} {
		matches, _ := filepath.Glob(filepath.Join(install, pat))
		for _, m := range matches {
			if Within(goos, dir, m) {
				return true
			}
		}
	}
	return false
}

func sameFolder(goos, a, b string) bool { return foldCase(goos, a) == foldCase(goos, b) }

func nestedEither(goos, a, b string) bool {
	return Within(goos, a, b) || Within(goos, b, a)
}

// resolve follows the links of the nearest part of p that is there and gives the rest back as it was.
func resolve(p string) (real string, exists, isDir bool) {
	fi, err := os.Stat(p)
	if err == nil {
		r, e := filepath.EvalSymlinks(p)
		if e != nil {
			r = p
		}
		return r, true, fi.IsDir()
	}
	anc := nearestExisting(p)
	r, e := filepath.EvalSymlinks(anc)
	if e != nil {
		r = anc
	}
	rest, _ := filepath.Rel(anc, p)
	return filepath.Join(r, rest), false, false
}

func resolvedOr(p string) string {
	if r, e := filepath.EvalSymlinks(p); e == nil {
		return r
	}
	return p
}

func nearestExisting(p string) string {
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

func first(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func human(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

var okNames = map[string]bool{".DS_Store": true, "Thumbs.db": true, "desktop.ini": true, "lost+found": true, "$RECYCLE.BIN": true, "System Volume Information": true, ".Trashes": true, ".Spotlight-V100": true, ".fseventsd": true, media.Marker: true}

var modelExt = map[string]bool{".safetensors": true, ".gguf": true, ".ckpt": true, ".pt": true, ".pth": true, ".bin": true, ".onnx": true, ".onnx_data": true}

// foreignFiles counts what a folder that is not Veritmo's holds. A folder with the mark is Veritmo's; one with model files (models) or projects (media) is
// what it is for; an empty one has nothing. Anything else is "files of another thing", and the top-level names are the examples.
func foreignFiles(role Role, dir string) (int, []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, nil
	}
	var names []string
	for _, e := range entries {
		if okNames[e.Name()] || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		return 0, nil
	}
	if _, err := os.Stat(filepath.Join(dir, media.Marker)); err == nil {
		return 0, nil
	}
	if recognised(role, dir, names) {
		return 0, nil
	}
	sort.Strings(names)
	return len(names), first(names, 10)
}

func recognised(role Role, dir string, top []string) bool {
	if role == Media {
		for _, n := range top {
			if n == media.LibraryDir {
				return true
			}
			for _, f := range []string{"scenes.yaml", filepath.Join("config", "scenes.yaml")} {
				if _, err := os.Stat(filepath.Join(dir, n, f)); err == nil {
					return true
				}
			}
		}
		return false
	}
	found := false
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || found {
			return filepath.SkipAll
		}
		if rel, _ := filepath.Rel(dir, p); strings.Count(rel, string(filepath.Separator)) > 4 && d.IsDir() {
			return filepath.SkipDir
		}
		if !d.IsDir() && modelExt[strings.ToLower(filepath.Ext(d.Name()))] {
			found = true
		}
		return nil
	})
	return found
}
