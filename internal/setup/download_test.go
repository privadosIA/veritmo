package setup

import (
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// big is an archive that does not compress, so that half of it is half of the bytes of the download.
func bigArchive(t *testing.T, seed int64) []byte {
	t.Helper()
	body := make([]byte, 400_000)
	rand.New(rand.NewSource(seed)).Read(body)
	return tarGz(t, entry{"prog", string(body), 0o755})
}

func archiveItem(url string, arc []byte) Item {
	return Item{Kind: "archive", ID: "big", Variant: "cpu", URL: url, SHA256: sum256(arc), Dest: "bin"}
}

func partOf(dir string, it Item) string {
	return (&runner{plan: Plan{Dir: dir}}).partial(itemKey(it))
}

func installed(t *testing.T, dir string, arc []byte) bool {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "bin", "prog"))
	return err == nil && len(b) > 0 && sum256(tarGz(t, entry{"prog", string(b), 0o755})) == sum256(arc)
}

// A download that was cut is picked up where it stopped, in another run: the server is asked for the rest, not for the whole file.
func TestDownloadResumesWhereAnEarlierRunStopped(t *testing.T) {
	s := newServer(t)
	arc := bigArchive(t, 1)
	s.set("/big.tar.gz", arc)
	s.setETag("/big.tar.gz", `"v1"`)
	s.setCut("/big.tar.gz", true)
	dir := t.TempDir()
	it := archiveItem(s.URL+"/big.tar.gz", arc)

	if err := Run(context.Background(), planOf(dir, it), Options{Retries: -1}); err == nil {
		t.Fatal("a cut download is not a finished one")
	}
	part := partOf(dir, it)
	st, err := os.Stat(part)
	if err != nil || st.Size() == 0 || st.Size() >= int64(len(arc)) {
		t.Fatalf("the partial file stays: %v %v", st, err)
	}
	if _, err := os.Stat(metaPath(part)); err != nil {
		t.Fatalf("and says what it is a part of: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "bin", "prog")); err == nil {
		t.Fatal("nothing was installed from half a file")
	}

	s.setCut("/big.tar.gz", false)
	if err := Run(context.Background(), planOf(dir, it), Options{Retries: -1}); err != nil {
		t.Fatalf("the second run: %v", err)
	}
	rg := s.rangesOf("/big.tar.gz")
	if len(rg) != 1 || !strings.HasPrefix(rg[0], "bytes=") || rg[0] == "bytes=0-" {
		t.Fatalf("the second run asked for the rest, not the whole file: %v", rg)
	}
	if !installed(t, dir, arc) {
		t.Error("the program is installed and its hash was checked over the whole file")
	}
	if _, err := os.Stat(part); err == nil {
		t.Error("the partial file is removed when the install is done")
	}
}

// A cut inside a run is tried again at once, from where it stopped: the person does not see it.
func TestDownloadTriesAgainAfterACutAndPicksUpWhereItStopped(t *testing.T) {
	s := newServer(t)
	arc := bigArchive(t, 2)
	s.set("/big.tar.gz", arc)
	s.setETag("/big.tar.gz", `"v1"`)
	s.setCutOnce("/big.tar.gz")
	dir := t.TempDir()
	evs, fn := events()
	if err := Run(context.Background(), planOf(dir, archiveItem(s.URL+"/big.tar.gz", arc)), Options{Progress: fn}); err != nil {
		t.Fatalf("one run is enough: %v", err)
	}
	if s.count("/big.tar.gz") != 2 || len(s.rangesOf("/big.tar.gz")) != 1 {
		t.Errorf("two requests, the second for the rest: %d %v", s.count("/big.tar.gz"), s.rangesOf("/big.tar.gz"))
	}
	var said bool
	for _, e := range *evs {
		said = said || strings.Contains(e.Note, "trying again")
	}
	if !said {
		t.Error("the page is told that it is trying again")
	}
	if !installed(t, dir, arc) {
		t.Error("installed")
	}
}

// What is not resumed: a file that is another one now, a server that does not take ranges and a partial file with nothing that says what it is.
func TestDownloadStartsOverWhenTheFileIsNotTheSame(t *testing.T) {
	for _, tc := range []struct {
		name  string
		after func(s *fileServer, path string) []byte // what the server does before the second run; the file the second run must install
	}{
		{"the file changed (another ETag)", func(s *fileServer, p string) []byte {
			n := bigArchive(t, 11)
			s.set(p, n)
			s.setETag(p, `"v2"`)
			return n
		}},
		{"the server ignores ranges", func(s *fileServer, p string) []byte { s.setNoRange(p, true); return nil }},
		{"no ETag, no date: nothing says it is the same file", func(s *fileServer, p string) []byte { s.setETag(p, ""); return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newServer(t)
			arc := bigArchive(t, 3)
			p := "/big.tar.gz"
			s.set(p, arc)
			if tc.name != "no ETag, no date: nothing says it is the same file" {
				s.setETag(p, `"v1"`)
			}
			s.setCut(p, true)
			dir := t.TempDir()
			if err := Run(context.Background(), planOf(dir, archiveItem(s.URL+p, arc)), Options{Retries: -1}); err == nil {
				t.Fatal("cut")
			}
			s.setCut(p, false)
			want := arc
			if n := tc.after(s, p); n != nil {
				want = n
			}
			if err := Run(context.Background(), planOf(dir, archiveItem(s.URL+p, want)), Options{Retries: -1}); err != nil {
				t.Fatalf("second run: %v", err)
			}
			if !installed(t, dir, want) {
				t.Error("what is installed is the file of the server now, whole and with its hash checked")
			}
			if tc.name == "no ETag, no date: nothing says it is the same file" {
				if rg := s.rangesOf(p); len(rg) != 0 {
					t.Errorf("a part with no validator is not resumed: %v", rg)
				}
			}
		})
	}
}

// A file that arrived whole and is not the one of the manifest is not kept to be resumed.
func TestDownloadWithAWrongHashLeavesNoPartialFile(t *testing.T) {
	s := newServer(t)
	arc := bigArchive(t, 4)
	s.set("/big.tar.gz", arc)
	s.setETag("/big.tar.gz", `"v1"`)
	dir := t.TempDir()
	it := archiveItem(s.URL+"/big.tar.gz", arc)
	it.SHA256 = strings.Repeat("0", 64)
	err := Run(context.Background(), planOf(dir, it), Options{Retries: -1})
	if err == nil || !strings.Contains(err.Error(), "does not match the hash") {
		t.Fatalf("a wrong hash: %v", err)
	}
	if _, err := os.Stat(partOf(dir, it)); err == nil {
		t.Error("the partial file of a wrong download is removed")
	}
	if _, err := os.Stat(metaPath(partOf(dir, it))); err == nil {
		t.Error("and its sidecar")
	}
}

// The files of a model that an earlier run put in place are not downloaded again: a run that stopped on the third of four starts there.
func TestModelFilesThatAreAlreadyInPlaceAreNotDownloadedAgain(t *testing.T) {
	s := newServer(t)
	s.set("/m/a.bin", []byte("AAAA"))
	s.set("/m/b.bin", []byte("BBBB"))
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models", "a.bin"), []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	it := Item{Kind: "model", ID: "two", Dest: "models", Files: []ModelFile{{Name: "a.bin", URL: s.URL + "/m/a.bin"}, {Name: "b.bin", URL: s.URL + "/m/b.bin"}}}
	if err := Run(context.Background(), planOf(dir, it), Options{}); err != nil {
		t.Fatal(err)
	}
	if s.count("/m/a.bin") != 0 || s.count("/m/b.bin") != 1 {
		t.Errorf("only the file that was missing was downloaded: a=%d b=%d", s.count("/m/a.bin"), s.count("/m/b.bin"))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "models", "b.bin")); string(b) != "BBBB" {
		t.Errorf("b.bin: %q", b)
	}
}

