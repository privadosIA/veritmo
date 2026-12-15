package pipeline

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseGPUs splits a --gpu value into GPU indexes. The empty string means
// no GPU pinning and yields nil. Entries must be distinct non-negative
// integers; the error names the offending value.
func ParseGPUs(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	var gpus []string
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid GPU %q in %q: indexes must be non-negative integers", part, s)
		}
		id := strconv.Itoa(n)
		if seen[id] {
			return nil, fmt.Errorf("duplicate GPU %q in %q", id, s)
		}
		seen[id] = true
		gpus = append(gpus, id)
	}
	return gpus, nil
}

// visibleGPU is the card an environment pins a process to (the last CUDA_VISIBLE_DEVICES in it), "" when none; the events of a phase carry it so the
// speed of each card can be measured from runs that use several.
func visibleGPU(env []string) string {
	gpu := ""
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, "CUDA_VISIBLE_DEVICES="); ok {
			gpu = v
		}
	}
	return gpu
}
