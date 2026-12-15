package setup

// dockerfiles.go: the files of the Compose stack. The release archive carries them next to the program, and the install folder (which is not the folder the
// archive was unpacked in) needs them there: the Docker install brings the stack up from it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DockerFiles are the files of the Compose stack that go from the release to the install folder (scripts/package-release.sh puts the same ones in the archive).
var DockerFiles = []string{"compose.yaml", ".env.example", "deploy/compose/mysql/users.sh"}

// CopyDockerFiles copies the Compose stack from the folder of the release (the one the program is in) to the install folder. A file that is already there is
// replaced by the release's (the compose file goes with its version), except .env, which is never touched, and .env.example when one is there. When the release
// has none of them (it was not made with the stack, or the program runs from somewhere else) it says so, in words, instead of a missing-file error later.
func CopyDockerFiles(release, dir string) error {
	if filepath.Clean(release) == filepath.Clean(dir) {
		return nil
	}
	found := 0
	for _, rel := range DockerFiles {
		src := filepath.Join(release, filepath.FromSlash(rel))
		b, err := os.ReadFile(src)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("setup: reading %s: %w", src, err)
		}
		found++
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if rel == ".env.example" {
			if _, err := os.Stat(dst); err == nil {
				continue
			}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return err
		}
	}
	if found == 0 {
		if _, err := os.Stat(filepath.Join(dir, ".env.example")); err == nil {
			return nil // the install folder already has its own stack (a clone of the repository)
		}
		return fmt.Errorf("setup: this release does not carry the Docker stack (compose.yaml, .env.example) and %s does not have it: use the repository, or the native install", dir)
	}
	return nil
}
