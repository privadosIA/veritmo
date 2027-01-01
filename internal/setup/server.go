package setup

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"veritmo/internal/launcher"

	"veritmo/internal/benchmark"
	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/platform/machine"
)

//go:embed web
var webFS embed.FS

// Deps are what the setup server reads and does; every one can be replaced in a test.
type Deps struct {
	// HasDashboard says the release this program belongs to carries a dashboard (web/dashboard-full next to it): the page offers Server only unticked when it
	// does and ticked, with the reason, when it does not.
	HasDashboard bool
	// AddDashboard makes a server-only install a full one (see setup.AddDashboard). Nil: the page cannot do it.
	AddDashboard func(dir string) error
	// ResultsFolder and ModelsFolder are where the server keeps the results and the models when they are not inside the install ("" when they are).
	ResultsFolder, ModelsFolder string
	// FoundBudget is how long the list of the models that were already in the folder of models may take (3 s when zero).
	FoundBudget time.Duration
	Detect      func(ctx context.Context) machine.Machine
	FreeDisk    func(path string) (free, total uint64, err error)
	Table       capability.Table
	Catalog     []Model
	// Manifest gives the manifest to install from, a label that says where it came from and an error when there is none (no components release
	// is recorded yet): the page then shows the machine and the plan, and cannot install.
	Manifest    func(ctx context.Context) (components.Manifest, string, error)
	DockerFound func(ctx context.Context) bool
	// ComponentsDir is the folder of the release archive that carries its programs (empty when it does not): what is in it is marked as coming with it.
	ComponentsDir string
	// Tools looks for what building needs (CheckTools when nil); a test gives its own.
	Tools func(system, backend string) []Tool
	Run   func(ctx context.Context, p Plan, o Options) error
	// Finish brings the install up: native writes the start script and starts the server; Docker writes .env and starts the stack. It returns
	// the address of the dashboard.
	Finish func(ctx context.Context, p Plan) (url string, err error)
	// Open brings up the server of an install that is already there (the management screen's Open Veritmo): it starts it if it is not running and gives
	// the address of the dashboard. Nil: the page cannot start it, only open one that runs.
	Open func(ctx context.Context, dir string) (url string, err error)
	// Launcher leaves the icon that opens Veritmo (an app, a shortcut, a .desktop) for the install in dir and says what it made and what it could not.
	// Nil: no icon is made.
	Launcher func(dir string) launcher.Result
	// Volumes lists the disks the person can install on; nil reads the real machine. Browse shows the dialog of the system to pick a folder and returns it
	// ("" when cancelled); nil: this setup cannot, and the page does not offer it.
	Volumes func() []Volume
	Browse  func(ctx context.Context, start string) (string, error)
	// DefaultDir is the install folder the page starts with; Lang is the language the page starts in ("es", "en" or "": the browser's).
	DefaultDir string
	Lang       string
	// Options for the downloads (the tests point NuGetBase at their own server).
	RunOptions Options
	// HandOff is what removes the install of the server that serves this page (`veritmo serve`): it starts the helper that waits for the server to stop, removes
	// and answers on the server's address with the result (UninstallJob), and schedules the stop of the server after the answer is out. It returns the file the
	// helper leaves its result in. Nil: that removal is refused here and made from the dashboard or the terminal.
	HandOff func(job UninstallJob) (resultFile string, err error)
	// ForApp says the setup runs inside the desktop app (`veritmo setup --for-app`): it never starts a server of its own, and the app, which owns the child
	// processes, is told with events instead (OnEvent). "Open Veritmo" says the install is ready ("installed", with the folder) and the page then closes; Exit and
	// cancel say "exit". Icons are not made either: Launcher is nil.
	ForApp  bool
	OnEvent func(event map[string]any)
	// Bench gives the environment of the optional benchmark for an install folder (the program to run and how to measure it); nil: this setup does not
	// offer it.
	Bench func(dir string) benchmark.Env
}

// Server is the local page of the setup and its API (add-setup-wizard D1): loopback only, behind a random token.
type Server struct {
	d     Deps
	token string
	addr  string
	mux   *http.ServeMux

	bench benchState

	// embedded says this page is mounted inside `veritmo serve` (see Embedded): it is served by the server of the install it manages.
	embedded bool

	browsing sync.Mutex // one dialog to pick a folder at a time

	// the machine as it was read a moment ago: one click of the page asks for the plan, the plan reads the machine, and so does the check of the device
	detMu sync.Mutex
	detAt time.Time
	det   machine.Machine

	mu       sync.Mutex
	job      jobState
	cancel   context.CancelFunc
	closed   chan struct{}
	closeOne sync.Once
	base     string        // http://127.0.0.1:<port> once it listens
	release  func()        // takes away the note of the install that runs (active.go)
	evented  sync.Once     // the app is told how the setup ended once: installed, or exit
	jobEnd   chan struct{} // closed when the job that runs (or the last one) has really stopped

	// the page says it is open with a heartbeat: with none for beatTimeout and no install or test running, the setup ends by itself (spec setup-lifecycle)
	beatMu      sync.Mutex
	lastBeat    time.Time
	beatSeen    bool
	beatTimeout time.Duration
	beatFirst   time.Duration // the grace before the page has said anything: the person may take a while to open the address
	beatTick    time.Duration
}

type jobState struct {
	Started time.Time // when the install started: the speed is not believed in its first seconds
	Rate    float64   // the speed of the downloads now, bytes per second, from the last measure
	State   string    // "" (idle), running, done, failed, cancelled (the person stopped it: what was finished stays)
	Err     string
	Order   []string
	Events  map[string]Progress
	URL     string
	Plan    *Plan
	// Problems are the programs of the install that are on the disk and do not start (see CheckPrograms): the run is done, but it does not say it is ready.
	Problems []StartProblem
	Before   map[string]bool // the items the record of the folder held when this run started: what is not in it was added by this run
}

