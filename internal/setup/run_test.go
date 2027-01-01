package setup

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"veritmo/internal/components"
)

func init() { defaultRetryDelay = time.Millisecond } // a download that is cut is tried again at once in the tests

type entry struct {
	name string
	body string
	mode int64
}

func tarGz(t *testing.T, files ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(f.body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipOf(t *testing.T, files ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		h.SetMode(os.FileMode(f.mode))
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f.body))
	}
	zw.Close()
	return buf.Bytes()
}

func sum256(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func sum512(b []byte) string { s := sha512.Sum512(b); return base64.StdEncoding.EncodeToString(s[:]) }

// server serves the files of a test and counts the requests of each path.
type fileServer struct {
	*httptest.Server
	mu    sync.Mutex
	files map[string][]byte
	hits  map[string]int
	cut   map[string]bool
	// etags: the ETag a path answers with; noRange: paths whose server ignores Range; ranges: the Range headers each path received
	cutOnce map[string]bool
	etags   map[string]string
	noRange map[string]bool
	ranges  map[string][]string
}

func newServer(t *testing.T) *fileServer {
	t.Helper()
	s := &fileServer{files: map[string][]byte{}, hits: map[string]int{}, cut: map[string]bool{}, cutOnce: map[string]bool{}, etags: map[string]string{}, noRange: map[string]bool{}, ranges: map[string][]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		body, ok := s.files[r.URL.Path]
		cut := s.cut[r.URL.Path]
		if cut && s.cutOnce[r.URL.Path] { // cut this request only: the next one is served
			s.cut[r.URL.Path] = false
		}
		s.hits[r.URL.Path]++
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.mu.Lock()
		etag, noRange := s.etags[r.URL.Path], s.noRange[r.URL.Path]
		if rg := r.Header.Get("Range"); rg != "" {
			s.ranges[r.URL.Path] = append(s.ranges[r.URL.Path], rg)
		}
		s.mu.Unlock()
		if !cut {
			if etag != "" {
				w.Header().Set("ETag", etag)
			}
			if noRange { // a server that does not take ranges: the whole file, whatever was asked
				r.Header.Del("Range")
				r.Header.Del("If-Range")
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
			return
		}
		w.Header().Set("Content-Length", itoa(len(body)))
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		if cut { // say how long it is and stop half way: the connection is cut
			w.Write(body[:len(body)/2])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			hj, _ := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			conn.Close()
			return
		}
		w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s
}

func itoa(n int) string { return strconv.Itoa(n) }

func (s *fileServer) set(path string, b []byte)  { s.mu.Lock(); s.files[path] = b; s.mu.Unlock() }
func (s *fileServer) setCut(path string, v bool) { s.mu.Lock(); s.cut[path] = v; s.mu.Unlock() }
func (s *fileServer) setCutOnce(path string) {
	s.mu.Lock()
	s.cut[path], s.cutOnce[path] = true, true
	s.mu.Unlock()
}
func (s *fileServer) setETag(path, v string)         { s.mu.Lock(); s.etags[path] = v; s.mu.Unlock() }
func (s *fileServer) setNoRange(path string, v bool) { s.mu.Lock(); s.noRange[path] = v; s.mu.Unlock() }
func (s *fileServer) rangesOf(path string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ranges[path]...)
}
func (s *fileServer) count(path string) int { s.mu.Lock(); defer s.mu.Unlock(); return s.hits[path] }

func planOf(dir string, items ...Item) Plan {
	return Plan{Dir: dir, System: "linux", Arch: "x64", Items: items}
}

func events() (*[]Progress, func(Progress)) {
	var mu sync.Mutex
	var got []Progress
	return &got, func(p Progress) { mu.Lock(); got = append(got, p); mu.Unlock() }
}

func phases(ps []Progress, item string) []string {
	var out []string
	for _, p := range ps {
		if p.Item == item && (len(out) == 0 || out[len(out)-1] != p.Phase) {
			out = append(out, p.Phase)
		}
	}
	return out
}

func TestRunInstallsAVerifiedArchiveAndSkipsItTheNextTime(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"sd", "#!/bin/sh\necho sd\n", 0o755}, entry{"LICENSES/sd.txt", "MIT", 0o644})
	s.set("/sd.tar.gz", arc)
	dir := t.TempDir()
	it := Item{Kind: "archive", ID: "sd", Variant: "cpu", URL: s.URL + "/sd.tar.gz", SHA256: sum256(arc), Dest: "bin"}
	got, progress := events()
	if err := Run(context.Background(), planOf(dir, it), Options{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, "bin", "sd"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
		t.Errorf("the program must stay executable: %v", fi.Mode())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "bin", "LICENSES", "sd.txt")); string(b) != "MIT" {
		t.Errorf("the licence travels with it: %q", b)
	}
	if ph := phases(*got, "archive/sd/cpu"); strings.Join(ph, ",") != "download,verify,unpack,done" {
		t.Errorf("the phases of the step: %v", ph)
	}
	if _, err := os.Stat(filepath.Join(dir, ".partial")); err == nil {
		t.Error("the staging folder is removed when everything is installed")
	}
	st := loadState(dir)
	if _, ok := st.Items["archive/sd/cpu"]; !ok {
		t.Errorf("the state records it: %+v", st)
	}
	// a second run downloads nothing
	got2, progress2 := events()
	if err := Run(context.Background(), planOf(dir, it), Options{Progress: progress2}); err != nil {
		t.Fatal(err)
	}
	if s.count("/sd.tar.gz") != 1 {
		t.Errorf("downloaded %d times", s.count("/sd.tar.gz"))
	}
	if ph := phases(*got2, "archive/sd/cpu"); strings.Join(ph, ",") != "skipped" {
		t.Errorf("second run: %v", ph)
	}
}

