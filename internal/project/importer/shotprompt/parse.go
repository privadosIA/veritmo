package shotprompt

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// ErrNoSequence is what Parse returns for a text that has no sequence of timed lines: it is not structured the way the reader knows, which is not the same as
// being wrong (ParseFree sends such a text to the assistant).
var ErrNoSequence = errors.New("shot prompt: no sequence")

// Parse reads a timed shot prompt: the JSON form (the text starts with `{`) or the text with headings. It returns an error when the prompt cannot make a
// project (no sequence, a timecode that is not one, a block that ends before it starts); what is only doubtful goes to Prompt.Warnings.
func Parse(text string) (*Prompt, error) {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	if text == "" {
		return nil, errors.New("shot prompt: the text is empty")
	}
	var p *Prompt
	var err error
	if strings.HasPrefix(text, "{") {
		p, err = parseJSON(text)
	} else {
		p, err = parseText(text)
	}
	if err != nil {
		return nil, err
	}
	if err := p.check(); err != nil {
		return nil, err
	}
	p.applyLineRule()
	return p, nil
}

func parseJSON(text string) (*Prompt, error) {
	var p Prompt
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("shot prompt: the JSON form is not valid: %w", err)
	}
	return &p, nil
}

// section is a heading the reader knows.
type section int

const (
	secNone section = iota
	secDuration
	secSubject
	secFraming
	secLighting
	secAudio
	secSequence
	secRules
	secRestrictions
	secUnknown
)

var headings = map[string]section{
	"duracion": secDuration, "duration": secDuration,
	"sujeto": secSubject, "subject": secSubject,
	"encuadre y camara": secFraming, "framing and camera": secFraming,
	"iluminacion y aspecto": secLighting, "lighting and look": secLighting,
	"audio":     secAudio,
	"secuencia": secSequence, "sequence": secSequence,
	"reglas de actuacion": secRules, "acting rules": secRules,
	"restricciones": secRestrictions, "restrictions": secRestrictions,
}

var accents = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "à", "a", "è", "e", "ì", "i", "ò", "o", "ù", "u")

