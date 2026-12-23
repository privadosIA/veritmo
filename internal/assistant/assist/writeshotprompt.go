package assist

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// writeshotprompt.go: the assistant writes a whole timed shot prompt from an idea (openspec change assist-write-shot-prompt). The text is in the headings
// format the shot prompt reader (importer/shotprompt) reads, so the person reads and edits it before converting it; it is checked with the reader and, once, written
// again with the errors.

// Limits of the writer.
const (
	// MaxShotIdeaLen is the longest idea, in characters.
	MaxShotIdeaLen = 2000
	// MaxShotNotesLen is the longest text of notes of a video (ShotPromptInput.Notes): eight blocks and the lines of two minutes of speech.
	MaxShotNotesLen = 24000
	// MaxShotExamples and MaxShotExampleLen are the examples of the house style a call can carry: a timed shot prompt is long (the owner's own is about 3 000).
	MaxShotExamples   = 3
	MaxShotExampleLen = 6000
	// MinShotSeconds and MaxShotSeconds bound the length asked for.
	MinShotSeconds = 5
	MaxShotSeconds = 120
	// DefaultShotSeconds is the length when the person gives none and the idea says none.
	DefaultShotSeconds = 30
)

// shotWriteTokens is the room of the text: a take of 120 s has well over a hundred timed lines.
const shotWriteTokens = 6000

// ErrShotPromptInvalid is the failure of the writer: after the retry the text still does not pass the reader. Its message carries the reader's own errors.
var ErrShotPromptInvalid = errors.New("the assistant wrote a shot prompt the reader does not accept")

// ShotCheck is what the reader says of a text: how many blocks and seconds it has and what is wrong with it (nothing, when it can be converted).
type ShotCheck struct {
	Blocks   int
	Seconds  float64
	Problems []string
}

// ShotChecker reads a shot prompt as the conversion does. It is injected because the cut into clips lives in a package that depends on this one.
type ShotChecker func(text string) ShotCheck

// ShotPromptInput is what the writer is told.
type ShotPromptInput struct {
	Idea string
	// Video, when set, replaces the idea: what was seen and heard of a real video. The times of the take are written by the program from it and the model
	// only puts the words of the descriptions (see writeFromVideo).
	Video *ShotNotes
	// KeepProblems makes a text that still has problems after the retry an answer, with the problems as warnings, instead of ErrShotPromptInvalid: the
	// person corrects it in the text (a line of a video can be longer than a clip, and the work of reading the video is not thrown away for it).
	KeepProblems bool
	// Language of the headings and of the lines the subject says: "es" or "en"; empty follows the language of the idea.
	Language string
	// Seconds is the length of the take (0: the model picks a length that fits the idea, 30 s when it has no reason to choose another).
	Seconds float64
	// Check is the reader's verdict on a text. Required.
	Check ShotChecker
}

// ShotPromptResult is the text and what the reader made of it.
type ShotPromptResult struct {
	Text    string
	Blocks  int
	Seconds float64
	// Model is the model that wrote it.
	Model string
	// Warnings are for the person to read (the preferred model is not installed and another wrote it).
	Warnings []string
}

// PreferredShotPromptModel is the model that writes shot prompts when none is saved and the provider has it installed: measured on two ideas against
// qwen3:8b and qwen3.8:27b (openspec change assist-write-shot-prompt, D4).
const PreferredShotPromptModel = "gemma4:26b"

// ValidateShotExamples checks the examples of the shot prompt writer: at most MaxShotExamples, each a prompt of at most MaxShotExampleLen characters.
func ValidateShotExamples(ex []Example) error {
	if len(ex) > MaxShotExamples {
		return fmt.Errorf("%w: examples has %d items: the most is %d", ErrInvalidInput, len(ex), MaxShotExamples)
	}
	for i, e := range ex {
		if strings.TrimSpace(e.Prompt) == "" {
			return fmt.Errorf("%w: examples[%d] has no prompt", ErrInvalidInput, i)
		}
		if n := len([]rune(e.Prompt)); n > MaxShotExampleLen {
			return fmt.Errorf("%w: examples[%d].prompt has %d characters: the most is %d", ErrInvalidInput, i, n, MaxShotExampleLen)
		}
	}
	return nil
}

