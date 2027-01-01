package folders

// guard.go: what the destination holds as a link to the folder that is being left is not a copy of it (spec folder-choice, "A copy is not a link to the old
// folder"). Stat follows links, so a file that leads to the old one has the same size, the same time and the same content as it, and deleting the old
// folder would delete the only file there was.

import (
	"os"
	"path/filepath"
	"strings"
)

// realPath follows the links of the nearest part of p that is there and gives the rest back as it was.
func realPath(p string) string {
	rest := ""
	cur := filepath.Clean(p)
	for {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			if rest == "" {
				return r
			}
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p)
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// leadsInto says whether path, followed through its links, is inside one of the roots.
func leadsInto(roots []string, path string) bool {
	if len(roots) == 0 {
		return false
	}
	rp := realPath(path)
	for _, root := range roots {
		if root != "" && Within(goos(), rp, realPath(root)) {
			return true
		}
	}
	return false
}

// leads says whether dst is, or goes through, a link that leads to the folders the copy takes things out of, or to the very file it copies. A hard link
// does not: it is another name of the same data, and deleting one name loses nothing.
func (c *Copier) leads(dst string, e Entry) bool {
	if leadsInto(c.Guard, dst) {
		return true
	}
	if fi, err := os.Lstat(dst); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return realPath(dst) == realPath(e.Src)
	}
	return false
}

// unlinkLeads removes, from the destination, the links on the way to dst that lead into the folders the copy takes things out of: the file or the folder that
// they stand for is then copied for real. A link is a name, not data: removing it loses nothing.
func (c *Copier) unlinkLeads(dst string, e Entry) error {
	rel, err := filepath.Rel(c.Dst, dst)
	if err != nil || strings.HasPrefix(rel, "..") {
		return nil
	}
	p := c.Dst
	for _, seg := range strings.Split(rel, string(filepath.Separator)) {
		p = filepath.Join(p, seg)
		fi, err := os.Lstat(p)
		if err != nil {
			return nil // what is not there has no link on the way
		}
		if fi.Mode()&os.ModeSymlink != 0 && (leadsInto(c.Guard, p) || realPath(p) == realPath(e.Src)) {
			return c.fs().Remove(p)
		}
	}
	return nil
}
