package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/platform/folders"
	"veritmo/internal/platform/legacyname"
	"veritmo/internal/service"
	"veritmo/internal/setup"
)

const serviceUsage = `usage:
  veritmo service install [--dir D] [--addr 0.0.0.0:4666] [--token T | --generate-token] [--media-dir D] [--models-dir D] [--user NAME] [--no-start] [--no-linger]
  veritmo service remove
  veritmo service status
  veritmo service token [--new]

Runs the server of an install as a systemd service (Linux): a unit that starts it at boot and restarts it if it fails, with the address and the access
token in a file only the service can read. As root it is a unit of the machine (/etc/systemd/system); as any other user, a unit of that user, which keeps
running without a login. "token" says where the access key is and shows it in a terminal; with --new it makes a new one, restarts the service and shows it once.`

// The seams of the tests of `veritmo service`: where the unit is written (empty: the home of the current user), how systemctl and loginctl are found and run.
// A test never touches the systemd of the machine it runs on: it sets them (see service_test.go); only the real installation test, behind
// VERITMO_TEST_SYSTEMD=1, uses the real ones.
var (
	serviceHomeDir  string
	serviceLookPath = exec.LookPath
	serviceCommand  = func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		return string(out), err
	}
)

// runService implements `veritmo service` (spec headless-install): install, remove and see the systemd unit of an install.
func runService(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "install" && args[0] != "remove" && args[0] != "status" && args[0] != "token") {
		fmt.Fprintln(stderr, serviceUsage)
		return 2
	}
	sub := args[0]
	fs := flag.NewFlagSet("service "+sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("dir", "", "Install folder the server runs in (default: Veritmo in your home folder)")
	addr := fs.String("addr", service.DefaultAddr, "Listen address; beyond this machine (0.0.0.0) it needs a token")
	token := fs.String("token", "", "Access token the server requires (also VERITMO_TOKEN, which keeps it out of the process list)")
	generate := fs.Bool("generate-token", false, "Make a random token, write it in the environment file and print it once (an existing token is kept)")
	account := fs.String("user", "", "System unit: the account the server runs as (default: the owner of the install folder; root when it is root's)")
	mediaDir := fs.String("media-dir", "", "Where what Veritmo makes (videos, music, pictures) is kept: a folder outside the install, such as a mount shared with other machines (written as MEDIA_DIR in the environment file)")
	modelsDir := fs.String("models-dir", "", "Where the models are kept: a folder outside the install (written as MODELS_DIR in the environment file)")
	newToken := fs.Bool("new", false, "token: make a new access key, restart the service and show it once (the old one stops working)")
	noStart := fs.Bool("no-start", false, "Enable it for the next boot without starting it now")
	noLinger := fs.Bool("no-linger", false, "User unit: do not run loginctl enable-linger (the service then stops with your last session)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintln(stderr, serviceUsage)
		return 2
	}
	if *token == "" { // read after the flags, so that the help never prints it; under its former names too
		*token = legacyname.Getenv("TOKEN")
	}
	system := os.Geteuid() == 0
	cur, _ := user.Current()
	home := ""
	if cur != nil {
		home = cur.HomeDir
	}
	if serviceHomeDir != "" {
		home = serviceHomeDir
	}

	if *newToken && sub != "token" {
		fmt.Fprintln(stderr, "fatal: --new is for `veritmo service token`")
		return 2
	}
	if sub == "install" {
		if *token != "" && *generate {
			fmt.Fprintln(stderr, "fatal: --token and --generate-token exclude each other")
			return 2
		}
		// the rule of `veritmo serve`, checked before anything is written: an address beyond this machine needs a token, given, generated or already in the file
		_, envPath := service.Paths("", system, home)
		if !service.IsLoopbackAddr(*addr) && *token == "" && !*generate && service.ReadToken(envPath) == "" {
			fmt.Fprintf(stderr, "fatal: %v\n", service.ErrNoToken)
			return 2
		}
	}
	if runtime.GOOS != "linux" {
		fmt.Fprintln(stderr, "fatal: veritmo service is for Linux with systemd")
		return 2
	}
	if _, err := serviceLookPath("systemctl"); err != nil {
		fmt.Fprintln(stderr, "fatal: systemctl is not here: this machine (or container) does not run systemd, so there is no service to make")
		return 1
	}
	run := serviceCommand

	switch sub {
	case "token":
		return runServiceToken(*newToken, system, home, run, stdout, stderr)
	case "status":
		out, err := service.Status(system, run)
		fmt.Fprint(stdout, out)
		if err != nil {
			return 1
		}
		return 0
	case "remove":
		removed, err := service.Remove("", system, home, run)
		for _, p := range removed {
			fmt.Fprintf(stdout, "removed %s\n", p)
		}
		if err != nil {
			fmt.Fprintf(stderr, "fatal: %v\n", err)
			return 1
		}
		if len(removed) == 0 {
			fmt.Fprintln(stdout, "There was no Veritmo service here.")
		}
		return 0
	}

	installDir := *dir
	if installDir == "" {
		installDir = setup.DefaultInstallDir()
	}
	installDir, err := filepath.Abs(installDir)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 2
	}
	if fi, err := os.Stat(installDir); err != nil || !fi.IsDir() {
		fmt.Fprintf(stderr, "fatal: %s is not a folder: install Veritmo first (veritmo setup, or veritmo setup --unattended)\n", installDir)
		return 2
	}
	binary, err := os.Executable()
	if err == nil {
		binary, err = filepath.EvalSymlinks(binary)
	}
	if err != nil {
		fmt.Fprintf(stderr, "fatal: cannot tell which program this is: %v\n", err)
		return 1
	}
	o := service.Options{Binary: binary, Dir: installDir, Addr: *addr, Token: strings.TrimSpace(*token), System: system, NoLinger: *noLinger, MediaDir: strings.TrimSpace(*mediaDir), ModelsDir: strings.TrimSpace(*modelsDir)}
	if system {
		o.User, o.Group = serviceAccount(installDir, *account)
	} else if *account != "" {
		fmt.Fprintln(stderr, "fatal: --user is for the unit of the machine, which only root makes")
		return 2
	}
	account2 := ""
	if cur != nil {
		account2 = cur.Username
	}
	res, err := service.Install(o, *generate, *noStart, home, account2, run)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		if err == service.ErrNoToken {
			return 2
		}
		return 1
	}
	fmt.Fprintf(stdout, "Service: %s\nEnvironment (address and token; only the service reads it): %s\nListening on: %s\n", res.UnitPath, res.EnvPath, res.Addr)
	// the folders given by hand are the choice from now on: the choice beats the environment file, so a folder written only there would be ignored
	if o.ModelsDir != "" || o.MediaDir != "" {
		if err := recordFolderChoice(installDir, o.ModelsDir, o.MediaDir, system); err != nil {
			fmt.Fprintf(stderr, "warning: the folders were written in %s but not as the choice of the install (%v): the server uses the choice it has, if any\n", res.EnvPath, err)
		} else {
			fmt.Fprintln(stdout, "The folders you gave are the install's choice (veritmo folders show), as if they were chosen in the panel.")
		}
	}
	switch {
	case res.Generated:
		fmt.Fprintf(stdout, "Access token: %s\n  (made now: it is shown only this once; it stays in %s)\n", res.Token, res.EnvPath)
	case res.Kept:
		fmt.Fprintf(stdout, "The access token that was already in %s stays.\n", res.EnvPath)
	case res.Token != "":
		fmt.Fprintf(stdout, "Access token: the one you gave (in %s).\n", res.EnvPath)
	}
	if res.Linger {
		fmt.Fprintln(stdout, "The service keeps running without a login (loginctl enable-linger).")
	}
	if *noStart {
		fmt.Fprintln(stdout, "Enabled for the next boot; not started now.")
	}
	fmt.Fprintln(stdout, "See how it is doing: veritmo service status")
	return 0
}

