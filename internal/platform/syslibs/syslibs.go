// Package syslibs says why a program that is on the disk does not start: the shared libraries of the system it cannot find, and the package that brings each one.
// "Missing" (there is no program) and "it is there but does not start" (a library is not) are two different things to fix, and the second one is told with its cause:
// Blender without libSM.so.6 is fixed by `sudo apt install libsm6`, not by installing Blender again.
package syslibs

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Report is why a program does not start.
type Report struct {
	// Problem is what the system said, in one line (the first one that tells the cause).
	Problem string `json:"problem"`
	// Libs are the shared libraries it cannot find (libSM.so.6), Packages the packages of the system that bring them (libsm6) and Command what to type to install
	// them, when the system is one whose package manager is known (Debian, Ubuntu and what comes from them). A library with no known package has no entry in Packages.
	Libs     []string `json:"libs,omitempty"`
	Packages []string `json:"packages,omitempty"`
	Command  string   `json:"command,omitempty"`
}

// cannotStart are what the system says of a program that is there and cannot run at all.
var cannotStart = []string{"error while loading shared libraries", "Library not loaded", "symbol lookup error", "exec format error"}

var (
	libInError = regexp.MustCompile(`error while loading shared libraries: ([^:\s]+):`)
	libInLdd   = regexp.MustCompile(`(?m)^\s*(\S+) => not found`)
)

// CannotStart says whether text (the error of running a program, with what it wrote) says the program cannot start at all.
func CannotStart(text string) bool {
	for _, m := range cannotStart {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

// Explain builds the report for the program at path from what running it said (errText). On Linux it also asks ldd, which names every library that is missing and
// not only the first one the loader stopped at.
func Explain(path, errText string) Report {
	r := Report{Problem: firstLine(errText)}
	for _, m := range cannotStart {
		if i := strings.Index(errText, m); i >= 0 {
			r.Problem = firstLine(errText[i:])
			break
		}
	}
	var libs []string
	if m := libInError.FindStringSubmatch(errText); m != nil {
		libs = append(libs, m[1])
	}
	if runtime.GOOS == "linux" && path != "" {
		libs = append(libs, lddMissing(path)...)
	}
	slices.Sort(libs)
	r.Libs = slices.Compact(libs)
	sys := readSystem()
	for _, l := range r.Libs {
		if p := sys.PackageOf(l); p != "" && !slices.Contains(r.Packages, p) {
			r.Packages = append(r.Packages, p)
		}
	}
	if len(r.Packages) > 0 && sys.Debian {
		r.Command = "sudo apt install " + strings.Join(r.Packages, " ")
	}
	return r
}

// Check runs path with args (a few seconds at most) and returns the report when the program cannot start, nil when it starts or fails for another reason (a
// program that does not know --version still runs).
func Check(ctx context.Context, path string, args ...string) *Report {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err == nil {
		return nil
	}
	text := out.String() + " " + err.Error()
	if !CannotStart(text) {
		if runtime.GOOS == "linux" {
			if libs := lddMissing(path); len(libs) > 0 {
				r := Explain(path, text)
				return &r
			}
		}
		return nil
	}
	r := Explain(path, text)
	return &r
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// lddMissing are the libraries ldd says it cannot find for the program. Where there is no ldd, or the file is not a dynamic program, there are none.
func lddMissing(path string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "ldd", path).CombinedOutput()
	var libs []string
	for _, m := range libInLdd.FindAllStringSubmatch(string(out), -1) {
		libs = append(libs, m[1])
	}
	return libs
}

// osRelease is where the system says what it is (a variable so that a test can say it is another one).
var osRelease = "/etc/os-release"

// System is what matters of the system to name a package: whether its package manager is apt (Debian, Ubuntu and what comes from them), and whether it is a
// release where the libraries that changed their time_t were renamed with a "t64" (Debian 13 and later, Ubuntu 24.04 and later): there `libasound2` is no
// package that can be installed, `libasound2t64` is.
type System struct {
	Debian bool
	T64    bool
}

func readSystem() System {
	b, err := os.ReadFile(osRelease)
	if err != nil {
		return System{}
	}
	vals := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			vals[strings.ToLower(k)] = strings.Trim(v, `"' `)
		}
	}
	return SystemOf(vals["id"], vals["id_like"], vals["version_id"], vals["ubuntu_codename"])
}