// ShotPromptSkeleton and ShotPromptSkeletonES are the minimal example of the format that the system prompt carries, in English and in Spanish (the one of the
// language asked: a model given English headings to copy mixes them into a Spanish text, `SEQUENCIA`): a take of 10 s, invented, with its headings, two blocks
// and timed lines (an action, a line from off screen and a line the person on screen says). Both have to pass the reader (a test in internal/story reads them).
const ShotPromptSkeleton = `DURATION: 10 s
SUBJECT: A fisherman of fifty, grey stubble, a yellow raincoat.
FRAMING AND CAMERA: Medium close-up, fixed camera at eye level, 50 mm lens, no movement.
LIGHTING AND LOOK: Pale dawn light from the left, a grey sea behind him, natural colour.
AUDIO: A woman's voice off-screen, clear, from a boat nearby; waves and gulls; no music.
SEQUENCE
[0–5 s]
00:00 — Off-screen voice: "Did you catch anything?"
00:01 — He looks up from his net and shakes his head slowly.
00:03 — He says: "Not today."
00:04 — He goes back to a still, neutral face.
[5–10 s]
00:05 — Off-screen voice: "Tomorrow, then."
00:06 — He looks at the sea and smiles a little.
00:08 — He says: "Tomorrow."
00:09 — He goes back to a still, neutral face.
ACTING RULES: He speaks quietly and never looks at the camera.
RESTRICTIONS: NO camera movement; NO cuts; NO music; NO text on screen.
`

// The headings the reader knows, as the user message gives them when the language is fixed: a model that is left to choose mixes the two (SEQUENCIA).
const (
	shotHeadingsES = "DURACIÓN, SUJETO, ENCUADRE Y CÁMARA, ILUMINACIÓN Y ASPECTO, AUDIO, SECUENCIA, REGLAS DE ACTUACIÓN, RESTRICCIONES"
	shotHeadingsEN = "DURATION, SUBJECT, FRAMING AND CAMERA, LIGHTING AND LOOK, AUDIO, SEQUENCE, ACTING RULES, RESTRICTIONS"
)

// ShotPromptSkeletonES is the same minimal example in Spanish, with the Spanish headings, for a request that asks for `language: es`.
const ShotPromptSkeletonES = `DURACIÓN: 10 segundos
SUJETO: Un pescador de cincuenta años, barba gris de unos días, impermeable amarillo.
ENCUADRE Y CÁMARA: Plano medio corto, cámara fija a la altura de los ojos, objetivo de 50 mm, sin movimiento.
ILUMINACIÓN Y ASPECTO: Luz pálida del amanecer desde la izquierda, mar gris al fondo, color natural.
AUDIO: Una voz de mujer fuera de cámara, clara, desde una barca cercana; olas y gaviotas; sin música.
SECUENCIA
[0–5 s]
00:00 — Voz de mujer fuera de cámara: «¿Has pescado algo?»
00:01 — Él levanta la vista de la red y niega despacio con la cabeza.
00:03 — Él dice: «Hoy no».
00:04 — Vuelve a una cara quieta y neutra.
[5–10 s]
00:05 — Voz de mujer fuera de cámara: «Mañana, entonces».
00:06 — Él mira el mar y sonríe un poco.
00:08 — Él dice: «Mañana».
00:09 — Vuelve a una cara quieta y neutra.
REGLAS DE ACTUACIÓN: Habla en voz baja y no mira nunca a cámara.
RESTRICCIONES: NO mover la cámara; NO hacer cortes; NO incluir música; NO incluir texto en pantalla.
`

