package setup

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// maxEntries and maxFileBytes bound what an archive may hold: a download that passed its hash is the project's own or a pinned upstream one,
// but the unpacking does not rely on that.
const (
	maxEntries   = 100_000
	maxFileBytes = 12 << 30
)

// ErrUnsafeArchive means an archive holds a path that would land outside the folder it is unpacked into.
var ErrUnsafeArchive = errors.New("unsafe path in the archive")

// safeJoin joins an archive path to dest and refuses what leaves it ("../x", an absolute path).
func safeJoin(dest, name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.VolumeName(clean) != "" {
		return "", fmt.Errorf("%w: %q", ErrUnsafeArchive, name)
	}
	return filepath.Join(dest, clean), nil
}

// isRootEntry says an entry is the folder the archive is unpacked into ("./" or "."): `tar -C dir .`, which is how the archives of a release are made
// (scripts/package-component.sh), writes it first. There is nothing to make: dest exists.
func isRootEntry(name string) bool { return filepath.Clean(filepath.FromSlash(name)) == "." }

// unpack puts the files of an archive in dest, by the extension of its name: .tar.gz, .tgz, .zip, .tar.xz and .dmg (the last two through the
// system's tar and hdiutil, which Go does not have a decoder for).
func unpack(archive, name, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	switch lower := strings.ToLower(name); {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return untarGz(archive, dest)
	case strings.HasSuffix(lower, ".zip"):
		return unzip(archive, dest)
	case strings.HasSuffix(lower, ".tar.xz"):
		return untarXZ(archive, dest)
	case strings.HasSuffix(lower, ".dmg"):
		return undmg(archive, dest)
	}
	return fmt.Errorf("setup: do not know how to unpack %q", name)
}

func untarGz(archive, dest string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("not a gzip file: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("reading the archive: %w", err)
		}
		if n++; n > maxEntries {
			return fmt.Errorf("%w: more than %d entries", ErrUnsafeArchive, maxEntries)
		}
		if isRootEntry(h.Name) {
			continue
		}
		target, err := safeJoin(dest, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := writeFile(target, tr, os.FileMode(h.Mode)&0o777, h.Size); err != nil {
				return err
			}
		case tar.TypeSymlink:
			// a link inside the folder (libggml.so -> libggml.so.1) is kept; one that points out of it is not
			if filepath.IsAbs(h.Linkname) || !within(dest, filepath.Join(filepath.Dir(target), filepath.FromSlash(h.Linkname))) {
				return fmt.Errorf("%w: link %q -> %q", ErrUnsafeArchive, h.Name, h.Linkname)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Remove(target)
			if err := os.Symlink(h.Linkname, target); err != nil && runtime.GOOS != "windows" {
				return err
			}
		}
	}
}

func unzip(archive, dest string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("not a zip file: %w", err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) > maxEntries {
		return fmt.Errorf("%w: more than %d entries", ErrUnsafeArchive, maxEntries)
	}
	for _, zf := range zr.File {
		if isRootEntry(zf.Name) {
			continue
		}
		target, err := safeJoin(dest, zf.Name)
		if err != nil {
			return err
		}
		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !zf.Mode().IsRegular() {
			continue // links and devices are not unpacked from a zip
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		err = writeFile(target, rc, zf.Mode().Perm(), int64(zf.UncompressedSize64))
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// within says whether path is dest or below it.
func within(dest, path string) bool {
	rel, err := filepath.Rel(dest, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// writeFile writes r to path with mode (at least readable by its owner), refusing more than maxFileBytes or than the size the archive declared.
func writeFile(path string, r io.Reader, mode os.FileMode, declared int64) error {
	if declared > maxFileBytes {
		return fmt.Errorf("%w: a file of %d bytes", ErrUnsafeArchive, declared)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	_ = os.Remove(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode|0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, maxFileBytes+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxFileBytes {
		err = fmt.Errorf("%w: a file over %d bytes", ErrUnsafeArchive, int64(maxFileBytes))
	}
	return err
}

func untarXZ(archive, dest string) error {
	if _, err := exec.LookPath("tar"); err != nil {
		return errors.New("a .tar.xz needs the program tar (with xz) to unpack it")
	}
	if out, err := exec.Command("tar", "-xJf", archive, "--no-same-owner", "-C", dest).CombinedOutput(); err != nil {
		return fmt.Errorf("tar: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func undmg(archive, dest string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("a .dmg is unpacked on macOS only")
	}
	mount, err := os.MkdirTemp("", "veritmo-dmg-")
	if err != nil {
		return err
	}
	defer os.Remove(mount)
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mount, archive).CombinedOutput(); err != nil {
		return fmt.Errorf("hdiutil: %w: %s", err, strings.TrimSpace(string(out)))
	}
	defer func() { _ = exec.Command("hdiutil", "detach", "-quiet", mount).Run() }()
	if out, err := exec.Command("cp", "-R", mount+"/.", dest).CombinedOutput(); err != nil {
		return fmt.Errorf("cp: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// stripSingleTop moves what is inside the only folder of dir up to dir, for the archives that wrap everything in a folder of their own
// (piper/, blender-5.3.0-linux-x64/). It does nothing when there is more than one entry.
func stripSingleTop(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return err
	}
	top := filepath.Join(dir, entries[0].Name())
	inner, err := os.ReadDir(top)
	if err != nil {
		return err
	}
	tmp := dir + ".top"
	if err := os.Rename(top, tmp); err != nil {
		return err
	}
	for _, e := range inner {
		if err := os.Rename(filepath.Join(tmp, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return os.Remove(tmp)
}

// assembleFragments joins the pieces of the big native libraries of the CUDA libtorch packages: NuGet limits a package to 250 MB, so
// libtorch_cuda is split into `<name>.primary` and `<name>.fragment1`, `.fragment2`... which are concatenated, in that order, into `<name>`.
func assembleFragments(dir string) error {
	var primaries []string
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".primary") {
			primaries = append(primaries, p)
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, prim := range primaries {
		whole := strings.TrimSuffix(prim, ".primary")
		matches, _ := filepath.Glob(whole + ".fragment*")
		sort.Slice(matches, func(i, j int) bool { return fragmentNumber(matches[i]) < fragmentNumber(matches[j]) })
		out, err := os.OpenFile(whole, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		for _, part := range append([]string{prim}, matches...) {
			in, err := os.Open(part)
			if err != nil {
				out.Close()
				return err
			}
			_, err = io.Copy(out, in)
			in.Close()
			if err != nil {
				out.Close()
				return err
			}
		}
		if err := out.Close(); err != nil {
			return err
		}
		for _, part := range append([]string{prim}, matches...) {
			_ = os.Remove(part)
		}
	}
	return nil
}

func fragmentNumber(p string) int {
	i := strings.LastIndex(p, ".fragment")
	n, _ := strconv.Atoi(p[i+len(".fragment"):])
	return n
}

// mergeInto moves the files of src into dst, replacing what is there; src is emptied. rec, when not nil, is told each file that lands in dst.
func mergeInto(src, dst string, rec *placed) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		_ = os.Remove(target)
		rec.add(target)
		if err := os.Rename(p, target); err == nil {
			return nil
		}
		return copyFile(p, target) // another disk than the staging folder
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	// the destination may be a hard link that shares its file with another service (see shareServiceFiles): it is replaced, never written through
	_ = os.Remove(dst)
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fi.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
