// Package bin names and recognises the programs of bin/ the same way on every system: on Windows a program ends in .exe and a file has no
// executable permission bit, so the checks that were written for Unix (`mode&0o111`, a bare name) need these.
package bin

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Name is the file name of a program: "sd" on Linux and macOS, "sd.exe" on Windows. A name that already has an extension is left as it is.
func Name(name string) string { return nameFor(runtime.GOOS, name) }

func nameFor(goos, name string) string {
	if goos == "windows" && filepath.Ext(name) == "" {
		return name + ".exe"
	}
	return name
}

// Path is where a program of dir is: dir/<Name(name)>.
func Path(dir, name string) string { return filepath.Join(dir, Name(name)) }

// IsExecutable says whether path is a regular file that can be run: on Unix it has an execute permission bit, on Windows its extension is one
// the system runs (.exe, .com, .bat, .cmd).
func IsExecutable(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return false
	}
	return runnable(runtime.GOOS, fi.Mode(), path)
}

func runnable(goos string, mode os.FileMode, path string) bool {
	if goos == "windows" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".exe", ".com", ".bat", ".cmd":
			return true
		}
		return false
	}
	return mode&0o111 != 0
}
