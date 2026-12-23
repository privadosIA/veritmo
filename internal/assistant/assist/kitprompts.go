package assist

import (
	"context"
	"fmt"
	"strings"
)

// MaxKitStyleLen is the longest the description of a kit can be.
const MaxKitStyleLen = 300

const kitPromptsSystem = "You write the prompts a sound generator reads to make the one-shot drum sounds of a drum kit. " +
	"For each drum kind you are given, write ONE line in English of 6 to 14 words that describes that single drum sound in the style of the kit: " +
	"its character, material, room and processing. Describe a single struck hit, never a loop, a pattern, a rhythm or a note held. " +
	"Reply with exactly one line per kind, in the form `KIND: description`, with the kind in capitals as it was given, and nothing else."

// KitPrompts is what the model wrote: a prompt for each kind it was asked for (a kind it left out is not in the map).
type KitPrompts map[string]string

// ParseKitPrompts reads a reply of lines `KIND: description` for the asked kinds. Reasoning blocks, code fences, bullets, bold marks and quotes are dropped;
// a kind with no usable line is left out.
func ParseKitPrompts(reply string, kinds []string) KitPrompts {
	s := thinkRe.ReplaceAllString(reply, " ")
	if i := strings.Index(s, "<think>"); i >= 0 {
		s = s[:i]
	}
	out := KitPrompts{}
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		line = strings.Trim(strings.TrimSpace(line), "-*#> `")
		head, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		head = strings.Trim(strings.ToLower(strings.TrimSpace(head)), "*_` ")
		rest = strings.Trim(strings.TrimSpace(rest), "*_\"“”` ")
		if rest == "" {
			continue
		}
		for _, k := range kinds {
			if head == k && out[k] == "" {
				out[k] = rest
			}
		}
	}
	return out
}

// WriteKitPrompts asks the model for one prompt per kind of a drum kit in the style the person described.
func (a *Assistant) WriteKitPrompts(ctx context.Context, style string, kinds []string) (KitPrompts, error) {
	style = strings.TrimSpace(style)
	switch {
	case style == "":
		return nil, fmt.Errorf("%w: the description of the kit is empty", ErrInvalidInput)
	case len([]rune(style)) > MaxKitStyleLen:
		return nil, fmt.Errorf("%w: the description of the kit is longer than %d characters", ErrInvalidInput, MaxKitStyleLen)
	case len(kinds) == 0:
		return nil, fmt.Errorf("%w: no kinds of drum were asked for", ErrInvalidInput)
	}
	upper := make([]string, len(kinds))
	for i, k := range kinds {
		upper[i] = strings.ToUpper(k)
	}
	user := "Kit: " + style + "\nKinds: " + strings.Join(upper, ", ") + "\n(Answer in English.)"
	reply, _, err := a.generateOn(ctx, kitPromptsSystem, user, 400)
	if err != nil {
		return nil, err
	}
	if len(ParseKitPrompts(reply, kinds)) == 0 && IsRefusal(Clean(reply, false)) {
		return nil, refused(a.Model)
	}
	return ParseKitPrompts(reply, kinds), nil
}
