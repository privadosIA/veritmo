package setup

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"veritmo/internal/video/motion"
)

// A headless browser walks the real page against a fake machine (add-setup-wizard 4.2). It needs a Chrome or Chromium: the one of the PATH, or the
// program named in SETUP_TEST_BROWSER (a test never opens the Chrome of whoever runs it by itself); without either it skips.
func findBrowser(t *testing.T) string {
	t.Helper()
	if p := os.Getenv("SETUP_TEST_BROWSER"); p != "" {
		return p
	}
	b, err := motion.Find("")
	if err != nil {
		t.Skip("no Chrome or Chromium on the PATH (SETUP_TEST_BROWSER names one)")
	}
	return b.Path
}

type page struct {
	t    *testing.T
	conn *websocket.Conn
	id   int
}

var devtools = regexp.MustCompile(`DevTools listening on ws://127\.0\.0\.1:(\d+)/`)

// One browser serves every test of the package: the first test that needs it starts it, each test works in a tab of its own, and TestMain ends it. A Chrome per
// test took the memory and the processor of whoever ran the tests. SETUP_TEST_BROWSER_URL names a browser that is already open with remote debugging on (for
// example http://127.0.0.1:9222): the tests then open their tabs in it and neither start nor close it.
var shared struct {
	mu   sync.Mutex
	port string
	cmd  *exec.Cmd
	prof string
	done chan struct{}
}

// sharedBrowserPort is where the DevTools of the browser of the tests listen, starting it the first time.
func sharedBrowserPort(t *testing.T) string {
	t.Helper()
	if u := os.Getenv("SETUP_TEST_BROWSER_URL"); u != "" {
		parsed, err := url.Parse(u)
		if err != nil || parsed.Port() == "" {
			t.Fatalf("SETUP_TEST_BROWSER_URL must look like http://127.0.0.1:9222: %q", u)
		}
		return parsed.Port()
	}
	bin := findBrowser(t)
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.port != "" {
		return shared.port
	}
	// not a t.TempDir: a process the browser started may still write in its profile after it, and a test must not fail for that
	prof, err := os.MkdirTemp("", "setup-browser-")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"--headless=new", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--use-mock-keychain", "--password-store=basic", "--remote-debugging-port=0", "--user-data-dir=" + prof, "about:blank"}
	if os.Geteuid() == 0 {
		args = append([]string{"--no-sandbox"}, args...)
	}
	cmd := exec.Command(bin, args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting the browser: %v", err)
	}
	shared.cmd, shared.prof, shared.done = cmd, prof, make(chan struct{})
	go func() { _ = cmd.Wait(); close(shared.done) }()
	port := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			if m := devtools.FindStringSubmatch(sc.Text()); m != nil {
				port <- m[1]
				break
			}
		}
		for sc.Scan() {
		}
	}()
	select {
	case shared.port = <-port:
	case <-time.After(20 * time.Second):
		t.Fatal("the browser did not say where DevTools listens")
	}
	return shared.port
}

