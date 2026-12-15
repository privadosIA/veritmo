// Package director writes the treatment of a music video and, for each piece of a chopped song, its image prompt, its video prompt, its camera, whether
// the singer is on camera and a note of continuity with the piece before (see spec music-videoclip, "Every piece has its image and video prompts").
//
// The treatment is one call: the look and the arc of the whole video, shown to the user and approved before any piece is written. The pieces are written
// in batches of a few, each batch given the treatment and the last two pieces written, so the character and the look stay the same. What the model writes
// is checked (variety, the cast, the singer, repeated pictures: see check.go); a batch with faults is asked again once with the faults listed, and what
// still fails is kept and marked for review. A model that refuses or answers something that is not what was asked is asked again once; then the pieces
// of that batch are asked one by one, and only then do they come from a fallback that says so. The style of the treatment is appended once by Veritmo
// to each image prompt: the model is told not to repeat it. Nothing here talks to a model directly: it asks a Chatter, which the server makes from the
// assistant routed to the task.
package director

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Who wrote a treatment or the prompts of a piece (Treatment.By, Prompts.By).
const (
	ByDirector = "director" // the model
	ByFallback = "fallback" // no model answered: they come from the style, the section and the lines
	ByUser     = "user"     // the person wrote or changed them
)

// BatchSize is how many pieces are written in one call: a short answer is more reliable, and a model that runs on the CPU answers slowly.
const BatchSize = 8

// Chatter is a model that answers one request with text.
type Chatter interface {
	Chat(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// Named is what a Chatter can also say: which provider and model it is, to record who wrote each piece.
type Named interface {
	Who() (provider, model string)
}

// Progresser is what a Chatter can also hear: how many pieces the director has written of the ones it has to write. The server uses it to say how far the
// run is and how long it has left.
type Progresser interface {
	Progress(done, of int)
}

func whoIs(c Chatter) (provider, model string) {
	if n, ok := c.(Named); ok {
		return n.Who()
	}
	return "", ""
}

// Song is what the director is told about the song.
type Song struct {
	Title string
	// Style is the caption of the song (its music style, and the voice that sings it). The director reads it to know the music; it never goes into a
	// picture's prompt.
	Style string
	// Lyrics are the written lyrics, with their section tags; empty for an instrumental song.
	Lyrics string
	// Sections are the sections the song has, by their tags in the lyrics and in order, without repeats: the arc may name only these.
	Sections []string
	// Idea is the person's own idea for the video, in their words (optional).
	Idea string
	// SingerShare is how many pieces of each chorus show the singer singing on camera, when the cast has a singer: 1 when zero.
	SingerShare int
}

// Look is how the whole video looks.
type Look struct {
	Palette string `json:"palette"`
	Lens    string `json:"lens"`
	Era     string `json:"era"`
	Grain   string `json:"grain"`
}

// CastMember is a recurring character of the video. At most one is the singer, the one shown singing.
type CastMember struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Singer      bool   `json:"singer,omitempty"`
	// Reference is the file (in the song's cast folder, see CastDir) of the picture of this member that every shot redraws, and ReferenceSource says where
	// it came from: ReferenceGenerated (made from the description with the image model) or ReferenceOwn (the person's). Empty until one is made.
	Reference       string `json:"reference,omitempty"`
	ReferenceSource string `json:"reference_source,omitempty"`
	// ReferenceModel is the id of the image model (catalog entry) that drew the picture, empty for the person's own. ReferencePrompt is what the person asked
	// to be drawn instead of the description, kept so that drawing again starts from it (empty: the description).
	ReferenceModel  string `json:"reference_model,omitempty"`
	ReferencePrompt string `json:"reference_prompt,omitempty"`
}

// The sources of a cast member's reference picture.
const (
	ReferenceGenerated = "generated"
	ReferenceOwn       = "own"
)

// CastDir is the folder, inside the song's direction folder, with the reference pictures of the cast.
const CastDir = "cast"

// UnmarshalJSON reads a cast member written as a plain description too (how earlier treatments kept them).
func (c *CastMember) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*c = CastMember{Name: strings.Join(firstWords(s, 3), " "), Description: s}
		return nil
	}
	type plain CastMember
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*c = CastMember(p)
	return nil
}