// New makes the server. Listen starts it.
func New(d Deps) (*Server, error) {
	if d.Detect == nil || d.FreeDisk == nil || d.Manifest == nil || d.Run == nil || d.Finish == nil {
		return nil, errors.New("setup: incomplete dependencies")
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	s := &Server{d: d, token: hex.EncodeToString(b), mux: http.NewServeMux(), closed: make(chan struct{}),
		beatTimeout: HeartbeatTimeout, beatFirst: HeartbeatFirst, beatTick: time.Second}
	s.routes()
	return s, nil
}

// HeartbeatTimeout is how long the page can be silent before `veritmo setup` ends by itself (no install running); HeartbeatFirst is the grace before the
// page has said anything at all (the address may have been opened by hand, on another machine, through a tunnel).
const (
	HeartbeatTimeout = 60 * time.Second
	HeartbeatFirst   = 5 * time.Minute
)

// Token is the secret of the URL the page is opened with.
func (s *Server) Token() string { return s.token }

// Done is closed when the person closes the setup from the page.
func (s *Server) Done() <-chan struct{} { return s.closed }

// Listen opens the loopback port (0: a free one) and returns the URL to open, with the token.
func (s *Server) Listen(port int) (url string, serve func() error, shutdown func(context.Context) error, err error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return "", nil, nil, err
	}
	s.addr = ln.Addr().String()
	s.base = "http://" + s.addr
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return "http://" + s.addr + "/?t=" + s.token, func() error {
		s.beat() // the clock of the heartbeat starts when the page can be reached
		go s.watchHeartbeat()
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}, srv.Shutdown, nil
}

// Handler is the whole site: the page, its files and /setup/api/.
func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.guard) }

// Embedded is the page and its API to be mounted inside another server at /setup/ (`veritmo serve`: spec headless-install, the setup page from the server).
// It carries no guard of its own: no token, no cookie, no Host or Origin check. Whoever mounts it puts the access rules of its own server in front of /setup/api/
// (the page itself is files that hold nothing of the person's). The page asks for its files with relative addresses, so it works here and at the root of
// `veritmo setup` alike.
func (s *Server) Embedded() http.Handler {
	s.embedded = true
	sub, _ := fs.Sub(webFS, "web")
	static := http.StripPrefix("/setup", http.FileServerFS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		switch {
		case strings.HasPrefix(r.URL.Path, "/setup/api/"):
			s.mux.ServeHTTP(w, r)
		case r.URL.Path == "/setup":
			target := "/setup/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
		default:
			static.ServeHTTP(w, r)
		}
	})
}

const cookieName = "veritmo_setup"

