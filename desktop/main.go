// veritmo-desktop is the desktop application of Veritmo (openspec add-desktop-app): one window that shows the setup page on the first run and the dashboard
// afterwards, with the Veritmo program running as a child process on loopback. It is its own program, in its own module, because the window needs CGO on
// macOS and Linux and `veritmo` stays CGO-free for servers, Proxmox and Docker.
package main

import (
	"context"
	"embed"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"veritmo/desktop/internal/bridge"
	"veritmo/desktop/internal/launch"
)

//go:embed assets/loading.html
var assets embed.FS

const (
	startWait   = 120 * time.Second // the first start migrates the database: it is not instant
	stopGrace   = 10 * time.Second  // how long the program has to stop in an orderly way before its tree is killed
	manageLabel = "Manage installation…"
	backLabel   = "Back to Veritmo"
)

// session is the program the window is showing and what to do when it ends.
type session struct {
	app        *application.App
	window     *application.WebviewWindow
	manageItem *application.MenuItem
	bin        string
	configRoot string
	lang       string

	mu       sync.Mutex
	child    *launch.Child
	stopping bool // the app is ending the child on purpose
	closing  bool // the person is being asked about closing
}

func main() {
	self, _ := os.Executable()
	if len(os.Args) > 1 && os.Args[1] == "--remove-install" {
		os.Exit(removeInstall(self, os.Args[2:])) // what the uninstaller of the system calls: no window
	}
	s := &session{}
	s.configRoot, _ = os.UserConfigDir()
	s.lang = systemLang()

	s.app = application.New(application.Options{
		Name:        "Veritmo",
		Description: "Veritmo",
		Assets:      application.AssetOptions{Handler: application.BundledAssetFileServer(assets)},
		Mac:         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.veritmo.desktop",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if s.window != nil {
					s.window.Restore()
					s.window.Focus()
				}
			},
		},
		OnShutdown: func() { s.killChild() }, // the last resort: whatever way the app ends, the program does not stay behind
		// what the page may ask of the app: the system's dialogs and the system browser (see internal/bridge). Only the page of the program the app started.
		RawMessageHandler: func(w application.Window, message string, origin *application.OriginInfo) {
			if origin == nil || !origin.IsMainFrame {
				return
			}
			go func() {
				if js, ok := bridge.Handle(nativeHost{s}, s.origin(), origin.Origin, message); ok {
					w.ExecJS(js)
				}
			}()
		},
	})
	s.window = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Veritmo",
		Width:  1280,
		Height: 820,
		URL:    "/loading.html",
	})
	s.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel() // closing is decided below: the person may be asked first
		go s.requestClose()
	})
	s.buildMenu()

	go func() {
		bin, err := launch.FindBinary(self)
		log.Printf("veritmo-desktop: program %q (%v)", bin, err)
		if err != nil {
			s.fail(err.Error() + " (" + self + ")")
			return
		}
		s.bin = bin
		dir := launch.InstallDir(s.configRoot)
		log.Printf("veritmo-desktop: install folder %q (installed: %v)", dir, launch.Installed(dir))
		// an install made by the archive left icons of its own: the app has its own, and one Veritmo does not need two
		if out, err := launch.RemoveArchiveIcons(context.Background(), bin, dir); err != nil || out != "" {
			log.Printf("veritmo-desktop: icons of the archive install: %s (%v)", out, err)
		}
		s.begin(launch.Plan(bin, dir, os.Getpid(), s.lang, launch.Token()), dir)
	}()

	if err := s.app.Run(); err != nil {
		log.Fatal(err)
	}
}

// removeInstall is `veritmo-desktop --remove-install [--with-data]`: it takes away what the setup installed for this app (engines and models; the person's data
// stays unless --with-data) and ends. The system's uninstaller runs it before it removes the app. Exit 0 done, 1 it could not.
func removeInstall(self string, args []string) int {
	configRoot, _ := os.UserConfigDir()
	bin, err := launch.FindBinary(self)
	if err != nil {
		log.Printf("veritmo-desktop: %v", err)
		return 1
	}
	withData := len(args) > 0 && args[0] == "--with-data"
	out, err := launch.RemoveInstall(context.Background(), bin, configRoot, withData)
	log.Printf("veritmo-desktop: removing the install: %s (%v)", out, err)
	if err != nil {
		return 1
	}
	return 0
}

