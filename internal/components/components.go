// Package components reads and checks components.json, the manifest of a components release: every file the project builds
// or pins for a system and backend, with its version, hash, licence and origin (see docs/COMPONENTS.md). The file embedded
// here is the source of the manifest: what is built and what is pinned. The workflow of a release fills in the URL, hash and
// size of what it built and publishes the result as components.json of that release.
package components

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed components.json
var sourceJSON []byte

// The origins of an entry: built by the workflow, pinned to an upstream download, or fetched from NuGet.
const (
	OriginBuilt    = "built"
	OriginUpstream = "upstream"
	OriginNuGet    = "nuget"
)

// VariantManaged marks a package that does not depend on a backend (the managed files of the .NET services).
const VariantManaged = "managed"

// Licence is the licence of a component: its SPDX id and, for what the project builds, the notice file inside the archive.
type Licence struct {
	SPDX   string `json:"spdx"`
	Notice string `json:"notice,omitempty"`
}

// Included is a library of another party that an archive carries, with its licence.
type Included struct {
	Name    string `json:"name"`
	Licence string `json:"licence"`
}

// Package is a NuGet package an entry of origin "nuget" names. SHA512 is base64, as nuget.org publishes it.
type Package struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	SHA512  string `json:"sha512"`
	Size    int64  `json:"size"`
}

// File is one file of an entry of origin "upstream" that is a set of small files (a library of scripts, not a program): where it is kept under the
// folder of the component, where the owner publishes it, and the SHA-256 and size it is pinned to.
type File struct {
	Path   string `json:"path"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size,omitempty"`
}

// ListHyperframesLibs is the one pinned list the program carries that an entry can name in List, instead of repeating its files for every system: the libraries the
// HyperFrames blocks load (internal/music/hyperframes/libs.txt, which holds the address and the SHA-256 of each).
const ListHyperframesLibs = "hyperframes-libs"

// Entry is one file (or one set of NuGet packages): a component for a system, an architecture and a variant.
type Entry struct {
	ID      string `json:"id"`
	Engine  string `json:"engine"` // the engine of the capability table it serves
	System  string `json:"system"` // linux, windows, macos
	Arch    string `json:"arch"`   // x64, arm64
	Variant string `json:"variant"`
	// CudaArchs are the CUDA architectures a built CUDA archive carries code for ("75" is compute capability 7.5): a card older than all of them cannot run it.
	// It is the cuda-archs of the build action, which a test keeps equal.
	CudaArchs []string `json:"cuda_archs,omitempty"`
	// Backends is what the entry serves when it is not just its variant (one Blender archive serves cuda and cpu).
	Backends []string `json:"backends,omitempty"`
	Version  string   `json:"version"`
	Origin   string   `json:"origin"`
	// Via names the package that brings an entry of origin "nuget" in (the TorchSharp package that depends on it).
	Via      string     `json:"via,omitempty"`
	URL      string     `json:"url,omitempty"`
	SHA256   string     `json:"sha256,omitempty"`
	Size     int64      `json:"size,omitempty"`
	Licence  Licence    `json:"licence"`
	Includes []Included `json:"includes,omitempty"`
	Packages []Package  `json:"packages,omitempty"`
	// Files, for an entry of origin "upstream" that is a few small files with their own address each (GSAP): they are installed under the folder of the
	// component. List names a list the program carries (ListHyperframesLibs) when they are many. Neither has URL or SHA256 of its own.
	Files    []File `json:"files,omitempty"`
	List     string `json:"list,omitempty"`
	Evidence string `json:"evidence"`
}

// Manifest is a components.json.
type Manifest struct {
	Release    string  `json:"release"`
	Components []Entry `json:"components"`
}

// Key identifies an entry: no two share it.
func (e Entry) Key() string { return strings.Join([]string{e.ID, e.System, e.Arch, e.Variant}, "/") }

var backends = []string{"cuda", "vulkan", "metal", "cpu"}

// ServedBackends are the backends of the capability table the entry serves: its Backends, or its variant when that is one.
func (e Entry) ServedBackends() []string {
	if len(e.Backends) > 0 {
		return e.Backends
	}
	if slices.Contains(backends, e.Variant) {
		return []string{e.Variant}
	}
	return nil
}

// Mode says how complete a manifest must be.
type Mode int

