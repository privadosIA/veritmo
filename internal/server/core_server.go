// Package server implements the `veritmo serve` HTTP bridge: a local
// REST + SSE API over the existing pipeline, projects, artifacts and
// environment, plus, when it is given a directory (--web-dir), the static files of a front end. It never changes
// pipeline semantics — it drives internal/project/pipeline and re-emits its event stream verbatim.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"veritmo/internal/assets3d"
	"veritmo/internal/assets3d/generate"
	"veritmo/internal/assistant/usage"
	"veritmo/internal/music/hyperframes"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/machine"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/video/agecheck"
	"veritmo/internal/video/videoedit"

	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/sched"
	"veritmo/internal/platform/settings"
	"veritmo/internal/platform/settingsdb"
	"veritmo/internal/platform/store"
	"veritmo/internal/server/assistant"
	"veritmo/internal/server/generation"
	"veritmo/internal/server/library3d"
	"veritmo/internal/server/models"
	"veritmo/internal/server/music"
	"veritmo/internal/server/prompts"
	"veritmo/internal/server/workspace"
	"veritmo/internal/setup"
	"veritmo/internal/speech/tts"
	"veritmo/internal/video/motion"
)

// Config holds the serve subcommand's settings.
type Config struct {
	// Addr is the listen address. The subcommand defaults it to loopback;
	// the server itself does not re-default it.
	Addr string
	// ProjectsDir is the root directory whose subdirectories holding a
	// scenes.yaml are the managed projects.
	ProjectsDir string
	// MediaDir, when set, is where whole projects are kept (spec media-directory): the project folder holds links
	// into <MediaDir>/<id>. Empty keeps projects whole inside ProjectsDir.
	MediaDir string
	// Folders says where each folder comes from and whether they are locked (what `serve` resolved: spec folder-choice).
	Folders folders.Resolved
	// ModelsDir, when set, is where the model files live (spec models-directory): models/ in the repository is a link
	// to it. Empty leaves models/ where it is.
	ModelsDir string
	// Store is the database of the process, opened and checked by the caller (veritmo serve does it, and refuses to start while
	// migrations are pending). When nil, New opens the one DBPath and Database name and applies its migrations: for tests and for an
	// embedder that has no deployment workflow.
	Store *store.Store
	// DBPath is the SQLite file for run history.
	DBPath string
	// Token, when non-empty, is required as a Bearer token on /api/*
	// (except /api/health and CORS preflights).
	Token string
	// DatabaseState makes everything in the process that is not an instance of this server use the database: the settings (once what was kept in
	// settings.json has been imported) and the catalog of HyperFrames blocks the music motion layers read. The program sets it; a test leaves it off
	// and those stay in the files they point to.
	DatabaseState bool
	// CORSOrigins is the exact-match allow-list of cross-origin callers.
	// Empty means same-origin only.
	CORSOrigins []string
	// AllowedHosts are the names the server answers to besides this machine's own (localhost, 127.0.0.1, ::1): a reverse proxy's or a LAN name. On loopback
	// any other Host is refused (DNS rebinding); off loopback the check is on only when this list is not empty (see core_guard.go).
	AllowedHosts []string
	// ContentMode is which projects the server shows (see core_contentmode.go): empty means censored.
	// It is fixed here, when the server starts.
	ContentMode ContentMode
	// Services says where the .NET services of the music generators and CLAP, published in bin/services, are and runs
	// them (see musicsvc.ServiceHost).
	Services *musicsvc.ServiceHost
	// Database is where the run history is kept: empty means the SQLite file at DBPath. ServerName is how this
	// server is called in a history that several share. cmd/veritmo fills both from the settings; tests leave
	// them empty so they never touch a real database.
	Database   settings.Database
	ServerName string
	// Sampler says how the resources of an active run are read (the zero value reads the machine); tests give a quiet one.
	Sampler workspace.SamplerConfig
	// Stop, when set, ends the server (veritmo serve gives the cancel of its context): a removal of the whole install, or of its programs, needs the
	// server gone, and it is answered first. Empty (a test, an embedder) refuses those removals.
	Stop func()
	// OnListening, when set, is called once with the address the server really listens on (the port that --addr left to the system when it said :0). The
	// desktop app reads it from the program's output.
	OnListening func(addr net.Addr)
	// Setup, when set, is the setup page and its API (setup.Server.Embedded), served at /setup/. It carries no guard of its own: the server's access token
	// (setupAccess), Host check and guard of writes from other sites cover it. Nil: the server has no setup page.
	Setup http.Handler
	// LinkFolders makes the folders of the install that hold models and libraries, while empty, links into the models and media directories
	// (see openFolders). Only `serve` sets it: a test must not link the folders of the person who runs it.
	LinkFolders bool
	// ExitWith asks the process to end with the status once it has stopped what it runs (a change of folder that needs a restart under a service asks for 75).
	// Nil leaves the restart to the person.
	ExitWith func(code int)
	// InApp says the desktop app started this server (`veritmo serve --print-address-json` or `--parent-pid`): there is no terminal and no service, so what the
	// person has to do to apply a change of folder is to close the app and open it again.
	InApp bool
	// Installed says whether anything is installed yet: while it says no, the root leads to /setup/. Nil: the root is the front end's from the start.
	Installed func() bool
	// WebDir, when set, is a directory of static files (a built front end) served at the HTTP root. Empty serves a
	// plain-text note that this server has no front end.
	WebDir string
}

