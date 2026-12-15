package setup

import (
	"testing"
	"time"
)

func TestEstimateAddsWhatIsLeftOfEveryItem(t *testing.T) {
	a := Item{Kind: "archive", ID: "a", Variant: "cpu", Size: 100 << 20}
	b := Item{Kind: "archive", ID: "b", Variant: "cpu", Size: 300 << 20}
	c := Item{Kind: "archive", ID: "c", Variant: "cpu", Size: 50 << 20}
	d := Item{Kind: "archive", ID: "d", Variant: "cpu", Size: 10 << 20}
	p := &Plan{Items: []Item{a, b, c, d}}
	ev := map[string]Progress{
		itemKey(a): {Phase: PhaseDone},
		itemKey(b): {Phase: PhaseDownload, Done: 100 << 20, Total: 300 << 20}, // 200 MB to go
		itemKey(c): {Phase: "waiting"},                                        // all of it
		itemKey(d): {Phase: PhaseSkipped},
	}
	e := estimate(p, ev, float64(25<<20), 30*time.Second) // 25 MB/s
	if want := int64(250 << 20); e.RemainingBytes != want {
		t.Errorf("remaining = %d, want %d", e.RemainingBytes, want)
	}
	if e.Seconds != 10 || e.Rate != 25<<20 || e.Approximate {
		t.Errorf("%+v", e)
	}
}

func TestEstimateSaysNothingUntilThereIsAMeasure(t *testing.T) {
	it := Item{Kind: "archive", ID: "a", Variant: "cpu", Size: 1 << 30}
	p := &Plan{Items: []Item{it}}
	ev := map[string]Progress{itemKey(it): {Phase: PhaseDownload, Done: 1 << 20, Total: 1 << 30}}
	if e := estimate(p, ev, 0, time.Minute); e.Seconds != 0 || e.RemainingBytes == 0 {
		t.Errorf("no speed yet: the bytes are known, the time is not: %+v", e)
	}
	if e := estimate(p, ev, 10<<20, 2*time.Second); e.Seconds != 0 {
		t.Errorf("the first seconds of a run are not a measure: %+v", e)
	}
	if e := estimate(p, ev, 10<<20, 6*time.Second); e.Seconds == 0 {
		t.Errorf("after a few seconds it is: %+v", e)
	}
	if e := estimate(nil, nil, 10, time.Minute); e != (Estimate{}) {
		t.Errorf("no plan: %+v", e)
	}
}

func TestEstimateSaysWhenAnItemHasNoKnownSize(t *testing.T) {
	p := &Plan{Items: []Item{{Kind: "nuget", ID: "libtorch", Variant: "cpu"}, {Kind: "archive", ID: "a", Variant: "cpu", Size: 10 << 20}}}
	e := estimate(p, map[string]Progress{}, float64(1<<20), time.Minute)
	if !e.Approximate || e.RemainingBytes != 10<<20 {
		t.Errorf("there is more than the figure: %+v", e)
	}
}

func TestEstimateCountsNothingForWhatIsBeingCheckedOrUnpacked(t *testing.T) {
	it := Item{Kind: "archive", ID: "a", Variant: "cpu", Size: 100 << 20}
	p := &Plan{Items: []Item{it}}
	for _, ph := range []string{PhaseVerify, PhaseUnpack, PhaseFailed} {
		if e := estimate(p, map[string]Progress{itemKey(it): {Phase: ph}}, 1<<20, time.Minute); e.RemainingBytes != 0 || e.Seconds != 0 {
			t.Errorf("%s: %+v", ph, e)
		}
	}
}

// The whole install has its own measure: what came in of what is to be downloaded, and how many items are finished. What the release archive carries
// is copied and does not count; an item already installed does not count either; one whose file is whole counts all of it while it is checked or unpacked.
func TestEstimateMeasuresTheWholeInstall(t *testing.T) {
	a := Item{Kind: "archive", ID: "a", Variant: "cpu", Size: 100 << 20}
	b := Item{Kind: "model", ID: "b", Size: 300 << 20}
	c := Item{Kind: "archive", ID: "c", Variant: "cpu", Size: 50 << 20}
	d := Item{Kind: "archive", ID: "d", Variant: "cpu", Size: 10 << 20}
	e := Item{Kind: "archive", ID: "e", Variant: "cpu", Size: 70 << 20, Bundled: true}
	f := Item{Kind: "archive", ID: "f", Variant: "cpu", Size: 40 << 20}
	p := &Plan{Items: []Item{a, b, c, d, e, f}}
	ev := map[string]Progress{
		itemKey(a): {Phase: PhaseDone},
		itemKey(b): {Phase: PhaseDownload, Done: 100 << 20, Total: 300 << 20},
		itemKey(c): {Phase: PhaseUnpack, Step: StepUnpack}, // the file is whole: all of it came in
		itemKey(d): {Phase: PhaseSkipped},
		itemKey(e): {Phase: PhaseVerify, Step: StepCopyBundled},
		// f has not started
	}
	got := estimate(p, ev, 0, 0)
	if want := int64((100 + 300 + 50 + 40) << 20); got.TotalBytes != want {
		t.Errorf("total = %d, want %d (the bundled and the skipped are not downloads)", got.TotalBytes, want)
	}
	if want := int64((100 + 100 + 50) << 20); got.DownloadedBytes != want {
		t.Errorf("downloaded = %d, want %d", got.DownloadedBytes, want)
	}
	if got.ItemsDone != 2 || got.ItemsTotal != 6 {
		t.Errorf("items: %d of %d", got.ItemsDone, got.ItemsTotal)
	}
	if want := int64((200 + 40) << 20); got.RemainingBytes != want {
		t.Errorf("remaining = %d, want %d: what the archive carries is not left to download", got.RemainingBytes, want)
	}
}
