package songmap

// lyricscheck.go: were the written lines sung as written? The music model may skip a line or squeeze several into a breath; the map
// still places every written word, so its times there are false. Each word of a map says whether it took its time from a word Whisper
// heard (Word.Heard); from that, and from how fast the line would have to be sung, each line gets a verdict. See spec music-videoclip,
// "Lyrics not sung as written".

import (
	"strings"
)

// What a line is, once compared with what was heard (LineCheck.Heard).
const (
	// HeardYes says most of the words of the line were found where the map puts them.
	HeardYes = "yes"
	// HeardDoubtful says only a few were, or that the line is squeezed into less time than it can be sung in.
	HeardDoubtful = "doubtful"
	// HeardMissing says none of its words was heard.
	HeardMissing = "missing"
)

const (
	// minMatchedShare is the share of a line's words that must have been heard for the line to be heard as written. Measured on "El faro"
	// (the model skipped two lines and squeezed a chorus): the lines it sang had every word matched or all but one, the skipped ones none.
	minMatchedShare = 0.6
	// maxWordsPerSecond is the fastest a line may be placed: a rapped line of 6 words in a second is already beyond what the songs of
	// this program sing; a line placed faster was squeezed in by the aligner.
	maxWordsPerSecond = 6.0
	// syllablesPerSecond is how fast a syllable is sung at the quickest, and squeezeShare the share of the time its syllables need under
	// which a line counts as squeezed whatever the transcript says.
	syllablesPerSecond = 5.0
	squeezeShare       = 0.4
	// minWordsToSqueeze is the fewest words a line must have to be judged by its speed: a word or two may be sung quickly.
	minWordsToSqueeze = 3
)

// LineCheck is one written line and what became of it in the hearing.
type LineCheck struct {
	// Line is the number of the line (from 0, over the whole lyrics: the Line of its words).
	Line int    `json:"line"`
	Text string `json:"text"`
	// Start and End are where the map places it.
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Words int     `json:"words"`
	// Matched is how many of its words took their time from a word that was heard.
	Matched int `json:"matched"`
	// Heard is HeardYes, HeardDoubtful or HeardMissing.
	Heard string `json:"heard"`
	// Squeezed says the line is placed in less time than it can be sung in (it can be HeardYes by the transcript and still be squeezed).
	Squeezed bool `json:"squeezed,omitempty"`
}

// CheckLines compares every line of the map with what was heard. A map whose words were not heard (spread over the lyrics) has nothing to
// check, and neither has one the user put right by hand: both give nil.
func (m Map) CheckLines() []LineCheck {
	if !m.Heard() || m.WordsSource == SourceEdited {
		return nil
	}
	return CheckWords(m.Words)
}

// CheckWords is CheckLines of a list of words.
func CheckWords(words []Word) []LineCheck {
	var out []LineCheck
	for i := 0; i < len(words); {
		j := i
		for j < len(words) && words[j].Line == words[i].Line {
			j++
		}
		out = append(out, checkLine(words[i:j]))
		i = j
	}
	return out
}

func checkLine(ws []Word) LineCheck {
	lc := LineCheck{Line: ws[0].Line, Start: ws[0].Start, End: ws[len(ws)-1].End, Words: len(ws)}
	var text []string
	syllables := 0
	for _, w := range ws {
		text = append(text, w.Text)
		if w.Heard {
			lc.Matched++
		}
		syllables += syllablesOf(w.Text)
	}
	lc.Text = strings.Join(text, " ")
	switch {
	case lc.Matched == 0:
		lc.Heard = HeardMissing
	case float64(lc.Matched) < minMatchedShare*float64(lc.Words):
		lc.Heard = HeardDoubtful
	default:
		lc.Heard = HeardYes
	}
	if span := lc.End - lc.Start; lc.Words >= minWordsToSqueeze {
		tooFast := span <= 0 || float64(lc.Words)/span > maxWordsPerSecond
		tooShort := span < squeezeShare*float64(syllables)/syllablesPerSecond
		if tooFast || tooShort {
			lc.Squeezed = true
			if lc.Heard == HeardYes {
				lc.Heard = HeardDoubtful
			}
		}
	}
	return lc
}

// syllablesOf is a count of the syllables of a word: its groups of vowels (a good enough measure of how long a word takes to sing, in
// the languages the songs here are made in).
func syllablesOf(word string) int {
	n, in := 0, false
	for _, r := range strings.ToLower(word) {
		v := strings.ContainsRune("aeiouyáéíóúàèìòùâêîôûäëïöüãõ", r)
		if v && !in {
			n++
		}
		in = v
	}
	if n == 0 {
		return 1
	}
	return n
}
