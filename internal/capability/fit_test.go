package capability

import (
	"testing"

	"veritmo/internal/platform/machine"
)

func card(mb int) machine.GPU {
	return machine.GPU{Vendor: machine.VendorNVIDIA, Name: "RTX", VRAMMB: &mb, Backend: machine.BackendCUDA}
}

func box(ramGB int, cards ...int) machine.Machine {
	m := machine.Machine{OS: "linux", Arch: "amd64", RAMMB: ramGB * 1024, Cores: 8}
	for _, c := range cards {
		m.GPUs = append(m.GPUs, card(c))
	}
	return m
}

func codes(f Fit) []string {
	var out []string
	for _, r := range f.Reasons {
		out = append(out, r.Code)
	}
	return out
}

func TestFit_SimulatedMachines(t *testing.T) {
	tb, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// the entries: what the catalog declares (VRAM MB, RAM GB) and the row that speaks for them
	h3 := Needs{VRAMMB: 14336, MinRAMGB: 24} // MiniMax H3
	sd15 := Needs{VRAMMB: 4685}              // SD 1.5
	kontext := Needs{VRAMMB: 8192, MinRAMGB: 16}
	for _, tc := range []struct {
		name   string
		needs  Needs
		model  string
		m      machine.Machine
		status string
		codes  []string
	}{
		{"6 GB card: sd 1.5 goes", sd15, "sd-1-5", box(16, 6144), FitReady, nil},
		{"8 GB card: sd 1.5 goes", sd15, "sd-1-5", box(16, 8192), FitReady, nil},
		{"6 GB card: kontext does not fit", kontext, "image-edit-flux-kontext-q4", box(32, 6144), FitUnfit, []string{ReasonNoVRAM}},
		{"12 GB card, 16 GB RAM: H3 lacks RAM and card", h3, "video-minimax-h3-fl2va-q4", box(16, 12288), FitUnfit, []string{ReasonNoRAM, ReasonNoVRAM}},
		{"16 GB card, 32 GB RAM: H3 is tight at most", h3, "video-minimax-h3-fl2va-q4", box(32, 16384), "", nil},
		{"two cards: the largest counts", kontext, "image-edit-flux-kontext-q4", box(32, 6144, 12288), FitReady, nil},
		{"no card: sd 1.5 runs on the processor, slowly", sd15, "sd-1-5", box(16), FitTight, []string{ReasonSlow}},
		{"no card: a model with no row has no card to fit", sd15, "", box(16), FitUnfit, []string{ReasonNoVRAM}},
		{"no card: video takes hours on the processor", Needs{VRAMMB: 6144}, "video-wan-2-2-ti2v-5b-q4", box(16), FitTight, []string{ReasonSlow}},
		{"container with 20 GB of RAM: 24 GB model lacks RAM", h3, "video-minimax-h3-fl2va-q4", box(20, 24576), FitUnfit, []string{ReasonNoRAM}},
		{"container with 20 GB of RAM: a 16 GB model goes", kontext, "image-edit-flux-kontext-q4", box(20, 12288), FitReady, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := Assess(tc.needs, RowOf(tb, tc.model), tc.m, tb)
			if tc.status != "" && f.Status != tc.status {
				t.Errorf("status %s, want %s: %+v", f.Status, tc.status, f)
			}
			if tc.codes != nil {
				got := codes(f)
				if len(got) < len(tc.codes) {
					t.Fatalf("reasons %v, want %v", got, tc.codes)
				}
				for i, c := range tc.codes {
					if got[i] != c {
						t.Errorf("reason %d is %s, want %s (%v)", i, got[i], c, got)
					}
				}
			}
			for _, r := range f.Reasons {
				if r.Text.ES == "" || r.Text.EN == "" {
					t.Errorf("a reason says nothing in both languages: %+v", r)
				}
			}
		})
	}
}

// what is tight says so with its reason, and the memory is the machine's TOTAL (nothing here reads what is free)
func TestFit_TightIsAWarningWithItsReason(t *testing.T) {
	tb, _ := Load()
	// SD 1.5 needs 4685 MB; a 5 GB card leaves less than the spare of a plain yes
	f := Assess(Needs{VRAMMB: 4685}, RowOf(tb, "sd-1-5"), box(16, 5120), tb)
	if f.Status != FitTight || !hasCode(f, ReasonTightVRAM) {
		t.Fatalf("a card that has it just: %+v", f)
	}
	for _, r := range f.Reasons {
		if r.Code == ReasonTightVRAM && r.Severity != SevWarn {
			t.Errorf("tight is a warning: %+v", r)
		}
	}
}

