package describe

// motion.go: the prompt of motion control from a picture: who moves and where, in natural light. Words that ask for strong light or colour burn the clip
// of the video model, so they are asked not to be written and are taken out if they are.

import (
	"regexp"
	"strings"

	"veritmo/internal/platform/edition"
)

// ForMotionControl is Options.For of the prompt of motion control.
const ForMotionControl = "motion-control"

var movingPersonSystem = "You write the prompt for a video in which the person of a reference picture moves. " +
	edition.DescribeLiteral() +
	"Reply with ONE paragraph in English, 30 to 60 words, about the person (an adult: body, hair, clothing) and the place, in natural light. " +
	"Say nothing of the pose, the framing or the style of the picture. Do not use words that ask for strong light or strong colour, such as bright, " +
	"vivid, vibrant, glowing, radiant or saturated. No preamble, no quotes, no lists."

var strong = regexp.MustCompile(`(?i)\b(brightly|brilliantly|vividly|bright|brilliant|vivid|vibrant|glowing|radiant|saturated|dazzling)\b[- ]?`)

var spaces = regexp.MustCompile(`  +`)

// calm takes the words of strong light and colour out of a prompt.
func calm(text string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(strong.ReplaceAllString(text, ""), " "))
}
