package assist

// device.go: where a local model runs (see openspec share-gpu-with-local-llm, D1 and D3). The assistant used to ask for the CPU always, which was right for a
// small model beside running sd jobs and unusable for a 27B one. Now the device is chosen: `cpu` (the old behaviour), `gpu` (the GPUs, or an error that says
// they are not free) or `auto` (the GPUs when the free VRAM holds the model, else the CPU if the model is small, else an error that says why). Where the model
// landed is read from Ollama afterwards and kept in Assistant.Placed.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"veritmo/internal/platform/runner"

	"veritmo/internal/platform/legacyname"
	"veritmo/internal/platform/sched"
	"veritmo/internal/platform/settings"
)

// Where a model runs (Assistant.Device).
const (
	DeviceAuto = "auto"
	DeviceGPU  = "gpu"
	DeviceCPU  = "cpu"
)

// ErrGPUBusy says the model needs the GPUs and they do not have the free VRAM for it (an sd job holds them, or another program).
var ErrGPUBusy = errors.New("the GPUs are not free")

// SmallModelBytes is the largest model that is run on the CPU when `auto` finds the GPUs busy.
const SmallModelBytes = 6 * sched.GiB

// vramFactor and vramMargin are the free VRAM a model needs, beyond its weights: its context and the compute buffers.
const (
	vramFactor = 1.2
	vramMargin = 1 * sched.GiB
)

// ValidDevice reports whether d is a device ("" is the default).
func ValidDevice(d string) bool {
	return d == "" || d == DeviceAuto || d == DeviceGPU || d == DeviceCPU
}

// DeviceFromEnv is the device the assistant is asked to use: VERITMO_ASSISTANT_DEVICE, then the saved setting; automatic when neither says. The GPU lease
// (see HoldGPUs) makes that safe: a model that uses the GPUs waits for the render that holds them and never takes their VRAM by surprise, a small model goes
// to the CPU when they are busy, and a large one waits for them instead of crawling on the CPU. Set `cpu` to keep the assistant off the GPUs altogether.
func DeviceFromEnv() string {
	for _, d := range []string{strings.ToLower(strings.TrimSpace(legacyname.Getenv("ASSISTANT_DEVICE"))), strings.ToLower(settings.AssistantDevice())} {
		if d != "" && ValidDevice(d) {
			return d
		}
	}
	return DeviceAuto
}

// FreeVRAM is the free video memory of all the GPUs together, in bytes.
func FreeVRAM() (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := runner.NvidiaSMI(ctx, "--query-gpu=memory.free", "--format=csv,noheader,nounits")
	if err != nil {
		return 0, err
	}
	var total int64
	for _, l := range strings.Fields(string(out)) {
		mib, err := strconv.ParseInt(l, 10, 64)
		if err != nil {
			return 0, err
		}
		total += mib << 20
	}
	return total, nil
}

// chooseDevice decides where a model of the given size runs and why. It returns DeviceGPU or DeviceCPU, or ErrGPUBusy when the model must wait for the GPUs.
func (a *Assistant) chooseDevice(ctx context.Context, want string, size int64) (device, why string, err error) {
	if want == "" {
		want = DeviceCPU
	}
	if want == DeviceCPU {
		return DeviceCPU, "the CPU was asked for", nil
	}
	free := a.FreeVRAM
	if free == nil {
		free = FreeVRAM
	}
	need := int64(float64(size)*vramFactor) + vramMargin
	have, ferr := a.freeWithOwn(ctx, free, need)
	switch {
	case ferr == nil && have >= need:
		return DeviceGPU, fmt.Sprintf("the GPUs have %.1f GiB free and the model needs %.1f", float64(have)/float64(sched.GiB), float64(need)/float64(sched.GiB)), nil
	case want == DeviceAuto && size <= SmallModelBytes:
		return DeviceCPU, "the GPUs are busy and the model is small", nil
	case ferr != nil:
		return "", "", a.busy(ctx, fmt.Sprintf("%s: the free VRAM cannot be read (%v) and the model is too large for the CPU", ErrGPUBusy, ferr))
	}
	return "", "", a.busy(ctx, fmt.Sprintf("%s: %s needs about %.1f GiB of VRAM and the GPUs have %.1f GiB free (a render or another program holds them): try again when it ends, or set the assistant device to cpu",
		ErrGPUBusy, a.Model, float64(need)/float64(sched.GiB), float64(have)/float64(sched.GiB)))
}

