package setup

// installed.go: what an install holds, grouped for a person (programs and libraries, models, their own data), and the removal in three ways (everything,
// only the models, a chosen set) over the engine of uninstall.go. It is what the dashboard's uninstall screens ask the server for; nothing here knows HTTP.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"veritmo/internal/platform/proc"
)

// The ways to remove.
const (
	ModeAll          = "all"           // every item (and, only here, the person's data if they chose it)
	ModeKeepPrograms = "keep-programs" // only the models of the record: programs, libraries and data stay
	ModeCustom       = "custom"        // the items named by Keys
)

// InstalledItem is one thing of a group: an item of the record (Key, Name, Kind) or something of the person's (Path).
type InstalledItem struct {
	Key       string   `json:"key,omitempty"`
	Name      string   `json:"name,omitempty"`
	Kind      string   `json:"kind,omitempty"`
	Path      string   `json:"path,omitempty"`
	SizeBytes int64    `json:"size_bytes"`
	Files     int      `json:"files,omitempty"`
	Features  []string `json:"features,omitempty"`
}

// InstalledGroup is programs, models or data, with what they add up to.
type InstalledGroup struct {
	ID        string          `json:"id"`
	SizeBytes int64           `json:"size_bytes"`
	Items     []InstalledItem `json:"items"`
}

// Installed is what the install record of a folder holds.
type Installed struct {
	Installed  bool             `json:"installed"`
	Dir        string           `json:"dir,omitempty"`
	Mode       string           `json:"mode,omitempty"` // native, or docker when the folder is a Compose stack (not removed from here)
	Groups     []InstalledGroup `json:"groups"`
	TotalBytes int64            `json:"total_bytes"`
	Launchers  []string         `json:"launchers"`
}

// IsModelKey says whether an item key is a model (the rest are programs and libraries).
func IsModelKey(key string) bool { return strings.HasPrefix(key, "model/") }

// programName is how a program or library of the record is called: "sd (cuda)" for archive/sd/cuda.
func programName(key string) string {
	parts := strings.Split(strings.Trim(key, "/"), "/")
	switch {
	case len(parts) >= 3 && parts[2] != "":
		return parts[1] + " (" + parts[2] + ")"
	case len(parts) >= 2:
		return parts[1]
	}
	return key
}

// dockerFolder says whether dir is the Compose stack of a Docker install rather than a native one.
func dockerFolder(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, ".env")); err != nil {
		return false
	}
	for _, f := range []string{"compose.yaml", "compose.yml", "docker-compose.yml", "docker-compose.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			return true
		}
	}
	return false
}

// InspectInstall reads the record of dir. nameOf gives the name of a model by its item key ("" when it does not know it).
func InspectInstall(dir string, nameOf func(key string) string) Installed {
	out := Installed{Groups: []InstalledGroup{}, Launchers: []string{}}
	rec, ok := LoadRecord(dir)
	if !ok {
		if dockerFolder(dir) {
			out.Mode = "docker"
		}
		return out
	}
	out.Installed, out.Dir, out.Mode = true, cleanDir(dir), "native"
	programs := InstalledGroup{ID: "programs", Items: []InstalledItem{}}
	models := InstalledGroup{ID: "models", Items: []InstalledItem{}}
	keys := make([]string, 0, len(rec.Items))
	for k := range rec.Items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		it := rec.Items[k]
		item := InstalledItem{Key: k, SizeBytes: it.Size(), Files: len(it.Files), Features: it.Features}
		if IsModelKey(k) {
			item.Kind, item.Name = "model", k
			if nameOf != nil {
				if n := nameOf(k); n != "" {
					item.Name = n
				}
			}
			models.Items = append(models.Items, item)
			models.SizeBytes += item.SizeBytes
			continue
		}
		item.Kind, item.Name = strings.SplitN(k, "/", 2)[0], programName(k)
		programs.Items = append(programs.Items, item)
		programs.SizeBytes += item.SizeBytes
	}
	data := InstalledGroup{ID: "data", Items: []InstalledItem{}}
	if plan, err := PlanRemoval(dir, nil); err == nil {
		for _, d := range plan.Data {
			data.Items = append(data.Items, InstalledItem{Path: d.Path, SizeBytes: d.Size})
			data.SizeBytes += d.Size
		}
		for _, i := range plan.Icons {
			out.Launchers = append(out.Launchers, filepath.Base(i))
		}
	}
	out.Groups = []InstalledGroup{programs, models, data}
	for _, g := range out.Groups {
		out.TotalBytes += g.SizeBytes
	}
	return out
}

// UninstallRequest is the body of a plan and of a removal. PlanID and ConfirmText come only with the removal.
type UninstallRequest struct {
	Mode        string   `json:"mode"`
	Keys        []string `json:"keys,omitempty"`
	WithData    bool     `json:"with_data,omitempty"`
	PlanID      string   `json:"plan_id,omitempty"`
	ConfirmText string   `json:"confirm_text,omitempty"`
}