func TestRunDoesNotUnpackACorruptedDownloadAndRetryingWorks(t *testing.T) {
	s := newServer(t)
	good := tarGz(t, entry{"sd", "real program", 0o755})
	bad := tarGz(t, entry{"sd", "tampered program", 0o755})
	s.set("/sd.tar.gz", bad)
	dir := t.TempDir()
	it := Item{Kind: "archive", ID: "sd", Variant: "cpu", URL: s.URL + "/sd.tar.gz", SHA256: sum256(good), Dest: "bin"}
	got, progress := events()
	err := Run(context.Background(), planOf(dir, it), Options{Progress: progress})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("a download that does not match its hash: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err == nil {
		t.Error("nothing of a corrupted archive may be unpacked")
	}
	if st := loadState(dir); len(st.Items) != 0 {
		t.Errorf("a failed step is not recorded: %+v", st)
	}
	if ph := phases(*got, "archive/sd/cpu"); ph[len(ph)-1] != PhaseFailed {
		t.Errorf("the step says it failed: %v", ph)
	}
	// the server now serves the right file: a new Run downloads it again and installs it
	s.set("/sd.tar.gz", good)
	if err := Run(context.Background(), planOf(dir, it), Options{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "bin", "sd")); string(b) != "real program" {
		t.Errorf("after the retry: %q", b)
	}
	if s.count("/sd.tar.gz") != 2 {
		t.Errorf("the retry downloads again: %d requests", s.count("/sd.tar.gz"))
	}
}

