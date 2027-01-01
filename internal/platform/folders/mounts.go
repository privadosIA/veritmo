package folders

// mounts.go: which disks are mounted and which are expected to be. A network folder that is off leaves an empty folder at its mount point, and a folder
// made there would fill the disk of the machine: the check refuses to take it for a place to keep things.

import (
	"bufio"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

// Mounts is the table of disks of the machine.
type Mounts struct {
	// Mounted are the mount points in use; Expected those that the system says should be there (fstab) and may not be.
	Mounted  map[string]bool
	Expected map[string]bool
	// Volumes is the folder where the system puts the disks it mounts by name (/Volumes on macOS), "" elsewhere.
	Volumes string
}

// LoadMounts reads the table of this machine. A system it cannot read gives an empty table, which finds nothing wrong.
func LoadMounts() Mounts {
	m := Mounts{Mounted: map[string]bool{}, Expected: map[string]bool{}}
	switch runtime.GOOS {
	case "linux":
		if f, err := os.Open("/proc/self/mountinfo"); err == nil {
			defer func() { _ = f.Close() }()
			ParseMountinfo(f, m.Mounted)
		}
		if f, err := os.Open("/etc/fstab"); err == nil {
			defer func() { _ = f.Close() }()
			ParseFstab(f, m.Expected)
		}
	case "darwin":
		m.Volumes = "/Volumes"
		if out, err := exec.Command("mount").Output(); err == nil {
			ParseMacMount(string(out), m.Mounted)
		}
	}
	return m
}

func unescapeMount(s string) string {
	// \040 is a space in mountinfo and fstab; \011 a tab, \012 a newline, \134 a backslash
	r := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return r.Replace(s)
}

// ParseMountinfo reads /proc/self/mountinfo: the fifth field is the mount point.
func ParseMountinfo(r interface{ Read([]byte) (int, error) }, into map[string]bool) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) > 4 {
			into[cleanUnix(unescapeMount(f[4]))] = true
		}
	}
}

// ParseFstab reads /etc/fstab: the second field is the mount point; swap and `none` are not folders.
func ParseFstab(r interface{ Read([]byte) (int, error) }, into map[string]bool) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 3 || f[1] == "none" || f[1] == "swap" || f[2] == "swap" || !strings.HasPrefix(f[1], "/") {
			continue
		}
		into[cleanUnix(unescapeMount(f[1]))] = true
	}
}

var macMount = regexp.MustCompile(`^.+? on (.+) \(`)

// ParseMacMount reads the output of `mount` on macOS: "/dev/disk3s1 on /Volumes/Datos (apfs, ...)".
func ParseMacMount(out string, into map[string]bool) {
	for _, l := range strings.Split(out, "\n") {
		if m := macMount.FindStringSubmatch(l); m != nil {
			into[cleanUnix(m[1])] = true
		}
	}
}

func cleanUnix(p string) string {
	if p == "" {
		return "/"
	}
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p = p[:len(p)-1]
	}
	return p
}

// NotMounted says whether p lies on a mount point that is expected and is not mounted, or, on macOS, under /Volumes/<name> of a disk that is not mounted. It
// returns the mount point that is missing.
func (m Mounts) NotMounted(p string) (string, bool) {
	p = cleanUnix(p)
	for mp := range m.Expected {
		if mp != "/" && (p == mp || strings.HasPrefix(p, mp+"/")) && !m.Mounted[mp] {
			return mp, true
		}
	}
	if m.Volumes != "" && strings.HasPrefix(p, m.Volumes+"/") {
		rest := strings.TrimPrefix(p, m.Volumes+"/")
		name, _, _ := strings.Cut(rest, "/")
		mp := m.Volumes + "/" + name
		if len(m.Mounted) > 0 && !m.Mounted[mp] {
			return mp, true
		}
	}
	return "", false
}

// OnRootOnly says whether the longest mount point that holds p is "/": in a container, p is then on the container's own disk, not on something mounted
// into it. With an empty table it says false.
func (m Mounts) OnRootOnly(p string) bool {
	if len(m.Mounted) == 0 {
		return false
	}
	p = cleanUnix(p)
	best := ""
	for mp := range m.Mounted {
		if (p == mp || mp == "/" || strings.HasPrefix(p, mp+"/")) && len(mp) > len(best) {
			best = mp
		}
	}
	return best == "/"
}
