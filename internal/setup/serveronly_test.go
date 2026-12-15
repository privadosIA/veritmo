package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerOnly_TheStartScriptLeavesTheDashboardOutAndNothingElseChanges(t *testing.T) {
	for _, system := range []string{"linux", "macos", "windows"} {
		_, full := StartScript(system, "/v", "/bin/veritmo", false)
		_, only := StartScript(system, "/v", "/bin/veritmo", true)
		if strings.Contains(full, "--no-web") {
			t.Errorf("%s: a full install does not say --no-web: %s", system, full)
		}
		if got := strings.Replace(only, " --no-web", "", 1); got != full {
			t.Errorf("%s: the two scripts differ by more than the flag:\n%s\n%s", system, only, full)
		}
		if !strings.Contains(only, "serve --projects-dir projects --models-dir models --db .orchestrator") || !strings.Contains(only, "--no-web") {
			t.Errorf("%s: server only: %s", system, only)
		}
	}
}

func TestServerOnly_AnOldRecordReadsAsAFullInstallAndTheFlagIsKept(t *testing.T) {
	dir := t.TempDir()
	old := `{"version":1,"items":{}}`
	if err := os.WriteFile(filepath.Join(dir, RecordFile), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec, ok := LoadRecord(dir); !ok || rec.ServerOnly {
		t.Fatalf("a record from before is a full install: %+v %v", rec, ok)
	}
	rec, _ := LoadRecord(dir)
	rec.ServerOnly = true
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	if again, _ := LoadRecord(dir); !again.ServerOnly {
		t.Fatal("the flag is kept")
	}
	// the start script that is written follows the record
	if _, err := WriteNative(dir, "linux", "/bin/veritmo"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "start-veritmo.sh"))
	if !strings.Contains(string(raw), "--no-web") {
		t.Errorf("the script of a server-only install: %s", raw)
	}
}

func TestServerOnly_ThePlanCarriesTheChoiceAndARecordKeepsIt(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	s, h := newTestServer(t, f)
	ask := func(c Choices) Plan {
		var p Plan
		decode(t, call(h, s, "POST", "/setup/api/plan", c), &p)
		return p
	}
	if p := ask(Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}}); p.ServerOnly {
		t.Error("not chosen: not server only")
	}
	with, without := ask(Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}, ServerOnly: true}), ask(Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}})
	if !with.ServerOnly || len(with.Items) != len(without.Items) || with.NeededBytes != without.NeededBytes {
		t.Errorf("the choice changes the plan only by the flag: %v %d/%d items", with.ServerOnly, len(with.Items), len(without.Items))
	}
	// an install already made so stays so, whatever a later request says
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := Record{Version: 1, Items: map[string]RecordedItem{}, ServerOnly: true}
	if err := rec.save(f.dir); err != nil {
		t.Fatal(err)
	}
	if p := ask(Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}}); !p.ServerOnly {
		t.Error("the record decides")
	}
}

func TestServerOnly_TheRunWritesItInTheRecordAndALaterRunWithoutItKeepsIt(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"sd", "#!/bin/sh\necho sd\n", 0o755})
	s.set("/sd.tar.gz", arc)
	dir := t.TempDir()
	it := Item{Kind: "archive", ID: "sd", Variant: "cpu", URL: s.URL + "/sd.tar.gz", SHA256: sum256(arc), Dest: "bin"}
	_, progress := events()
	full := planOf(dir, it)
	if err := Run(context.Background(), full, Options{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := LoadRecord(dir); rec.ServerOnly {
		t.Fatal("a full install is not server only")
	}
	only := planOf(dir, it)
	only.ServerOnly = true
	if err := Run(context.Background(), only, Options{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := LoadRecord(dir); !rec.ServerOnly {
		t.Fatal("the record says server only")
	}
	if err := Run(context.Background(), full, Options{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := LoadRecord(dir); !rec.ServerOnly {
		t.Fatal("a later run does not clear it: only adding the dashboard does")
	}
}

func TestServerOnly_WhatOpensIsTheManagementPageAndAFullInstallStillOpensTheRoot(t *testing.T) {
	full := t.TempDir()
	if got := ProductAddress(full); got != "http://127.0.0.1:4666/" {
		t.Errorf("a folder with no record, or a full install, opens the root: %q", got)
	}
	only := t.TempDir()
	rec := Record{Version: 1, Items: map[string]RecordedItem{}, ServerOnly: true}
	if err := rec.save(only); err != nil {
		t.Fatal(err)
	}
	if got := ProductAddress(only); got != "http://127.0.0.1:4666/setup/" {
		t.Errorf("server only opens its management page: %q", got)
	}
	// the icon and `veritmo open` (OpenProduct) with a server that answers: the same address, and nothing is started
	serverAnswering(t)
	url, started, err := OpenProduct(context.Background(), only, "linux", "/does/not/exist")
	if err != nil || started || url != "http://127.0.0.1:4666/setup/" {
		t.Errorf("server only, answering: %q %v %v", url, started, err)
	}
	rec.ServerOnly = false
	if err := rec.save(only); err != nil {
		t.Fatal(err)
	}
	if url, _, err := OpenProduct(context.Background(), only, "linux", "/does/not/exist"); err != nil || url != "http://127.0.0.1:4666/" {
		t.Errorf("a full install, answering: %q %v", url, err)
	}
}

func TestServerOnly_TheFinishAnswersTheManagementPageAddressInTheWhereBlock(t *testing.T) {
	dir := t.TempDir()
	rec := Record{Version: 1, Items: map[string]RecordedItem{}, ServerOnly: true}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	if w := whereIs(dir); w.URL != "http://127.0.0.1:4666/setup/" {
		t.Errorf("where it is: %q", w.URL)
	}
}

func TestServerOnly_TheProgressOfAnInstallSaysSoAndAFullOneDoesNot(t *testing.T) {
	for _, only := range []bool{false, true} {
		f := &fakeEnv{mach: nvidia8GB}
		s, h := newTestServer(t, f)
		if w := call(h, s, "POST", "/setup/api/install", Choices{Mode: ModeNative, Dir: f.dir, Features: []string{"pictures.sd15"}, ServerOnly: only}); w.Code != 202 && w.Code != 200 {
			t.Fatalf("install: %d %s", w.Code, w.Body)
		}
		p := waitState(t, h, s, "done")
		got, _ := p["server_only"].(bool)
		if got != only {
			t.Errorf("server_only = %v, want %v", got, only)
		}
	}
}

func TestServerOnly_UnattendedSaysItAndAFullInstallSaysNothing(t *testing.T) {
	f := &fakeEnv{mach: nvidia8GB}
	f.dir = t.TempDir() + "/veritmo"
	out, code := unattended(t, f, UnattendedOptions{ServerOnly: true})
	if code != 0 {
		t.Fatalf("status %d:\n%s", code, out)
	}
	for _, want := range []string{"Server only: no dashboard.", "/api/openapi.json", "/setup/", "127.0.0.1:4666"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}

	g := &fakeEnv{mach: nvidia8GB}
	g.dir = t.TempDir() + "/veritmo"
	out, code = unattended(t, g, UnattendedOptions{})
	if code != 0 || strings.Contains(out, "Server only") || strings.Contains(out, "openapi.json") {
		t.Errorf("a full install says nothing of it (%d):\n%s", code, out)
	}
}