// fold lower-cases, drops the accents and keeps letters, digits and single spaces.
func fold(s string) string {
	var b strings.Builder
	space := false
	for _, r := range accents.Replace(strings.ToLower(s)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			space = false
		default:
			if !space && b.Len() > 0 {
				b.WriteByte(' ')
				space = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// stripMarks removes the markdown around a heading ("## ", "**", "__") and a list bullet.
func stripMarks(line string) string {
	line = strings.TrimSpace(line)
	line = strings.TrimLeft(line, "#> ")
	line = strings.Trim(line, "*_ ")
	return strings.TrimSpace(line)
}

// headingOf says whether a line is a heading and, when it has text after a colon ("DURACIÓN: 30 s"), that text.
func headingOf(line string) (section, string, bool) {
	l := stripMarks(line)
	if l == "" {
		return secNone, "", false
	}
	name, rest := l, ""
	if i := strings.IndexAny(l, ":："); i >= 0 {
		name, rest = l[:i], strings.TrimSpace(strings.Trim(l[i+len(string(l[i])):], "*_ "))
	}
	name = strings.Trim(name, "*_ ")
	if s, ok := headings[fold(name)]; ok {
		return s, rest, true
	}
	// An unknown heading: short, all capitals, with at least three letters, and either ends in a colon or stands alone.
	letters := 0
	for _, r := range name {
		if unicode.IsLetter(r) {
			letters++
			if unicode.IsLower(r) {
				return secNone, "", false
			}
		}
	}
	if letters >= 3 && len([]rune(name)) <= 40 && (rest == "" && !strings.ContainsAny(l, ".,;\"") || strings.Contains(l, ":")) && !timedLine.MatchString(line) && !blockHeader.MatchString(line) {
		return secUnknown, name, true
	}
	return secNone, "", false
}

// A time: `mm:ss`, `mm:ss.f`, `h:mm:ss` or seconds with an optional `s` (`7.5s`, `7,5 s`).
const timeRe = `(?:\d{1,2}:\d{2}(?::\d{2})?(?:[.,]\d+)?|\d+(?:[.,]\d+)?\s*s?)`

var (
	blockHeader = regexp.MustCompile(`^\s*[\[(]?\s*(` + timeRe + `)\s*(?:[–—-]|a|to|->)\s*(` + timeRe + `)\s*[\])]?\s*(?::|—|–)?\s*(.*)$`)
	timedLine   = regexp.MustCompile(`^\s*(?:[-*•]\s*)?\(?\[?(` + timeRe + `)\]?\)?\s*(?:[—–:-]|\.\s)\s*(.+)$`)
	quoted      = regexp.MustCompile(`["“«]([^"“”«»]+)["”»]`)
	offscreenRe = regexp.MustCompile(`(?i)\b(fuera de c[aá]mara|off-?screen|en off|voz en off|voice-?over)\b`)
	subjectRe   = regexp.MustCompile(`(?i)^(?:ella|él|el|ellas|ellos|she|he|they|el sujeto|la sujeto|the subject|[\p{L}]+)\s+(?:dice|susurra|exclama|murmura|says|whispers|exclaims|murmurs|speaks)\b`)
	voiceRe     = regexp.MustCompile(`(?i)^(?:voz|voice)\b`)
)

func parseTime(tok string) (float64, error) {
	tok = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(tok), "s"))
	tok = strings.ReplaceAll(tok, ",", ".")
	if strings.Contains(tok, ":") {
		parts := strings.Split(tok, ":")
		total := 0.0
		for _, p := range parts {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || v < 0 {
				return 0, fmt.Errorf("%q is not a time", tok)
			}
			total = total*60 + v
		}
		return total, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(tok), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%q is not a time", tok)
	}
	return v, nil
}

func parseText(text string) (*Prompt, error) {
	p := &Prompt{}
	var cur section
	var sectionName string
	buf := map[section][]string{}
	var unknown []struct{ name, body string }
	var seq []string
	var unknownLines []string
	closeUnknown := func() {
		if cur == secUnknown {
			unknown = append(unknown, struct{ name, body string }{sectionName, strings.TrimSpace(strings.Join(unknownLines, "\n"))})
			unknownLines = nil
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if s, rest, ok := headingOf(raw); ok && !(cur == secSequence && (timedLine.MatchString(raw) || blockHeader.MatchString(raw))) {
			closeUnknown()
			cur, sectionName = s, rest
			if s == secUnknown {
				sectionName, rest = rest, ""
			}
			if rest != "" {
				if cur == secSequence {
					seq = append(seq, rest)
				} else {
					buf[cur] = append(buf[cur], rest)
				}
			}
			continue
		}
		switch cur {
		case secUnknown:
			unknownLines = append(unknownLines, raw)
		case secSequence:
			seq = append(seq, raw)
		case secNone:
			if strings.TrimSpace(raw) != "" {
				buf[secNone] = append(buf[secNone], raw)
			}
		default:
			buf[cur] = append(buf[cur], raw)
		}
	}
	closeUnknown()

	text1 := func(s section) string { return strings.TrimSpace(strings.Join(buf[s], "\n")) }
	p.Subject, p.Framing, p.Lighting = text1(secSubject), text1(secFraming), text1(secLighting)
	p.Audio, p.ActingRules = text1(secAudio), text1(secRules)
	if isBlankSubject(p.Subject) {
		p.Subject, p.SubjectBlank = "", true
	}
	// Restrictions come one to a line or, as in the owner's prompt, several on one line separated by semicolons.
	for _, l := range buf[secRestrictions] {
		for _, r := range strings.Split(l, ";") {
			r = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(r), "-*•")), "."))
			if r != "" {
				p.Restrictions = append(p.Restrictions, r)
			}
		}
	}
	if p.Subject == "" {
		p.Warnings = append(p.Warnings, "the subject is empty: describe it or give a picture of the person")
	}
	if pre := text1(secNone); pre != "" {
		p.Extra = append(p.Extra, pre)
		p.Warnings = append(p.Warnings, "text before the first heading is kept as extra prompt text")
	}
	for _, u := range unknown {
		p.Warnings = append(p.Warnings, fmt.Sprintf("unknown heading %q: its text is kept as extra prompt text", u.name))
		if u.body != "" {
			p.Extra = append(p.Extra, u.name+": "+u.body)
		}
	}
	if d := text1(secDuration); d != "" {
		v, err := parseTime(firstToken(d))
		if err != nil {
			return nil, fmt.Errorf("shot prompt: the duration %q is not a time", d)
		}
		p.Duration = v
	}
	if len(seq) == 0 || strings.TrimSpace(strings.Join(seq, "")) == "" {
		return nil, fmt.Errorf("%w: a SECUENCIA or SEQUENCE heading with timed lines was not found", ErrNoSequence)
	}
	if err := p.readSequence(seq); err != nil {
		return nil, err
	}
	return p, nil
}

