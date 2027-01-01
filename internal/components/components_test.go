package components_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/components"
)

const validRelease = `{
  "release": "components-2026.12.1",
  "components": [
    {"id": "sd", "engine": "sd", "system": "linux", "arch": "x64", "variant": "cuda", "cuda_archs": ["86", "89"], "version": "7867f6d", "origin": "built",
     "url": "https://github.com/privadosIA/veritmo/releases/download/components-2026.12.1/sd-linux-x64-cuda.zip",
     "sha256": "0000000000000000000000000000000000000000000000000000000000000001", "size": 100,
     "licence": {"spdx": "MIT", "notice": "LICENSES/stable-diffusion.cpp.txt"},
     "includes": [{"name": "libcudart.so.12", "licence": "NVIDIA CUDA EULA"}], "evidence": "not-measured"},
    {"id": "sd", "engine": "sd", "system": "linux", "arch": "x64", "variant": "cpu", "version": "7867f6d", "origin": "built",
     "url": "https://github.com/privadosIA/veritmo/releases/download/components-2026.12.1/sd-linux-x64-cpu.zip",
     "sha256": "0000000000000000000000000000000000000000000000000000000000000002", "size": 100,
     "licence": {"spdx": "MIT", "notice": "LICENSES/stable-diffusion.cpp.txt"}, "evidence": "not-measured"}
  ]
}`

func parse(t *testing.T, s string) components.Manifest {
	t.Helper()
	m, err := components.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAValidReleaseManifest(t *testing.T) {
	if err := components.Validate(parse(t, validRelease), components.Release); err != nil {
		t.Fatal(err)
	}
}

func mustFail(t *testing.T, s string, mode components.Mode, want string) {
	t.Helper()
	err := components.Validate(parse(t, s), mode)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want an error with %q, got %v", want, err)
	}
}

func TestADuplicateEntryIsRefused(t *testing.T) {
	two := strings.Replace(validRelease, `"variant": "cpu"`, `"variant": "cuda"`, 1)
	mustFail(t, two, components.Release, "sd/linux/x64/cuda: listed twice")
}

func TestAMissingHashIsRefused(t *testing.T) {
	m := strings.Replace(validRelease, `"sha256": "0000000000000000000000000000000000000000000000000000000000000001", `, ``, 1)
	mustFail(t, m, components.Release, "no SHA-256")
}

func TestARelease_NeedsEveryURLAndSize(t *testing.T) {
	m := strings.Replace(validRelease, `"size": 100,`, ``, 1)
	mustFail(t, m, components.Release, "no size")
	m = strings.Replace(validRelease, `https://github.com`, `http://github.com`, 1)
	mustFail(t, m, components.Release, "not an https URL")
	m = strings.Replace(validRelease, `components-2026.12.1"`, `latest"`, 1)
	mustFail(t, m, components.Release, "is not components-YYYY.MM.N")
}

// http is accepted only for an address of this machine, the same rule the installer applies when it downloads: how a build is tried at home before it
// is published. Any other http address, and any other scheme, is still refused.
func TestARelease_AcceptsHTTPOnlyOnTheLoopback(t *testing.T) {
	for _, host := range []string{"127.0.0.1:8765", "localhost:8765", "[::1]:8765"} {
		m := strings.Replace(validRelease, `https://github.com`, `http://`+host, 1)
		if err := components.Validate(parse(t, m), components.Release); err != nil {
			t.Errorf("%s: %v", host, err)
		}
	}
	for _, bad := range []string{`http://github.com`, `http://127.0.0.1.evil.example`, `http://localhost.evil.example`, `http://192.168.1.10`, `ftp://127.0.0.1`, `file://`} {
		m := strings.Replace(validRelease, `https://github.com`, bad, 1)
		mustFail(t, m, components.Release, "not an https URL")
	}
}

func TestASourceManifestMayHaveBuiltEntriesWithoutHash(t *testing.T) {
	src := `{"release": "", "components": [{"id": "sd", "engine": "sd", "system": "linux", "arch": "x64", "variant": "cpu", "version": "7867f6d",
	  "origin": "built", "licence": {"spdx": "MIT", "notice": "LICENSES/x.txt"}, "evidence": "not-measured"}]}`
	if err := components.Validate(parse(t, src), components.Source); err != nil {
		t.Fatal(err)
	}
	mustFail(t, src, components.Release, "is not components-YYYY.MM.N")
	// an upstream pin always has its hash, even in the source
	up := strings.Replace(src, `"origin": "built"`, `"origin": "upstream"`, 1)
	mustFail(t, up, components.Source, "not an https URL")
}

