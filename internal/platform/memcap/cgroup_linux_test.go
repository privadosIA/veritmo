//go:build linux

package memcap

import (
	"errors"
	"testing"
)

func TestCgroupCapped(t *testing.T) {
	files := map[string]string{
		"/sys/fs/cgroup/user.slice/user-1000.slice/user@1000.service/app.slice/run-r1.scope/memory.max": "57000000000\n",
		"/sys/fs/cgroup/user.slice/user-1000.slice/user@1000.service/app.slice/memory.max":              "max\n",
		"/sys/fs/cgroup/user.slice/user-1000.slice/user@1000.service/memory.max":                        "max\n",
		"/sys/fs/cgroup/system.slice/docker-abc.scope/memory.max":                                       "max\n",
		"/sys/fs/cgroup/system.slice/memory.max":                                                        "8589934592\n",
	}
	read := func(p string) ([]byte, error) {
		if v, ok := files[p]; ok {
			return []byte(v), nil
		}
		return nil, errors.New("no such file")
	}
	cases := []struct {
		name, cgroup string
		want         bool
	}{
		{"own scope with MemoryMax (serve.sh)", "0::/user.slice/user-1000.slice/user@1000.service/app.slice/run-r1.scope\n", true},
		{"a limit on a parent", "0::/system.slice/docker-abc.scope\n", true},
		{"nothing limited", "0::/user.slice/user-1000.slice/user@1000.service/app.slice/run-r2.scope\n", false},
		{"the limit of a container, on the root it sees (an LXC of 32 GB)", "0::/\n", false}, // see TestCgroupCappedSeesTheRootOfAContainer
		{"cgroup v1 only", "12:memory:/user.slice\n", false},
		{"nothing", "", false},
	}
	for _, c := range cases {
		if got := cgroupCapped(c.cgroup, read); got != c.want {
			t.Errorf("%s: cgroupCapped = %v, want %v", c.name, got, c.want)
		}
	}
}

// a program that systemd-run started does not start itself again (serve.sh already used it: the cap is not doubled)
func TestEnforceDoesNotRestartUnderASystemdScope(t *testing.T) {
	t.Setenv(cappedEnv, "1")
	msg, err := enforce(8<<30, []string{"serve"})
	if err != nil || msg == "" {
		t.Errorf("enforce under a scope = %q, %v", msg, err)
	}
}

// an LXC: the limit of the container is the memory.max of the root that its cgroup namespace shows, and the server runs in a service below it. The program is
// already under a limit and must not start itself again under systemd-run.
func TestCgroupCappedSeesTheRootOfAContainer(t *testing.T) {
	read := func(p string) ([]byte, error) {
		if p == "/sys/fs/cgroup/memory.max" {
			return []byte("34359738368\n"), nil
		}
		return nil, errors.New("no such file")
	}
	for _, proc := range []string{"0::/\n", "0::/system.slice/veritmo.service\n"} {
		if !cgroupCapped(proc, read) {
			t.Errorf("%q: the limit of the container was not seen", proc)
		}
	}
	// a machine without limits has no memory.max on its root: nothing to see
	if cgroupCapped("0::/user.slice\n", func(string) ([]byte, error) { return nil, errors.New("no such file") }) {
		t.Error("a limit out of nothing")
	}
}