// stopSharedBrowser ends the browser the tests started (TestMain calls it): asked to end first, so that it closes its own processes and takes out its temporary
// folders; killed only if it does not (a kill alone left the folders com.google.Chrome.* of the temporary directory behind, one set per run).
func stopSharedBrowser() {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.cmd == nil {
		return
	}
	if shared.cmd.Process.Signal(os.Interrupt) != nil {
		_ = shared.cmd.Process.Kill()
	}
	select {
	case <-shared.done:
	case <-time.After(5 * time.Second):
		_ = shared.cmd.Process.Kill()
		<-shared.done
	}
	// the processes the browser started (the network service, the renderers) end a moment after it and may still write in its profile: take it out again until
	// it goes, so that the removal of the temporary folder does not find it busy
	for i := 0; i < 50; i++ {
		if os.RemoveAll(shared.prof) == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	shared.cmd, shared.port = nil, ""
}

// launch gives the test a tab of its own in the browser of the tests, and closes it when the test ends.
func launch(t *testing.T) *page {
	t.Helper()
	p := sharedBrowserPort(t)
	// a new tab; PUT, which is what the browsers accept since version 111
	req, _ := http.NewRequest(http.MethodPut, "http://127.0.0.1:"+p+"/json/new?about:blank", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("opening a tab: %v", err)
	}
	var tab struct {
		ID string `json:"id"`
		WS string `json:"webSocketDebuggerUrl"`
	}
	err = json.NewDecoder(resp.Body).Decode(&tab)
	resp.Body.Close()
	if err != nil || tab.WS == "" {
		t.Fatalf("the browser did not open a tab: %v", err)
	}
	t.Cleanup(func() {
		if r, err := http.Get("http://127.0.0.1:" + p + "/json/close/" + tab.ID); err == nil {
			r.Body.Close()
		}
	})
	// the context of Dial bounds the handshake only in some versions of the library and the life of the connection in others: it is not cancelled here
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, tab.WS, nil)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetReadLimit(8 << 20)
	t.Cleanup(func() { _ = conn.CloseNow() })
	pg := &page{t: t, conn: conn}
	// the browser is shared: what an earlier test left in it (cookies of 127.0.0.1, which do not tell ports apart) is not this test's
	pg.call("Network.enable", map[string]any{}, nil)
	pg.call("Network.clearBrowserCookies", map[string]any{}, nil)
	// the setup closes its tab when it ends, and a browser may let it: the page has to stay for the test to read what it says
	pg.call("Page.enable", map[string]any{}, nil)
	pg.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": "window.close = () => {}"}, nil)
	return pg
}

func (p *page) call(method string, params any, out any) {
	p.t.Helper()
	p.id++
	id := p.id
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	b, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err := p.conn.Write(ctx, websocket.MessageText, b); err != nil {
		p.t.Fatalf("%s: %v", method, err)
	}
	for {
		_, data, err := p.conn.Read(ctx)
		if err != nil {
			p.t.Fatalf("%s: %v", method, err)
		}
		var msg struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct{ Message string }
		}
		if json.Unmarshal(data, &msg) != nil || msg.ID != id {
			continue // an event
		}
		if msg.Error != nil {
			p.t.Fatalf("%s: %s", method, msg.Error.Message)
		}
		if out != nil {
			_ = json.Unmarshal(msg.Result, out)
		}
		return
	}
}

// closable leaves the tab with one entry in its history, which is when a browser lets a page close itself. It was so only now and then (when the address
// replaced the blank page the browser started with), and the tab went before the test read it: the tests of the leaving buttons ask for that case every
// time, so that the stub of window.close in launch cannot be lost unnoticed.
func (p *page) closable() {
	p.t.Helper()
	p.call("Page.resetNavigationHistory", map[string]any{}, nil)
}

func (p *page) navigate(url string) { p.call("Page.navigate", map[string]any{"url": url}, nil) }

// eval runs JavaScript in the page and returns its value as text.
func (p *page) eval(expr string) string {
	p.t.Helper()
	var out struct {
		Result struct {
			Value any `json:"value"`
		} `json:"result"`
		Exception *struct{ Text string } `json:"exceptionDetails"`
	}
	p.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true}, &out)
	if out.Exception != nil {
		return ""
	}
	if s, ok := out.Result.Value.(string); ok {
		return s
	}
	if out.Result.Value == nil {
		return ""
	}
	return fmt.Sprint(out.Result.Value)
}

// waitFor polls an expression until it is truthy (a non-empty string other than "false").
func (p *page) waitFor(what, expr string) string {
	p.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if v := p.eval(expr); v != "" && v != "false" && v != "null" {
			return v
		}
		time.Sleep(50 * time.Millisecond)
	}
	p.t.Fatalf("the page never showed %s (body: %.300s)", what, p.eval(`document.body.innerText`))
	return ""
}

func (p *page) click(sel string) {
	p.t.Helper()
	p.waitFor("the button "+sel, `(() => { const b = document.querySelector(`+jsString(sel)+`); return b && !b.disabled ? 'yes' : ''; })()`)
	p.eval(`document.querySelector(` + jsString(sel) + `).click()`)
}

