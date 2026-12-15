package setup

import (
	"context"
	"path/filepath"
	"testing"

	"veritmo/internal/platform/machine"
)

func recordWith(verdicts map[string]string, installed ...string) Record {
	rec := Record{Version: 1, Items: map[string]RecordedItem{}, Verdicts: verdicts}
	if len(installed) > 0 {
		rec.Items["model/x/"] = RecordedItem{Features: installed}
	}
	return rec
}

func newIDs(list []NewFeature) []string {
	var out []string
	for _, f := range list {
		out = append(out, f.ID)
	}
	return out
}

// A machine that got a bigger card since the install is shown what fits now and did not then; what was installed, what already fitted, what does not fit still,
// and a record that kept no verdicts are not offered.
func TestTheManagementStatePointsOutWhatFitsNowAndDidNotBefore(t *testing.T) {
	tb := table(t)
	big := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 65536, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 4090", VRAMMB: ip(24564), Backend: machine.BackendCUDA}}}
	// at the install the machine had no card: the video and the SDXL pictures did not fit; Whisper did
	rec := recordWith(map[string]string{"video.wan22-5b-q4": "no", "pictures.sdxl": "no", "lyrics.whisper": "yes", "video.minimax-h3-q4": "no"})
	got := newIDs(NewForMachine(rec, tb, big))
	for _, want := range []string{"video.wan22-5b-q4", "pictures.sdxl"} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("%s fits the new card and did not before: %v", want, got)
		}
	}
	for _, g := range got {
		if g == "lyrics.whisper" {
			t.Error("Whisper already fitted: it is not new")
		}
	}
	// installed: not offered again
	if g := newIDs(NewForMachine(recordWith(rec.Verdicts, "video.wan22-5b-q4"), tb, big)); len(g) == 0 || hasID(g, "video.wan22-5b-q4") {
		t.Errorf("an installed feature is offered again: %v", g)
	}
	// still not fitting: the card is the old one
	if g := NewForMachine(rec, tb, machine.Machine{OS: "linux", RAMMB: 16384}); len(g) != 0 && hasID(newIDs(g), "pictures.sdxl") {
		t.Errorf("nothing new on the same machine: %v", newIDs(g))
	}
	// no verdicts kept (a record of an older version): nothing to compare with
	if g := NewForMachine(recordWith(nil), tb, big); g != nil {
		t.Errorf("a record with no verdicts: %v", newIDs(g))
	}
	// the card of the install is gone: no answer rather than a wrong one
	gone := recordWith(rec.Verdicts)
	gone.Device = "gpu:3"
	if g := NewForMachine(gone, tb, big); g != nil {
		t.Errorf("the card is not there: %v", newIDs(g))
	}
}

func hasID(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// GET /setup/api/manage carries it, evaluated with the machine of that moment.
func TestTheManageEndpointCarriesWhatIsNew(t *testing.T) {
	dir := installFolder(t, twoFiles, twoItems)
	rec, _ := LoadRecord(dir)
	rec.Verdicts = map[string]string{"pictures.sdxl": "no"}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	big := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 65536, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 4090", VRAMMB: ip(24564), Backend: machine.BackendCUDA}}}
	srv, h := newTestServer(t, &fakeEnv{dir: dir, free: 500 * gb, mach: big})
	var out ManageState
	decode(t, call(h, srv, "GET", "/setup/api/manage", nil), &out)
	if !hasID(newIDs(out.New), "pictures.sdxl") {
		t.Errorf("new = %v", newIDs(out.New))
	}
}

// An install keeps the verdict of every feature it saw, to compare with later.
func TestAnInstallKeepsTheVerdictsOfTheMachineItSaw(t *testing.T) {
	s := newServer(t)
	s.set("/m/model.bin", []byte("model bytes"))
	dir := filepath.Join(t.TempDir(), "veritmo")
	p := planOf(dir, Item{Kind: "model", ID: "m", Dest: "models", Files: []ModelFile{{Name: "model.bin", URL: s.URL + "/m/model.bin"}}})
	p.Features = []Feature{{ID: "pictures.sdxl", Verdict: "no"}, {ID: "lyrics.whisper", Verdict: "yes"}}
	if err := Run(context.Background(), p, Options{}); err != nil {
		t.Fatal(err)
	}
	rec, ok := LoadRecord(dir)
	if !ok || rec.Verdicts["pictures.sdxl"] != "no" || rec.Verdicts["lyrics.whisper"] != "yes" {
		t.Errorf("verdicts: %v %+v", ok, rec.Verdicts)
	}
}

// The plan of a folder that has an install says which features it has and which are new for the machine; a folder with none says nothing.
func TestThePlanOfAnInstalledFolderMarksWhatIsThereAndWhatIsNew(t *testing.T) {
	dir := installFolder(t, twoFiles, map[string][]string{"model/sd-1-5/": {"models/sd15.safetensors"}})
	rec, _ := LoadRecord(dir)
	it := rec.Items["model/sd-1-5/"]
	it.Features = []string{"pictures.sd15"}
	rec.Items["model/sd-1-5/"] = it
	rec.Verdicts = map[string]string{"pictures.sdxl": "no"}
	if err := rec.save(dir); err != nil {
		t.Fatal(err)
	}
	big := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 65536, GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 4090", VRAMMB: ip(24564), Backend: machine.BackendCUDA}}}
	srv, h := newTestServer(t, &fakeEnv{dir: dir, free: 500 * gb, mach: big})
	var p Plan
	decode(t, call(h, srv, "POST", "/setup/api/plan", Choices{Dir: dir}), &p)
	got := map[string]Feature{}
	for _, f := range p.Features {
		got[f.ID] = f
	}
	if !got["pictures.sd15"].Installed || got["pictures.sd15"].New {
		t.Errorf("sd15: %+v", got["pictures.sd15"])
	}
	if !got["pictures.sdxl"].New || got["pictures.sdxl"].Installed {
		t.Errorf("sdxl: %+v", got["pictures.sdxl"])
	}
	if got["lyrics.whisper"].Installed || got["lyrics.whisper"].New {
		t.Errorf("whisper: %+v", got["lyrics.whisper"])
	}
}
