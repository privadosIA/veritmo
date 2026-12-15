package videoclip

// lyricsass.go: the lyrics drawn over a videoclip, as an ASS file ffmpeg's libass burns into the joined video. Each piece of the video has its own mode:
// none (no text), subtitle (the line sung, while it is sung) or karaoke (the line, each word lit when it is sung). The times are the song's, and the
// pieces are cut exactly at their boundaries, so the time of a word in the song is its time in the video.

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// The lyrics modes of a piece.
const (
	LyricsNone     = "none"
	LyricsSubtitle = "subtitle"
	LyricsKaraoke  = "karaoke"
)

// ValidLyricsMode reports whether m is a lyrics mode ("" is none).
func ValidLyricsMode(m string) bool {
	return m == "" || m == LyricsNone || m == LyricsSubtitle || m == LyricsKaraoke
}

// LyricsStyle is how the lyrics look and where they are.
type LyricsStyle struct {
	// Font is the family (a font the machine has; libass falls back to one it has when it does not) and Size its height in pixels of a frame of Height.
	Font string
	Size int
	// Lit is the colour of a sung word (karaoke) and of a subtitle, Unlit that of a word still to be sung, as #rrggbb.
	Lit, Unlit string
	// Outline is the colour of the outline that keeps the text readable over a picture, as #rrggbb.
	Outline string
	// Position is bottom (the default), center or top.
	Position string
	// Width and Height are the video's, which the ASS file declares so the size and the margins mean the same at any resolution.
	Width, Height int
}

// LyricsPiece is what is sung in a piece.
type LyricsPiece struct {
	Mode  string
	Start float64
	End   float64
	Words []Word
}

// lyricsHold is how long a line stays after its last word, at most, when the next line is not sooner.
const lyricsHold = 0.35

// ASS is the subtitle file of the pieces: nothing for a piece whose mode is none.
func ASS(pieces []LyricsPiece, st LyricsStyle) string {
	st = st.withDefaults()
	var b strings.Builder
	align := map[string]int{"bottom": 2, "center": 5, "top": 8}[st.Position]
	fmt.Fprintf(&b, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nWrapStyle: 0\nScaledBorderAndShadow: yes\n\n", st.Width, st.Height)
	b.WriteString("[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	// in ASS the PrimaryColour is the colour of a word already sung and the SecondaryColour that of one still to be sung
	fmt.Fprintf(&b, "Style: Lyrics,%s,%d,%s,%s,%s,&H80000000,-1,0,0,0,100,100,0,0,1,%.1f,1,%d,%d,%d,%d,1\n\n",
		st.Font, st.Size, assColour(st.Lit), assColour(st.Unlit), assColour(st.Outline), math.Max(2, float64(st.Size)/14), align, st.Width/20, st.Width/20, st.Height/12)
	b.WriteString("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	type dialogue struct {
		start, end float64
		text       string
	}
	var all []dialogue
	for _, p := range pieces {
		if p.Mode == "" || p.Mode == LyricsNone {
			continue
		}
		lines := linesOfWords(p.Words)
		for i, l := range lines {
			start, end := l[0].Start, l[len(l)-1].End
			// a line stays a moment after its last word, never past the next line, the piece or the hold
			stay := math.Min(end+lyricsHold, p.End)
			if i+1 < len(lines) {
				stay = math.Min(stay, lines[i+1][0].Start)
			}
			if stay > end {
				end = stay
			}
			text := subtitleText(l)
			if p.Mode == LyricsKaraoke {
				text = karaokeText(l, end)
			}
			all = append(all, dialogue{start, end, text})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].start < all[j].start })
	for _, d := range all {
		fmt.Fprintf(&b, "Dialogue: 0,%s,%s,Lyrics,,0,0,0,,%s\n", assTime(d.start), assTime(d.end), d.text)
	}
	return b.String()
}

func (s LyricsStyle) withDefaults() LyricsStyle {
	if s.Font == "" {
		s.Font = "DejaVu Sans"
	}
	if s.Width <= 0 {
		s.Width = 1280
	}
	if s.Height <= 0 {
		s.Height = 720
	}
	if s.Size <= 0 {
		s.Size = s.Height / 14
	}
	if s.Lit == "" {
		s.Lit = "#ffd400"
	}
	if s.Unlit == "" {
		s.Unlit = "#ffffff"
	}
	if s.Outline == "" {
		s.Outline = "#000000"
	}
	if s.Position != "center" && s.Position != "top" {
		s.Position = "bottom"
	}
	return s
}

// linesOfWords groups the words of a piece by the line they belong to, in order.
func linesOfWords(words []Word) [][]Word {
	var out [][]Word
	for i, w := range words {
		if i == 0 || w.Line != words[i-1].Line {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], w)
	}
	return out
}

func subtitleText(line []Word) string {
	parts := make([]string, len(line))
	for i, w := range line {
		parts[i] = assText(w.Text)
	}
	// a subtitle is one colour, the lit one: \\k0 lights it from the start
	return "{\\k0}" + strings.Join(parts, " ")
}

// karaokeText is the line with a \k tag before each word: the word is lit when its time starts and the tag's duration (in hundredths of a second)
// runs to where the next word starts, so a silence between two words is part of the first one's tag and the lighting of each word is on its own time,
// within one hundredth of a second of it.
func karaokeText(line []Word, lineEnd float64) string {
	var b strings.Builder
	at := line[0].Start // the time the text written so far reaches
	cs := func(from, to float64) int { return int(math.Round((to-from)*100 + 1e-9)) }
	// the line is shown from its first word's start; a \k tag runs from where the previous one ended
	for i, w := range line {
		next := lineEnd
		if i+1 < len(line) {
			next = line[i+1].Start
		}
		dur := cs(at, next)
		if dur < 0 {
			dur = 0
		}
		fmt.Fprintf(&b, "{\\k%d}%s", dur, assText(w.Text))
		if i+1 < len(line) {
			b.WriteString(" ")
		}
		at += float64(dur) / 100
	}
	return b.String()
}

// assText takes out what ASS would take for a tag or a line break.
func assText(s string) string {
	s = strings.NewReplacer("{", "(", "}", ")", "\\", "/", "\n", " ", "\r", " ").Replace(s)
	return strings.TrimSpace(s)
}

// assColour is #rrggbb as ASS writes it: &HBBGGRR with no alpha.
func assColour(c string) string {
	c = strings.TrimPrefix(c, "#")
	if len(c) != 6 {
		c = "ffffff"
	}
	return "&H00" + strings.ToUpper(c[4:6]+c[2:4]+c[0:2])
}

// assTime is a time as ASS writes it: H:MM:SS.cc.
func assTime(t float64) string {
	if t < 0 {
		t = 0
	}
	cs := int(math.Round(t * 100))
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}