// buildMenu makes the menu of the app: the standard entries (so that copy and paste work) and the way into and out of the management of the install.
func (s *session) buildMenu() {
	menu := s.app.NewMenu()
	menu.AddRole(application.AppMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	install := menu.AddSubmenu("Veritmo")
	s.manageItem = install.Add(manageLabel)
	s.manageItem.OnClick(func(*application.Context) { go s.toggleManage() })
	install.Add("Uninstall Veritmo…").OnClick(func(*application.Context) { go s.uninstall() })
	s.app.Menu.SetApplicationMenu(menu)
}

func (s *session) fail(msg string) { s.window.SetURL("/loading.html?error=" + url.QueryEscape(msg)) }

// begin starts spec and shows what it serves; dir is the install folder it works on.
func (s *session) begin(spec launch.Spec, dir string) {
	c, err := launch.Start(context.Background(), spec, startWait)
	if err != nil {
		log.Printf("veritmo-desktop: could not start: %v", err)
		s.fail(err.Error())
		return
	}
	log.Printf("veritmo-desktop: the program (%s) listens at %s", spec.Mode, strings.SplitN(c.URL, "?", 2)[0])
	s.mu.Lock()
	s.child, s.stopping = c, false
	s.mu.Unlock()
	if spec.Mode == launch.Serve {
		launch.RememberInstallDir(s.configRoot, dir)
		s.manageItem.SetLabel(manageLabel)
	} else {
		s.manageItem.SetLabel(backLabel)
	}
	s.window.SetURL(forWindow(c.URL))
	go s.watch(c, dir)
}

// watch decides what to do when the child ends by itself, which is when the person left the page that it served. The setup says how it ended with events:
// "installed" (with the folder) when Veritmo is to be opened, "exit" when the person leaves.
func (s *session) watch(c *launch.Child, dir string) {
	installedDir, exited := c.Outcome()
	log.Printf("veritmo-desktop: the program (%s) ended (%v) installed=%q exit=%v\n%s", c.Spec.Mode, c.Err(), installedDir, exited, c.Logs())
	s.mu.Lock()
	mine := s.child == c && !s.stopping
	s.mu.Unlock()
	if !mine {
		return // the app ended it, or replaced it
	}
	switch act, next := launch.Next(c.Err(), installedDir, exited, dir); act {
	case launch.ActFail:
		s.fail("Veritmo stopped: " + c.Err().Error() + "\n" + c.Logs())
	case launch.ActServe: // Veritmo is to be opened (or the management of the install ended): from the app's own program, in this same window
		s.begin(launch.Plan(s.bin, next, os.Getpid(), s.lang, launch.Token()), next)
	default:
		if !launch.Installed(dir) && c.Spec.Mode == launch.Setup && exited { // everything was removed
			s.offerTrash()
		}
		s.app.Quit() // left the first setup without installing anything, or the server was stopped from inside: nothing to show
	}
}

// toggleManage goes from the dashboard to the management of the install and back.
func (s *session) toggleManage() {
	s.mu.Lock()
	c := s.child
	s.mu.Unlock()
	if c == nil {
		return
	}
	dir := launch.InstallDir(s.configRoot)
	if !s.stopChild(false) {
		return
	}
	if c.Spec.Mode == launch.Serve {
		s.begin(launch.PlanSetup(s.bin, dir, os.Getpid(), s.lang), dir)
	} else {
		s.begin(launch.Plan(s.bin, dir, os.Getpid(), s.lang, launch.Token()), dir)
	}
}

// uninstall opens the removal of the install in this window. When it ends and nothing of the install is left, the app has nothing to show: on macOS, where
// dragging an app to the Trash runs no code, it offers to move itself there.
func (s *session) uninstall() {
	dir := launch.InstallDir(s.configRoot)
	if !s.stopChild(false) {
		return
	}
	s.begin(launch.PlanUninstall(s.bin, dir, os.Getpid(), s.lang), dir)
}

// offerTrash asks whether to move the app itself to the Trash (macOS), after an uninstall that left no install.
func (s *session) offerTrash() {
	if runtime.GOOS != "darwin" {
		return
	}
	app := macAppPath()
	if app == "" {
		return
	}
	q := s.app.Dialog.Question().SetTitle("Veritmo").SetMessage("Veritmo is uninstalled. Move the app itself to the Trash too?")
	yes := q.AddButton("Move to the Trash")
	no := q.AddButton("Keep it")
	done := make(chan bool, 1)
	yes.OnClick(func() { done <- true })
	no.OnClick(func() { done <- false })
	q.SetDefaultButton(yes)
	q.Show()
	if <-done {
		_ = exec.Command("osascript", "-e", `tell application "Finder" to delete POSIX file "`+app+`"`).Run()
	}
}

// macAppPath is the Veritmo.app that this program runs from ("" when it is not inside an app bundle).
func macAppPath() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	for p := self; p != "/" && p != "."; p = filepath.Dir(p) {
		if strings.HasSuffix(p, ".app") {
			return p
		}
	}
	return ""
}

