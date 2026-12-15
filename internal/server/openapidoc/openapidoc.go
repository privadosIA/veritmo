// Package openapidoc turns the OpenAPI description of the server (internal/server/openapi.yaml) into the one of the running edition. The file is the
// private edition's: what only that edition has is between `# private:start` and `# private:end` lines, a line that ends in `# [private-line]` is
// its own, and a line that starts with `# [public-line] ` is a comment there and the line itself in the public edition. These are the rules
// scripts/sync-public.sh applies to the files that use `#` comments, so a public build made from the private tree and the exported tree say the same.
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

// ForEdition is the description of the running edition: the private one keeps the bytes as they are (the markers are comments), the public one loses
// the private blocks and lines and takes the markers off its own.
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