// guard refuses what is not the local user who started the setup: a request whose Host is not the loopback address (DNS rebinding), a
// cross-site one (Origin) or one without the token. The token comes in the URL the first time (and sets a cookie for the page's own requests)
// or in the X-Setup-Token header.
func (s *Server) guard(w http.ResponseWriter, r *http.Request) {
	if s.addr != "" && r.Host != s.addr {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	ok := false
	if t := r.URL.Query().Get("t"); t != "" && constEq(t, s.token) {
		ok = true
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	} else if c, err := r.Cookie(cookieName); err == nil && constEq(c.Value, s.token) {
		ok = true
	} else if constEq(r.Header.Get("X-Setup-Token"), s.token) {
		ok = true
	}
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
	s.mux.ServeHTTP(w, r)
}

func constEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func (s *Server) routes() {
	sub, _ := fs.Sub(webFS, "web")
	s.mux.Handle("/", http.FileServerFS(sub))
	s.mux.HandleFunc("GET /setup/api/machine", s.handleMachine)
	s.mux.HandleFunc("GET /setup/api/tools", s.handleTools)
	s.mux.HandleFunc("POST /setup/api/plan", s.handlePlan)
	s.mux.HandleFunc("POST /setup/api/folders/check", s.handleFoldersCheck)
	s.mux.HandleFunc("POST /setup/api/install", s.handleInstall)
	s.mux.HandleFunc("GET /setup/api/progress", s.handleProgress)
	s.mux.HandleFunc("POST /setup/api/cancel", s.handleCancel)
	s.mux.HandleFunc("POST /setup/api/finish", s.handleFinish)
	s.mux.HandleFunc("POST /setup/api/close", s.handleClose)
	s.mux.HandleFunc("POST /setup/api/exit", s.handleExit)
	s.mux.HandleFunc("POST /setup/api/heartbeat", s.handleHeartbeat)
	s.mux.HandleFunc("GET /setup/api/manage", s.handleManage)
	s.mux.HandleFunc("GET /setup/api/installs", s.handleInstalls)
	s.mux.HandleFunc("GET /setup/api/manage/found", s.handleManageFound)
	s.mux.HandleFunc("POST /setup/api/manage/open", s.handleManageOpen)
	s.mux.HandleFunc("POST /setup/api/manage/launcher", s.handleManageLauncher)
	s.mux.HandleFunc("POST /setup/api/manage/dashboard", s.handleManageDashboard)
	s.mux.HandleFunc("GET /setup/api/volumes", s.handleVolumes)
	s.mux.HandleFunc("GET /setup/api/location", s.handleLocation)
	s.mux.HandleFunc("POST /setup/api/browse", s.handleBrowse)
	s.mux.HandleFunc("POST /setup/api/remove", s.handleRemove)
	s.mux.HandleFunc("GET /setup/api/benchmark", s.handleBenchmark)
	s.mux.HandleFunc("POST /setup/api/benchmark/start", s.handleBenchmarkStart)
	s.mux.HandleFunc("POST /setup/api/benchmark/cancel", s.handleBenchmarkCancel)
	s.mux.HandleFunc("GET /setup/api/benchmark/file", s.handleBenchmarkFile)
	s.mux.HandleFunc("POST /setup/api/benchmark/delete", s.handleBenchmarkDelete)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func apiError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

// MachineAnswer is what the first screen shows.
type MachineAnswer struct {
	Report    capability.Report `json:"report"`
	Dir       string            `json:"dir"`
	FreeBytes uint64            `json:"free_bytes"`
	TotalDisk uint64            `json:"total_bytes"`
	Docker    bool              `json:"docker"`
	// Dashboard says the release carries a dashboard (see Deps.HasDashboard).
	Dashboard bool   `json:"dashboard"`
	Lang      string `json:"lang,omitempty"`
	Manifest  struct {
		Release string `json:"release,omitempty"`
		Source  string `json:"source,omitempty"`
		Error   string `json:"error,omitempty"`
	} `json:"manifest"`
	Installed bool `json:"installed"`
	// Devices is what the person can choose to run the engines on; Recorded is the device of the install in Dir, when it has one.
	Devices []DeviceOption `json:"devices"`
	// Container is the kind of container the server runs in ("" outside one); NoCard why no graphics card reached it; Folders where the models and
	// the results go when not inside the install.
	Container string `json:"container,omitempty"`
	// Desktop says there is a desktop to leave the icon on (a Mac or a Windows always; Linux when it has a display): a server with no screen leaves no icon.
	Desktop bool `json:"desktop"`
	// Embedded says the page is served by the server of the install (`veritmo serve`): the address of the product is then the one the page was opened with.
	Embedded bool             `json:"embedded"`
	NoCard   *capability.Text `json:"no_card,omitempty"`
	Folders  []FolderStatus   `json:"folders,omitempty"`
	Recorded *RecordedDevice  `json:"recorded_device,omitempty"`
}

// handleTools answers the checklist of what building the programs yourself needs on this machine, each one looked for now: the page asks again
// when the person says they installed something.
func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	m := s.detect(r.Context())
	sys, _ := SystemArch(m)
	backend := capability.CPU
	if gpu, _ := capability.Resolve(m, "auto"); gpu != nil && gpu.Backend != "" {
		backend = gpu.Backend
	}
	tools := CheckTools
	if s.d.Tools != nil {
		tools = s.d.Tools
	}
	writeJSON(w, http.StatusOK, map[string]any{"system": sys, "backend": backend, "tools": tools(sys, backend)})
}

// detectTTL is how long a reading of the machine is reused. A person who installs a driver and asks to look again gets a new one (handleMachine, the install).
const detectTTL = 4 * time.Second

// detect reads the machine unless it was read a few seconds ago; calls that arrive together wait for the same reading.
func (s *Server) detect(ctx context.Context) machine.Machine {
	s.detMu.Lock()
	defer s.detMu.Unlock()
	if !s.detAt.IsZero() && time.Since(s.detAt) < detectTTL {
		return s.det
	}
	return s.readMachine(ctx)
}

// detectFresh always reads it, and keeps the reading for the calls that follow.
func (s *Server) detectFresh(ctx context.Context) machine.Machine {
	s.detMu.Lock()
	defer s.detMu.Unlock()
	return s.readMachine(ctx)
}

func (s *Server) readMachine(ctx context.Context) machine.Machine {
	s.det = s.d.Detect(ctx)
	s.detAt = time.Now()
	return s.det
}

func (s *Server) handleMachine(w http.ResponseWriter, r *http.Request) {
	t0 := time.Now()
	m := s.detectFresh(r.Context())
	w.Header().Add("Server-Timing", fmt.Sprintf("detect;dur=%d", time.Since(t0).Milliseconds()))
	rep, err := capability.BuildReport(s.d.Table, m, "auto")
	if err != nil {
		apiError(w, http.StatusInternalServerError, err.Error())
		return
	}
	a := MachineAnswer{Report: rep, Dir: s.d.DefaultDir, Lang: s.d.Lang, Devices: DeviceOptions(m), Dashboard: s.d.HasDashboard}
	if dir := r.URL.Query().Get("dir"); dir != "" {
		a.Dir = dir
	}
	a.FreeBytes, a.TotalDisk, _ = s.d.FreeDisk(a.Dir)
	a.Recorded = RecordedDeviceOf(a.Dir)
	a.Container = containerKind()
	a.Desktop = hasDesktop(m.OS)
	a.Embedded = s.embedded
	if why := noCardReason(a.Container, pathExists); len(m.GPUs) == 0 && why.EN != "" {
		a.NoCard = &why
	}
	a.Folders = s.folders(a.Dir)
	if s.d.DockerFound != nil {
		a.Docker = s.d.DockerFound(r.Context())
	}
	if man, src, err := s.d.Manifest(r.Context()); err != nil {
		a.Manifest.Error = err.Error()
	} else {
		a.Manifest.Release, a.Manifest.Source = man.Release, src
	}
	s.mu.Lock()
	a.Installed = s.job.State == "done"
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, a)
}

// plan reads the choices of a request and makes the plan, adding what only the server knows: that there is no manifest to install from.
func (s *Server) plan(ctx context.Context, c Choices) Plan {
	m := s.detect(ctx)
	// engines already installed are the variants of their device: the device of that folder is the one it was made for, whatever the page asks
	locked := false
	if rd := RecordedDeviceOf(c.Dir); c.Dir != "" && rd != nil && rd.Locked {
		c.Device, c.Backend, locked = rd.Device, rd.Backend, true
	}
	if rec, ok := LoadRecord(c.Dir); ok && c.Dir != "" && rec.ServerOnly {
		c.ServerOnly = true // an install made as the server only stays so: only adding the dashboard clears it
	}
	normalizeFolders(&c)
	if c.SharedModels == "" {
		c.SharedModels = LinkedModels(c.Dir)
	}
	man, _, merr := s.d.Manifest(ctx)
	free, _, _ := s.d.FreeDisk(c.Dir)
	in := Inputs{Machine: m, Table: s.d.Table, Manifest: man, Catalog: s.d.Catalog, FreeBytes: free, ComponentsDir: s.d.ComponentsDir}
	if c.SharedModels != "" {
		in.ModelsFreeBytes, _, _ = s.d.FreeDisk(c.SharedModels)
	}
	if s.d.DockerFound != nil {
		in.DockerFound = s.d.DockerFound(ctx)
	}
	p := NewPlan(in, c)
	p.DeviceLocked = locked
	s.foldersPlan(&p, c, c.FoldersAccept)
	s.modelsSummaryPlan(&p, c, m)
	// a folder that cannot be written is said before anything is downloaded
	for _, f := range s.folders(c.Dir) {
		if f.Problem != "" {
			p.Blockers = append(p.Blockers, Problem{Code: "folder", Text: capability.Text{
				ES: "No se puede usar la carpeta " + f.Dir + ": " + f.Problem + ". Arréglalo (que esté montada y que el usuario de Veritmo pueda escribir en ella) y recarga.",
				EN: "The folder " + f.Dir + " cannot be used: " + f.Problem + ". Fix it (mounted, and writable by the user of Veritmo) and reload."}})
		}
	}
	if rec, ok := LoadRecord(c.Dir); ok && c.Dir != "" {
		markInstalledAndNew(&p, rec, NewForMachine(rec, s.d.Table, m))
	}
	if p.Mode == ModeNative && merr == nil {
		p.DeviceWeights = DeviceWeights(in, c)
	}
	if merr != nil && !c.Build && p.Mode == ModeNative {
		p.Blockers = append(p.Blockers, Problem{Code: "no-release", Text: capability.Text{
			ES: "Esta versión no tiene una release de componentes registrada: aún no hay nada que descargar.",
			EN: "This version has no components release recorded: there is nothing to download yet."}})
	}
	for i := range p.Items {
		t := ItemTitle(p.Items[i], s.d.Catalog)
		p.Items[i].Title = &t
	}
	return p
}