// stopChild ends the child in an orderly way. When something is running it asks first, unless force; it reports whether the child is gone (false: the person
// chose to keep it running).
func (s *session) stopChild(force bool) bool {
	s.mu.Lock()
	c := s.child
	s.mu.Unlock()
	if c == nil {
		return true
	}
	if !force {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		busy, what, err := c.Busy(ctx)
		cancel()
		if err == nil && busy && !s.askToStop(what) {
			return false
		}
	}
	s.mu.Lock()
	s.stopping = true
	s.mu.Unlock()
	if err := c.Stop(context.Background(), stopGrace); err != nil {
		log.Printf("veritmo-desktop: stopping the program: %v", err)
	}
	return true
}

// askToStop is the native question when something is running: stop it, or keep it running (and the window open).
func (s *session) askToStop(what string) bool {
	answer := make(chan bool, 1)
	q := s.app.Dialog.Question().SetTitle("Veritmo").AttachToWindow(s.window)
	if what == "" {
		what = "something"
	}
	q.SetMessage("Veritmo is busy (" + what + "). Stop it and go on, or keep it running?")
	stop := q.AddButton("Stop it")
	keep := q.AddButton("Keep it running")
	stop.OnClick(func() { answer <- true })
	keep.OnClick(func() { answer <- false })
	q.SetDefaultButton(keep)
	q.SetCancelButton(keep)
	q.Show()
	return <-answer
}

// requestClose is what closing the window does: stop the program (asking first if it is busy) and quit; if the person keeps it running, the window stays.
func (s *session) requestClose() {
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		return
	}
	s.closing = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.closing = false; s.mu.Unlock() }()
	if s.stopChild(false) {
		s.app.Quit()
	}
}

func (s *session) killChild() {
	s.mu.Lock()
	c := s.child
	s.stopping = true
	s.mu.Unlock()
	_ = c.Kill()
}

// origin is scheme://host:port of the program the app started: the only page that may ask the app for anything.
func (s *session) origin() string {
	s.mu.Lock()
	c := s.child
	s.mu.Unlock()
	if c == nil {
		return ""
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// forWindow marks the address for the page: it is inside the app (the page then offers the native dialogs and sends links to the system browser).
func forWindow(address string) string {
	if strings.Contains(address, "?") {
		return address + "&desktop=1"
	}
	return address + "?desktop=1"
}

// nativeHost is what the page's requests are answered with: the system's own dialogs and browser.
type nativeHost struct{ s *session }

func (h nativeHost) PickFolder(start string) (string, error) {
	d := h.s.app.Dialog.OpenFile().SetTitle("Veritmo").CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).AttachToWindow(h.s.window)
	if st, err := os.Stat(start); err == nil && st.IsDir() {
		d.SetDirectory(start)
	}
	return d.PromptForSingleSelection()
}

func (h nativeHost) OpenExternal(address string) error { return h.s.app.Browser.OpenURL(address) }

func (h nativeHost) SaveFile(name string, data []byte) (string, error) {
	path, err := h.s.app.Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true).AttachToWindow(h.s.window).PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// systemLang is "es" or "en" from the environment, "" when it cannot tell (the page then chooses its own).
func systemLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.ToLower(os.Getenv(k)); strings.HasPrefix(v, "es") {
			return "es"
		} else if strings.HasPrefix(v, "en") {
			return "en"
		}
	}
	return ""
}