// Treatment is the idea of the whole video: what it is about, how it looks and what changes from verse to chorus.
type Treatment struct {
	Logline string       `json:"logline"`
	Look    Look         `json:"look"`
	Arc     string       `json:"arc"`
	Cast    []CastMember `json:"cast"`
	// Sets are the places the video happens in, 4 to 6, each a place and a situation taken from the lyrics and the idea ("the lighthouse at dusk", "a crowded
	// street at night"): each piece is in one of them, so the video does not stay in one place.
	Sets []string `json:"sets,omitempty"`
	// Idea is the person's idea it was written from.
	Idea string `json:"idea,omitempty"`
	// By says who wrote it; Approved says the person approved it (the pieces are written only from an approved one); Note says why a fallback was
	// used or which faults the checks found that the model did not put right.
	By       string `json:"by"`
	Approved bool   `json:"approved"`
	// CastApproved says the person approved the reference pictures of the cast: a video with continuity cast is made only from approved ones. Any change
	// of the cast (a member, its description or its picture) takes the approval back.
	CastApproved bool   `json:"cast_approved,omitempty"`
	Note         string `json:"note,omitempty"`
	// Provider and Model are what wrote it.
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

// Brief is a piece as the director is told of it.
type Brief struct {
	N       int
	Section string
	Lines   []string
	Start   float64
	Seconds float64
}

// Prompts are what is written for a piece.
type Prompts struct {
	// ImagePrompt is the picture of the piece: what the model wrote for it and, at the end, the style of the treatment, put there by Veritmo.
	ImagePrompt string `json:"image_prompt"`
	VideoPrompt string `json:"video_prompt"`
	Camera      string `json:"camera"`
	// ShotSize is wide, medium, close or detail; Energy is low, mid or high; Cast are the names of the cast members the picture shows.
	ShotSize string `json:"shot_size,omitempty"`
	// Set is the set of the treatment the piece is in.
	Set            string   `json:"set,omitempty"`
	Energy         string   `json:"energy,omitempty"`
	Cast           []string `json:"cast,omitempty"`
	SingerOnCamera bool     `json:"singer_on_camera"`
	ContinuityNote string   `json:"continuity_note"`
	// By says who wrote them (ByDirector, ByFallback or ByUser); Note says why a fallback was used.
	By   string `json:"by"`
	Note string `json:"note,omitempty"`
	// Review lists the faults the checks found and the model did not put right when asked again: the person should look at this piece.
	Review []string `json:"review,omitempty"`
	// Provider and Model are what wrote them (empty for a fallback or the person's own).
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
}

// Valid says what is wrong with a treatment a person is about to approve.
func (t Treatment) Valid() error {
	if strings.TrimSpace(t.Logline) == "" || strings.TrimSpace(t.Arc) == "" || strings.TrimSpace(t.Look.Palette) == "" {
		return fmt.Errorf("a treatment needs a logline, a palette and an arc")
	}
	singers := 0
	for _, c := range t.Cast {
		if c.Singer {
			singers++
		}
	}
	if singers > 1 {
		return fmt.Errorf("only one member of the cast can be the singer")
	}
	return nil
}

// Singer is the cast member who is the singer, if any.
func (t Treatment) Singer() (CastMember, bool) {
	for _, c := range t.Cast {
		if c.Singer {
			return c, true
		}
	}
	return CastMember{}, false
}

const treatSystem = "You are a music video director. Reply with ONE JSON object and nothing else, in English:\n" +
	`{"logline": "<one sentence, at most 30 words: what the video is about>", ` +
	`"look": {"palette": "<the colours>", "lens": "<the optics and the film format only, for example '35 mm anamorphic, shallow depth of field'; NOT shot sizes>", "era": "<the period or the world>", "grain": "<the texture: film grain, digital, painted...>"}, ` +
	`"arc": "<at most 60 words: what changes from the verses to the choruses; name ONLY sections the song has, they are given>", ` +
	`"cast": [{"name": "<one or two words>", "description": "<who they are and how they look, one line>", "singer": <true for the one who sings, else false>}], ` +
	`"sets": ["<4 to 6 sets: each a PLACE and its situation, in a few words, taken from the images of the lyrics and the idea>"]}` + "\n" +
	"Rules: if the song has a voice, exactly one cast member is the singer and their description matches that voice (a woman's voice: a woman; a man's: a man); " +
	"if the song has no voice, nobody is the singer. A cast member who is not needed is not listed. A set is a PLACE where the action happens (a street, a rooftop, a room, " +
	"the sea, a stage), with its light or weather: never an object, a person, a crowd, a reflection or an action (\"a rooftop at night\", not \"a glowing radio\" or \"a man running\"). " +
	"The sets are different places (not one place at different hours): " +
	"use the places the lyrics name (a street, the boats coming back, a room, a crowd) and the person's idea. Make it filmable with an image generator: concrete things, " +
	"no text on screen, no real people or brands. No preamble, no code fences."

// Treat asks for the treatment of the video. A refused, malformed or faulty answer (an arc that names a section the song does not have, no singer in
// the cast of a song with a voice...) is asked again once; if the second is no better the treatment is the fallback one (By ByFallback, with the reason
// in Note) when it was unreadable, or the model's own with the faults it kept in Note.
func Treat(ctx context.Context, c Chatter, s Song) Treatment {
	user := songBlock(s)
	provider, model := whoIs(c)
	var why string
	var kept *Treatment
	var faults []string
	for try := 0; try < 2; try++ {
		prompt := user
		if try > 0 {
			prompt += "\nYour previous answer was not what was asked (" + why + "). Reply with the JSON object only, and put it right."
		}
		reply, err := c.Chat(ctx, treatSystem, prompt, 800)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			why = err.Error()
			continue
		}
		t, err := parseTreatment(reply)
		if err != nil {
			why = err.Error()
			continue
		}
		t.Idea, t.By, t.Provider, t.Model = s.Idea, ByDirector, provider, model
		faults = checkTreatment(t, s)
		kept = &t
		if len(faults) == 0 {
			return t
		}
		why = strings.Join(faults, "; ")
	}
	if kept != nil {
		kept.Note = "the checks found this and the model did not put it right: " + strings.Join(faults, "; ") + ". Edit the treatment before approving it"
		return *kept
	}
	t := FallbackTreatment(s)
	t.Note = "no model wrote this treatment (" + why + "): it is made from the title and the style; edit it before approving"
	return t
}

