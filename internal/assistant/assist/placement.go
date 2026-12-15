package assist

// placement.go: where the local model is and what the person is told about it (openspec share-gpu-with-local-llm, D3 and D4). The model that the director
// wanted on the GPUs may land on the CPU (another program loaded it there and Ollama reuses it) or half and half, and a model that someone else keeps
// loaded for ever (keep_alive -1) holds the video memory against it and against the renders. Veritmo says so, names the model, and puts it right when the
// person clicks, never before: a model that is not Veritmo's is not unloaded on its own.

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// PinnedAfter is how far away the expiry of a model that is not Veritmo's must be for it to count as kept loaded for ever: Ollama's own default is
// five minutes, and keep_alive -1 shows as a date years away.
const PinnedAfter = time.Hour

// slowOnCPU is how much slower a model that was meant for the GPUs runs on the CPU, told to the person as an order of magnitude (a 27B model measured
// about 100 tokens a second on two RTX cards and about 5 on the CPU).
const slowOnCPU = 20

// LoadedModel is a model Ollama holds in memory.
type LoadedModel struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"size_bytes"`
	VRAMBytes int64  `json:"vram_bytes"`
	// Where is GPU, "GPU and CPU" or CPU.
	Where string `json:"where"`
	// Ours is the model of the assistant; Pinned is a model that Ollama keeps for more than PinnedAfter.
	Ours   bool `json:"ours"`
	Pinned bool `json:"pinned"`
}

// Report is what the person is told about where the model runs.
type Report struct {
	Model string `json:"model"`
	// Device is what was asked (cpu, gpu, auto) and Chosen where the last call went; Placed where Ollama put the model; Why how the device was chosen.
	Device string `json:"device"`
	Chosen string `json:"chosen,omitempty"`
	Placed string `json:"placed,omitempty"`
	Why    string `json:"why,omitempty"`
	// Notice is set when the model runs where it was not meant to ("on the CPU: about 20 times slower"); Reload says the person can put it right.
	Notice string `json:"notice,omitempty"`
	Reload bool   `json:"reload,omitempty"`
	// TokensPerSecond is the speed of the last call, zero when it was not measured.
	TokensPerSecond float64 `json:"tokens_per_second,omitempty"`
	// Loaded are the models in memory and Pinned those of others that hold video memory and will not leave by themselves.
	Loaded []LoadedModel `json:"loaded,omitempty"`
	Pinned []LoadedModel `json:"pinned,omitempty"`
}

func whereOf(size, vram int64) string {
	switch {
	case vram <= 0:
		return PlacedCPU
	case vram >= size:
		return PlacedGPU
	}
	return PlacedSplit
}

// LoadedModels asks Ollama which models are in memory and where.
func (a *Assistant) LoadedModels(ctx context.Context) ([]LoadedModel, error) {
	if a.Generic != nil {
		return nil, nil
	}
	loaded, err := a.provider().Loaded(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]LoadedModel, 0, len(loaded))
	for _, m := range loaded {
		out = append(out, LoadedModel{Name: m.Name, SizeBytes: m.Size, VRAMBytes: m.SizeVRAM, Where: whereOf(m.Size, m.SizeVRAM),
			Ours: a.isModel(m.Name), Pinned: !a.isModel(m.Name) && !m.ExpiresAt.IsZero() && m.ExpiresAt.After(now.Add(PinnedAfter))})
	}
	return out, nil
}

func (a *Assistant) isModel(name string) bool {
	want := a.Model
	if !strings.Contains(want, ":") {
		want += ":latest"
	}
	return name == want
}

// PinnedOthers are the models of others that hold video memory and are kept loaded for ever. A model that Ollama is about to drop is not one: it leaves by
// itself.
func (a *Assistant) PinnedOthers(ctx context.Context) []LoadedModel {
	all, err := a.LoadedModels(ctx)
	if err != nil {
		return nil
	}
	var out []LoadedModel
	for _, m := range all {
		if m.Pinned && m.VRAMBytes > 0 {
			out = append(out, m)
		}
	}
	return out
}

// notice is what is said when the last call ran where it was not meant to: the GPUs were chosen and the model is on the CPU or split.
func (a *Assistant) notice() string {
	if a.Chosen != DeviceGPU {
		return ""
	}
	switch a.Placed {
	case PlacedCPU:
		return fmt.Sprintf("%s is running on the CPU although the GPUs were wanted: about %d times slower. Reload it on the GPUs", a.Model, slowOnCPU)
	case PlacedSplit:
		return fmt.Sprintf("%s does not fit the free video memory: part of it runs on the CPU, and it is slower. Reload it on the GPUs when they are free", a.Model)
	}
	return ""
}

// Report is where the model is now and what the last call measured.
func (a *Assistant) Report(ctx context.Context) Report {
	r := Report{Model: a.Model, Device: a.Device, Chosen: a.Chosen, Placed: a.Placed, Why: a.Why, Notice: a.Notice, Reload: a.Notice != "", TokensPerSecond: a.TokensPerSecond}
	if r.Device == "" {
		r.Device = DeviceCPU
	}
	if all, err := a.LoadedModels(ctx); err == nil {
		r.Loaded = all
		for _, m := range all {
			if m.Pinned && m.VRAMBytes > 0 {
				r.Pinned = append(r.Pinned, m)
			}
		}
	}
	return r
}

// BusyError is ErrGPUBusy with what is known of who holds the GPUs: the pinned models of others, which the person can free from the page.
type BusyError struct {
	msg    string
	Pinned []LoadedModel
}

func (e *BusyError) Error() string { return e.msg }
func (e *BusyError) Unwrap() error { return ErrGPUBusy }

// busy is the error of a model that must wait for the GPUs, naming the models that hold them and will not leave by themselves.
func (a *Assistant) busy(ctx context.Context, msg string) error {
	e := &BusyError{msg: msg, Pinned: a.PinnedOthers(ctx)}
	if len(e.Pinned) > 0 {
		var parts []string
		for _, m := range e.Pinned {
			parts = append(parts, fmt.Sprintf("%s (%.1f GiB of video memory)", m.Name, float64(m.VRAMBytes)/float64(1<<30)))
		}
		e.msg += "; Ollama keeps loaded for ever " + strings.Join(parts, ", ") + ": free the GPUs from the page, or run `ollama stop` on it"
	}
	return e
}

// Reload puts the model on the GPUs again: it drops the model, and the models of others the person chose to free (they must be loaded now, by their
// exact name), waits for the GPUs, loads the model there and reports where it landed. The model is unloaded again when the turn ends, like at the end of
// any run: the next call loads it on the GPUs by itself. Nothing that is not named is ever unloaded.
func (a *Assistant) Reload(ctx context.Context, free []string) (Report, error) {
	if a.Generic != nil {
		return Report{}, fmt.Errorf("%w: %s is not a model that runs on this machine", ErrInvalidInput, a.Model)
	}
	size, err := a.modelSize(ctx)
	if err != nil {
		return Report{}, err
	}
	loaded, err := a.LoadedModels(ctx)
	if err != nil {
		return Report{}, err
	}
	have := map[string]bool{}
	for _, m := range loaded {
		have[m.Name] = !m.Ours
	}
	for _, name := range free {
		if !have[name] {
			return Report{}, fmt.Errorf("%w: %q is not a model of another program that Ollama holds now", ErrInvalidInput, name)
		}
	}
	p := a.provider()
	for _, name := range free {
		p.Unload(ctx, name)
	}
	a.unload()

	b := *a
	b.Device = DeviceGPU
	hctx, release, err := b.HoldGPUs(ctx, "reload of "+a.Model, a.LeaseWait)
	if err != nil {
		return Report{}, err
	}
	defer release()
	device, why, err := b.chooseDevice(hctx, DeviceGPU, size)
	if err != nil {
		return Report{}, err // a BusyError names the models of others that hold the GPUs
	}
	b.Why, b.Chosen = why, device
	if _, _, err := b.generate(hctx, "", "Reply with the word ok.", 1, false); err != nil {
		return Report{}, err
	}
	b.Placed = b.placement(hctx)
	b.Notice = b.notice()
	a.Why, a.Chosen, a.Placed, a.Notice = b.Why, b.Chosen, b.Placed, b.Notice
	return b.Report(hctx), nil
}
