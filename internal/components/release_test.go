package components_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/components"
)

const srcManifest = `{"release": "", "components": [
  {"id": "sd", "engine": "sd", "system": "linux", "arch": "x64", "variant": "cpu", "version": "7867f6d", "origin": "built",
   "licence": {"spdx": "MIT", "notice": "LICENSES/sd.txt"}, "evidence": "not-measured"},
  {"id": "sd", "engine": "sd", "system": "windows", "arch": "x64", "variant": "cpu", "version": "7867f6d", "origin": "built",
   "licence": {"spdx": "MIT", "notice": "LICENSES/sd.txt"}, "evidence": "not-measured"}
]}`

func frag(system, file, sum string) components.Fragment {
	return components.Fragment{ID: "sd", System: system, Arch: "x64", Variant: "cpu", File: file, SHA256: sum, Size: 10}
}

var sum1 = strings.Repeat("a", 64)
var sum2 = strings.Repeat("b", 64)

func TestAssembleFillsURLHashAndSize(t *testing.T) {
	m, err := components.Assemble(parse(t, srcManifest), []components.Fragment{frag("linux", "sd-linux-x64-cpu.tar.gz", sum1), frag("windows", "sd-windows-x64-cpu.tar.gz", sum2)},
		"components-2026.12.1", "privadosIA/veritmo")
	if err != nil {
		t.Fatal(err)
	}
	e := m.Components[1]
	if e.URL != "https://github.com/privadosIA/veritmo/releases/download/components-2026.12.1/sd-windows-x64-cpu.tar.gz" || e.SHA256 != sum2 || e.Size != 10 {
		t.Fatalf("%+v", e)
	}
	if m.Release != "components-2026.12.1" {
		t.Fatal(m.Release)
	}
	if err := components.Validate(m, components.Release); err != nil {
		t.Fatal(err)
	}
}

func TestAssembleAtPutsTheArchivesWhereTheyAreServed(t *testing.T) {
	frs := []components.Fragment{frag("linux", "sd-linux-x64-cpu.tar.gz", sum1), frag("windows", "sd-windows-x64-cpu.tar.gz", sum2)}
	m, err := components.AssembleAt(parse(t, srcManifest), frs, "components-2026.12.1", "http://127.0.0.1:8765/")
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Components[1].URL; got != "http://127.0.0.1:8765/sd-windows-x64-cpu.tar.gz" {
		t.Fatalf("url = %q", got)
	}
	// from an address that is not this machine's, plain http is not a release
	if _, err := components.AssembleAt(parse(t, srcManifest), frs, "components-2026.12.1", "http://example.com/x"); err == nil {
		t.Error("a release served over http from another machine was accepted")
	}
}

func TestAssembleRefusesAnEntryWithoutAnArchiveAndTheReverse(t *testing.T) {
	_, err := components.Assemble(parse(t, srcManifest), []components.Fragment{frag("linux", "a.tar.gz", sum1)}, "components-2026.12.1", "o/r")
	if err == nil || !strings.Contains(err.Error(), "sd/windows/x64/cpu: no archive was built") {
		t.Fatalf("got %v", err)
	}
	extra := components.Fragment{ID: "whisper-cli", System: "linux", Arch: "x64", Variant: "cpu", File: "w.tar.gz", SHA256: sum1, Size: 1}
	_, err = components.Assemble(parse(t, srcManifest), []components.Fragment{frag("linux", "a.tar.gz", sum1), frag("windows", "b.tar.gz", sum2), extra}, "components-2026.12.1", "o/r")
	if err == nil || !strings.Contains(err.Error(), "an archive was built that the manifest does not describe") {
		t.Fatalf("got %v", err)
	}
	_, err = components.Assemble(parse(t, srcManifest), []components.Fragment{frag("linux", "a", sum1), frag("linux", "b", sum1)}, "components-2026.12.1", "o/r")
	if err == nil || !strings.Contains(err.Error(), "two archives were built") {
		t.Fatalf("got %v", err)
	}
}

func TestAssembleNeedsAReleaseNameAndARepository(t *testing.T) {
	frs := []components.Fragment{frag("linux", "a", sum1), frag("windows", "b", sum2)}
	if _, err := components.Assemble(parse(t, srcManifest), frs, "latest", "o/r"); err == nil {
		t.Fatal("a release called latest was accepted")
	}
	if _, err := components.Assemble(parse(t, srcManifest), frs, "components-2026.12.1", "norepo"); err == nil {
		t.Fatal("a repository without owner was accepted")
	}
}