// busyGrace is how long a call waits for VRAM that its own earlier call is still giving back (Ollama unloads a moment after it is told to) before it says
// the GPUs are busy.
const busyGrace = 10 * time.Second

// freeWithOwn is the free VRAM plus what this model already holds (it is loaded by an earlier call of the same run and counts as free for it), waiting a
// few seconds, when it is not enough, for a model that was just unloaded to leave the GPUs.
func (a *Assistant) freeWithOwn(ctx context.Context, free func() (int64, error), need int64) (int64, error) {
	grace := a.BusyGrace
	if grace == 0 {
		grace = busyGrace
	}
	deadline := time.Now().Add(grace)
	for {
		have, err := free()
		if err != nil {
			return have, err
		}
		have += a.loadedVRAM(ctx)
		if have >= need || a.BusyGrace < 0 || time.Now().After(deadline) {
			return have, nil
		}
		select {
		case <-ctx.Done():
			return have, nil
		case <-time.After(time.Second):
		}
	}
}

// loadedVRAM is the video memory Ollama says the model holds now.
func (a *Assistant) loadedVRAM(ctx context.Context) int64 {
	var ps struct {
		Models []struct {
			Name     string `json:"name"`
			Model    string `json:"model"`
			SizeVRAM int64  `json:"size_vram"`
		} `json:"models"`
	}
	if err := a.get(ctx, "/api/ps", &ps); err != nil {
		return 0
	}
	want := a.Model
	if !strings.Contains(want, ":") {
		want += ":latest"
	}
	for _, m := range ps.Models {
		if m.Name == want || m.Model == want {
			return m.SizeVRAM
		}
	}
	return 0
}

// Where a model landed (Assistant.Placed).
const (
	PlacedGPU   = "GPU"
	PlacedSplit = "GPU and CPU"
	PlacedCPU   = "CPU"
)

// placement reads from Ollama where the model is: all in VRAM, none, or split.
func (a *Assistant) placement(ctx context.Context) string {
	var ps struct {
		Models []struct {
			Name     string `json:"name"`
			Model    string `json:"model"`
			Size     int64  `json:"size"`
			SizeVRAM int64  `json:"size_vram"`
		} `json:"models"`
	}
	if err := a.get(ctx, "/api/ps", &ps); err != nil {
		return ""
	}
	want := a.Model
	if !strings.Contains(want, ":") {
		want += ":latest"
	}
	for _, m := range ps.Models {
		if m.Name != want && m.Model != want {
			continue
		}
		switch {
		case m.SizeVRAM == 0:
			return PlacedCPU
		case m.SizeVRAM >= m.Size:
			return PlacedGPU
		}
		return PlacedSplit
	}
	return ""
}

// DefaultLeaseWait is how long a call waits for the GPUs when a render or another model holds them, before it says so.
const DefaultLeaseWait = 10 * time.Minute

// HoldGPUs takes the GPUs for a run of calls (a director's batches) when the model is going to use them: the context it returns says the lease is held, so
// the calls in it do not ask again and the model stays loaded between them; the function it returns gives the lease back and unloads the model. A model
// that will run on the CPU (the device is cpu, or `auto` found the GPUs in use and the model is small) takes nothing. It waits at most wait (zero: the
// default) for a render to end, and then says who holds them.
func (a *Assistant) HoldGPUs(ctx context.Context, label string, wait time.Duration) (context.Context, func(), error) {
	noop := func() {}
	if a.Generic != nil || sched.Held(ctx) || a.Device == "" || a.Device == DeviceCPU {
		return ctx, noop, nil
	}
	size, err := a.modelSize(ctx)
	if err != nil {
		return ctx, noop, nil // generateOn says it
	}
	lease := a.Lease
	if lease == nil {
		lease = sched.GPU
	}
	give := func(rel func()) func() {
		return func() {
			a.unload()
			rel()
		}
	}
	if rel, ok := lease.TryExclusive(label); ok {
		return sched.WithHeld(ctx), give(rel), nil
	}
	if a.Device == DeviceAuto && size <= SmallModelBytes {
		return ctx, noop, nil
	}
	if wait == 0 {
		wait = DefaultLeaseWait
	}
	wctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	rel, err := lease.Exclusive(wctx, label)
	if err != nil {
		if ctx.Err() != nil {
			return ctx, noop, ctx.Err()
		}
		return ctx, noop, fmt.Errorf("%w: waiting for the GPUs (%s) for more than %s", ErrGPUBusy, lease.State().Holders(), wait.Round(time.Minute))
	}
	return sched.WithHeld(ctx), give(rel), nil
}
