package story

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"veritmo/internal/music/director"
)

// BatchSize is how many shots are asked of the model at once.
const BatchSize = 8

const promptsSystem = "You are a film director writing, for each shot of a short film, the prompt of its picture and of its movement. Reply with ONE JSON object and nothing else, in English:\n" +
	`{"shots": [{"id": "<the id given>", "image_prompt": "<one picture, 25 to 60 words: where, who (by what they look like and wear) and what they do, framing and light; no text on screen>", ` +
	`"video_prompt": "<one short sentence: ONE calm action the picture does for the whole shot>", "camera": "<the camera: static, slow push-in, pan...>", ` +
	`"shot_size": "<wide, medium or close>", "cast": ["<names of the cast members the picture shows>"]}]}` + "\n" +
	"Rules: a shot where someone speaks is medium or close (the mouth must be seen), never wide; a shot shows only the people it lists, at most 4; write the place as the treatment gives it; " +
	"describe a person by what they look like and wear, not by a name alone; no text, captions, logos or watermarks in the picture; no real people or brands.\n" +
	"The movement is what a video model animates, and it goes wrong in three ways: the faces drift, an action repeats, and the speakers look the wrong way. So: " +
	"(1) the video_prompt is ONE action, in at most 25 words, done once from the start to the end of the shot (a woman lifts her cup and looks out of the window); never a list of actions, " +
	"never a loop or a repetition (no again, keeps, repeatedly, over and over, continues, back and forth, nods several times); " +
	"(2) faces stay calm: only small expressions (a blink, a breath, a slight smile, eyes that move), no head spinning, no big turns, no laughing or shouting faces, nobody leaves the frame or covers their face; " +
	"(3) when someone speaks, both prompts say where they look: at the person they talk to when that person is in the shot (the two face each other, seen from the side or in three quarters, the speaker in front), " +
	"and when the other is not in the shot, just past the camera to one side, the same side in every shot of the same conversation (the other is on that side); never into the lens and never at nothing. " +
	"No preamble, no code fences."

// repeatedAction finds the words that ask a video model for a movement that loops or repeats, which it does badly (the same gesture over and over).
var repeatedAction = regexp.MustCompile(`(?i)\b(again|repeatedly|over and over|keeps?|keeping|continues?|continuously|constantly|back and forth|several times|multiple times|loop(s|ing)?|nods? repeatedly)\b`)

// maxMovementWords is the longest video prompt that still asks for one action.
const maxMovementWords = 30

var onScreenText = regexp.MustCompile(`(?i)\b(subtitles?|captions?|logo|watermark|text overlay|title card|written on screen)\b`)

// WritePrompts asks the model for the prompts of the shots (only the ones whose ids are in only when it is not nil), BatchSize at a time. A batch with faults (a
// shot with no answer, a speaking shot that is wide, a person who is not in the shot, text on screen) is asked again once with the faults; the faults that stay
// are kept in the Review of the shot's prompts. A batch the model cannot answer is written by the fallback and says so.
func WritePrompts(ctx context.Context, c director.Chatter, t Treatment, in Input, shots []Shot, only map[string]bool) (map[string]director.Prompts, error) {
	provider, model := who(c)
	parts := PartsOf(shots)
	out := map[string]director.Prompts{}
	var todo []Shot
	for _, s := range shots {
		if only == nil || only[s.ID(parts[s.Beat])] {
			todo = append(todo, s)
		}
	}
	for from := 0; from < len(todo); from += BatchSize {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		batch := todo[from:min(from+BatchSize, len(todo))]
		got, why := askBatch(ctx, c, t, in, batch, parts)
		for _, s := range batch {
			id := s.ID(parts[s.Beat])
			p, ok := got[id]
			if !ok {
				p = FallbackPrompts(t, s)
				p.Note = "no model wrote this prompt (" + why + "): it is made from the beat"
			} else {
				p.By, p.Provider, p.Model = director.ByDirector, provider, model
			}
			p.ImagePrompt = director.WithStyle(p.ImagePrompt, t.Treatment)
			out[id] = p
		}
		if pr, ok := c.(director.Progresser); ok {
			pr.Progress(min(from+BatchSize, len(todo)), len(todo))
		}
	}
	return out, nil
}