func TestReadFragments(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sd-linux-x64-cpu")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"sd","system":"linux","arch":"x64","variant":"cpu","file":"sd-linux-x64-cpu.tar.gz","sha256":"` + sum1 + `","size":10}`
	if err := os.WriteFile(filepath.Join(sub, "sd-linux-x64-cpu.fragment.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "sd-linux-x64-cpu.tar.gz"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	fr, err := components.ReadFragments(dir)
	if err != nil || len(fr) != 1 || fr[0].File != "sd-linux-x64-cpu.tar.gz" {
		t.Fatalf("%v %+v", err, fr)
	}
}

func upstreamServer(t *testing.T, body string) (*httptest.Server, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gone" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	h := sha256.Sum256([]byte(body))
	return srv, hex.EncodeToString(h[:])
}

func upstreamManifest(url, sum string) components.Manifest {
	return components.Manifest{Release: "components-2026.12.1", Components: []components.Entry{
		{ID: "piper", Engine: "piper", System: "linux", Arch: "x64", Variant: "cpu", Version: "2023.11.14-2", Origin: components.OriginUpstream,
			URL: url, SHA256: sum, Licence: components.Licence{SPDX: "MIT"}, Evidence: "not-measured"},
		{ID: "sd", Engine: "sd", System: "linux", Arch: "x64", Variant: "cpu", Version: "x", Origin: components.OriginBuilt,
			URL: "https://example.invalid/never-fetched", SHA256: sum1, Size: 1, Licence: components.Licence{SPDX: "MIT", Notice: "n"}, Evidence: "not-measured"},
	}}
}

func TestVerifyUpstreamAcceptsTheSameFileAndNamesAChangedOne(t *testing.T) {
	srv, sum := upstreamServer(t, "the piper archive")
	if err := components.VerifyUpstream(context.Background(), upstreamManifest(srv.URL+"/piper.tar.gz", sum), srv.Client()); err != nil {
		t.Fatal(err)
	}
	err := components.VerifyUpstream(context.Background(), upstreamManifest(srv.URL+"/piper.tar.gz", sum1), srv.Client())
	if err == nil || !strings.Contains(err.Error(), "piper/linux/x64/cpu: upstream file changed") {
		t.Fatalf("got %v", err)
	}
	err = components.VerifyUpstream(context.Background(), upstreamManifest(srv.URL+"/gone", sum), srv.Client())
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("got %v", err)
	}
}

// The files of a set (GSAP) and the ones of a list the program carries (the libraries of the blocks) are downloaded and compared too: Inter's "latest" moved, and
// the list that pinned it stayed wrong until somebody tried to install it.
func TestVerifyUpstreamChecksTheFilesOfASetAndTheOnesOfAList(t *testing.T) {
	srv, sum := upstreamServer(t, "the gsap file")
	set := func(sha string) components.Manifest {
		return components.Manifest{Components: []components.Entry{{ID: "gsap", Engine: "chrome", System: "linux", Arch: "x64", Variant: "cpu", Origin: components.OriginUpstream,
			Files: []components.File{{Path: "gsap.min.js", URL: srv.URL + "/piper.tar.gz", SHA256: sha}}}}}
	}
	if err := components.VerifyUpstream(context.Background(), set(sum), srv.Client()); err != nil {
		t.Fatal(err)
	}
	err := components.VerifyUpstream(context.Background(), set(sum1), srv.Client())
	if err == nil || !strings.Contains(err.Error(), "gsap/linux/x64/cpu:gsap.min.js: upstream file changed") {
		t.Fatalf("a file of a set that changed: %v", err)
	}

	list := components.Manifest{Components: []components.Entry{
		{ID: "hyperframes-libs", Engine: "chrome", System: "linux", Arch: "x64", Variant: "cpu", Origin: components.OriginUpstream, List: components.ListHyperframesLibs},
		{ID: "hyperframes-libs", Engine: "chrome", System: "windows", Arch: "x64", Variant: "cpu", Origin: components.OriginUpstream, List: components.ListHyperframesLibs}}}
	if err := components.VerifyUpstream(context.Background(), list, srv.Client()); err == nil || !strings.Contains(err.Error(), "was not given to check") {
		t.Fatalf("a list nobody gave: %v", err)
	}
	pins := func(sha string) map[string][]components.Pin {
		return map[string][]components.Pin{components.ListHyperframesLibs: {{Key: "inter@latest/latin-500.woff2", URL: srv.URL + "/piper.tar.gz", SHA256: sha}}}
	}
	if err := components.VerifyUpstreamWith(context.Background(), list, srv.Client(), pins(sum)); err != nil {
		t.Fatal(err)
	}
	err = components.VerifyUpstreamWith(context.Background(), list, srv.Client(), pins(sum1))
	if err == nil || !strings.Contains(err.Error(), "inter@latest/latin-500.woff2: upstream file changed") || strings.Count(err.Error(), "upstream file changed") != 1 {
		t.Fatalf("a file of a list that changed, said once for the three systems: %v", err)
	}
}