// nobody knows what a model of the person's own needs: it is never «ready»
func TestFit_AModelOutsideTheCatalogIsNeverReady(t *testing.T) {
	tb, _ := Load()
	for _, m := range []machine.Machine{box(64, 24576), box(8), box(16, 6144)} {
		f := Assess(Needs{}, nil, m, tb)
		if f.Status != FitUnknown || len(f.Reasons) != 1 || f.Reasons[0].Code != ReasonUnknown {
			t.Errorf("%+v", f)
		}
	}
	// a reason that blocks still shows, and the status stays unknown only while nothing blocks
	f := Merge(Assess(Needs{}, nil, box(8), tb), FitReason{Code: ReasonMissingFiles, Severity: SevBlocks, Text: Text{ES: "a", EN: "a"}})
	if f.Status != FitUnfit {
		t.Errorf("%+v", f)
	}
	f = Merge(Assess(Needs{}, nil, box(8), tb), FitReason{Code: ReasonLicence, Severity: SevWarn, Text: Text{ES: "a", EN: "a"}})
	if f.Status != FitUnknown {
		t.Errorf("%+v", f)
	}
}

func TestFit_ReasonsComeInReadingOrderAndTheLicenceNeverChangesTheStatus(t *testing.T) {
	tb, _ := Load()
	f := Assess(Needs{VRAMMB: 8192, MinRAMGB: 16}, nil, box(8, 4096), tb) // no RAM and no VRAM
	f = Merge(f,
		FitReason{Code: ReasonLicence, Severity: SevWarn, Text: Text{ES: "l", EN: "l"}},
		FitReason{Code: ReasonMissingFiles, Severity: SevBlocks, Text: Text{ES: "f", EN: "f"}},
		FitReason{Code: ReasonMissingProgram, Severity: SevBlocks, Text: Text{ES: "p", EN: "p"}})
	want := []string{ReasonMissingProgram, ReasonMissingFiles, ReasonNoRAM, ReasonNoVRAM, ReasonLicence}
	got := codes(f)
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("reason %d is %s, want %s (%v)", i, got[i], want[i], got)
		}
	}
	ready := Merge(Assess(Needs{VRAMMB: 4096}, nil, box(16, 8192), tb), FitReason{Code: ReasonLicence, Severity: SevWarn, Text: Text{ES: "l", EN: "l"}})
	if ready.Status != FitReady {
		t.Errorf("an unaccepted licence is a warning of its own, not a status: %+v", ready)
	}
}

func TestSummarize_TheLineAgreesInNumber(t *testing.T) {
	ready := Fit{Status: FitReady}
	got := Summarize([]SummaryItem{{ID: "a", Fit: ready}, {ID: "b", Fit: Fit{Status: FitUnfit}}}, 1)
	if got.Text.ES != "2 modelos: 1 listo, 1 no cabe. Y 1 archivo más que no es de ningún modelo del catálogo." || got.Text.EN != "2 models: 1 ready, 1 does not fit. And 1 more file that belongs to no model of the catalog." {
		t.Errorf("%+v", got.Text)
	}
	many := make([]SummaryItem, 0, 38)
	for i := 0; i < 25; i++ {
		many = append(many, SummaryItem{Fit: ready})
	}
	for i := 0; i < 6; i++ {
		many = append(many, SummaryItem{Fit: Fit{Status: FitTight}})
	}
	for i := 0; i < 4; i++ {
		many = append(many, SummaryItem{Fit: Fit{Status: FitUnfit, Reasons: []FitReason{{Code: ReasonMissingProgram}}}})
	}
	for i := 0; i < 3; i++ {
		many = append(many, SummaryItem{Fit: Fit{Status: FitUnfit}})
	}
	if s := Summarize(many, 0); s.Text.ES != "38 modelos: 25 listos, 6 justos, 4 necesitan otro programa, 3 no caben." {
		t.Errorf("%s", s.Text.ES)
	}
}

// a computer that is sold with 24 GB reports about 23.4: the model that asks for 24 must not come out as «does not work»; a container of 20 GB still lacks RAM.
func TestRAM_TheReserveOfTheSystemIsNotHeldAgainstTheMachine(t *testing.T) {
	need := Needs{MinRAMGB: 24}
	for _, tc := range []struct {
		name string
		mb   int
		want bool
	}{
		{"24 GB machine reporting 23.4", 23962, true},
		{"24 GB exact", 24576, true},
		{"32 GB", 32768, true},
		{"container of 20 GB", 20480, false},
		{"16 GB machine reporting 15.6", 15974, false},
		{"22 GB", 22528, false},
	} {
		if got := Fits(need, 0, RAMGB(tc.mb)); got != tc.want {
			t.Errorf("%s: fits=%v want %v", tc.name, got, tc.want)
		}
	}
	if !Fits(Needs{MinRAMGB: 16}, 0, RAMGB(15974)) || !Fits(Needs{MinRAMGB: 8}, 0, RAMGB(7987)) {
		t.Error("16 and 8 GB machines that report a little less still fit what asks for 16 and 8")
	}
	f := Assess(need, nil, machine.Machine{OS: "linux", RAMMB: 20480}, nil)
	if !hasCode(f, ReasonNoRAM) {
		t.Errorf("a container of 20 GB lacks RAM for 24: %+v", f)
	}
	if f := Assess(need, nil, machine.Machine{OS: "linux", RAMMB: 23962}, nil); hasCode(f, ReasonNoRAM) {
		t.Errorf("23.4 GB is a 24 GB machine: %+v", f)
	}
}