const shotWriteSystemBase = "You write the prompt of ONE continuous video shot (a single take with no cuts) from an idea, as plain text in the exact format below, so that a program can read it. " +
	"Reply with the text only: no preamble, no explanation, no code fence, no markdown (no #, no **).\n\n" +
	"Format, one heading per line in capitals (use the Spanish headings when the shot is in Spanish, the English ones otherwise):\n" +
	"DURACIÓN / DURATION: the length, e.g. `30 s`\n" +
	"SUJETO / SUBJECT: who is on screen: age, look, clothes (leave it empty when the idea gives no person)\n" +
	"ENCUADRE Y CÁMARA / FRAMING AND CAMERA: shot size, lens, camera position, and whether the camera is still\n" +
	"ILUMINACIÓN Y ASPECTO / LIGHTING AND LOOK: the light, the background, the colour, the texture\n" +
	"AUDIO / AUDIO: the voices (an off-screen voice: its sex and, if any, its effect such as a radio), the ambience, whether there is music\n" +
	"SECUENCIA / SEQUENCE: then the blocks, each with a header `[a–b s]` on its own line and, under it, timed lines `mm:ss — text`\n" +
	"REGLAS DE ACTUACIÓN / ACTING RULES: rules about how the subject acts or speaks\n" +
	"RESTRICCIONES / RESTRICTIONS: what must NOT happen, each as `NO ...`, separated by semicolons\n\n" +
	"The sequence follows these rules, which the program checks:\n" +
	"- Use one set of headings only, spelled exactly as listed: the Spanish ones or the English ones, never a mix (`SEQUENCIA` is not a heading).\n" +
	"- The blocks are in time order, with no gap and no overlap: the first starts at 0 and the last ends exactly at the DURATION. Every timed line is inside its block: strictly before the end of the block, so a line at 00:30 does not belong to a block that ends at 30 s.\n" +
	"- A timed line is an action (`00:04 — She looks away.`), a line said by a voice that is not on screen (`00:00 — Voz de radio fuera de cámara: «Primera emoción».` / " +
	"`00:00 — Off-screen radio voice: \"First emotion\".`) or a line the person on screen says (`00:04 — Ella dice: «Fuiste tú».` / `00:04 — She says: \"It was you.\"`). " +
	"Put the words said between quotation marks (« » or \" \"), and write `fuera de cámara` or `off-screen` before an off-screen line and `dice` or `says` before the subject's.\n" +
	"- A line is said at about 2.5 words a second and no clip holds more than 5 seconds, so a line of more than 7 words does not fit: split a longer speech in several lines, each in its own timed line with a pause between them. " +
	"Start a new block at a pause, about every 5 to 8 seconds, and never let a line run across the end of its block.\n" +
	"- Use exactly the steps and the lines of the idea, no more and no fewer: do not invent dialogue, voices, steps or events it does not name, and say each line only in the step it belongs to.\n" +
	"- If there is time left, make the actions longer (more time between the timed lines, slower beats); never repeat a step to fill it.\n" +
	"- Every block goes in this order: the cue (what starts the step: an off-screen voice, a call... only when the idea has one), the action, the line the person says, and a return to a neutral expression.\n" +
	"- The restrictions never contradict the sequence: do not forbid what the sequence shows (a line of dialogue, a phone, an expression).\n" +
	"- Write the words the person says in the language the idea gives them in; never translate a line the idea gives.\n" +
	"- Be concrete and visual, as for a director: no vague mood words, nothing the camera cannot see. Do not invent lines of dialogue the idea does not ask for.\n" +
	"When examples of the house style are given, follow their way of writing and their level of detail; never copy their subject or their lines."

// shotWriteSystem is the system prompt for a language: the format, then an example of it in that language (English when it is not fixed).
func shotWriteSystem(language string) string {
	skeleton := ShotPromptSkeleton
	if language == "es" {
		skeleton = ShotPromptSkeletonES
	}
	return shotWriteSystemBase + "\nAn example of the format only, an invented take of 10 seconds: never copy its subject, its lines or its times.\n<example>\n" + skeleton + "</example>"
}

// shotRetryHint is what the retry always says: the timing mistake the models make (a line at the very second its block ends).
const shotRetryHint = "Remember: every timed line starts before its block ends, so a line at 00:05 does not belong to a block [0–5 s] (it belongs to the next one, or goes earlier), and the last line of a block starts at least a second before the block ends."

func shotWriteUser(in ShotPromptInput, feedback string, previous string) string {
	var b strings.Builder
	b.WriteString("Idea: " + strings.TrimSpace(in.Idea) + "\n")
	switch in.Language {
	case "es":
		b.WriteString("Write it all in Spanish, with these headings exactly as spelled, each on its own line: " + shotHeadingsES + ". Do not mix them with the English ones.\n")
	case "en":
		b.WriteString("Write it all in English, with these headings exactly as spelled, each on its own line: " + shotHeadingsEN + ". Do not mix them with the Spanish ones.\n")
	default:
		b.WriteString("Write it in the language of the idea (Spanish or English), with the headings of that language.\n")
	}
	if in.Seconds > 0 {
		fmt.Fprintf(&b, "Length of the take: exactly %g seconds (DURATION and the end of the last block).\n", in.Seconds)
	} else {
		fmt.Fprintf(&b, "Length of the take: the one that fits the idea, %d seconds if it does not say.\n", DefaultShotSeconds)
	}
	if feedback != "" {
		b.WriteString("\nYour previous text:\n" + previous + "\n\nThe program that reads it found these problems:\n" + feedback + "\n" + shotRetryHint + "\nWrite the whole text again, with those problems fixed.\n")
	}
	return b.String()
}

