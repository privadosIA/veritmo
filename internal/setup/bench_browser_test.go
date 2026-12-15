package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"veritmo/internal/benchmark"
	"veritmo/internal/capability"
)

// The benchmark is an offer that has to be opened and started: opening it runs nothing, and what it says is what is true (nothing is sent, it can be cancelled).
func TestThePageOffersTheBenchmarkAndRunsItOnlyWhenStarted(t *testing.T) {
	files := map[string]string{"bin/sd": "x", "bin/ffmpeg": "x", "bin/ffprobe": "x", "bin/chrome-for-testing/chrome": "x", "models/v1-5-pruned-emaonly.safetensors": "x", "models/sd_xl_base_1.0.safetensors": "x"}
	items := map[string][]string{"archive/sd/metal": {"bin/sd"}}
	dir := installFolder(t, files, items)
	for rel := range files {
		if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var calls atomic.Int32
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	deps := f.deps(t)
	deps.Bench = func(d string) benchmark.Env {
		return benchmark.Env{Dir: d, Veritmo: "/x/veritmo", Run: quickRun(&calls)}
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

	pg.waitFor("the manage screen", `document.querySelector('#bench-offer') ? 'yes' : ''`)
	if o := pg.eval(`document.querySelector('#bench-offer').innerText`); !strings.Contains(o, "opcional") || !strings.Contains(o, "no se hace solo") {
		t.Errorf("the offer says it is optional and that it does not start by itself: %q", o)
	}
	pg.click("#btn-bench")
	pg.waitFor("the benchmark screen", `document.querySelector('#screen-bench') ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('[data-card]').length`); n != "4" {
		t.Errorf("the four tests are cards, also the one that cannot run here: %s", n)
	}
	if n := pg.eval(`document.querySelectorAll('[data-run-test]').length`); n != "3" {
		t.Errorf("each test that can run has its own Run button: %s", n)
	}
	if note := pg.eval(`document.querySelector('#bench-note').innerText`); !strings.Contains(note, "No se envía nada") || !strings.Contains(note, "cancelar") {
		t.Errorf("it says nothing is sent and that it can be cancelled: %q", note)
	}
	pg.waitFor("the time it would take", `document.querySelector('#bench-total') ? document.querySelector('#bench-total').innerText : ''`)
	if calls.Load() != 0 {
		t.Fatal("opening the screen ran something")
	}
	// the report cannot be exported until there is one of each
	if pg.eval(`String(document.querySelector('#btn-download').disabled)`) != "true" || pg.eval(`String(document.querySelector('#btn-copy').disabled)`) != "true" {
		t.Error("nothing to export yet")
	}

	// with two picture models installed the person chooses which one is measured; the test that has only one just says it
	if n := pg.eval(`document.querySelectorAll('select[data-engine="picture"] option').length`); n != "2" {
		t.Errorf("the picture test offers the two models that are installed: %s", n)
	}
	if n := pg.eval(`document.querySelectorAll('select[data-engine]').length`); n != "2" {
		t.Errorf("only where there is something to choose: %s", n)
	}
	before := pg.eval(`document.querySelector('#bench-total').innerText`)
	pg.eval(`(() => { const s = document.querySelector('select[data-engine="picture"]'); s.value = 'sdxl'; s.dispatchEvent(new Event('change')); })()`)
	if after := pg.eval(`document.querySelector('#bench-total').innerText`); after == before {
		t.Errorf("the total time follows the choice: %q", after)
	}

	// one test alone: the picture. The other stays waiting to be run and the report is still not exportable
	pg.click(`[data-run-test="picture"]`)
	pg.waitFor("the picture done", `document.querySelector('[data-card="picture"].done.ok') ? 'yes' : ''`)
	if calls.Load() != 1 {
		t.Errorf("only the picture ran: %d", calls.Load())
	}
	if r := pg.eval(`document.querySelector('[data-card="picture"]').innerText`); !strings.Contains(r, "Stable Diffusion XL") || !strings.Contains(r, "metal") {
		t.Errorf("the card says which model was chosen and the backend: %q", r)
	}
	if pg.eval(`document.querySelector('[data-card="motion"]').classList.contains('idle') ? 'yes' : ''`) != "yes" {
		t.Error("the clip has not run: it waits for its own button")
	}
	if st := pg.eval(`document.querySelector('#export-status').innerText`); !strings.Contains(st, "1/2") || !strings.Contains(st, "clip") {
		t.Errorf("it says what is missing to export: %q", st)
	}
	if pg.eval(`String(document.querySelector('#btn-download').disabled)`) != "true" {
		t.Error("with one of the two it is still not exportable")
	}
	if _, ok := benchmark.LatestReportPath(dir); ok {
		t.Error("nothing is written to reports/ before there is one of each")
	}

	// the other one: now there is one of each and the report can be exported
	pg.waitFor("the clip button ready", `document.querySelector('[data-run-test="motion"]') && !document.querySelector('[data-run-test="motion"]').disabled ? 'yes' : ''`)
	pg.click(`[data-run-test="motion"]`)
	pg.waitFor("the report ready", `document.querySelector('#btn-download') && !document.querySelector('#btn-download').disabled ? 'yes' : ''`)
	if calls.Load() != 2 {
		t.Errorf("the two programs ran once each: %d", calls.Load())
	}
	// "Send this report" only opens the form of the public repository (window.open is replaced to see where it goes): nothing is uploaded
	pg.eval(`window.__opened = ''; window.open = (u) => { window.__opened = u; return null; }; document.querySelector('#btn-send').click(); 'ok'`)
	if got := pg.eval(`window.__opened`); got != capability.MachineReportURL {
		t.Errorf("Send this report opens %q, want %q", got, capability.MachineReportURL)
	}
	if n := pg.eval(`document.querySelectorAll('[data-card].done.ok').length`); n != "2" {
		t.Errorf("each test that ran is a card marked done, with its time: %s", n)
	}
	if n := pg.eval(`document.querySelectorAll('#screen-bench .msg.bad').length`); n != "0" {
		t.Errorf("an empty error box is not shown when there is no error: %s", n)
	}
	// while it runs the page keeps the person company: a phrase per test that does not change every second, a bar that never says 100 before it is done
	if q := pg.eval(`quip('music', 0) !== '' && quip('music', 0) === quip('music', 5) && quip('music', 0) !== quip('music', 6) ? 'yes' : ''`); q != "yes" {
		t.Error("the phrase changes every six seconds, not at every repaint")
	}
	if p := pg.eval(`String(progressOf(500, 60)) + '/' + progressOf(30, 60)`); p != "95/50" {
		t.Errorf("progress by what the test is expected to last, never complete: %s", p)
	}
	// the screen is painted again only when something changed: a button painted again between pressing and releasing is a click that does not happen
	if same := pg.eval(`(() => { const a = {running: true, current: 'music', complete: false, results: [{id: 'picture', status: 'ok', seconds: 5}]}; return benchSig(a) === benchSig(JSON.parse(JSON.stringify(a))) && benchSig(a) !== benchSig({...a, current: 'motion'}) ? 'yes' : ''; })()`); same != "yes" {
		t.Error("the signature that decides the repaint changes only when a test starts or ends")
	}
	if n := pg.eval(`document.querySelector('#export-note').innerText`); !strings.Contains(n, "No incluye rutas") || !strings.Contains(n, "decides si lo compartes") {
		t.Errorf("it says what the report holds and that sharing it is the person's act: %q", n)
	}
	if _, ok := benchmark.LatestReportPath(dir); !ok {
		t.Error("the report is saved in the install folder")
	}
	// what the tests made can be seen (a link and a preview) and deleted, one by one or all together (the second one asks first)
	if n := pg.eval(`document.querySelectorAll('[data-output]').length`); n != "2" {
		t.Errorf("a card with something made has it to see: %s", n)
	}
	if h := pg.eval(`document.querySelector('a[data-view="picture.png"]').getAttribute('href')`); !strings.Contains(h, "/setup/api/benchmark/file?") || !strings.Contains(h, "name=picture.png") {
		t.Errorf("the link goes to the local API: %q", h)
	}
	pg.click(`[data-delete-test="picture"]`)
	pg.waitFor("the picture deleted", `document.querySelector('[data-card="picture"].idle') && document.querySelectorAll('[data-output]').length == 1 ? 'yes' : ''`)
	if pg.eval(`String(document.querySelector('#btn-download').disabled)`) != "true" {
		t.Error("without the picture there is no longer one of each: it is not exportable")
	}
	pg.click("#btn-delete-all")
	pg.waitFor("the confirmation", `document.querySelector('#btn-delete-all').innerText.indexOf('Confirmar') >= 0 ? 'yes' : ''`)
	if n := pg.eval(`document.querySelectorAll('[data-output]').length`); n != "1" {
		t.Errorf("the first press deletes nothing: %s", n)
	}
	pg.click("#btn-delete-all")
	pg.waitFor("everything deleted", `document.querySelectorAll('[data-output]').length == 0 && document.querySelectorAll('[data-card].done').length == 0 ? 'yes' : ''`)
	if _, ok := benchmark.LatestReportPath(dir); ok {
		t.Error("the reports are deleted with it")
	}
	pg.click("#btn-back")
	pg.waitFor("the manage screen again", `document.querySelector('#screen-manage') ? 'yes' : ''`)
}