func decodeChoices(r *http.Request) (Choices, error) {
	var c Choices
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("the choices are not valid JSON: %w", err)
	}
	if c.Mode != "" && c.Mode != ModeNative && c.Mode != ModeDocker {
		return c, fmt.Errorf("mode %q is not native or docker", c.Mode)
	}
	c.SharedModels = "" // only the command line or the "home" use of the folder of models set it (it is `json:"-"`)
	return c, nil
}

func (s *Server) handlePlan(w http.ResponseWriter, r *http.Request) {
	t0 := time.Now()
	c, err := decodeChoices(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := ValidateChoice(s.detect(r.Context()), c.Device, c.Backend); err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	tDetect := time.Since(t0)
	p := s.plan(r.Context(), c)
	if c.Seed {
		// the first time the page asks, what fits of the essential package is chosen here, so that one answer is enough (the page used to ask three times in a row)
		c.Features = SeedFeatures(p)
		p = s.plan(r.Context(), c)
		p.Seeded = c.Features
	}
	w.Header().Add("Server-Timing", fmt.Sprintf("detect;dur=%d, plan;dur=%d", tDetect.Milliseconds(), (time.Since(t0)-tDetect).Milliseconds()))
	writeJSON(w, http.StatusOK, p)
}

// SeedFeatures are the ids chosen at first: the essential features that fit and need no licence accepted.
func SeedFeatures(p Plan) []string {
	ids := []string{}
	for _, f := range p.Features {
		if f.Essential && f.Preselected && !f.NeedsAcceptance {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

func (s *Server) handleInstall(w http.ResponseWriter, r *http.Request) {
	c, err := decodeChoices(r)
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(c.Dir) == "" {
		apiError(w, http.StatusBadRequest, "choose the install folder")
		return
	}
	if err := ValidateChoice(s.detectFresh(r.Context()), c.Device, c.Backend); err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	p := s.plan(r.Context(), c)
	if !p.Confirmable() {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "the install does not fit or is not allowed: see blockers", "plan": p})
		return
	}
	s.mu.Lock()
	if s.job.State == "running" {
		s.mu.Unlock()
		apiError(w, http.StatusConflict, "an install is already running")
		return
	}
	release, err := claimActive(p.Dir, s.base, s.token)
	var other ErrActive
	if errors.As(err, &other) { // another veritmo setup is installing in this folder: say where, so the person can see it or stop it
		s.mu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"error": other.Error(), "code": "install-elsewhere", "url": other.Active.URL, "pid": other.Active.PID, "dir": other.Active.Dir})
		return
	}
	s.release = release
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	before := map[string]bool{}
	if rec, ok := LoadRecord(p.Dir); ok {
		for k := range rec.Items {
			before[k] = true
		}
	}
	end := make(chan struct{})
	s.jobEnd = end
	s.job = jobState{State: "running", Started: time.Now(), Events: map[string]Progress{}, Plan: &p, Before: before}
	s.mu.Unlock()
	go func() {
		defer close(end)
		s.runJob(ctx, p)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"state": "running", "items": len(p.Items)})
}

func (s *Server) runJob(ctx context.Context, p Plan) {
	opts := s.d.RunOptions
	if p.LocalModels != nil && p.LocalModels.Error == "" && p.LocalModels.Dir != "" { // the folder of models the person chose on the page
		opts.ModelsDir, opts.ModelsDirUse = p.LocalModels.Dir, ModelsDirRead
		if p.LocalModels.Keep {
			opts.ModelsDirUse = ModelsDirKeep
		}
	}
	opts.Progress = func(pr Progress) {
		s.mu.Lock()
		if _, seen := s.job.Events[pr.Item]; !seen {
			s.job.Order = append(s.job.Order, pr.Item)
		}
		// a step that has no figures of its own (a retry after a cut, the check, the unpacking) keeps the size of the file it comes from, so that what was
		// downloaded of it does not go back to nothing in the totals
		if prev, had := s.job.Events[pr.Item]; had && pr.Total == 0 && prev.Total > 0 && (pr.Phase == PhaseDownload || pr.Phase == PhaseVerify || pr.Phase == PhaseUnpack) {
			pr.Total = prev.Total
			if pr.Phase != PhaseDownload && pr.Done == 0 {
				pr.Done = prev.Total
			}
		}
		pr.Files = foldFiles(s.job.Events[pr.Item].Files, pr)
		s.job.Events[pr.Item] = pr
		if pr.Rate > 0 {
			s.job.Rate = float64(pr.Rate)
		}
		s.mu.Unlock()
	}
	// the items that will be done, in order, so the page lists them before they start
	s.mu.Lock()
	for _, it := range p.Items {
		k := itemKey(it)
		s.job.Order = append(s.job.Order, k)
		s.job.Events[k] = Progress{Item: k, Phase: "waiting", Files: filesOf(it)}
	}
	s.mu.Unlock()
	err := prepareFolders(p)
	if err == nil {
		err = s.d.Run(ctx, p, opts)
	}
	if err == nil {
		err = recordSharedModels(p)
	}
	if err == nil {
		err = recordFolderChoice(p)
	}
	var problems []StartProblem
	if err == nil { // every program of the install is run once: unpacked is not the same as working
		problems = CheckPrograms(ctx, p)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.job.Problems = problems
	if s.release != nil {
		s.release()
		s.release = nil
	}
	if ctx.Err() != nil && err != nil { // stopped by the person (cancel or close), not a failure: what was finished stays and a new run resumes
		s.job.State, s.job.Err = "cancelled", ""
		return
	}
	if err != nil {
		s.job.State, s.job.Err = "failed", err.Error()
		return
	}
	s.job.State = "done"
}

func (s *Server) handleProgress(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]Progress, 0, len(s.job.Order))
	titles := map[string]capability.Text{}
	if s.job.Plan != nil {
		for _, it := range s.job.Plan.Items {
			titles[itemKey(it)] = ItemTitle(it, s.d.Catalog)
		}
	}
	for _, k := range s.job.Order {
		ev := s.job.Events[k]
		if t, ok := titles[k]; ok {
			ev.Title = &t
		}
		items = append(items, ev)
	}
	out := map[string]any{"state": orIdle(s.job.State), "error": s.job.Err, "items": items, "url": s.job.URL}
	if len(s.job.Problems) > 0 {
		out["problems"] = s.job.Problems
	}
	if s.job.Plan != nil {
		out["dir"] = s.job.Plan.Dir
		out["server_only"] = s.job.Plan.ServerOnly
	}
	if s.job.State == "running" {
		out["estimate"] = estimate(s.job.Plan, s.job.Events, s.job.Rate, time.Since(s.job.Started))
	}
	writeJSON(w, http.StatusOK, out)
}