// Server is the HTTP bridge. Create it with New.
type Server struct {
	cfg Config
	// store is the one database of the process (see store.Store). ownStore says New opened it (and closes it when the server stops).
	store    *store.Store
	ownStore bool
	// closeOnce makes Close run once however many times it is called (a test closes the server and Run closes it again when it stops).
	closeOnce sync.Once
	// settingsSrc is the Source of the settings New installed (nil: the settings stay in the file); releaseBlocks gives back the catalog of blocks it
	// installed for the music motion layers.
	settingsSrc   settings.Source
	releaseBlocks func()
	// usage keeps the calls to the language models and the compressions, where the build has a compressor (change add-usage-costs); releaseUsage stops the meter.
	usage        *usage.Store
	releaseUsage func()
	// releaseGate takes back the gate of the age check this server installed.
	releaseGate func()
	// motionCat is the catalog of parts of the music motion engine: the ones that come with the program and the user's, which the database keeps.
	motionCat musicmotion.Catalog
	// content is the normalized cfg.ContentMode.
	content ContentMode
	mux     *http.ServeMux
	// assistant serves the prompt assistant, the descriptions, the references and the providers; workspace the
	// projects and the runs.
	assistant *assistant.Handler
	workspace *workspace.Handler
	// folders is where the folders of the models and of the projects are seen and changed (spec folder-choice).
	folders    *folders.Manager
	models     *models.Handler
	generation *generation.Handler
	music      *music.Handler
	models3d   *library3d.Handler
	prompts    *prompts.Handler

	// startUninstall starts the helper that removes the install once this server has stopped (a seam: a test does not start one).
	startUninstall func(setup.UninstallJob) (string, error)
	// installSeams replace what the removal asks to know whether it can go on (tests only; nil uses the real ones).
	installSeams struct {
		busy     func() (string, bool)
		activeIn func(dir string) (setup.Active, bool)
	}

	// started is when the server was built, for its uptime.
	started time.Time

	// assetsRoot is the directory holding models/ and voices/ (the
	// process working directory by default; tests point it at a temp dir).
	assetsRoot string
	// cors decides which browser origins may call the API from another origin (core_cors.go).
	cors *corsPolicy

	auth *authenticator
	// patterns records every method+path route registered via handle, so
	// tests can assert that auth covers all of them.
	patterns []string

	// look resolves binaries (environment report and run preflight share
	// it); envRunner executes the report's read-only queries. Both are
	// test seams.
	look func(string) (string, error)
	// ageJudge is a test seam: whether there is somebody to check the age (describe's judge by default), kept a minute in judgeAt/judgeGone.
	ageJudge  func(context.Context) error
	judgeMu   sync.Mutex
	judgeAt   time.Time
	judgeGone bool
	// machineOf reads this machine (a test gives its own); machineAt/machineVal keep what it read for a minute: reading it runs commands.
	machineOf  func(ctx context.Context) machine.Machine
	machineMu  sync.Mutex
	machineAt  time.Time
	machineVal machine.Machine
	envRunner  runner.CommandRunner
	// videoedit is the code behind the video-edit tools and the services they ask; the generation API and the runs of
	// video-edit projects use this one.
	videoedit *videoedit.Catalog
	// motionModelTimeout is how long the settings wait for the provider to say which models it has (zero: modelWait). A
	// field so the tests do not wait for a host that is not there.
	motionModelTimeout time.Duration
	// blenderStatus, when set, answers for Blender in the environment report instead of asking it (a test does not
	// start Blender to read its version).
	blenderStatus func() workspace.BinaryStatus
	// mediaRunner runs ffmpeg to turn an uploaded video into an audio source.
	// A test seam.
	mediaRunner runner.CommandRunner

	// memAvailable reads the machine's free memory; nil uses /proc/meminfo (tests set it).
	memAvailable sched.AvailableFunc
	// motionBrowser finds the browser that draws motion graphics and motionWriter builds the model that writes their pages,
	// for the music family (the proposals of music motion); nil uses this machine and the routed provider. Test seams.
	motionBrowser func() (motion.Browser, error)
	motionWriter  func(ctx context.Context) (motion.Writer, motion.ModelInfo, error)
}

