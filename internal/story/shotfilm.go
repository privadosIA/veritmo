package story

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"veritmo/internal/project/config"
	"veritmo/internal/project/importer/shotprompt"
)

// shotfilm.go: the dataset of a timed shot prompt (openspec changes import-timed-shot-prompt D2 and shot-prompt-as-dataset D2). The prompt is one continuous take
// that the video model cannot make in one clip, so it is cut into clips of the longest length the card holds, between two lines, and each clip is written as an
// entry of a video dataset in the lines the import reads (importer/takes.go): how long it lasts, where its first picture comes from, the clip it ends on or goes
// on from, and the lines and actions at a time, said by the video model itself (the same speech by the model as the story-to-film path: ModelSpeech, and the clips
// lasting what their frames allow). A line is never cut by a join: measured (task 2.0) a line in a clip shorter than itself comes out without its end. The
// dataset becomes a project through the import's preview and confirmation.

// ShotClipSeconds is the longest clip with speech that the 12 GB card makes (measured 2026-12-20, design D5): 121 frames at 24 fps, with room for the last word.
const ShotClipSeconds = 121.0 / 24

// shotWordsPerSecond is the most the video model says in a clip of a shot prompt, asked to speak fast (measured 2026-12-22: 13, 16 and 18 words in a 5 s clip, in
// English and in Spanish, all heard by Whisper; openspec change shot-prompt-from-video). The clips of a story keep the calm modelWordsPerSecond.
const shotWordsPerSecond = 3.6

// shotOffscreenEffects name the effect that an off-screen line takes from what the prompt says of the voice.
var (
	radioRe     = regexp.MustCompile(`(?i)\b(radio|altavoz|walkie|intercom|speaker)\b`)
	phoneRe     = regexp.MustCompile(`(?i)\b(tel[eé]fono|phone|telephone)\b`)
	megaphoneRe = regexp.MustCompile(`(?i)\b(meg[aá]fono|megaphone|bullhorn)\b`)
	maleRe      = regexp.MustCompile(`(?i)\b(masculin[ao]|male|hombre|man)\b`)
	femaleRe    = regexp.MustCompile(`(?i)\b(femenin[ao]|female|mujer|woman)\b`)
	notRe       = regexp.MustCompile(`(?i)^(no|do not|don't|never|sin|nunca)\s+`)
	spanishRe   = regexp.MustCompile(`(?i)[áéíóúñ¿¡]|\b(el|la|los|las|que|de|un|una|y|es|eres|fue|fuiste|tú|yo|por|con|no|sí|pero|para|esto|esta|como)\b`)
)

// ShotOptions is what the dataset of a shot prompt is made with.
type ShotOptions struct {
	// Base is the project the take goes into: only its animation engine is read (the clips are whole frames of it, and the video model that says the lines is
	// LTX 2.3). The project's defaults are the import's to fill.
	Base config.Config
	// SubjectImage is the name the picture of the subject has in the sources ("" draws the first picture from the text).
	SubjectImage string
	// HasRetouch says an editing model is installed: the keyframes are drawn with it, and the chain refreshes each clip's first frame with it.
	HasRetouch bool
	// Offscreen is how the off-screen lines are said: "" or "model" by the video model (the default), "separate" by a Chatbox voice (OffscreenVoice) mixed over the
	// clip.
	Offscreen      string
	OffscreenVoice string
	// Language is the language of the subject's lines ("es", "en"); empty reads it from the lines.
	Language string
	// Continuity is how the clips join (D7): "" or "keyframes" (the default: every clip starts from its own picture, the subject redrawn by the editing model, and
	// ends on the first picture of the next, so a join is the same picture on both sides) or "chain" (each clip goes on from the last frame of the one before,
	// refreshed with the subject). Keyframes need the picture of the subject and an editing model; without them the clips are chained, with a warning.
	Continuity string
	// Fit is what is done with a take in which more is said than the model can say in its time: "" keeps the times and reports it as blocking, FitStretch
	// lengthens the take and spreads the lines, without touching the words.
	Fit string
}

