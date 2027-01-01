package assist

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/sched"
)

// A deploy that still sets the variable by its former name is heard.
func TestTheDeviceIsAskedAlsoByTheFormerNameOfItsVariable(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("VERITMO_ASSISTANT_DEVICE", "")
	t.Setenv("MO_ASSISTANT_DEVICE", DeviceCPU)
	if got := DeviceFromEnv(); got != DeviceCPU {
		t.Errorf("MO_ASSISTANT_DEVICE=cpu gives %q", got)
	}
}

func TestChooseDevice(t *testing.T) {
	free := func(gib int64) func() (int64, error) { return func() (int64, error) { return gib * sched.GiB, nil } }
	for _, tc := range []struct {
		name   string
		device string
		size   int64
		free   func() (int64, error)
		want   string
		busy   bool
	}{
		{"default is the CPU", "", 17 * sched.GiB, free(24), DeviceCPU, false},
		{"cpu asked", DeviceCPU, 17 * sched.GiB, free(24), DeviceCPU, false},
		{"auto, free GPUs, a 27B model", DeviceAuto, 17 * sched.GiB, free(28), DeviceGPU, false},
		{"auto, busy GPUs, a small model", DeviceAuto, 5 * sched.GiB, free(2), DeviceCPU, false},
		{"auto, busy GPUs, a large model waits", DeviceAuto, 17 * sched.GiB, free(2), "", true},
		{"gpu, busy GPUs, even a small model waits", DeviceGPU, 5 * sched.GiB, free(2), "", true},
		{"gpu, free GPUs", DeviceGPU, 5 * sched.GiB, free(24), DeviceGPU, false},
		{"the margin counts: 17 GB needs 21.4 GiB", DeviceAuto, 17 * sched.GiB, free(20), "", true},
		{"auto, VRAM unreadable, small model", DeviceAuto, 5 * sched.GiB, func() (int64, error) { return 0, errors.New("no nvidia-smi") }, DeviceCPU, false},
		{"auto, VRAM unreadable, large model", DeviceAuto, 17 * sched.GiB, func() (int64, error) { return 0, errors.New("no nvidia-smi") }, "", true},
	} {
		a := &Assistant{Model: "qwen3.8:27b", Device: tc.device, FreeVRAM: tc.free, BusyGrace: -1, Host: "http://127.0.0.1:1"}
		got, why, err := a.chooseDevice(context.Background(), a.Device, tc.size)
		if tc.busy {
			if !errors.Is(err, ErrGPUBusy) {
				t.Errorf("%s: %q %v, want ErrGPUBusy", tc.name, got, err)
			}
			continue
		}
		if err != nil || got != tc.want || why == "" {
			t.Errorf("%s: %q (%s) %v, want %s", tc.name, got, why, err, tc.want)
		}
	}
}

func options(f *fakeOllama) map[string]any {
	o, _ := f.chats[0]["options"].(map[string]any)
	return o
}

func TestRunOnTheGPUsReadsWhereTheModelLanded(t *testing.T) {
	f := &fakeOllama{answer: "A woman reads.", vram: 6 << 30} // /api/ps: size 6 GiB, all of it in VRAM
	a := setup(t, f)
	a.Device, a.FreeVRAM = DeviceGPU, func() (int64, error) { return 28 * sched.GiB, nil }
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil {
		t.Fatal(err)
	}
	if _, cpu := options(f)["num_gpu"]; cpu || a.Placed != PlacedGPU || !strings.Contains(a.Why, "GiB free") {
		t.Errorf("options %v, placed %q, why %q", options(f), a.Placed, a.Why)
	}
	if f.unloadCount() == 0 {
		t.Error("the model was not unloaded when the run ended")
	}
	// loaded partly on the CPU: said, not refused
	f = &fakeOllama{answer: "A woman reads.", vram: 3 << 30}
	a = setup(t, f)
	a.Device, a.FreeVRAM = DeviceGPU, func() (int64, error) { return 28 * sched.GiB, nil }
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil || a.Placed != PlacedSplit {
		t.Errorf("%v placed %q", err, a.Placed)
	}
	// on the CPU although the GPUs were wanted
	f = &fakeOllama{answer: "A woman reads."}
	a = setup(t, f)
	a.Device, a.FreeVRAM = DeviceGPU, func() (int64, error) { return 28 * sched.GiB, nil }
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil || a.Placed != PlacedCPU {
		t.Errorf("%v placed %q", err, a.Placed)
	}
}