func TestRunReportsAnInterruptedDownloadAndResumesFromTheItemsThatAreDone(t *testing.T) {
	s := newServer(t)
	a := tarGz(t, entry{"whisper-cli", "w", 0o755})
	b := tarGz(t, entry{"demucs", "d", 0o755})
	s.set("/a.tar.gz", a)
	s.set("/b.tar.gz", b)
	s.setCut("/b.tar.gz", true)
	dir := t.TempDir()
	ia := Item{Kind: "archive", ID: "whisper-cli", Variant: "cpu", URL: s.URL + "/a.tar.gz", SHA256: sum256(a), Dest: "bin"}
	ib := Item{Kind: "archive", ID: "demucs", Variant: "cpu", URL: s.URL + "/b.tar.gz", SHA256: sum256(b), Dest: "bin"}
	err := Run(context.Background(), planOf(dir, ia, ib), Options{})
	if err == nil || !strings.Contains(err.Error(), "demucs") {
		t.Fatalf("the connection was cut: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "whisper-cli")); err != nil {
		t.Error("the first item was finished and stays installed")
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "demucs")); err == nil {
		t.Error("the item that was cut is not installed")
	}
	s.setCut("/b.tar.gz", false)
	if err := Run(context.Background(), planOf(dir, ia, ib), Options{}); err != nil {
		t.Fatal(err)
	}
	if s.count("/a.tar.gz") != 1 {
		t.Errorf("the finished item is not downloaded again: %d", s.count("/a.tar.gz"))
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "demucs")); err != nil {
		t.Error("the retry installs the rest")
	}
}

func TestRunRefusesWhatHasNoHashAndWhatIsNotHTTPS(t *testing.T) {
	s := newServer(t)
	s.set("/x.tar.gz", tarGz(t, entry{"x", "x", 0o755}))
	dir := t.TempDir()
	err := Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "x", Variant: "cpu", URL: s.URL + "/x.tar.gz", Dest: "bin"}), Options{})
	if err == nil || !strings.Contains(err.Error(), "no SHA-256") {
		t.Errorf("an archive without a hash: %v", err)
	}
	err = Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "x", Variant: "cpu", URL: "http://example.com/x.tar.gz", SHA256: "00", Dest: "bin"}), Options{})
	if err == nil || !strings.Contains(err.Error(), "not https") {
		t.Errorf("plain http to another host: %v", err)
	}
	if s.count("/x.tar.gz") != 0 {
		t.Error("nothing is downloaded without a hash")
	}
}

func TestRunRefusesAPlanWithBlockers(t *testing.T) {
	p := planOf(t.TempDir())
	p.Blockers = []Problem{{Code: "no-disk"}}
	if err := Run(context.Background(), p, Options{}); err == nil {
		t.Error("a plan that does not fit is not run")
	}
}

func TestRunRejectsAnArchiveThatWritesOutsideItsFolder(t *testing.T) {
	s := newServer(t)
	evil := tarGz(t, entry{"../escaped.txt", "pwned", 0o644})
	s.set("/evil.tar.gz", evil)
	dir := t.TempDir()
	err := Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "evil", Variant: "cpu", URL: s.URL + "/evil.tar.gz", SHA256: sum256(evil), Dest: "bin"}), Options{})
	if err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Fatalf("a path that leaves the folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escaped.txt")); err == nil {
		t.Error("the file escaped")
	}
	zipEvil := zipOf(t, entry{"../../escaped.txt", "pwned", 0o644})
	s.set("/evil.zip", zipEvil)
	err = Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "evil2", Variant: "cpu", URL: s.URL + "/evil.zip", SHA256: sum256(zipEvil), Dest: "bin"}), Options{})
	if err == nil || !strings.Contains(err.Error(), "unsafe") {
		t.Errorf("a zip with a path that leaves the folder: %v", err)
	}
}