// The continuity of the clips of a shot prompt.
const (
	ContinuityKeyframes = "keyframes"
	ContinuityChain     = "chain"
)

// shotKeyframeSeed is the seed of every keyframe: the same for all, so what the editing model makes of the same picture varies only with the instruction (measured on
// the owner's prompt, casting-keyframes: the eight pictures came out as the same woman).
const shotKeyframeSeed = 4242

// keyframeInstruction is what the editing model is told for every keyframe: the same person as a calm still, in the framing and the light the take asks for (the
// picture of the subject gives the person, not the shot: measured, a full-body portrait redrawn "in the same framing" stayed full-body, and with the framing of the
// prompt it came out as the close-up). The text is the prompt's own, as it was written; without framing or lighting it is the person alone.
func keyframeInstruction(p *shotprompt.Prompt) string {
	const person = "Keep exactly the same face, hair, build and clothes as in the picture, with a calm neutral expression and the mouth closed."
	look := strings.Join(nonEmpty(p.Framing, p.Lighting), " ")
	if look == "" {
		return "Redraw this person in this scene, facing the camera. " + person
	}
	return "Redraw this person in this scene: " + look + " " + person
}

// ShotClip is one clip of the take.
type ShotClip struct {
	Scene string `json:"scene"`
	// Block is the block of the sequence that holds it (1 on).
	Block int `json:"block"`
	// Start and End are where it is in the take; Seconds is what the clip lasts (its frames at the engine's rate: never less than End-Start).
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Seconds float64 `json:"seconds"`
	Frames  int     `json:"frames"`
	// Lines are the speech lines said in it, in order.
	Lines []string `json:"lines,omitempty"`
}

// ShotDraft is the dataset a shot prompt becomes: one entry for each clip, in the tuple shape of the import ([id, title, lora_info, full_prompt]), with the clips
// for a timeline. It is not a project: the import's preview and confirmation make that.
type ShotDraft struct {
	Entries [][4]string
	Clips   []ShotClip
	// Seconds is what the clips add up to.
	Seconds float64
	// Warnings are doubts of the preview; Blocking are what stops the project (a line longer than a clip): the dataset is still answered, so it can be fixed.
	Warnings []string
	Blocking []string
	// Duration is the length of the take, longer than the prompt's when it was stretched.
	Duration float64
}

// span is where a line of speech is, estimated, in the take.
type span struct {
	start, end float64
	text       string
}

// lineSeconds is how long the model takes to say a line, estimated at the measured pace, with the breath after the last word.
func spokenSeconds(text string) float64 {
	return float64(len(strings.Fields(text)))/shotWordsPerSecond + modelSpeechTail
}

// speechSpans is where every line of speech of the take is.
func speechSpans(p *shotprompt.Prompt) []span {
	var spans []span
	for _, b := range p.Blocks {
		for _, e := range b.Events {
			if e.Kind != shotprompt.Action {
				spans = append(spans, span{start: e.At, end: e.At + spokenSeconds(e.Text), text: e.Text})
			}
		}
	}
	return spans
}

// shotEntry is a clip while the take is cut, before it is written as the lines of an entry.
type shotEntry struct {
	id, title string
	text      string
	duration  float64
	seed      int
	editFrom  string
	image     string
	endsOn    string
	after     string
	refresh   string
	motion    string
	lines     []string // the lines at a time, already written
}

// lines writes the entry as the dataset's full prompt (the lines the import reads, see importer/takes.go).
func (e shotEntry) fullPrompt(negative, speech string) string {
	out := []string{e.text, fmt.Sprintf("Duration: %v", round2(e.duration)), fmt.Sprintf("Seed: %d", e.seed)}
	if negative != "" {
		out = append(out, "Negative: "+negative)
	}
	out = append(out, "Speech: "+speech)
	for _, l := range [][2]string{{"Image", e.image}, {"Edit from", e.editFrom}, {"Ends on", e.endsOn}, {"After", e.after}, {"Refresh", e.refresh}} {
		if l[1] != "" {
			out = append(out, l[0]+": "+l[1])
		}
	}
	out = append(out, "Motion: "+e.motion)
	return strings.Join(append(out, e.lines...), "\n")
}

