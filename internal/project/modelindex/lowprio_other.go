//go:build !linux

package modelindex

// idlePriority does nothing where the program is not supported (Windows and macOS are only documented): the passes still yield between files.
func idlePriority() {}
