package music

// musicmotion_notes.go: the notes of a film, each also as a code and its data, so that a screen can say it in its own language. `film.notes`
// stays as it was: English sentences, one of which may join several things; `film.coded_notes` has one entry for each thing.

import (
	"maps"

	"veritmo/internal/music/transcribe"
)

// FilmNote is one thing a note of a film says.
type FilmNote struct {
	// Code says which thing it is (see the FilmNote constants); Values are its data and Text the English sentence, for a code a client
	// does not know.
	Code   string         `json:"code"`
	Values map[string]any `json:"values,omitempty"`
	Text   string         `json:"text"`
}

// The codes of the notes of a film.
const (
	FilmNoteExcerptEstimated  = "excerpt_words_estimated" // no values
	FilmNoteExcerptMoved      = "excerpt_moved"           // from, to, asked_from, asked_to (seconds)
	FilmNoteWordsNotHeard     = "words_not_heard"         // error
	FilmNoteNoWordsHeard      = "no_words_heard"          // no values
	FilmNoteTimedBySegments   = "words_timed_by_segments" // no values
	FilmNoteLanguageUnsure    = "language_unsure"         // language, confidence, candidates ([{language, share}])
	FilmNoteVoiceNotSeparated = "voice_not_separated"     // detail
	FilmNoteVoiceUnreadable   = "voice_unreadable"        // detail
	FilmNoteVoiceSilent       = "voice_mostly_silent"     // percent
	FilmNoteVoiceLost         = "voice_lost_mix_used"     // voice_words, mix_words, written_words
	FilmNoteCutAgain          = "film_cut_again"          // kept, scenes
	FilmNoteLinesNotHeard     = "lines_not_heard"         // count, lines
	FilmNotePlanByRule        = "plan_by_rule"            // error
)

// filmNotes are the notes of one step.
type filmNotes []FilmNote

// String is the sentence of the notes as it was written before they had codes: joined with "; ".
func (n filmNotes) String() string {
	texts := make([]string, len(n))
	for i, one := range n {
		texts[i] = one.Text
	}
	return joinNotes(texts...)
}

// oneNote is the notes of one thing, none when there is nothing to say.
func oneNote(code, text string, values map[string]any) filmNotes {
	if text == "" {
		return nil
	}
	return filmNotes{{Code: code, Values: maps.Clone(values), Text: text}}
}

// add writes notes in a film: one sentence in Notes, each thing in CodedNotes.
func (s *FilmStatus) add(n filmNotes) {
	if len(n) == 0 {
		return
	}
	s.Notes = append(s.Notes, n.String())
	s.CodedNotes = append(s.CodedNotes, n...)
}

// timingNotes is timingNote with its codes.
func timingNotes(h transcribe.Heard) filmNotes {
	var candidates []map[string]any
	for _, c := range h.LanguageCandidates {
		candidates = append(candidates, map[string]any{"language": c.Language, "share": c.Share})
	}
	values := map[string]any{"language": h.Language, "confidence": h.LanguageConfidence}
	if len(candidates) > 0 {
		values["candidates"] = candidates
	}
	return append(oneNote(FilmNoteTimedBySegments, timingOnlyNote(h), nil), oneNote(FilmNoteLanguageUnsure, languageNote(h), values)...)
}

// unsungNotes is unsungNote with its code: every line, though the sentence names five.
func unsungNotes(lines []string) filmNotes {
	return oneNote(FilmNoteLinesNotHeard, unsungNote(lines), map[string]any{"count": len(lines), "lines": lines})
}