func TestALicenceIsRequired(t *testing.T) {
	m := strings.Replace(validRelease, `"spdx": "MIT", "notice": "LICENSES/stable-diffusion.cpp.txt"`, `"notice": "LICENSES/stable-diffusion.cpp.txt"`, 1)
	mustFail(t, m, components.Release, "no licence")
	m = strings.Replace(validRelease, `, "notice": "LICENSES/stable-diffusion.cpp.txt"`, ``, 1)
	mustFail(t, m, components.Release, "needs the notice file")
}

func TestUnknownFieldsAreRefused(t *testing.T) {
	if _, err := components.Parse([]byte(`{"release": "", "components": [], "extra": 1}`)); err == nil {
		t.Fatal("an unknown field was accepted")
	}
}

func tableOf(rows ...capability.Row) capability.Table { return rows }

func row(engine string, backends ...string) capability.Row {
	return capability.Row{ID: engine + "." + strings.Join(backends, ""), Engine: engine, Backends: backends}
}

func TestABackendOfTheTableWithoutAnEntry(t *testing.T) {
	m := parse(t, validRelease) // sd: cuda and cpu
	err := components.CheckAgainstTable(m, tableOf(row("sd", "cuda", "cpu", "vulkan")))
	if err == nil || !strings.Contains(err.Error(), "lists vulkan for sd and the manifest has no entry") {
		t.Fatalf("got %v", err)
	}
}

// An engine that is built on the machine (Ideogram's own sd) is in the table and has no entry in the manifest.
func TestALocalEngineOfTheTableNeedsNoEntry(t *testing.T) {
	m := parse(t, validRelease)
	if err := components.CheckAgainstTable(m, tableOf(row("sd", "cuda", "cpu"), row("sd-ideogram", "cuda"))); err != nil {
		t.Fatalf("got %v", err)
	}
	if err := components.CheckAgainstTable(m, tableOf(row("sd", "cuda", "cpu"), row("whisper", "cpu"))); err == nil {
		t.Fatal("another engine without an entry is still refused")
	}
}

func TestABackendOfTheManifestThatTheTableDoesNotList(t *testing.T) {
	m := parse(t, validRelease)
	err := components.CheckAgainstTable(m, tableOf(row("sd", "cuda")))
	if err == nil || !strings.Contains(err.Error(), "does not list cpu for sd") {
		t.Fatalf("got %v", err)
	}
	err = components.CheckAgainstTable(m, tableOf(row("whisper", "cpu")))
	if err == nil || !strings.Contains(err.Error(), `engine "sd" is not in the capability table`) {
		t.Fatalf("got %v", err)
	}
}

func TestManifestAndTableAgree(t *testing.T) {
	if err := components.CheckAgainstTable(parse(t, validRelease), tableOf(row("sd", "cuda", "cpu"))); err != nil {
		t.Fatal(err)
	}
}

func TestSkippedEnginesNeedNoEntries(t *testing.T) {
	m := parse(t, validRelease)
	tbl := tableOf(row("sd", "cuda", "cpu"), row("piper", "cpu"))
	if err := components.CheckAgainstTable(m, tbl); err == nil {
		t.Fatal("piper has no entry and nothing said so")
	}
	if err := components.CheckAgainstTable(m, tbl, "piper"); err != nil {
		t.Fatal(err)
	}
}

// The manifest kept in the repository is valid and says what the capability table says.
func TestTheSourceManifestMatchesTheCapabilityTable(t *testing.T) {
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err := components.CheckAgainstTable(m, table); err != nil {
		t.Fatal(err)
	}
}

// Stable Fast 3D is never built by the workflow, and the libtorch of the services is fetched from NuGet, not published.
func TestTheSourceManifestHoldsNoStableFast3DAndNoPublishedLibtorch(t *testing.T) {
	m, _ := components.LoadSource()
	for _, e := range m.Components {
		if strings.Contains(strings.ToLower(e.ID), "sf3d") || strings.Contains(strings.ToLower(e.ID), "stable-fast") {
			t.Errorf("%s: Stable Fast 3D is a local build only", e.Key())
		}
		if e.ID == "libtorch" && e.Origin != components.OriginNuGet {
			t.Errorf("%s: libtorch comes from NuGet", e.Key())
		}
	}
}

