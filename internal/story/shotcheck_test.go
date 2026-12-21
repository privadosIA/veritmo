package story

import (
	"strings"
	"testing"

	"veritmo/internal/project/config"
)

func TestExpectedLinesAreTheOnesTheModelSays(t *testing.T) {
	sc := config.Scene{MotionPrompt: `Still. An off-screen male voice says: "Culpa". Then The person says clearly, in English: "It was you.". Then she listens.`,
		OffscreenLines: []config.OffscreenLine{{Text: "not the model's", Voice: "chatbox:x"}}}
	got := ExpectedLines(sc)
	if len(got) != 2 || got[0] != "Culpa" || got[1] != "It was you." {
		t.Fatalf("%q", got)
	}
}

func TestCheckSpeech(t *testing.T) {
	long := "Fuiste tú, siempre has sido tú, desde el primer día"
	cases := []struct {
		name, line, heard, want string // want: "" (fine) or a part of the message
	}{
		{"whole", long, "Fuiste tú, siempre has sido tú, desde el primer día.", ""},
		{"spelled differently", "Orgullo", "orgulo", ""},
		{"cut at the end", long, "Fuiste tú, siempre has sido tú, desde el", "cut at its end"},
		{"missing", "Culpa", "", "was not heard"},
		{"other words", "Culpa", "buenos días a todos", "was not heard"},
		{"hole in the middle", long, "Fuiste tú desde el primer día", "partly heard"},
		{"short line cut", "Fuiste tú", "Fuiste", "cut at its end"},
	}
	for _, c := range cases {
		got := CheckSpeech("s03", []string{c.line}, c.heard)
		switch {
		case c.want == "" && len(got) != 0:
			t.Errorf("%s: %v", c.name, got)
		case c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want) || !strings.Contains(got[0], "s03")):
			t.Errorf("%s: %v, want %q", c.name, got, c.want)
		}
	}
	// two lines in a clip: only the one that fails is reported
	got := CheckSpeech("s05", []string{"Alivio", "It was you."}, "Alivio. It was")
	if len(got) != 1 || !strings.Contains(got[0], "It was you.") {
		t.Errorf("%v", got)
	}
}
