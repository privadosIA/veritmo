package machine

import "veritmo/internal/platform/cgroup"

// limitedBy narrows the memory of the machine to the limit the system puts on this process, when there is one smaller: the total is the limit, and what is
// available is what the machine has available or what is left under the limit, the smaller. Without a limit, or one above the machine's memory, nothing changes.
func limitedBy(procCgroup string, read cgroup.Reader, total, available uint64) (uint64, uint64) {
	l, ok := cgroup.MemoryLimit(procCgroup, read)
	if !ok || l.Bytes == 0 || l.Bytes >= total {
		return total, available
	}
	left := uint64(0)
	if l.Used < l.Bytes {
		left = l.Bytes - l.Used
	}
	return l.Bytes, min(available, left)
}
