package setup

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// 4d, on the page (one Chrome): with nothing to download the essentials say so, not «I do not know how much it weighs» (that is for a feature that is not there
// and has no size); and the last screen does not keep open what the page opened by itself while the work went on: the folds of the libraries (132 files, each
// «0 MB ✓») are folded, and a small file is said in KB.
func TestTheEssentialsWithNothingToDownloadSayItAndTheFinishedWorkFoldsItsFiles(t *testing.T) {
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
	pg.waitFor("the machine", `document.querySelector('#tier-name') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the how screen", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)

	// the essentials: the models are there and the program comes with the package (0 left to download)
	weight := func(mutate string) string {
		pg.eval(`(() => { const ess = S.plan.features.filter((f) => f.essential); ess.forEach((f) => { f.selected = true; f.installed = false; ` + mutate + ` }); whatScreen(); return 'ok'; })()`)
		return pg.eval(`document.querySelector('#essential-weight').textContent`)
	}
	if got := weight(`f.models_present = true; f.program_missing = true; f.remaining_bytes = 0;`); !strings.Contains(got, "nada que bajar") {
		t.Errorf("models there, the program in the package, nothing left to download: %q", got)
	}
	if got := weight(`f.models_present = false; f.program_missing = false; f.remaining_bytes = 0; f.size_bytes = 0;`); !strings.Contains(got, "no sé cuánto pesa") {
		t.Errorf("a feature that is not there and has no size in the catalog is still «not known»: %q", got)
	}

	// the last screen: a set of libraries with 132 small files
	pg.eval(`(() => {
		S.open = {};
		const files = Array.from({ length: 132 }, (_, i) => ({ name: 'lib' + i + '.js', done: 0, total: 2048 + i, state: 'waiting' }));
		window.__set = (phase, state) => { S.polled = { state: phase === 'done' ? 'done' : 'running', items: [{ item: 'file/libraries', phase, step: phase === 'done' ? 'done' : 'download', files: files.map((x) => Object.assign({}, x, { state })) }] }; installScreen(); };
		window.__set('download', 'downloading');
		return 'ok';
	})()`)
	pg.waitFor("the fold is open while it works", `document.querySelector('details.files') && document.querySelector('details.files').open ? 'yes' : ''`)
	pg.eval(`new Promise((r) => setTimeout(r, 300)).then(() => 'ok')`) // the toggle event of the page's own opening, if it were kept
	pg.eval(`(window.__set('done', 'done'), 'ok')`)
	if got := pg.eval(`document.querySelectorAll('details[data-group][open]').length`); got != "0" {
		t.Errorf("when the work ends nothing stays open that the person did not open: %s open", got)
	}
	if got := pg.eval(`document.querySelector('details.files .file-row .meta').textContent`); !strings.Contains(got, "2 KB") || strings.Contains(got, "0 MB") {
		t.Errorf("a small file is in KB: %q", got)
	}
	// what the person opens stays open
	pg.click(`details.files summary`)
	pg.eval(`new Promise((r) => setTimeout(r, 300)).then(() => 'ok')`)
	pg.eval(`(window.__set('done', 'done'), 'ok')`)
	if got := pg.eval(`String(document.querySelector('details.files').open)`); got != "true" {
		t.Errorf("a fold the person opened stays as they left it: %s", got)
	}
}
