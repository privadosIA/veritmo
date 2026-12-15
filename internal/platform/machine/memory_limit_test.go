package machine

import (
	"errors"
	"testing"
)

const gib = 1 << 30

func TestLimitedByNarrowsTheMemoryToTheLimit(t *testing.T) {
	read := func(files map[string]string) func(string) ([]byte, error) {
		return func(p string) ([]byte, error) {
			if v, ok := files[p]; ok {
				return []byte(v), nil
			}
			return nil, errors.New("no such file")
		}
	}
	lxc := read(map[string]string{"/sys/fs/cgroup/memory.max": "34359738368\n", "/sys/fs/cgroup/memory.current": "3221225472\n"})
	for name, c := range map[string]struct {
		cg               string
		read             func(string) ([]byte, error)
		total, avail     uint64
		wantTot, wantAvl uint64
	}{
		"32 GB of 64, with 3 used":   {"0::/\n", lxc, 64 * gib, 50 * gib, 32 * gib, 29 * gib},
		"the machine has less free":  {"0::/\n", lxc, 64 * gib, 10 * gib, 32 * gib, 10 * gib},
		"a limit above the machine":  {"0::/\n", read(map[string]string{"/sys/fs/cgroup/memory.max": "137438953472\n"}), 64 * gib, 50 * gib, 64 * gib, 50 * gib},
		"no limit":                   {"0::/\n", read(nil), 64 * gib, 50 * gib, 64 * gib, 50 * gib},
		"the limit is all used":      {"0::/\n", read(map[string]string{"/sys/fs/cgroup/memory.max": "1073741824\n", "/sys/fs/cgroup/memory.current": "2147483648\n"}), 64 * gib, 50 * gib, 1 * gib, 0},
		"cgroup v1 (no unified one)": {"12:memory:/x\n", lxc, 64 * gib, 50 * gib, 64 * gib, 50 * gib},
	} {
		tot, avl := limitedBy(c.cg, c.read, c.total, c.avail)
		if tot != c.wantTot || avl != c.wantAvl {
			t.Errorf("%s: %d / %d, want %d / %d", name, tot, avl, c.wantTot, c.wantAvl)
		}
	}
}
