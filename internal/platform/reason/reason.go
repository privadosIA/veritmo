// Package reason is why something was refused or failed as a code a screen says in its own language, next to the English sentence.
package reason

import (
	"errors"
	"strings"
	"syscall"
)

// DiskFull is the code of what failed because the disk has no room left, whoever said so: the system or a program in what it printed.
const DiskFull = "disk_full"

// Memory is the code of what failed for lack of memory, of the card or of the machine.
const Memory = "memory"

// printed is what a program that failed says when it is one of these, in lower case.
var printed = []struct{ text, code string }{
	{"no space left on device", DiskFull},
	{"out of memory", Memory},
	{"erroroutofdevicememory", Memory},
}

// Coded is an error that says which of the known reasons it is, with the figures its sentence carries.
type Coded interface {
	error
	Reason() (code string, values map[string]any)
}

// named is Coded for a type that has a field called Reason.
type named interface {
	error
	ReasonCode() (string, map[string]any)
}

// Of is the code and the figures of an error; empty when it is none of the known ones. The outermost code of the chain is the one.
func Of(err error) (string, map[string]any) {
	var c Coded
	if errors.As(err, &c) {
		return c.Reason()
	}
	var n named
	if errors.As(err, &n) {
		return n.ReasonCode()
	}
	if errors.Is(err, syscall.ENOSPC) {
		return DiskFull, nil
	}
	if err != nil {
		said := strings.ToLower(err.Error())
		for _, p := range printed {
			if strings.Contains(said, p.text) {
				return p.code, nil
			}
		}
	}
	return "", nil
}

// New is a sentence with its code, for what has no type of its own.
func New(code string, values map[string]any, err error) error { return &coded{code, values, err} }

type coded struct {
	code   string
	values map[string]any
	err    error
}

func (c *coded) Error() string                    { return c.err.Error() }
func (c *coded) Unwrap() error                    { return c.err }
func (c *coded) Reason() (string, map[string]any) { return c.code, c.values }

// Codes of what a run or a request cannot do for lack of something, besides Memory and DiskFull.
const (
	NotInstalled      = "not_installed"
	EngineUnavailable = "engine_unavailable"
	FileUnreadable    = "file_unreadable"
)

// Missing is err for a program, a model, a service or a voice (kind) that is not installed; command installs it, when one does.
func Missing(name, kind, command string, err error) error {
	values := map[string]any{"name": name, "kind": kind}
	if command != "" {
		values["command"] = command
	}
	return New(NotInstalled, values, err)
}

// NoMemory is err for what does not fit in memory, with how much it needs and how much there is, in MB; one that is not known is 0.
func NoMemory(neededMB, freeMB int64, err error) error {
	values := map[string]any{}
	if neededMB > 0 {
		values["needed_mb"] = neededMB
	}
	if freeMB > 0 {
		values["free_mb"] = freeMB
	}
	return New(Memory, values, err)
}

// Unreadable is err for a file that cannot be used; file is the name the person knows it by.
func Unreadable(file string, err error) error {
	return New(FileUnreadable, map[string]any{"file": file}, err)
}
