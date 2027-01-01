package main

// folders.go: `veritmo folders`, the folders of the models and of the projects seen and changed from the terminal (spec cli, folder-choice). With the server
// running it asks the server; with it stopped it does the same thing in this process, with the same code.
//
// Exit status: 0 done (or a change waiting for the restart), 1 stopped and can be continued or failed, 2 refused or badly asked.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gorm.io/gorm"
	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/legacyname"
	mediapkg "veritmo/internal/platform/media"
	"veritmo/internal/platform/paths"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server"
)

// foldersBackend is what the command needs, from the server or from this process.
type foldersBackend interface {
	View(ctx context.Context) (folders.View, error)
	Check(ctx context.Context, req folders.CheckRequest) (folders.Verdict, error)
	Change(ctx context.Context, req folders.ChangeRequest) (folders.Job, error)
	Job(ctx context.Context) (*folders.Job, error)
	Cancel(ctx context.Context) (folders.Job, error)
	Resume(ctx context.Context) (folders.Job, error)
	Revert(ctx context.Context, role folders.Role) (folders.View, error)
	Restart(ctx context.Context) (folders.Restart, bool, error)
	StartDeleteOld(ctx context.Context, req folders.DeleteOldRequest) (folders.Removal, error)
	Removal(ctx context.Context) (*folders.Removal, error)
	CancelRemoval(ctx context.Context) (folders.Removal, error)
	// Local says the work is done in this process: the copy runs here and has to be waited for.
	Local() bool
}

type localFolders struct{ *folders.Manager }

func (localFolders) Local() bool { return true }

func (l localFolders) Removal(ctx context.Context) (*folders.Removal, error) {
	return l.Manager.Removal(), nil
}
func (l localFolders) CancelRemoval(ctx context.Context) (folders.Removal, error) {
	return l.Manager.CancelRemoval()
}

type remoteFolders struct {
	base, token string
	client      *http.Client
}

func (remoteFolders) Local() bool { return false }

func (r remoteFolders) do(ctx context.Context, method, path string, in, out any) error {
	var rd io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.base+path, rd)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return refusalOf(resp.StatusCode, b)
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// refusalOf turns an error answer of the server into the same Refusal the manager gives.
func refusalOf(status int, body []byte) error {
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Reason  string `json:"reason"`
			Message string `json:"message"`
		} `json:"error"`
		Problems []folders.Problem `json:"problems"`
		Warnings []folders.Problem `json:"warnings"`
		Busy     []folders.Busy    `json:"busy"`
	}
	if json.Unmarshal(body, &e) != nil || e.Error.Message == "" {
		return fmt.Errorf("the server answered %d", status)
	}
	return &folders.Refusal{Status: status, Code: e.Error.Code, Reason: e.Error.Reason, Message: e.Error.Message, Problems: e.Problems, Warnings: e.Warnings, Busy: e.Busy}
}

