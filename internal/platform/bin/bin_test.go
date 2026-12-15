package bin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNameFor(t *testing.T) {
	for _, c := range []struct{ goos, in, want string }{
		{"linux", "sd", "sd"}, {"darwin", "ffmpeg", "ffmpeg"},
		{"windows", "sd", "sd.exe"}, {"windows", "whisper-cli", "whisper-cli.exe"}, {"windows", "sd.exe", "sd.exe"}, {"windows", "serve.cmd", "serve.cmd"},
	} {
		if got := nameFor(c.goos, c.in); got != c.want {
			t.Errorf("nameFor(%s, %q) = %q, want %q", c.goos, c.in, got, c.want)
		}
	}
}

func TestRunnable(t *testing.T) {
	if !runnable("linux", 0o755, "/x/sd") || runnable("linux", 0o644, "/x/sd") {
		t.Error("on Unix the execute bit decides")
	}
	if !runnable("windows", 0o666, `C:\bin\sd.exe`) || !runnable("windows", 0o666, `C:\bin\x.CMD`) || runnable("windows", 0o666, `C:\bin\sd.bin`) {
		t.Error("on Windows the extension decides")
	}
}

func TestIsExecutableOfRealFiles(t *testing.T) {
	dir := t.TempDir()
	p := Path(dir, "prog")
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !IsExecutable(p) {
		t.Errorf("%s should be executable", p)
	}
	if IsExecutable(dir) || IsExecutable(filepath.Join(dir, "missing")) {
		t.Error("a folder and a missing file are not programs")
	}
}