// New builds a Server with all API routes registered, opening (and
// migrating) the run history database at cfg.DBPath.
func New(cfg Config) (*Server, error) {
	content, err := normalizeContentMode(cfg.ContentMode)
	if err != nil {
		return nil, err
	}
	if dir := filepath.Dir(cfg.DBPath); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("cannot create history dir: %w", err)
		}
	}
	fm := newFoldersManager(cfg)
	if err := openFolders(&cfg, fm); err != nil {
		return nil, err
	}
	// The one database of the process: the run history and every table of the data layer live in it. The program gives it opened and
	// checked (veritmo serve refuses to start while migrations are pending: the schema is changed by `veritmo data migrate`,
	// run by the deployment workflow). Without one (tests, an embedder with no workflow) New opens DBPath and migrates it, and closes it.
	st, ownStore := cfg.Store, false
	if st == nil {
		var err error
		if st, err = store.Open(cfg.DBPath, cfg.Database, DataRegistry(cfg.ProjectsDir, WithMediaDir(cfg.MediaDir))); err != nil {
			return nil, err
		}
		if err := st.Migrate(); err != nil {
			_ = st.Close()
			return nil, err
		}
		ownStore = true
	}
	// The state that was kept in files and has not been imported yet becomes rows before the first request. An import that fails is
	// recorded (GET /api/data/status) and does not stop the server.
	if _, err := st.RunImports(context.Background(), ""); err != nil {
		slog.Warn("data import could not run", "err", err)
	}
	// From here the settings are the ones of the database (they were imported just now): nothing before this point reads a setting.
	var settingsSrc settings.Source
	var releaseBlocks func()
	if cfg.DatabaseState {
		settingsSrc = settingsdb.New(st)
		settings.UseSource(settingsSrc)
		releaseBlocks = useBlockStore(st)
	}
	usageStore := usage.New(st)
	// the age check of what a person uploads: its records are in this database, its detector in the vision service this server runs
	releaseGate := agegate.InstallIfNone(agecheck.New(agegate.NewStore(st), cfg.Services))
	s := &Server{releaseGate: releaseGate, usage: usageStore, releaseUsage: usage.Install(usageStore), store: st, ownStore: ownStore, settingsSrc: settingsSrc, releaseBlocks: releaseBlocks, motionCat: musicmotion.NewCatalog(musicmotion.NewDBParts(st)), cors: newCORSPolicy(cfg.CORSOrigins), cfg: cfg, started: time.Now(), content: content, mux: http.NewServeMux(), auth: newAuthenticator(cfg.Token), folders: fm}
	s.look = exec.LookPath
	s.startUninstall = func(job setup.UninstallJob) (string, error) {
		bin, err := os.Executable()
		if err != nil {
			return "", err
		}
		return setup.StartUninstallHelper(bin, job)
	}
	s.envRunner = runner.NewExecRunner()
	s.videoedit = videoedit.NewCatalog()
	s.mediaRunner = runner.NewExecRunner()
	s.assistant = assistant.New(assistantHost{s})
	s.workspace, err = workspace.New(workspace.Config{
		Store: st, ProjectsDir: cfg.ProjectsDir, MediaDir: cfg.MediaDir, ModelsDir: cfg.ModelsDir, DBPath: cfg.DBPath,
		Database: cfg.Database, ServerName: cfg.ServerName, Sampler: cfg.Sampler,
	}, workspaceHost{s})
	if err != nil {
		s.releaseUsage()
		s.releaseGate()
		settings.ReleaseSource(settingsSrc)
		if releaseBlocks != nil {
			releaseBlocks()
		}
		if ownStore {
			_ = st.Close()
		}
		return nil, err
	}
	// the separated parts indexed before they said their song's generator
	if err := s.workspace.FixPartGenerators(); err != nil {
		slog.Warn("the generators of the song parts could not be put right", "err", err)
	}
	s.models = models.New(modelsHost{s})
	s.models.SweepPartials()
	s.generation = generation.New(generationHost{s})
	s.music = music.New(musicHost{s})
	// the voices cloned from a reference clip (Chatbox): what speaks through the media runner (previews, the story) starts the service when it is stopped;
	// a run speaks them through a wrapper that does not (the launch refuses it before)
	s.mediaRunner = s.music.SpeechRunner(s.mediaRunner)
	s.workspace.SetSpeech(func(base runner.CommandRunner) runner.CommandRunner { return s.music.SpeechRunner(base) })
	tts.Revision = s.music.ChatboxRevision
	s.models3d = library3d.New(assets3d.New(assets3d.ResolveDir(os.Getenv), assets3d.DefaultPacks()))
	s.models3d.Library().Preview = func(ctx context.Context, sources string, description []byte, width int) ([]byte, error) {
		// a square frame of the model on its own: the settings of a scene of no project
		cfg := &config.Config{Defaults: config.Defaults{Resolution: "1024x1024", FPS: 30}}
		return s.workspace.PreviewDescriptionIn(ctx, cfg, sources, description, 0, 1, width)
	}
	s.models3d.SetHost(model3dHost{s})
	s.models3d.SetWorkspace(s.workspace)
	model3dService := NewModel3DService(s.envRunner, true, s.cfg.Services)
	s.models3d.SetService(model3dService)
	s.workspace.SetModelLibrary(s.models3d.Library())
	s.workspace.SetLipsync(s.models.Lipsync())  // the experimental lip sync of the scenes that ask for it (the service must be started from Environment)
	s.workspace.SetModelService(model3dService) // a run of a models3d project makes its models with it (it never starts the container: NoStart)
	s.music.SetModelLibrary(s.models3d.Library())
	s.workspace.SetSongTiming(s.music.SongTiming) // the plan of a videoclip cuts at the words a piece of the song heard
	s.prompts = prompts.New(promptsHost{s})
	s.bindFolders()
	s.routes()
	s.videoedit.SetVision(s.models.Vision())           // the tools that read a picture with a network ask this server's service
	s.videoedit.SetLibrary(s.generation.Library())     // `motion-control` takes the control of a motion of the library from here
	s.videoedit.SetClipMaker(s.generation.ClipMaker()) // `extend` makes its new clip with this machine's engines
	return s, nil
}