func (r remoteFolders) View(ctx context.Context) (v folders.View, err error) {
	err = r.do(ctx, http.MethodGet, "/api/folders", nil, &v)
	return
}
func (r remoteFolders) Check(ctx context.Context, req folders.CheckRequest) (v folders.Verdict, err error) {
	err = r.do(ctx, http.MethodPost, "/api/folders/check", req, &v)
	return
}
func (r remoteFolders) Change(ctx context.Context, req folders.ChangeRequest) (j folders.Job, err error) {
	err = r.do(ctx, http.MethodPost, "/api/folders/change", req, &j)
	return
}
func (r remoteFolders) Job(ctx context.Context) (*folders.Job, error) {
	var j folders.Job
	if err := r.do(ctx, http.MethodGet, "/api/folders/job", nil, &j); err != nil {
		var ref *folders.Refusal
		if errors.As(err, &ref) && ref.Status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &j, nil
}
func (r remoteFolders) Cancel(ctx context.Context) (j folders.Job, err error) {
	err = r.do(ctx, http.MethodPost, "/api/folders/job/cancel", nil, &j)
	return
}
func (r remoteFolders) Resume(ctx context.Context) (j folders.Job, err error) {
	err = r.do(ctx, http.MethodPost, "/api/folders/job/resume", nil, &j)
	return
}
func (r remoteFolders) Revert(ctx context.Context, role folders.Role) (v folders.View, err error) {
	var in any
	if role != "" {
		in = map[string]string{"role": string(role)}
	}
	err = r.do(ctx, http.MethodPost, "/api/folders/revert", in, &v)
	return
}
func (r remoteFolders) Restart(ctx context.Context) (rs folders.Restart, restarting bool, err error) {
	err = r.do(ctx, http.MethodPost, "/api/folders/restart", nil, &rs)
	return rs, rs.How == "automatic", err
}
func (r remoteFolders) StartDeleteOld(ctx context.Context, req folders.DeleteOldRequest) (o folders.Removal, err error) {
	err = r.do(ctx, http.MethodDelete, "/api/folders/old", req, &o)
	return
}
func (r remoteFolders) Removal(ctx context.Context) (*folders.Removal, error) {
	var o folders.Removal
	if err := r.do(ctx, http.MethodGet, "/api/folders/old/job", nil, &o); err != nil {
		return nil, err
	}
	return &o, nil
}
func (r remoteFolders) CancelRemoval(ctx context.Context) (o folders.Removal, err error) {
	err = r.do(ctx, http.MethodPost, "/api/folders/old/job/cancel", nil, &o)
	return
}

func runFolders(args []string, stdout, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprintln(stderr, `Usage: veritmo folders [show]
       veritmo folders check models|media DIR [--use|--copy]
       veritmo folders set models|media DIR --use|--copy [--accept CODE]...
       veritmo folders job | resume | cancel | revert [models|media] | restart
       veritmo folders delete-old models|media --confirm OLD_PATH [--accept shared]

Common flags: --server URL --token T (the running server); --db FILE --projects-dir DIR (when the server is stopped and the work is done here).
--use takes the folder as it is; --copy copies what is in use into it first. The folder is applied when the server restarts.`)
		return 2
	}
	sub := "show"
	rest := args
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, rest = args[0], args[1:]
	}
	fs := flag.NewFlagSet("folders "+sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	server := fs.String("server", "http://127.0.0.1:4666", "Address of the running server")
	token := fs.String("token", "", "Bearer token of the server (or VERITMO_TOKEN, or the token file)")
	dbPath := fs.String("db", ".orchestrator/orchestrator.db", "Database of the install (the choice is kept next to it)")
	projectsDir := fs.String("projects-dir", "projects", "Directory of the projects")
	use := fs.Bool("use", false, "Use what is already in the folder")
	cp := fs.Bool("copy", false, "Copy what is in use into the folder first")
	confirm := fs.String("confirm", "", "The old path, typed as it is, to delete it")
	asJSON := fs.Bool("json", false, "Print the answer as JSON")
	var accept stringList
	fs.Var(&accept, "accept", "A warning to accept (its code); repeatable")
	// the role and the folder come before or after the flags
	var pos []string
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		rest = fs.Args()
		if len(rest) > 0 {
			pos = append(pos, rest[0])
			rest = rest[1:]
		}
	}
	role := folders.Role("")
	if len(pos) > 0 && (pos[0] == "models" || pos[0] == "media") {
		role, pos = folders.Role(pos[0]), pos[1:]
	}
	dir := ""
	if len(pos) > 0 {
		dir = pos[0]
	}
	mode := folders.Mode("")
	switch {
	case *use && *cp:
		fmt.Fprintln(stderr, "fatal: --use and --copy are two ways: choose one")
		return 2
	case *use:
		mode = folders.UseThere
	case *cp:
		mode = folders.Copy
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	be, mgrDone, code := foldersBackendFor(ctx, *server, *token, *dbPath, *projectsDir, stderr)
	if be == nil {
		return code
	}
	defer mgrDone()
	out := &foldersOut{w: stdout, e: stderr, json: *asJSON}

	switch sub {
	case "show":
		v, err := be.View(ctx)
		if err != nil {
			return out.refused(err)
		}
		return out.view(v)
	case "check":
		if role == "" || dir == "" {
			return usage()
		}
		v, err := be.Check(ctx, folders.CheckRequest{Role: role, Dir: dir, Mode: mode})
		if err != nil {
			return out.refused(err)
		}
		return out.verdict(v)
	case "set":
		if role == "" || dir == "" || mode == "" {
			return usage()
		}
		j, err := be.Change(ctx, folders.ChangeRequest{Role: role, Dir: dir, Mode: mode, Accept: accept})
		if err != nil {
			return out.refused(err)
		}
		return out.follow(ctx, be, j)
	case "job":
		j, err := be.Job(ctx)
		if err != nil {
			return out.refused(err)
		}
		rm, _ := be.Removal(ctx)
		if j == nil && rm == nil {
			fmt.Fprintln(stdout, "no folder has been changed")
			return 0
		}
		code := 0
		if j != nil {
			code = out.jobStatus(*j)
		}
		if rm != nil && !out.json {
			fmt.Fprintf(stdout, "old folder of the %s: %s, %d of %d files read, %d deleted (%s)\n", rm.Role, rm.State, rm.FilesDone, rm.FilesTotal, rm.RemovedFiles, human(rm.RemovedBytes))
		}
		return code
	case "resume":
		j, err := be.Resume(ctx)
		if err != nil {
			return out.refused(err)
		}
		return out.follow(ctx, be, j)
	case "cancel":
		j, err := be.Cancel(ctx)
		if err != nil {
			return out.refused(err)
		}
		return out.jobStatus(j)
	case "revert":
		v, err := be.Revert(ctx, role)
		if err != nil {
			return out.refused(err)
		}
		fmt.Fprintln(stdout, "The change was undone: the folders are as they were. What was copied stays where it was made (nothing is deleted).")
		return out.view(v)
	case "restart":
		rs, restarting, err := be.Restart(ctx)
		if err != nil {
			return out.refused(err)
		}
		if restarting {
			fmt.Fprintln(stdout, "The server is restarting itself.")
			return 0
		}
		fmt.Fprintln(stdout, restartText(rs))
		return 0
	case "delete-old":
		if role == "" || *confirm == "" {
			return usage()
		}
		return deleteOld(ctx, be, out, stdout, stderr, folders.DeleteOldRequest{Role: role, Confirm: *confirm, Accept: accept})
	}
	return usage()
}

