package story

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"veritmo/internal/music/director"
)

// Pause lengths of the dialogue: between two lines of a shot, and after the last one (design D3).
const (
	GapSeconds = 0.4
	EndSeconds = 0.6
)

// wordsPerSecond is how fast a line is spoken when only its text is known (what the plan is checked with before any voice has spoken).
const wordsPerSecond = 2.6

// SpeechSeconds is how long a line takes to say, estimated from its words.
func SpeechSeconds(text string) float64 {
	n := len(strings.Fields(text))
	if n == 0 {
		return 0
	}
	return math.Max(0.8, float64(n)/wordsPerSecond)
}

// BeatSeconds is how long a beat lasts as planned: its lines, spoken, with their pauses; a beat with none lasts its own seconds or SilentSeconds.
func BeatSeconds(b Beat) float64 {
	if len(b.Lines) == 0 {
		if b.Seconds > 0 {
			return b.Seconds
		}
		return SilentSeconds
	}
	t := 0.0
	for _, l := range b.Lines {
		t += SpeechSeconds(l.Text)
	}
	return t + GapSeconds*float64(len(b.Lines)-1) + EndSeconds
}

// Planned is how long the film lasts as planned.
func Planned(beats []Beat) float64 {
	t := 0.0
	for _, b := range beats {
		t += BeatSeconds(b)
	}
	return t
}

const beatsSystem = "You are a film director writing the scenes of a short film from a story. Reply with ONE JSON object and nothing else:\n" +
	`{"beats": [{"place": <index of the place, from 0>, "who": ["<names of the cast members in the scene>"], "action": "<in English, one or two sentences: what is seen and what happens>", ` +
	`"lines": [{"who": "<a name from who>", "text": "<what they say>"}], "seconds": <how long a scene with no lines lasts, 2 to 8>}]}` + "\n" +
	"Rules: the scenes are in the order of the story. Use ONLY the cast and the places given, by their names and their index. A line is spoken by a member who is in that scene; " +
	"write the lines in the language of the dialogue that is given, each at most 220 characters, as people talk: short. A scene holds at most 4 people. A scene with no lines is a silent one " +
	"(give its seconds). Do not put the same people in the same place doing the same thing in two scenes in a row. No preamble, no code fences."

// WriteBeats asks for the beats of the film from the approved treatment. The answer is checked (the speakers, the places, the length of a line, the people in a
// scene and, for a timed story, the length within Tolerance of the target); an answer with faults is asked again once with the faults listed, and the faults that
// stay are kept in the Review of their beats, to be looked at by the person.
func WriteBeats(ctx context.Context, c director.Chatter, t Treatment, in Input) Plan {
	provider, model := who(c)
	block := beatsBlock(t, in)
	var why string
	var kept *Plan
	var faults []fault
	for try := 0; try < 2; try++ {
		prompt := block
		if try > 0 {
			prompt += "\nYour previous answer had faults (" + why + "). Reply with the JSON object only, and put them right."
		}
		reply, err := c.Chat(ctx, beatsSystem, prompt, 4000)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			why = err.Error()
			continue
		}
		beats, err := parseBeats(reply)
		if err != nil {
			why = err.Error()
			continue
		}
		p := Plan{Beats: beats, By: director.ByDirector, Provider: provider, Model: model}
		faults = CheckBeats(t, in, beats)
		kept = &p
		if len(faults) == 0 {
			return p
		}
		why = faultsText(faults)
	}
	if kept != nil {
		for _, f := range faults {
			if f.beat >= 0 && f.beat < len(kept.Beats) {
				kept.Beats[f.beat].Review = append(kept.Beats[f.beat].Review, f.what)
			} else {
				kept.Note += f.what + ". "
			}
		}
		kept.Note = strings.TrimSpace(kept.Note)
		return *kept
	}
	return Plan{By: director.ByFallback, Note: "no model wrote the beats (" + why + "): write them by hand"}
}

func beatsBlock(t Treatment, in Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Language of the dialogue: %s\n", in.Language)
	switch in.Mode {
	case ModeTimed:
		fmt.Fprintf(&b, "The film lasts %.0f seconds (a line takes about 2.6 words per second to say, plus short pauses): plan the scenes to add up to that.\n", in.Seconds)
	default:
		b.WriteString("The film lasts what the story needs: no more scenes than it takes to tell it.\n")
	}
	fmt.Fprintf(&b, "Logline: %s\nArc: %s\n", t.Logline, t.Arc)
	b.WriteString("Cast:\n")
	for _, c := range t.Cast {
		fmt.Fprintf(&b, "- %s: %s\n", c.Name, c.Description)
	}
	b.WriteString("Places:\n")
	for i, p := range t.Sets {
		fmt.Fprintf(&b, "%d. %s\n", i, p)
	}
	fmt.Fprintf(&b, "Story:\n%s\n", strings.TrimSpace(in.Text))
	return b.String()
}

