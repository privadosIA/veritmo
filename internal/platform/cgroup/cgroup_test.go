package cgroup

import (
	"errors"
	"testing"
)

func fake(files map[string]string) Reader {
	return func(p string) ([]byte, error) {
		if v, ok := files[p]; ok {
			return []byte(v), nil
		}
		return nil, errors.New("no such file")
	}
}

const gb = 1 << 30

func TestMemoryLimitOfAServiceUnderALimitedParent(t *testing.T) {
	files := map[string]string{
		"/sys/fs/cgroup/system.slice/veritmo.service/memory.max": "max\n",
		"/sys/fs/cgroup/system.slice/memory.max":                 "8589934592\n",
		"/sys/fs/cgroup/system.slice/memory.current":             "1073741824\n",
	}
	l, ok := MemoryLimit("0::/system.slice/veritmo.service\n", fake(files))
	if !ok || l.Bytes != 8*gb || l.Path != "/system.slice" || l.Used != 1*gb {
		t.Errorf("%+v %v", l, ok)
	}
}

// the LXC of the owner: 32 GB on a host of 64, with the limit on the root that the container sees (a cgroup namespace)
func TestTheLimitOfAContainerIsOnTheRootItSees(t *testing.T) {
	files := map[string]string{
		"/sys/fs/cgroup/memory.max":     "34359738368\n",
		"/sys/fs/cgroup/memory.current": "3221225472\n",
	}
	for _, proc := range []string{"0::/\n", "0::/system.slice/veritmo.service\n", "0::/init.scope\n"} {
		l, ok := MemoryLimit(proc, fake(files))
		if !ok || l.Bytes != 32*gb || l.Used != 3*gb || l.Path != "/" {
			t.Errorf("%q: %+v %v", proc, l, ok)
		}
	}
}

func TestTheSmallestLimitOfTheChainWins(t *testing.T) {
	files := map[string]string{
		"/sys/fs/cgroup/a/b/memory.max": "17179869184\n", // 16 GB
		"/sys/fs/cgroup/a/memory.max":   "4294967296\n",  // 4 GB
		"/sys/fs/cgroup/memory.max":     "68719476736\n", // 64 GB
	}
	if l, ok := MemoryLimit("0::/a/b\n", fake(files)); !ok || l.Bytes != 4*gb || l.Path != "/a" {
		t.Errorf("%+v %v", l, ok)
	}
}

func TestNothingLimitedIsNotALimit(t *testing.T) {
	files := map[string]string{
		"/sys/fs/cgroup/user.slice/memory.max": "max\n",
		"/sys/fs/cgroup/memory.max":            "max\n",
	}
	for name, proc := range map[string]string{
		"max everywhere": "0::/user.slice\n",
		"cgroup v1 only": "12:memory:/user.slice\n",
		"empty":          "",
		"no file at all": "0::/nowhere\n",
	} {
		if l, ok := MemoryLimit(proc, fake(files)); ok {
			t.Errorf("%s: found %+v", name, l)
		}
	}
	// the real root of a machine has no memory.max: nothing to find
	if _, ok := MemoryLimit("0::/\n", fake(nil)); ok {
		t.Error("a machine without limits found one")
	}
}

func TestAFileThatIsNotANumberIsIgnored(t *testing.T) {
	files := map[string]string{"/sys/fs/cgroup/x/memory.max": "banana\n", "/sys/fs/cgroup/memory.max": "2147483648\n"}
	if l, ok := MemoryLimit("0::/x\n", fake(files)); !ok || l.Bytes != 2*gb {
		t.Errorf("%+v %v", l, ok)
	}
}

func TestPathOfTheUnifiedHierarchy(t *testing.T) {
	if p, ok := PathOf("1:name=systemd:/x\n0::/user.slice/a.scope\n"); !ok || p != "/user.slice/a.scope" {
		t.Errorf("%q %v", p, ok)
	}
}
