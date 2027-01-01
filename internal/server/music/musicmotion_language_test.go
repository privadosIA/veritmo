package music

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// The language said when hearing a piece again is the one Whisper reads in, is kept with the piece and stands over the song's in the next
// hearing; what is not a language is refused with its reason.
func TestPieceLanguage_SaidOnceItIsKept(t *testing.T) {
	s := mmServer(t)
	hr := withWhisper(t, s, allFour)
	v := newPiece(t, s, map[string]any{"look": "diagram"})

	code, got, body := transcribeWith(t, s, v.ID, map[string]any{"language": "fr", "separate": false})
	if code != http.StatusOK || got.Language != "fr" || !slices.Equal(hr.languages, []string{"fr"}) || hr.calls != 1 {
		t.Fatalf("%d language %q, whisper read %v: %s", code, got.Language, hr.languages, body)
	}
	code, got, body = transcribeWith(t, s, v.ID, map[string]any{"separate": false})
	if code != http.StatusOK || got.Language != "fr" || !slices.Equal(hr.languages, []string{"fr", "fr"}) {
		t.Fatalf("heard again with none said: %d language %q, whisper read %v: %s", code, got.Language, hr.languages, body)
	}

	for reason, send := range map[string]map[string]any{ReasonLanguageFormat: {"language": "French"}, ReasonSeparateValue: {"separate": "maybe"}} {
		code, _, body := transcribeWith(t, s, v.ID, send)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, `"reason":"`+reason+`"`) {
			t.Errorf("%v: %d %s", send, code, body)
		}
	}
}
