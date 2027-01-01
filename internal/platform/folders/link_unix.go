//go:build !windows

package folders

import "os"

// makeLink makes a link at local to the folder or file target.
func makeLink(target, local string) error { return os.Symlink(target, local) }
