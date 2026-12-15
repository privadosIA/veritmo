// Package cgroup reads the memory limit the system puts on this process with cgroup v2: the limit of a container (a Proxmox LXC, Docker), the MemoryMax of a
// systemd service or the scope `systemd-run` makes. The parts are pure, over a reader of files, so that the tests give them a fake /sys/fs/cgroup; Read is the
// real one.
package cgroup

import (
	"os"
	"strconv"
	"strings"
)

// Root is where cgroup v2 is mounted.
const Root = "/sys/fs/cgroup"

// Limit is a memory limit found for the process and what its cgroup uses of it.
type Limit struct {
	// Bytes is the smallest memory.max of the cgroup of the process and of those above it.
	Bytes uint64
	// Used is the memory.current of the cgroup that holds that limit, 0 when it cannot be read.
	Used uint64
	// Path is that cgroup, as /proc/self/cgroup names it ("/" is the root the process sees: in a container, the container's own).
	Path string
}

// Reader gives the contents of a file, as os.ReadFile does.
type Reader func(path string) ([]byte, error)

// Read is the real reader.
func Read(path string) ([]byte, error) { return os.ReadFile(path) }

// PathOf is the cgroup of the process in the unified hierarchy (cgroup v2: the line "0::/path" of /proc/self/cgroup). ok is false on a system that has only
// cgroup v1.
func PathOf(procCgroup string) (path string, ok bool) {
	for _, line := range strings.Split(procCgroup, "\n") {
		if rest, found := strings.CutPrefix(line, "0::"); found {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

// file is the path of a control file of a cgroup.
func file(cgroup, name string) string {
	if cgroup == "" || cgroup == "/" {
		return Root + "/" + name
	}
	return Root + cgroup + "/" + name
}

// MemoryLimit finds the smallest memory limit that applies to the process: its cgroup's memory.max and that of every one above it, up to the root that the
// process sees. That root counts: in a container with its own cgroup namespace, the limit of the container is the memory.max of the root it sees (the real root
// of the machine has no such file, so a machine with no limit finds none). ok is false when nothing limits it ("max" everywhere, or cgroup v1).
func MemoryLimit(procCgroup string, read Reader) (Limit, bool) {
	path, ok := PathOf(procCgroup)
	if !ok {
		return Limit{}, false
	}
	var best Limit
	found := false
	for p := path; ; {
		if b, err := read(file(p, "memory.max")); err == nil {
			if v := strings.TrimSpace(string(b)); v != "" && v != "max" {
				if n, err := strconv.ParseUint(v, 10, 64); err == nil && (!found || n < best.Bytes) {
					best, found = Limit{Bytes: n, Path: p}, true
				}
			}
		}
		if p == "" || p == "/" {
			break
		}
		i := strings.LastIndexByte(p, '/')
		if i <= 0 {
			p = "/"
		} else {
			p = p[:i]
		}
	}
	if found {
		if b, err := read(file(best.Path, "memory.current")); err == nil {
			if n, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64); err == nil {
				best.Used = n
			}
		}
	}
	return best, found
}

// Limited says whether something limits the memory of the process.
func Limited(procCgroup string, read Reader) bool {
	_, ok := MemoryLimit(procCgroup, read)
	return ok
}
