package assist

import (
	"context"
	"fmt"
	"strings"
)

// MaxShotPromptLen is the longest free text ShotPrompt takes, in characters: a timed shot prompt is long (the owner's own is about 3 000), more than the
// 2 000 of a one-line task.
const MaxShotPromptLen = 8000

// shotPromptTokens is the room of the JSON the model writes: a take of 30 s has some forty timed lines.
const shotPromptTokens = 3000

const shotPromptSystem = "You put a description of one continuous video shot into a fixed JSON form, written in any language. Reply with ONE JSON object and nothing else " +
	"(no preamble, no code fence, no comments). The fields, all of them optional except blocks, are: " +
	"`duration` (seconds, number), `subject` (who or what is on screen), `framing` (shot size, lens, camera position and whether it moves), " +
	"`lighting` (light and look), `audio` (voices, ambience, music), `acting_rules` (rules about how the subject acts or speaks), " +
	"`restrictions` (an array of short strings, one per thing that must NOT happen, keeping their wording), " +
	"and `blocks`: an array, in time order and with no gap, of `{\"start\": <s>, \"end\": <s>, \"events\": [...]}`; " +
	"each event is `{\"at\": <seconds from the start of the whole shot>, \"kind\": \"action\" | \"offscreen\" | \"subject\", \"text\": \"...\", \"description\": \"...\"}`. " +
	"`kind` is \"offscreen\" for a line said by a voice that is not on screen, \"subject\" for a line the person on screen says (`text` is the words said, without quotes, " +
	"exactly as written and in the language written, never translated; `description` is how it is said) and \"action\" for anything else (`text` is the beat, e.g. \"she shows guilt\"). " +
	"Use the times of the description when it has them. When it has none, make blocks of about 7 seconds and put each event inside its block, in the order of the description. " +
	"If no length is given, the shot lasts as long as its last block. Keep the words of the description; do not invent lines, restrictions or details it does not give, " +
	"and use no field other than the ones listed."

// ShotPrompt puts the free text of a timed shot prompt (one that does not have the headings and the timed lines the reader knows) in the JSON form of
// internal/project/importer/shotprompt, which validates it: the reply is returned as text, not read here. A refusal is ErrRefused; a reply with no JSON
// object is ErrEmpty.
func (a *Assistant) ShotPrompt(ctx context.Context, text string) (string, error) {
	switch {
	case strings.TrimSpace(text) == "":
		return "", fmt.Errorf("%w: the text is empty", ErrInvalidInput)
	case len([]rune(text)) > MaxShotPromptLen:
		return "", fmt.Errorf("%w: the text is longer than %d characters", ErrInvalidInput, MaxShotPromptLen)
	}
	reply, _, err := a.generateOn(ctx, shotPromptSystem, "Description:\n"+strings.TrimSpace(text), shotPromptTokens)
	if err != nil {
		return "", err
	}
	if IsRefusal(Clean(reply, false)) {
		return "", refused(a.Model)
	}
	obj := ExtractJSONObject(reply)
	if obj == "" {
		return "", fmt.Errorf("%w: the model returned no JSON object", ErrEmpty)
	}
	return obj, nil
}

// ExtractJSONObject returns the first top-level `{...}` of a model reply (reasoning blocks and code fences around it dropped), or "" when there is none. It
// follows the braces and skips the ones inside strings, so a `}` in a line of dialogue does not end it.
func ExtractJSONObject(reply string) string {
	reply = thinkRe.ReplaceAllString(reply, " ")
	if i := strings.Index(reply, "<think>"); i >= 0 {
		reply = reply[:i]
	}
	start := strings.Index(reply, "{")
	if start < 0 {
		return ""
	}
	depth, inString, escaped := 0, false, false
	for i := start; i < len(reply); i++ {
		c := reply[i]
		switch {
		case escaped:
			escaped = false
		case inString && c == '\\':
			escaped = true
		case c == '"':
			inString = !inString
		case inString:
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return reply[start : i+1]
			}
		}
	}
	return ""
}
