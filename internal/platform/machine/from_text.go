package machine

import (
	"bufio"
	"bytes"
	"regexp"
	"strconv"
	"strings"
)

// meminfoMB reads MemTotal of /proc/meminfo, in MB.
func meminfoMB(b []byte) (int, bool) {
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(sc.Text(), "MemTotal:"); ok {
			f := strings.Fields(rest)
			if len(f) == 0 {
				return 0, false
			}
			kb, err := strconv.ParseInt(f[0], 10, 64)
			return int(kb / 1024), err == nil
		}
	}
	return 0, false
}

// cpuinfo reads the model and the number of logical cores of /proc/cpuinfo. Arm kernels have no "model name"; "Model",
// "Hardware" or "Processor" stand in for it.
func cpuinfo(b []byte) (model string, cores int) {
	var fallback string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "processor":
			cores++
		case "model name":
			if model == "" {
				model = v
			}
		case "Model", "Hardware":
			if fallback == "" {
				fallback = v
			}
		}
	}
	if model == "" {
		model = fallback
	}
	return model, cores
}

// nvidiaSMI reads `nvidia-smi --query-gpu=name,memory.total,driver_version --format=csv,noheader,nounits`: one card per line, MiB, then the driver.
// The older two-column form (name, memory) is read too, with no driver.
func nvidiaSMI(out []byte) []GPU { return parseNvidiaSMI(out, false) }

// nvidiaSMICap reads the same with the compute capability as a last column (`--query-gpu=name,memory.total,driver_version,compute_cap`: "8.9").
func nvidiaSMICap(out []byte) []GPU { return parseNvidiaSMI(out, true) }

func parseNvidiaSMI(out []byte, withCap bool) []GPU {
	var gpus []GPU
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || !strings.Contains(line, ",") {
			continue
		}
		cols := strings.Split(line, ",")
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		// the capability is the last column ("8.9"); a driver that has no value for it writes [N/A] or [Not Supported]
		cap := ""
		if withCap && len(cols) >= 2 {
			if c := cols[len(cols)-1]; computeCapRE.MatchString(c) {
				cap = c
			}
			cols = cols[:len(cols)-1]
		}
		driver := ""
		// the memory is a whole number; a driver version has dots ("570.133.07"), so the last column tells which form this is
		if n := len(cols); n >= 3 {
			if _, err := strconv.Atoi(cols[n-1]); err != nil {
				driver, cols = cols[n-1], cols[:n-1]
			}
		}
		last := cols[len(cols)-1]
		name := strings.Join(cols[:len(cols)-1], ", ")
		var mem *int
		if mb, err := strconv.Atoi(last); err == nil {
			mem = intp(mb)
		}
		g := newGPU(VendorNVIDIA, name, mem)
		g.Driver = driver
		g.ComputeCap = cap
		gpus = append(gpus, g)
	}
	return gpus
}

var computeCapRE = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

// pciVendor maps a PCI vendor id ("0x1002", "VEN_1002") to a vendor Detect knows; "" for anything else (virtual adapters).
func pciVendor(id string) string {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(id), "0x"), "ven_")) {
	case "10de":
		return VendorNVIDIA
	case "1002":
		return VendorAMD
	case "8086":
		return VendorIntel
	}
	return ""
}

var drmCard = regexp.MustCompile(`^card[0-9]+$`)

// drmDriver reads DRIVER= of a card's uevent, the only name a card has in sysfs without extra tools.
func drmDriver(uevent []byte) string {
	for _, l := range strings.Split(string(uevent), "\n") {
		if v, ok := strings.CutPrefix(l, "DRIVER="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// meminfoBytes reads MemTotal and MemAvailable of /proc/meminfo, in bytes. MemAvailable counts the page cache that can be reclaimed.
func meminfoBytes(b []byte) (total, available uint64, ok bool) {
	var haveT, haveA bool
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 2 {
			continue
		}
		kb, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total, haveT = kb*1024, true
		case "MemAvailable:":
			available, haveA = kb*1024, true
		}
	}
	return total, available, haveT && haveA
}

var vmStatPageSize = regexp.MustCompile(`page size of (\d+) bytes`)

// vmStatAvailable reads the output of vm_stat (macOS) and returns what can be given to new work: the free, inactive and speculative pages.
func vmStatAvailable(b []byte) (uint64, bool) {
	m := vmStatPageSize.FindSubmatch(b)
	if m == nil {
		return 0, false
	}
	page, err := strconv.ParseUint(string(m[1]), 10, 64)
	if err != nil || page == 0 {
		return 0, false
	}
	var pages uint64
	var seen int
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "Pages free", "Pages inactive", "Pages speculative":
			n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), "."), 10, 64)
			if err != nil {
				return 0, false
			}
			pages += n
			seen++
		}
	}
	return pages * page, seen == 3
}