func TestSupportProgramsNeedNoRowInTheTable(t *testing.T) {
	src := `{"release": "", "components": [{"id": "ffmpeg", "engine": "ffmpeg", "system": "windows", "arch": "x64", "variant": "cpu", "version": "7.1",
	  "origin": "upstream", "url": "https://example.com/ffmpeg", "sha256": "` + strings.Repeat("a", 64) + `", "licence": {"spdx": "GPL-3.0-or-later"}, "evidence": "not-measured"}]}`
	if err := components.CheckAgainstTable(parse(t, src), tableOf(row("sd", "cpu")), "sd"); err != nil {
		t.Fatal(err)
	}
}

// The hashes the scripts pin for Linux (they download from the same owners) are the ones of the manifest: two copies of one fact.
func TestTheManifestAgreesWithTheHashesTheScriptsPin(t *testing.T) {
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	sha := func(id, system string) string {
		for _, e := range m.Components {
			if e.ID == id && e.System == system {
				return e.SHA256
			}
		}
		t.Fatalf("no %s entry for %s", id, system)
		return ""
	}
	for _, c := range []struct{ id, script, pattern string }{
		{"chrome", "get-chrome.sh", `PINNED_SHA256="([0-9a-f]{64})"`},
		{"piper", "get-piper.sh", `PIPER_PINNED_SHA256="([0-9a-f]{64})"`},
		{"realesrgan", "get-upscalers.sh", `REALESRGAN_SHA="([0-9a-f]{64})"`},
		{"rife", "get-upscalers.sh", `RIFE_SHA="([0-9a-f]{64})"`},
	} {
		b, err := os.ReadFile("../../scripts/" + c.script)
		if err != nil {
			t.Fatal(err)
		}
		mm := regexp.MustCompile(c.pattern).FindSubmatch(b)
		if mm == nil {
			t.Fatalf("%s: no %s", c.script, c.pattern)
		}
		if got := sha(c.id, "linux"); got != string(mm[1]) {
			t.Errorf("%s: the manifest has %s and %s pins %s", c.id, got, c.script, mm[1])
		}
	}
}

// GSAP is a set of one file: the hash and the version the script pins are the ones of the manifest, for the three systems.
func TestTheManifestAgreesWithTheGSAPTheScriptPins(t *testing.T) {
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../scripts/get-gsap.sh")
	if err != nil {
		t.Fatal(err)
	}
	sha := regexp.MustCompile(`(?m)^SHA256="([0-9a-f]{64})"`).FindSubmatch(b)
	ver := regexp.MustCompile(`(?m)^VERSION="([^"]+)"`).FindSubmatch(b)
	if sha == nil || ver == nil {
		t.Fatal("get-gsap.sh pins no SHA256 or VERSION")
	}
	n := 0
	for _, e := range m.Components {
		if e.ID != "gsap" {
			continue
		}
		n++
		if e.Version != string(ver[1]) || len(e.Files) != 1 || e.Files[0].SHA256 != string(sha[1]) || e.Files[0].Path != "gsap.min.js" || !strings.Contains(e.Files[0].URL, "gsap@"+string(ver[1])+"/") {
			t.Errorf("%s: the manifest has %s %+v and get-gsap.sh pins %s %s", e.Key(), e.Version, e.Files, ver[1], sha[1])
		}
	}
	if n != 3 {
		t.Errorf("%d entries of gsap, one for each system", n)
	}
}

func TestCUDACoverSaysWhatAnArchiveDoesForACard(t *testing.T) {
	archs := []string{"75", "80", "86", "89", "120"}
	for _, c := range []struct {
		cap  string
		want components.Cover
	}{
		{"7.5", components.CoverNative}, {"8.0", components.CoverNative}, {"8.6", components.CoverNative}, // an RTX 3060 is 8.6
		{"8.9", components.CoverNative}, {"12.0", components.CoverNative}, // the 4070 and the 5060
		{"8.7", components.CoverPTX}, {"11.0", components.CoverPTX}, // between two built architectures
		{"12.1", components.CoverNewer}, {"13.0", components.CoverNewer}, // above the newest built
		{"6.1", components.CoverNone}, {"5.2", components.CoverNone}, {"7.0", components.CoverNone}, // Pascal, Maxwell, Volta
		{"", components.CoverUnknown}, {"[N/A]", components.CoverUnknown}, {"8", components.CoverUnknown},
	} {
		if got := components.CUDACover(archs, c.cap); got != c.want {
			t.Errorf("capability %q: %v, want %v", c.cap, got, c.want)
		}
	}
	if components.CUDACover(nil, "8.6") != components.CoverUnknown {
		t.Error("an archive with no architectures says nothing")
	}
}

