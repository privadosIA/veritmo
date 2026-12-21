package story

import (
	"context"
	"strings"
	"testing"
)

func TestScorePromptIsWrittenByTheDirectorOrMadeFromTheLook(t *testing.T) {
	tr := Treatment{}
	tr.Arc, tr.Look.Palette = "From doubt to relief.", "warm greys"
	got, fallback := ScorePrompt(context.Background(), &fake{replies: []string{"```json\n{\"prompt\": \"soft piano, slow, instrumental\"}\n```"}}, tr)
	if fallback || got != "soft piano, slow, instrumental" {
		t.Errorf("%q %v", got, fallback)
	}
	f := &fake{replies: []string{"not json", "ERR:down"}}
	got, fallback = ScorePrompt(context.Background(), f, tr)
	if !fallback || !strings.Contains(got, "warm greys") || !strings.Contains(got, "From doubt to relief") || len(f.calls) != 2 {
		t.Errorf("fallback after two tries: %q %v %d", got, fallback, len(f.calls))
	}
}

func TestScoreSecondsIsTheFilmAndALittleMore(t *testing.T) {
	if got := ScoreSeconds([]Shot{{Seconds: 4.2}, {Seconds: 5}}); got != 12 {
		t.Errorf("%v", got)
	}
}
