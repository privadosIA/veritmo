// Package story turns a story into the plan of a short film (change add-story-to-film): a treatment (logline, look, arc, cast, places, costumes), the beats
// (the scenes in order, each with its place, who is in it, what happens and its dialogue lines), a voice for each character and the prompts of each beat.
// It is the other way in of the director of the videoclip (internal/music/director): the treatment, the cast and the prompts share its types and its
// style, and the song flow is not touched. Nothing here talks to a model directly: it asks a Chatter, which the server makes from the assistant routed to
// the task.
package story

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"veritmo/internal/music/director"
)

// Dir is the folder, inside the video project that holds the story, with its files; File is the file that keeps everything the steps wrote.
const (
	Dir  = "story"
	File = "story.json"
)

// The length modes of a story.
const (
	// ModeNarrative is the length the story needs.
	ModeNarrative = "narrative"
	// ModeTimed is a number of seconds, kept within Tolerance.
	ModeTimed = "timed"
)

// Tolerance is how far the planned length of a timed story may be from its target, as a fraction of it.
const Tolerance = 0.15

// MaxLineChars is the longest a line of dialogue may be.
const MaxLineChars = 220

// MaxPeople is how many people a shot can hold (the editing model of the videoclip looks at up to this many references).
const MaxPeople = 4

// Input is what the person gives: the story and how long the film is.
type Input struct {
	// Text is the story.
	Text string `json:"text"`
	// Mode is ModeNarrative or ModeTimed; Seconds is the target of a timed story.
	Mode    string  `json:"mode"`
	Seconds float64 `json:"seconds,omitempty"`
	// Language is the language of the dialogue (a code such as "es" or "en_US"): the voices are chosen in it.
	Language string `json:"language"`
	// Idea is the person's own idea for the look (optional).
	Idea string `json:"idea,omitempty"`
}

// Valid says what is wrong with an input.
func (in Input) Valid() error {
	if strings.TrimSpace(in.Text) == "" {
		return fmt.Errorf("the story is empty")
	}
	if len(in.Text) > 60000 {
		return fmt.Errorf("the story is longer than 60000 characters")
	}
	switch in.Mode {
	case ModeNarrative:
	case ModeTimed:
		if in.Seconds < 10 || in.Seconds > 1800 {
			return fmt.Errorf("a timed story lasts between 10 and 1800 seconds, not %v", in.Seconds)
		}
	default:
		return fmt.Errorf("the length mode %q is not %s or %s", in.Mode, ModeNarrative, ModeTimed)
	}
	if strings.TrimSpace(in.Language) == "" {
		return fmt.Errorf("the language of the dialogue is needed")
	}
	return nil
}

// Costume is what a cast member wears in a place or over a stretch of beats. Place is the name of a place of the treatment; FromBeat and ToBeat (both
// 1-based, inclusive) are a stretch; the costume covers a shot when either says so. Reference is the file, in the cast folder, of the member's reference
// redrawn in this costume.
type Costume struct {
	Member   string `json:"member"`
	Place    string `json:"place,omitempty"`
	FromBeat int    `json:"from_beat,omitempty"`
	ToBeat   int    `json:"to_beat,omitempty"`
	Look     string `json:"look"`
	// Reference is the picture of the member in this costume (empty until it is made); ReferenceSource says where it came from.
	Reference       string `json:"reference,omitempty"`
	ReferenceSource string `json:"reference_source,omitempty"`
}

// Key is how a costume is named in a file: the member and what it covers.
func (c Costume) Key() string {
	switch {
	case c.Place != "":
		return director.Slug(c.Member) + "-" + director.Slug(c.Place)
	default:
		return fmt.Sprintf("%s-beats-%d-%d", director.Slug(c.Member), c.FromBeat, c.ToBeat)
	}
}

// Treatment is the idea of the film: the treatment of the videoclip (its Sets are the places) and the costumes.
type Treatment struct {
	director.Treatment
	Costumes []Costume `json:"costumes,omitempty"`
	// Genders is what the story says of each character (GenderFemale or GenderMale, by the name in the cast); a character it does not say anything of has none.
	// The voice is chosen by it, never by the name.
	Genders map[string]string `json:"genders,omitempty"`
}

// The genders a story may give a character.
const (
	GenderFemale = "female"
	GenderMale   = "male"
)

// Places are the places of the film (the Sets of the treatment).
func (t Treatment) Places() []string { return t.Sets }