// foldersBackendFor picks the server when it answers and this process when it does not. A server that runs and does not answer is not worked around.
func foldersBackendFor(ctx context.Context, serverURL, token, db, projects string, stderr io.Writer) (foldersBackend, func(), int) {
	tok := token
	if tok == "" {
		tok = legacyname.Getenv("TOKEN")
	}
	if tok == "" {
		if b, err := os.ReadFile(filepath.Join(paths.Config(), "token")); err == nil {
			tok = strings.TrimSpace(string(b))
		}
	}
	r := remoteFolders{base: strings.TrimRight(serverURL, "/"), token: tok, client: &http.Client{Timeout: 2 * time.Minute}}
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	_, err := r.View(pingCtx)
	cancel()
	var ref *folders.Refusal
	if err == nil || errors.As(err, &ref) {
		return r, func() {}, 0 // it answered: even a refusal is the server's answer
	}
	if pid := runningServer(); pid != 0 {
		fmt.Fprintf(stderr, "fatal: the server is running (pid %d) and does not answer at %s: give --server and --token, or stop it\n", pid, serverURL)
		return nil, nil, 1
	}
	here, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return nil, nil, 1
	}
	host, _ := os.Hostname()
	res := folders.Resolve(folders.Inputs{DBPath: db, Getenv: os.Getenv, ConfigDir: mediapkg.UserConfigDir(os.Getenv)})
	if res.Warning != nil {
		fmt.Fprintf(stderr, "warning: %v\n", res.Warning)
	}
	pd := projects
	if res.ProjectsDir != "" {
		pd = res.ProjectsDir
	}
	absDB, _ := filepath.Abs(db)
	absPD, _ := filepath.Abs(pd)
	h := folders.Host{DBPath: absDB, InstallDir: here, Hostname: host, Resolved: res, ProjectsDir: absPD,
		Refresh: func() folders.Resolved {
			return folders.Resolve(folders.Inputs{DBPath: absDB, Getenv: os.Getenv, ConfigDir: mediapkg.UserConfigDir(os.Getenv)})
		}}
	// the same data as the server: the projects, the library, the digests of the catalog, the settings and the database (one function for both)
	server.FillFoldersHost(&h, server.FoldersHostInputs{ModelsDir: res.Models.Dir, DB: func() (*gorm.DB, func()) {
		if _, err := os.Stat(absDB); err != nil && !settings.GetDatabase().IsRemote() {
			return nil, nil // there is no database to look in, and looking must not make one
		}
		st, err := openStore(absDB, absPD, settings.GetDatabase())
		if err != nil {
			fmt.Fprintf(stderr, "warning: the database cannot be opened to look for paths of the old folder: %v\n", err)
			return nil, nil
		}
		return st.DB, func() { _ = st.Close() }
	}})
	m := folders.NewManager(h)
	fmt.Fprintln(stderr, "The server is not running: the work is done here, and the new folders apply when it starts.")
	return localFolders{m}, func() { m.Wait() }, 0
}

