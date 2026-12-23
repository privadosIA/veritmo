package assist

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const composedReply = `{"subject":"A woman of thirty","framing":"Medium shot, still","lighting":"Window light","acting_rules":"She stays \"calm\".",` +
	`"actions":["She looks at the camera.<0xC2><0xA0>","She says hello."]}`

func videoNotes() ShotNotes {
	words := []HeardWord{}
	for i, w := range strings.Fields("It tells me that you and I have something in common, and that is that you like to help people.") {
		words = append(words, HeardWord{Text: w, Start: 2 + float64(i)*0.3, End: 2 + float64(i)*0.3 + 0.2})
	}
	return ShotNotes{Duration: 14.2, Language: "en", Cuts: []float64{7.12},
		Blocks: []VideoBlock{{Start: 0, End: 7.12, Action: "A woman looks at the camera.", Face: true}, {Start: 7.12, End: 14.2, Action: "She waves.", Face: false}},
		Lines:  LinesFromWords(words, 0)}
}

func TestTheProgramWritesTheTimesAndTheModelOnlyTheWords(t *testing.T) {
	f := &fakeOllama{answer: composedReply}
	n := videoNotes()
	got, err := setup(t, f).WriteShotPrompt(context.Background(), ShotPromptInput{Video: &n, Language: "en", Seconds: 14, Check: lengthCheck})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"DURATION: 14 s\n", "[0–7 s]\n00:00 — She looks at the camera.\n00:02 — The subject says: \"It tells me that you and I have something in common,\"\n",
		"[7–14 s]\n", "00:07 — The shot changes.\n", "00:07 — Seen on screen: She says hello.", "ACTING RULES: She stays calm."} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, got.Text)
		}
	}
	for _, not := range []string{"NO cuts", "NO music", "0xC2"} {
		if strings.Contains(got.Text, not) {
			t.Errorf("the text has %q:\n%s", not, got.Text)
		}
	}
	// The long line is cut in pieces a clip can say, each at the second of its first word, and no word is lost.
	if !strings.Contains(got.Text, `00:05 — The subject says: "and that is that you like to help people."`) {
		t.Errorf("the second piece:\n%s", got.Text)
	}
}

func TestNoCutsAndNoMusicAreDecidedByTheVideo(t *testing.T) {
	n := videoNotes()
	n.Cuts, n.Lines, n.Silent, n.SubjectUnknown = nil, nil, true, true
	got := composeShotPrompt(n, composed{Subject: "A man"}, "es")
	for _, want := range []string{"SUJETO: [rellénalo tú]", "RESTRICCIONES: NO hacer cortes; NO incluir música", "AUDIO: Sin sonido."} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "A man") {
		t.Errorf("nothing is said of a person whose age is not judged:\n%s", got)
	}
}

func TestAnAnswerThatCannotBeReadKeepsWhatTheVisionModelSawAndARefusalIsOne(t *testing.T) {
	n := videoNotes()
	f := &fakeOllama{answer: "Sure, here is a lovely prompt."}
	got, err := setup(t, f).WriteShotPrompt(context.Background(), ShotPromptInput{Video: &n, Check: lengthCheck})
	if err != nil || !strings.Contains(got.Text, "She waves.") || f.chatCount() != 2 || !strings.Contains(strings.Join(got.Warnings, " "), "could not be read") {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := setup(t, &fakeOllama{answer: "I'm sorry, but I can't help with that."}).WriteShotPrompt(context.Background(), ShotPromptInput{Video: &n, Check: lengthCheck}); !errors.Is(err, ErrRefused) {
		t.Errorf("refusal: %v", err)
	}
}

func TestStripJunk(t *testing.T) {
	for in, want := range map[string]string{"life<0xC2> and": "life and", "a<|eot|>": "a ", "[0–5 s]\n00:00 — x": "[0–5 s]\n00:00 — x", "b\uFFFDc": "b c"} {
		if got := StripJunk(in); strings.TrimSpace(got) != strings.TrimSpace(want) {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
