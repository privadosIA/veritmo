package setup

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
)

// shareMinBytes is the size from which an identical file is worth a link: below it the saving is nothing and the files are mostly settings that a
// service may want to be its own.
const shareMinBytes = 16 * 1024

// shareServiceFiles keeps once, on the disk, the files that the services of dir (bin/services) have in common: the services are published self-contained
// (the same CoreCLR, base class library and ASP.NET Core in each) and the libtorch of the backend is copied beside each. A file of 16 KiB or more that is
// byte-identical to one already seen under the same name becomes a hard link to it. It returns how many files were linked and how many bytes that saves.
//
// It is safe to repeat: a link already made is left alone; a file that differs is left alone; the link is made beside the file and renamed over it, so a
// failure never leaves a file missing; a disk that cannot link (a link needs one volume) leaves every copy as it is. What the installer writes later
// replaces files whole (writeFile and copyFile remove the destination first), so a link is never written through.
func shareServiceFiles(dir string) (linked int, saved int64, err error) {
	type seen struct {
		path string
		info os.FileInfo
	}
	byKey := map[string][]seen{}
	var paths []string
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil || !d.Type().IsRegular() {
			return nil
		}
		if rel, rerr := filepath.Rel(dir, p); rerr != nil || filepath.Dir(rel) == "." { // only inside a service's folder
			return nil
		}
		paths = append(paths, p)
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	sort.Strings(paths)
	for _, p := range paths {
		info, serr := os.Stat(p)
		if serr != nil || info.Size() < shareMinBytes {
			continue
		}
		key := filepath.Base(p) + ":" + strconv.FormatInt(info.Size(), 10)
		done := false
		for _, first := range byKey[key] {
			if os.SameFile(first.info, info) {
				done = true // already the same file
				break
			}
			same, cerr := sameContent(first.path, p)
			if cerr != nil || !same {
				continue
			}
			tmp := p + ".share"
			_ = os.Remove(tmp)
			if lerr := os.Link(first.path, tmp); lerr != nil {
				return linked, saved, nil // this disk cannot link: the rest stays as it is
			}
			if rerr := os.Rename(tmp, p); rerr != nil {
				_ = os.Remove(tmp)
				return linked, saved, nil
			}
			linked++
			saved += info.Size()
			done = true
			break
		}
		if !done {
			byKey[key] = append(byKey[key], seen{path: p, info: info})
		}
	}
	return linked, saved, nil
}

// sameContent reports whether two files of the same size hold the same bytes.
func sameContent(a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	ba, bb := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		if ea != nil || eb != nil { // both ended together (the sizes are equal) or one failed
			return ea == eb || (ea == io.EOF || ea == io.ErrUnexpectedEOF) && (eb == io.EOF || eb == io.ErrUnexpectedEOF), nil
		}
	}
}
