package setup

import (
	"context"
	"strings"
	"testing"
)

// From the management screen "Add features" opens the wizard, and the wizard has a way back to what is installed (it had none: only Continue). Each installed
// item unfolds into its files, with their size.
func TestTheWizardOpenedFromWhatIsInstalledCanGoBackToIt(t *testing.T) {
	files := map[string]string{"bin/sd": "x", "models/m.gguf": "x", "models/n.gguf": "x"}
	items := map[string][]string{"archive/sd/cuda": {"bin/sd"}, "model/m": {"models/m.gguf", "models/n.gguf"}}
	dir := installFolder(t, files, items)
	f := &fakeEnv{mach: nvidia8GB, dir: dir}
	s, err := New(f.deps(t))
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
	pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)

	if n := pg.eval(`document.querySelectorAll('[data-item="model/m"] details.files .file-row').length`); n != "2" {
		t.Errorf("an item with files unfolds into each of them: %s", n)
	}
	if o := pg.eval(`String(document.querySelector('[data-item="model/m"] details.files').open)`); o != "false" {
		t.Errorf("the files start folded: %s", o)
	}
	pg.click(`[data-item="model/m"] details.files summary`)
	if o := pg.eval(`String(document.querySelector('[data-item="model/m"] details.files').open)`); o != "true" {
		t.Errorf("and open with a click: %s", o)
	}

	pg.click("#btn-add")
	pg.waitFor("the first screen of the wizard", `document.querySelector('#btn-continue') ? 'yes' : ''`)
	if pg.eval(`document.querySelector('#btn-manage') ? 'yes' : ''`) != "yes" {
		t.Fatal("the first screen has a way back to what is installed")
	}
	if txt := pg.eval(`document.querySelector('#btn-manage').innerText`); !strings.Contains(txt, "instalado") {
		t.Errorf("it says where it goes: %q", txt)
	}
	pg.click("#btn-manage")
	pg.waitFor("the manage screen again", `document.querySelector('#screen-manage') ? 'yes' : ''`)
}
