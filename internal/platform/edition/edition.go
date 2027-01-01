// Package edition holds what is fixed when the program is built: which models it uses, which provider addresses it accepts and its version.
// Nothing at run time (setting, environment variable, request, file) can change it.
//
// Callers never look at the build tags: they call this package.
//
// The check that stops describing a minor is NOT here: it has no switch.
package edition

import (
	"errors"
	"fmt"
	"strings"
)

// Version is the version of the program: "dev" until the build sets it from the release tag, with
// `-ldflags "-X veritmo/internal/platform/edition.Version=v0.1.0"` (scripts/version.sh prints the value, the Dockerfile
// takes it as a build argument).
var Version = "dev"

// VersionNumber is Version without the leading "v" of a tag ("v0.1.0" is "0.1.0"), and "dev" when it is empty.
func VersionNumber() string {
	v := strings.TrimPrefix(strings.TrimSpace(Version), "v")
	if v == "" {
		return "dev"
	}
	return v
}

// VersionLine is what `veritmo --version` prints: the program, its version and its edition.
func VersionLine() string { return fmt.Sprintf("veritmo %s (%s edition)", VersionNumber(), Name) }

// ErrModelNotAllowed marks a model that this edition does not use.
var ErrModelNotAllowed = errors.New("this edition does not use that model")

// NotAllowedError is the error of DenyModel; it matches ErrModelNotAllowed.
type NotAllowedError struct{ Model string }

func (e *NotAllowedError) Error() string {
	return fmt.Sprintf("the model %q is not used by this edition of the program", e.Model)
}

func (e *NotAllowedError) Is(target error) bool { return target == ErrModelNotAllowed }