// UninstallPlan is what a removal would do (see RemovalPlan) in the terms of the three ways, with an id that names exactly this plan.
type UninstallPlan struct {
	PlanID      string      `json:"plan_id"`
	Mode        string      `json:"mode"`
	Items       []string    `json:"items"`
	Files       int         `json:"files"`
	FreedBytes  int64       `json:"freed_bytes"`
	Kept        []KeptFile  `json:"kept"`
	Data        []DataEntry `json:"data"`
	DataDeleted bool        `json:"data_deleted"`
	Everything  bool        `json:"everything"`
	Icons       []string    `json:"icons"`
	StopsServer bool        `json:"stops_server"`

	removal RemovalPlan
}

// UninstallError is a refusal with the code the API answers.
type UninstallError struct {
	Code string
	Msg  string
}

func (e UninstallError) Error() string { return e.Msg }

// Codes of the refusals of an uninstall.
const (
	CodeInvalid         = "invalid_request"
	CodeConfirmRequired = "confirm_required"
	CodeNoRecord        = "no-record"
	CodeNothingToRemove = "nothing-to-remove"
	CodeDocker          = "unsupported"
	CodePlanChanged     = "plan-changed"
)

// ConfirmOK says whether the person typed the word that confirms deleting their data.
func ConfirmOK(text string) bool {
	switch strings.ToLower(strings.Join(strings.Fields(text), " ")) {
	case "delete my data", "borrar mis datos":
		return true
	}
	return false
}