func (s *Server) handle(pattern string, h http.HandlerFunc) {
	s.patterns = append(s.patterns, pattern)
	s.mux.HandleFunc(pattern, api.LimitBody(s.gate(pattern, tagUsage(pattern, s.holdWrites(pattern, h)))))
}

// routes registers every endpoint. API routes all live under /api/; the root belongs to the front end in WebDir, if
// the operator gave one.
func (s *Server) routes() {
	s.handle("GET /api/health", s.handleHealth)
	s.registerFolderRoutes()

	// desktop-app: what the app that starts this server asks of it
	s.handle("GET /api/busy", s.handleBusy)
	s.handle("POST /api/shutdown", s.handleShutdown)

	// api-documentation
	s.handle("GET /api/openapi.json", s.handleOpenAPI)

	// video-generation-api and image-edit-api, the video-edit tools and the library of motions, and the saved styles
	// of music motion
	s.generation.Register(s.handle)

	// music-motion, the waveform of a song and its analysis, recognition, dictation, loudness, and the engines
	// HeartMuLa, DiffRhythm2 and CLAP with the start and stop of their containers
	s.music.Register(s.handle)

	// model-library: the packs of 3D models, their installation, the catalog of their models and its thumbnails
	s.models3d.Register(s.handle)

	// api-access-control
	s.handle("POST /api/auth/ticket", s.handleAuthTicket)

	// prompt-presets
	s.prompts.Register(s.handle)

	// prompt-assistant, describe-reference, music-motion references and model-providers
	s.assistant.Register(s.handle)

	// projects and runs: their API, the reviews, the statistics, the environment, the metrics and the settings of the
	// database and the monitoring
	s.workspace.Register(s.handle)

	// usage-costs
	s.handle("GET /api/usage", s.handleUsageGet)
	s.handle("GET /api/usage/export.csv", s.handleUsageExport)
	s.handle("GET /api/usage/prices", s.handleUsagePricesGet)
	s.handle("PUT /api/usage/prices", s.handleUsagePricesPut)
	s.handle("POST /api/usage/recalculate", s.handleUsageRecalculate)
	s.handle("DELETE /api/usage", s.handleUsageForget)

	// ollama-settings
	s.handle("GET /api/settings", s.handleSettingsGet)
	s.handle("GET /api/install", s.handleInstallGet)
	s.handle("POST /api/install/uninstall/plan", s.localOnly(s.handleUninstallPlan))
	s.handle("POST /api/install/uninstall", s.localOnly(s.handleUninstall))
	s.handle("GET /api/install/uninstall/result", s.handleUninstallResult)
	s.handle("PUT /api/settings", s.dropsAvailability(s.handleSettingsPut))
	s.handle("POST /api/settings/ollama/test", s.handleOllamaTest)

	// the routes a build adds of its own
	s.registerExtraRoutes()

	// model-providers
	s.handle("POST /api/providers/{id}/acknowledge", s.dropsAvailability(s.handleProviderAcknowledge))

	// provider-routing
	s.handle("GET /api/routing", s.handleRoutingGet)
	s.handle("PUT /api/routing", s.dropsAvailability(s.handleRoutingPut))

	// model-management: the inventory of assets, the downloads and the Civitai lookup
	s.models.Register(s.handle)
	s.handle("PUT /api/tokens/{service}", s.handleTokenPut)
	s.handle("DELETE /api/tokens/{service}", s.handleTokenDelete)

	// Catch-all for /api/: shadows the root UI handler so unknown API
	// paths are a JSON 404 — and, because a method-less pattern beats the
	// mux's built-in 405 for wrong-method requests, it probes the other
	// methods itself to answer 405 with an Allow header when the path
	// exists under a different method.
	s.mux.HandleFunc("/api/", api.CatchAll(s.mux))

	// the setup page of the install this server belongs to, at /setup/, behind the same access rules as the API (see protectedPath)
	if s.cfg.Setup != nil {
		gated := s.setupAccess(s.cfg.Setup)
		s.mux.Handle("/setup/", gated)
		s.mux.Handle("/setup", gated)
	}

	// Everything outside /api/ and /setup/ belongs to the front end: the directory the operator gave, else a plain explanation.
	if s.cfg.WebDir != "" {
		s.mux.Handle("/", s.untilInstalled(s.connectLink(webDirHandler(s.cfg.WebDir))))
	} else {
		s.mux.Handle("/", s.untilInstalled(s.connectLink(noFrontEndHandler())))
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	api.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// Handler returns the root http.Handler (used by tests and by Run). API
// requests go through a wrapper that turns the mux's own plain-text 404
// and 405 responses into the structured JSON error shape, so every API
// error is JSON regardless of which layer produced it.
func (s *Server) Handler() http.Handler {
	// the body check is behind the token: whoever is not let in is told so, not what is wrong with the body
	api := s.auth.middleware(bodyNeedsPreflight(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.refusedWithoutFolders(w, r) {
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			s.mux.ServeHTTP(&jsonErrorWriter{ResponseWriter: w, r: r}, r)
			return
		}
		s.mux.ServeHTTP(w, r)
	})))
	return crossSiteWriteGuard(s.cors, corsMiddleware(s.cors, api))
}