func orIdle(s string) string {
	if s == "" {
		return "idle"
	}
	return s
}

func (s *Server) handleFinish(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if s.job.State != "done" || s.job.Plan == nil {
		s.mu.Unlock()
		apiError(w, http.StatusConflict, "the install has not finished")
		return
	}
	p := *s.job.Plan
	s.mu.Unlock()
	if s.d.ForApp { // the app starts the server itself: this only says the install is ready
		s.tell(map[string]any{"event": "installed", "dir": p.Dir})
		writeJSON(w, http.StatusOK, map[string]any{"url": "", "for_app": true, "dir": p.Dir})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	url, err := s.d.Finish(ctx, p)
	if err != nil {
		apiError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.mu.Lock()
	s.job.URL = url
	s.mu.Unlock()
	out := map[string]any{"url": url}
	if p.Mode != ModeDocker { // a Docker install is for people who know where their server is
		out["launcher"] = s.ensureLauncher(p.Dir, false)
		out["where"] = whereIs(p.Dir)
	}
	writeJSON(w, http.StatusOK, out)
}

// cancelRequest is what POST /setup/api/cancel may carry: Remove takes away what this run added, Exit ends the setup afterwards (the page's dialog sends both
// choices with Exit; `veritmo setup --cancel` sends nothing and leaves the setup open).
type cancelRequest struct {
	Remove bool `json:"remove"`
	Exit   bool `json:"exit"`
}

// POST /setup/api/cancel stops the install that is running: what was finished stays and a new install resumes from there. Without a body it answers at once and
// leaves the setup open; the progress says "cancelled" when the install has really stopped. With remove and/or exit it waits for the install to stop, takes
// away what this run added (only this run: not what an earlier install put there, nor the person's data) and ends the setup.
func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	var req cancelRequest
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	_ = json.NewDecoder(r.Body).Decode(&req)
	s.mu.Lock()
	running := s.cancel != nil && s.job.State == "running"
	end := s.jobEnd
	if running {
		s.cancel()
	}
	s.mu.Unlock()
	out := map[string]any{"cancelled": running}
	if !req.Remove && !req.Exit {
		writeJSON(w, http.StatusOK, out)
		return
	}
	if running {
		select {
		case <-end:
		case <-time.After(2 * time.Minute):
			apiError(w, http.StatusGatewayTimeout, "the install did not stop in time")
			return
		}
	}
	if req.Remove {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		items, err := s.removeThisRun(ctx)
		if err != nil {
			apiError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out["removed"] = items
	}
	out["exit"] = req.Exit
	writeJSON(w, http.StatusOK, out)
	if req.Exit {
		s.tell(map[string]any{"event": "exit"})
		s.end()
	}
}

// removeThisRun takes out the items the last install added to its folder: the ones its record holds now and did not when the run started. An item that was
// there before stays, whatever the run did to it, and so does everything the person has in the folder. It returns the items it removed.
func (s *Server) removeThisRun(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	state, plan, before := s.job.State, s.job.Plan, s.job.Before
	s.mu.Unlock()
	if plan == nil || before == nil || state == "running" || state == "done" {
		return []string{}, nil // nothing of this run to take away (a finished install is removed from the manage screen, with its own warnings)
	}
	rec, _ := LoadRecord(plan.Dir)
	var keys []string
	for k := range rec.Items {
		if !before[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(before) == 0 {
		_ = os.RemoveAll(filepath.Join(plan.Dir, ".partial")) // what the run downloaded and did not finish: nobody else's
	}
	if len(keys) == 0 { // PlanRemoval takes no keys for all of them: nothing added is nothing to remove
		return []string{}, nil
	}
	rp, err := PlanRemoval(plan.Dir, keys)
	if err != nil {
		return nil, err
	}
	if err := Remove(ctx, plan.Dir, rp, false); err != nil {
		return nil, err
	}
	return rp.Items, nil
}

// tell gives the app (when the setup runs inside it) the one event that says how the setup ended; the others are dropped.
func (s *Server) tell(event map[string]any) {
	if !s.d.ForApp || s.d.OnEvent == nil {
		return
	}
	s.evented.Do(func() { s.d.OnEvent(event) })
}

// end signals that the setup is over: `veritmo setup` shuts the page down and returns. Embedded in `veritmo serve` there is nobody waiting: the server goes on.
func (s *Server) end() { s.closeOne.Do(func() { close(s.closed) }) }

// POST /setup/api/exit: the Exit button. It ends the setup unless an install is running (the page asks first what to do with it: see cancel). The tests of the
// benchmark are stopped with it.
func (s *Server) handleExit(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	running := s.job.State == "running"
	installed := s.job.State == "done"
	s.mu.Unlock()
	if running {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "an install is running: cancel it first", "code": "install-running"})
		return
	}
	s.bench.mu.Lock()
	cancel := s.bench.cancel
	s.bench.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]any{"exit": true, "installed": installed, "embedded": s.embedded})
	s.tell(map[string]any{"event": "exit"})
	s.end()
}

