// Package memcap limits the memory of the server and of everything it starts, so a big model cannot take the whole machine (what
// scripts/serve.sh did with systemd-run, now inside the program and for every system):
//
//   - Linux: the program starts itself again under `systemd-run --user --scope -p MemoryMax=…` unless it already runs under a limit (a
//     scope of serve.sh, a container's cgroup) or there is no systemd-run, which it says;
//   - Windows: the program puts itself in a job object with a memory limit and kill-on-close: every process it starts counts, and the
//     one that goes over fails its allocation, as on Linux;
//   - macOS: no hard cap exists; it says so and the sampler's low-memory warning is the protection.
package memcap

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// DefaultSpec is the cap when none is given: 85% of the RAM, like serve.sh.
const DefaultSpec = "85%"

// fallback is the cap when the RAM of the machine cannot be read, like serve.sh.
const fallback = 24 << 30

// Parse turns the value of --mem-max (or MEM_MAX) into bytes: "85%" of total, a size ("24G", "52000M", "512MiB", or plain bytes), or
// off ("0", "off", "none"), which returns off. An empty spec is DefaultSpec. total is the RAM of the machine, 0 when it is not known.
func Parse(spec string, total uint64) (limit uint64, off bool, err error) {
	spec = strings.TrimSpace(spec)
	switch strings.ToLower(spec) {
	case "":
		spec = DefaultSpec
	case "0", "off", "none":
		return 0, true, nil
	}
	if p, ok := strings.CutSuffix(spec, "%"); ok {
		pct, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || pct <= 0 || pct > 100 {
			return 0, false, fmt.Errorf("memory cap %q: a percentage is between 1 and 100", spec)
		}
		if total == 0 {
			return fallback, false, nil
		}
		return uint64(float64(total) * pct / 100), false, nil
	}
	n, err := parseSize(spec)
	if err != nil {
		return 0, false, err
	}
	return n, false, nil
}

func parseSize(s string) (uint64, error) {
	t := strings.ToUpper(strings.TrimSpace(s))
	t = strings.TrimSuffix(strings.TrimSuffix(t, "B"), "I") // 24GB, 24GiB, 24G
	mult := uint64(1)
	for _, u := range []struct {
		suffix string
		mult   uint64
	}{{"K", 1 << 10}, {"M", 1 << 20}, {"G", 1 << 30}, {"T", 1 << 40}} {
		if strings.HasSuffix(t, u.suffix) {
			t, mult = strings.TrimSuffix(t, u.suffix), u.mult
			break
		}
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
	if err != nil || f <= 0 {
		return 0, fmt.Errorf("memory cap %q: use a size such as 24G or 52000M, a percentage such as 85%%, or off", s)
	}
	n := uint64(f * float64(mult))
	if n < 64<<20 {
		return 0, errors.New("memory cap " + strconv.Quote(s) + ": less than 64 MB would not start the server")
	}
	return n, nil
}

// Size writes bytes the way the messages show a cap.
func Size(b uint64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%d MB", b>>20)
}
