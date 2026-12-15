package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The management screen of an install that is the server only says so and, when the release carries a dashboard, adds it (change add-server-only-install, 2.3).
func TestTheManagementScreenOffersTheDashboardToAServerOnlyInstall(t *testing.T) {
	for _, withDashboard := range []bool{true, false} {
		dir := installFolder(t, map[string]string{"bin/sd": "x"}, map[string][]string{"archive/sd/cuda": {"bin/sd"}})
		rec, _ := LoadRecord(dir)
		rec.ServerOnly = true
		if err := rec.save(dir); err != nil {
			t.Fatal(err)
		}
		f := &fakeEnv{mach: nvidia8GB, dir: dir, dashboard: withDashboard}
		deps := f.deps(t)
		deps.AddDashboard = func(d string) error { return AddDashboard(d, "linux", "/opt/veritmo/veritmo") }
		s, err := New(deps)
		if err != nil {
			t.Fatal(err)
		}
		url, serve, shutdown, err := s.Listen(0)
		if err != nil {
			t.Fatal(err)
		}
		go serve()
		pg := launch(t)
		pg.navigate(url)
		pg.waitFor("the manage screen", `document.querySelector('#screen-manage') ? 'yes' : ''`)
		if txt := pg.eval(`document.querySelector('#server-only-manage') ? document.querySelector('#server-only-manage').innerText : ''`); !strings.Contains(txt, "solo el servidor") {
			t.Errorf("the screen says it is the server only: %q", txt)
		}
		has := pg.eval(`document.querySelector('#btn-add-dashboard') ? 'yes' : ''`) == "yes"
		if has != withDashboard {
			t.Fatalf("the offer to add the dashboard is there only when the release carries one: %v with %v", has, withDashboard)
		}
		if withDashboard {
			pg.click("#btn-add-dashboard")
			pg.waitFor("the dashboard is added", `document.querySelector('#dashboard-added') ? 'yes' : ''`)
			if again, _ := LoadRecord(dir); again.ServerOnly {
				t.Error("the record no longer says server only")
			}
			raw, err := os.ReadFile(filepath.Join(dir, "start-veritmo.sh"))
			if err != nil || strings.Contains(string(raw), "--no-web") {
				t.Errorf("the start script no longer leaves the dashboard out: %v %s", err, raw)
			}
			if pg.eval(`document.querySelector('#server-only-manage') ? 'yes' : ''`) != "" {
				t.Error("the note of server only is gone")
			}
		}
		shutdown(context.Background())
	}
}

func TestAddingTheDashboardIsRefusedWhenThereIsNothingToAdd(t *testing.T) {
	dir := installFolder(t, map[string]string{"bin/sd": "x"}, map[string][]string{"archive/sd/cuda": {"bin/sd"}})
	f := &fakeEnv{mach: nvidia8GB, dir: dir, dashboard: true}
	deps := f.deps(t)
	deps.AddDashboard = func(d string) error { return AddDashboard(d, "linux", "/x/veritmo") }
	s, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	if w := call(h, s, "POST", "/setup/api/manage/dashboard", map[string]string{"dir": dir}); w.Code != 409 {
		t.Errorf("a full install has nothing to add: %d %s", w.Code, w.Body)
	}
	if w := call(h, s, "POST", "/setup/api/manage/dashboard", map[string]string{"dir": t.TempDir()}); w.Code != 409 {
		t.Errorf("a folder with no install: %d", w.Code)
	}
}