// The archives of a release are made with `tar -C dir .`: the first entry is the folder itself ("./") and the rest start with "./", with entries for
// the folders. It is the shape of every archive the components workflow publishes, and the unpacking must take it (it refused "./" as unsafe).
func TestRunUnpacksAnArchiveMadeWithTarOfTheCurrentFolder(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range []struct {
		name string
		dir  bool
		body string
		mode int64
	}{{"./", true, "", 0o755}, {"./sd", false, "program", 0o755}, {"./LICENSES/", true, "", 0o755}, {"./LICENSES/sd.txt", false, "MIT", 0o644}} {
		h := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.dir {
			h.Typeflag = tar.TypeDir
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if !e.dir {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	arc := buf.Bytes()

	s := newServer(t)
	s.set("/sd.tar.gz", arc)
	dir := t.TempDir()
	if err := Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "sd", Variant: "metal", URL: s.URL + "/sd.tar.gz", SHA256: sum256(arc), Dest: "bin"}), Options{}); err != nil {
		t.Fatalf("an archive made with tar of the current folder: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "bin", "sd")); err != nil || string(b) != "program" {
		t.Errorf("the program: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "bin", "LICENSES", "sd.txt")); err != nil || string(b) != "MIT" {
		t.Errorf("the licence: %q %v", b, err)
	}
	// the same in a zip
	z := zipOf(t, entry{"./", "", 0o755}, entry{"./tool", "x", 0o755})
	s.set("/tool.zip", z)
	if err := Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "tool", Variant: "cpu", URL: s.URL + "/tool.zip", SHA256: sum256(z), Dest: "bin"}), Options{}); err != nil {
		t.Errorf("a zip with the folder as its first entry: %v", err)
	}
}

func TestRunStripsTheFolderOfAnArchiveThatWrapsItsFiles(t *testing.T) {
	s := newServer(t)
	arc := zipOf(t, entry{"piper/piper", "bin", 0o755}, entry{"piper/espeak-ng-data/voices", "v", 0o644})
	s.set("/piper.zip", arc)
	dir := t.TempDir()
	if err := Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "piper", Variant: "cpu", URL: s.URL + "/piper.zip", SHA256: sum256(arc), Dest: "bin"}), Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "piper")); err != nil {
		t.Errorf("piper sits in bin/ itself: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "espeak-ng-data", "voices")); err != nil {
		t.Errorf("its data too: %v", err)
	}
	// chrome keeps its folder
	chrome := zipOf(t, entry{"chrome-linux64/chrome", "c", 0o755})
	s.set("/chrome.zip", chrome)
	if err := Run(context.Background(), planOf(dir, Item{Kind: "archive", ID: "chrome", Variant: "cpu", URL: s.URL + "/chrome.zip", SHA256: sum256(chrome), Dest: "bin/chrome-for-testing"}), Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "chrome-for-testing", "chrome-linux64", "chrome")); err != nil {
		t.Errorf("chrome keeps its folder: %v", err)
	}
}

