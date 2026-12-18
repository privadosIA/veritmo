package music

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func serverTone(t *testing.T, path string, hz string, seconds string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if o, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "sine=frequency="+hz+":duration="+seconds+":sample_rate=44100", "-ac", "2", path).CombinedOutput(); err != nil {
		t.Fatalf("tone: %v %s", err, o)
	}
}

func stemsProject(t *testing.T, s *testServer) string {
	t.Helper()
	createProject(t, s, "arr")
	y := `project: arr
output:
  mode: music
tracks:
  - id: base
    prompt: p
mixes:
  - id: final
    clips:
      - {file: base.wav}
      - {file: voz.wav, start: 1, reverb: {amount: 0.3}}
      - {file: ruido.wav, mute: true}
  - id: needs
    clips:
      - {track: base}
  - id: silent
    clips:
      - {file: ruido.wav, mute: true}
`
	if err := s.Workspace.SaveProjectDefinition("arr", []byte(y), "save"); err != nil {
		t.Fatal(err)
	}
	return s.Workspace.ProjectDir("arr")
}

func TestMixStems_ServeAZipOfTheClipsThatSound(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	s, _ := newProjectsServer(t)
	dir := stemsProject(t, s)
	serverTone(t, filepath.Join(dir, "sources", "base.wav"), "220", "3")
	serverTone(t, filepath.Join(dir, "sources", "voz.wav"), "880", "1")
	serverTone(t, filepath.Join(dir, "sources", "ruido.wav"), "1760", "1")

	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/arr/mixes/final/stems", nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `arr-final-stems.zip`) {
		t.Fatalf("status %d, type %q, disposition %q: %.200s", rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"), rec.Body)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if strings.Join(names, ",") != "01-base.wav,02-voz.wav,README.txt" {
		t.Errorf("zip holds %v", names)
	}
	// a range is answered: the file is streamed
	req := httptest.NewRequest(http.MethodGet, "/api/projects/arr/mixes/final/stems", nil)
	req.Header.Set("Range", "bytes=0-3")
	part := httptest.NewRecorder()
	s.Handler().ServeHTTP(part, req)
	if part.Code != http.StatusPartialContent || part.Body.Len() != 4 {
		t.Errorf("range: %d, %d bytes", part.Code, part.Body.Len())
	}
}

func TestMixStems_Refusals(t *testing.T) {
	s, _ := newProjectsServer(t)
	stemsProject(t, s)
	for _, tc := range []struct {
		name, url string
		want      int
		text      string
	}{
		{"unknown project", "/api/projects/nope/mixes/final/stems", 404, ""},
		{"unknown mix", "/api/projects/arr/mixes/nope/stems", 404, "no mix"},
		{"a song that was not made", "/api/projects/arr/mixes/needs/stems", 422, "generate the track first"},
		{"every clip muted", "/api/projects/arr/mixes/silent/stems", 422, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, s.Handler(), http.MethodGet, tc.url, nil)
			if rec.Code != tc.want || !strings.Contains(rec.Body.String(), tc.text) {
				t.Fatalf("status %d (want %d), want %q: %s", rec.Code, tc.want, tc.text, rec.Body)
			}
		})
	}
}

func TestMixStems_AProjectThatIsNotMusicIsRefused(t *testing.T) {
	s, _ := newProjectsServer(t)
	createProject(t, s, "vid")
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/vid/mixes/m/stems", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a video project: %d %s", rec.Code, rec.Body)
	}
}
