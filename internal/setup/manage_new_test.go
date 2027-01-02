package setup

import (
	"context"
	"path/filepath"
	"testing"

	"veritmo/internal/capability"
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
	got := newIDs(NewForMachine(rec, tb, big, nil))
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
	if g := newIDs(NewForMachine(recordWith(rec.Verdicts, "video.wan22-5b-q4"), tb, big, nil)); len(g) == 0 || hasID(g, "video.wan22-5b-q4") {
		t.Errorf("an installed feature is offered again: %v", g)
	}
	// still not fitting: the card is the old one
	if g := NewForMachine(rec, tb, machine.Machine{OS: "linux", RAMMB: 16384}, nil); len(g) != 0 && hasID(newIDs(g), "pictures.sdxl") {
		t.Errorf("nothing new on the same machine: %v", newIDs(g))
	}
	// no verdicts kept (a record of an older version): nothing to compare with
	if g := NewForMachine(recordWith(nil), tb, big, nil); g != nil {
		t.Errorf("a record with no verdicts: %v", newIDs(g))
	}
	// the card of the install is gone: no answer rather than a wrong one
	gone := recordWith(rec.Verdicts)
	gone.Device = "gpu:3"
	if g := NewForMachine(gone, tb, big, nil); g != nil {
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

// The management screen and the plan say the same of a model whose RAM is advised, not measured (LTX, MiniMax): with less RAM than advised it is «tight»
// in both, not a «no» in one and a «tight» in the other. Every row is compared, not only these two.
func TestTheManagementStateAndThePlanSayTheSameOfAnAdvisedRAM(t *testing.T) {
	// a card that is big enough and 20 GB of RAM: less than the table asks for LTX and MiniMax, which advise it
	m := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: 20480, Cores: 16,
		GPUs: []machine.GPU{{Vendor: machine.VendorNVIDIA, Name: "RTX 5090", VRAMMB: ip(32768), Backend: machine.BackendCUDA, Driver: "570.133.07"}}}
	in := inputs(t, m, 500*gb)
	advised := map[string]bool{}
	for _, id := range []string{"video.ltx23-q4", "video.minimax-h3-q4"} {
		r := capability.RowByID(in.Table, id)
		if r == nil {
			t.Fatalf("no row %s", id)
		}
		advised[r.Model] = true
	}
	for i := range in.Catalog {
		in.Catalog[i].MinRAMAdvised = advised[in.Catalog[i].ID]
	}
	plan := NewPlan(in, Choices{})
	// the install happened on a machine where nothing fitted: everything that fits now is new
	verdicts := map[string]string{}
	for _, r := range in.Table {
		verdicts[r.ID] = capability.No
	}
	fresh := NewForMachine(recordWith(verdicts), in.Table, m, in.Catalog)
	now := map[string]string{}
	for _, f := range fresh {
		now[f.ID] = f.Now
	}
	for _, id := range []string{"video.ltx23-q4", "video.minimax-h3-q4"} {
		if verdictIn(plan, id) != capability.Tight || now[id] != capability.Tight {
			t.Errorf("%s: the plan says %q and the management screen %q, both «tight»", id, verdictIn(plan, id), now[id])
		}
	}
	for _, f := range plan.Features {
		if fitsNow(f.Verdict) != (now[f.ID] != "") || (now[f.ID] != "" && now[f.ID] != f.Verdict) {
			t.Errorf("%s: the plan says %q and the management screen %q", f.ID, f.Verdict, now[f.ID])
		}
	}
	// a measured RAM stays a «no» in both
	for i := range in.Catalog {
		in.Catalog[i].MinRAMAdvised = false
	}
	if got := NewForMachine(recordWith(verdicts), in.Table, m, in.Catalog); hasID(newIDs(got), "video.ltx23-q4") || featureOf(NewPlan(in, Choices{}), "video.ltx23-q4").Verdict != capability.No {
		t.Errorf("a measured RAM is a no: %v", newIDs(got))
	}
}

func verdictIn(p Plan, id string) string {
	if f := featureOf(p, id); f != nil {
		return f.Verdict
	}
	return ""
}
