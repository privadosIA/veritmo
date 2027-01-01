package musicmotion

// filmcopy.go: a film copied to a piece made by parts (add-film-hand-edits D5): the film without its letter is the video behind, and what each scene
// read is a piece of its own over it, with the words, the typeface and the colours it had.

import (
	"strings"

	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
)

// FilmCopyPart is the part of the pieces of a copy: it draws nothing of its own, so the piece is its line over the video.
const FilmCopyPart = "blank"

// The scales of the verse for the sizes of the letter of a film.
var filmCopyScale = map[string]float64{"small": 0.8, "normal": 1, "large": 1.3}

// FilmCopy is what a copy of the film of a song starts from: its map, whose words are those the film reads with their times; its script, a piece for
// each scene with no video track yet; and its design, with the letter of the film. base gives what a film has no say on.
func FilmCopy(plan looks.Plan, m songmap.Map, base Design) (songmap.Map, Script, Design) {
	heard := map[float64]songmap.Word{}
	for _, w := range m.Words {
		heard[w.Start] = w
	}
	// the letter of the film, without what a scene says of its own
	whole := plan
	whole.Scenes = []looks.PlanScene{{}}
	if len(plan.Scenes) > 0 {
		whole.Scenes[0].Light = plan.Scenes[0].Light
	}
	first := whole.LetterIn(0)
	off := false
	design := Design{Dark: first.Ground, Light: first.Ink, Accent: first.Accent, Display: first.Pack, Body: first.Pack, DefaultMode: ModeDark,
		Concept: base.Concept, VerseStyle: VerseStylePlain, VerseLayout: filmCopyLayout(first), VerseGroups: &off}

	s := Script{Version: ScriptVersion}
	var words []songmap.Word
	line := 0
	for i, sc := range plan.Scenes {
		p := Piece{ID: FilmPieceID(i), Start: sc.Start, End: sc.End, Section: sc.Section, Part: FilmCopyPart}
		if plan.Lettered() {
			for _, l := range sc.Read() {
				if len(l.Words) == 0 {
					continue
				}
				n := line
				line++
				texts := make([]string, len(l.Words))
				for k, w := range l.Words {
					texts[k] = w.Text
					was := heard[w.Start]
					words = append(words, songmap.Word{Text: w.Text, Start: w.Start, End: w.End, Line: n, Heard: was.Heard, Confidence: was.Confidence, Snapped: was.Snapped})
				}
				sl := ScriptLine{Line: &n}
				if sc.Word != "" && hasWord(strings.Join(texts, " "), sc.Word) {
					sl.Keyword = sc.Word
				}
				p.Lines = append(p.Lines, sl)
			}
		}
		if len(p.Lines) > 0 {
			p.Design = filmCopyOverride(first, plan.LetterIn(i))
		}
		s.Pieces = append(s.Pieces, p)
	}
	if n := len(s.Pieces); n > 0 {
		s.Pieces[n-1].End = m.Duration
	}
	m.Words = words
	return m, s, design
}

func filmCopyLayout(s looks.SeenLetter) *VerseLayout {
	position := VersePositionBottom
	if s.Place == looks.PlaceAbove {
		position = VersePositionTop
	}
	return &VerseLayout{Position: position, Scale: filmCopyScale[s.Size], Align: VerseAlignCenter}
}

// filmCopyOverride is what a scene's letter has that the film's has not; nil when they are the same.
func filmCopyOverride(film, own looks.SeenLetter) *DesignOverride {
	var o DesignOverride
	differs := func(to *string, was, is string) {
		if was != is {
			*to = is
		}
	}
	differs(&o.Dark, film.Ground, own.Ground)
	differs(&o.Light, film.Ink, own.Ink)
	differs(&o.Accent, film.Accent, own.Accent)
	differs(&o.Display, film.Pack, own.Pack)
	differs(&o.Body, film.Pack, own.Pack)
	if film.Place != own.Place || film.Size != own.Size {
		o.VerseLayout = filmCopyLayout(own)
	}
	if o == (DesignOverride{}) {
		return nil
	}
	return &o
}
