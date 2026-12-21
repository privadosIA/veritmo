package story

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/config"
)

// MaxSpeechSeconds is the most speech a shot holds: a beat with more is split into shots (design D3).
const MaxSpeechSeconds = 10.0

// Durations are how long each line takes to say, measured from its voice, by the voice, the speaker and the text. A line that is not in it is estimated from
// its words (SpeechSeconds).
type Durations map[string]float64

// DurationKey is the key of a line in Durations.
func DurationKey(v Voice, text string) string {
	return fmt.Sprintf("%s#%d\x00%s", v.Voice, v.Speaker, text)
}

// Shot is a part of a beat: what one scene of the project shows and says.
type Shot struct {
	// Beat is the index of the beat and Part the part of it (0 when it is not split).
	Beat int `json:"beat"`
	Part int `json:"part"`
	// Place is the index of the place, Who the people, Action what happens (the beat's, shared by its parts).
	Place  int      `json:"place"`
	Who    []string `json:"who"`
	Action string   `json:"action"`
	Lines  []Line   `json:"lines,omitempty"`
	// Seconds is how long the shot lasts: its lines with their pauses, or the silent beat's own seconds.
	Seconds float64 `json:"seconds"`
}

// ID is the name of the shot's scene: its beat and, when the beat is split, the part (b03, b03b).
func (s Shot) ID(parts int) string {
	if parts <= 1 {
		return fmt.Sprintf("b%02d", s.Beat+1)
	}
	return fmt.Sprintf("b%02d%c", s.Beat+1, 'a'+rune(s.Part))
}

type timed struct {
	Line
	sec float64
}

// Shots cuts the beats into shots. A beat with at most MaxSpeechSeconds of speech is one shot; a beat with more is split at the boundaries of its lines, and a
// line that is longer than that alone is split inside, at the last pause (a comma, a full stop, a dash) that keeps the first part within the limit, or else at
// a space. The shots of a beat share its place, its people and its action. A beat with no lines is one shot that lasts its own seconds (SilentSeconds when it
// has none). voices gives the voice of each speaker, to look up the measured time of a line; a line with none measured is estimated.
func Shots(beats []Beat, voices map[string]Voice, measured Durations) []Shot {
	var out []Shot
	for bi, b := range beats {
		base := Shot{Beat: bi, Place: b.Place, Who: b.Who, Action: b.Action}
		if len(b.Lines) == 0 {
			base.Seconds = BeatSeconds(b)
			out = append(out, base)
			continue
		}
		var cur []timed
		speech := 0.0
		flush := func() {
			if len(cur) == 0 {
				return
			}
			s := base
			s.Part = partsOf(out, bi)
			sum := 0.0
			for _, t := range cur {
				s.Lines = append(s.Lines, t.Line)
				sum += t.sec
			}
			s.Seconds = sum + config.LineGapSeconds*float64(len(cur)-1) + config.LineEndSeconds
			out = append(out, s)
			cur, speech = nil, 0
		}
		for _, l := range b.Lines {
			parts := splitLine(l, lineSeconds(l, voices, measured), MaxSpeechSeconds)
			for _, p := range parts {
				extra := p.sec
				if len(cur) > 0 {
					extra += config.LineGapSeconds
				}
				if len(cur) > 0 && speech+extra > MaxSpeechSeconds {
					flush()
					extra = p.sec
				}
				cur = append(cur, p)
				speech += extra
			}
		}
		flush()
	}
	return out
}

// partsOf is how many shots of the beat are already made.
func partsOf(shots []Shot, beat int) int {
	n := 0
	for _, s := range shots {
		if s.Beat == beat {
			n++
		}
	}
	return n
}

// PartsOf says how many shots each beat became.
func PartsOf(shots []Shot) map[int]int {
	m := map[int]int{}
	for _, s := range shots {
		m[s.Beat]++
	}
	return m
}

func lineSeconds(l Line, voices map[string]Voice, measured Durations) float64 {
	if d, ok := measured[DurationKey(voices[l.Who], l.Text)]; ok && d > 0 {
		return d
	}
	return SpeechSeconds(l.Text)
}