// POST /setup/api/heartbeat: the page says it is open.
func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	s.beatMu.Lock()
	s.lastBeat, s.beatSeen = time.Now(), true
	s.beatMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// beat starts the clock of the heartbeat.
func (s *Server) beat() {
	s.beatMu.Lock()
	s.lastBeat = time.Now()
	s.beatMu.Unlock()
}

// busy says whether something is running that closing the page must not cut: an install or the tests of the benchmark.
func (s *Server) busy() bool {
	s.mu.Lock()
	running := s.job.State == "running"
	s.mu.Unlock()
	s.bench.mu.Lock()
	defer s.bench.mu.Unlock()
	return running || s.bench.running
}

// watchHeartbeat ends the setup when the page has been silent for beatTimeout (beatFirst until it has said anything) and nothing runs. While something
// runs the clock does not count: the page gets its time after it ends.
func (s *Server) watchHeartbeat() {
	t := time.NewTicker(s.beatTick)
	defer t.Stop()
	for {
		select {
		case <-s.closed:
			return
		case <-t.C:
		}
		if s.busy() {
			s.beat()
			continue
		}
		s.beatMu.Lock()
		limit := s.beatTimeout
		if !s.beatSeen {
			limit = s.beatFirst
		}
		silent := time.Since(s.lastBeat)
		s.beatMu.Unlock()
		if silent > limit {
			s.end()
			return
		}
	}
}

func (s *Server) handleClose(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	installed := s.job.State == "done"
	if s.cancel != nil && s.job.State == "running" {
		s.cancel() // closing in the middle of an install stops it; what was finished stays, and a later run resumes
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"installed": installed})
	s.end()
}

// DetectDocker says whether Docker answers (and, when asked for, whether the NVIDIA runtime the GPU stack needs on Linux is set up). The runtime is looked for
// in more than one place because it is set up in more than one way: listed by `docker info` (nvidia-ctk runtime configure), through CDI (it shows as "cdi"),
// or only as a program on the PATH (nvidia-container-runtime); asking for the word "nvidia" in `docker info` alone told a machine that has it that it had not.
func DetectDocker(ctx context.Context, needNVIDIA bool) bool {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "docker", "compose", "version").Run(); err != nil {
		if exec.CommandContext(ctx, "docker-compose", "version").Run() != nil {
			return false
		}
	}
	out, err := exec.CommandContext(ctx, "docker", "info").Output()
	if err != nil {
		return false
	}
	if !needNVIDIA {
		return true
	}
	info := strings.ToLower(string(out))
	if strings.Contains(info, "nvidia") || strings.Contains(info, "cdi") {
		return true
	}
	for _, bin := range []string{"nvidia-container-runtime", "nvidia-ctk"} {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	return false
}

// DefaultInstallDir is where the install goes when the person does not choose: Veritmo in the home folder.
func DefaultInstallDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h + string(os.PathSeparator) + "Veritmo"
	}
	return "Veritmo"
}

// GET /setup/api/manage?dir=: what is installed in the folder, how much it takes, the person's own data in it and whether a server runs there.
func (s *Server) handleManage(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		dir = s.d.DefaultDir
	}
	writeJSON(w, http.StatusOK, s.manageOf(r.Context(), dir))
}

// GET /setup/api/manage/found?dir=: the models the folder of models in use has that this install did not put there (listed apart, never deleted by an uninstall).
// It is asked for after the screen is drawn: a network folder that does not answer must not hold the page back, and gives up after a few seconds.
func (s *Server) handleManageFound(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		dir = s.d.DefaultDir
	}
	models := ModelsFolderOf(dir)
	if s.d.ModelsFolder != "" && LinkedModels(dir) == "" && filepath.Clean(dir) == filepath.Clean(s.d.DefaultDir) {
		models = s.d.ModelsFolder // the server of this install keeps its models outside of it
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": InspectFound(models, s.d.Catalog, OwnedModels(dir), s.foundBudget())})
}

func (s *Server) foundBudget() time.Duration {
	if s.d.FoundBudget > 0 {
		return s.d.FoundBudget
	}
	return 3 * time.Second
}

// manageOf is what the management screen shows of the install in dir.
func (s *Server) manageOf(ctx context.Context, dir string) ManageState {
	m := ReadManage(ctx, dir)
	if rec, ok := LoadRecord(dir); ok {
		registerInstall(dir)
		m.New = NewForMachine(rec, s.d.Table, s.detect(ctx))
	}
	m.CanAddDashboard = m.ServerOnly && s.d.HasDashboard && s.d.AddDashboard != nil
	m.Embedded = s.embedded
	m.Desktop = hasDesktop(s.detect(ctx).OS)
	if s.embedded && cleanDir(dir) == cleanDir(s.d.DefaultDir) {
		// the server that answers this request is the one of this install: there is nothing to guess about it
		m.Server = ServerState{Running: true, Here: true, Serving: true, PID: os.Getpid(), URL: m.Server.URL}
		if m.Server.URL == "" {
			m.Server.URL = m.Where.URL
		}
	}
	for i := range m.Items {
		m.Items[i].Title = ItemTitleOfKey(m.Items[i].Key, s.d.Catalog)
	}
	return m
}

