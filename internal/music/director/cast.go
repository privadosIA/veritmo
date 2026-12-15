package director

import (
	"fmt"
	"regexp"
	"strings"
)

var slugUnsafe = regexp.MustCompile(`[^a-z0-9]+`)

// Slug is the name of a cast member as part of a file name: lower case letters and digits, apart by dashes ("Evan the Younger" -> "evan-the-younger").
func Slug(name string) string {
	s := strings.Trim(slugUnsafe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if s == "" {
		return "member"
	}
	return s
}

// Member is the cast member with that name (case apart), and its place.
func (t Treatment) Member(name string) (CastMember, int, bool) {
	for i, c := range t.Cast {
		if strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(name)) {
			return c, i, true
		}
	}
	return CastMember{}, -1, false
}

// CastReady says whether a video with continuity cast can be made: the cast has members, each has its reference picture, and the person approved them.
func (t Treatment) CastReady() error {
	if len(t.Cast) == 0 {
		return fmt.Errorf("the treatment has no cast: continuity cast needs at least one character with a reference picture")
	}
	for _, c := range t.Cast {
		if c.Reference == "" {
			return fmt.Errorf("the cast member %q has no reference picture yet: generate it or upload yours", c.Name)
		}
	}
	if !t.CastApproved {
		return fmt.Errorf("the reference pictures of the cast are not approved yet: look at them and approve them")
	}
	return nil
}

// Shows reports which members the prompts of a piece say it shows, by their names in the order of the cast: the names the director wrote in
// Prompts.Cast, or else the ones that appear (as words) in the image prompt. The singer, when the piece shows them singing, counts.
func (t Treatment) Shows(p Prompts) []CastMember {
	var out []CastMember
	for _, c := range t.Cast {
		named := false
		for _, n := range p.Cast {
			if strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(c.Name)) {
				named = true
			}
		}
		if !named && c.Name != "" {
			named = regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(c.Name) + `\b`).MatchString(p.ImagePrompt)
		}
		if !named && c.Singer && p.SingerOnCamera {
			named = true
		}
		if named {
			out = append(out, c)
		}
	}
	return out
}
