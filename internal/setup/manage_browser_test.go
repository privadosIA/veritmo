package setup

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"veritmo/internal/launcher"
)

// A folder that already holds an install opens on what is there, not on the wizard; the person can uninstall from it, and what is theirs stays.
func TestThePageOfAnInstalledFolderOpensOnWhatIsThereAndUninstalls(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)

	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('[data-item]').length`); n != "2" {
		t.Errorf("the two installed items are listed: %s", n)
	}
	if body := pg.eval(`document.querySelector('#screen-manage').innerText`); !strings.Contains(body, "Ya tienes Veritmo") && !strings.Contains(body, "already have") {
		t.Errorf("the page says there is an install here: %q", body)
	}
	if pg.eval(`document.querySelector('#screen-machine') ? 'yes' : ''`) == "yes" {
		t.Error("the wizard is not the first thing for an installed folder")
	}

	// remove everything: the plan first, the data listed and unchecked
	pg.click("#btn-uninstall")
	pg.waitFor("the removal screen", `document.querySelector('#screen-remove') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#with-data') ? String(document.querySelector('#with-data').checked) : 'none'`) != "false" {
		t.Error("the person's data is listed and its box is unchecked")
	}
	if d := pg.eval(`document.querySelector('#data') ? document.querySelector('#data').innerText : ''`); !strings.Contains(d, "projects") || strings.Contains(d, "own.bin") {
		t.Errorf("the data that stays is shown, and the models that were there are not data (they are never deleted): %q", d)
	}
	if !exists(dir, "bin/sd") {
		t.Fatal("the plan removed something before the confirmation")
	}
	pg.click("#btn-confirm")
	pg.waitFor("done", `document.querySelector('#screen-removed') ? 'yes' : ''`)
	if exists(dir, "bin/sd") || exists(dir, "models/sd15.safetensors") {
		t.Error("what was installed is gone")
	}
	if !exists(dir, "projects/p/scenes.yaml") || !exists(dir, "models/own.bin") {
		t.Error("what is the person's stays")
	}
}

// Going back from the confirmation removes nothing.
func TestBackFromTheRemovalConfirmationRemovesNothing(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	s, _ := newTestServer(t, &fakeEnv{mach: nvidia8GB, dir: dir})
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	pg.click(`[data-remove="archive/sd/metal"]`)
	pg.waitFor("the removal screen", `document.querySelector('#screen-remove') ? 'yes' : ''`)
	pg.click("#btn-back")
	pg.waitFor("the manage screen again", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	if !exists(dir, "bin/sd") || !exists(dir, RecordFile) {
		t.Error("nothing was removed")
	}
}

// The items of an install are in three folds (models, files, the rest). What the person opens or closes stays as they left it when the page repaints, which
// it does every second while an install runs and when the language changes.
func TestTheItemsOfAnInstallAreInFoldsThatStayAsThePersonLeftThem(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	s, _ := newTestServer(t, &fakeEnv{mach: nvidia8GB, dir: dir})
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the folds", `document.querySelectorAll('details.fold[data-group]').length ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('details.fold[data-group]').length`); n != "2" {
		t.Errorf("a model and a program: two folds, no empty one for the rest: %s", n)
	}
	if names := pg.eval(`Array.from(document.querySelectorAll('details.fold[data-group] summary strong')).map(e => e.textContent).join('|')`); names != "Modelos|Archivos" {
		t.Errorf("the folds are named and ordered models, files: %q", names)
	}
	if pg.eval(`String(document.querySelector('details[data-group=models]').open)`) != "true" {
		t.Error("in the management screen they start open")
	}
	// the product can be opened from here: a button that starts the server first when it is not running
	if b := pg.eval(`document.querySelector('#btn-open-product').innerText`); !strings.Contains(b, "Arrancar y abrir") {
		t.Errorf("no server answers: the button starts it and opens: %q", b)
	}
	if pg.eval(`document.querySelector('#btn-open-product').classList.contains('primary') && !document.querySelector('#btn-uninstall').classList.contains('primary') ? 'yes' : ''`) != "yes" {
		t.Error("opening is the main action, uninstalling is not")
	}
	pg.eval(`document.querySelector('details[data-group=models]').open = false`)
	pg.waitFor("the choice kept", `typeof S !== 'undefined' && S.open && S.open.models === false ? 'yes' : ''`) // the page keeps what the person chose
	pg.eval(`document.querySelector('[data-lang=en]').click()`)
	pg.waitFor("English", `document.querySelector('details[data-group=models] summary strong') && document.querySelector('details[data-group=models] summary strong').textContent == 'Models' ? 'yes' : ''`)
	if pg.eval(`String(document.querySelector('details[data-group=models]').open)`) != "false" {
		t.Error("the fold that was closed is still closed after the repaint")
	}
	if pg.eval(`String(document.querySelector('details[data-group=files]').open)`) != "true" {
		t.Error("and the other one still open")
	}
}

