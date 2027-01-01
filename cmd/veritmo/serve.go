package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/legacyname"
	"veritmo/internal/service"

	"veritmo/internal/platform/machine"
	mediapkg "veritmo/internal/platform/media"
	"veritmo/internal/platform/memcap"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server"
	"veritmo/internal/setup"
)

// stringList is a repeatable string flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

// isLoopbackAddr reports whether a listen address binds only to loopback.
// Empty hosts (":4666") and unspecified ones (0.0.0.0, ::) are not.
func isLoopbackAddr(addr string) bool { return service.IsLoopbackAddr(addr) }

// installedCheck says whether this folder holds anything installed, for the root to lead to /setup/ until it does. It is only asked of a release (a
// components.lock next to the program, so that /setup/ can install): a build from the sources or the Compose image keeps its root.
func installedCheck() func() bool {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(exe), "components.lock")); err != nil {
		return nil
	}
	here, err := os.Getwd()
	if err != nil {
		return nil
	}
	return func() bool { return somethingInstalled(here) }
}

// somethingInstalled: the record of an install with something in it, or programs in bin/ (installed by hand, or by an earlier version).
func somethingInstalled(dir string) bool {
	if rec, ok := setup.LoadRecord(dir); ok && len(rec.Items) > 0 {
		return true
	}
	entries, err := os.ReadDir(filepath.Join(dir, "bin"))
	return err == nil && len(entries) > 0
}

