package setup

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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

func launch(t *testing.T) *page {
	t.Helper()
	bin := findBrowser(t)
	prof := t.TempDir()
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
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		// the processes the browser started (the network service, the renderers) end a moment after it and may still write in its profile: take it out
		// again until it goes, so that the removal of the temporary folder does not find it busy
		for i := 0; i < 50; i++ {
			if os.RemoveAll(prof) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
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
	var p string
	select {
	case p = <-port:
	case <-time.After(20 * time.Second):
		t.Fatal("the browser did not say where DevTools listens")
	}
	// DevTools is announced before the first page is ready (more so in recent versions): wait for it, and ask for one if it never comes
	var targets []struct {
		Type string `json:"type"`
		WS   string `json:"webSocketDebuggerUrl"`
	}
	for i := 0; i < 50 && len(targets) == 0; i++ {
		resp, err := http.Get("http://127.0.0.1:" + p + "/json/list")
		if err != nil {
			t.Fatal(err)
		}
		var all []struct {
			Type string `json:"type"`
			WS   string `json:"webSocketDebuggerUrl"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&all)
		resp.Body.Close()
		for _, tg := range all {
			if tg.Type == "page" && tg.WS != "" {
				targets = append(targets, tg)
			}
		}
		if len(targets) == 0 {
			if i == 25 {
				req, _ := http.NewRequest(http.MethodPut, "http://127.0.0.1:"+p+"/json/new?about:blank", nil)
				if r, err := http.DefaultClient.Do(req); err == nil {
					r.Body.Close()
				}
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	for _, tg := range targets {
		if tg.Type == "page" && tg.WS != "" {
			// the context of Dial bounds the handshake only in some versions of the library and the life of the connection in others: it is not cancelled here
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			conn, _, err := websocket.Dial(ctx, tg.WS, nil)
			if err != nil {
				t.Fatal(err)
			}
			conn.SetReadLimit(8 << 20)
			t.Cleanup(func() { _ = conn.CloseNow() })
			return &page{t: t, conn: conn}
		}
	}
	t.Fatal("the browser has no page")
	return nil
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
	pg.waitFor("everything chosen", `document.querySelectorAll('[data-feature]:checked').length > 4 ? 'yes' : ''`)
	pg.click("#btn-essential-only")
	pg.waitFor("only the essentials", `document.querySelectorAll('[data-feature]:checked').length <= 4 ? 'yes' : ''`)
	if pg.eval(`document.querySelector('[data-feature="3d.stable-fast-3d"]').disabled`) != "true" {
		t.Error("Stable Fast 3D is selectable only after its acceptance")
	}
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

// Inside the desktop app the page asks the app for the system's dialogs and sends links to the system browser. Here the app is a stand-in that answers the
// messages the page posts (the real one is veritmo-desktop; its side is tested in desktop/internal/bridge).
func TestThePageInsideTheDesktopAppUsesTheAppForFoldersLinksAndFiles(t *testing.T) {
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
	pg.navigate(url + "&desktop=1&lang=en")
	pg.waitFor("the page", `typeof pickFolder === 'function' && document.querySelector('#app') ? 'yes' : ''`)
	if pg.eval(`inApp() ? 'yes' : 'no'`) != "no" {
		t.Fatal("without the host of the app the page is not inside the app, whatever the address says")
	}
	// the stand-in for the app's window host
	pg.eval(`window.__sent = [];
	  window.webkit = { messageHandlers: { external: { postMessage(raw) {
	    const m = JSON.parse(raw); window.__sent.push(m);
	    const answer = m.cmd === 'pickFolder' ? { path: '/picked/by/the/app' } : m.cmd === 'saveFile' ? { path: '/saved/r.json' } : { opened: true };
	    setTimeout(() => window.veritmoDesktopReply(m.id, answer), 5);
	  } } } }; 'ok'`)
	if pg.eval(`inApp() ? 'yes' : ''`) != "yes" {
		t.Fatal("with ?desktop=1 and the host of the app the page knows it is inside the app")
	}
	// the folder: the app's dialog, then the same treatment as a folder picked on the server
	pg.eval(`window.__r = null; pickFolder('/start', false).then((r) => { window.__r = r; }, (e) => { window.__r = { error: e.message }; }); 'ok'`)
	got := pg.waitFor("the folder", `window.__r ? JSON.stringify(window.__r) : ''`)
	if !strings.Contains(got, "/picked/by/the/app") {
		t.Errorf("the page goes on with the folder the app picked: %s", got)
	}
	if pg.eval(`JSON.stringify(window.__sent[0])`) != `{"v":1,"id":1,"cmd":"pickFolder","start":"/start"}` {
		t.Errorf("the page asked the app: %s", pg.eval(`JSON.stringify(window.__sent[0])`))
	}
	// links to other sites, and window.open, go to the system browser
	pg.eval(`const a = document.createElement('a'); a.id = 'ext'; a.href = 'https://github.com/x/issues/new'; a.target = '_blank'; a.textContent = 'x'; document.body.appendChild(a); a.click(); window.open('https://example.org/docs'); 'ok'`)
	pg.waitFor("the links", `window.__sent.filter((m) => m.cmd === 'openExternal').length === 2 ? 'yes' : ''`)
	if urls := pg.eval(`window.__sent.filter((m) => m.cmd === 'openExternal').map((m) => m.url).join(' ')`); urls != "https://github.com/x/issues/new https://example.org/docs" {
		t.Errorf("%s", urls)
	}
	if pg.eval(`location.href.startsWith('http://127.0.0.1') ? 'yes' : ''`) != "yes" {
		t.Error("the window never leaves the program's own page")
	}
}

// Outside the app, with no host, the page does what it always did.
func TestThePageOutsideTheDesktopAppDoesNotAskForAnything(t *testing.T) {
	f := &fakeEnv{}
	s, _ := newTestServer(t, f)
	url, serve, shutdown, err := s.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go serve()
	defer shutdown(context.Background())
	pg := launch(t)
	pg.navigate(url + "&desktop=1") // the address says it, but there is no host of an app behind it
	pg.waitFor("the page", `typeof pickFolder === 'function' ? 'yes' : ''`)
	if pg.eval(`inApp() ? 'yes' : 'no'`) != "no" {
		t.Error("no host, no app")
	}
}
