package setup

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func ids(ts []Tool) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.ID)
	}
	return out
}

func TestRequiredToolsPerSystemAndBackendHaveOfficialLinks(t *testing.T) {
	cases := []struct {
		sys, backend string
		want         []string
		not          []string
	}{
		{"windows", "cuda", []string{"git", "cmake", "msvc", "cuda"}, []string{"vulkan", "xcode"}},
		{"windows", "vulkan", []string{"git", "cmake", "msvc", "vulkan"}, []string{"cuda"}},
		{"macos", "metal", []string{"xcode", "git", "cmake", "libomp"}, []string{"cuda", "vulkan", "msvc"}},
		{"linux", "cuda", []string{"git", "cmake", "cxx", "cuda"}, []string{"msvc", "xcode"}},
		{"linux", "cpu", []string{"git", "cmake", "cxx"}, []string{"cuda", "vulkan"}},
	}
	for _, c := range cases {
		got := RequiredTools(c.sys, c.backend)
		for _, w := range c.want {
			if !slices.Contains(ids(got), w) {
				t.Errorf("%s/%s lacks %s: %v", c.sys, c.backend, w, ids(got))
			}
		}
		for _, n := range c.not {
			if slices.Contains(ids(got), n) {
				t.Errorf("%s/%s must not list %s", c.sys, c.backend, n)
			}
		}
		for _, tl := range got {
			if len(tl.URL) < 9 || tl.URL[:8] != "https://" || tl.Name.ES == "" || tl.Name.EN == "" {
				t.Errorf("%s/%s: %s needs an https link and both names: %+v", c.sys, c.backend, tl.ID, tl)
			}
		}
	}
}

func TestCheckToolsSaysWhatIsThere(t *testing.T) {
	oldLook, oldFile, oldEnv := lookPath, fileOK, getenv
	defer func() { lookPath, fileOK, getenv = oldLook, oldFile, oldEnv }()
	have := map[string]string{"git": "/usr/bin/git", "cmake": "/usr/bin/cmake"}
	lookPath = func(n string) (string, error) {
		if p, ok := have[n]; ok {
			return p, nil
		}
		return "", errors.New("not found")
	}
	fileOK = func(string) bool { return false }
	getenv = func(string) string { return "" }

	got := CheckTools("linux", "cpu")
	found := map[string]bool{}
	for _, tl := range got {
		found[tl.ID] = tl.Found
	}
	if !found["git"] || !found["cmake"] || found["cxx"] {
		t.Errorf("git and cmake are there, the compiler is not: %v", found)
	}
	// it is installed while the page is open: the next check sees it
	have["g++"] = "/usr/bin/g++"
	for _, tl := range CheckTools("linux", "cpu") {
		if tl.ID == "cxx" && (!tl.Found || tl.Where != "/usr/bin/g++") {
			t.Errorf("after installing it, it is found: %+v", tl)
		}
	}
}

func TestCheckToolsLooksInTheInstallFoldersOfWindows(t *testing.T) {
	oldLook, oldFile, oldEnv := lookPath, fileOK, getenv
	defer func() { lookPath, fileOK, getenv = oldLook, oldFile, oldEnv }()
	lookPath = func(string) (string, error) { return "", errors.New("not on the PATH of this process") }
	fileOK = func(p string) bool {
		p = strings.ReplaceAll(p, `\`, "/") // the same on every system the test runs on
		return p == "C:/pf/CMake/bin/cmake.exe" || p == "C:/pf/Git/cmd/git.exe"
	}
	getenv = func(k string) string {
		if k == "ProgramFiles" {
			return `C:\pf`
		}
		return ""
	}
	found := map[string]bool{}
	for _, tl := range CheckTools("windows", "cpu") {
		found[tl.ID] = tl.Found
	}
	// the installer of CMake or Git puts them on the PATH of new programs only: the folder tells they are installed
	if !found["git"] || !found["cmake"] {
		t.Errorf("found in Program Files: %v", found)
	}
}