// CostumeFor is the costume a member wears in a beat (1-based) that happens in a place, if one covers it: the first that says so.
func (t Treatment) CostumeFor(member, place string, beat int) (Costume, bool) {
	for _, c := range t.Costumes {
		if !strings.EqualFold(strings.TrimSpace(c.Member), strings.TrimSpace(member)) {
			continue
		}
		if c.Place != "" && strings.EqualFold(strings.TrimSpace(c.Place), strings.TrimSpace(place)) {
			return c, true
		}
		if c.FromBeat > 0 && beat >= c.FromBeat && beat <= c.ToBeat {
			return c, true
		}
	}
	return Costume{}, false
}

// Line is one line of dialogue.
type Line struct {
	Who  string `json:"who"`
	Text string `json:"text"`
}

// Beat is a scene of the story.
type Beat struct {
	// Place is the index of the place in Treatment.Sets.
	Place  int      `json:"place"`
	Who    []string `json:"who"`
	Action string   `json:"action"`
	Lines  []Line   `json:"lines,omitempty"`
	// Seconds is how long a beat with no lines lasts (0: the default, 4).
	Seconds float64 `json:"seconds,omitempty"`
	// Review lists the faults the checks found and the model did not put right.
	Review []string `json:"review,omitempty"`
}

// SilentSeconds is how long a beat with no lines and no seconds lasts.
const SilentSeconds = 4.0

// Plan is the beats of a film.
type Plan struct {
	Beats    []Beat `json:"beats"`
	By       string `json:"by"`
	Approved bool   `json:"approved"`
	Note     string `json:"note,omitempty"`
	// Provider and Model are what wrote it.
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

// Voice is the Piper voice of a cast member.
type Voice struct {
	Voice   string `json:"voice"`
	Speaker int    `json:"speaker,omitempty"`
}

// State is everything the steps of a story wrote, kept in File.
type State struct {
	Version   int                         `json:"version"`
	Input     Input                       `json:"input"`
	Treatment *Treatment                  `json:"treatment,omitempty"`
	Plan      *Plan                       `json:"plan,omitempty"`
	Voices    map[string]Voice            `json:"voices,omitempty"`
	Prompts   map[string]director.Prompts `json:"prompts,omitempty"`
	Score     *Score                      `json:"score,omitempty"`
	// Measured is how long each line takes to say with the voice it has (the voices step makes it); the shots are cut by it.
	Measured Durations `json:"measured,omitempty"`
}

// Score says where the music of the film comes from (design D6).
type Score struct {
	// Generate asks the music mode for an instrumental track made from the look, the arc and the length.
	Generate bool `json:"generate,omitempty"`
	// Track and Variant are a song of a music project (Project is that project; empty: this one); File is a source of the project.
	Project string `json:"project,omitempty"`
	Track   string `json:"track,omitempty"`
	Variant int    `json:"variant,omitempty"`
	File    string `json:"file,omitempty"`
	// Prompt is what the music mode was asked for (the director's words), RunID the run that makes it and Left why the film goes without a generated score.
	Prompt string `json:"prompt,omitempty"`
	RunID  string `json:"run_id,omitempty"`
	Left   string `json:"left,omitempty"`
}

// Load reads the state in dir; a project with none has an empty one.
func Load(dir string) (State, error) {
	raw, err := os.ReadFile(filepath.Join(dir, File))
	if os.IsNotExist(err) {
		return State{Version: 1}, nil
	}
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", File, err)
	}
	s.Version = 1
	return s, nil
}

// Save writes the state, whole or not at all.
func (s State) Save(dir string) error {
	s.Version = 1
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, File+".tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, File))
}

// genderWord says whether a description already says whether the person is a man or a woman.
var genderWord = regexp.MustCompile(`(?i)\b(man|woman|male|female|boy|girl|gentleman|lady|guy|he|she|his|her|hombre|mujer|chico|chica|niño|niña)\b`)

// FoldGenders puts what the story says of each member (a man or a woman) at the start of the description, when the description does not say it: the picture of the
// member and every redrawing of it are asked for from the description, and a model that is not told draws the other gender from "short dark hair, a wool
// sweater" (measured: a man drawn as a woman). It is idempotent.
func (t *Treatment) FoldGenders() {
	for i, m := range t.Cast {
		who := ""
		switch t.Genders[m.Name] {
		case GenderMale:
			who = "a man"
		case GenderFemale:
			who = "a woman"
		}
		if who == "" || genderWord.MatchString(m.Description) {
			continue
		}
		t.Cast[i].Description = strings.TrimSpace(who + ", " + m.Description)
	}
}