func TestRunInstallsASingleFileProgram(t *testing.T) {
	s := newServer(t)
	body := []byte("#!/bin/sh\necho yt-dlp\n")
	s.set("/yt-dlp_linux", body)
	dir := t.TempDir()
	if err := Run(context.Background(), planOf(dir, Item{Kind: "file", ID: "yt-dlp", Variant: "cpu", URL: s.URL + "/yt-dlp_linux", SHA256: sum256(body), Dest: "bin"}), Options{}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, "bin", exe("yt-dlp")))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0 {
		t.Errorf("a program that was downloaded as a file must be made executable: %v", fi.Mode())
	}
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func TestRunInstallsLibtorchFromNuGetBesideEachServiceAndJoinsTheFragments(t *testing.T) {
	s := newServer(t)
	mk := func(files ...entry) []byte { return zipOf(t, files...) }
	p1 := mk(entry{"runtimes/linux-x64/native/libc10.so", "c10", 0o644}, entry{"lib/net8.0/Managed.dll", "managed", 0o644})
	prim := mk(entry{"runtimes/linux-x64/native/libtorch_cuda.so.primary", "AAA", 0o644})
	f1 := mk(entry{"runtimes/linux-x64/native/libtorch_cuda.so.fragment1", "BBB", 0o644})
	f2 := mk(entry{"runtimes/linux-x64/native/libtorch_cuda.so.fragment2", "CCC", 0o644})
	f10 := mk(entry{"runtimes/linux-x64/native/libtorch_cuda.so.fragment10", "ZZZ", 0o644})
	s.set("/nuget/libtorch-a/2.10.0/libtorch-a.2.10.0.nupkg", p1)
	s.set("/nuget/libtorch-b-primary/2.10.0/libtorch-b-primary.2.10.0.nupkg", prim)
	s.set("/nuget/libtorch-b-fragment1/2.10.0/libtorch-b-fragment1.2.10.0.nupkg", f1)
	s.set("/nuget/libtorch-b-fragment2/2.10.0/libtorch-b-fragment2.2.10.0.nupkg", f2)
	s.set("/nuget/libtorch-b-fragment10/2.10.0/libtorch-b-fragment10.2.10.0.nupkg", f10)
	pk := func(id string, b []byte) components.Package {
		return components.Package{ID: id, Version: "2.10.0", SHA512: sum512(b), Size: int64(len(b))}
	}
	lt := Item{Kind: "nuget", ID: "libtorch", Variant: "cuda", Dest: "bin/services", Packages: []components.Package{
		pk("libtorch-a", p1), pk("libtorch-b-primary", prim), pk("libtorch-b-fragment10", f10), pk("libtorch-b-fragment1", f1), pk("libtorch-b-fragment2", f2)}}
	svc := func(id string) Item {
		return Item{Kind: "file", ID: id, Variant: "managed", URL: s.URL + "/" + id + ".bin", SHA256: sum256([]byte(id)), Dest: "bin/services/" + id}
	}
	s.set("/heartmula.bin", []byte("heartmula"))
	s.set("/triposr.bin", []byte("triposr"))
	dir := t.TempDir()
	// the services are archives in the real plan; files stand in for them here
	if err := Run(context.Background(), planOf(dir, svc("heartmula"), svc("triposr"), lt), Options{NuGetBase: s.URL + "/nuget"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"heartmula", "triposr"} {
		d := filepath.Join(dir, "bin", "services", id)
		if b, _ := os.ReadFile(filepath.Join(d, "libc10.so")); string(b) != "c10" {
			t.Errorf("%s: libc10.so = %q", id, b)
		}
		if b, _ := os.ReadFile(filepath.Join(d, "libtorch_cuda.so")); string(b) != "AAABBBCCCZZZ" {
			t.Errorf("%s: the fragments are joined in order (1, 2, 10): %q", id, b)
		}
		if _, err := os.Stat(filepath.Join(d, "libtorch_cuda.so.primary")); err == nil {
			t.Errorf("%s: the pieces are removed once joined", id)
		}
		if _, err := os.Stat(filepath.Join(d, "Managed.dll")); err == nil {
			t.Errorf("%s: only the native libraries are taken from the packages", id)
		}
	}
}

func TestRunRefusesANuGetPackageThatDoesNotMatch(t *testing.T) {
	s := newServer(t)
	good := zipOf(t, entry{"runtimes/linux-x64/native/libc10.so", "c10", 0o644})
	s.set("/nuget/libtorch-a/2.10.0/libtorch-a.2.10.0.nupkg", zipOf(t, entry{"runtimes/linux-x64/native/libc10.so", "tampered", 0o644}))
	lt := Item{Kind: "nuget", ID: "libtorch", Variant: "cpu", Dest: "bin/services", Packages: []components.Package{{ID: "libtorch-a", Version: "2.10.0", SHA512: sum512(good)}}}
	svc := Item{Kind: "file", ID: "heartmula", Variant: "managed", URL: s.URL + "/h", SHA256: sum256([]byte("h")), Dest: "bin/services/heartmula"}
	s.set("/h", []byte("h"))
	dir := t.TempDir()
	err := Run(context.Background(), planOf(dir, svc, lt), Options{NuGetBase: s.URL + "/nuget"})
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("a package that does not match: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "services", "heartmula", "libc10.so")); err == nil {
		t.Error("nothing of it is installed")
	}
}

func TestRunStopsWhenTheContextIsCancelled(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"sd", "x", 0o755})
	s.set("/sd.tar.gz", arc)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dir := t.TempDir()
	err := Run(ctx, planOf(dir, Item{Kind: "archive", ID: "sd", Variant: "cpu", URL: s.URL + "/sd.tar.gz", SHA256: sum256(arc), Dest: "bin"}), Options{})
	if err == nil {
		t.Fatal("a cancelled install must stop")
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err == nil {
		t.Error("nothing is installed after a cancel")
	}
}