type beatsJSON struct {
	Beats []Beat `json:"beats"`
}

func parseBeats(reply string) ([]Beat, error) {
	raw, err := object(reply)
	if err != nil {
		return nil, err
	}
	var j beatsJSON
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return nil, fmt.Errorf("the JSON cannot be read: %v", err)
	}
	if len(j.Beats) == 0 {
		return nil, fmt.Errorf("it has no beats")
	}
	for i := range j.Beats {
		b := &j.Beats[i]
		b.Action = strings.TrimSpace(b.Action)
		for k := range b.Lines {
			b.Lines[k].Who, b.Lines[k].Text = strings.TrimSpace(b.Lines[k].Who), strings.TrimSpace(b.Lines[k].Text)
		}
		b.Review = nil
	}
	return j.Beats, nil
}

type fault struct {
	// beat is the index of the beat the fault is in, or -1 when it is of the whole plan.
	beat int
	what string
}

func faultsText(fs []fault) string {
	var parts []string
	for _, f := range fs {
		if f.beat >= 0 {
			parts = append(parts, fmt.Sprintf("beat %d: %s", f.beat+1, f.what))
		} else {
			parts = append(parts, f.what)
		}
	}
	return strings.Join(parts, "; ")
}

// FaultsOf lists, as text, what the checks find in a plan.
func FaultsOf(t Treatment, in Input, beats []Beat) []string {
	var out []string
	for _, f := range CheckBeats(t, in, beats) {
		if f.beat >= 0 {
			out = append(out, fmt.Sprintf("beat %d: %s", f.beat+1, f.what))
		} else {
			out = append(out, f.what)
		}
	}
	return out
}

// CheckBeats finds what is wrong with the beats: a place that is not one of the treatment's, a person who is not in the cast, a line with no speaker or by one who
// is not in the scene or that is too long, too many people in a scene and, for a timed story, a length that is not within Tolerance of the target.
func CheckBeats(t Treatment, in Input, beats []Beat) []fault {
	var fs []fault
	add := func(i int, format string, a ...any) { fs = append(fs, fault{i, fmt.Sprintf(format, a...)}) }
	for i, b := range beats {
		if b.Place < 0 || b.Place >= len(t.Sets) {
			add(i, "the place %d is not one of the %d places", b.Place, len(t.Sets))
		}
		if len(b.Who) > MaxPeople {
			add(i, "%d people in one scene: a shot holds at most %d", len(b.Who), MaxPeople)
		}
		present := map[string]bool{}
		for _, w := range b.Who {
			if _, _, ok := t.Member(w); !ok {
				add(i, "%q is not in the cast", w)
			}
			present[strings.ToLower(strings.TrimSpace(w))] = true
		}
		for k, l := range b.Lines {
			switch {
			case strings.TrimSpace(l.Who) == "":
				add(i, "line %d has no speaker", k+1)
			case !present[strings.ToLower(strings.TrimSpace(l.Who))]:
				add(i, "line %d is spoken by %q, who is not in the scene", k+1, l.Who)
			}
			if strings.TrimSpace(l.Text) == "" {
				add(i, "line %d is empty", k+1)
			}
			if n := len([]rune(l.Text)); n > MaxLineChars {
				add(i, "line %d has %d characters: at most %d", k+1, n, MaxLineChars)
			}
		}
		if len(b.Lines) == 0 && strings.TrimSpace(b.Action) == "" {
			add(i, "it has no lines and no action")
		}
	}
	if in.Mode == ModeTimed && len(beats) > 0 {
		got := Planned(beats)
		lo, hi := in.Seconds*(1-Tolerance), in.Seconds*(1+Tolerance)
		if got < lo || got > hi {
			add(-1, "the scenes add up to %.0f s and the film must last %.0f s (between %.0f and %.0f)", got, in.Seconds, lo, hi)
		}
	}
	return fs
}

// Fault is a thing the checks find in the beats: Beat is the index of the beat it is in (-1 for the plan as a whole) and What says it.
type Fault struct {
	Beat int
	What string
}

// CheckBeatsFor is CheckBeats with its faults as values a caller can read.
func CheckBeatsFor(t Treatment, in Input, beats []Beat) []Fault {
	var out []Fault
	for _, f := range CheckBeats(t, in, beats) {
		out = append(out, Fault{f.beat, f.what})
	}
	return out
}