// The functions of the machine screen and of the choice are in folds by group too (images, video, music…), closed unless something in them is chosen,
// and what the person opens stays when the page repaints (a tick of a box repaints it).
func TestTheFunctionsAreInFoldsByGroup(t *testing.T) {
	s, _ := newTestServer(t, &fakeEnv{mach: nvidia8GB, dir: t.TempDir()})
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the machine", `document.querySelector('#screen-machine') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('#screen-machine details.area').length`); n == "0" {
		t.Fatal("the functions are in one fold per group")
	}
	if o := pg.eval(`document.querySelectorAll('#screen-machine details.area[open]').length`); o != "0" {
		t.Errorf("they start closed: %s open", o)
	}
	if c := pg.eval(`document.querySelector('#screen-machine details.area summary .meta').textContent`); !strings.Contains(c, "/") {
		t.Errorf("a closed group still says how many go well: %q", c)
	}
}

// The icon that opens Veritmo: the management screen says there is none and offers to make it; once it is there it says where, in the tone of the house, and
// the uninstall says it goes with Veritmo.
func TestThePageMakesAndShowsTheIconAndSaysItGoesWithTheUninstall(t *testing.T) {
	oldDesktop := hasDesktop // the page offers an icon only on a machine with a desktop: this one has one, whatever the machine that runs the test is (an SSH session has none)
	hasDesktop = func(string) bool { return true }
	t.Cleanup(func() { hasDesktop = oldDesktop })
	dir := installFolder(t, twoFiles, twoItems)
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(filepath.Join(home, "Desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	deps := f.deps(t)
	deps.Launcher = func(d string) launcher.Result {
		return launcher.Install(launcher.Options{System: "linux", Dir: d, Binary: "/x/veritmo", Home: home, Run: func(name string, args ...string) ([]byte, error) {
			if name == "xdg-user-dir" {
				return []byte(filepath.Join(home, "Desktop")), nil
			}
			return nil, nil
		}})
	}
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the management screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelector('#icon-note').innerText`); !strings.Contains(n, "Todavía no hay icono") {
		t.Errorf("without an icon it says so: %q", n)
	}
	if b := pg.eval(`document.querySelector('#btn-icon').innerText`); b != "Poner el icono" {
		t.Errorf("%q", b)
	}
	pg.click("#btn-icon")
	pg.waitFor("the icon made", `document.querySelector('#icon-note') && document.querySelector('#icon-note').innerText.indexOf('Te he dejado el icono') >= 0 ? 'yes' : ''`)
	if n := pg.eval(`document.querySelector('#icon-note').innerText`); !strings.Contains(n, "menú de aplicaciones") || !strings.Contains(n, "NASA") {
		t.Errorf("it says where it is (Linux), with the tone of the house: %q", n)
	}
	if b := pg.eval(`document.querySelector('#btn-icon').innerText`); b != "Rehacer el icono" {
		t.Errorf("%q", b)
	}
	if _, err := os.Stat(filepath.Join(home, "Desktop", "veritmo.desktop")); err != nil {
		t.Error("the icon is on the desktop")
	}
	// where everything is: the address, the folder and how to open it without the icon
	if w := pg.eval(`document.querySelector('#where').innerText`); !strings.Contains(w, "Dónde está cada cosa") || !strings.Contains(w, dir) || !strings.Contains(w, "Para abrirlo sin el icono") {
		t.Errorf("the panel of where everything is: %q", w)
	}
	if h := pg.eval(`document.querySelector('#where-url').getAttribute('href')`); h != "http://127.0.0.1:4666/" {
		t.Errorf("%q", h)
	}
	// and when the icon could not be made it says so plainly and gives the way to open it
	failed := pg.eval(`(() => { const d = document.createElement('div'); d.innerHTML = wherePanel({url: 'http://127.0.0.1:4666/', dir: '/x', start_script: '/x/start-veritmo.sh', log: '/x/veritmo.log'}, [], [{path: '/h/Desktop/Veritmo.app', reason: 'operation not permitted'}], true); return d.innerText; })()`)
	for _, want := range []string{"operation not permitted", "No se ha podido dejar el icono", "/x/start-veritmo.sh", "/x/veritmo.log", "http://127.0.0.1:4666/", "Desinstalar todo"} {
		if !strings.Contains(failed, want) {
			t.Errorf("without an icon the panel misses %q:\n%s", want, failed)
		}
	}
	noScript := pg.eval(`(() => { const d = document.createElement('div'); d.innerHTML = wherePanel({url: 'u', dir: '/x'}, [], [], true); return d.innerText; })()`)
	if !strings.Contains(noScript, `veritmo open --dir "/x"`) {
		t.Errorf("with no script it gives the command: %q", noScript)
	}
	if ok := pg.eval(`(() => { const d = document.createElement('div'); d.innerHTML = wherePanel({url: 'u', dir: '/x'}, ['/h/Desktop/Veritmo.app'], [], true); return d.querySelector('#no-icon') ? 'no' : 'yes'; })()`); ok != "yes" {
		t.Error("with an icon there is no warning about its absence")
	}
	pg.click("#btn-uninstall")
	pg.waitFor("the removal screen", `document.querySelector('#remove-icons') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelector('#remove-icons').innerText`); !strings.Contains(n, "se va con él") {
		t.Errorf("the uninstall says the icon goes with it: %q", n)
	}
}

// The Uninstall button of Windows' list of apps runs `veritmo setup --uninstall`, which opens the page with ?view=uninstall: it goes straight to what would
// be removed, with nothing removed until the person confirms.
func TestThePageOpenedForUninstallingGoesStraightToTheRemoval(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url + "&view=uninstall")
	pg.waitFor("the removal screen", `document.querySelector('#screen-remove') ? 'yes' : ''`)
	if !exists(dir, "bin/sd") {
		t.Fatal("opening the page removed something")
	}
	pg.waitFor("the button to confirm", `document.querySelector('#btn-confirm') ? 'yes' : ''`)
}

// Mounted at /setup/ behind a gate that asks for an access token (what `veritmo serve` does), the page loads its own files by relative addresses, carries the token to
// its API and opens on the manage screen of the install it serves.
func TestThePageWorksMountedUnderSetupBehindATokenGate(t *testing.T) {
	// a container with no screen: the page does not talk about an icon there
	oldC, oldD := containerKind, hasDesktop
	containerKind, hasDesktop = func() string { return "lxc" }, func(string) bool { return false }
	defer func() { containerKind, hasDesktop = oldC, oldD }()
	dir := installFolder(t, twoFiles, twoItems)
	s, _ := newTestServer(t, &fakeEnv{mach: nvidia8GB, dir: dir})
	const tok = "the-access-token"
	gate := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := r.Header.Get("X-Setup-Token") == tok
		if c, err := r.Cookie("gate"); err == nil && c.Value == tok {
			ok = true
		}
		if r.URL.Query().Get("t") == tok {
			ok = true
			http.SetCookie(w, &http.Cookie{Name: "gate", Value: tok, Path: "/setup/"})
		}
		if !ok {
			http.Error(w, "no token", http.StatusUnauthorized)
			return
		}
		s.Embedded().ServeHTTP(w, r)
	})
	mux := http.NewServeMux()
	mux.Handle("/setup/", gate)
	mux.Handle("/setup", gate)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	pg := launch(t)
	pg.navigate(ts.URL + "/setup/?t=" + tok + "&lang=en")
	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('[data-item]').length`); n != "2" {
		t.Errorf("the two installed items are listed: %s", n)
	}
	// the key is not left in the address bar (history, screenshots): it was used to come in, the session and the cookie carry it from here, the language stays
	if got := pg.eval(`location.search`); got != "?lang=en" {
		t.Errorf("the address after coming in: %q", got)
	}
	// the server that serves the page is known to be the one of this install, and it is not a warning
	if got := pg.eval(`document.querySelector('#server-note').className + '|' + document.querySelector('#server-note').innerText`); !strings.HasPrefix(got, "msg ok|") || !strings.Contains(got, "serving you this page") {
		t.Errorf("the server that serves the page: %q", got)
	}
	// where the product is: the address the person came in with, not the local one, and no "only on this machine" for it
	if got := pg.eval(`document.querySelector('#where-url').href`); got != ts.URL+"/" {
		t.Errorf("the address of the product: %q (came in by %s)", got, ts.URL)
	}
	// no icon to remake where there is no desktop
	if pg.eval(`document.querySelector('#btn-icon') ? 'yes' : 'no'`) != "no" || strings.Contains(strings.ToLower(pg.eval(`document.querySelector('#screen-manage').innerText`)), "icon") {
		t.Errorf("the page talks about an icon in a container with no desktop: %q", pg.eval(`(document.querySelector("#screen-manage").innerText.match(/.{0,40}icon.{0,40}/i) || [""])[0]`))
	}
	// the stylesheet and the fonts came by their relative addresses: they are loaded and applied
	if pg.eval(`document.styleSheets.length > 0 && document.styleSheets[0].cssRules.length > 0 ? 'yes' : ''`) != "yes" {
		t.Error("the stylesheet did not load under /setup/")
	}
	// a font is fetched when text first needs it: ask for it, then see it load (it is a file of its own at a relative address)
	pg.eval(`document.fonts.load("16px 'Geist Variable'"); ''`)
	if pg.eval(`document.fonts.check("16px 'Geist Variable'") ? 'yes' : ''`) != "yes" {
		pg.waitFor("the font loaded under /setup/", `document.fonts.check("16px 'Geist Variable'") ? 'yes' : ''`)
	}
	// the page's own writes carry the token: the plan of a removal is asked for with the header
	pg.click("#btn-uninstall")
	pg.waitFor("the removal screen", `document.querySelector('#screen-remove') ? 'yes' : ''`)
	// removing everything from the page of the server that serves it is refused, and the page says why in words
	pg.click("#btn-confirm")
	pg.waitFor("the refusal", `document.body.innerText.includes('served by the server of this install') ? 'yes' : ''`)
	if !exists(dir, "bin/sd") {
		t.Error("it removed what it was served from")
	}
	pg.navigate(ts.URL + "/setup/?t=" + tok + "&lang=en")
	pg.waitFor("the manage screen again", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	// adding to this install: its folders are shown as they are, with no field to fill and a way to change them where they are changed
	pg.click("#btn-add")
	pg.waitFor("the machine", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)
	pg.waitFor("the folders in use", `document.querySelector('#folders-in-use') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#models-dir') || document.querySelector('#media-dir') ? 'yes' : 'no'`) != "no" {
		t.Error("an install that exists has no field to choose its folders in")
	}
	if got := pg.eval(`document.querySelector('#folders-in-use').innerText`); !strings.Contains(got, dir) || strings.Contains(got, "Leave it empty") {
		t.Errorf("the folders in use: %q", got)
	}
	if got := pg.eval(`document.querySelector('#folders-settings-link').getAttribute('href')`); got != "/settings/data" {
		t.Errorf("the link to Settings > Data: %q", got)
	}
}

// Removing everything from the page that the server of the install serves: the server stops after answering 202 and the helper that removes answers on its
// address a moment later. The page must not show a network error for that stop, and says it is done with what the helper reports.
func TestARemovalThatStopsTheServerOfThePageEndsWithDoneAndNoNetworkError(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	s, _ := newTestServer(t, &fakeEnv{mach: nvidia8GB, dir: dir})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	mux := http.NewServeMux()
	mux.Handle("/setup/", s.Embedded())
	mux.Handle("/setup", s.Embedded())
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()
	helperDone := make(chan struct{})
	s.d.HandOff = func(j UninstallJob) (string, error) {
		go func() { // the server stops after the answer, and the helper that removes answers where it was, later
			time.Sleep(300 * time.Millisecond)
			srv.Close()
			time.Sleep(900 * time.Millisecond)
			body := []byte(`{"at":"2026-12-09T10:00:00Z","dir":"x","mode":"all","removed_files":2,"freed_bytes":11,"kept":[]}`)
			ServeUninstallResult(context.Background(), addr, body, 100*time.Millisecond, 30*time.Second)
			close(helperDone)
		}()
		return "/tmp/last-uninstall.json", nil
	}

	pg := launch(t)
	pg.navigate("http://" + addr + "/setup/?lang=en")
	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
	pg.click("#btn-uninstall")
	pg.waitFor("the removal screen", `document.querySelector('#screen-remove') && document.querySelector('#handoff-note') ? 'yes' : ''`)
	pg.click("#btn-confirm")
	pg.waitFor("done", `document.querySelector('#screen-removed-handoff #removed-text') ? 'yes' : ''`)
	body := pg.eval(`document.body.innerText`)
	if strings.Contains(body, "Failed to fetch") || strings.Contains(body, "NetworkError") {
		t.Errorf("the expected stop of the server is not an error: %q", body)
	}
	if !strings.Contains(body, "2 files") {
		t.Errorf("it says what was removed: %q", body)
	}
	select {
	case <-helperDone:
	case <-time.After(10 * time.Second):
		t.Error("the helper never left")
	}
}
