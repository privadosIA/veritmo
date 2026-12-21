package assist

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestExtractJSONObject(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"plain":           {`{"a":1}`, `{"a":1}`},
		"fenced":          {"Here it is:\n```json\n{\"a\": {\"b\": 2}}\n```\nDone.", `{"a": {"b": 2}}`},
		"thinking":        {"<think>{\"no\":1}</think>{\"yes\":1}", `{"yes":1}`},
		"brace in string": {`{"text": "a } b", "n": 1} trailing {"x":2}`, `{"text": "a } b", "n": 1}`},
		"escaped quote":   {`{"text": "he said \"}\" ok"}`, `{"text": "he said \"}\" ok"}`},
		"none":            {"I cannot do that", ""},
		"never closed":    {`{"a": 1`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ExtractJSONObject(tc.in); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestShotPromptAsksForTheFormAndReturnsTheObject(t *testing.T) {
	f := &fakeOllama{answer: "```json\n{\"duration\": 8, \"blocks\": [{\"start\": 0, \"end\": 8, \"events\": [{\"at\": 1, \"kind\": \"action\", \"text\": \"she smiles\"}]}]}\n```"}
	a := setup(t, f)
	got, err := a.ShotPrompt(context.Background(), "Una mujer sonríe a cámara durante ocho segundos.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, `{"duration": 8`) || !strings.HasSuffix(got, "}") || strings.Contains(got, "```") {
		t.Errorf("the object was not extracted: %q", got)
	}
	msgs := f.chats[0]["messages"].([]any)
	sys := msgs[0].(map[string]any)["content"].(string)
	user := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	for _, want := range []string{"offscreen", "subject", "restrictions", "never translated"} {
		if !strings.Contains(sys, want) {
			t.Errorf("the system prompt lacks %q", want)
		}
	}
	if !strings.Contains(user, "Una mujer sonríe") {
		t.Errorf("the user message lacks the text: %q", user)
	}
}

func TestShotPromptRefusalEmptyAndInput(t *testing.T) {
	a := setup(t, &fakeOllama{answer: "I'm sorry, but I can't help with that."})
	if _, err := a.ShotPrompt(context.Background(), "x"); !errors.Is(err, ErrRefused) {
		t.Errorf("a refusal: %v", err)
	}
	a = setup(t, &fakeOllama{answer: "Sure, here is a description without any object."})
	if _, err := a.ShotPrompt(context.Background(), "x"); !errors.Is(err, ErrEmpty) {
		t.Errorf("no object: %v", err)
	}
	if _, err := a.ShotPrompt(context.Background(), "  "); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("empty text: %v", err)
	}
	if _, err := a.ShotPrompt(context.Background(), strings.Repeat("a", MaxShotPromptLen+1)); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("too long: %v", err)
	}
}
