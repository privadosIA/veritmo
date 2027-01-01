package folders

import (
	"io"
	"io/fs"
	"os"
	"time"
)

// File is what the copy writes into.
type File interface {
	io.Writer
	Sync() error
	Close() error
}

// FS is the part of the file system the copy uses, so that a test can make the disk fill, the destination go away or a write fail half way.
type FS interface {
	Stat(path string) (fs.FileInfo, error)
	MkdirAll(path string, perm fs.FileMode) error
	Open(path string) (io.ReadCloser, error)
	Create(path string, perm fs.FileMode) (File, error)
	Rename(from, to string) error
	Remove(path string) error
	Chtimes(path string, t time.Time) error
}

type osFS struct{}

func (osFS) Stat(p string) (fs.FileInfo, error)     { return os.Stat(p) }
func (osFS) MkdirAll(p string, m fs.FileMode) error { return os.MkdirAll(p, m) }
func (osFS) Open(p string) (io.ReadCloser, error)   { return os.Open(p) }
func (osFS) Create(p string, m fs.FileMode) (File, error) {
	return os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, m)
}
func (osFS) Rename(a, b string) error            { return os.Rename(a, b) }
func (osFS) Remove(p string) error               { return os.Remove(p) }
func (osFS) Chtimes(p string, t time.Time) error { return os.Chtimes(p, t, t) }
