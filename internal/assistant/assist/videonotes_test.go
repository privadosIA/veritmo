package assist

import (
	"strings"
	"testing"
)

func words(spec ...any) []HeardWord {
	var out []HeardWord
	for i := 0; i+2 < len(spec); i += 3 {
		out = append(out, HeardWord{Text: spec[i].(string), Start: spec[i+1].(float64), End: spec[i+2].(float64)})
	}
	return out
}

func TestLinesFromWordsSplitAtPausesAndSentences(t *testing.T) {
	ws := words(
		"Culpa.", 1.0, 1.4, // a sentence end then a short gap: its own line
		"It", 1.8, 1.95, "was", 1.95, 2.1, "you.", 2.1, 2.5,
		"Alivio", 5.0, 5.5, // a long silence before it
	)
	got := LinesFromWords(ws, 0)
	want := []string{"Culpa.", "It was you.", "Alivio"}
	if len(got) != len(want) {
		t.Fatalf("lines = %+v, want %v", got, want)
	}
	for i, l := range got {
		if l.Text != want[i] {
			t.Errorf("line %d = %q, want %q", i, l.Text, want[i])
		}
	}
	if got[1].Start != 1.8 || got[1].End != 2.5 {
		t.Errorf("times of the second line = %v–%v, want 1.8–2.5", got[1].Start, got[1].End)
	}
}

func TestLinesFromWordsSplitsAtASentenceEndWithNoPause(t *testing.T) {
	// A person who speaks without a pause: the sentences are lines of their own (measured on a talking head of 33 s).
	ws := words("Welcome", 0.0, 0.4, "to", 0.4, 0.5, "it.", 0.5, 0.9, "My", 0.9, 1.0, "name", 1.0, 1.3, "is", 1.3, 1.4, "Eric.", 1.4, 1.9)
	got := LinesFromWords(ws, 0)
	if len(got) != 2 || got[0].Text != "Welcome to it." || got[1].Start != 0.9 || got[1].Text != "My name is Eric." {
		t.Fatalf("lines = %+v", got)
	}
}

func TestLinesFromWordsKeepsAWholeSentenceTogetherAndSkipsEmptyWords(t *testing.T) {
	ws := words("Hello", 0.0, 0.3, " ", 0.3, 0.3, "there,", 0.35, 0.7, "friend", 0.75, 1.2)
	got := LinesFromWords(ws, 0)
	if len(got) != 1 || got[0].Text != "Hello there, friend" {
		t.Fatalf("lines = %+v", got)
	}
	if len(LinesFromWords(nil, 0)) != 0 {
		t.Error("no words, no lines")
	}
}

func notes() ShotNotes {
	return ShotNotes{
		Duration: 31, Language: "es",
		Blocks: []VideoBlock{
			{Start: 0, End: 6, Action: "A woman looks at the camera.", Face: true},
			{Start: 6, End: 31, Action: "A hand moves a card across a table.", Face: false},
		},
		Look:  VideoLook{Subject: "A woman of thirty", Framing: "Medium close-up, fixed camera", Lighting: "Warm window light"},
		Lines: []HeardLine{{Text: "Es tu culpa.", Start: 2, End: 3}, {Text: "Otra vez.", Start: 10, End: 11}, {Text: "Tarde.", Start: 40, End: 41}},
	}
}

func TestPlaceGivesTheLineToTheBlockAndGuessesTheSpeaker(t *testing.T) {
	p := notes().Place()
	if len(p) != 3 {
		t.Fatalf("placed = %+v", p)
	}
	if p[0].Block != 0 || p[0].Speaker != SpeakerSubject {
		t.Errorf("a line with a face on screen is the subject's: %+v", p[0])
	}
	if p[1].Block != 1 || p[1].Speaker != SpeakerOffscreen {
		t.Errorf("a line with no face on screen is off screen: %+v", p[1])
	}
	if p[2].Block != 1 {
		t.Errorf("a line past the end goes to the last block: %+v", p[2])
	}
}

