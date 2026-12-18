package story

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"veritmo/internal/music/director"
)

const treatSystem = "You are a film director. Reply with ONE JSON object and nothing else, in English:\n" +
	`{"logline": "<one sentence, at most 30 words: what the film is about>", ` +
	`"look": {"palette": "<the colours>", "lens": "<the optics and the film format only, for example '35 mm, shallow depth of field'; NOT shot sizes>", "era": "<the period or the world>", "grain": "<the texture: film grain, digital, painted...>"}, ` +
	`"arc": "<at most 60 words: how the story changes from the beginning to the end>", ` +
	`"cast": [{"name": "<one or two words, as the story calls them>", "gender": "<female or male, as the story says; leave it empty when it does not say>", "description": "<who they are and how they look, one line: age, build, hair, clothes they usually wear>"}], ` +
	`"places": ["<2 to 6 places where the story happens, each a PLACE and its light or weather, in a few words>"], ` +
	`"costumes": [{"member": "<a cast name>", "place": "<one of the places>", "look": "<what they wear there, one line>"}]}` + "\n" +
	"Rules: the cast are the characters of the story, as many as it has (at most 6; those who do not appear are not listed). A place is a PLACE (a street, a room, a pier), never an object, a person or an action. " +
	"The costumes list ONLY the changes of clothes the story has or needs (rain, a party, a night): a character who wears the same everywhere has none. " +
	"Make it filmable with an image generator: concrete things, no text on screen, no real people or brands. The story is told in the person's language but you write in English, " +
	"keeping the names of the characters as the story writes them. No preamble, no code fences."

// Treat asks for the treatment of the film. A refused or malformed answer is asked again once; if the second is no better the treatment is the fallback one
// (By director.ByFallback, with the reason in Note).
func Treat(ctx context.Context, c director.Chatter, in Input) Treatment {
	user := storyBlock(in)
	provider, model := who(c)
	var why string
	var kept *Treatment
	var faults []string
	for try := 0; try < 2; try++ {
		prompt := user
		if try > 0 {
			prompt += "\nYour previous answer was not what was asked (" + why + "). Reply with the JSON object only, and put it right."
		}
		reply, err := c.Chat(ctx, treatSystem, prompt, 1200)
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
		t.Idea, t.By, t.Provider, t.Model = in.Idea, director.ByDirector, provider, model
		faults = checkTreatment(t)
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
	t := FallbackTreatment(in)
	t.Note = "no model wrote this treatment (" + why + "): it is made from the story; edit it before approving"
	return t
}

func storyBlock(in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Language of the dialogue: %s\n", in.Language)
	if in.Mode == ModeTimed {
		fmt.Fprintf(&b, "The film lasts about %.0f seconds.\n", in.Seconds)
	}
	if in.Idea != "" {
		fmt.Fprintf(&b, "The person's own idea for the look (follow it): %s\n", in.Idea)
	}
	fmt.Fprintf(&b, "Story:\n%s\n", strings.TrimSpace(in.Text))
	return b.String()
}

func who(c director.Chatter) (provider, model string) {
	if n, ok := c.(director.Named); ok {
		return n.Who()
	}
	return "", ""
}

// object is the first JSON object in a model's reply (a model may wrap it in a code fence or a sentence).
func object(reply string) (string, error) {
	i, j := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if i < 0 || j <= i {
		return "", fmt.Errorf("it is not a JSON object")
	}
	return reply[i : j+1], nil
}

// castJSON is a member as the model writes it: the gender is what the story says of the character (it picks the voice), "female", "male" or empty.
type castJSON struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Gender      string `json:"gender"`
}

type treatmentJSON struct {
	Logline  string        `json:"logline"`
	Look     director.Look `json:"look"`
	Arc      string        `json:"arc"`
	Cast     []castJSON    `json:"cast"`
	Places   []string      `json:"places"`
	Costumes []Costume     `json:"costumes"`
}

