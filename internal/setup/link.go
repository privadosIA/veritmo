package setup

// link.go: models in a folder shared with other installs (spec headless-install, "an install can keep its models in a shared folder"). The install folder
// keeps a models/ that is a link to it, so that every path (the engines, the catalog, the server) is the same and what is installed is written there.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrModelsNotEmpty is the refusal to put a link where models/ already holds files.
var ErrModelsNotEmpty = errors.New("models/ of the install already holds files: run `veritmo models migrate` to move them to the shared folder, or install without --share-models")

// CheckSharedFolder says the folder can hold the models: it exists, it is a folder and the install can write in it. It never makes it: a shared folder is
// something the person arranged (a mount), and one that is not there is a mistake to say, not a folder to invent on the small disk.
func CheckSharedFolder(dir string) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("the shared folder %s is not there: %w", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("the shared folder %s is not a folder", dir)
	}
	probe, err := os.CreateTemp(dir, ".veritmo-write-test-*")
	if err != nil {
		return fmt.Errorf("cannot write in the shared folder %s: %w (in a container, the folder belongs to another user than the one that runs Veritmo)", dir, err)
	}
	name := probe.Name()
	probe.Close()
	return os.Remove(name)
}

// LinkedModels is the folder models/ of the install already leads to (a container whose models are on another disk), or "" when it is a folder of its own.
func LinkedModels(installDir string) string {
	link := filepath.Join(installDir, "models")
	if fi, err := os.Lstat(link); installDir == "" || err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return ""
	}
	to, err := filepath.EvalSymlinks(link)
	if err != nil {
		return ""
	}
	return to
}

// recordSharedModels says in the record that the models are not this install's alone: an uninstall leaves them where they are.
func recordSharedModels(p Plan) error {
	if p.SharedModels == "" {
		return nil
	}
	rec, ok := LoadRecord(p.Dir)
	if !ok {
		return nil
	}
	rec.SharedModels = p.SharedModels
	if err := rec.save(p.Dir); err != nil {
		return fmt.Errorf("writing the record of the install: %w", err)
	}
	return nil
}

// LinkSharedModels makes <install>/models a link to the shared folder. It is safe to repeat (a link that already goes there stays), replaces an empty models/
// folder, and refuses one that holds files or a link that goes somewhere else: that is moving models, which `veritmo models migrate` does with checks.
func LinkSharedModels(installDir, shared string) error {
	shared, err := filepath.Abs(shared)
	if err != nil {
		return err
	}
	if err := CheckSharedFolder(shared); err != nil {
		return err
	}
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return err
	}
	link := filepath.Join(installDir, "models")
	fi, err := os.Lstat(link)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return os.Symlink(shared, link)
	case err != nil:
		return err
	case fi.Mode()&os.ModeSymlink != 0:
		a, e1 := filepath.EvalSymlinks(link)
		b, e2 := filepath.EvalSymlinks(shared)
		if e1 == nil && e2 == nil && a == b {
			return nil
		}
		return fmt.Errorf("models/ of the install is a link to somewhere else: run `veritmo models migrate` to move it to %s", shared)
	case fi.IsDir():
		entries, err := os.ReadDir(link)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			return ErrModelsNotEmpty
		}
		if err := os.Remove(link); err != nil {
			return err
		}
		return os.Symlink(shared, link)
	}
	return fmt.Errorf("models/ of the install is a file, not a folder")
}
