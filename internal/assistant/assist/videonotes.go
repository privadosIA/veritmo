package assist

import (
	"fmt"
	"sort"
	"strings"
)

// videonotes.go: the notes the writer of a shot prompt gets from a video (openspec change shot-prompt-from-video). The video is read apart (its cuts, the frames
// the vision model saw, the words Whisper heard); this puts what was seen and heard in blocks, says who speaks each line and writes the text the writer is given.
// Nothing here talks to a model, so it is tested with fakes.

// Limits of the notes.
const (
	// MaxVideoSeconds is the longest video a timed shot prompt is written from.
	MaxVideoSeconds = 120
	// VideoPause is the silence, in seconds, that ends a heard line.
	VideoPause = 0.6
)

// VideoBlock is a part of the video between two cuts, with what the vision model said happens in it.
type VideoBlock struct {
	Start, End float64
	// Action is what happens in the block, from its frames.
	Action string
	// Face is true when a person's face is on screen in the block.
	Face bool
}

// VideoLook is what the vision model says of the whole video, once.
type VideoLook struct {
	Subject  string
	Framing  string
	Lighting string
}

// HeardWord is a word Whisper heard, with its time in seconds.
type HeardWord struct {
	Text       string
	Start, End float64
}

// HeardLine is a line of speech: some words said together, with the second it starts and ends.
type HeardLine struct {
	Text       string
	Start, End float64
	// Words are the words of the line with their seconds: a line too long for a clip is cut between them.
	Words []HeardWord
}

// Speakers of a placed line.
const (
	SpeakerSubject   = "subject"
	SpeakerOffscreen = "offscreen"
)

// PlacedLine is a heard line put in the block it starts in, with who is guessed to say it.
type PlacedLine struct {
	HeardLine
	// Block is the index (from 0) of the block the line starts in.
	Block int
	// Speaker is SpeakerSubject when a face is on screen in its block and SpeakerOffscreen otherwise: a guess.
	Speaker string
}

// ShotNotes is everything known of a video, in the order the writer needs it.
type ShotNotes struct {
	Duration float64
	// Language is the language of the heard lines (an ISO code), empty when there is no speech.
	Language string
	// Sound is what the sound track is, as far as it is measured (no sound, silent, sound with no speech heard...); empty says nothing.
	Sound  string
	Blocks []VideoBlock
	Look   VideoLook
	Lines  []HeardLine
	// Cuts are the seconds where the video changes shot; none: it is one take.
	Cuts []float64
	// Silent: the video has no sound track, or a silent one.
	Silent bool
	// SubjectUnknown: the age of a person could not be judged: the writer is told to leave the subject blank and to say nothing of the person.
	SubjectUnknown bool
}

