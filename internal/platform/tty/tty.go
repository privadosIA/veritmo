// Package tty says whether an output is a real terminal: a person looking at it, and not a file, a pipe, the journal of systemd or a container's log.
// What must not end up in a log (the access key) is only shown when it is.
package tty

import (
	"io"
	"os"
)

// IsTerminal reports whether w is a terminal: an *os.File that the system says is one. Anything else (a buffer, a pipe, a file, a socket, /dev/null) is not.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || f == nil {
		return false
	}
	return isTerminal(f.Fd())
}
