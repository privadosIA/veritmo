// Package shotprompt reads a timed shot prompt: the text written for the big video services, a single continuous take of a given length with a subject,
// framing and camera, lighting and look, audio, a timed sequence, acting rules and restrictions (openspec change import-timed-shot-prompt, D1).
//
// The reader is a pure function: no model, no file, no clock. Headings are recognised in Spanish and English, with case and accents ignored. What it
// cannot read it does not guess: a problem that would make the project wrong is an error, a doubtful one is a warning in Prompt.Warnings, and the
// preview shows both before anything is created.
package shotprompt

// Kind says what a line of the sequence is.
type Kind string

const (
	// Action is anything that is not speech: the beat of the scene ("she shows guilt").
	Action Kind = "action"
	// OffscreenSpeech is a line said by a voice that is not on screen.
	OffscreenSpeech Kind = "offscreen"
	// SubjectSpeech is a line said by the subject.
	SubjectSpeech Kind = "subject"
)

// Event is one timed line of the sequence.
type Event struct {
	// At is the time in seconds from the start of the take (not of its block).
	At   float64 `json:"at"`
	Kind Kind    `json:"kind"`
	// Text is the line said (without quotes) for the two kinds of speech, and the whole line for an action.
	Text string `json:"text"`
	// Description is, for a speech line, what comes before the quoted text ("Voz masculina fuera de cámara, con textura de radio"), the acting of the line.
	Description string `json:"description,omitempty"`
	// Written is what the sequence said when an acting rule replaced the line (see Prompt.Warnings); empty otherwise.
	Written string `json:"written,omitempty"`
}

// Block is a stretch of the sequence with its own header (`[0–7.5s]`), or one made by the reader when the text has none.
type Block struct {
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Events []Event `json:"events"`
}

// Prompt is a timed shot prompt read.
type Prompt struct {
	// Duration is the length of the take in seconds: the one the text gives or, without it, the end of its last block.
	Duration float64 `json:"duration"`
	Subject  string  `json:"subject,omitempty"`
	// SubjectBlank: the text leaves the subject to be filled in; it is not converted until it is, or until there is a picture of the subject.
	SubjectBlank bool     `json:"subject_blank,omitempty"`
	Framing      string   `json:"framing,omitempty"`
	Lighting     string   `json:"lighting,omitempty"`
	Audio        string   `json:"audio,omitempty"`
	Blocks       []Block  `json:"blocks"`
	ActingRules  string   `json:"acting_rules,omitempty"`
	Restrictions []string `json:"restrictions,omitempty"`
	// Extra is the text under headings the reader does not know, kept as prompt text (each is also named in Warnings).
	Extra    []string `json:"extra,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}