// firstToken is the first word of a value like "30 s" or "00:30" (a lone "s" unit is attached back).
func firstToken(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	if len(f) > 1 && (f[1] == "s" || f[1] == "seg" || f[1] == "segundos" || f[1] == "seconds" || f[1] == "sec") {
		return f[0] + "s"
	}
	return strings.TrimSuffix(strings.TrimSuffix(f[0], "seg"), "sec")
}

// readSequence turns the lines of the sequence into blocks and events.
func (p *Prompt) readSequence(lines []string) error {
	var blocks []Block
	var events []Event
	hasBlocks := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if m := blockHeader.FindStringSubmatch(line); m != nil && isBlockHeader(line) {
			a, errA := parseTime(m[1])
			b, errB := parseTime(m[2])
			if errA != nil || errB != nil {
				return fmt.Errorf("shot prompt: the block header %q has a timecode that is not one", line)
			}
			if b <= a {
				return fmt.Errorf("shot prompt: the block %q ends before it starts", line)
			}
			hasBlocks = true
			blocks = append(blocks, Block{Start: a, End: b})
			if rest := strings.TrimSpace(m[3]); rest != "" {
				if ev, ok := p.readEvent(blocks[len(blocks)-1].Start, rest); ok {
					blocks[len(blocks)-1].Events = append(blocks[len(blocks)-1].Events, ev)
				}
			}
			continue
		}
		m := timedLine.FindStringSubmatch(line)
		if m == nil {
			// A line without a time continues the previous event (the text of a line wrapped).
			if n := len(blocks); n > 0 && len(blocks[n-1].Events) > 0 {
				ev := &blocks[n-1].Events[len(blocks[n-1].Events)-1]
				ev.Text = strings.TrimSpace(ev.Text + " " + line)
			} else if len(events) > 0 {
				events[len(events)-1].Text = strings.TrimSpace(events[len(events)-1].Text + " " + line)
			} else {
				p.Warnings = append(p.Warnings, fmt.Sprintf("sequence line without a time was ignored: %q", line))
			}
			continue
		}
		t, err := parseTime(m[1])
		if err != nil {
			return fmt.Errorf("shot prompt: the timecode in %q is not one", line)
		}
		ev, ok := p.readEvent(t, m[2])
		if !ok {
			continue
		}
		if hasBlocks && len(blocks) > 0 {
			blocks[len(blocks)-1].Events = append(blocks[len(blocks)-1].Events, ev)
		} else {
			events = append(events, ev)
		}
	}
	switch {
	case hasBlocks:
		if len(events) > 0 {
			p.Warnings = append(p.Warnings, "timed lines before the first block header were ignored")
		}
		p.Blocks = blocks
	case len(events) > 0:
		p.Blocks = p.groupAtOffscreen(events)
	default:
		return fmt.Errorf("%w: the sequence has no timed lines", ErrNoSequence)
	}
	return nil
}

// isBlockHeader tells a header (`[0–7.5s]`, `0:00–0:07.5`) from a timed line that happens to hold a dash.
func isBlockHeader(line string) bool {
	m := blockHeader.FindStringSubmatch(line)
	if m == nil {
		return false
	}
	if strings.HasPrefix(line, "[") || strings.HasPrefix(line, "(") {
		return true
	}
	// Without brackets: only the two times and, at most, a short label after them.
	return len([]rune(m[3])) <= 40 && !quoted.MatchString(m[3])
}

// readEvent classifies a timed line.
func (p *Prompt) readEvent(at float64, text string) (Event, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Event{}, false
	}
	ev := Event{At: at, Kind: Action, Text: text}
	q := quoted.FindStringSubmatchIndex(text)
	if q != nil {
		before := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text[:q[0]]), ":：,"))
		line := text[q[2]:q[3]]
		switch {
		case (voiceRe.MatchString(before) || strings.HasPrefix(fold(before), "voz")) && offscreenRe.MatchString(before), offscreenRe.MatchString(before) && !subjectRe.MatchString(before):
			ev.Kind, ev.Text, ev.Description = OffscreenSpeech, strings.TrimSpace(line), before
		case subjectRe.MatchString(before):
			ev.Kind, ev.Text, ev.Description = SubjectSpeech, strings.TrimSpace(line), before
		}
	}
	return ev, true
}