func jsString(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestThePageWalksTheFourScreensAndWritesNothingBeforeTheInstall(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)

	// 1. the machine: the tier first, with its plain sentence, the card with its driver, and nothing written
	tier := pg.waitFor("the tier", `document.querySelector('#tier-name') ? document.querySelector('#tier-name').textContent : ''`)
	if !strings.Contains(tier, "Bestia") && !strings.Contains(tier, "Majo") && !strings.Contains(tier, "Apañao") {
		t.Errorf("an 8 GB NVIDIA card is a tier above the first: %q", tier)
	}
	if h := pg.eval(`document.querySelector('#tier-headline').textContent`); !strings.Contains(h, "nivel") {
		t.Errorf("the headline: %q", h)
	}
	if body := pg.eval(`document.querySelector('#screen-machine').innerText`); !strings.Contains(body, "570.133.07") || !strings.Contains(body, "RTX 4070") {
		t.Errorf("the card with its driver: %q", body)
	}
	if pg.eval(`document.querySelector('#nothing-written') ? 'yes' : ''`) != "yes" {
		t.Error("the page says that nothing is written until the person confirms")
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Fatal("the first screen wrote the install folder")
	}
	if f.ran.Load() != 0 {
		t.Fatal("something ran on the first screen")
	}

	// the language switch
	pg.eval(`document.querySelector('[data-lang=en]').click()`)
	pg.waitFor("English", `document.querySelector('#tier-name') && /Beast|Solid|Decent/.test(document.querySelector('#tier-name').textContent) ? 'yes' : ''`)

	// 2. how
	pg.click("#btn-continue")
	pg.waitFor("the how screen", `document.querySelector('#screen-how') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('input[name=mode][value=docker]').disabled`) != "true" {
		t.Error("Docker is greyed out when it was not found")
	}
	pg.click("#btn-continue")

	// 3. what: what fits is chosen, the total is shown
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('[data-feature]:checked').length`); n == "0" {
		t.Error("the features that fit are preselected")
	}
	// only the essentials are chosen at first, in a group that starts open; the optional groups start closed, with what they are and that they can wait
	if got := pg.eval(`[...document.querySelectorAll('[data-feature]:checked')].filter((i) => !document.querySelector('#essential').contains(i)).length`); got != "0" {
		t.Errorf("nothing outside the essentials is chosen at first: %s", got)
	}
	if pg.eval(`document.querySelector('#essential').open ? 'open' : 'closed'`) != "open" {
		t.Error("the essential group starts open")
	}
	if got := pg.eval(`document.querySelectorAll('#optional details.fold[open]').length`); got != "0" {
		t.Errorf("the optional groups start closed: %s open", got)
	}
	if txt := pg.eval(`document.querySelector('#optional').innerText`); !strings.Contains(txt, "later") || !strings.Contains(txt, "Mbit/s") {
		t.Errorf("the optional part says it can wait and how long it takes: %q", txt)
	}
	pg.click("#btn-everything")
	pg.waitFor("everything chosen", `document.querySelectorAll('[data-feature]:checked').length > 5 ? 'yes' : ''`)
	pg.click("#btn-essential-only")
	pg.waitFor("only the essentials", `document.querySelectorAll('[data-feature]:checked').length <= 5 ? 'yes' : ''`)
	// Stable Fast 3D can be ticked (the plan does not install it without its licence), and ticking it brings the box of that licence
	if pg.eval(`document.querySelector('[data-feature="3d.stable-fast-3d"]').disabled`) != "false" {
		t.Error("Stable Fast 3D is not locked: the plan already refuses to install it without its licence")
	}
	pg.click(`[data-feature="3d.stable-fast-3d"]`)
	pg.waitFor("the licence of Stable Fast 3D", `document.querySelector('#licences .accept-input[data-licence="stability-community"]') ? 'yes' : ''`)
	pg.click(`[data-feature="3d.stable-fast-3d"]`)
	pg.waitFor("Stable Fast 3D unticked", `document.querySelector('[data-feature="3d.stable-fast-3d"]').checked ? '' : 'yes'`)
	pg.waitFor("the total", `document.querySelector('#needed') ? document.querySelector('#needed').textContent : ''`)
	if got := pg.eval(`document.querySelectorAll('#time-estimate dt').length`); got != "4" {
		t.Errorf("the plan says how long it takes at four example speeds: %s rows", got)
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Fatal("the third screen wrote the install folder")
	}

	// 4. install, then open
	pg.click("#btn-install")
	pg.waitFor("the finished install", `document.querySelector('#btn-open') ? 'yes' : ''`)
	if f.ran.Load() != 1 {
		t.Errorf("the install ran %d times", f.ran.Load())
	}
	pg.eval(`window.open = () => null; goToApp = (u) => { window.__went = u; }`) // the test does not go to a Veritmo that is not there
	pg.click("#btn-open")
	pg.waitFor("the address of the dashboard", `document.body.innerText.includes('http://127.0.0.1:4666/') ? 'yes' : ''`)
	if got := pg.eval(`window.__went || ''`); got != "http://127.0.0.1:4666/" {
		t.Errorf("Open Veritmo takes this tab to Veritmo, so no window of the setup stays behind: went to %q", got)
	}
	if f.finished.Load() != 1 {
		t.Errorf("finish ran %d times", f.finished.Load())
	}
	// the language of this page goes with the address when the panel is opened
	if got := pg.eval(`withLang('http://127.0.0.1:4666/')`); got != "http://127.0.0.1:4666/?lang=en" {
		t.Errorf("the panel opens in the language of the page: %q", got)
	}
	if got := pg.eval(`withLang('http://127.0.0.1:4666/?lang=es')`); got != "http://127.0.0.1:4666/?lang=es" {
		t.Errorf("a language already in the address stays: %q", got)
	}
}

// In a container there is nothing to choose about how to install, so the page goes from the machine to the features; a server with no desktop does not promise an
// icon; and the notices about unsigned programs are only of the system they are about.
func TestInAContainerWithNoDesktopThePageSkipsHowAndPromisesNoIcon(t *testing.T) {
	oldC, oldD := containerKind, hasDesktop
	containerKind, hasDesktop = func() string { return "lxc" }, func(string) bool { return false }
	defer func() { containerKind, hasDesktop = oldC, oldD }()
	f := &fakeEnv{mach: nvidia8GB}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url + "&lang=en")
	pg.waitFor("the machine", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the features straight away", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#screen-how') ? 'yes' : 'no'`) != "no" {
		t.Error("the how screen is skipped in a container")
	}
	pg.click("#btn-back")
	pg.waitFor("back to the machine", `document.querySelector('#screen-machine') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)
	pg.click("#btn-install")
	pg.waitFor("the finished install", `document.querySelector('#finish-hint') ? document.querySelector('#finish-hint').textContent : ''`)
	if got := pg.eval(`document.querySelector('#finish-hint').textContent`); strings.Contains(got, "icon") {
		t.Errorf("no desktop, no icon: %q", got)
	}
	// with the server already running (the page is served by it) there is nothing left to start: it only says to open it
	pg.eval(`S.machine.embedded = true; installScreen(); 'ok'`)
	if got := pg.eval(`document.querySelector('#finish-hint').textContent`); !strings.Contains(got, "already running") || strings.Contains(got, "One step is left") {
		t.Errorf("a server that is running is not started by Open Veritmo: %q", got)
	}
}

func TestClosingAtTheFirstScreenInTheBrowserWritesNothing(t *testing.T) {
	f := &fakeEnv{}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	tier := pg.waitFor("the tier", `document.querySelector('#tier-name') ? document.querySelector('#tier-name').textContent : ''`)
	if !strings.Contains(tier, "Mierder") {
		t.Errorf("a machine without a card: %q", tier)
	}
	if pg.eval(`document.querySelector('#no-release') ? 'yes' : ''`) != "" {
		t.Error("with a manifest there is no warning about the release")
	}
	pg.closable()
	pg.click("#btn-close")
	pg.waitFor("the closing message", `document.querySelector('#closed') ? 'yes' : ''`)
	select {
	case <-s.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("the server was not told")
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Error("closing at the first screen left a file")
	}
	if f.ran.Load() != 0 || f.finished.Load() != 0 {
		t.Error("nothing was installed")
	}
}

// A page that opens while an install runs (another tab, a reload) opens on that install, with the way to stop it; from any other screen the banner
// says it too, and cancelling from the page stops it and tells it was cancelled (and not that it failed).
func TestThePageSeesAndCancelsTheRunningInstallFromAnyScreen(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	deps := f.deps(t)
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		<-ctx.Done()
		return ctx.Err()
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
	body, _ := json.Marshal(Choices{Dir: f.dir, Features: []string{"pictures.sd15"}})
	req, _ := http.NewRequest("POST", strings.SplitN(url, "/?", 2)[0]+"/setup/api/install", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Setup-Token", s.Token())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("install: %d", resp.StatusCode)
	}
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the install that runs", `document.querySelector('#screen-install') && document.querySelector('[data-job-cancel]') ? 'yes' : ''`)

	// from another screen the banner is there, with the same way out
	pg.eval(`S.step = 1; render(); 'ok'`)
	pg.waitFor("the banner", `document.querySelector('#job-banner [data-job-cancel]') ? 'yes' : ''`)
	pg.eval(`S.step = 4; render(); 'ok'`)
	if pg.eval(`document.querySelector('#job-banner').hidden ? 'hidden' : 'shown'`) != "hidden" {
		t.Error("the install screen has its own button: no banner there")
	}

	// it asks in a dialog; going on with the install changes nothing
	pg.click("[data-job-cancel]")
	pg.waitFor("the dialog", `document.querySelector('#cancel-dialog [data-cd="keep"]') && document.querySelector('#cancel-dialog [data-cd="remove"]') ? 'yes' : ''`)
	pg.click(`#cancel-dialog [data-cd="back"]`)
	pg.waitFor("the button again", `!document.querySelector('#cancel-dialog') && document.querySelector('[data-job-cancel]') ? 'yes' : ''`)
	if s.Token() == "" || waitDone(s, 100*time.Millisecond) {
		t.Fatal("going on with the install does not end the setup")
	}
	pg.click("[data-job-cancel]")
	pg.waitFor("the dialog", `document.querySelector('#cancel-dialog') ? 'yes' : ''`)
	pg.click(`#cancel-dialog [data-cd="keep"]`)
	pg.waitFor("the closing state", `document.querySelector('#closed') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#failure') ? 'yes' : ''`) != "" {
		t.Error("a cancelled install is not shown as a failure")
	}
	if !waitDone(s, 3*time.Second) {
		t.Fatal("stopping the install ends the program")
	}
	waitJob(t, s, "cancelled")
}