// splitLine returns the line whole when it takes at most limit seconds, and else its parts, cut at pauses; each part takes its share of the line's time, by
// its characters.
func splitLine(l Line, seconds, limit float64) []timed {
	if seconds <= limit {
		return []timed{{l, seconds}}
	}
	text := strings.TrimSpace(l.Text)
	total := float64(utf8.RuneCountInString(text))
	var out []timed
	for rest := text; rest != ""; {
		if float64(utf8.RuneCountInString(rest))/total*seconds <= limit {
			out = append(out, timed{Line{l.Who, rest}, float64(utf8.RuneCountInString(rest)) / total * seconds})
			break
		}
		cut := cutPoint(rest, int(limit/seconds*total))
		head, tail := strings.TrimSpace(rest[:cut]), strings.TrimSpace(rest[cut:])
		out = append(out, timed{Line{l.Who, head}, float64(utf8.RuneCountInString(head)) / total * seconds})
		rest = tail
	}
	return out
}

// cutPoint is where to cut text so that its first part has at most maxRunes characters: after the last pause (punctuation followed by a space) within that,
// else at the last space, else at the limit.
func cutPoint(text string, maxRunes int) int {
	if maxRunes < 1 {
		maxRunes = 1
	}
	runes := []rune(text)
	if maxRunes >= len(runes) {
		return len(text)
	}
	pause, space := -1, -1
	for i := 0; i < maxRunes && i+1 < len(runes); i++ {
		if runes[i+1] == ' ' && strings.ContainsRune(".,;:!?…—–-", runes[i]) {
			pause = i + 1
		}
		if runes[i] == ' ' {
			space = i
		}
	}
	at := maxRunes
	switch {
	case pause > 0:
		at = pause
	case space > 0:
		at = space
	}
	return len(string(runes[:at]))
}

// Cue is a line of dialogue on the film's timeline.
type Cue struct {
	Who        string
	Text       string
	Start, End float64
}

// Cues lays the shots one after another and says when each line is spoken on the film (the clips are joined with a plain cut, so a shot starts where the one
// before it ends). durations are the measured times of the lines' audio, in the order of the shots' lines; a line with none is estimated.
func Cues(shots []Shot, voices map[string]Voice, measured Durations) []Cue {
	var out []Cue
	at := 0.0
	for _, s := range shots {
		if len(s.Lines) == 0 {
			at += s.Seconds
			continue
		}
		lines := make([]config.SceneLine, len(s.Lines))
		durs := make([]float64, len(s.Lines))
		for i, l := range s.Lines {
			lines[i] = config.SceneLine{Text: l.Text}
			durs[i] = lineSeconds(l, voices, measured)
		}
		starts, total := config.LayoutLines(lines, durs)
		for i, l := range s.Lines {
			out = append(out, Cue{Who: l.Who, Text: l.Text, Start: at + starts[i], End: at + starts[i] + durs[i]})
		}
		at += total
	}
	return out
}

// Subtitles is the ASS file of the dialogue, a line of text shown while it is spoken, with no word lit (the subtitle mode of the videoclip's lyrics writer).
func Subtitles(cues []Cue, width, height int) string {
	var words []videoclip.Word
	for i, c := range cues {
		fields := strings.Fields(c.Text)
		if len(fields) == 0 {
			continue
		}
		step := (c.End - c.Start) / float64(len(fields))
		for k, f := range fields {
			words = append(words, videoclip.Word{Text: f, Start: c.Start + float64(k)*step, End: c.Start + float64(k+1)*step, Line: i})
		}
	}
	end := 0.0
	if len(cues) > 0 {
		end = cues[len(cues)-1].End + 1
	}
	return videoclip.ASS([]videoclip.LyricsPiece{{Mode: videoclip.LyricsSubtitle, Start: 0, End: end, Words: words}}, videoclip.LyricsStyle{Width: width, Height: height})
}

// SceneLines are the lines of a shot as a scene says them, each with its speaker's voice; a speaker with no voice is an error naming them.
func (s Shot) SceneLines(voices map[string]Voice) ([]config.SceneLine, error) {
	out := make([]config.SceneLine, 0, len(s.Lines))
	for _, l := range s.Lines {
		v, ok := voices[l.Who]
		if !ok || v.Voice == "" {
			return nil, fmt.Errorf("%s has no voice: choose one before the film is made", l.Who)
		}
		sl := config.SceneLine{Voice: v.Voice, Text: l.Text, Who: l.Who}
		if v.Speaker > 0 {
			sp := v.Speaker
			sl.Speaker = &sp
		}
		out = append(out, sl)
	}
	return out, nil
}