// foldersOut prints what the manager says.
type foldersOut struct {
	w, e io.Writer
	json bool
}

func (o *foldersOut) emit(v any) bool {
	if !o.json {
		return false
	}
	enc := json.NewEncoder(o.w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return true
}

func (o *foldersOut) view(v folders.View) int {
	if o.emit(v) {
		return 0
	}
	if v.Locked {
		fmt.Fprintf(o.w, "The folders are fixed from outside (%s): they cannot be changed from here.\n", v.LockedBy)
	}
	for _, f := range v.Folders {
		fmt.Fprintf(o.w, "%s: %s\n", f.Role, f.Dir)
		fmt.Fprintf(o.w, "  from: %s", f.Source)
		if f.Layout != "" {
			fmt.Fprintf(o.w, ", layout: %s", f.Layout)
		}
		if f.Network {
			fmt.Fprint(o.w, ", network folder")
		}
		fmt.Fprintln(o.w)
		if f.Available {
			fmt.Fprintf(o.w, "  free: %s of %s\n", human(int64(f.FreeBytes)), human(int64(f.TotalBytes)))
		} else {
			fmt.Fprintf(o.w, "  NOT AVAILABLE: %s\n", f.Problem)
		}
		for _, u := range f.SharedBy {
			fmt.Fprintf(o.w, "  also used by: %s %s\n", u.Host, u.InstallDir)
		}
		if f.Old != nil {
			fmt.Fprintf(o.w, "  old folder: %s (%s in %d files; %s)\n", f.Old.Dir, human(f.Old.Bytes), f.Old.Files, deleteHint(f.Role, *f.Old))
		}
	}
	if v.ChoiceProblem != nil {
		fmt.Fprintf(o.w, "ATTENTION: %s\n  file: %s\n  nothing is written until you choose again: veritmo folders set models|media <folder> --use, then restart\n", v.ChoiceProblem.Message, v.ChoiceProblem.Detail.Path)
	}
	for _, n := range v.Notes {
		fmt.Fprintf(o.w, "NOTE: %s\n", n.Message)
	}
	if v.Job != nil {
		fmt.Fprintf(o.w, "last change: %s\n", jobLine(*v.Job))
	}
	if v.Restart.Pending {
		fmt.Fprintln(o.w, restartText(v.Restart))
	}
	return 0
}

func deleteHint(role folders.Role, old folders.OldFolder) string {
	if old.Removal != nil && old.Removal.State == folders.RemovalRunning {
		return "being deleted now: veritmo folders job shows how it goes, delete-old --confirm … again after a cut goes on"
	}
	if old.CanDelete {
		return "it can be deleted: veritmo folders delete-old " + string(role) + " --confirm " + old.Dir
	}
	return "it cannot be deleted now: " + strings.Join(old.Blockers, ", ")
}

func restartText(r folders.Restart) string {
	s := "The change applies when the server restarts."
	if r.Text != nil {
		s = r.Text.EN
	}
	if r.Command != "" {
		s += " (" + r.Command + ")"
	}
	return s
}

func (o *foldersOut) verdict(v folders.Verdict) int {
	if o.emit(v) {
		if v.OK {
			return 0
		}
		return 2
	}
	if v.OK {
		fmt.Fprintf(o.w, "%s can be used.", v.Dir)
		if v.NeededBytes > 0 {
			fmt.Fprintf(o.w, " A copy still needs %s; %s free.", human(v.NeededBytes), human(v.FreeBytes))
			if v.AlreadyBytes > 0 {
				fmt.Fprintf(o.w, " (%s of %s are there already.)", human(v.AlreadyBytes), human(v.TotalBytes))
			}
		}
		if v.VerifySecs > 0 {
			fmt.Fprintf(o.w, " Checking it takes about %s.", (time.Duration(v.VerifySecs) * time.Second).Round(time.Second))
		}
		fmt.Fprintln(o.w)
	} else {
		fmt.Fprintf(o.e, "%s cannot be used:\n", v.Dir)
	}
	for _, p := range v.Problems {
		fmt.Fprintf(o.e, "  problem [%s]: %s\n", p.Code, p.Message)
	}
	for _, p := range v.Warnings {
		fmt.Fprintf(o.w, "  warning [%s]: %s\n", p.Code, p.Message)
	}
	if v.OK {
		return 0
	}
	return 2
}

func jobLine(j folders.Job) string {
	s := fmt.Sprintf("%s %s -> %s: %s", j.Role, j.From, j.To, j.State)
	if j.State == folders.StateCopying || j.State == folders.StateVerifying {
		s += fmt.Sprintf(" %d/%d files, %s of %s", j.FilesDone, j.FilesTotal, human(j.BytesDone), human(j.BytesTotal))
		if j.Rate > 0 {
			s += fmt.Sprintf(", %s/s", human(j.Rate))
		}
		if j.ETASeconds > 0 {
			s += fmt.Sprintf(", %s left", (time.Duration(j.ETASeconds) * time.Second).Round(time.Second))
		}
	}
	if j.Error != nil {
		s += ": " + j.Error.Message
	}
	return s
}

func (o *foldersOut) jobStatus(j folders.Job) int {
	if o.emit(j) {
		return jobExit(j)
	}
	fmt.Fprintln(o.w, jobLine(j))
	for _, c := range j.Conflicts {
		fmt.Fprintf(o.w, "  conflict: %s\n", c)
	}
	for _, r := range j.References {
		fmt.Fprintf(o.w, "  names the old folder: %s (%d)\n", r.Where, r.Count)
	}
	return jobExit(j)
}

func jobExit(j folders.Job) int {
	switch j.State {
	case folders.StateFailed, folders.StateCancelled, folders.StateInterrupted:
		return 1
	}
	return 0
}

// follow shows the change going on until it ends. A copy that is cut with Ctrl-C is cancelled and can be continued.
func (o *foldersOut) follow(ctx context.Context, be foldersBackend, j folders.Job) int {
	if o.json {
		o.emit(j)
	}
	last := ""
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		cur, err := be.Job(context.Background())
		if err != nil {
			return o.refused(err)
		}
		if cur != nil {
			j = *cur
		}
		switch j.State {
		case folders.StateRestartPending, folders.StateDone, folders.StateFailed, folders.StateCancelled, folders.StateInterrupted:
			if be.Local() {
				if m, ok := be.(localFolders); ok {
					m.Wait()
				}
			}
			cur, _ := be.Job(context.Background())
			if cur != nil {
				j = *cur
			}
			code := o.jobStatus(j)
			switch j.State {
			case folders.StateRestartPending:
				v, _ := be.View(context.Background())
				fmt.Fprintln(o.w, restartText(v.Restart))
				fmt.Fprintf(o.w, "To go back before that: veritmo folders revert %s\n", j.Role)
			case folders.StateFailed, folders.StateCancelled, folders.StateInterrupted:
				fmt.Fprintln(o.w, "Nothing was changed. To go on: veritmo folders resume")
			}
			return code
		}
		if line := jobLine(j); line != last && !o.json {
			fmt.Fprintln(o.w, line)
			last = line
		}
		select {
		case <-ctx.Done():
			_, _ = be.Cancel(context.Background())
			fmt.Fprintln(o.w, "Cut. What was copied is kept: veritmo folders resume goes on from there.")
			return 1
		case <-tick.C:
		}
	}
}

