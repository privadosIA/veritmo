package assist

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// shotcompose.go: the shot prompt of a real video (openspec change shot-prompt-from-video). The program writes the text: the blocks in whole seconds, every
// line at its second in the words heard, where the shot changes, the sound and the restrictions. The model only puts the words of the descriptions, in the
// language of the text, so it cannot move a line out of its block, invent a restriction or change what was said.

// Blank subjects, as the reader of shot prompts knows them (importer/shotprompt).
const (
	blankSubjectES = "[rellénalo tú]"
	blankSubjectEN = "[fill this in]"
)

// maxLineWords is the most words of a line: what a clip holds with the video model speaking fast (3.6 a second, 5 s a clip and a breath).
const maxLineWords = 17

const composeSystem = "You are given the NOTES of a real video, cut into numbered blocks. Write the descriptions of a shot prompt that remakes it. " +
	"Reply with ONE JSON object and nothing else, with the keys \"subject\" (who or what is on screen), \"framing\" (shot size, camera position and whether it moves), " +
	"\"lighting\" (light, background, colour), \"acting_rules\" (how the subject acts, one sentence, or empty) and \"actions\": an array with exactly one string per block, in order, " +
	"saying what happens in that block. Describe only what the notes say: no action, detail or sound that they do not give. " +
	"Write NO spoken words, quotations, times or restrictions: the program adds them. "

// composed is what the model writes.
type composed struct {
	Subject     string   `json:"subject"`
	Framing     string   `json:"framing"`
	Lighting    string   `json:"lighting"`
	ActingRules string   `json:"acting_rules"`
	Actions     []string `json:"actions"`
}

// writeFromVideo asks the model for the descriptions, once and again if they cannot be read, and composes the text.
func (a *Assistant) writeFromVideo(ctx context.Context, in ShotPromptInput) (ShotPromptResult, error) {
	n := *in.Video
	lang, name := "en", "English"
	if in.Language == "es" {
		lang, name = "es", "Spanish"
	}
	user := "Notes of the video:\n" + n.Text() + "\nWrite every value in " + name + ". There are " + fmt.Sprint(len(n.Blocks)) + " blocks: \"actions\" has that many strings."
	var parts composed
	read := false
	for attempt := 0; attempt < 2 && !read; attempt++ {
		reply, _, err := a.generateOn(ctx, composeSystem, user, shotWriteTokens)
		if err != nil {
			return ShotPromptResult{}, err
		}
		if IsRefusal(Clean(reply, false)) {
			return ShotPromptResult{}, refused(a.Model)
		}
		parts = composed{}
		raw := ExtractJSONObject(reply)
		read = raw != "" && json.Unmarshal([]byte(raw), &parts) == nil && len(parts.Actions) == len(n.Blocks)
	}
	var warnings []string
	if !read {
		parts = composed{}
		warnings = append(warnings, "the writer's answer could not be read: the descriptions are the ones of the vision model, in English")
	}
	text := composeShotPrompt(n, parts, lang)
	check := in.Check(text)
	warnings = append(warnings, readerWarnings(check.Problems)...)
	return ShotPromptResult{Text: text, Blocks: check.Blocks, Seconds: check.Seconds, Model: a.Model, Warnings: warnings}, nil
}

// readerWarnings says the problems of the reader. That the video speaks faster than the video model is not a fault of the text, which is faithful: it is said so.
func readerWarnings(problems []string) []string {
	var out []string
	for _, p := range problems {
		if strings.HasPrefix(p, "the lines overlap") {
			out = append(out, "the video speaks faster than the video model says a line, and the text keeps it as it is: "+p)
			continue
		}
		out = append(out, "the reader found: "+p+" (correct it in the text before converting it)")
	}
	return out
}

// shotWords is the headings and the fixed words of a language.
type shotWords struct {
	duration, subject, framing, lighting, audio, sequence, rules, restrictions string
	says, offscreen, cut, noCuts, noMusic, blank, silent, noSpeech, speech     string
	quote                                                                      [2]string
}

var shotLanguages = map[string]shotWords{
	"en": {"DURATION", "SUBJECT", "FRAMING AND CAMERA", "LIGHTING AND LOOK", "AUDIO", "SEQUENCE", "ACTING RULES", "RESTRICTIONS",
		"The subject says", "Off-screen voice", "The shot changes.", "NO cuts", "NO music", blankSubjectEN, "No sound.",
		"Ambient sound or music, no speech.", "The voices heard in the video.", [2]string{`"`, `"`}},
	"es": {"DURACIÓN", "SUJETO", "ENCUADRE Y CÁMARA", "ILUMINACIÓN Y ASPECTO", "AUDIO", "SECUENCIA", "REGLAS DE ACTUACIÓN", "RESTRICCIONES",
		"El sujeto dice", "Voz fuera de cámara", "Cambia el plano.", "NO hacer cortes", "NO incluir música", blankSubjectES, "Sin sonido.",
		"Sonido ambiente o música, sin habla.", "Las voces que se oyen en el vídeo.", [2]string{"«", "»"}},
}

// timedLine is a line of the sequence at a whole second.
type timedLine struct {
	at   int
	text string
}