// runServe implements the `veritmo serve` subcommand. Like `import`,
// it dispatches before pipeline flag parsing so the existing CLI surface
// is untouched (see specs/http-server).
func runServe(args []string, stdout, stderr io.Writer) int {
	args, showAll := contentOption(args)
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	addr := fs.String("addr", "127.0.0.1:4666", "Listen address (loopback by default; set explicitly to expose beyond this machine)")
	projectsDir := fs.String("projects-dir", "projects", "Directory whose subdirectories holding a scenes.yaml are the managed projects")
	mediaDir := fs.String("media-dir", "", "Directory where whole projects are kept, possibly on another disk (or set MEDIA_DIR); the project folder keeps links into it. Empty: projects stay whole inside --projects-dir")
	lockFolders := fs.Bool("lock-folders", false, "Fix the folders of the models and of the projects to what the flags and the environment say: the folder the person chose in the panel is ignored and the panel does not offer to change them (also VERITMO_FOLDERS_LOCK=1)")
	modelsDir := fs.String("models-dir", "", "Directory where the model files live, possibly on another disk (or set MODELS_DIR, or write it in ~/.config/veritmo/models-dir); models/ is a link to it (see `veritmo models migrate`)")
	dbPath := fs.String("db", ".orchestrator/orchestrator.db", "SQLite file for the run history")
	token := fs.String("token", "", "Bearer token required on /api/* (or set VERITMO_TOKEN; the env var avoids exposing it in ps)")
	insecure := fs.Bool("insecure-no-auth", false, "Allow a non-loopback --addr without a token (API exposed unauthenticated)")
	strict := fs.Bool("strict", false, "Also hide the projects that were not marked as reviewed (adult: false); by default only the ones marked for adults (adult: true) are hidden")
	logLevel := fs.String("log-level", "info", "How much the server logs on stderr: debug, info, warn or error")
	webDir := fs.String("web-dir", "", "Directory of a built front end to serve at the root (or set VERITMO_WEB_DIR); the server serves its files and does not care which front end it is")
	noWeb := fs.Bool("no-web", false, "Do not serve the dashboard that travels with the release (a server-only install); --web-dir still serves the folder it names")
	memMax := fs.String("mem-max", "", "Memory cap for the server and everything it starts: a percentage of the RAM (default 85%), a size such as 24G, or off (or set MEM_MAX). Linux: systemd-run; Windows: a job object; macOS: it cannot be enforced")
	var corsOrigins stringList
	fs.Var(&corsOrigins, "cors-origin", "Allowed cross-origin web UI origin, e.g. http://host:4200 (repeatable; default: same-origin only)")
	var allowedHosts stringList
	fs.Var(&allowedHosts, "allowed-host", "A name the server answers to besides localhost, 127.0.0.1 and ::1, e.g. veritmo.example.com (repeatable, or VERITMO_ALLOWED_HOSTS separated by commas); on loopback any other Host is refused")
	printJSON := fs.Bool("print-address-json", false, "Once listening, print one line of JSON with the address ({\"url\": \"http://127.0.0.1:<port>/?t=<token>\"}) on stdout and send the rest of what it says to stderr (for the desktop app that starts this program; with --addr 127.0.0.1:0 the system picks the port)")
	parentPID := fs.Int("parent-pid", 0, "End when the process with this id disappears (for the desktop app that starts this program: if it dies, nothing is left running)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: veritmo serve [flags]\n\nFlags:\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}

	// the memory cap first: on Linux this may start the same command again under systemd-run
	capSpec := *memMax
	if capSpec == "" {
		capSpec = os.Getenv("MEM_MAX")
	}
	total, _, _ := machine.Memory()
	limit, capOff, err := memcap.Parse(capSpec, total)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 2
	}
	if !capOff {
		msg, err := memcap.Enforce(limit, os.Args[1:])
		if err != nil {
			fmt.Fprintf(stderr, "warning: %v: starting without a memory cap\n", err)
		} else if msg != "" {
			fmt.Fprintln(stderr, msg)
		}
	}

	tok := *token
	if tok == "" {
		var err error
		// the token may be a file (VERITMO_TOKEN_FILE, a Docker secret): it never shows in the environment of the process
		if tok, err = settings.Env("VERITMO_TOKEN"); err != nil {
			fmt.Fprintf(stderr, "fatal: %v\n", err)
			return 2
		}
	}
	envHosts := legacyname.Getenv("ALLOWED_HOSTS")
	// The folders of the models and of the projects: what the person chose in the panel (kept next to the database) wins over the flags and over
	// the environment, which is where the installer and the Proxmox script wrote theirs; --lock-folders reverses that.
	folderRes := folders.Resolve(folders.Inputs{DBPath: *dbPath, ModelsFlag: *modelsDir, MediaFlag: *mediaDir, LockFlag: *lockFolders,
		Getenv: os.Getenv, ConfigDir: mediapkg.UserConfigDir(os.Getenv)})
	if folderRes.Warning != nil {
		fmt.Fprintf(stderr, "warning: %v\n", folderRes.Warning)
	}
	media := folderRes.Media.Dir
	modelsResolved := mediapkg.Elsewhere(folderRes.Models.Dir)
	if folderRes.ProjectsDir != "" {
		*projectsDir = folderRes.ProjectsDir
	}
	web := *webDir
	if web == "" {
		web = legacyname.Getenv("WEB_DIR")
	}
	bundled := false
	if web == "" {
		if exe, err := os.Executable(); err == nil {
			if web = releaseFrontEnd(exe, *noWeb); web != "" {
				bundled = true
				fmt.Fprintf(stderr, "front end: %s (the dashboard of this release; --web-dir chooses another)\n", web)
			}
		}
	}
	if web != "" && !bundled {
		if fi, err := os.Stat(web); err != nil || !fi.IsDir() {
			fmt.Fprintf(stderr, "fatal: --web-dir %s is not a directory\n", web)
			return 2
		}
	}
	if !isLoopbackAddr(*addr) && tok == "" {
		if !*insecure {
			fmt.Fprintf(stderr, "fatal: refusing to listen on non-loopback address %s without an access token; set --token (or VERITMO_TOKEN), or pass --insecure-no-auth to expose the API unauthenticated\n", *addr)
			return 2
		}
		fmt.Fprintf(stderr, "WARNING: serving on %s with NO authentication: anyone who can reach it can launch runs and modify projects\n", *addr)
	}

	// Make the repo-local bin/ (scripts/build-sd.sh, get-piper.sh drop
	// binaries there) resolvable for preflight, runs, and the environment
	// report alike, matching docs/INSTALL.md's "on PATH or resolvable from the
	// project root".
	// The folder goes into PATH even before it exists: what /setup/ installs while the server runs is found without a restart.
	if abs, err := filepath.Abs("bin"); err == nil {
		_ = os.Setenv("PATH", abs+string(os.PathListSeparator)+os.Getenv("PATH"))
	}

	mode := server.ContentCensored
	switch {
	case showAll && *strict:
		fmt.Fprintln(stderr, "fatal: --strict and the option that shows everything cannot be used together")
		return 2
	case showAll:
		mode = server.ContentAll
	case *strict:
		mode = server.ContentStrict
	}
	services := musicServices(*dbPath)
	lvl, lerr := parseLogLevel(*logLevel)
	if lerr != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", lerr)
		return 2
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: lvl})))

	// The projects directory is made absolute once, here: everything that starts from a project's folder (ffmpeg, Whisper, the renderers)
	// gets a path that does not depend on the directory the server was launched from.
	if abs, aerr := filepath.Abs(*projectsDir); aerr == nil {
		*projectsDir = abs
	}

	// The database is opened and checked here: the server never changes the schema. When migrations are pending it does not start and says
	// to run `veritmo data migrate`, which the deployment workflow does.
	st, err := openStore(*dbPath, *projectsDir, settings.GetDatabase(), server.WithMediaDir(media))
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	defer func() { _ = st.Close() }()
	if err := st.CheckMigrated(); err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if *parentPID > 0 {
		go watchParent(*parentPID, time.Second, ctx.Done(), stop)
	}
	info := stdout // what the program says about itself; with the address as JSON on stdout, the rest goes to stderr
	if *printJSON {
		info = stderr
	}

	// the setup page of this install, at /setup/, behind the server's own access rules: after an install made without the page (veritmo setup --unattended, a
	// container) it is how the install is managed from another computer
	var setupPage http.Handler
	if binary, err := os.Executable(); err == nil {
		if here, err := os.Getwd(); err == nil {
			if sp, err := newSetupServer(setupServerOptions{Binary: binary, Dir: here, Served: true,
				ResultsFolder: media, ModelsFolder: modelsResolved,
				// the removal that stops this server: the helper of the dashboard's uninstall removes once it is gone and answers on its address
				HandOff: func(job setup.UninstallJob) (string, error) {
					job.ServerPID, job.ListenAddr = os.Getpid(), *addr
					file, err := setup.StartUninstallHelper(binary, job)
					if err != nil {
						return "", err
					}
					go func() { // after the answer is out
						time.Sleep(500 * time.Millisecond)
						stop()
					}()
					return file, nil
				}}); err == nil {
				setupPage = sp.Embedded()
			} else {
				fmt.Fprintf(stderr, "setup page: not available (%v)\n", err)
			}
		}
	}

	var exitCode atomic.Int32
	srv, err := server.New(server.Config{
		Stop:          stop, // the dashboard's uninstall asks the server to end after it answers
		Store:         st,
		Services:      services,
		DatabaseState: true,
		Database:      settings.GetDatabase(),
		ServerName:    settings.ServerName(),
		ContentMode:   mode,
		Addr:          *addr,
		ProjectsDir:   *projectsDir,
		MediaDir:      media,
		ModelsDir:     modelsResolved,
		Folders:       folderRes,
		DBPath:        *dbPath,
		Token:         tok,
		CORSOrigins:   corsOrigins,
		AllowedHosts:  append(allowedHosts, envHosts),
		WebDir:        web,
		Setup:         setupPage,
		InApp:         *printJSON || *parentPID > 0,
		OnListening: func(a net.Addr) {
			if *printJSON {
				printAddressJSON(stdout, a, tok)
			}
		},
		Installed:   installedCheck(),
		LinkFolders: true,
		ExitWith:    func(code int) { exitCode.Store(int32(code)); stop() },
	})
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}

	fmt.Fprintf(info, "veritmo serve listening on http://%s (projects: %s)\n", *addr, *projectsDir)
	if setupPage != nil {
		// The access key goes in the address only when somebody is looking at a terminal. As a service, in a container or with the output in a file the address is
		// printed without it: that output ends up in journalctl or a log, and logs get pasted into issues and forums.
		shown := ""
		if outputIsTerminal(stdout) {
			shown = tok
		}
		fmt.Fprintf(info, "setup page: %s (manage this install)\n", setupAddress(*addr, shown, append(append([]string{}, allowedHosts...), envHosts), lanAddress))
		if tok != "" && shown == "" {
			fmt.Fprintf(info, "access key: not written here, because this output is not a terminal (a log gets pasted into issues). %s\n", whereIsTheKey(tok))
		}
	}
	if o, n := srv.CORSCounts(); o+n == 0 {
		fmt.Fprintln(info, "cors: no browser origin is allowed besides the server's own (see: veritmo cors add)")
	} else {
		fmt.Fprintf(info, "cors: %d origin(s) and %d network(s) allowed from a browser\n", o, n)
	}
	if err := srv.Run(ctx); err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	// a change of folder that needs a restart ends the process with 75: the unit of the service restarts on a failure status
	return int(exitCode.Load())
}

// parseLogLevel turns the --log-level text into a slog level.
func parseLogLevel(s string) (slog.Level, error) {
	var l slog.Level
	if err := l.UnmarshalText([]byte(s)); err != nil {
		return 0, fmt.Errorf("--log-level %q is not one of debug, info, warn, error", s)
	}
	return l, nil
}
