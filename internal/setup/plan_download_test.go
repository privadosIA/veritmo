package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/machine"
)

// What is installed already is not downloaded and takes no more room: the plan counts only what is left, and the time of the install is measured with what is downloaded.
func TestPlan_WhatIsInstalledAlreadyIsNeitherCountedNorDownloaded(t *testing.T) {
	dir := t.TempDir()
	in := inputs(t, nvidia8GB, 500*gb)
	fresh := NewPlan(in, Choices{Dir: dir, Features: []string{"pictures.sd15"}})
	var program *Item
	for i := range fresh.Items {
		if fresh.Items[i].Kind != "model" && fresh.Items[i].Size > 0 && !fresh.Items[i].Bundled {
			program = &fresh.Items[i]
			break
		}
	}
	if program == nil || fresh.DownloadBytes <= 0 || fresh.DownloadBytes != fresh.NeededBytes {
		t.Fatalf("a fresh plan downloads what it needs: download %d needed %d program %+v", fresh.DownloadBytes, fresh.NeededBytes, program)
	}
	// the install has that program: recorded and with the state of this version
	rec := Record{Version: 1, Items: map[string]RecordedItem{itemKey(*program): {Features: program.Features}}}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	st := loadState(dir)
	st.Items[itemKey(*program)] = stateItem{Fingerprint: fingerprint(*program)}
	if err := st.save(dir); err != nil {
		t.Fatal(err)
	}
	p := NewPlan(in, Choices{Dir: dir, Features: []string{"pictures.sd15"}})
	if got := item(p, program.ID); got == nil || !got.Installed {
		t.Fatalf("the program of the install is marked: %+v", got)
	}
	if p.NeededBytes != fresh.NeededBytes-program.Size || p.DownloadBytes != fresh.DownloadBytes-program.Size {
		t.Errorf("without that program: needed %d (was %d) download %d (was %d), it weighs %d", p.NeededBytes, fresh.NeededBytes, p.DownloadBytes, fresh.DownloadBytes, program.Size)
	}
	if p.ProgramDownloadBytes != fresh.ProgramDownloadBytes-program.Size || p.ProgramBytes != fresh.ProgramBytes {
		t.Errorf("the programs still list all they are, and download only what is missing: %d of %d", p.ProgramDownloadBytes, p.ProgramBytes)
	}
	// another version of the program is not what is installed: it comes again
	st.Items[itemKey(*program)] = stateItem{Fingerprint: "another version"}
	if err := st.save(dir); err != nil {
		t.Fatal(err)
	}
	if again := NewPlan(in, Choices{Dir: dir, Features: []string{"pictures.sd15"}}); again.NeededBytes != fresh.NeededBytes {
		t.Errorf("a different version is downloaded: needed %d, fresh %d", again.NeededBytes, fresh.NeededBytes)
	}
	_ = os.Remove(filepath.Join(dir, StateFile))
}

// A model whose RAM is advised, not measured, is tight on a machine with less, and the install page says so as the panel does (it said "does not fit").
func TestPlan_AnAdvisedRAMIsTightNotNoFit(t *testing.T) {
	big := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 20480, Cores: 16,
		GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 5090", VRAMMB: ip(32768), Backend: machine.BackendCUDA, Driver: "570.133.07"}}}
	var preselected bool
	verdictOf := func(advised bool) string {
		in := inputs(t, big, 500*gb)
		for i := range in.Catalog {
			if in.Catalog[i].ID == "video-ltx-2-3-distilled-q4" {
				in.Catalog[i].MinRAMAdvised = advised
			}
		}
		for _, f := range NewPlan(in, Choices{}).Features {
			if f.ID == "video.ltx23-q4" {
				if advised && !strings.Contains(f.Reason.EN, "recommended") {
					t.Errorf("the reason says it is advised, not measured: %q", f.Reason.EN)
				}
				preselected = f.Preselected
				return f.Verdict
			}
		}
		t.Fatal("no LTX row")
		return ""
	}
	if got := verdictOf(false); got != "no" {
		t.Fatalf("a measured RAM stays a no on 20 GB: %q", got)
	}
	if got := verdictOf(false); got != "no" || preselected {
		t.Fatalf("a measured RAM stays a no: %q %v", got, preselected)
	}
	if got := verdictOf(true); got != "tight" {
		t.Errorf("an advised RAM is tight: %q", got)
	}
	if preselected {
		t.Error("tight only for the advised RAM is not chosen at first: the person marks it")
	}
	// a row that is tight for another reason is still chosen at first
	if f := featureOf(NewPlan(inputs(t, nvidia8GB, 500*gb), Choices{}), "pictures.sd15"); f == nil || !f.Preselected {
		t.Errorf("a feature that fits is chosen at first: %+v", f)
	}
}

func featureOf(p Plan, id string) *Feature {
	for i := range p.Features {
		if p.Features[i].ID == id {
			return &p.Features[i]
		}
	}
	return nil
}
