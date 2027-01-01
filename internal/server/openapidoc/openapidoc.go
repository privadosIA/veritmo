// Package openapidoc turns the OpenAPI description of the server (internal/server/openapi.yaml) into the one of the running build. The description
// can carry markers in its comments: the lines between `# private:start` and `# private:end`, and the lines that end in `# [private-line]`, are left
// out of this build's, and a line that starts with `# [public-line] ` is kept without that mark. A file without markers is served as it is.
package openapidoc

import (
	"bytes"
	"regexp"

	"veritmo/internal/platform/edition"
)

var (
	start      = regexp.MustCompile(`^\s*# private:start\s*$`)
	end        = regexp.MustCompile(`^\s*# private:end\s*$`)
	privateEnd = regexp.MustCompile(`# \[private-line\]\s*$`)
	publicLine = regexp.MustCompile(`^(\s*)# \[public-line\] `)
)

// ForEdition is the description of the running build: the markers are applied or, where the build hides nothing, the bytes are kept as they are.
func ForEdition(raw []byte) []byte { return ForEditionOf(raw, edition.Private()) }

// ForEditionOf is ForEdition for an edition given.
func ForEditionOf(raw []byte, private bool) []byte {
	if private {
		return raw
	}
	var out [][]byte
	skip := false
	for _, l := range bytes.Split(raw, []byte("\n")) {
		switch {
		case start.Match(l):
			skip = true
		case end.Match(l):
			skip = false
		case skip, privateEnd.Match(l):
		case publicLine.Match(l):
			out = append(out, publicLine.ReplaceAll(l, []byte("$1")))
		default:
			out = append(out, l)
		}
	}
	return bytes.Join(out, []byte("\n"))
}