func waitDone(s *Server, d time.Duration) bool {
	select {
	case <-s.Done():
		return true
	case <-time.After(d):
		return false
	}
}

func waitJob(t *testing.T, s *Server, want string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		s.mu.Lock()
		got := s.job.State
		s.mu.Unlock()
		if got == want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the install never reached %q", want)
}

// Exit at the top of a screen ends the program, and the page says it can be closed.
func TestExitAtTheTopEndsTheProgramInTheBrowser(t *testing.T) {
	f := &fakeEnv{}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the tier", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.eval(`S.step = 2; render(); 'ok'`) // not the first screen: Exit is on all of them
	pg.closable()
	pg.click("#btn-exit")
	pg.waitFor("the closed page", `document.querySelector('#closed') && document.body.innerText.includes(S.lang === 'es' ? 'cerrar esta pestaña' : 'close this tab') ? 'yes' : ''`)
	if !waitDone(s, 3*time.Second) {
		t.Fatal("the program was not told to end")
	}
}

// What an item is doing is said in words at every moment, and a bar does not go back to nothing: after the download is whole, unpacking is not "downloading"
// and has no percentage (its bar moves), and the whole install has its own bar.
func TestThePageSaysWhatEachItemIsDoingAndItsBarDoesNotGoBack(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, free: 500 * gb}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	deps := f.deps(t)
	release := make(chan struct{})
	deps.Run = func(ctx context.Context, p Plan, o Options) error {
		first := itemKey(p.Items[0])
		for i, it := range p.Items {
			if i > 0 {
				o.Progress(Progress{Item: itemKey(it), Phase: "waiting"})
			}
		}
		o.Progress(Progress{Item: first, Phase: PhaseDownload, Step: StepDownload, Done: 50 << 20, Total: 50 << 20, Rate: 10 << 20})
		o.Progress(Progress{Item: first, Phase: PhaseUnpack, Step: StepUnpack})
		<-release
		return nil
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
	body, _ := json.Marshal(Choices{Dir: f.dir, Features: []string{"pictures.sd15"}})
	req, _ := http.NewRequest("POST", strings.SplitN(url, "/?", 2)[0]+"/setup/api/install", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Setup-Token", s.Token())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	pg := launch(t)
	pg.navigate(url)
	pg.waitFor("the unpacking", `[...document.querySelectorAll('.step-row .doing')].some((e) => /Descomprimiendo/.test(e.textContent)) ? 'yes' : ''`)
	if got := pg.eval(`[...document.querySelectorAll('.step-row')].filter((r) => /Descomprimiendo/.test(r.textContent) && /descargando|Descargando/.test(r.textContent)).length`); got != "0" {
		t.Errorf("an item that unpacks does not say that it downloads: %s", got)
	}
	if pg.eval(`document.querySelector('.step-row .bar.indeterminate') ? 'yes' : ''`) != "yes" {
		t.Error("what has no figures moves instead of showing a percentage")
	}
	if pg.eval(`document.querySelector('.step-row .bar:not(.indeterminate) i[style*="width:0"]') && [...document.querySelectorAll('.step-row')].some((r) => /Descomprimiendo/.test(r.textContent) && r.querySelector('i[style*="width:0"]')) ? 'back' : 'ok'`) != "ok" {
		t.Error("the bar of the item that unpacks went back to nothing")
	}
	if pg.eval(`document.querySelector('#overall') ? 'yes' : ''`) != "yes" || pg.eval(`document.querySelector('#now') ? 'yes' : ''`) != "yes" {
		t.Error("the whole install has its bar and says what is being done now")
	}
	close(release)
}

// The page lets the person point to a folder of models they have: it says what it would not download and how long the rest takes.
func TestThePageUsesAFolderOfModelsThePersonHas(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	deps := f.deps(t)
	deps.Catalog = catalogModels()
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
	models := t.TempDir()
	var sd15 Model
	for _, m := range deps.Catalog {
		if m.ID == "sd-1-5" {
			sd15 = m
		}
	}
	file, err := os.Create(filepath.Join(models, sd15.Files[0].Name))
	if err != nil || file.Truncate(sd15.SizeBytes) != nil {
		t.Skip("no sparse files here")
	}
	file.Close()
	_ = os.WriteFile(filepath.Join(models, "my-own.safetensors"), []byte("x"), 0o644)

	pg := launch(t)
	pg.navigate(url + "&lang=es")
	pg.waitFor("the tier", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("how", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the folder box", `document.querySelector('#models-dir') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#local-saved') ? 'yes' : ''`) != "" {
		t.Error("without a folder nothing is said to be saved")
	}
	pg.eval(`(() => { const i = document.querySelector('#models-dir'); i.value = ` + jsString(models) + `; i.dispatchEvent(new Event('change', {bubbles: true})); return 'ok'; })()`)
	pg.waitFor("the savings", `document.querySelector('#local-saved') ? document.querySelector('#local-saved').textContent : ''`)
	if txt := pg.eval(`document.querySelector('#local-models').textContent`); !strings.Contains(txt, "Stable Diffusion 1.5") || !strings.Contains(txt, "my-own.safetensors") {
		t.Errorf("what it found and what it does not recognise: %q", txt)
	}
	if pg.eval(`document.querySelector('[data-local="sd-1-5"] .chip.yes') ? 'yes' : ''`) != "yes" {
		t.Error("the model of the plan that the folder has is marked as used")
	}
	// a folder inside the install is refused with its reason
	pg.eval(`(() => { const i = document.querySelector('#models-dir'); i.value = ` + jsString(f.dir) + `; i.dispatchEvent(new Event('change', {bubbles: true})); return 'ok'; })()`)
	pg.waitFor("the refusal", `document.querySelector('#local-error') ? 'yes' : ''`)
}

// In the container of the Proxmox script the install folder is small and the models are on a NAS: the page must not call it "does not fit" for the sum of
// both, and must say where the models go and how much room they have.
func TestThePageMeasuresTheInstallFolderOnlyWithTheProgramsWhenTheModelsAreOutside(t *testing.T) {
	shared := mustEval(t, t.TempDir())
	f := &fakeEnv{mach: nvidia8GB, free: 1 * gb, freeAt: map[string]uint64{shared: 800 * gb}}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	s, _ := newTestServer(t, f)
	if err := LinkSharedModels(f.dir, shared); err != nil {
		t.Fatal(err)
	}
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url + "&lang=en")
	pg.waitFor("the tier", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("how", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)
	pg.waitFor("the folder checked", `document.querySelector('#location-status .msg') ? 'yes' : ''`)
	if got := pg.eval(`document.querySelector('.loc-no-space') ? 'yes' : ''`); got != "" {
		t.Errorf("the page says it does not fit with the models on another disk: %s", pg.eval(`document.querySelector('#location-status').innerText`))
	}
	if pg.eval(`document.querySelector('#models-needed') ? 'yes' : ''`) != "yes" || !strings.Contains(pg.eval(`document.querySelector('#models-needed').textContent`), shared) {
		t.Errorf("it does not say where the models go: %q", pg.eval(`document.querySelector('#screen-what').innerText`))
	}
	if !strings.Contains(pg.eval(`document.querySelector('#location p.meta').textContent`), "Only the programs go here") {
		t.Errorf("the introduction of the folder: %q", pg.eval(`document.querySelector('#location p.meta').textContent`))
	}
	if pg.eval(`document.querySelector('#btn-install').disabled ? 'off' : 'on'`) != "on" {
		t.Errorf("the install button is off: %q", pg.eval(`document.querySelector('#screen-what').innerText`))
	}
	// the time of the download counts the models too, not only the programs that stay in the install folder
	want := pg.eval(`(() => { const p = S.plan; return gb(Math.max(0, p.needed_bytes - (p.local_bytes || 0))); })()`)
	onlyPrograms := pg.eval(`gb(S.plan.install_bytes)`)
	if want == onlyPrograms {
		t.Fatalf("the test does not tell the programs from the whole: both are %s", want)
	}
	if got := pg.eval(`document.querySelector('#time-estimate') ? document.querySelector('#time-estimate').textContent : ''`); !strings.Contains(got, want) {
		t.Errorf("the time estimate is not of the whole download (%s): %q", want, got)
	}
}

// The step after the machine never looks frozen: while the plan is made the page draws the blocks of what is coming and says what it is doing, and the plan is
// already being made from the first page (so the wait is only what is left of it).
func TestThePageShowsWhatItIsDoingWhileThePlanIsMade(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB, slow: 2 * time.Second}
	f.dir = filepath.Join(t.TempDir(), "veritmo")
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url + "&lang=en")
	pg.waitFor("the machine", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the how screen", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	// at once: the blocks and the line, not an empty page
	pg.waitFor("the stand-in", `document.querySelector('#screen-what[aria-busy=true] .bone') ? 'yes' : ''`)
	if got := pg.eval(`document.querySelector('#loading-status').textContent`); !strings.Contains(got, "card") {
		t.Errorf("it says what it is doing: %q", got)
	}
	if pg.eval(`document.querySelector('#btn-back') ? 'yes' : 'no'`) == "yes" && pg.eval(`document.querySelector('#screen-what [data-feature]') ? 'yes' : 'no'`) == "yes" {
		t.Error("the features are not there yet")
	}
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)
	if pg.eval(`document.querySelector('.bone') ? 'yes' : 'no'`) != "no" {
		t.Error("the stand-in is gone when the plan arrives")
	}
	if n := f.detected.Load(); n > 3 {
		t.Errorf("the machine is read a few times, not once per question: %d", n)
	}
}
