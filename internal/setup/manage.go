package setup

// manage.go: what the page shows about an install that is already there, and the care an uninstall takes with the server that is running in it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"time"
	"veritmo/internal/capability"
	"veritmo/internal/launcher"
	"veritmo/internal/platform/machine"

	"veritmo/internal/platform/proc"
)

// ManageItem is one installed item as the page lists it.
type ManageItem struct {
	Key string `json:"key"`
	// Title is what the person reads instead of the key.
	Title    capability.Text `json:"title"`
	Size     int64           `json:"size"`
	Files    int             `json:"files"`
	At       string          `json:"at"`
	Features []string        `json:"features,omitempty"`
	// List is the files of the item with their size, so that the page can unfold them (the biggest first, at most maxListed; More says how many are left out).
	List []ManageFile `json:"list,omitempty"`
	More int          `json:"more,omitempty"`
}

// ManageFile is one file of an installed item.
type ManageFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// maxListed is how many files of one item the management screen lists (a Chrome install brings hundreds).
const maxListed = 300

func listOf(it RecordedItem) ([]ManageFile, int) {
	list := make([]ManageFile, 0, len(it.Files))
	for _, f := range it.Files {
		list = append(list, ManageFile{Path: f.Path, Size: f.Size})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Size != list[j].Size {
			return list[i].Size > list[j].Size
		}
		return list[i].Path < list[j].Path
	})
	if len(list) > maxListed {
		return list[:maxListed], len(list) - maxListed
	}
	return list, 0
}

// ServerState says whether a server is running for the install. Ours is true when it is the one `veritmo setup` recorded for this folder (alive, and the
// process that started then); Running with Ours false is a server on the address of an install that this folder cannot vouch for.
type ServerState struct {
	Running bool `json:"running"`
	Ours    bool `json:"ours"`
	PID     int  `json:"pid,omitempty"`
	Port    int  `json:"port,omitempty"`
	// Here is true when the server that answers is the one of this folder, known by the folder it says it runs in (a server that was started by hand, with
	// the script of the install, is not the recorded one but it is this one). Ours is the stronger claim: it is the process this page started and can stop.
	Here bool `json:"here,omitempty"`
	// Serving is true when the server that answers is the one that serves this very page (`veritmo serve` with the page at /setup/): it is known to be the one of
	// the folder it runs in, and a removal hands the work to a helper that waits for it to stop (see handleRemove).
	Serving bool   `json:"serving,omitempty"`
	URL     string `json:"url,omitempty"` // where the product is, when a server answers
}

// ManageState is what the management screen shows.
type ManageState struct {
	Installed  bool         `json:"installed"` // the folder holds a record
	Dir        string       `json:"dir"`
	Items      []ManageItem `json:"items"`
	TotalBytes int64        `json:"total_bytes"`
	Data       []DataEntry  `json:"data"`
	Server     ServerState  `json:"server"`
	Icons      []string     `json:"icons"` // the icons that open Veritmo and are still there (the app, the shortcut)
	Where      WhereInfo    `json:"where"` // where everything is: what the person is told once it is installed
	// New is what fits this machine now and did not at the last install, and is not installed: a card or more memory came, a verdict changed. Empty when the record has
	// no verdicts to compare with. The server fills it (it knows the machine and the table); ReadManage does not.
	New []NewFeature `json:"new,omitempty"`
	// Device is the device the install was made for and whether it is locked (engines are installed); nil when there is no record.
	Device *RecordedDevice `json:"device,omitempty"`
	// ServerOnly says the install was made as the server only; CanAddDashboard that the release in use carries a dashboard to add (the server fills it).
	ServerOnly      bool `json:"server_only,omitempty"`
	CanAddDashboard bool `json:"can_add_dashboard,omitempty"`
	// Embedded says the page is served by the server of the install (so the address of the product is the one the page was opened with, not the local one),
	// and Desktop that this machine has a desktop to leave an icon on: a container or a server with no screen has none, and the page does not talk about one.
	Embedded bool `json:"embedded"`
	Desktop  bool `json:"desktop"`
}

// WhereInfo is what the person needs to find Veritmo again: the address, the folder, the script that starts it (for when there is no icon) and the log.
type WhereInfo struct {
	URL         string `json:"url"`
	Dir         string `json:"dir"`
	StartScript string `json:"start_script,omitempty"`
	Log         string `json:"log,omitempty"`
}