func TestPlaceWithoutBlocks(t *testing.T) {
	p := ShotNotes{Lines: []HeardLine{{Text: "x", Start: 1, End: 2}}}.Place()
	if len(p) != 1 || p[0].Block != -1 || p[0].Speaker != SpeakerOffscreen {
		t.Errorf("placed = %+v", p)
	}
}

func TestNotesTextCarriesWhatWasSeenAndHeardOnly(t *testing.T) {
	txt := notes().Text()
	for _, want := range []string{
		"VIDEO: 31 s long, 2 blocks",
		"Subject: A woman of thirty",
		"BLOCK 1 [0 s–6 s] (a face on screen)",
		"BLOCK 2 [6 s–31 s] (no face on screen)",
		`Heard at 00:02 (the person on screen, guessed): "Es tu culpa."`,
		`Heard at 00:10 (voice off screen, guessed): "Otra vez."`,
		"language es",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("the notes lack %q:\n%s", want, txt)
		}
	}
}

func TestNotesTextSaysWhenThereIsNoSpeech(t *testing.T) {
	n := notes()
	n.Lines = nil
	txt := n.Text()
	if !strings.Contains(txt, "none was heard. Write no spoken line.") || strings.Contains(txt, "Heard at") {
		t.Errorf("a video with no speech must say so:\n%s", txt)
	}
}

func TestNotesWarnOfEveryGuessedSpeaker(t *testing.T) {
	w := notes().Warnings()
	if len(w) != 3 || !strings.Contains(w[0], "«Es tu culpa.» at 00:02") || !strings.Contains(w[0], "the person on screen") || !strings.Contains(w[1], "off-screen voice") {
		t.Errorf("warnings = %q", w)
	}
}

func TestNotesTextShowsDecimalsOnlyWhenNeeded(t *testing.T) {
	n := ShotNotes{Duration: 7.5, Blocks: []VideoBlock{{Start: 0, End: 7.5, Action: "x"}}}
	if txt := n.Text(); !strings.Contains(txt, "7.5 s long") || !strings.Contains(txt, "[0 s–7.5 s]") {
		t.Errorf("text = %s", txt)
	}
}

func TestLinesFromWordsDropsWordsWhisperWroteOverMusic(t *testing.T) {
	// Four words at one second that last 0.05 s: no speech. A short word of its own second stays.
	ws := words("por", 29.96, 30.01, "ver", 29.96, 30.01, "el", 29.96, 30.01, "video.", 29.96, 30.01, "Sí,", 44.6, 44.7, "señor.", 44.7, 45.4)
	got := LinesFromWords(ws, 0)
	if len(got) != 1 || got[0].Text != "Sí, señor." {
		t.Fatalf("lines = %+v", got)
	}
}

func TestNotesTextCarriesTheSound(t *testing.T) {
	n := notes()
	n.Sound = "the sound track is silent"
	if txt := n.Text(); !strings.Contains(txt, "Sound: the sound track is silent") {
		t.Errorf("text = %s", txt)
	}
}

func TestAShortWordOfSpeechIsKeptAndAnUnknownSubjectIsSaid(t *testing.T) {
	// «to» and «you.» last under a tenth of a second in real speech: they stay. Words that share their second and last nothing are Whisper's own.
	got := LinesFromWords(words("por", 1.0, 1.01, "ver", 1.0, 1.01, "Welcome", 3.0, 3.4, "to", 3.4, 3.45, "you.", 3.45, 3.5), 0)
	if len(got) != 1 || got[0].Text != "Welcome to you." {
		t.Fatalf("lines = %+v", got)
	}
	n := notes()
	n.SubjectUnknown, n.Look.Subject = true, ""
	if text := n.Text(); !strings.Contains(text, "Leave SUBJECT blank") {
		t.Errorf("notes = %s", text)
	}
}