// POST /setup/api/manage/dashboard {dir}: makes a server-only install a full one, which serves the dashboard of the release the next time the server starts.
func (s *Server) handleManageDashboard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Dir == "" {
		req.Dir = s.d.DefaultDir
	}
	rec, ok := LoadRecord(req.Dir)
	switch {
	case !ok:
		apiError(w, http.StatusConflict, "this folder has no install of Veritmo")
		return
	case !rec.ServerOnly:
		apiError(w, http.StatusConflict, "this install is not server only: there is nothing to add")
		return
	case !s.d.HasDashboard || s.d.AddDashboard == nil:
		apiError(w, http.StatusConflict, "the release in use carries no dashboard to add")
		return
	}
	if err := s.d.AddDashboard(req.Dir); err != nil {
		apiError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.manageOf(r.Context(), req.Dir))
}

// GET /setup/api/installs: every install of this machine that is known (folder, what it takes, how many items), the ones in other folders included.
func (s *Server) handleInstalls(w http.ResponseWriter, r *http.Request) {
	type entry struct {
		Dir        string `json:"dir"`
		TotalBytes int64  `json:"total_bytes"`
		Items      int    `json:"items"`
	}
	out := []entry{}
	for _, d := range KnownInstalls() {
		m := ReadManage(r.Context(), d)
		out = append(out, entry{Dir: d, TotalBytes: m.TotalBytes, Items: len(m.Items)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"installs": out})
}

type removeRequest struct {
	Dir          string   `json:"dir"`
	Keys         []string `json:"keys"`          // the items to remove; none means all
	WithData     bool     `json:"with_data"`     // also the person's own data, only when everything goes
	DryRun       bool     `json:"dry_run"`       // say what would go, touch nothing
	IgnoreServer bool     `json:"ignore_server"` // a server answers that this folder cannot vouch for, and the person says it is not in the way
}

// POST /setup/api/remove: the plan of a removal (dry_run) or the removal itself, which first stops the server of the install.
func (s *Server) handleRemove(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req removeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, http.StatusBadRequest, "the request is not valid JSON: "+err.Error())
		return
	}
	if req.Dir == "" {
		req.Dir = s.d.DefaultDir
	}
	if a, ok := ActiveIn(req.Dir); ok && a.PID != os.Getpid() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "an install is running in this folder: cancel it first", "code": "install-elsewhere", "url": a.URL, "pid": a.PID, "dir": a.Dir})
		return
	}
	plan, err := PlanRemoval(req.Dir, req.Keys)
	if errors.Is(err, ErrNoRecord) {
		apiError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		apiError(w, http.StatusBadRequest, err.Error())
		return
	}
	// served by `veritmo serve`, this page is the server of the install it would be removing: a removal that stops the server ends the page in the middle of the
	// request, so it is handed to the helper of the dashboard's uninstall (it waits for the server to stop, removes, and answers on the same address)
	servedHere := s.embedded && cleanDir(req.Dir) == cleanDir(s.d.DefaultDir)
	var up UninstallPlan
	ureq := UninstallRequest{Mode: ModeAll, WithData: req.WithData}
	if len(req.Keys) > 0 {
		ureq = UninstallRequest{Mode: ModeCustom, Keys: req.Keys}
	}
	if servedHere {
		var err error
		if up, err = PlanUninstall(req.Dir, ureq); err != nil {
			apiError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.DryRun {
		rec, _ := LoadRecord(req.Dir)
		out := map[string]any{"plan": plan, "server": serverOf(r.Context(), req.Dir, rec)}
		if servedHere && up.StopsServer && s.d.HandOff != nil {
			// what the page needs to know before the person confirms: this removal stops the server that serves it, and where the helper will say it is done
			out["hand_off"] = map[string]any{"result_path": ResultPath}
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	if servedHere {
		s.mu.Lock()
		installing := s.job.State == "running"
		s.mu.Unlock()
		if installing {
			apiError(w, http.StatusConflict, "an install is running: wait for it to finish")
			return
		}
		switch {
		case !up.StopsServer: // models only: the server is not in the way
			if _, err := ExecuteUninstall(r.Context(), req.Dir, up, false); err != nil {
				apiError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"removed": true, "plan": plan})
		case s.d.HandOff == nil:
			writeJSON(w, http.StatusConflict, map[string]any{"error": "this page is served by the server of this install: removing it would switch the page off. Uninstall from the Veritmo dashboard, or from the terminal (veritmo service remove, then veritmo setup --uninstall)", "code": "served-here"})
		default:
			file, err := s.d.HandOff(UninstallJob{Dir: req.Dir, Request: ureq})
			if err != nil {
				apiError(w, http.StatusBadGateway, err.Error())
				return
			}
			writeJSON(w, http.StatusAccepted, map[string]any{"state": "scheduled", "result_file": file, "result_path": ResultPath})
		}
		return
	}
	s.mu.Lock()
	running := s.job.State == "running"
	s.mu.Unlock()
	if running {
		apiError(w, http.StatusConflict, "an install is running: wait for it to finish")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	if err := StopServer(ctx, req.Dir, req.IgnoreServer); err != nil {
		if errors.Is(err, ErrServerRunning) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "server-running"})
			return
		}
		apiError(w, http.StatusBadGateway, err.Error())
		return
	}
	left, err := RemoveReport(ctx, req.Dir, plan, req.WithData)
	if err != nil {
		apiError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// the install that ended in this folder is not there any more: forget it, or a reload would show it as installed
	s.mu.Lock()
	if s.job.State != "running" && s.job.Plan != nil && filepath.Clean(s.job.Plan.Dir) == filepath.Clean(req.Dir) {
		s.job = jobState{}
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"removed": true, "plan": plan, "icons_left": left})
}

