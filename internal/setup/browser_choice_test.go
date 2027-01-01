package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The headless browser walks the part of the page this change adds (setup-choose-backend, group 4): the choice of device, the list of programs and
// libraries with their weights, and what happens when another device is chosen. Like the other browser tests it skips without a Chrome or Chromium.
func TestThePageOffersTheChoiceOfDeviceAndTheListOfPrograms(t *testing.T) {
	f := &fakeEnv{mach: nvidiaVulkan()}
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
	pg.click("#btn-continue")
	pg.waitFor("the how screen", `document.querySelector('#screen-how') ? 'yes' : ''`)
	pg.click("#btn-continue")
	pg.waitFor("the features", `document.querySelectorAll('[data-feature]').length > 5 ? 'yes' : ''`)

	// the choice: automatic selected, Vulkan on the card (experimental) and CPU only
	if n := pg.eval(`document.querySelectorAll('input[name=device]').length`); n != "3" {
		t.Fatalf("the choice of device has %s options, want 3: %s", n, pg.eval(`document.querySelector('#device') ? document.querySelector('#device').innerText : 'no panel'`))
	}
	if pg.eval(`document.querySelector('input[name=device][value=auto]').checked`) != "true" {
		t.Error("automatic is selected by default")
	}
	panel := pg.eval(`document.querySelector('#device').innerText`)
	for _, want := range []string{"Automático", "CUDA", "Vulkan", "experimental", "Solo la CPU", "RTX 4070"} {
		if !strings.Contains(panel, want) {
			t.Errorf("the choice says %q: %s", want, panel)
		}
	}
	if w := pg.eval(`document.querySelector('[data-device-weight="auto"]').textContent`); !strings.Contains(w, "GB") && !strings.Contains(w, "MB") {
		t.Errorf("each option says what its programs weigh: %q", w)
	}

	// the list of programs: sd with the backend of the card, its weight, where it comes from, and the totals
	pg.waitFor("the programs", `document.querySelector('[data-program="sd/cuda"]') ? 'yes' : ''`)
	if row := pg.eval(`document.querySelector('[data-program="sd/cuda"]').textContent`); !strings.Contains(row, "Programa de imágenes") || !strings.Contains(row, "cuda") || !strings.Contains(row, "MB") {
		t.Errorf("a line of the list: %q", row)
	}
	if total := pg.eval(`document.querySelector('#programs-total').textContent`); !strings.Contains(total, "Descarga") || !strings.Contains(total, "Programas y librerías") {
		t.Errorf("the totals: %q", total)
	}
	if pg.eval(`document.querySelector('[data-program="sd/cpu"]') ? 'yes' : ''`) != "" {
		t.Error("only the variant of the device is listed")
	}

	// a feature says the backend it uses
	if got := pg.eval(`document.querySelector('[data-feature="pictures.sd15"]').closest('label').innerText`); !strings.Contains(got, "CUDA") {
		t.Errorf("the line of a feature says where it runs: %q", got)
	}

	// choosing CPU only: the list changes to the CPU archives and nothing is written
	pg.eval(`document.querySelector('input[name=device][value=cpu]').click()`)
	pg.waitFor("the CPU archives", `document.querySelector('[data-program="sd/cpu"]') && !document.querySelector('[data-program="sd/cuda"]') ? 'yes' : ''`)
	if got := pg.eval(`document.querySelector('[data-feature="pictures.sd15"]').closest('label').innerText`); !strings.Contains(got, "CPU") {
		t.Errorf("the feature follows the device: %q", got)
	}
	if pg.eval(`document.querySelector('input[name=device][value=cpu]').checked`) != "true" {
		t.Error("the choice stays selected")
	}
	if _, err := os.Stat(f.dir); err == nil {
		t.Fatal("choosing a device wrote the install folder")
	}
	if f.ran.Load() != 0 {
		t.Fatal("something ran")
	}
}

// The choice of installing the server only (change add-server-only-install, 1.2): unticked when the release carries a dashboard, ticked and explained
// when it does not, and the choice reaches the plan.
func TestThePageOffersServerOnlyAndTicksItWhenTheReleaseHasNoDashboard(t *testing.T) {
	for _, withDashboard := range []bool{true, false} {
		f := &fakeEnv{mach: nvidiaVulkan(), dashboard: withDashboard}
		f.dir = filepath.Join(t.TempDir(), "veritmo")
		s, _ := newTestServer(t, f)
		url, serve, shutdown, err := s.Listen(0)
		if err != nil {
			t.Fatal(err)
		}
		go serve()
		pg := launch(t)
		pg.navigate(url)
		pg.waitFor("the tier", `document.querySelector('#tier-name') ? 'yes' : ''`)
		pg.click("#btn-continue")
		pg.waitFor("the how screen", `document.querySelector('#screen-how') ? 'yes' : ''`)
		pg.click("#btn-continue")
		pg.waitFor("the choice", `document.querySelector('#server-only-box') ? 'yes' : ''`)
		checked := pg.eval(`document.querySelector('#server-only-box').checked`)
		note := pg.eval(`document.querySelector('#server-only-note') ? document.querySelector('#server-only-note').textContent : ''`)
		if withDashboard && (checked != "false" || note != "") {
			t.Errorf("a release with a dashboard: unticked and no note, got %s %q", checked, note)
		}
		if !withDashboard && (checked != "true" || !strings.Contains(note, "no trae panel")) {
			t.Errorf("a release without one: ticked and explained, got %s %q", checked, note)
		}
		// ticking it (or unticking it) is the choice the plan gets, and nothing is written
		pg.eval(`document.querySelector('#server-only-box').click()`)
		want := map[bool]string{true: "true", false: "false"}[withDashboard]
		pg.waitFor("the plan follows", `(document.querySelector('#server-only-box') && String(document.querySelector('#server-only-box').checked) === '`+want+`') ? 'yes' : ''`)
		if _, err := os.Stat(f.dir); err == nil {
			t.Fatal("choosing wrote the install folder")
		}
		shutdown(context.Background())
	}
}