// PlanUninstall works out the removal of the request in dir without touching anything.
func PlanUninstall(dir string, req UninstallRequest) (UninstallPlan, error) {
	rec, ok := LoadRecord(dir)
	if !ok {
		if dockerFolder(dir) {
			return UninstallPlan{}, UninstallError{CodeDocker, "this install runs in Docker: stop and remove it with `docker compose down` in its folder"}
		}
		return UninstallPlan{}, UninstallError{CodeNoRecord, ErrNoRecord.Error()}
	}
	var keys []string
	switch req.Mode {
	case ModeAll:
	case ModeKeepPrograms:
		for k := range rec.Items {
			if IsModelKey(k) {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			return UninstallPlan{}, UninstallError{CodeNothingToRemove, "there is no model installed to remove"}
		}
	case ModeCustom:
		if len(req.Keys) == 0 {
			return UninstallPlan{}, UninstallError{CodeInvalid, "mode custom needs the keys of the items to remove"}
		}
		keys = req.Keys
	default:
		return UninstallPlan{}, UninstallError{CodeInvalid, fmt.Sprintf("mode %q is not one of all, keep-programs, custom", req.Mode)}
	}
	if req.WithData && req.Mode != ModeAll {
		return UninstallPlan{}, UninstallError{CodeInvalid, "the data is removed only with mode all"}
	}
	rp, err := PlanRemoval(dir, keys)
	if err != nil {
		return UninstallPlan{}, UninstallError{CodeInvalid, err.Error()}
	}
	p := UninstallPlan{Mode: req.Mode, Items: rp.Items, Files: len(rp.Files), FreedBytes: rp.FreedBytes, Kept: rp.Kept, Data: rp.Data,
		DataDeleted: req.WithData && rp.Everything, Everything: rp.Everything, Icons: rp.Icons, removal: rp}
	for _, k := range rp.Items {
		if !IsModelKey(k) {
			p.StopsServer = true
		}
	}
	p.StopsServer = p.StopsServer || rp.Everything
	h := sha256.New()
	fmt.Fprintf(h, "%s|%v|%v\n", p.Mode, p.DataDeleted, p.Everything)
	for _, k := range rp.Items {
		fmt.Fprintln(h, "i", k)
	}
	for _, f := range rp.Files {
		fmt.Fprintln(h, "f", f)
	}
	for _, d := range rp.Data {
		fmt.Fprintln(h, "d", d.Path, d.Size)
	}
	p.PlanID = hex.EncodeToString(h.Sum(nil))[:24]
	return p, nil
}

// UninstallResult is what a removal did.
type UninstallResult struct {
	At           string     `json:"at"`
	Dir          string     `json:"dir"`
	Mode         string     `json:"mode"`
	RemovedFiles int        `json:"removed_files"`
	FreedBytes   int64      `json:"freed_bytes"`
	Kept         []KeptFile `json:"kept"`
	Error        string     `json:"error,omitempty"`
}

// ExecuteUninstall carries out a plan made by PlanUninstall.
func ExecuteUninstall(ctx context.Context, dir string, p UninstallPlan, withData bool) (UninstallResult, error) {
	res := UninstallResult{At: time.Now().UTC().Format(time.RFC3339), Dir: cleanDir(dir), Mode: p.Mode, Kept: p.Kept}
	left, err := RemoveReport(ctx, dir, p.removal, withData && p.Everything)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	seen := map[string]bool{}
	for _, k := range res.Kept {
		seen[k.Path] = true
	}
	res.Kept = append([]KeptFile{}, res.Kept...)
	for _, k := range left { // the icons that stayed are said, with why (the plan may have said it already)
		if !seen[k.Path] {
			res.Kept = append(res.Kept, k)
		}
	}
	res.RemovedFiles, res.FreedBytes = p.Files, p.FreedBytes
	return res, nil
}

// UninstallJob is what the detached helper reads: the removal to do once the server that asked for it has stopped.
type UninstallJob struct {
	Dir       string           `json:"dir"`
	Request   UninstallRequest `json:"request"`
	ServerPID int              `json:"server_pid"`
	// ListenAddr is where the server that asked listened: when the removal ends the helper answers there with the result, so the dashboard that is
	// still open in the browser can say it is done (the server that served it is gone).
	ListenAddr string `json:"listen_addr,omitempty"`
}

// ResultFile is where the helper leaves what it did (next to the notes of the installs that run, in the user's configuration folder).
func ResultFile() string { return filepath.Join(filepath.Dir(activeRoot()), "last-uninstall.json") }

// StartUninstallHelper writes the job and starts `<binary> setup --uninstall-run <job>` apart from this process: it waits for the server to be gone, removes
// and writes ResultFile. It returns once the helper is started.
func StartUninstallHelper(binary string, job UninstallJob) (string, error) {
	dir := filepath.Dir(ResultFile())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	b, _ := json.Marshal(job)
	file := filepath.Join(dir, "uninstall-job.json")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		return "", err
	}
	// outside the job object of the server that asks (on Windows the server is in one that ends what is in it when it dies, and this has to outlive it)
	start := func(apart bool) (*exec.Cmd, error) {
		cmd := exec.Command(binary, "setup", "--uninstall-run", file)
		cmd.Dir = os.TempDir() // never the install folder: a process that is inside a folder keeps it from being removed on Windows
		if apart {
			proc.DetachApart(cmd)
		} else {
			proc.Detach(cmd)
		}
		return cmd, cmd.Start()
	}
	cmd, err := start(true)
	if err != nil {
		cmd, err = start(false) // the system did not allow the escape: it runs all the same
	}
	if err != nil {
		return "", fmt.Errorf("starting the helper: %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return ResultFile(), nil
}

// RunUninstallJob is the helper: it waits for the server to end, removes what the job says and writes the result.
func RunUninstallJob(ctx context.Context, file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	_ = os.Remove(file)
	var job UninstallJob
	if err := json.Unmarshal(b, &job); err != nil {
		return err
	}
	deadline := time.Now().Add(60 * time.Second)
	for job.ServerPID > 0 && proc.Alive(job.ServerPID) && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
	res := UninstallResult{At: time.Now().UTC().Format(time.RFC3339), Dir: cleanDir(job.Dir), Mode: job.Request.Mode, Kept: []KeptFile{}}
	plan, err := PlanUninstall(job.Dir, job.Request)
	if err == nil {
		res, err = ExecuteUninstall(ctx, job.Dir, plan, job.Request.WithData)
	}
	if err != nil {
		res.Error = err.Error()
	}
	if res.Kept == nil {
		res.Kept = []KeptFile{}
	}
	out, _ := json.MarshalIndent(res, "", "  ")
	_ = os.MkdirAll(filepath.Dir(ResultFile()), 0o700)
	if werr := os.WriteFile(ResultFile(), out, 0o600); werr != nil && err == nil {
		err = werr
	}
	if job.ListenAddr != "" {
		ServeUninstallResult(ctx, job.ListenAddr, out, resultLingerFor, resultServeFor)
	}
	return err
}

// ResultPath is the path the helper answers on with the result of the removal (the dashboard asks for it after the server has stopped).
const ResultPath = "/api/install/uninstall/result"

// How long the helper keeps answering: until a few seconds after the page has read the result, and never more than the second.
const (
	resultLingerFor = 5 * time.Second
	resultServeFor  = 5 * time.Minute
)

// ServeUninstallResult answers GET ResultPath with body on addr (the address the stopped server had) until linger after the first time it was read, or
// until max passes. It gives up quietly when the address cannot be taken: the result is in ResultFile anyway.
func ServeUninstallResult(ctx context.Context, addr string, body []byte, linger, max time.Duration) {
	var ln net.Listener
	var err error
	for try := 0; try < 50; try++ { // the port is free a moment after the server ends
		if ln, err = net.Listen("tcp", addr); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	if err != nil {
		return
	}
	read := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+ResultPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(body)
		select {
		case read <- struct{}{}:
		default:
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	select {
	case <-read:
		select {
		case <-time.After(linger):
		case <-ctx.Done():
		}
	case <-time.After(max):
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdown)
}