// SystemOf reads the fields of /etc/os-release. A derivative (Linux Mint, Pop!_OS) is told by the codename of the Ubuntu it comes from.
func SystemOf(id, idLike, versionID, ubuntuCodename string) System {
	s := System{}
	ids := append([]string{id}, strings.Fields(idLike)...)
	for _, w := range ids {
		if w == "debian" || w == "ubuntu" {
			s.Debian = true
		}
	}
	if !s.Debian {
		return s
	}
	major := func(v string) (int, int) {
		a, b, _ := strings.Cut(v, ".")
		x, _ := strconv.Atoi(a)
		y, _ := strconv.Atoi(b)
		return x, y
	}
	switch {
	case id == "ubuntu":
		x, y := major(versionID)
		s.T64 = x > 24 || x == 24 && y >= 4
	case id == "debian":
		x, _ := major(versionID)
		s.T64 = versionID == "" || x >= 13 // sid and testing have no version number
	case ubuntuCodename != "":
		s.T64 = !slices.Contains(beforeT64, ubuntuCodename)
	default:
		s.T64 = false // a Debian derivative that does not say: the older names are the ones that stay valid longest
	}
	return s
}

// beforeT64 are the Ubuntu releases that still have the old names.
var beforeT64 = []string{"trusty", "xenial", "bionic", "focal", "jammy", "kinetic", "lunar", "mantic"}

// packages is the package of Debian and Ubuntu that brings each library the programs Veritmo installs have been seen to need (Blender, Chrome for Testing and the
// engines). A library that is not here has no package named: the report still says the library.
var packages = map[string]string{
	"libSM.so.6": "libsm6", "libICE.so.6": "libice6", "libX11.so.6": "libx11-6", "libXext.so.6": "libxext6", "libXrender.so.1": "libxrender1",
	"libXi.so.6": "libxi6", "libXxf86vm.so.1": "libxxf86vm1", "libXfixes.so.3": "libxfixes3", "libXrandr.so.2": "libxrandr2",
	"libXcomposite.so.1": "libxcomposite1", "libXdamage.so.1": "libxdamage1", "libXcursor.so.1": "libxcursor1", "libXinerama.so.1": "libxinerama1",
	"libxkbcommon.so.0": "libxkbcommon0", "libxcb.so.1": "libxcb1", "libxshmfence.so.1": "libxshmfence1",
	"libGL.so.1": "libgl1", "libGLU.so.1": "libglu1-mesa", "libEGL.so.1": "libegl1", "libgbm.so.1": "libgbm1", "libdrm.so.2": "libdrm2",
	"libnss3.so": "libnss3", "libnssutil3.so": "libnss3", "libnspr4.so": "libnspr4", "libatk-1.0.so.0": "libatk1.0-0", "libatk-bridge-2.0.so.0": "libatk-bridge2.0-0",
	"libcups.so.2": "libcups2", "libasound.so.2": "libasound2", "libpango-1.0.so.0": "libpango-1.0-0", "libcairo.so.2": "libcairo2",
	"libdbus-1.so.3": "libdbus-1-3", "libexpat.so.1": "libexpat1", "libfontconfig.so.1": "libfontconfig1", "libfreetype.so.6": "libfreetype6",
	"libglib-2.0.so.0": "libglib2.0-0", "libgtk-3.so.0": "libgtk-3-0", "libgomp.so.1": "libgomp1", "libsndfile.so.1": "libsndfile1", "libstdc++.so.6": "libstdc++6",
	"libz.so.1": "zlib1g",
}

// renamedT64 are the packages of the table that were renamed with "t64" when time_t became 64 bits (Debian 13, Ubuntu 24.04): the old name is no package that can
// be installed there (libasound2 is a name several packages provide). The rest of the table kept its name.
var renamedT64 = map[string]bool{"libasound2": true, "libatk1.0-0": true, "libatk-bridge2.0-0": true, "libcups2": true, "libglib2.0-0": true, "libgtk-3-0": true}

// PackageOf is the package of this system that brings the library, or "" when it is not known.
func (s System) PackageOf(lib string) string {
	p := packages[lib]
	if p != "" && s.T64 && renamedT64[p] {
		return p + "t64"
	}
	return p
}

// PackageOf is the package that brings the library on the system this runs on, or "" when it is not known.
func PackageOf(lib string) string { return readSystem().PackageOf(lib) }