func TestRunWaitsForTheGPUsInsteadOfRunningALargeModelOnTheCPU(t *testing.T) {
	f := &fakeOllama{answer: "x", models: []string{"qwen3:8b"}, modelSize: 17 * sched.GiB}
	a := setup(t, f)
	a.Device, a.FreeVRAM, a.BusyGrace = DeviceAuto, func() (int64, error) { return 2 * sched.GiB, nil }, -1
	_, err := a.Run(context.Background(), TaskImage, "una mujer lee")
	if !errors.Is(err, ErrGPUBusy) || !strings.Contains(err.Error(), "21.4 GiB") || f.chatCount() != 0 {
		t.Fatalf("%v, %d chats", err, f.chatCount())
	}
	// a small model on busy GPUs goes to the CPU as before, with the model never touching VRAM
	f = &fakeOllama{answer: "A woman reads."}
	a = setup(t, f)
	a.Device, a.FreeVRAM, a.BusyGrace = DeviceAuto, func() (int64, error) { return 2 * sched.GiB, nil }, -1
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil || options(f)["num_gpu"] != float64(0) || a.Placed != PlacedCPU {
		t.Errorf("%v options %v placed %q", err, options(f), a.Placed)
	}
}

func TestTheDefaultIsAutomatic(t *testing.T) {
	t.Setenv("VERITMO_ASSISTANT_DEVICE", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if d := DeviceFromEnv(); d != DeviceAuto {
		t.Errorf("nothing said: %q", d)
	}
	t.Setenv("VERITMO_ASSISTANT_DEVICE", "GPU")
	if d := DeviceFromEnv(); d != DeviceGPU {
		t.Errorf("%q", d)
	}
	t.Setenv("VERITMO_ASSISTANT_DEVICE", "cpu")
	if d := DeviceFromEnv(); d != DeviceCPU {
		t.Errorf("cpu stays possible: %q", d)
	}
	t.Setenv("VERITMO_ASSISTANT_DEVICE", "tpu")
	if d := DeviceFromEnv(); d != DeviceAuto {
		t.Errorf("an unknown device is not an answer: %q", d)
	}
}

// With nothing set, a call goes to the GPUs when they are free, and to the CPU when they are not and the model is small.
func TestWithNothingSetTheModelGoesToTheFreeGPUs(t *testing.T) {
	t.Setenv("VERITMO_ASSISTANT_DEVICE", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &fakeOllama{answer: "A woman reads.", vram: 6 << 30, models: []string{"qwen3:8b"}, modelSize: 5 * sched.GiB}
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	a := New(srv.URL, "qwen3:8b") // the device is what DeviceFromEnv says, as in the server
	a.MemAvailable = func() (int64, error) { return 27 * sched.GiB, nil }
	a.Lease = sched.NewLease()
	a.FreeVRAM = func() (int64, error) { return 28 * sched.GiB, nil }
	if a.Device != DeviceAuto {
		t.Fatalf("the device is %q", a.Device)
	}
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil {
		t.Fatal(err)
	}
	if _, cpu := options(f)["num_gpu"]; cpu || a.Placed != PlacedGPU {
		t.Errorf("free GPUs: options %v placed %q", options(f), a.Placed)
	}
	// the GPUs are held by a render: a small model goes to the CPU, never into the render's VRAM
	f = &fakeOllama{answer: "A woman reads.", models: []string{"qwen3:8b"}, modelSize: 5 * sched.GiB}
	srv2 := httptest.NewServer(f.handler())
	t.Cleanup(srv2.Close)
	b := New(srv2.URL, "qwen3:8b")
	b.MemAvailable = func() (int64, error) { return 27 * sched.GiB, nil }
	b.Lease = sched.NewLease()
	b.BusyGrace = -1
	b.FreeVRAM = func() (int64, error) { return 1 * sched.GiB, nil }
	if _, err := b.Run(context.Background(), TaskImage, "una mujer lee"); err != nil || options(f)["num_gpu"] != float64(0) || b.Placed != PlacedCPU {
		t.Errorf("busy GPUs: %v options %v placed %q", err, options(f), b.Placed)
	}
}

// The model an earlier call of the run loaded still holds its VRAM when the next call asks for the GPUs: that is not "busy".
func TestTheVRAMTheModelAlreadyHoldsCountsAsFree(t *testing.T) {
	f := &fakeOllama{answer: "A woman reads.", vram: 6 << 30, modelSize: 5 * sched.GiB}
	a := setup(t, f)
	// the GPUs show 2 GiB free because the model itself holds 6 GiB of what they have
	a.Device, a.FreeVRAM, a.BusyGrace = DeviceGPU, func() (int64, error) { return 2 * sched.GiB, nil }, -1
	if got, _, err := a.chooseDevice(context.Background(), a.Device, 5*sched.GiB); err != nil || got != DeviceGPU {
		t.Errorf("%q %v", got, err)
	}
	// the one that is not loaded has nothing to count
	f2 := &fakeOllama{answer: "x"}
	b := setup(t, f2)
	b.Model = "other:1b"
	b.Device, b.FreeVRAM, b.BusyGrace = DeviceGPU, func() (int64, error) { return 2 * sched.GiB, nil }, -1
	if _, _, err := b.chooseDevice(context.Background(), b.Device, 5*sched.GiB); !errors.Is(err, ErrGPUBusy) {
		t.Errorf("%v", err)
	}
}

func gpuAssistant(t *testing.T, f *fakeOllama, device string, lease *sched.Lease) *Assistant {
	t.Helper()
	a := setup(t, f)
	a.Device, a.Lease, a.BusyGrace = device, lease, -1
	a.FreeVRAM = func() (int64, error) { return 28 * sched.GiB, nil }
	return a
}

func TestACallWaitsForARenderThenTakesTheGPUsAndGivesThemBack(t *testing.T) {
	lease := sched.NewLease()
	render, _ := lease.Shared(context.Background(), "run faro")
	f := &fakeOllama{answer: "A woman reads.", vram: 6 << 30}
	a := gpuAssistant(t, f, DeviceGPU, lease)
	done := make(chan error, 1)
	go func() { _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); done <- err }()
	time.Sleep(60 * time.Millisecond)
	if f.chatCount() != 0 || len(lease.State().Waiting) != 1 {
		t.Fatalf("the model ran while a render held the GPUs: %d chats, %+v", f.chatCount(), lease.State())
	}
	render()
	if err := <-done; err != nil || a.Placed != PlacedGPU {
		t.Fatalf("%v placed %q", err, a.Placed)
	}
	if s := lease.State(); s.Exclusive != "" || len(s.Waiting) != 0 {
		t.Errorf("the GPUs were not given back: %+v", s)
	}
}

func TestAWaitThatNeverEndsSaysWhoHasTheGPUs(t *testing.T) {
	lease := sched.NewLease()
	_, _ = lease.Shared(context.Background(), "run faro (rendering piece 7)")
	a := gpuAssistant(t, &fakeOllama{answer: "x"}, DeviceGPU, lease)
	a.LeaseWait = 50 * time.Millisecond
	_, err := a.Run(context.Background(), TaskImage, "una mujer lee")
	if !errors.Is(err, ErrGPUBusy) || !strings.Contains(err.Error(), "run faro (rendering piece 7)") {
		t.Fatalf("%v", err)
	}
}

func TestASmallModelDoesNotWaitForARenderWhenTheDeviceIsAuto(t *testing.T) {
	lease := sched.NewLease()
	_, _ = lease.Shared(context.Background(), "run faro")
	f := &fakeOllama{answer: "A woman reads."}
	a := gpuAssistant(t, f, DeviceAuto, lease)
	if _, err := a.Run(context.Background(), TaskImage, "una mujer lee"); err != nil || a.Placed != PlacedCPU || options(f)["num_gpu"] != float64(0) {
		t.Errorf("%v placed %q options %v", err, a.Placed, options(f))
	}
}

func TestARunOfCallsHoldsTheGPUsAndUnloadsOnceAtTheEnd(t *testing.T) {
	lease := sched.NewLease()
	f := &fakeOllama{answer: "A woman reads.", vram: 6 << 30}
	a := gpuAssistant(t, f, DeviceGPU, lease)
	ctx, release, err := a.HoldGPUs(context.Background(), "the director of El faro", 0)
	if err != nil || !sched.Held(ctx) || lease.State().Exclusive != "the director of El faro" {
		t.Fatalf("%v %+v", err, lease.State())
	}
	for i := 0; i < 3; i++ {
		if _, err := a.Run(ctx, TaskImage, "una mujer lee"); err != nil {
			t.Fatal(err)
		}
	}
	if f.unloadCount() != 0 || lease.State().Exclusive == "" {
		t.Errorf("the model was unloaded or the GPUs given back between the calls of one run: %d unloads, %+v", f.unloadCount(), lease.State())
	}
	// a render queued meanwhile waits for the whole run
	got := make(chan struct{})
	go func() { r, _ := lease.Shared(context.Background(), "run x"); close(got); r() }()
	time.Sleep(40 * time.Millisecond)
	select {
	case <-got:
		t.Fatal("a render took the GPUs in the middle of the director's run")
	default:
	}
	release()
	<-got
	if f.unloadCount() == 0 {
		t.Error("the model was not unloaded at the end of the run")
	}
}