var codeFenceRe = regexp.MustCompile("(?m)^\\s*```[a-zA-Z]*\\s*$")

// cleanShotText drops what a model puts around the text: reasoning blocks and code fences. The lines are kept as they are: the format is line by line.
func cleanShotText(reply string) string {
	reply = thinkRe.ReplaceAllString(reply, " ")
	if i := strings.Index(reply, "<think>"); i >= 0 {
		reply = reply[:i]
	}
	reply = codeFenceRe.ReplaceAllString(reply, "")
	return strings.TrimSpace(StripJunk(reply))
}

// WriteShotPrompt writes a timed shot prompt from an idea. The text is read with in.Check; when it has problems it is written again once with them, and a second
// failure is ErrShotPromptInvalid with the problems. A refusal is ErrRefused; a reply with no text is ErrEmpty.
func (a *Assistant) WriteShotPrompt(ctx context.Context, in ShotPromptInput) (ShotPromptResult, error) {
	fromVideo := in.Video != nil
	switch {
	case !fromVideo && strings.TrimSpace(in.Idea) == "":
		return ShotPromptResult{}, fmt.Errorf("%w: the idea is empty", ErrInvalidInput)
	case !fromVideo && len([]rune(in.Idea)) > MaxShotIdeaLen:
		return ShotPromptResult{}, fmt.Errorf("%w: the idea is longer than %d characters", ErrInvalidInput, MaxShotIdeaLen)
	case fromVideo && len([]rune(in.Video.Text())) > MaxShotNotesLen:
		return ShotPromptResult{}, fmt.Errorf("%w: the notes are longer than %d characters", ErrInvalidInput, MaxShotNotesLen)
	case in.Language != "" && in.Language != "es" && in.Language != "en":
		return ShotPromptResult{}, fmt.Errorf("%w: language must be \"es\" or \"en\"", ErrInvalidInput)
	case in.Seconds != 0 && (in.Seconds < MinShotSeconds || in.Seconds > MaxShotSeconds):
		return ShotPromptResult{}, fmt.Errorf("%w: seconds must be between %d and %d", ErrInvalidInput, MinShotSeconds, MaxShotSeconds)
	case in.Check == nil:
		return ShotPromptResult{}, fmt.Errorf("%w: no reader to check the text", ErrInvalidInput)
	}
	if fromVideo {
		return a.writeFromVideo(ctx, in)
	}
	var feedback, previous string
	var last ShotCheck
	for attempt := 0; attempt < 2; attempt++ {
		reply, _, err := a.generateOn(ctx, shotWriteSystem(in.Language), shotWriteUser(in, feedback, previous), shotWriteTokens)
		if err != nil {
			return ShotPromptResult{}, err
		}
		if IsRefusal(Clean(reply, false)) {
			return ShotPromptResult{}, refused(a.Model)
		}
		text := cleanShotText(reply)
		if text == "" {
			return ShotPromptResult{}, fmt.Errorf("%w: the model returned no text", ErrEmpty)
		}
		last = in.Check(text)
		if len(last.Problems) == 0 {
			return ShotPromptResult{Text: text, Blocks: last.Blocks, Seconds: last.Seconds, Model: a.Model}, nil
		}
		previous = text
		feedback = "- " + strings.Join(last.Problems, "\n- ")
	}
	if in.KeepProblems && previous != "" {
		warnings := make([]string, len(last.Problems))
		for i, p := range last.Problems {
			warnings[i] = "the reader found: " + p + " (correct it in the text before converting it)"
		}
		return ShotPromptResult{Text: previous, Blocks: last.Blocks, Seconds: last.Seconds, Model: a.Model, Warnings: warnings}, nil
	}
	return ShotPromptResult{}, fmt.Errorf("%w: %s", ErrShotPromptInvalid, strings.Join(last.Problems, "; "))
}
