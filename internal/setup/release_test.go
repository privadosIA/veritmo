package setup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/components"
)

func releaseManifestJSON(t *testing.T) []byte {
	t.Helper()
	data := []byte(`{"release":"components-2026.12.1","components":[{"id":"whisper-cli","engine":"whisper","system":"linux","arch":"x64","variant":"cpu",` +
		`"version":"abc","origin":"built","url":"https://github.com/privadosIA/veritmo/releases/download/components-2026.12.1/whisper-cli-linux-x64-cpu.tar.gz",` +
		`"sha256":"` + strings.Repeat("a", 64) + `","size":1000,"licence":{"spdx":"MIT","notice":"LICENSES/whisper.txt"},"evidence":"not-measured"}]}`)
	if _, _, err := parseRelease(data, "test"); err != nil {
		t.Fatalf("the fixture is not a valid release manifest: %v", err)
	}
	return data
}

func TestParseLock(t *testing.T) {
	sum := strings.Repeat("0123456789abcdef", 4)
	tag, got, ok := ParseLock("# comment\n# another\ncomponents-2026.12.1 " + sum + "\n")
	if !ok || tag != "components-2026.12.1" || got != sum {
		t.Errorf("%q %q %v", tag, got, ok)
	}
	for _, bad := range []string{"", "# no release has been made yet\n", "components-2026.12.1 short\n", "v0.1.0 " + sum + "\n"} {
		if _, _, ok := ParseLock(bad); ok {
			t.Errorf("%q is not a lock", bad)
		}
	}
}

func lockFile(t *testing.T, tag, sum string) string {
	p := filepath.Join(t.TempDir(), "components.lock")
	if err := os.WriteFile(p, []byte("# x\n"+tag+" "+sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadReleaseChecksTheHashOfTheLock(t *testing.T) {
	data := releaseManifestJSON(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/components-2026.12.1/components.json" {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	m, label, err := LoadRelease(context.Background(), nil, lockFile(t, "components-2026.12.1", sum256(data)), "", srv.URL)
	if err != nil || label != "components-2026.12.1" || len(m.Components) != 1 {
		t.Fatalf("%v %q %+v", err, label, m)
	}
	_, _, err = LoadRelease(context.Background(), nil, lockFile(t, "components-2026.12.1", strings.Repeat("0", 64)), "", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "does not match the hash") {
		t.Errorf("a manifest that is not the locked one: %v", err)
	}
	_, _, err = LoadRelease(context.Background(), nil, lockFile(t, "components-2027.01.1", sum256(data)), "", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "cannot download") {
		t.Errorf("a release that does not exist: %v", err)
	}
	_, _, err = LoadRelease(context.Background(), nil, filepath.Join(t.TempDir(), "nope.lock"), "", srv.URL)
	if err == nil || !strings.Contains(err.Error(), "components.lock") {
		t.Errorf("no lock: %v", err)
	}
	empty := filepath.Join(t.TempDir(), "components.lock")
	os.WriteFile(empty, []byte("# No components release has been made yet\n"), 0o644)
	if _, _, err := LoadRelease(context.Background(), nil, empty, "", srv.URL); err == nil || !strings.Contains(err.Error(), "no components release") {
		t.Errorf("a lock with no release: %v", err)
	}
}

func TestLoadManifestFileNeedsACompleteRelease(t *testing.T) {
	p := filepath.Join(t.TempDir(), "components.json")
	os.WriteFile(p, releaseManifestJSON(t), 0o644)
	if m, _, err := LoadManifestFile(p); err != nil || m.Release != "components-2026.12.1" {
		t.Errorf("%v %+v", err, m)
	}
	// the source manifest has no URLs or hashes: it is not an installable release
	src, _ := components.LoadSource()
	_ = src
	os.WriteFile(p, []byte(`{"release":"","components":[]}`), 0o644)
	if _, _, err := LoadManifestFile(p); err == nil {
		t.Error("a manifest without a release name is not installable")
	}
	if _, _, err := LoadManifestFile(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("a file that does not exist")
	}
}

func TestEnvValue(t *testing.T) {
	dir := t.TempDir()
	if got := envValue(dir, "SERVER_PORT", "4666"); got != "4666" {
		t.Errorf("no .env: %q", got)
	}
	os.WriteFile(filepath.Join(dir, ".env"), []byte("BIND=127.0.0.1\nSERVER_PORT=4700\nEMPTY=\n"), 0o600)
	if got := envValue(dir, "SERVER_PORT", "4666"); got != "4700" {
		t.Errorf("%q", got)
	}
	if got := envValue(dir, "EMPTY", "x"); got != "x" {
		t.Errorf("an empty value is the default: %q", got)
	}
}

func TestLoadBundledManifestHoldsTheLockToItsHash(t *testing.T) {
	data := releaseManifestJSON(t)
	mf := filepath.Join(t.TempDir(), "components.json")
	if err := os.WriteFile(mf, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if m, _, err := LoadBundledManifest(lockFile(t, "components-2026.12.1", sum256(data)), mf); err != nil || len(m.Components) != 1 {
		t.Fatalf("the manifest the lock names: %v", err)
	}
	if _, _, err := LoadBundledManifest(lockFile(t, "components-2026.12.1", strings.Repeat("0", 64)), mf); err == nil || !strings.Contains(err.Error(), "not the manifest of components-2026.12.1") {
		t.Errorf("another manifest than the lock's must be refused: %v", err)
	}
	// no release recorded (a trial archive): the one that came with the program stands
	empty := filepath.Join(t.TempDir(), "components.lock")
	os.WriteFile(empty, []byte("# no release yet\n"), 0o644)
	if _, _, err := LoadBundledManifest(empty, mf); err != nil {
		t.Errorf("with no release in the lock: %v", err)
	}
	if _, _, err := LoadBundledManifest(empty, filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Error("a manifest that is not there is an error")
	}
}