// POST /setup/api/manage/open {"dir": ""}: the address of the product of an install that is there. If a server answers it is that one; if not, it is started
// (only for a folder with an install record).
func (s *Server) handleManageOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Dir == "" {
		req.Dir = s.d.DefaultDir
	}
	if _, ok := LoadRecord(req.Dir); !ok {
		apiError(w, http.StatusConflict, "this folder has no install of Veritmo")
		return
	}
	if s.d.ForApp { // the app starts the server of this folder itself
		s.tell(map[string]any{"event": "installed", "dir": req.Dir})
		writeJSON(w, http.StatusOK, map[string]any{"url": "", "for_app": true, "dir": req.Dir})
		return
	}
	if healthProbe(r.Context()) {
		writeJSON(w, http.StatusOK, map[string]any{"url": "http://" + NativeAddress + "/", "started": false, "launcher": s.ensureLauncher(req.Dir, false), "where": whereIs(req.Dir)})
		return
	}
	if s.d.Open == nil {
		apiError(w, http.StatusNotImplemented, "this setup cannot start the server: start it with start-veritmo in the install folder")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	url, err := s.d.Open(ctx, req.Dir)
	if err != nil {
		apiError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": url, "started": true, "launcher": s.ensureLauncher(req.Dir, false), "where": whereIs(req.Dir)})
}

// POST /setup/api/manage/launcher {"dir": ""}: makes the icons again (the person lost them, or the install is from before they existed).
func (s *Server) handleManageLauncher(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Dir string `json:"dir"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Dir == "" {
		req.Dir = s.d.DefaultDir
	}
	if _, ok := LoadRecord(req.Dir); !ok {
		apiError(w, http.StatusConflict, "this folder has no install of Veritmo")
		return
	}
	if s.d.Launcher == nil {
		apiError(w, http.StatusNotImplemented, "this setup does not make icons")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"launcher": s.ensureLauncher(req.Dir, true)})
}

// GET /setup/api/volumes: the disks, with their free space and the folder proposed on each, and whether the page can offer the dialog to pick a folder.
func (s *Server) handleVolumes(w http.ResponseWriter, r *http.Request) {
	var vols []Volume
	if s.d.Volumes != nil {
		vols = s.d.Volumes()
	} else {
		home, _ := os.UserHomeDir()
		vols = Volumes(VolumeSource{Home: home, FreeDisk: s.d.FreeDisk})
	}
	if vols == nil {
		vols = []Volume{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"volumes": vols, "can_browse": s.d.Browse != nil})
}

// GET /setup/api/location?dir=&need=: what is known about a folder for an install of need bytes. Nothing is written to find it out.
func (s *Server) handleLocation(w http.ResponseWriter, r *http.Request) {
	need, _ := strconv.ParseUint(r.URL.Query().Get("need"), 10, 64)
	writeJSON(w, http.StatusOK, CheckLocation(r.URL.Query().Get("dir"), need, LocationCheck{FreeDisk: s.d.FreeDisk}))
}

// POST /setup/api/browse {"start": ""}: the dialog of the system on this machine to pick a folder (or, with `picked`, a folder that the desktop app's dialog
// already picked). The folder that is proposed is the one picked, or a Veritmo folder inside it when it holds things.
func (s *Server) handleBrowse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Start string `json:"start"`
		// Raw asks for the folder as it was picked: the install folder gets a "Veritmo" folder appended when it is not empty, a folder of models must not.
		Raw bool `json:"raw"`
		// Picked is a folder that was already chosen with a dialog that is not ours (the desktop app's own): no dialog is shown and it goes through the same
		// treatment as one picked here.
		Picked string `json:"picked"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	_ = json.NewDecoder(r.Body).Decode(&req)
	picked := strings.TrimSpace(req.Picked)
	if picked == "" {
		if s.d.Browse == nil {
			apiError(w, http.StatusNotImplemented, "this setup has no dialog to pick a folder: write it in the box")
			return
		}
		if !s.browsing.TryLock() {
			apiError(w, http.StatusConflict, "the dialog is already open")
			return
		}
		defer s.browsing.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		var err error
		if picked, err = s.d.Browse(ctx, req.Start); err != nil {
			apiError(w, http.StatusBadGateway, err.Error())
			return
		}
		if picked == "" {
			writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
			return
		}
	}
	dir, appended := PickFolder(picked)
	if req.Raw {
		dir, appended = picked, false
	}
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": false, "picked": picked, "dir": dir, "appended": appended})
}

// filesOf lists the files of a model item before it starts, so the page can show them folded under it: an item with a single file has nothing to unfold.
func filesOf(it Item) []FileProgress {
	if len(it.Files) < 2 && len(it.Packages) >= 2 { // the packages of libtorch are the "files" of that item
		out := make([]FileProgress, 0, len(it.Packages))
		for _, pk := range it.Packages {
			out = append(out, FileProgress{Name: pk.ID, Total: pk.Size, State: "waiting"})
		}
		return out
	}
	if len(it.Files) < 2 {
		return nil
	}
	out := make([]FileProgress, 0, len(it.Files))
	for _, f := range it.Files {
		out = append(out, FileProgress{Name: f.Name, Total: f.Size, State: "waiting"})
	}
	return out
}

// foldFiles updates the files of an item with an event: the file it names is the one downloading (the ones before it are done), and when the item ends all
// of them are.
func foldFiles(prev []FileProgress, pr Progress) []FileProgress {
	if len(prev) == 0 {
		return nil
	}
	files := append([]FileProgress(nil), prev...)
	switch {
	case pr.Phase == PhaseDone || pr.Phase == PhaseSkipped:
		for i := range files {
			files[i].State = "done"
			if files[i].Total > 0 {
				files[i].Done = files[i].Total
			}
		}
	case pr.File != "":
		before := true
		for i := range files {
			switch {
			case files[i].Name == pr.File:
				before = false
				files[i].State = "downloading"
				if pr.Step == StepDownload && pr.Total > 0 {
					files[i].Done, files[i].Total = pr.Done, pr.Total
				}
			case before:
				files[i].State = "done"
				if files[i].Total > 0 {
					files[i].Done = files[i].Total
				}
			}
		}
	}
	return files
}

// HasDesktop says whether the machine has a desktop where an icon makes sense: Windows and macOS always, Linux only with a graphical session.
func HasDesktop(goos string, getenv func(string) string) bool {
	if goos != "linux" {
		return true
	}
	return getenv("DISPLAY") != "" || getenv("WAYLAND_DISPLAY") != ""
}

// containerKind and hasDesktop are what the machine answer asks; variables so that a test can stand in for the machine it runs on.
var (
	containerKind = ContainerKind
	hasDesktop    = func(goos string) bool { return HasDesktop(goos, os.Getenv) }
)
