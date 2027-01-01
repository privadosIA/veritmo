package looks

// What is read in a scene (add-film-hand-edits D1): what is sung, or what the person wrote in its place at the same times, or nothing. The song
// and the times of its words never change.

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// wordAtLeast is the least a word of a written text is on screen: words never pass faster.
	wordAtLeast = 0.12
	// longestText is what the line of a scene holds in two rows, and longestWord what one row does.
	longestText = 120
	longestWord = 24
)

// Read is what is read in the scene: what is sung, unless the person wrote something else. A text with as many words as what is sung takes the
// time of each; with more or fewer, the words share the time of the line by their length.
func (s PlanScene) Read() []Line {
	if s.Says == nil {
		return s.Lines
	}
	words, sung := strings.Fields(*s.Says), s.sung()
	if len(words) == 0 || len(sung) == 0 {
		return nil
	}
	if len(words) == len(sung) {
		out, k := make([]Line, len(s.Lines)), 0
		for i, l := range s.Lines {
			out[i].Words = slices.Clone(l.Words)
			for j := range out[i].Words {
				out[i].Words[j].Text = words[k]
				k++
			}
		}
		return out
	}
	start, end := sung[0].Start, sung[len(sung)-1].End
	at, out := start, make([]Word, len(words))
	for i, d := range shares(words, end-start) {
		out[i] = Word{Text: words[i], Start: cent(at), End: cent(at + d)}
		at += d
	}
	return []Line{{Words: out}}
}

// ReadText is what Read says, as a text.
func (s PlanScene) ReadText() string {
	return FilmScene{Lines: s.Read()}.Text()
}

func (s FilmScene) sung() []Word {
	var out []Word
	for _, l := range s.Lines {
		out = append(out, l.Words...)
	}
	return out
}

// shares gives each word its part of a time, by its length: one whose part would be shorter than the least gets the least, and the rest share
// what is left. When there is no room for the least of all, each gets an equal part.
func shares(words []string, total float64) []float64 {
	out := make([]float64, len(words))
	if float64(len(words))*wordAtLeast >= total {
		for i := range out {
			out[i] = total / float64(len(words))
		}
		return out
	}
	short := make([]bool, len(words))
	for {
		left, letters := total, 0
		for i, w := range words {
			if short[i] {
				left -= wordAtLeast
			} else {
				letters += utf8.RuneCountInString(w)
			}
		}
		again := false
		for i, w := range words {
			if short[i] {
				out[i] = wordAtLeast
				continue
			}
			out[i] = left * float64(utf8.RuneCountInString(w)) / float64(letters)
			if out[i] < wordAtLeast-1e-9 {
				short[i], again = true, true
			}
		}
		if !again {
			return out
		}
	}
}

// TextProblem says why a text cannot be written in a scene; empty when it can.
func (s PlanScene) TextProblem() string {
	if s.Says == nil {
		return ""
	}
	words := strings.Fields(*s.Says)
	if len(words) == 0 {
		return ""
	}
	sung := s.sung()
	if len(sung) == 0 {
		return "nobody sings in it, so there is no time for a text"
	}
	if utf8.RuneCountInString(*s.Says) > longestText {
		return fmt.Sprintf("the text is longer than %d characters", longestText)
	}
	if slices.ContainsFunc(words, func(w string) bool { return utf8.RuneCountInString(w) > longestWord }) {
		return fmt.Sprintf("a word of the text is longer than %d characters", longestWord)
	}
	if fits := int(math.Floor((sung[len(sung)-1].End-sung[0].Start)/wordAtLeast + 1e-9)); len(words) != len(sung) && len(words) > fits {
		return fmt.Sprintf("%d words do not fit in the time of its line: %d fit", len(words), fits)
	}
	return ""
}

// Lettered says whether the film draws the words.
func (p Plan) Lettered() bool { return p.Letter == nil || *p.Letter }

// Tidy puts right what a scene sent by a screen carries over from before it was changed: the spaces of its text and a large word that is no
// longer read. What was chosen now and is wrong stays, to be refused.
func Tidy(next *PlanScene, old PlanScene) {
	if next.Says != nil {
		text := strings.Join(strings.Fields(*next.Says), " ")
		next.Says = &text
	}
	if next.Word == old.Word && next.Word != "" && !slices.Contains(plainWords(next.ReadText()), next.Word) {
		next.Word = ""
	}
	if next.Lettering != nil && *next.Lettering == (Lettering{}) {
		next.Lettering = nil
	}
}

// KeepLetter keeps in a film cut or planned again what the person chose of its letter: whether it has one and how it looks.
func (p *Plan) KeepLetter(old Plan) { p.Letter, p.Lettering = old.Letter, old.Lettering }
