package gestures

import (
	"context"
	"strings"
	"testing"
)

type replies []string

func (r *replies) Ask(context.Context, string, string, int) (string, error) {
	out := (*r)[0]
	if len(*r) > 1 {
		*r = (*r)[1:]
	}
	return out, nil
}

func TestUnderstand(t *testing.T) {
	got, err := Understand(t.Context(), &replies{"thinking...", `{"en":"a person\nclaps","you":"una persona aplaude","things":[]}`}, "aplaude")
	if err != nil || got.EN != "a person claps" || got.You != "una persona aplaude" {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := Understand(t.Context(), &replies{`{"en":""}`}, "aplaude"); err == nil {
		t.Error("an empty sentence was taken")
	}
	got, err = Understand(t.Context(), &replies{`{"en":"a person ` + strings.Repeat("waves ", 200) + `"}`}, "saluda")
	if err != nil || len([]rune(got.EN)) != longestSentence {
		t.Errorf("a long one: %d letters, %v", len([]rune(got.EN)), err)
	}
}

func TestUnderstandTranslatesACopy(t *testing.T) {
	got, err := Understand(t.Context(), &replies{`{"en":"a person claps","you":"Aplaude."}`, `"Una persona aplaude."`}, "aplaude")
	if err != nil || got.You != "Una persona aplaude." {
		t.Errorf("%+v %v", got, err)
	}
	got, err = Understand(t.Context(), &replies{`{"en":"a person claps","you":""}`, `{"en":"no"}`}, "aplaude")
	if err != nil || got.You != "a person claps" {
		t.Errorf("with no translation: %+v %v", got, err)
	}
}
