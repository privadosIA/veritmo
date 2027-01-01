package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"veritmo/internal/launcher"
	"veritmo/internal/platform/legacyname"
	"veritmo/internal/platform/proc"
	"veritmo/internal/server"
	"veritmo/internal/setup"
)

// runSetup implements `veritmo setup`: a local page, opened in the browser, that tells the machine's tier before anything is downloaded and then
// installs what the person chooses (spec setup-wizard).
func runSetup(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "Install folder the page starts with (default: Veritmo in your home folder)")
	port := fs.Int("port", 0, "Port of the page on 127.0.0.1 (0: a free one)")
	showKey := fs.Bool("show-key", false, "Print the address of the page with its key even when the output is not a terminal (what the dashboard reads from a pipe); by default the key is only written where a person sees it")
	noBrowser := fs.Bool("no-browser", false, "Do not open the browser: print the address (for a machine reached through SSH, with a tunnel)")
	lang := fs.String("lang", "", "Language of the page: es or en (default: the browser's)")
	manifestPath := fs.String("manifest", "", "A components.json to install from, instead of the release components.lock names (an offline install)")
	modelsDir := fs.String("models-dir", legacyname.Getenv("MODELS_DIR"), "A folder of models on this machine used as a local store: what is in it is not downloaded again, and what is downloaded is kept in it (also VERITMO_MODELS_DIR)")
	modelsMirror := fs.String("models-mirror", legacyname.Getenv("MODELS_MIRROR"), "Address of a server of your own with the model files (<address>/<file name>): each one is asked there first and downloaded from its own address if it is not there (also VERITMO_MODELS_MIRROR)")
	mirrorToken := fs.String("models-mirror-token", legacyname.Getenv("MODELS_MIRROR_TOKEN"), "Access token of the mirror, if it asks for one: sent to the mirror and to no other address (better as VERITMO_MODELS_MIRROR_TOKEN than here: a command line can be seen by other programs)")
	status := fs.Bool("status", false, "Say which installs are running now (in --dir, or everywhere without it) and exit")
	cancelRun := fs.Bool("cancel", false, "Cancel the installs that are running (the one in --dir, or all without it) and exit: what was downloaded stays")
	uninstall := fs.Bool("uninstall", false, "Open the page on the removal of the install in --dir (what the Uninstall button of Windows' list of apps runs)")
	uninstallRun := fs.String("uninstall-run", "", "Internal: the job file of an uninstall started from the dashboard; waits for the server to stop, removes and writes last-uninstall.json")
	printJSON := fs.Bool("print-address-json", false, "Once listening, print one line of JSON with the page's address ({\"url\": \"http://127.0.0.1:<port>/?t=<token>\"}) on stdout and send the rest of what it says to stderr (for the desktop app that starts this program)")
	forApp := fs.Bool("for-app", false, "Run inside the desktop app: never start a server of its own and make no icons; say how it ended with one line of JSON on stdout ({\"event\":\"installed\",\"dir\":...} when Veritmo is to be opened, {\"event\":\"exit\"} when the person leaves) (use with --print-address-json)")
	removeAllFlag := fs.Bool("remove-all", false, "Remove everything the setup installed in --dir, with no page, keeping your data (what the uninstaller of the desktop app runs); exit 0 done or nothing to remove, 1 it could not, 2 a Docker install")
	withData := fs.Bool("with-data", false, "With --remove-all: also remove your own data (projects, database, keys)")
	removeIconsFlag := fs.Bool("remove-icons", false, "Remove the icons and the entry of the list of apps that an install made by the archive left in --dir, and leave the install as it is (the desktop app has its own)")
	parentPID := fs.Int("parent-pid", 0, "End when the process with this id disappears (for the desktop app that starts this program: if it dies, nothing is left running)")
	lockPath := fs.String("lock", "", "The components.lock to read (default: the one next to this program)")
	unattended := fs.Bool("unattended", false, "Install without the page (over SSH, in a container): the essential package by default, or what --features, --backend and --dir say; exit 0 done, 1 stopped (run it again to resume), 2 cannot be done as asked")
	features := fs.String("features", "essential", "With --unattended: essential, all (everything the machine supports) or ids of the capability table separated by commas (pictures.sd15,music.acestep)")
	backend := fs.String("backend", "auto", "With --unattended: where the engines run: auto, cuda, vulkan, metal or cpu")
	binaries := fs.Bool("binaries", false, "With --unattended: install the ready-made programs (the default)")
	build := fs.Bool("build", false, "With --unattended: do not install the engines, print the commands that build them")
	serverOnly := fs.Bool("server-only", false, "With --unattended: install the server and its engines without the dashboard (the server does not serve it and the install opens on its management page)")
	shareModels := fs.String("share-models", "", "With --unattended: a folder outside the install folder (a mount shared with other installs) where the models are kept: models/ becomes a link to it before anything is downloaded, and the room for the models is looked for there")
	mediaHome := fs.String("media-dir", "", "With --unattended: a folder outside the install folder where what Veritmo makes (projects, videos, music, pictures) is kept; the install folder keeps links into it (written as the choice of the install)")
	acceptFolder := fs.String("accept-folder-warning", "", "With --unattended: warnings about those folders that you accept, by code, separated by comma (for example foreign_files)")
	acceptLicence := fs.String("accept-licence", "", "With --unattended: licences with conditions you accept, separated by commas (stability-community for Stable Fast 3D)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *lang != "" && *lang != "es" && *lang != "en" {
		fmt.Fprintln(stderr, "fatal: --lang is es or en")
		return 2
	}
	if *forApp && (*unattended || *status || *cancelRun || *uninstallRun != "") {
		fmt.Fprintln(stderr, "fatal: --for-app is for the page of the setup: it does not go with --unattended, --status, --cancel or --uninstall-run")
		return 2
	}
	if *withData && !*removeAllFlag {
		fmt.Fprintln(stderr, "fatal: --with-data only goes with --remove-all")
		return 2
	}
	if *removeAllFlag && *removeIconsFlag {
		fmt.Fprintln(stderr, "fatal: --remove-all and --remove-icons exclude each other")
		return 2
	}
	if *binaries && *build {
		fmt.Fprintln(stderr, "fatal: --binaries and --build exclude each other")
		return 2
	}
	if !*unattended {
		for _, name := range []string{"features", "backend", "binaries", "build", "accept-licence", "share-models", "media-dir", "accept-folder-warning", "server-only"} {
			set := false
			fs.Visit(func(f *flag.Flag) { set = set || f.Name == name })
			if set {
				fmt.Fprintf(stderr, "fatal: --%s only goes with --unattended\n", name)
				return 2
			}
		}
	}
	if *uninstallRun != "" {
		if err := setup.RunUninstallJob(context.Background(), *uninstallRun); err != nil {
			fmt.Fprintf(stderr, "uninstall: %v\n", err)
			return 1
		}
		return 0
	}
	if *status || *cancelRun {
		return setupActive(*dir, *status, stdout, stderr)
	}
	if *removeAllFlag || *removeIconsFlag {
		d := *dir
		if d == "" {
			d = setup.DefaultInstallDir()
		}
		if *removeIconsFlag {
			return removeIcons(d, stdout, stderr)
		}
		return removeEverything(d, *withData, stdout, stderr)
	}
	binary, err := os.Executable()
	if err != nil {
		fmt.Fprintf(stderr, "fatal: cannot tell which program this is: %v\n", err)
		return 1
	}
	installDir := *dir
	if installDir == "" {
		installDir = setup.DefaultInstallDir()
	}
	if *uninstall {
		if _, ok := setup.LoadRecord(installDir); !ok {
			// nothing is installed there (it was removed by hand, or it is an entry that was left behind): the entry of Windows' list of apps goes away too
			_ = launcher.UnregisterUninstall(launcher.Options{System: runtime.GOOS})
			fmt.Fprintf(stdout, "There is no install of Veritmo in %s: there is nothing to remove.\n", installDir)
			return 0
		}
	}
	// another setup is already installing in that folder: its page is the one to use, not a second one that could not install there
	if a, ok := setup.ActiveIn(installDir); ok && a.URL != "" {
		page := a.URL + "/?t=" + a.Token
		fmt.Fprintf(stdout, "An install is already running in %s (pid %d).\nIts page: %s\nTo stop it: veritmo setup --cancel --dir %q\n", a.Dir, a.PID, pageToPrint(page, stdout, *showKey), a.Dir)
		if !*noBrowser {
			if err := openBrowser(page); err != nil {
				fmt.Fprintf(stderr, "could not open the browser (%v): open the address above yourself\n", err)
			}
		}
		return 0
	}
	srv, err := newSetupServer(setupServerOptions{
		Binary: binary, Lock: *lockPath, ManifestPath: *manifestPath, ModelsDir: *modelsDir, ModelsMirror: *modelsMirror, MirrorToken: *mirrorToken,
		Dir: installDir, Lang: *lang, ForApp: *forApp,
		OnEvent: func(ev map[string]any) {
			b, _ := json.Marshal(ev)
			fmt.Fprintf(stdout, "%s\n", b)
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	if *unattended {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		var accepted []string
		for _, id := range strings.Split(*acceptLicence, ",") {
			if id = strings.TrimSpace(id); id != "" {
				accepted = append(accepted, id)
			}
		}
		l := *lang
		if l == "" && strings.HasPrefix(os.Getenv("LANG"), "es") {
			l = "es"
		}
		err := srv.RunUnattended(ctx, setup.UnattendedOptions{Dir: installDir, Features: *features, Backend: *backend, Build: *build, Accepted: accepted, ShareModels: *shareModels, MediaDir: *mediaHome, FoldersAccept: splitList(*acceptFolder), ServerOnly: *serverOnly, Lang: l}, stdout)
		if err != nil {
			fmt.Fprintf(stderr, "fatal: %v\n", err)
			var ee *setup.ExitError
			if errors.As(err, &ee) {
				return ee.Code
			}
			return 1
		}
		fmt.Fprintf(stdout, "To start it: veritmo open --dir %q\n", installDir)
		return 0
	}
	// started from the list of apps or an icon, Windows opens a console for this program: it is hidden (and goes with the program when it ends). A terminal that
	// the person opened is never touched.
	proc.HideOwnConsole()
	url, serve, shutdown, err := srv.Listen(*port)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: cannot listen on 127.0.0.1: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if *parentPID > 0 {
		go watchParent(*parentPID, time.Second, ctx.Done(), stop)
	}
	errc := make(chan error, 1)
	go func() { errc <- serve() }()

	info := stdout // with the address as JSON on stdout, the rest of what it says goes to stderr
	if *printJSON {
		info = stderr
	}
	fmt.Fprintln(info, "Veritmo setup: nothing is downloaded or written until you confirm it on the page.")
	if *uninstall {
		url += "&view=uninstall"
	}
	fmt.Fprintf(info, "Open %s\n", pageToPrint(url, info, *showKey))
	if *printJSON {
		printURLJSON(stdout, url) // the app needs the key: it is the only line on stdout, and the app reads it, nobody else
	}
	if !*noBrowser {
		if err := openBrowser(url); err != nil {
			fmt.Fprintf(stderr, "could not open the browser (%v): open the address above yourself\n", err)
		}
	}
	select {
	case <-srv.Done():
	case <-ctx.Done():
	case err := <-errc:
		if err != nil {
			fmt.Fprintf(stderr, "fatal: %v\n", err)
			return 1
		}
	}
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = shutdown(sctx)
	return 0
}

// openBrowser opens url in the default browser of the system.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// setupCatalog gives the setup the part of the model catalog it reads (the setup does not import the server).
func setupCatalog() []setup.Model { return server.SetupCatalog() }

// setupActive implements `veritmo setup --status` and `--cancel`: the installs that run now, found by the notes they leave (not by the page, which may be
// closed), and the way to stop them from the terminal. dir limits it to one folder.
func setupActive(dir string, statusOnly bool, stdout, stderr io.Writer) int {
	var list []setup.Active
	if dir != "" {
		if a, ok := setup.ActiveIn(dir); ok {
			list = append(list, a)
		}
	} else {
		list = setup.Actives()
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "No install is running.")
		return 0
	}
	code := 0
	for _, a := range list {
		fmt.Fprintf(stdout, "Running: %s (pid %d, since %s)\n", a.Dir, a.PID, a.At)
		if a.URL != "" {
			fmt.Fprintf(stdout, "  Its page: %s\n", pageToPrint(a.URL+"/?t="+a.Token, stdout, false))
		}
		if statusOnly {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := setup.CancelActive(ctx, a)
		cancel()
		if err != nil {
			fmt.Fprintf(stderr, "  could not cancel it: %v\n", err)
			code = 1
			continue
		}
		fmt.Fprintln(stdout, "  Cancelled: what was downloaded stays, and installing again goes on from there.")
	}
	return code
}

// splitList turns "a, b,c" into the pieces that are not empty.
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