// BuildShot makes the dataset of a shot prompt. Nothing is written: the caller shows it and the person's confirmation goes through the import.
func BuildShot(p *shotprompt.Prompt, o ShotOptions) (ShotDraft, error) {
	if p == nil || len(p.Blocks) == 0 {
		return ShotDraft{}, fmt.Errorf("the shot prompt has no sequence")
	}
	if p.SubjectBlank && o.SubjectImage == "" {
		return ShotDraft{}, fmt.Errorf("the subject is blank: write who is on screen after SUBJECT (SUJETO), or give a picture of the subject")
	}
	cfg := o.Base
	if err := ModelSpeech(&cfg); err != nil {
		return ShotDraft{}, err
	}
	var draft ShotDraft
	draft.Warnings = append(draft.Warnings, p.Warnings...)

	switch o.Continuity {
	case "", ContinuityKeyframes, ContinuityChain:
	default:
		return ShotDraft{}, fmt.Errorf("continuity must be %q or %q, got %q", ContinuityKeyframes, ContinuityChain, o.Continuity)
	}
	separate := o.Offscreen == "separate"
	switch o.Offscreen {
	case "", "model", "separate":
	default:
		return ShotDraft{}, fmt.Errorf("offscreen must be \"model\" or \"separate\", got %q", o.Offscreen)
	}
	if separate && o.OffscreenVoice == "" {
		return ShotDraft{}, fmt.Errorf("offscreen \"separate\" needs offscreen_voice, a Chatbox voice")
	}

	if o.Fit != "" && o.Fit != FitStretch {
		return ShotDraft{}, fmt.Errorf("fit must be %q or empty, got %q", FitStretch, o.Fit)
	}
	overlapped := false
	if o.Fit == FitStretch {
		stretched := stretchShot(p)
		if stretched.Duration > p.Duration+0.05 {
			draft.Warnings = append(draft.Warnings, fmt.Sprintf("the take was stretched from %.0f s to %.0f s so that no line steps on the next; the words are the same", p.Duration, math.Ceil(stretched.Duration)))
		}
		p = stretched
	} else if overlapped = tooFast(p); overlapped {
		draft.Blocking = append(append(draft.Blocking, overlapProblem(p)), longLines(p)...)
	}
	draft.Duration = p.Duration

	lang := o.Language
	if lang == "" {
		lang = shotLanguage(p)
	}
	langName := map[string]string{"es": "Spanish", "en": "English"}[lang]
	if langName == "" {
		langName = lang
	}

	spans := speechSpans(p)

	anim := cfg.Defaults.Animate
	fixed := o.SubjectImage
	look := oneLineText(strings.Join(nonEmpty(p.Subject, p.Framing, p.Lighting), " "))
	if look == "" {
		look = "A person in a still take."
	}
	retouch := o.HasRetouch && fixed != ""
	keyframes := o.Continuity != ContinuityChain && retouch
	if o.Continuity != ContinuityChain && !keyframes {
		draft.Warnings = append(draft.Warnings, "keyframes need the picture of the subject and an editing model: the clips are chained from the last frame instead")
	}
	negative := shotNegative(p.Restrictions, "")
	if negative == "" {
		negative = "camera movement, cuts, text on screen, subtitles"
	}
	negative = oneLineText(negative)

	seed := 1
	if keyframes {
		seed = shotKeyframeSeed
	}
	instruction := oneLineText(keyframeInstruction(p))
	n := 0
	prev := ""
	var entries []shotEntry
	for bi, b := range p.Blocks {
		cuts, blocked := shotCuts(b, spans, bi+1)
		if !overlapped {
			draft.Blocking = append(draft.Blocking, blocked...)
		}
		for ci := 0; ci+1 < len(cuts); ci++ {
			start, end := cuts[ci], cuts[ci+1]
			last := ci+2 == len(cuts)
			fit, err := anim.FitClip(end-start, ShotClipSeconds)
			if err != nil {
				return ShotDraft{}, fmt.Errorf("block %d: %w", bi+1, err)
			}
			var inside []shotprompt.Event
			for _, e := range b.Events {
				if e.At >= start-1e-9 && (e.At < end-1e-9 || (last && e.At <= end+1e-9)) {
					inside = append(inside, e)
				}
			}
			sort.SliceStable(inside, func(i, j int) bool { return inside[i].At < inside[j].At })

			n++
			id := fmt.Sprintf("s%02d", n)
			length := float64(fit.Frames) / float64(fit.FPS)
			ent := shotEntry{id: id, duration: length, seed: seed}
			clip := ShotClip{Scene: id, Block: bi + 1, Start: start, End: end, Seconds: length, Frames: fit.Frames}
			title := ""
			for _, e := range inside {
				at := round2(e.At - start)
				switch e.Kind {
				case shotprompt.OffscreenSpeech:
					clip.Lines = append(clip.Lines, e.Text)
					brackets := []string{}
					if eff := shotEffect(p.Audio + " " + e.Description); eff != "" {
						brackets = append(brackets, eff)
					}
					if separate {
						brackets = append(brackets, "voice "+o.OffscreenVoice)
					} else if g := voiceGender(p.Audio + " " + e.Description); g != "" {
						brackets = append(brackets, g)
					}
					in := ""
					if len(brackets) > 0 {
						in = " (" + strings.Join(brackets, ", ") + ")"
					}
					ent.lines = append(ent.lines, fmt.Sprintf("Offscreen at %v%s: \"%s\"", at, in, quote(e.Text)))
				case shotprompt.SubjectSpeech:
					clip.Lines = append(clip.Lines, e.Text)
					ent.lines = append(ent.lines, fmt.Sprintf("Dialogue (%s) at %v: \"%s\"", strings.TrimSpace(subjectName(p)), at, quote(e.Text)))
				default:
					text := oneLineText(strings.TrimRight(strings.TrimSpace(e.Text), ". "))
					ent.lines = append(ent.lines, fmt.Sprintf("Action at %v: %s", at, text))
					if title == "" {
						title = text
					}
				}
			}
			ent.title = fmt.Sprintf("Block %d", bi+1)
			if title != "" {
				if r := []rune(title); len(r) > 60 {
					title = string(r[:60]) + "…"
				}
				ent.title += " · " + title
			}
			// the take is still: what is asked of the model is the acting and the speech, in the order they happen
			ent.motion = oneLineText(strings.Join(nonEmpty(p.Framing, p.Subject), " "))
			if ent.motion == "" {
				ent.motion = "A still take."
			}
			switch {
			case keyframes: // its own first picture: the subject redrawn, the same seed and instruction for all
				ent.text, ent.editFrom = instruction, fixed
			default:
				ent.text = look
				if fixed != "" && n == 1 {
					ent.image = fixed
				}
				if prev != "" {
					ent.after = prev
					if retouch {
						ent.refresh = fixed
					}
				}
			}
			if keyframes && prev != "" { // the clip before ends on the first picture of this one
				entries[len(entries)-1].endsOn = id
			}
			prev = id
			entries = append(entries, ent)
			draft.Clips = append(draft.Clips, clip)
			draft.Seconds += length
		}
		// a line that goes on after its block ends is cut by the join to the next block
		for _, sp := range spans {
			if sp.start >= b.Start-1e-9 && sp.start < b.End-1e-9 && sp.end > b.End+0.3 {
				draft.Warnings = append(draft.Warnings, fmt.Sprintf("the line «%s» (block %d) is estimated to end %.1f s after its block does: it may be cut by the join; end the block later or shorten the line", sp.text, bi+1, sp.end-b.End))
			}
		}
	}
	if keyframes {
		// nothing to warn of: every clip has the subject's own picture
	} else if fixed == "" {
		draft.Warnings = append(draft.Warnings, "no picture of the subject: the first picture is drawn from the text and the face has no reference to be brought back to along the chain")
	} else if !retouch {
		draft.Warnings = append(draft.Warnings, "no editing model is installed: the chained clips are not refreshed with the picture of the subject, so the face may drift along the take")
	}
	if p.Duration > 0 && draft.Seconds > p.Duration+1 {
		draft.Warnings = append(draft.Warnings, fmt.Sprintf("the clips last %.1f s together against the %.1f s of the take: each clip is made of whole frames of the engine", draft.Seconds, p.Duration))
	}
	speech := "model in " + langName
	for _, e := range entries {
		draft.Entries = append(draft.Entries, [4]string{e.id, e.title, "", e.fullPrompt(negative, speech)})
	}
	return draft, nil
}