// serviceAccount is the account a unit of the machine runs as: the one asked for, or the owner of the install folder; "" (root) when that is root.
func serviceAccount(dir, asked string) (name, group string) {
	if asked == "root" {
		return "", ""
	}
	if asked != "" {
		u, err := user.Lookup(asked)
		if err != nil {
			return asked, ""
		}
		if g, err := user.LookupGroupId(u.Gid); err == nil {
			return asked, g.Name
		}
		return asked, ""
	}
	uid, gid, ok := ownerOf(dir)
	if !ok || uid == "0" {
		return "", ""
	}
	if u, err := user.LookupId(uid); err == nil {
		name = u.Username
	}
	if g, err := user.LookupGroupId(gid); err == nil {
		group = g.Name
	}
	return name, group
}

// recordFolderChoice writes the models and media folders as the choice of the install, next to its database (spec folder-choice, R6).
func recordFolderChoice(installDir, models, media string, system bool) error {
	db := filepath.Join(installDir, ".orchestrator", "orchestrator.db")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		return err
	}
	ch, err := folders.ReadChoice(db)
	if err != nil {
		// a file that cannot be read is not overwritten in silence: it goes aside, so that what it said can be looked at, and the role not given falls back
		aside := folders.ChoicePath(db) + ".unreadable"
		if rerr := os.Rename(folders.ChoicePath(db), aside); rerr != nil {
			return fmt.Errorf("%v, and it could not be put aside: %w", err, rerr)
		}
		fmt.Fprintf(os.Stderr, "warning: %v; it was kept as %s\n", err, aside)
	}
	now := time.Now()
	if models != "" {
		ch.Set(folders.Models, models, "", now)
	}
	if media != "" {
		ch.Set(folders.Media, media, folders.LayoutLinks, now)
	}
	if err := ch.Write(db); err != nil {
		return err
	}
	if system { // the account of the service has to be able to change it later
		if uid, gid, ok := ownerOf(installDir); ok {
			u, _ := strconv.Atoi(uid)
			g, _ := strconv.Atoi(gid)
			_ = os.Chown(folders.ChoicePath(db), u, g)
		}
	}
	return nil
}