// ListenHandler is what the listener serves: Handler behind the check of the Host header (see core_guard.go). Handler alone is for tests and embedders that
// put their own checks in front.
func (s *Server) ListenHandler() http.Handler {
	return hostGuard(s.cfg.Addr, s.cfg.AllowedHosts, s.Handler())
}

// Timeouts of the listener. They protect the server before any handler runs (a client that opens connections and
// sends its headers a byte at a time). There is no read or write timeout for the whole request: uploads of hundreds
// of MB over a slow link, event streams and downloads must go on.
const (
	readHeaderTimeout = 15 * time.Second
	idleTimeout       = 120 * time.Second
	maxHeaderBytes    = 64 << 10
)

// newHTTPServer returns the http.Server that serves h with the listener's timeouts.
func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
	}
}

// Run listens on cfg.Addr and serves until ctx is cancelled, then shuts
// down gracefully: in-flight requests get a short drain window, and the
// run queue (wired in a later task) is cancelled through ctx itself. A
// bind failure is returned immediately, naming the address.
func (s *Server) Run(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s: %w", s.cfg.Addr, err)
	}

	// after listening, so that a second server that cannot start stops nothing
	if s.cfg.Services != nil {
		stopped, left := s.cfg.Services.StopOpen(ctx)
		for _, name := range stopped {
			slog.Warn("stopped a service started by an earlier version: it may have been listening on the network; it starts again when used", "service", name)
		}
		for _, l := range left {
			slog.Warn("a service started by an earlier version may still be listening on the network and was not stopped: stop that process, or restart the computer",
				"service", l.Name, "pid", l.PID, "port", l.Port, "why", l.Why)
		}
	}

	srv := newHTTPServer(s.ListenHandler())
	if s.cfg.OnListening != nil {
		s.cfg.OnListening(ln.Addr())
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		// Cancel the active run (recorded as interrupted) and wait for
		// its worker to persist that state before draining HTTP.
		s.Close()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// Close gives back what New took: it cancels the active run and waits for its state to be saved, releases the settings and the catalog of blocks it
// installed, closes the database when New opened it, and stops the models. Run calls it when it stops; whoever uses a server without Run (a test)
// calls it itself. On Windows a database file that is still open cannot be deleted, so a test that does not close it cannot clean up its directory.
// It is safe to call more than once.
func (s *Server) Close() {
	s.closeOnce.Do(func() {
		if s.music != nil {
			s.music.Close() // a movement being made holds the card
		}
		s.workspace.Shutdown()
		s.releaseUsage()
		s.releaseGate()
		settings.ReleaseSource(s.settingsSrc)
		if s.releaseBlocks != nil {
			s.releaseBlocks()
		}
		if s.ownStore {
			_ = s.store.Close()
		}
		s.models.Shutdown()
	})
}

// Addr returns the configured listen address.
func (s *Server) Addr() string { return s.cfg.Addr }

// useBlockStore makes the layers of the music motion mode read the HyperFrames blocks from the database st, and returns what gives back the catalog they had.
func useBlockStore(st *store.Store) (release func()) {
	prev := musicmotion.BlockStore
	dir := hyperframes.ResolveDir(os.Getenv)
	musicmotion.BlockStore = func() hyperframes.Store { return hyperframes.NewStoreDB(dir, st) }
	return func() { musicmotion.BlockStore = prev }
}

// absOr is the absolute path of a relative one (the same text when the working folder cannot be read).
func absOr(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// NewModel3DService is the 3D generator service of this machine: its container, its weights in models/model3d and the Hugging Face key saved
// here. The server never starts it by itself (noStart); the command line does. TripoSR runs as the .NET service of services (bin/services/triposr)
// unless the setting model3d_backend says docker; Stable Fast 3D always runs in the container.
func NewModel3DService(r runner.CommandRunner, noStart bool, services *musicsvc.ServiceHost) *generate.Service {
	svc := &generate.Service{Runner: r, ModelsDir: absOr(generate.WeightsDir), NoStart: noStart, Services: services, Backend: settings.Model3DBackend,
		HFKey: func() string { return keyServices["huggingface"].effective() }}
	if host := strings.TrimSpace(os.Getenv("MODEL3D_HOST")); host != "" {
		// a service somewhere else (the compose stack sets it): setting the address is the decision to send pictures there
		token := strings.TrimSpace(os.Getenv("MODEL3D_TOKEN"))
		if f := strings.TrimSpace(os.Getenv("MODEL3D_TOKEN_FILE")); f != "" {
			if b, err := os.ReadFile(f); err == nil {
				token = strings.TrimSpace(string(b))
			}
		}
		svc.External = musicsvc.External{Host: host, Token: token, Consented: true}
	}
	return svc
}
