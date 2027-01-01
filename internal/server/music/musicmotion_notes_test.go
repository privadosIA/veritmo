package music

import (
	"slices"
	"strings"
	"testing"

	"veritmo/internal/music/transcribe"
)

// The coded notes say what the sentence says, thing by thing.
func TestTheNotesOfAFilmAreCoded(t *testing.T) {
	heard := transcribe.Heard{Timing: transcribe.TimingSegments, Language: "es", LanguageConfidence: 0.5,
		LanguageCandidates: []transcribe.LanguageShare{{Language: "es", Share: 0.7}, {Language: "en", Share: 0.3}}}
	if got := timingNotes(heard).String(); got != timingNote(heard) {
		t.Errorf("%q, not %q", got, timingNote(heard))
	}
	all := append(timingNotes(heard), unsungNotes([]string{"a", "b", "c", "d", "e", "f"})...)
	var status FilmStatus
	status.add(all)
	status.add(nil)
	status.add(unsungNotes(nil))
	if len(status.Notes) != 1 || status.Notes[0] != all.String() || len(status.CodedNotes) != 3 {
		t.Fatalf("%q %+v", status.Notes, status.CodedNotes)
	}
	var codes []string
	for _, one := range status.CodedNotes {
		codes = append(codes, one.Code)
		if !strings.Contains(status.Notes[0], one.Text) {
			t.Errorf("%q is not in the note", one.Text)
		}
	}
	if !slices.Equal(codes, []string{FilmNoteTimedBySegments, FilmNoteLanguageUnsure, FilmNoteLinesNotHeard}) {
		t.Errorf("%v", codes)
	}
	if v := status.CodedNotes[1].Values; v["language"] != "es" || v["confidence"] != 0.5 || len(v["candidates"].([]map[string]any)) != 2 {
		t.Errorf("%v", v)
	}
	if v := status.CodedNotes[2].Values; v["count"] != 6 || len(v["lines"].([]string)) != 6 {
		t.Errorf("%v", v)
	}
}
