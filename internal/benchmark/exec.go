package benchmark

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/platform/proc"
)

// RealRun runs a program, measures how long it takes and samples its memory while it runs. The whole tree is ended when the context is.
func RealRun(ctx context.Context, name string, args []string, dir string, env []string) Execution {
	cmd := exec.CommandContext(ctx, name, args...)
	proc.Prepare(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	if err := cmd.Start(); err != nil {
		return Execution{ExitErr: err}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var peak uint64
	vram := newVRAMSampler()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return Execution{Seconds: time.Since(start).Seconds(), PeakRSSMB: int64(peak >> 20), PeakVRAMMB: vram.peak(), Output: out.String(), ExitErr: err}
		case <-tick.C:
			vram.sample(ctx)
			if rss, err := proc.RSS(cmd.Process.Pid); err == nil && rss > peak {
				peak = rss
			}
		}
	}
}

// vramSampler reads the memory in use of every NVIDIA card with nvidia-smi while a test runs, and keeps the most any card grew over what it held before the
// test started: the memory the test itself needed, whatever else (the desktop) was using. On a machine without nvidia-smi it reads nothing and says 0.
type vramSampler struct {
	ok       bool
	base     []int64
	peakOver int64
}

func newVRAMSampler() *vramSampler {
	if _, err := exec.LookPath("nvidia-smi"); err != nil {
		return &vramSampler{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	base := readVRAM(ctx)
	return &vramSampler{ok: len(base) > 0, base: base}
}

func (v *vramSampler) sample(ctx context.Context) {
	if !v.ok {
		return
	}
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	v.peakOver = maxOver(v.base, readVRAM(c), v.peakOver)
}

func (v *vramSampler) peak() int64 { return v.peakOver }

// maxOver is the largest growth of any card over its base, or the peak so far when that is more.
func maxOver(base, now []int64, peak int64) int64 {
	for i, n := range now {
		if i < len(base) && n-base[i] > peak {
			peak = n - base[i]
		}
	}
	return peak
}

// readVRAM is the memory in use of each card in MB, in the order nvidia-smi lists them; nil when it cannot be read.
func readVRAM(ctx context.Context) []int64 {
	out, err := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=memory.used", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return nil
	}
	return parseVRAM(string(out))
}

func parseVRAM(out string) []int64 {
	var used []int64
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		n, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			return nil
		}
		used = append(used, n)
	}
	return used
}