func parseTreatment(reply string) (Treatment, error) {
	raw, err := object(reply)
	if err != nil {
		return Treatment{}, err
	}
	var j treatmentJSON
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return Treatment{}, fmt.Errorf("the JSON cannot be read: %v", err)
	}
	var t Treatment
	t.Logline, t.Arc = strings.TrimSpace(j.Logline), strings.TrimSpace(j.Arc)
	t.Look = director.Look{Palette: strings.TrimSpace(j.Look.Palette), Lens: strings.TrimSpace(j.Look.Lens), Era: strings.TrimSpace(j.Look.Era), Grain: strings.TrimSpace(j.Look.Grain)}
	t.Sets = cleanList(j.Places)
	for _, c := range j.Cast {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			continue
		}
		t.Cast = append(t.Cast, director.CastMember{Name: name, Description: strings.TrimSpace(c.Description)})
		if g := strings.ToLower(strings.TrimSpace(c.Gender)); g == GenderFemale || g == GenderMale {
			if t.Genders == nil {
				t.Genders = map[string]string{}
			}
			t.Genders[name] = g
		}
	}
	for _, c := range j.Costumes {
		c.Member, c.Place, c.Look = strings.TrimSpace(c.Member), strings.TrimSpace(c.Place), strings.TrimSpace(c.Look)
		if c.Member != "" && c.Look != "" && (c.Place != "" || c.FromBeat > 0) {
			t.Costumes = append(t.Costumes, c)
		}
	}
	t.FoldGenders()
	if err := t.Valid(); err != nil {
		return Treatment{}, err
	}
	return t, nil
}

// Valid says what is wrong with a treatment a person is about to approve.
func (t Treatment) Valid() error {
	if strings.TrimSpace(t.Logline) == "" || strings.TrimSpace(t.Arc) == "" || strings.TrimSpace(t.Look.Palette) == "" {
		return fmt.Errorf("a treatment needs a logline, a palette and an arc")
	}
	if len(t.Cast) == 0 {
		return fmt.Errorf("a story treatment needs at least one character in its cast")
	}
	for i, m := range t.Cast {
		if strings.TrimSpace(m.Name) == "" {
			return fmt.Errorf("the character %d of the cast has no name", i+1)
		}
	}
	if len(t.Sets) == 0 {
		return fmt.Errorf("a story treatment needs at least one place")
	}
	return nil
}

// checkTreatment lists what is wrong with a treatment the model wrote (what the person should fix before approving it).
func checkTreatment(t Treatment) []string {
	var faults []string
	if len(t.Cast) > 6 {
		faults = append(faults, fmt.Sprintf("the cast has %d characters: at most 6", len(t.Cast)))
	}
	seen := map[string]bool{}
	for _, c := range t.Cast {
		k := strings.ToLower(c.Name)
		if seen[k] {
			faults = append(faults, fmt.Sprintf("the character %q is listed twice", c.Name))
		}
		seen[k] = true
	}
	for _, c := range t.Costumes {
		if _, _, ok := t.Member(c.Member); !ok {
			faults = append(faults, fmt.Sprintf("a costume is for %q, who is not in the cast", c.Member))
		}
		if c.Place != "" && placeIndex(t, c.Place) < 0 {
			faults = append(faults, fmt.Sprintf("a costume is for the place %q, which is not one of the places", c.Place))
		}
	}
	return faults
}

// placeIndex is the index of a place by its name (case apart), or -1.
func placeIndex(t Treatment, name string) int {
	for i, p := range t.Sets {
		if strings.EqualFold(strings.TrimSpace(p), strings.TrimSpace(name)) {
			return i
		}
	}
	return -1
}

// FallbackTreatment is the treatment when no model wrote one: the story as the logline and a generic look, to be edited before it is approved.
func FallbackTreatment(in Input) Treatment {
	line := strings.Join(strings.Fields(in.Text), " ")
	if len(line) > 200 {
		line = line[:200]
		if i := strings.LastIndex(line, " "); i > 0 {
			line = line[:i]
		}
		line += "…"
	}
	var t Treatment
	t.Logline, t.By, t.Idea = line, director.ByFallback, in.Idea
	t.Look = director.Look{Palette: "natural colours that match the mood of the story", Lens: "35 mm cinematic framing", Era: "contemporary", Grain: "light film grain"}
	t.Arc = "The story as it is told, from its beginning to its end."
	return t
}

func cleanList(in []string) []string {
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