// oneLineText collapses a text to a single line: the dataset is read line by line.
func oneLineText(s string) string { return strings.Join(strings.Fields(s), " ") }

// voiceGender reads from the description of a voice whether it is a man's or a woman's.
func voiceGender(text string) string {
	switch {
	case maleRe.MatchString(text):
		return "male"
	case femaleRe.MatchString(text):
		return "female"
	}
	return ""
}

// shotCuts is where a block is cut into clips: the ends of the block, and between them points that are never inside a line of speech, as late as the longest
// clip allows. A line longer than a clip is returned as a blocking problem.
func shotCuts(b shotprompt.Block, spans []span, block int) (cuts []float64, blocking []string) {
	const eps = 1e-6
	cuts = []float64{b.Start}
	s := b.Start
	for s < b.End-eps {
		e := s + ShotClipSeconds
		if e >= b.End-eps {
			e = b.End
		} else {
			// move the cut to where a line starts while it falls inside one
			for moved := true; moved; {
				moved = false
				for _, sp := range spans {
					if sp.start < e-eps && sp.end > e+eps {
						if sp.start <= s+eps {
							blocking = append(blocking, fmt.Sprintf("block %d: the line «%s» takes about %.1f s and no clip holds more than %.1f s: shorten it or split it in two lines", block, sp.text, sp.end-sp.start, ShotClipSeconds))
							e = math.Min(s+ShotClipSeconds, b.End)
							moved = false
							break
						}
						e = sp.start
						moved = true
					}
				}
			}
		}
		if e <= s+eps {
			break
		}
		cuts = append(cuts, round2(e))
		s = e
	}
	return cuts, blocking
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func quote(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), `"`, "'") }