const (
	// Source is the manifest kept in the repository: what is built and what is pinned. An archive that has not been built yet
	// has no URL, hash or size, and the release has no name.
	Source Mode = iota
	// Release is the manifest of a published release: everything is there.
	Release
)

var (
	releaseName = regexp.MustCompile(`^components-[0-9]{4}\.[0-9]{2}\.[0-9]+$`)
	hex64       = regexp.MustCompile(`^[0-9a-f]{64}$`)

	systems   = []string{"linux", "windows", "macos"}
	arches    = []string{"x64", "arm64"}
	origins   = []string{OriginBuilt, OriginUpstream, OriginNuGet}
	evidences = []string{"measured", "estimated", "not-measured"}
)

// Parse reads a manifest, refusing fields it does not know.
func Parse(data []byte) (Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("components: %w", err)
	}
	return m, nil
}

// LoadSource reads the manifest embedded in the program and checks it as a source manifest.
func LoadSource() (Manifest, error) {
	m, err := Parse(sourceJSON)
	if err != nil {
		return Manifest{}, err
	}
	if err := Validate(m, Source); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks a manifest: unique entries, known systems, https URLs, hashes and licences present. In Release mode the
// release has its name and every entry its URL, hash and size.
func Validate(m Manifest, mode Mode) error {
	var errs []string
	bad := func(e Entry, format string, a ...any) {
		errs = append(errs, fmt.Sprintf("%s: %s", e.Key(), fmt.Sprintf(format, a...)))
	}
	if mode == Release && !releaseName.MatchString(m.Release) {
		errs = append(errs, fmt.Sprintf("release %q is not components-YYYY.MM.N", m.Release))
	}
	if len(m.Components) == 0 {
		errs = append(errs, "no components")
	}
	seen := map[string]bool{}
	for _, e := range m.Components {
		if seen[e.Key()] {
			bad(e, "listed twice")
		}
		seen[e.Key()] = true
		switch {
		case e.ID == "" || e.Engine == "" || e.Variant == "" || e.Version == "":
			bad(e, "id, engine, variant and version are required")
		case !slices.Contains(systems, e.System):
			bad(e, "unknown system %q", e.System)
		case !slices.Contains(arches, e.Arch):
			bad(e, "unknown arch %q", e.Arch)
		case !slices.Contains(origins, e.Origin):
			bad(e, "unknown origin %q", e.Origin)
		case !slices.Contains(evidences, e.Evidence):
			bad(e, "unknown evidence %q", e.Evidence)
		}
		for _, b := range e.Backends {
			if !slices.Contains(backends, b) {
				bad(e, "unknown backend %q", b)
			}
		}
		if e.Variant != VariantManaged && !slices.Contains(backends, e.Variant) {
			bad(e, "variant %q is neither a backend nor %q", e.Variant, VariantManaged)
		}
		if e.Licence.SPDX == "" {
			bad(e, "no licence")
		}
		if e.Origin == OriginBuilt && e.Licence.Notice == "" {
			bad(e, "a built archive needs the notice file of its licence")
		}
		if built := e.Origin == OriginBuilt && e.Variant == "cuda"; built != (len(e.CudaArchs) > 0) {
			bad(e, "cuda_archs is for the built CUDA archives, and each of them lists its architectures")
		}
		for _, a := range e.CudaArchs {
			if _, ok := archNumber(a); !ok {
				bad(e, "cuda architecture %q is not a number like 86", a)
			}
		}
		for _, in := range e.Includes {
			if in.Name == "" || in.Licence == "" {
				bad(e, "an included library needs a name and a licence")
			}
		}
		checkFile(e, mode, bad)
	}
	if len(errs) > 0 {
		return fmt.Errorf("components: %s", strings.Join(errs, "; "))
	}
	return nil
}

func checkFile(e Entry, mode Mode, bad func(Entry, string, ...any)) {
	switch e.Origin {
	case OriginNuGet:
		if len(e.Packages) == 0 {
			bad(e, "a NuGet entry names its packages")
		}
		for _, p := range e.Packages {
			if p.ID == "" || p.Version == "" || p.SHA512 == "" || p.Size <= 0 {
				bad(e, "package %q needs a version, a SHA-512 and a size", p.ID)
			}
		}
	case OriginUpstream:
		// pinned to what the owner publishes: always a URL and a hash (for a set of files, the URL and the hash of each)
		if e.List != "" && e.List != ListHyperframesLibs {
			bad(e, "the list %q is not one the program carries", e.List)
		}
		if len(e.Files) > 0 || e.List != "" {
			if len(e.Files) > 0 && e.List != "" {
				bad(e, "an entry has its own files or a list, not both")
			}
			if e.URL != "" || e.SHA256 != "" {
				bad(e, "an entry that is a set of files has no URL or SHA-256 of its own")
			}
			seen := map[string]bool{}
			for _, f := range e.Files {
				clean := path.Clean(f.Path)
				switch {
				case f.Path == "" || clean != f.Path || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../"):
					bad(e, "file %q is not a plain relative path", f.Path)
				case seen[f.Path]:
					bad(e, "file %q listed twice", f.Path)
				}
				seen[f.Path] = true
				if u, err := url.Parse(f.URL); err != nil || u.Host == "" || u.Scheme != "https" {
					bad(e, "file %q: the URL %q is not an https URL", f.Path, f.URL)
				}
				if !hex64.MatchString(f.SHA256) {
					bad(e, "file %q: no SHA-256 (64 hex digits)", f.Path)
				}
			}
			break
		}
		checkURLHash(e, true, bad)
	case OriginBuilt:
		checkURLHash(e, mode == Release, bad)
		if mode == Release && e.Size <= 0 {
			bad(e, "no size")
		}
	}
}

// isLoopback is a host that is this machine: the one place where http is as good as https (nothing crosses a network), and the same rule the
// installer applies when it downloads (internal/setup). A release served from 127.0.0.1 is how a build is tried at home before it is published.
func isLoopback(host string) bool { return host == "127.0.0.1" || host == "localhost" || host == "::1" }

func checkURLHash(e Entry, required bool, bad func(Entry, string, ...any)) {
	if e.URL == "" && e.SHA256 == "" && !required {
		return
	}
	if u, err := url.Parse(e.URL); err != nil || u.Host == "" || !(u.Scheme == "https" || (u.Scheme == "http" && isLoopback(u.Hostname()))) {
		bad(e, "the URL %q is not an https URL", e.URL)
	}
	if !hex64.MatchString(e.SHA256) {
		bad(e, "no SHA-256 (64 hex digits)")
	}
}

// Cover says how a CUDA archive built for some architectures serves a card.
type Cover int

const (
	// CoverNative is when the archive has the machine code of the card's own architecture.
	CoverNative Cover = iota
	// CoverPTX is when the archive has no code for the card's architecture but has an older one and a newer one: the PTX of the older serves it (the driver compiles it the first time).
	CoverPTX
	// CoverNewer is when the card is newer than every architecture of the archive (a DGX Spark): the PTX of the newest should serve it, but it is not tested.
	CoverNewer
	// CoverNone is when the card is older than every architecture of the archive (a GTX 10 series card, a Titan V): the engine stops with "no kernel image".
	CoverNone
	// CoverUnknown is when the card's capability or the archive's architectures are not known, so nothing is said.
	CoverUnknown
)

// archNumber reads "86" as 86.
func archNumber(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	return n, err == nil && n > 0
}

// capNumber reads a compute capability "8.6" as 86 and "12.0" as 120 (the way the architectures are named).
func capNumber(c string) (int, bool) {
	maj, min, ok := strings.Cut(strings.TrimSpace(c), ".")
	if !ok {
		return 0, false
	}
	a, err1 := strconv.Atoi(maj)
	b, err2 := strconv.Atoi(min)
	if err1 != nil || err2 != nil || a < 1 || b < 0 {
		return 0, false
	}
	return a*10 + b, true
}

// CUDACover is how an archive built for archs serves a card of the compute capability cap ("8.9").
func CUDACover(archs []string, cap string) Cover {
	card, ok := capNumber(cap)
	if !ok || len(archs) == 0 {
		return CoverUnknown
	}
	older, newer := false, false
	for _, a := range archs {
		n, ok := archNumber(a)
		if !ok {
			continue
		}
		switch {
		case n == card:
			return CoverNative
		case n < card:
			older = true
		default:
			newer = true
		}
	}
	switch {
	case older && newer:
		return CoverPTX
	case older:
		return CoverNewer
	}
	return CoverNone
}