func askBatch(ctx context.Context, c director.Chatter, t Treatment, in Input, batch []Shot, parts map[int]int) (map[string]director.Prompts, string) {
	user := promptsBlock(t, in, batch, parts)
	var why string
	var kept map[string]director.Prompts
	for try := 0; try < 2; try++ {
		prompt := user
		if try > 0 {
			prompt += "\nYour previous answer had faults (" + why + "). Reply with the JSON object only, and put them right."
		}
		reply, err := c.Chat(ctx, promptsSystem, prompt, 3000)
		if err != nil {
			if ctx.Err() != nil {
				return kept, err.Error()
			}
			why = err.Error()
			continue
		}
		got, err := parsePrompts(reply)
		if err != nil {
			why = err.Error()
			continue
		}
		faults := checkPrompts(t, batch, parts, got)
		for id, fs := range faults {
			p, ok := got[id]
			if !ok || p.ImagePrompt == "" {
				delete(got, id) // nothing to keep: the shot is written by the fallback
				continue
			}
			p.Review = fs
			got[id] = p
		}
		kept = got
		if len(faults) == 0 {
			return got, ""
		}
		var lines []string
		for id, fs := range faults {
			lines = append(lines, id+": "+strings.Join(fs, ", "))
		}
		why = strings.Join(lines, "; ")
	}
	return kept, why
}