func songBlock(s Song) string {
	var b strings.Builder
	if s.Title != "" {
		fmt.Fprintf(&b, "Song: %s\n", s.Title)
	}
	if s.Style != "" {
		fmt.Fprintf(&b, "Music style and voice: %s\n", s.Style)
	}
	if len(s.Sections) > 0 {
		fmt.Fprintf(&b, "Sections the song has (the arc may name only these): %s\n", strings.Join(s.Sections, ", "))
	}
	if s.Idea != "" {
		fmt.Fprintf(&b, "The person's own idea for the video (follow it): %s\n", s.Idea)
	}
	if strings.TrimSpace(s.Lyrics) != "" {
		fmt.Fprintf(&b, "Lyrics:\n%s\n", strings.TrimSpace(s.Lyrics))
	} else {
		b.WriteString("The song has no lyrics and no voice: it is instrumental, nobody is the singer.\n")
	}
	return b.String()
}

// object is the first JSON object in a model's reply (a model may wrap it in a code fence or a sentence).
func object(reply string) (string, error) {
	i, j := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if i < 0 || j <= i {
		return "", fmt.Errorf("it is not a JSON object")
	}
	return reply[i : j+1], nil
}

func parseTreatment(reply string) (Treatment, error) {
	raw, err := object(reply)
	if err != nil {
		return Treatment{}, err
	}
	var t Treatment
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return Treatment{}, fmt.Errorf("the JSON cannot be read: %v", err)
	}
	t.Logline, t.Arc = strings.TrimSpace(t.Logline), strings.TrimSpace(t.Arc)
	t.Look = Look{strings.TrimSpace(t.Look.Palette), strings.TrimSpace(t.Look.Lens), strings.TrimSpace(t.Look.Era), strings.TrimSpace(t.Look.Grain)}
	t.Sets = cleanSets(t.Sets)
	var cast []CastMember
	for _, c := range t.Cast {
		c.Name, c.Description = strings.TrimSpace(c.Name), strings.TrimSpace(c.Description)
		if c.Name == "" && c.Description == "" {
			continue
		}
		if c.Name == "" {
			c.Name = strings.Join(firstWords(c.Description, 2), " ")
		}
		cast = append(cast, c)
	}
	t.Cast, t.Approved, t.By, t.Note = cast, false, "", ""
	if err := t.Valid(); err != nil {
		return Treatment{}, err
	}
	return t, nil
}

func firstWords(s string, n int) []string {
	w := strings.Fields(s)
	if len(w) > n {
		w = w[:n]
	}
	return w
}

// FallbackTreatment is the treatment when no model wrote one: from the title and the idea, to be edited before it is approved.
func FallbackTreatment(s Song) Treatment {
	logline := "A music video for the song"
	if s.Title != "" {
		logline += " “" + s.Title + "”"
	}
	logline += "."
	if s.Idea != "" {
		logline += " " + strings.TrimSpace(s.Idea)
	}
	return Treatment{Logline: logline, By: ByFallback,
		Look: Look{Palette: "colours that match the mood of the song", Lens: "35 mm cinematic framing", Era: "contemporary", Grain: "light film grain"},
		Arc:  "Quiet and intimate in the verses, wider, brighter and more energetic in the choruses."}
}

// cleanSets trims the sets of a treatment, without the empty and the repeated ones.
func cleanSets(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if k := strings.ToLower(s); s != "" && !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	return out
}
