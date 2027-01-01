package looks

// The words of a song are read in the language of their line, like a sentence: "sea" is not the sea in a Spanish one.

import (
	"slices"
	"strings"
	"testing"
)

type sungLine string

func (l sungLine) Text() string { return string(l) }

func TestASongLineIsReadInItsLanguage(t *testing.T) {
	spanish := []sungLine{"que sea para siempre", "en la noche te busco", "sea", "por las calles de mi ciudad"}
	read := lyricOf(spanish)
	for _, line := range spanish {
		if words := read.words(line.Text()); slices.Contains(words, "sea") {
			t.Errorf("%q: the words %v still have the sea", line, words)
		}
	}
	english := []sungLine{"we walk by the sea", "the arena of your eyes", "sea"}
	read = lyricOf(english)
	if words := read.words("sea"); !slices.Contains(words, "sea") {
		t.Errorf("in an English song a lone %q is the sea: %v", "sea", words)
	}
	if words := read.words("the arena of your eyes"); slices.Contains(words, "arena") {
		t.Errorf("arena is no beach in English: %v", words)
	}
	// each line by itself in a song of two languages
	mixed := lyricOf([]sungLine{"que sea para ti", "down by the sea", "y que no se acabe nunca"})
	if !slices.Contains(mixed.words("down by the sea"), "sea") || slices.Contains(mixed.words("que sea para ti"), "sea") {
		t.Error("in a song of two languages each line is read in its own")
	}
}

func TestASpanishSeaIsNoBeachAndNoWave(t *testing.T) {
	line := func(text string) PlanScene {
		var words []Word
		for _, w := range strings.Fields(text) {
			words = append(words, Word{Text: w})
		}
		return PlanScene{FilmScene: FilmScene{Repeats: -1, Lines: []Line{{Words: words}}}}
	}
	place := func(words ...string) Plan {
		p := Plan{}
		for _, w := range words {
			p.Scenes = append(p.Scenes, line(w))
		}
		places(&p, nil, func(string, ...any) {})
		return p
	}
	spanish := place("que sea de noche para los dos", "que sea como tú quieras")
	if set := spanish.Scenes[0].Set; set == "beach" || spanish.Scenes[0].Light != "night" {
		t.Errorf("a Spanish night went to %q, %q", set, spanish.Scenes[0].Light)
	}
	if english := place("we sleep beside the sea", "the sea is calling me"); english.Scenes[0].Set != "beach" {
		t.Errorf("an English sea is the beach, not %q", english.Scenes[0].Set)
	}
	if got := drawingOf(Miniature, "sea"); got != "wave" {
		t.Fatalf("the word draws %q by itself", got)
	}
	if words := lyricOf([]PlanScene{line("que sea lo que sea")}).words("que sea lo que sea"); slices.ContainsFunc(words, func(w string) bool { return drawingOf(Miniature, w) == "wave" }) {
		t.Errorf("a Spanish line draws a wave: %v", words)
	}
}

func TestAnEnglishLateDoesNotBeat(t *testing.T) {
	read := lyricOf([]sungLine{"it is late and the heart is cold"})
	line := "it is late and the heart is cold"
	if got := verseActs(Miniature, []string{"heart"}, read.words(line), read.language(line)); got != nil {
		t.Errorf("late is not beating in English: %v", got)
	}
}
