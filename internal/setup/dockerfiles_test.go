package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheComposeStackGoesFromTheReleaseToTheInstallFolder(t *testing.T) {
	release, dir := t.TempDir(), t.TempDir()
	write(t, release, "compose.yaml", "services: {}")
	write(t, release, ".env.example", "SERVER_PORT=4666\n")
	write(t, release, "deploy/compose/mysql/users.sh", "#!/bin/sh")
	write(t, dir, ".env", "SECRET=mine\n") // the person's own, never touched
	if err := CopyDockerFiles(release, dir); err != nil {
		t.Fatal(err)
	}
	for _, rel := range DockerFiles {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s did not arrive: %v", rel, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, ".env")); string(b) != "SECRET=mine\n" {
		t.Errorf(".env was touched: %q", b)
	}
	if _, err := WriteDockerEnv(dir, func() string { return "x" }, 1000, 1000, "", 0); err != nil {
		t.Errorf("with the files there the .env step does not fail: %v", err)
	}
}

func TestAReleaseWithoutTheComposeStackSaysSoInWords(t *testing.T) {
	release, dir := t.TempDir(), t.TempDir()
	err := CopyDockerFiles(release, dir)
	if err == nil || !strings.Contains(err.Error(), "does not carry the Docker stack") {
		t.Fatalf("expected a plain message, got %v", err)
	}
	write(t, dir, ".env.example", "A=1\n") // a clone of the repository already has it
	if err := CopyDockerFiles(release, dir); err != nil {
		t.Errorf("an install folder with its own stack is fine: %v", err)
	}
}
