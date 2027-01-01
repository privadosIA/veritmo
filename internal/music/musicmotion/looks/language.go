package looks

// The language of a sentence. A word of one language says nothing in a sentence written in the other: "sea" is not the sea in "que sea de noche".
// The sentence is decided first, by its words that are of one language only, and then read with that language's tables.

import (
	"slices"
	"strings"
)

const (
	inES = "es"
	inEN = "en"
	// inEither is a sentence with nothing to tell by: the words of both count
	inEither = ""
)

var (
	// spanishMarks and englishMarks are words, as they are compared without accents, that only one of the two languages writes
	spanishMarks = wordSet("que el la los las un una unos unas de del al y con por para se le lo su sus es esta este esto esa ese hay muy mas pero como cuando " +
		"mientras donde sobre hasta desde quiero quisiera pon ponlo ponle ponme ponga haz hazlo hazla haga este esten estar mi tu menos tambien todo toda " +
		"algo en poco romantico romantica bonito bonita lindo linda tierno tierna dulce suave intenso intensa lento lenta rapido rapida oscuro clara claro")
	englishMarks = wordSet("the and it is are be of to with in on at for from but not make makes let put add more less i we you they them his her she " +
		"their this that these those some an want would should when while where very please")

	// ofBoth are words the tables of one language have that the other writes too, meaning something else: they tell nothing of the sentence
	ofBoth = wordSet("sea he a no me son as ring record disco micro sin late off quite show beat rose sol once")

	// falseFriends are the words of the short lists of the rule (articles, takings away, bringings) that mean something else in a language
	falseFriends = map[string]map[string]bool{
		inES: wordSet("a an some put add show"),
		inEN: wordSet("sin quite"),
	}
)

// languageOf is the language a sentence is written in, from its words in lower case and without their accents: each tells one language or none,
// and the one more words tell wins.
func languageOf(low, plain []string) string {
	es, en := 0, 0
	for i, w := range plain {
		switch {
		case ofBoth[w]:
		case spanishMarks[w] || low[i] != w || strings.Contains(w, "ñ"):
			es++
		case englishMarks[w] || strings.Contains(w, "'"):
			en++
		default:
			_, inSpanish := saidWords[inES][w]
			_, inEnglish := saidWords[inEN][w]
			switch {
			case inSpanish && !inEnglish:
				es++
			case inEnglish && !inSpanish:
				en++
			}
		}
	}
	switch {
	case es > en:
		return inES
	case en > es:
		return inEN
	}
	return inEither
}

// foreignWords marks the words of a sentence that the lists of the rule must not read in its language.
func foreignWords(language string, plain []string) []bool {
	out := make([]bool, len(plain))
	for i, w := range plain {
		out[i] = falseFriends[language][w]
	}
	return out
}

// falseInLyrics are the words of a line of a song that a place or a drawing of the other language would take for its own: "sea" is not the sea
// in a Spanish line, nor "arena" a beach in an English one.
var falseInLyrics = map[string]map[string]bool{
	inES: wordSet("sea dice tea"),
	inEN: wordSet("mar sol mesa arena"),
}

// lyric reads the lines of a song: each in its own language, and in that of the whole song where it tells nothing by itself.
type lyric struct{ song string }

// lyricOf is the reading of the song of these scenes.
func lyricOf[S interface{ Text() string }](scenes []S) lyric {
	var all []string
	for _, s := range scenes {
		all = append(all, s.Text())
	}
	return lyric{readSentence(strings.Join(all, " ")).language}
}

// language is that of a line.
func (l lyric) language(line string) string {
	if own := readSentence(line).language; own != inEither {
		return own
	}
	return l.song
}

// words are those of a line that may name a place or a thing.
func (l lyric) words(line string) []string {
	false_ := falseInLyrics[l.language(line)]
	return slices.DeleteFunc(plainWords(line), func(w string) bool { return false_[w] })
}

// removes says whether the word takes away what follows it.
func (t sentence) removes(i int) bool { return removals[t.plain[i]] && !t.foreign[i] }

// among says whether the word is of a list of the rule, read in the language of the sentence.
func (t sentence) among(list map[string]bool, i int) bool { return list[t.plain[i]] && !t.foreign[i] }