func promptsBlock(t Treatment, in Input, batch []Shot, parts map[int]int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Logline: %s\nLook: %s\nCast:\n", t.Logline, director.StyleSuffix(t.Treatment))
	for _, m := range t.Cast {
		fmt.Fprintf(&b, "- %s: %s\n", m.Name, m.Description)
	}
	b.WriteString("Shots:\n")
	for _, s := range batch {
		place := ""
		if s.Place >= 0 && s.Place < len(t.Sets) {
			place = t.Sets[s.Place]
		}
		fmt.Fprintf(&b, "- id %s: place %q; people %s; %s", s.ID(parts[s.Beat]), place, strings.Join(s.Who, ", "), s.Action)
		if len(s.Lines) > 0 {
			speakers := map[string]bool{}
			var names []string
			for _, l := range s.Lines {
				if !speakers[l.Who] {
					speakers[l.Who] = true
					names = append(names, l.Who)
				}
			}
			fmt.Fprintf(&b, " (speaking: %s)", strings.Join(names, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

type promptsJSON struct {
	Shots []struct {
		ID          string   `json:"id"`
		ImagePrompt string   `json:"image_prompt"`
		VideoPrompt string   `json:"video_prompt"`
		Camera      string   `json:"camera"`
		ShotSize    string   `json:"shot_size"`
		Cast        []string `json:"cast"`
	} `json:"shots"`
}

func parsePrompts(reply string) (map[string]director.Prompts, error) {
	raw, err := object(reply)
	if err != nil {
		return nil, err
	}
	var j promptsJSON
	if err := json.Unmarshal([]byte(raw), &j); err != nil {
		return nil, fmt.Errorf("the JSON cannot be read: %v", err)
	}
	if len(j.Shots) == 0 {
		return nil, fmt.Errorf("it has no shots")
	}
	out := map[string]director.Prompts{}
	for _, s := range j.Shots {
		out[strings.TrimSpace(s.ID)] = director.Prompts{ImagePrompt: strings.TrimSpace(s.ImagePrompt), VideoPrompt: strings.TrimSpace(s.VideoPrompt),
			Camera: strings.TrimSpace(s.Camera), ShotSize: strings.ToLower(strings.TrimSpace(s.ShotSize)), Cast: s.Cast}
	}
	return out, nil
}

// checkPrompts lists, by shot id, the faults of the answer: a shot with no answer or no image prompt, a speaking shot that is wide, someone shown who is not in
// the shot, more people than a shot holds, text on the screen and a movement that repeats or asks for more than one action.
func checkPrompts(t Treatment, batch []Shot, parts map[int]int, got map[string]director.Prompts) map[string][]string {
	faults := map[string][]string{}
	for _, s := range batch {
		id := s.ID(parts[s.Beat])
		p, ok := got[id]
		var fs []string
		switch {
		case !ok:
			fs = append(fs, "no answer for this shot")
		case p.ImagePrompt == "":
			fs = append(fs, "no image prompt")
		}
		if ok {
			if len(s.Lines) > 0 && p.ShotSize == "wide" {
				fs = append(fs, "a shot where someone speaks cannot be wide: use medium or close")
			}
			in := map[string]bool{}
			for _, w := range s.Who {
				in[strings.ToLower(strings.TrimSpace(w))] = true
			}
			for _, n := range p.Cast {
				if !in[strings.ToLower(strings.TrimSpace(n))] {
					fs = append(fs, fmt.Sprintf("%s is shown but is not in the shot", n))
				}
			}
			if len(p.Cast) > MaxPeople {
				fs = append(fs, fmt.Sprintf("%d people: at most %d", len(p.Cast), MaxPeople))
			}
			if onScreenText.MatchString(p.ImagePrompt) {
				fs = append(fs, "text on the screen")
			}
			if m := repeatedAction.FindString(p.VideoPrompt); m != "" {
				fs = append(fs, fmt.Sprintf("the movement repeats (%q): one action, done once", m))
			}
			if n := len(strings.Fields(p.VideoPrompt)); n > maxMovementWords {
				fs = append(fs, fmt.Sprintf("the movement has %d words: one action, at most %d", n, maxMovementWords))
			}
		}
		if len(fs) > 0 {
			faults[id] = fs
		}
	}
	return faults
}

// FallbackPrompts are the prompts of a shot when no model wrote them: the place, the people as the cast describes them and what happens.
func FallbackPrompts(t Treatment, s Shot) director.Prompts {
	place := ""
	if s.Place >= 0 && s.Place < len(t.Sets) {
		place = t.Sets[s.Place]
	}
	var who []string
	for _, w := range s.Who {
		if m, _, ok := t.Member(w); ok {
			who = append(who, strings.TrimRight(strings.TrimSpace(m.Name+", "+m.Description), ", "))
		}
	}
	size := "medium"
	if len(s.Lines) == 0 && len(s.Who) == 0 {
		size = "wide"
	}
	img := strings.TrimSpace(fmt.Sprintf("%s shot, %s. %s. %s", size, place, strings.Join(who, "; "), s.Action))
	return director.Prompts{ImagePrompt: img, VideoPrompt: "one slow, calm movement of the people, their faces still", Camera: "static", ShotSize: size, Set: place, Cast: s.Who, By: director.ByFallback}
}

// RewritePrompt writes again the prompts of one shot as the person asks (an instruction such as "closer on her face"), keeping the rest of the shot as it is.
// The faults the checks find are asked once more; the ones that stay are in the Review of the answer.
func RewritePrompt(ctx context.Context, c director.Chatter, t Treatment, in Input, s Shot, parts map[int]int, current director.Prompts, instruction string) (director.Prompts, error) {
	id := s.ID(parts[s.Beat])
	block := promptsBlock(t, in, []Shot{s}, parts) + fmt.Sprintf("\nThe prompts of shot %s now are: image_prompt %q; video_prompt %q; camera %q; shot_size %q.\nChange them as the person asks: %s\nAnswer with the one shot.\n",
		id, director.StripStyle(current.ImagePrompt, t.Treatment), current.VideoPrompt, current.Camera, current.ShotSize, strings.TrimSpace(instruction))
	provider, model := who(c)
	var why string
	var kept director.Prompts
	have := false
	for try := 0; try < 2; try++ {
		prompt := block
		if try > 0 {
			prompt += "\nYour previous answer had faults (" + why + "). Reply with the JSON object only, and put them right."
		}
		reply, err := c.Chat(ctx, promptsSystem, prompt, 1500)
		if err != nil {
			if ctx.Err() != nil {
				return current, ctx.Err()
			}
			why = err.Error()
			continue
		}
		got, err := parsePrompts(reply)
		if err != nil {
			why = err.Error()
			continue
		}
		p, ok := got[id]
		if !ok || p.ImagePrompt == "" {
			why = "no answer for shot " + id
			continue
		}
		faults := checkPrompts(t, []Shot{s}, parts, got)[id]
		p.Review = faults
		p.By, p.Provider, p.Model = director.ByDirector, provider, model
		p.ImagePrompt = director.WithStyle(p.ImagePrompt, t.Treatment)
		kept, have = p, true
		if len(faults) == 0 {
			return p, nil
		}
		why = strings.Join(faults, ", ")
	}
	if have {
		return kept, nil
	}
	return current, fmt.Errorf("the model did not write it (%s)", why)
}