func TestOnlyBuiltCUDAArchivesListTheirArchitectures(t *testing.T) {
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	bad := m
	bad.Components = append([]components.Entry(nil), m.Components...)
	for i, e := range bad.Components {
		if e.Origin == components.OriginBuilt && e.Variant == "cuda" {
			bad.Components[i].CudaArchs = nil // a CUDA archive that does not say what it was built for
			break
		}
	}
	if err := components.Validate(bad, components.Source); err == nil || !strings.Contains(err.Error(), "cuda_archs") {
		t.Errorf("a built CUDA archive without architectures: %v", err)
	}
}

func TestAnEntryThatIsASetOfFilesPinsEachOne(t *testing.T) {
	const hash = "96c01b81f44a3290e2b4532f55e2c9534b2adc43273a19f3756b2cb41f0fd0b6"
	entry := func(files string, extra string) string {
		return `{"release": "", "components": [{"id": "gsap", "engine": "chrome", "system": "linux", "arch": "x64", "variant": "cpu", "version": "3.13.0", "origin": "upstream",
		` + extra + ` "files": ` + files + `, "licence": {"spdx": "LicenseRef-GSAP-Standard-No-Charge"}, "evidence": "not-measured"}]}`
	}
	file := func(path, url, sha string) string {
		return `[{"path": "` + path + `", "url": "` + url + `", "sha256": "` + sha + `"}]`
	}
	for name, c := range map[string]struct {
		files, extra, want string
	}{
		"ok":                {file("gsap.min.js", "https://cdn.jsdelivr.net/npm/gsap@3.13.0/dist/gsap.min.js", hash), "", ""},
		"nested path":       {file("cdn/npm/x.js", "https://cdn.jsdelivr.net/x.js", hash), "", ""},
		"no hash":           {file("gsap.min.js", "https://cdn.jsdelivr.net/x.js", ""), "", "no SHA-256"},
		"http":              {file("gsap.min.js", "http://cdn.jsdelivr.net/x.js", hash), "", "not an https URL"},
		"leaves its folder": {file("../bin/evil", "https://cdn.jsdelivr.net/x.js", hash), "", "not a plain relative path"},
		"absolute":          {file("/etc/x", "https://cdn.jsdelivr.net/x.js", hash), "", "not a plain relative path"},
		"url of its own":    {file("a.js", "https://cdn.jsdelivr.net/x.js", hash), `"url": "https://x.example/a.js",`, "no URL or SHA-256 of its own"},
		"twice":             {`[{"path": "a.js", "url": "https://x.example/a.js", "sha256": "` + hash + `"}, {"path": "a.js", "url": "https://x.example/b.js", "sha256": "` + hash + `"}]`, "", "listed twice"},
	} {
		_, err := parseValid(entry(c.files, c.extra))
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: want an error with %q, got %v", name, c.want, err)
		}
	}
}

func TestAnEntryMayNameAListTheProgramCarriesButOnlyOneThatExists(t *testing.T) {
	src := func(list string) string {
		return `{"release": "", "components": [{"id": "hyperframes-libs", "engine": "chrome", "system": "linux", "arch": "x64", "variant": "cpu", "version": "1", "origin": "upstream",
		"list": "` + list + `", "licence": {"spdx": "MIT"}, "evidence": "not-measured"}]}`
	}
	if _, err := parseValid(src(components.ListHyperframesLibs)); err != nil {
		t.Errorf("the list the program carries: %v", err)
	}
	if _, err := parseValid(src("other")); err == nil || !strings.Contains(err.Error(), "not one the program carries") {
		t.Errorf("a list that does not exist: %v", err)
	}
}

// parseValid reads a source manifest and validates it.
func parseValid(src string) (components.Manifest, error) {
	m, err := components.Parse([]byte(src))
	if err != nil {
		return m, err
	}
	return m, components.Validate(m, components.Source)
}