// whereIs says where everything of a native install in dir is; a file that is not there is left out.
func whereIs(dir string) WhereInfo {
	w := WhereInfo{URL: ProductAddress(dir), Dir: dir}
	name, _ := StartScript(runtime.GOOS, dir, "", false)
	if p := filepath.Join(dir, name); fileExists(p) {
		w.StartScript = p
	}
	if p := filepath.Join(dir, "veritmo.log"); fileExists(p) {
		w.Log = p
	}
	return w
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// healthProbe says whether a Veritmo server answers on the address of a native install. A variable so that the tests do not need one.
var healthProbe = func(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+NativeAddress+"/api/health", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// serverDirProbe asks the server that answers on the address of a native install which install folder it runs in ("" when it does not say). A variable so
// that the tests do not need one.
var serverDirProbe = func(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+NativeAddress+"/api/environment", nil)
	if err != nil {
		return ""
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var env struct {
		Install struct {
			Dir string `json:"dir"`
		} `json:"install"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&env) != nil {
		return ""
	}
	return env.Install.Dir
}

// sameDir says whether two paths are the same folder (symbolic links followed, so that /var and /private/var are one).
func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// ReadManage reads the state of the install folder dir.
func ReadManage(ctx context.Context, dir string) ManageState {
	m := ManageState{Dir: dir, Items: []ManageItem{}, Data: []DataEntry{}, Icons: []string{}, Where: WhereInfo{URL: "http://" + NativeAddress + "/", Dir: dir}}
	rec, ok := LoadRecord(dir)
	if !ok {
		return m
	}
	m.Installed = true
	m.ServerOnly = rec.ServerOnly
	m.Device = &RecordedDevice{Device: rec.Device, Backend: rec.Backend, Locked: rec.EnginesInstalled()}
	every := map[string]bool{}
	for key, it := range rec.Items {
		list, more := listOf(it)
		m.Items = append(m.Items, ManageItem{Key: key, Size: it.Size(), Files: len(it.Files), At: it.At, Features: it.Features, List: list, More: more})
		m.TotalBytes += it.Size()
		for _, f := range it.Files {
			every[f.Path] = true
		}
	}
	sort.Slice(m.Items, func(i, j int) bool { return m.Items[i].Key < m.Items[j].Key })
	if d := dataOf(dir, every, rec.Preexisting); d != nil {
		m.Data = d
	}
	m.Server = serverOf(ctx, dir, rec)
	m.Icons = iconsOf(rec)
	m.Where = whereIs(dir)
	return m
}

func serverOf(ctx context.Context, dir string, rec Record) ServerState {
	url := "http://" + NativeAddress + "/"
	if srv := rec.Server; srv != nil && ownServerAlive(srv) {
		return ServerState{Running: true, Ours: true, Here: true, PID: srv.PID, Port: srv.Port, URL: url}
	}
	if healthProbe(ctx) {
		return ServerState{Running: true, Here: sameDir(serverDirProbe(ctx), dir), URL: url}
	}
	return ServerState{}
}

// ownServerAlive is whether the recorded process is still the one that was started: alive and with the start time that was recorded.
func ownServerAlive(srv *RecordedServer) bool {
	if srv.PID <= 0 || !proc.Alive(srv.PID) {
		return false
	}
	if srv.Started == "" {
		return true
	}
	want, err := time.Parse(time.RFC3339Nano, srv.Started)
	if err != nil {
		return false
	}
	got, err := proc.StartTime(srv.PID)
	if err != nil {
		return false
	}
	d := got.Sub(want)
	return d <= 2*time.Second && d >= -2*time.Second
}

// nativePort is the port of the server of a native install; listenerPID tells which process listens on it (a variable so that the tests do not need one).
const nativePort = 4666

var listenerPID = proc.ListenerPID

// ErrServerRunning is returned when a server that is not the recorded one answers on the address of the install: the uninstall does not guess.
var ErrServerRunning = errors.New("a Veritmo server is running and this page does not know that it is the one of this install: stop it first")

// StopServer stops the server this folder recorded, if it is running. It returns ErrServerRunning when another server holds the address, unless
// ignore says that the person knows.
func StopServer(ctx context.Context, dir string, ignore bool) error {
	rec, _ := LoadRecord(dir)
	st := serverOf(ctx, dir, rec)
	switch {
	case !st.Running:
		return nil
	case st.Ours:
		if err := proc.StopPID(st.PID, 20*time.Second); err != nil {
			return fmt.Errorf("stopping the server of this install: %w", err)
		}
		return nil
	case st.Here:
		// the server says it runs in this folder but nobody recorded it (it was started by hand with the start script): the process that listens on its
		// port is it, and it goes too. Without it, the folder would be deleted under a server that keeps its database open.
		if pid, err := listenerPID(nativePort); err == nil {
			if err := proc.StopPID(pid, 20*time.Second); err != nil {
				return fmt.Errorf("stopping the server of this install: %w", err)
			}
			return nil
		}
	case ignore:
		return nil
	}
	if ignore {
		return nil
	}
	return ErrServerRunning
}

// iconsOf lists the icons of the record that exist: the app, the shortcut or the .desktop, not the folder of icons.
func iconsOf(rec Record) []string {
	out := []string{}
	for _, e := range rec.Launchers {
		if filepath.Base(e.Path) == launcher.Folder {
			continue
		}
		if _, err := os.Lstat(e.Path); err == nil {
			out = append(out, e.Path)
		}
	}
	return out
}

// LauncherAnswer is what the page is told about the icons.
type LauncherAnswer struct {
	Icons  []string           `json:"icons"`  // where they are
	Failed []launcher.Failure `json:"failed"` // the ones that could not be made, and why
}

// ensureLauncher makes the icons of the install in dir when the record does not have all of them (or when force), records them and says where they are.
// It is best effort: an icon that cannot be made is told, it does not fail what called it.
func (s *Server) ensureLauncher(dir string, force bool) LauncherAnswer {
	ans := LauncherAnswer{Icons: []string{}, Failed: []launcher.Failure{}}
	rec, ok := LoadRecord(dir)
	if !ok || s.d.Launcher == nil {
		return ans
	}
	// an install made before the entry of Windows' list of apps (or the app that uninstalls, on macOS) existed does not have it: it is made now
	needsMore := missingUninstallEntry(rec)
	if have := iconsOf(rec); !force && !needsMore && len(have) > 0 && len(have) == countIcons(rec) {
		ans.Icons = have
		return ans
	}
	res := s.d.Launcher(dir)
	ans.Failed = append(ans.Failed, res.Failed...)
	kept := []launcher.Entry{}
	for _, old := range rec.Launchers { // the ones that are still there and were not made again stay
		redone := false
		for _, e := range res.Made {
			redone = redone || e.Path == old.Path
		}
		if _, err := os.Lstat(old.Path); err == nil && !redone {
			kept = append(kept, old)
		}
	}
	rec.Launchers = append(kept, res.Made...)
	if res.Registry != "" {
		rec.Registry = res.Registry
	}
	_ = rec.save(dir)
	ans.Icons = iconsOf(rec)
	return ans
}

// missingUninstallEntry says whether the record has the icons of a system but not the way to uninstall that system gets: on Windows the entry of the list of
// installed apps, on macOS the app that opens the removal. It reads the record, not the machine it runs on.
func missingUninstallEntry(rec Record) bool {
	var app, lnk, uninstallApp bool
	for _, e := range rec.Launchers {
		switch filepath.Base(e.Path) {
		case "Veritmo.app":
			app = true
		case launcher.UninstallApp:
			uninstallApp = true
		case "Veritmo.lnk":
			lnk = true
		}
	}
	return (app && !uninstallApp) || (lnk && rec.Registry == "")
}

// countIcons is how many icons (not counting the folder) the record lists.
func countIcons(rec Record) int {
	n := 0
	for _, e := range rec.Launchers {
		if filepath.Base(e.Path) != launcher.Folder {
			n++
		}
	}
	return n
}

// NewFeature is a feature that fits the machine now, did not when the install was made, and is not installed.
type NewFeature struct {
	ID    string          `json:"id"`
	Area  string          `json:"area"`
	Title capability.Text `json:"title"`
	// Was is the verdict at the install and Now the verdict today.
	Was    string          `json:"was"`
	Now    string          `json:"now"`
	Reason capability.Text `json:"reason"`
}

// fitsNow says whether a verdict is a way a feature runs (the verdicts the plan preselects).
func fitsNow(v string) bool {
	switch v {
	case capability.Yes, capability.Tight, capability.Experimental, capability.YesSlow, capability.TightSlow:
		return true
	}
	return false
}

// NewForMachine evaluates the machine again, for the device the install was made for, and lists the features that fit now and did not at the install (the
// verdicts the record kept) and are not installed. A record with no verdicts lists nothing: there is nothing to compare with, and every feature the person
// chose not to install would otherwise be offered again. The verdicts are the ones of the plan (VerdictsFor, with the catalog): a model whose RAM is only advised is
// a "tight" here as in the plan, not a "no".
func NewForMachine(rec Record, table capability.Table, m machine.Machine, catalog []Model) []NewFeature {
	if len(rec.Verdicts) == 0 {
		return nil
	}
	device := rec.Device
	if device == "" {
		device = "auto"
	}
	gpu, err := capability.Resolve(m, device)
	if err != nil {
		return nil // the card of the install is not there any more: the verdicts cannot be compared
	}
	installed := map[string]bool{}
	for _, it := range rec.Items {
		for _, f := range it.Features {
			installed[f] = true
		}
	}
	var out []NewFeature
	for _, v := range VerdictsFor(table, m, capability.Choice{GPU: gpu, Prefer: rec.Backend}, catalog) {
		was, known := rec.Verdicts[v.ID]
		if !known || installed[v.ID] || fitsNow(was) || !fitsNow(v.Verdict) {
			continue
		}
		out = append(out, NewFeature{ID: v.ID, Area: v.Area, Title: v.Title, Was: was, Now: v.Verdict, Reason: v.Reason})
	}
	return out
}

// markInstalledAndNew marks, in the features of a plan made for a folder that has an install, the ones the install has and the ones that are new for the machine.
func markInstalledAndNew(p *Plan, rec Record, fresh []NewFeature) {
	installed := map[string]bool{}
	for _, it := range rec.Items {
		for _, f := range it.Features {
			installed[f] = true
		}
	}
	isNew := map[string]bool{}
	for _, f := range fresh {
		isNew[f.ID] = true
	}
	for i := range p.Features {
		p.Features[i].Installed = installed[p.Features[i].ID]
		p.Features[i].New = isNew[p.Features[i].ID]
	}
}