func TestRunDownloadsModelFilesAndLeavesTheOnesThatNeedAKey(t *testing.T) {
	s := newServer(t)
	s.set("/m/model.safetensors", []byte("weights"))
	dir := t.TempDir()
	model := Item{Kind: "model", ID: "tiny", Dest: "models", Files: modelFiles(s.URL+"/m/model.safetensors", "model.safetensors")}
	keyed := Item{Kind: "model", ID: "civ", Dest: "models", NeedsToken: "civitai", Files: modelFiles(s.URL+"/m/none", "civ.safetensors")}
	got, progress := events()
	if err := Run(context.Background(), planOf(dir, model, keyed), Options{Progress: progress}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "models", "model.safetensors")); string(b) != "weights" {
		t.Errorf("the model: %q", b)
	}
	if ph := phases(*got, "model/civ/"); len(ph) == 0 || ph[len(ph)-1] != PhaseSkipped {
		t.Errorf("a model that needs a key is skipped with a note: %v", ph)
	}
	if st := loadState(dir); len(st.Items) != 1 {
		t.Errorf("only the downloaded model is recorded: %+v", st.Items)
	}
}

func modelFiles(url, name string) []ModelFile { return []ModelFile{{Name: name, URL: url}} }

func TestRunTakesModelsFromTheLocalStoreAndKeepsWhatItDownloads(t *testing.T) {
	s := newServer(t)
	s.set("/m/big.gguf", []byte("from-the-net"))
	s.set("/m/new.gguf", []byte("fresh"))
	store := t.TempDir()
	if err := os.WriteFile(filepath.Join(store, "big.gguf"), []byte("from-the-sto"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	big := Item{Kind: "model", ID: "big", Dest: "models/music", Files: modelFiles(s.URL+"/m/big.gguf", "big.gguf")}
	fresh := Item{Kind: "model", ID: "fresh", Dest: "models", Files: modelFiles(s.URL+"/m/new.gguf", "new.gguf")}
	if err := Run(context.Background(), planOf(dir, big, fresh), Options{ModelsDir: store}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "models", "music", "big.gguf")); string(b) != "from-the-sto" {
		t.Errorf("a file the store has is not downloaded: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(store, "new.gguf")); string(b) != "fresh" {
		t.Errorf("a file that was downloaded is kept in the store: %q", b)
	}
	// without the store, everything comes from the net
	other := t.TempDir()
	if err := Run(context.Background(), planOf(other, big), Options{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(other, "models", "music", "big.gguf")); string(b) != "from-the-net" {
		t.Errorf("no store, no shortcut: %q", b)
	}
	// uninstalling the install's file does not touch the store (a hard link: the store keeps its own name)
	if err := os.Remove(filepath.Join(dir, "models", "music", "big.gguf")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(store, "big.gguf")); string(b) != "from-the-sto" {
		t.Errorf("the store survives: %q", b)
	}
}

func TestRunAsksTheMirrorFirstAndFallsBackToTheOwnAddress(t *testing.T) {
	origin, mirror := newServer(t), newServer(t)
	origin.set("/m/a.gguf", []byte("original-a"))
	origin.set("/m/b.gguf", []byte("original-b"))
	mirror.set("/a.gguf", []byte("mirrored-a"))
	a := Item{Kind: "model", ID: "a", Dest: "models", Files: modelFiles(origin.URL+"/m/a.gguf", "a.gguf")}
	b := Item{Kind: "model", ID: "b", Dest: "models", Files: modelFiles(origin.URL+"/m/b.gguf", "b.gguf")}
	dir := t.TempDir()
	if err := Run(context.Background(), planOf(dir, a, b), Options{ModelsMirror: mirror.URL}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "models", "a.gguf")); string(got) != "mirrored-a" {
		t.Errorf("the mirror has it: %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "models", "b.gguf")); string(got) != "original-b" {
		t.Errorf("the mirror does not have it: its own address: %q", got)
	}
	// a mirror that is down: no retries, the own address
	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	other := t.TempDir()
	if err := Run(context.Background(), planOf(other, a), Options{ModelsMirror: dead.URL}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(other, "models", "a.gguf")); string(got) != "original-a" {
		t.Errorf("a mirror that is down: %q", got)
	}
}

func TestRunSendsTheMirrorTokenToTheMirrorOnly(t *testing.T) {
	var seenByOrigin atomic.Value
	seenByOrigin.Store("")
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" {
			seenByOrigin.Store(a)
		}
		http.ServeContent(w, r, "m.gguf", time.Time{}, strings.NewReader("original"))
	}))
	defer origin.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead { // like Gitea's package registry
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("Authorization") != "token sekret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.ServeContent(w, r, "m.gguf", time.Now(), strings.NewReader("mirrored"))
	}))
	defer mirror.Close()
	m := Item{Kind: "model", ID: "m", Dest: "models", Files: modelFiles(origin.URL+"/m.gguf", "m.gguf")}

	dir := t.TempDir()
	if err := Run(context.Background(), planOf(dir, m), Options{ModelsMirror: mirror.URL, ModelsMirrorToken: "sekret"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "models", "m.gguf")); string(got) != "mirrored" {
		t.Errorf("with the token the mirror serves it: %q", got)
	}
	if a := seenByOrigin.Load().(string); a != "" {
		t.Errorf("the token must not reach any other address: %q", a)
	}
	// without the token the mirror refuses and the own address answers
	other := t.TempDir()
	if err := Run(context.Background(), planOf(other, m), Options{ModelsMirror: mirror.URL}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(other, "models", "m.gguf")); string(got) != "original" {
		t.Errorf("a mirror that refuses: %q", got)
	}
}