// refused prints why nothing was done and exits with 2 for a refusal, 1 for anything else.
func (o *foldersOut) refused(err error) int {
	var ref *folders.Refusal
	if !errors.As(err, &ref) {
		fmt.Fprintf(o.e, "fatal: %v\n", err)
		return 1
	}
	fmt.Fprintf(o.e, "refused: %s\n", ref.Message)
	for _, p := range ref.Problems {
		fmt.Fprintf(o.e, "  problem [%s]: %s\n", p.Code, p.Message)
	}
	for _, p := range ref.Warnings {
		fmt.Fprintf(o.e, "  warning [%s]: %s   (go on with --accept %s)\n", p.Code, p.Message, p.Code)
	}
	for _, b := range ref.Busy {
		fmt.Fprintf(o.e, "  going on: %s %s %s\n", b.Kind, b.ID, b.Project)
	}
	return 2
}

// foldersResolve is what `serve` would use in the install at dir.
func foldersResolve(dir string) folders.Resolved {
	return folders.Resolve(folders.Inputs{DBPath: filepath.Join(dir, ".orchestrator", "orchestrator.db"), Getenv: os.Getenv, ConfigDir: mediapkg.UserConfigDir(os.Getenv)})
}

// deleteOld starts the deletion of the old folder and stays until it ends, saying how it goes. It goes on in the server (or in this process when the server is
// stopped); Ctrl-C cuts it, and asking again goes on.
func deleteOld(ctx context.Context, be foldersBackend, out *foldersOut, stdout, stderr io.Writer, req folders.DeleteOldRequest) int {
	rm, err := be.StartDeleteOld(ctx, req)
	if err != nil {
		return out.refused(err)
	}
	sig, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	lastLine := time.Time{}
	cutAsked := false
	for rm.State == folders.RemovalRunning {
		select {
		case <-sig.Done():
			if !cutAsked {
				cutAsked = true
				fmt.Fprintln(stderr, "Cutting it: what was deleted stays deleted, and asking again goes on.")
				cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				_, _ = be.CancelRemoval(cctx)
				cancel()
			}
		case <-tick.C:
		}
		cur, err := be.Removal(context.Background())
		if err != nil {
			fmt.Fprintf(stderr, "fatal: the deletion cannot be read: %v\n", err)
			return 1
		}
		rm = *cur
		if !out.json && rm.State == folders.RemovalRunning && time.Since(lastLine) > 3*time.Second {
			lastLine = time.Now()
			fmt.Fprintf(stderr, "%s %d of %d files (%s of %s)\n", rm.Phase, rm.FilesDone, rm.FilesTotal, human(rm.BytesDone), human(rm.BytesTotal))
		}
	}
	if out.emit(rm) {
		if rm.State == folders.RemovalDone {
			return 0
		}
		return 1
	}
	switch rm.State {
	case folders.RemovalDone:
		fmt.Fprintf(stdout, "Deleted %d files, %s.\n", rm.RemovedFiles, human(rm.RemovedBytes))
		if len(rm.Left) > 0 {
			fmt.Fprintf(stdout, "Left in the old folder, because they are not in the new one or differ from it (%d):\n", len(rm.Left)+rm.LeftMore)
			for _, l := range rm.Left {
				fmt.Fprintf(stdout, "  %s\n", l)
			}
		}
		return 0
	case folders.RemovalCancelled, folders.RemovalInterrupted:
		fmt.Fprintf(stdout, "Cut after %d files (%s). Run the same command again to go on.\n", rm.RemovedFiles, human(rm.RemovedBytes))
	default:
		msg := "it stopped"
		if rm.Error != nil {
			msg = rm.Error.Message
		}
		fmt.Fprintf(stderr, "fatal: the deletion failed: %s\nRun the same command again to go on.\n", msg)
	}
	return 1
}