func TestParseContentRange(t *testing.T) {
	for _, c := range []struct {
		in           string
		start, total int64
		ok           bool
	}{
		{"bytes 100-199/1000", 100, 1000, true},
		{"bytes 0-0/1", 0, 1, true},
		{"bytes */1000", 0, 1000, true},
		{"bytes 100-199/*", 0, 0, false},
		{"items 1-2/3", 0, 0, false},
		{"", 0, 0, false},
	} {
		start, total, ok := parseContentRange(c.in)
		if start != c.start || total != c.total || ok != c.ok {
			t.Errorf("%q: %d %d %v", c.in, start, total, ok)
		}
	}
}

// An older version of the installer put every model in models/, whatever its kind, and the server looks for the music and video ones in their own
// folders. Installing again takes them there: they are moved, not downloaded again.
func TestModelsAnOlderInstallLeftInModelsAreMovedToTheFolderOfTheirKind(t *testing.T) {
	s := newServer(t)
	s.set("/m/lm.gguf", []byte("language model"))
	s.set("/m/vae.gguf", []byte("vae"))
	dir := filepath.Join(t.TempDir(), "veritmo")
	files := []ModelFile{{Name: "lm.gguf", URL: s.URL + "/m/lm.gguf"}, {Name: "vae.gguf", URL: s.URL + "/m/vae.gguf"}}
	// what the older version did: Dest models
	old := Item{Kind: "model", ID: "music", Dest: "models", Files: files}
	if err := Run(context.Background(), planOf(dir, old), Options{}); err != nil {
		t.Fatal(err)
	}
	if !exists(dir, "models/lm.gguf") || exists(dir, "models/music/lm.gguf") {
		t.Fatal("the older install left them in models/")
	}
	s.mu.Lock()
	s.hits = map[string]int{}
	s.mu.Unlock()

	now := Item{Kind: "model", ID: "music", Dest: "models/music", Files: files}
	evs, fn := events()
	if err := Run(context.Background(), planOf(dir, now), Options{Progress: fn}); err != nil {
		t.Fatal(err)
	}
	if s.count("/m/lm.gguf") != 0 || s.count("/m/vae.gguf") != 0 {
		t.Error("nothing is downloaded again")
	}
	for _, f := range []string{"lm.gguf", "vae.gguf"} {
		if !exists(dir, "models/music/"+f) {
			t.Errorf("%s is in the folder of its kind", f)
		}
		if exists(dir, "models/"+f) {
			t.Errorf("%s was moved, not copied", f)
		}
	}
	moved := false
	for _, e := range *evs {
		moved = moved || e.Step == StepMove
	}
	if !moved {
		t.Error("the page is told that it is moving them")
	}
	rec, _ := LoadRecord(dir)
	var listed []string
	for _, f := range rec.Items[itemKey(now)].Files {
		listed = append(listed, f.Path)
	}
	if !contains(listed, "models/music/lm.gguf") {
		t.Errorf("the record lists where they are now: %v", listed)
	}
}