// groupAtOffscreen makes blocks from timed lines that have no block headers: a new block starts at each off-screen line (the first one at the first line).
func (p *Prompt) groupAtOffscreen(events []Event) []Block {
	var blocks []Block
	for i, ev := range events {
		if i == 0 || ev.Kind == OffscreenSpeech {
			blocks = append(blocks, Block{Start: ev.At})
		}
		b := &blocks[len(blocks)-1]
		b.Events = append(b.Events, ev)
	}
	end := p.Duration
	if end <= events[len(events)-1].At {
		end = events[len(events)-1].At
		p.Warnings = append(p.Warnings, "no duration after the last timed line: the take ends at it")
	}
	for i := range blocks {
		if i+1 < len(blocks) {
			blocks[i].End = blocks[i+1].Start
		} else {
			blocks[i].End = end
		}
	}
	p.Warnings = append(p.Warnings, "the sequence has no block headers: the blocks were made at the off-screen lines")
	return blocks
}

// check validates what the reader must not let through: blocks in order, events inside their block, a duration that agrees with the blocks.
func (p *Prompt) check() error {
	if len(p.Blocks) == 0 {
		return errors.New("shot prompt: no blocks")
	}
	for i := range p.Blocks {
		b := &p.Blocks[i]
		if b.End <= b.Start {
			return fmt.Errorf("shot prompt: block %d (%gs–%gs) ends before it starts", i+1, b.Start, b.End)
		}
		if i > 0 {
			prev := p.Blocks[i-1]
			switch {
			case b.Start < prev.End-1e-9:
				return fmt.Errorf("shot prompt: block %d starts at %gs, before the block before it ends (%gs)", i+1, b.Start, prev.End)
			case b.Start > prev.End+1e-9:
				p.Warnings = append(p.Warnings, fmt.Sprintf("a gap of %gs between block %d and block %d: the take is made continuous", round(b.Start-prev.End), i, i+1))
			}
		}
		for _, ev := range b.Events {
			if ev.At < b.Start-1e-9 || ev.At >= b.End-1e-9 {
				p.Warnings = append(p.Warnings, fmt.Sprintf("the timecode %gs does not fit block %d (%gs–%gs): %q", ev.At, i+1, b.Start, b.End, truncate(ev.Text, 40)))
			}
		}
	}
	last := p.Blocks[len(p.Blocks)-1].End
	switch {
	case p.Duration == 0:
		p.Duration = last
	case math.Abs(p.Duration-last) > 1e-6:
		p.Warnings = append(p.Warnings, fmt.Sprintf("the duration says %gs and the last block ends at %gs: the blocks win", p.Duration, last))
		p.Duration = last
	}
	return nil
}

func round(v float64) float64 { return math.Round(v*1000) / 1000 }

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

var ruleWord = regexp.MustCompile(`(?i)\b(siempre|always|exactamente|exactly|solo|only)\b`)

// applyLineRule applies the acting rule that fixes the subject's line ("Her line is always exactly «It was you.»"): when the sequence says another text for
// the subject's speech, the rule wins (it is the text of the acting, and it may be in another language: the sequence said «Fuiste tú», the rule says «It was you.»),
// the original text is kept in Event.Written and the change is reported once.
func (p *Prompt) applyLineRule() {
	var rule string
	for _, m := range quoted.FindAllStringSubmatchIndex(p.ActingRules, -1) {
		from := m[0] - 60
		if from < 0 {
			from = 0
		}
		if ruleWord.MatchString(p.ActingRules[from:m[0]]) {
			rule = strings.TrimSpace(p.ActingRules[m[2]:m[3]])
			break
		}
	}
	if rule == "" {
		return
	}
	var said []string
	count := 0
	for i := range p.Blocks {
		for j := range p.Blocks[i].Events {
			ev := &p.Blocks[i].Events[j]
			if ev.Kind != SubjectSpeech || fold(ev.Text) == fold(rule) {
				continue
			}
			count++
			if !contains(said, ev.Text) {
				said = append(said, ev.Text)
			}
			ev.Written, ev.Text = ev.Text, rule
		}
	}
	if count > 0 {
		quotedSaid := make([]string, len(said))
		for i, t := range said {
			quotedSaid[i] = "«" + t + "»"
		}
		p.Warnings = append(p.Warnings, fmt.Sprintf("the sequence says %s (%d times) and the acting rules say the line is always «%s»: the rules win", strings.Join(quotedSaid, ", "), count, rule))
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
