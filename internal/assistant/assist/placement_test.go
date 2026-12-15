package assist

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/sched"
)

// pinned is a model of another program that Ollama keeps for ever.
func pinned(name string, vram int64) map[string]any {
	return map[string]any{"name": name, "model": name, "size": vram, "size_vram": vram, "expires_at": time.Now().AddDate(10, 0, 0).Format(time.RFC3339)}
}

func placedAssistant(t *testing.T, f *fakeOllama) *Assistant {
	a := setup(t, f)
	a.Device, a.FreeVRAM, a.BusyGrace = DeviceGPU, func() (int64, error) { return 28 * sched.GiB, nil }, -1
	a.Lease = sched.NewLease()
	return a
}

func TestTheNoticeSaysWhereTheModelLandedWhenItIsNotWhereItWasMeant(t *testing.T) {
	for name, tc := range map[string]struct {
		vram   int64
		placed string
		notice string
	}{
		"on the GPUs: nothing to say": {6 << 30, PlacedGPU, ""},
		"split":                       {3 << 30, PlacedSplit, "part of it runs on the CPU"},
		"on the CPU":                  {0, PlacedCPU, "about 20 times slower"},
	} {
		a := placedAssistant(t, &fakeOllama{answer: "A woman reads.", vram: tc.vram})
		if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		r := a.Report(context.Background())
		if a.Placed != tc.placed || r.Placed != tc.placed || !strings.Contains(r.Notice, tc.notice) || (tc.notice == "") != (r.Notice == "") || r.Reload != (tc.notice != "") {
			t.Errorf("%s: placed %q, report %+v", name, a.Placed, r)
		}
	}
	// the CPU asked for is not a surprise: no notice
	a := setup(t, &fakeOllama{answer: "A woman reads."})
	a.Device = DeviceCPU
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil || a.Report(context.Background()).Notice != "" {
		t.Errorf("%v %+v", err, a.Report(context.Background()))
	}
}

func TestAModelOfAnotherProgramThatIsKeptForEverIsNamedAndNeverUnloadedOnItsOwn(t *testing.T) {
	f := &fakeOllama{answer: "x", models: []string{"qwen3:8b"}, modelSize: 17 * sched.GiB,
		others: []map[string]any{pinned("llama3:70b", 20<<30), {"name": "tiny:1b", "model": "tiny:1b", "size": 1 << 30, "size_vram": 1 << 30, "expires_at": time.Now().Add(4 * time.Minute).Format(time.RFC3339)}}}
	a := setup(t, f)
	a.Device, a.FreeVRAM, a.BusyGrace = DeviceGPU, func() (int64, error) { return 2 * sched.GiB, nil }, -1
	_, err := a.Run(context.Background(), TaskImage, "una mujer lee")
	var be *BusyError
	if !errors.Is(err, ErrGPUBusy) || !errors.As(err, &be) {
		t.Fatalf("%v", err)
	}
	if len(be.Pinned) != 1 || be.Pinned[0].Name != "llama3:70b" || !be.Pinned[0].Pinned || !strings.Contains(err.Error(), "llama3:70b") || strings.Contains(err.Error(), "tiny:1b") {
		t.Errorf("the pinned model is named, the one that leaves by itself is not: %v / %+v", err, be.Pinned)
	}
	if slices.Contains(f.unloaded, "llama3:70b") || slices.Contains(f.unloaded, "tiny:1b") || f.chatCount() != 0 {
		t.Errorf("a model of another program is not unloaded before the click: %v, %d chats", f.unloaded, f.chatCount())
	}
	r := a.Report(context.Background())
	if len(r.Pinned) != 1 || len(r.Loaded) != 3 {
		t.Errorf("%+v", r)
	}
}

func TestReloadFreesOnlyWhatIsNamedAndPutsTheModelOnTheGPUs(t *testing.T) {
	f := &fakeOllama{answer: "ok", vram: 6 << 30, models: []string{"qwen3:8b"}, modelSize: 5 * sched.GiB,
		others: []map[string]any{pinned("llama3:70b", 20<<30), pinned("other:7b", 4<<30)}}
	a := placedAssistant(t, f)
	// a name that is not loaded, or is the assistant's own, is refused and nothing is unloaded
	for _, bad := range []string{"nobody:1b", "qwen3:8b"} {
		if _, err := a.Reload(context.Background(), []string{bad}); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if len(f.unloaded) != 0 {
		t.Fatalf("%v", f.unloaded)
	}
	r, err := a.Reload(context.Background(), []string{"llama3:70b"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Placed != PlacedGPU || r.Notice != "" || r.Reload {
		t.Errorf("%+v", r)
	}
	if !slices.Contains(f.unloaded, "llama3:70b") || slices.Contains(f.unloaded, "other:7b") {
		t.Errorf("only the named model is freed: %v", f.unloaded)
	}
	if len(r.Pinned) != 1 || r.Pinned[0].Name != "other:7b" {
		t.Errorf("the other one is still there and still named: %+v", r.Pinned)
	}
	if !slices.Contains(f.unloaded, "qwen3:8b") || f.unloadCount() < 3 {
		t.Errorf("the model is dropped first and again when the turn ends: %v", f.unloaded)
	}
	if len(f.chats) != 1 || options(f)["num_gpu"] != nil {
		t.Errorf("one load request, on the GPUs: %v", f.chats)
	}
}

func TestReloadOnBusyGPUsSaysWhoHoldsThem(t *testing.T) {
	f := &fakeOllama{answer: "ok", models: []string{"qwen3:8b"}, modelSize: 17 * sched.GiB, others: []map[string]any{pinned("llama3:70b", 20<<30)}}
	a := setup(t, f)
	a.FreeVRAM, a.BusyGrace, a.Lease = func() (int64, error) { return 1 * sched.GiB, nil }, -1, sched.NewLease()
	_, err := a.Reload(context.Background(), nil)
	var be *BusyError
	if !errors.As(err, &be) || len(be.Pinned) != 1 {
		t.Fatalf("%v", err)
	}
}

func TestTheSpeedOfTheModelIsMeasured(t *testing.T) {
	f := &fakeOllama{answer: "A woman reads.", vram: 6 << 30, evalCount: 240, evalNs: 2e9}
	a := placedAssistant(t, f)
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil {
		t.Fatal(err)
	}
	if got := a.Report(context.Background()).TokensPerSecond; got < 119 || got > 121 {
		t.Errorf("%.1f tokens/s, want 120", got)
	}
}

func TestALargeModelIsMarkedSlowOnlyWhenTheDeviceIsTheCPU(t *testing.T) {
	f := &fakeOllama{models: []string{"small:8b", "big:27b"}, sizes: map[string]int64{"small:8b": 5 * sched.GiB, "big:27b": 17 * sched.GiB}}
	for device, want := range map[string]bool{"": true, DeviceCPU: true, DeviceAuto: false, DeviceGPU: false} {
		a := setup(t, f)
		a.Device = device
		got, err := a.ListModels(context.Background())
		if err != nil || len(got) != 2 {
			t.Fatalf("%v %v", err, got)
		}
		if got[0].SlowOnCPU || got[1].SlowOnCPU != want {
			t.Errorf("device %q: %+v, want the 27B model slow=%v and the 8B not", device, got, want)
		}
	}
}