func TestRunChecksTheSizeAndTheHashOfWhatTheStoreAndTheMirrorGive(t *testing.T) {
	origin, mirror := newServer(t), newServer(t)
	good := []byte("the-right-file") // 14 bytes
	origin.set("/m/a.gguf", good)
	origin.set("/m/b.gguf", good)
	origin.set("/m/c.gguf", good)
	mirror.set("/a.gguf", []byte("short"))          // not the size the catalog says
	mirror.set("/b.gguf", []byte("the-WRONG-file")) // the size is right, the hash is not
	mirror.set("/c.gguf", good)                     // right
	store := t.TempDir()
	if err := os.WriteFile(filepath.Join(store, "a.gguf"), []byte("half"), 0o644); err != nil { // a download that stopped
		t.Fatal(err)
	}
	sum := sum256(good)
	file := func(n string, withHash bool) Item {
		f := ModelFile{Name: n + ".gguf", URL: origin.URL + "/m/" + n + ".gguf", Size: int64(len(good))}
		if withHash {
			f.SHA256 = sum
		}
		return Item{Kind: "model", ID: n, Dest: "models", Files: []ModelFile{f}}
	}
	dir := t.TempDir()
	if err := Run(context.Background(), planOf(dir, file("a", false), file("b", true), file("c", true)), Options{ModelsDir: store, ModelsMirror: mirror.URL}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a", "b", "c"} {
		if got, _ := os.ReadFile(filepath.Join(dir, "models", n+".gguf")); string(got) != string(good) {
			t.Errorf("%s must end up being the right file: %q", n, got)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(store, "a.gguf")); string(got) != string(good) {
		t.Errorf("the store replaces what was not the file: %q", got)
	}
	if origin.count("/m/a.gguf") == 0 || origin.count("/m/b.gguf") == 0 {
		t.Error("what did not match came from its own address")
	}
	if n := origin.count("/m/c.gguf"); n != 0 {
		t.Errorf("what matches is not downloaded from the origin (it was asked %d times)", n)
	}
}

func TestRunTakesAnArchiveFromTheProgramsThatComeWithTheReleaseArchive(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"sd", "#!/bin/sh\necho sd\n", 0o755})
	s.set("/sd.tar.gz", arc)
	bundle := t.TempDir()
	if err := os.WriteFile(filepath.Join(bundle, "sd.tar.gz"), arc, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	it := Item{Kind: "archive", ID: "sd", Variant: "cpu", URL: s.URL + "/sd.tar.gz", SHA256: sum256(arc), Size: int64(len(arc)), Dest: "bin"}
	if err := Run(context.Background(), planOf(dir, it), Options{ComponentsDir: bundle}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err != nil {
		t.Fatal(err)
	}
	if s.count("/sd.tar.gz") != 0 {
		t.Errorf("it came with the archive, nothing is downloaded: %d requests", s.count("/sd.tar.gz"))
	}
}

func TestRunDownloadsWhatTheReleaseArchiveHasWrongOrDoesNotHave(t *testing.T) {
	s := newServer(t)
	arc := tarGz(t, entry{"sd", "#!/bin/sh\necho sd\n", 0o755})
	s.set("/sd.tar.gz", arc)
	s.set("/other.tar.gz", arc)
	cases := map[string]func(bundle string){
		"another file with the same name": func(b string) {
			os.WriteFile(filepath.Join(b, "sd.tar.gz"), append([]byte{}, arc[:len(arc)-1]...), 0o644)
		},
		"the same size, other content": func(b string) {
			bad := append([]byte{}, arc...)
			bad[len(bad)/2] ^= 0xff
			os.WriteFile(filepath.Join(b, "sd.tar.gz"), bad, 0o644)
		},
		"not there": func(b string) {},
	}
	for name, make := range cases {
		t.Run(name, func(t *testing.T) {
			before := s.count("/sd.tar.gz")
			bundle := t.TempDir()
			make(bundle)
			dir := t.TempDir()
			it := Item{Kind: "archive", ID: "sd", Variant: "cpu", URL: s.URL + "/sd.tar.gz", SHA256: sum256(arc), Size: int64(len(arc)), Dest: "bin"}
			if err := Run(context.Background(), planOf(dir, it), Options{ComponentsDir: bundle}); err != nil {
				t.Fatal(err)
			}
			if s.count("/sd.tar.gz") != before+1 {
				t.Errorf("it is downloaded from its address, as always")
			}
			if _, err := os.Stat(filepath.Join(dir, "bin", "sd")); err != nil {
				t.Error(err)
			}
		})
	}
}

// With the models in a shared folder they are downloaded there, so the disk of the install does not have to hold them, and nothing partial stays.
func TestRunDownloadsIntoTheSharedFolderOfTheModels(t *testing.T) {
	s := newServer(t)
	s.set("/m/a.gguf", []byte("weights"))
	dir, shared := t.TempDir(), t.TempDir()
	if err := LinkSharedModels(dir, shared); err != nil {
		t.Skipf("no links here: %v", err)
	}
	p := planOf(dir, Item{Kind: "model", ID: "a", Dest: "models/music", Files: modelFiles(s.URL+"/m/a.gguf", "a.gguf")})
	p.SharedModels = shared
	if err := Run(context.Background(), p, Options{}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(shared, "music", "a.gguf")); string(b) != "weights" {
		t.Errorf("the model: %q", b)
	}
	if _, err := os.Stat(filepath.Join(shared, ".partial")); !os.IsNotExist(err) {
		t.Errorf("the partial folder stayed: %v", err)
	}
}