// A file that a model of models/ needs too is copied, not taken from it.
func TestAMisplacedFileThatAnImageModelAlsoNeedsIsCopiedNotMoved(t *testing.T) {
	s := newServer(t)
	s.set("/m/shared.bin", []byte("shared"))
	dir := filepath.Join(t.TempDir(), "veritmo")
	shared := ModelFile{Name: "shared.bin", URL: s.URL + "/m/shared.bin"}
	image := Item{Kind: "model", ID: "image", Dest: "models", Files: []ModelFile{shared}}
	if err := Run(context.Background(), planOf(dir, image), Options{}); err != nil {
		t.Fatal(err)
	}
	video := Item{Kind: "model", ID: "video", Dest: "models/video", Files: []ModelFile{shared}}
	s.mu.Lock()
	s.hits = map[string]int{}
	s.mu.Unlock()
	if err := Run(context.Background(), planOf(dir, image, video), Options{}); err != nil {
		t.Fatal(err)
	}
	if !exists(dir, "models/shared.bin") || !exists(dir, "models/video/shared.bin") {
		t.Error("both models have the file where they look for it")
	}
	if s.count("/m/shared.bin") != 0 {
		t.Error("and it was not downloaded again")
	}
}

func TestAModelOfTheCatalogGoesToTheFolderOfItsKind(t *testing.T) {
	if got := modelDest(Model{ID: "x"}); got != "models" {
		t.Errorf("an image model: %q", got)
	}
	if got := modelDest(Model{ID: "x", Dest: "models/music"}); got != "models/music" {
		t.Errorf("a music model: %q", got)
	}
	if a, b := fingerprint(Item{Kind: "model", Dest: "models", Files: []ModelFile{{Name: "a", URL: "u"}}}), fingerprint(Item{Kind: "model", Files: []ModelFile{{Name: "a", URL: "u"}}}); a != b {
		t.Error("an image model keeps the fingerprint it always had: it is not reinstalled")
	}
	if a, b := fingerprint(Item{Kind: "model", Dest: "models/music", Files: []ModelFile{{Name: "a", URL: "u"}}}), fingerprint(Item{Kind: "model", Dest: "models", Files: []ModelFile{{Name: "a", URL: "u"}}}); a == b {
		t.Error("another folder is another install: the files are moved")
	}
}
