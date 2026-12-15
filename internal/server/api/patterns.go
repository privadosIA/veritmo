package api

import (
	"regexp"

	"veritmo/internal/platform/media"
)

// projectIDPattern is what a project id looks like: letters, digits and "._-", starting with a letter or digit, up to 64, and not a name that
// Windows reserves for its devices (media.ReservedName). It has the MatchString of a regexp, so every place that checks an id keeps its call.
type projectIDPattern struct{ re *regexp.Regexp }

// MatchString reports whether id is a valid project id.
func (p projectIDPattern) MatchString(id string) bool {
	return p.re.MatchString(id) && !media.ReservedName(id)
}

// ProjectIDPattern is what a project id looks like.
var ProjectIDPattern = projectIDPattern{regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)}

// LanguagePattern is an ISO 639-1 (or 639-2) language code such as es or en.
var LanguagePattern = regexp.MustCompile(`^[a-z]{2,3}$`)