// LinesFromWords joins words into lines: a line ends at a silence longer than pause seconds (VideoPause when pause is 0) or at a word that ends a sentence
// (measured: a person who speaks without a pause says twenty seconds in one breath, which is no line a clip can say). A line longer than a clip is kept as
// it is: the shot prompt reader reports it and the person shortens it.
func LinesFromWords(words []HeardWord, pause float64) []HeardLine {
	if pause <= 0 {
		pause = VideoPause
	}
	words = dropCollapsedWords(words)
	for i := range words {
		words[i].Text = StripJunk(words[i].Text)
	}
	var out []HeardLine
	var cur *HeardLine
	for i, w := range words {
		t := strings.TrimSpace(w.Text)
		if t == "" {
			continue
		}
		if cur == nil {
			cur = &HeardLine{Start: w.Start}
		}
		if cur.Text != "" {
			cur.Text += " "
		}
		cur.Text += t
		cur.End = w.End
		cur.Words = append(cur.Words, HeardWord{Text: t, Start: w.Start, End: w.End})
		gap := -1.0 // no word after this one: the line ends
		if i+1 < len(words) {
			gap = words[i+1].Start - w.End
		}
		if gap < 0 || gap > pause || endsSentence(t) {
			out = append(out, *cur)
			cur = nil
		}
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

// collapsedWord is the length of a word that Whisper gave no time of its own: at most this, and sharing its second with another, it is what it writes over music
// (measured on a screencast: «por ver el video», four words in 0.05 s).
const collapsedWord = 0.06

// dropCollapsedWords drops the words that start at the same second as the one beside them and last almost nothing: Whisper heard no speech there.
func dropCollapsedWords(words []HeardWord) []HeardWord {
	short := func(w HeardWord) bool { return w.End-w.Start <= collapsedWord }
	same := func(a, b HeardWord) bool { return a.Start-b.Start < 0.001 && b.Start-a.Start < 0.001 }
	out := make([]HeardWord, 0, len(words))
	for i, w := range words {
		collapsed := short(w) && ((i > 0 && short(words[i-1]) && same(words[i-1], w)) || (i+1 < len(words) && short(words[i+1]) && same(w, words[i+1])))
		if !collapsed {
			out = append(out, w)
		}
	}
	return out
}

func endsSentence(word string) bool {
	return strings.HasSuffix(word, ".") || strings.HasSuffix(word, "?") || strings.HasSuffix(word, "!") || strings.HasSuffix(word, "…")
}

// Place puts every line in the block it starts in (a line that starts before the first block or after the last goes to the nearest one) and guesses who
// says it: the subject when a face is on screen in that block, a voice off screen otherwise.
func (n ShotNotes) Place() []PlacedLine {
	out := make([]PlacedLine, 0, len(n.Lines))
	for _, l := range n.Lines {
		b := n.blockAt(l.Start)
		speaker := SpeakerOffscreen
		if b >= 0 && n.Blocks[b].Face {
			speaker = SpeakerSubject
		}
		out = append(out, PlacedLine{HeardLine: l, Block: b, Speaker: speaker})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out
}

// blockAt is the block that holds second t, or the nearest one; -1 with no blocks.
func (n ShotNotes) blockAt(t float64) int {
	if len(n.Blocks) == 0 {
		return -1
	}
	for i, b := range n.Blocks {
		if t >= b.Start && t < b.End {
			return i
		}
	}
	if t < n.Blocks[0].Start {
		return 0
	}
	return len(n.Blocks) - 1
}

// Warnings are for the person to read: the lines whose speaker was guessed (the shot prompt names it and they may correct it in the text).
func (n ShotNotes) Warnings() []string {
	var out []string
	for _, p := range n.Place() {
		who := "an off-screen voice (no face on screen)"
		if p.Speaker == SpeakerSubject {
			who = "the person on screen (a face is on screen)"
		}
		out = append(out, fmt.Sprintf("the line «%s» at %s was given to %s: that is a guess, correct it in the text if it is wrong", p.Text, clock(p.Start), who))
	}
	return out
}

// Text is what the writer is given: the look of the whole video, then each block with what happens in it and the lines heard in it, with their seconds and
// the guessed speaker. It states when there is no speech so the writer writes no line.
func (n ShotNotes) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "VIDEO: %s long, %d blocks (cut at its shot changes).\n", seconds(n.Duration), len(n.Blocks))
	b.WriteString("WHOLE VIDEO\n")
	subject := orNone(n.Look.Subject)
	if n.SubjectUnknown {
		subject = "not described. Leave SUBJECT blank, call them only \"the subject\" and say nothing of their body, face, clothes or age"
	}
	fmt.Fprintf(&b, "Subject: %s\nFraming and camera: %s\nLighting and look: %s\n", subject, orNone(n.Look.Framing), orNone(n.Look.Lighting))
	if len(n.Lines) == 0 {
		b.WriteString("Speech: none was heard. Write no spoken line.\n")
	} else if n.Language != "" {
		fmt.Fprintf(&b, "Speech: heard in language %s. Keep the words exactly as heard.\n", n.Language)
	}
	if n.Sound != "" {
		b.WriteString("Sound: " + n.Sound + "\n")
	}
	placed := n.Place()
	for i, blk := range n.Blocks {
		face := "no face on screen"
		if blk.Face {
			face = "a face on screen"
		}
		fmt.Fprintf(&b, "BLOCK %d [%s–%s] (%s)\nWhat happens: %s\n", i+1, seconds(blk.Start), seconds(blk.End), face, orNone(blk.Action))
		for _, p := range placed {
			if p.Block != i {
				continue
			}
			who := "voice off screen"
			if p.Speaker == SpeakerSubject {
				who = "the person on screen"
			}
			fmt.Fprintf(&b, "Heard at %s (%s, guessed): \"%s\"\n", clock(p.Start), who, p.Text)
		}
	}
	return b.String()
}

func orNone(s string) string {
	if s = strings.TrimSpace(s); s != "" {
		return s
	}
	return "(not told)"
}

// seconds writes a time as the notes show it: whole seconds when it is, one decimal otherwise.
func seconds(s float64) string {
	if s == float64(int(s)) {
		return fmt.Sprintf("%d s", int(s))
	}
	return fmt.Sprintf("%.1f s", s)
}

// clock writes a time as mm:ss, the way the timed lines of a shot prompt are.
func clock(s float64) string {
	t := int(s)
	return fmt.Sprintf("%02d:%02d", t/60, t%60)
}