// runServiceToken is `veritmo service token`: where the access key of the service is, shown only in a terminal; with --new a new one, which is written, the
// service restarted and the key shown once (it is what the command is for: it is the one place the key is printed whatever the output is, and nowhere else).
func runServiceToken(renew, system bool, home string, run service.Runner, stdout, stderr io.Writer) int {
	_, env := service.Paths("", system, home)
	if !renew {
		tok := service.ReadToken(env)
		switch {
		case tok == "":
			fmt.Fprintf(stderr, "fatal: %s holds no access key (is there a service? veritmo service install --generate-token)\n", env)
			return 1
		case outputIsTerminal(stdout):
			fmt.Fprintf(stdout, "Access key: %s\n  (it is in %s; do not paste it anywhere: it gives full access to Veritmo)\n", tok, env)
		default:
			fmt.Fprintf(stdout, "The access key is in %s. It is not shown here because this output is not a terminal; run this in one, or read the file.\n", env)
		}
		return 0
	}
	tok, err := service.NewToken(env)
	if err != nil {
		fmt.Fprintf(stderr, "fatal: %v\n", err)
		return 1
	}
	if err := service.Restart(system, run); err != nil {
		fmt.Fprintf(stderr, "fatal: the new key is written in %s but the service did not restart (%v): restart it yourself (systemctl restart veritmo) and it asks for the new one\n", env, err)
		return 1
	}
	fmt.Fprintf(stdout, "New access key: %s\n  (shown only this once; it stays in %s; the service was restarted and the old key no longer works; do not paste it anywhere)\n", tok, env)
	return 0
}