// shotNegative is the negative prompt of the restrictions: each one without its "NO", joined.
func shotNegative(restrictions []string, base string) string {
	var parts []string
	if strings.TrimSpace(base) != "" {
		parts = append(parts, strings.TrimSpace(base))
	}
	for _, r := range restrictions {
		r = strings.TrimSpace(strings.TrimRight(r, ". "))
		r = notRe.ReplaceAllString(r, "")
		if r != "" {
			parts = append(parts, r)
		}
	}
	return strings.Join(parts, ", ")
}

// shotLanguage reads the language of the subject's lines: Spanish when they carry its letters or words, English otherwise.
func shotLanguage(p *shotprompt.Prompt) string {
	var said []string
	for _, b := range p.Blocks {
		for _, e := range b.Events {
			if e.Kind == shotprompt.SubjectSpeech {
				said = append(said, e.Text)
			}
		}
	}
	if len(said) > 0 && !spanishRe.MatchString(strings.Join(said, " ")) {
		return "en"
	}
	return "es"
}

// shotEffect is the effect an off-screen voice takes from what the prompt says of how it sounds.
func shotEffect(text string) string {
	switch {
	case radioRe.MatchString(text):
		return "radio"
	case phoneRe.MatchString(text):
		return "phone"
	case megaphoneRe.MatchString(text):
		return "megaphone"
	}
	return ""
}

func subjectName(p *shotprompt.Prompt) string {
	switch {
	case femaleRe.MatchString(p.Subject):
		return "The woman"
	case maleRe.MatchString(p.Subject):
		return "The man"
	}
	return "The person"
}