// composeShotPrompt writes the text of the notes with the model's descriptions (empty ones are taken from the notes).
func composeShotPrompt(n ShotNotes, parts composed, lang string) string {
	w := shotLanguages[lang]
	total := max(1, int(math.Round(n.Duration)))

	// The blocks in whole seconds; one that rounds to nothing joins the next.
	starts, actions := []int{0}, []string{""}
	for i, b := range n.Blocks {
		at := min(int(math.Round(b.Start)), total-1)
		action := b.Action
		if i < len(parts.Actions) && plain(parts.Actions[i]) != "" {
			action = parts.Actions[i]
		}
		switch {
		case i == 0:
			actions[0] = plain(action)
		case at > starts[len(starts)-1]:
			starts, actions = append(starts, at), append(actions, plain(action))
		default:
			actions[len(actions)-1] = strings.TrimSpace(actions[len(actions)-1] + " " + plain(action))
		}
	}

	var lines []timedLine
	for i, action := range actions {
		if action != "" {
			lines = append(lines, timedLine{starts[i], safeAction(action, lang)})
		}
	}
	for _, c := range n.Cuts {
		if at := int(math.Round(c)); at > 0 && at < total {
			lines = append(lines, timedLine{at, w.cut})
		}
	}
	for _, p := range n.Place() {
		who := w.offscreen
		if p.Speaker == SpeakerSubject {
			who = w.says
		}
		for _, piece := range clipLines(p.HeardLine) {
			said := plain(piece.Text)
			if said == "" {
				continue
			}
			lines = append(lines, timedLine{max(0, min(int(math.Round(piece.Start)), total-1)), who + ": " + w.quote[0] + said + w.quote[1]})
		}
	}
	slices.SortStableFunc(lines, func(x, y timedLine) int { return x.at - y.at })

	var b strings.Builder
	head := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", name, value)
		}
	}
	head(w.duration, fmt.Sprintf("%d s", total))
	subject := firstOf(parts.Subject, n.Look.Subject)
	if n.SubjectUnknown {
		subject = w.blank
	}
	head(w.subject, subject)
	head(w.framing, firstOf(parts.Framing, n.Look.Framing))
	head(w.lighting, firstOf(parts.Lighting, n.Look.Lighting))
	audio := w.noSpeech
	switch {
	case len(n.Lines) > 0:
		audio = w.speech
	case n.Silent:
		audio = w.silent
	}
	head(w.audio, audio)
	b.WriteString(w.sequence + "\n")
	for i, start := range starts {
		end := total
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		fmt.Fprintf(&b, "[%d–%d s]\n", start, end)
		for _, l := range lines {
			if l.at >= start && l.at < end {
				fmt.Fprintf(&b, "%02d:%02d — %s\n", l.at/60, l.at%60, l.text)
			}
		}
	}
	if !n.SubjectUnknown {
		head(w.rules, plain(parts.ActingRules))
	}
	var restrictions []string
	if len(n.Cuts) == 0 {
		restrictions = append(restrictions, w.noCuts)
	}
	if n.Silent {
		restrictions = append(restrictions, w.noMusic)
	}
	head(w.restrictions, strings.Join(restrictions, "; "))
	return b.String()
}

// clipLines cuts a line into pieces a clip can say, at the end of a phrase when there is one, each at the second its first word was heard.
func clipLines(l HeardLine) []HeardLine {
	if len(strings.Fields(l.Text)) <= maxLineWords || len(l.Words) == 0 {
		return []HeardLine{l}
	}
	var out []HeardLine
	words := l.Words
	for len(words) > 0 {
		n := min(len(words), maxLineWords)
		if n < len(words) {
			for i := n; i > maxLineWords/2; i-- {
				if strings.ContainsAny(words[i-1].Text[max(0, len(words[i-1].Text)-1):], ",;:.?!") {
					n = i
					break
				}
			}
		}
		piece := HeardLine{Start: words[0].Start, End: words[n-1].End, Words: words[:n]}
		texts := make([]string, n)
		for i, w := range words[:n] {
			texts[i] = w.Text
		}
		piece.Text = strings.Join(texts, " ")
		out = append(out, piece)
		words = words[n:]
	}
	return out
}

var quotesRe = regexp.MustCompile(`["“”«»]`)

// plain is a text of one line with no junk and no quotation marks (the reader takes a quoted text for speech).
func plain(s string) string {
	return strings.TrimSpace(quotesRe.ReplaceAllString(Clean(s, false), ""))
}

var speechLike = regexp.MustCompile(`(?i)^(?:(?:el sujeto|the subject|\p{L}+)\s+(?:dice|susurra|exclama|murmura|says|whispers|exclaims|murmurs|speaks)\b|(?:voz|voice)\b)`)

// safeAction keeps an action from being read as a line that is said.
func safeAction(s, lang string) string {
	if !speechLike.MatchString(s) {
		return s
	}
	if lang == "es" {
		return "Se ve cómo " + s
	}
	return "Seen on screen: " + s
}

func firstOf(a, b string) string {
	if a = plain(a); a != "" {
		return a
	}
	return plain(b)
}
