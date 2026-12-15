package capability_test

import (
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
)

// lowTable is the real table with a row that does not fit an 8 GB card as it is (11 GB) but does in the low-VRAM mode, as if it had been measured.
func lowTable(t *testing.T, low, ram int) capability.Table {
	t.Helper()
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	for i := range table {
		if table[i].ID == "video.wan22-a14b-q4" {
			table[i].VRAMLowModeMB, table[i].RAMLowModeMB = mb(low), ram
		}
	}
	return table
}

func verdictOf(table capability.Table, m machine.Machine, id string) capability.Verdict {
	gpu, _ := capability.Resolve(m, "auto")
	for _, v := range capability.Evaluate(table, m, gpu) {
		if v.ID == id {
			return v
		}
	}
	return capability.Verdict{}
}

func TestARowThatFitsOnlyInTheLowModeIsASlowYes(t *testing.T) {
	const id = "video.wan22-a14b-q4"
	eight := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(8192)}}
	// without the measured figures of the mode it does not fit, as today
	if v := verdictOf(lowTable(t, 7000, 20000), eight, id); v.Verdict != capability.YesSlow && v.Verdict != capability.TightSlow {
		t.Fatalf("with the figures: %s (%s)", v.Verdict, v.Reason.EN)
	}
	table, _ := capability.Load()
	if v := verdictOf(table, eight, id); v.Verdict != capability.No {
		t.Errorf("without the figures of the mode: %s", v.Verdict)
	}
	// a plain slow yes has room to spare; one that only just fits is tight-slow
	if v := verdictOf(lowTable(t, 5000, 20000), eight, id); v.Verdict != capability.YesSlow {
		t.Errorf("5 GB in the mode on an 8 GB card: %s", v.Verdict)
	}
	v := verdictOf(lowTable(t, 7500, 20000), eight, id)
	if v.Verdict != capability.TightSlow {
		t.Errorf("7.3 GB in the mode on an 8 GB card: %s", v.Verdict)
	}
	for _, want := range []string{"RAM", "slower"} {
		if !strings.Contains(v.Reason.EN, want) {
			t.Errorf("the English reason lacks %q: %s", want, v.Reason.EN)
		}
	}
	for _, want := range []string{"RAM", "más lento"} {
		if !strings.Contains(v.Reason.ES, want) {
			t.Errorf("the Spanish reason lacks %q: %s", want, v.Reason.ES)
		}
	}
}

func TestTheLowModeNeedsTheRAMAndACardWithItsOwnMemory(t *testing.T) {
	const id = "video.wan22-a14b-q4"
	table := lowTable(t, 6000, 20000)
	// 20 GB of RAM for the mode and 4 GB kept: 24 GB are needed
	if v := verdictOf(table, machine.Machine{RAMMB: 16384, GPUs: []machine.GPU{nvidia(8192)}}, id); v.Verdict != capability.No {
		t.Errorf("16 GB of RAM: %s", v.Verdict)
	}
	if v := verdictOf(table, machine.Machine{RAMMB: 24576, GPUs: []machine.GPU{nvidia(8192)}}, id); v.Verdict != capability.YesSlow {
		t.Errorf("24 GB of RAM: %s", v.Verdict)
	}
	// the memory of the machine is not known: nothing is claimed
	if v := verdictOf(table, machine.Machine{GPUs: []machine.GPU{nvidia(8192)}}, id); v.Verdict == capability.YesSlow || v.Verdict == capability.TightSlow {
		t.Errorf("unknown RAM: %s", v.Verdict)
	}
	// an Apple card shares the memory: there is nothing to offload to
	apple := machine.GPU{Vendor: machine.VendorApple, Name: "Apple", VRAMMB: mb(6144), Unified: true, Backend: machine.BackendMetal}
	if v := verdictOf(table, machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{apple}}, id); v.Verdict == capability.YesSlow || v.Verdict == capability.TightSlow {
		t.Errorf("unified memory: %s", v.Verdict)
	}
	// a card that holds the row as it is keeps the plain verdict
	if v := verdictOf(table, machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(24576)}}, id); v.Verdict != capability.Yes {
		t.Errorf("24 GB card: %s", v.Verdict)
	}
}

func TestSlowRowsCountForTheTierAndAreListedApart(t *testing.T) {
	table := lowTable(t, 6000, 20000)
	m := machine.Machine{RAMMB: 32768, GPUs: []machine.GPU{nvidia(8192)}}
	rep, err := capability.BuildReport(table, m, "auto")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Tier.Slow == nil || !strings.Contains(rep.Tier.Slow.EN, "Slower") || !strings.Contains(rep.Tier.Slow.ES, "más lento") {
		t.Errorf("the slow rows are listed apart: %+v", rep.Tier.Slow)
	}
	plain, _ := capability.Load()
	rep0, _ := capability.BuildReport(plain, m, "auto")
	if rep0.Tier.Slow != nil {
		t.Errorf("a machine with nothing slow lists nothing: %+v", rep0.Tier.Slow)
	}
}
