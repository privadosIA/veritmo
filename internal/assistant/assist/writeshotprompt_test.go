package assist

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const goodShot = "DURATION: 10 s\nSUBJECT: A woman of thirty.\nSEQUENCE:\n[0–5 s]\n00:00 — She looks at the camera.\n00:02 — She says: \"It was you.\"\n[5–10 s]\n00:05 — She looks away.\n"

// lengthCheck is a reader for the tests: a text is wrong when it has no SEQUENCE or SECUENCIA heading.
func lengthCheck(text string) ShotCheck {
	if !strings.Contains(text, "SEQUENCE") && !strings.Contains(text, "SECUENCIA") {
		return ShotCheck{Problems: []string{"a SECUENCIA or SEQUENCE heading with timed lines was not found"}}
	}
	return ShotCheck{Blocks: strings.Count(text, "\n["), Seconds: 10}
}

func TestWriteShotPromptAcceptsAGoodReply(t *testing.T) {
	f := &fakeOllama{answer: "```\n" + goodShot + "```"}
	a := setup(t, f)
	got, err := a.WriteShotPrompt(context.Background(), ShotPromptInput{Idea: "a woman says it was you", Language: "en", Seconds: 10, Check: lengthCheck})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Text, "```") || !strings.HasPrefix(got.Text, "DURATION: 10 s") {
		t.Errorf("the fence was not dropped: %q", got.Text)
	}
	if got.Model != "qwen3:8b" {
		t.Errorf("the answer says the model: %q", got.Model)
	}
	if got.Blocks != 2 || got.Seconds != 10 {
		t.Errorf("blocks %d seconds %v", got.Blocks, got.Seconds)
	}
	if f.chatCount() != 1 {
		t.Errorf("a good reply is one call, got %d", f.chatCount())
	}
	msgs := f.chats[0]["messages"].([]any)
	sys := msgs[0].(map[string]any)["content"].(string)
	user := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	for _, want := range []string{"SECUENCIA / SEQUENCE", "RESTRICCIONES", "2.5 words a second", "never translate", "no more and no fewer", "never repeat a step", "return to a neutral expression", "never contradict the sequence", "<example>", "A fisherman of fifty", "never copy its subject"} {
		if !strings.Contains(sys, want) {
			t.Errorf("the system prompt lacks %q", want)
		}
	}
	for _, want := range []string{"a woman says it was you", "DURATION, SUBJECT, FRAMING AND CAMERA", "exactly 10 seconds"} {
		if !strings.Contains(user, want) {
			t.Errorf("the user message lacks %q: %q", want, user)
		}
	}
}

func TestWriteShotPromptWritesAgainWithTheReadersErrors(t *testing.T) {
	f := &fakeOllama{answers: []string{"<think>hmm</think>She smiles for ten seconds.", goodShot}}
	a := setup(t, f)
	got, err := a.WriteShotPrompt(context.Background(), ShotPromptInput{Idea: "a woman smiles", Check: lengthCheck})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Text, "SEQUENCE") {
		t.Errorf("the second text was not the answer: %q", got.Text)
	}
	if f.chatCount() != 2 {
		t.Fatalf("calls: %d", f.chatCount())
	}
	msgs := f.chats[1]["messages"].([]any)
	user := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	for _, want := range []string{"She smiles for ten seconds.", "a SECUENCIA or SEQUENCE heading with timed lines was not found", "again", "every timed line starts before its block ends", "a line at 00:05 does not belong to a block [0–5 s]"} {
		if !strings.Contains(user, want) {
			t.Errorf("the retry lacks %q: %q", want, user)
		}
	}
	if strings.Contains(user, "hmm") {
		t.Errorf("the reasoning went back to the model: %q", user)
	}
}

func TestWriteShotPromptTwoBadRepliesIsTheReadersError(t *testing.T) {
	f := &fakeOllama{answer: "She smiles."}
	a := setup(t, f)
	_, err := a.WriteShotPrompt(context.Background(), ShotPromptInput{Idea: "a woman smiles", Check: lengthCheck})
	if !errors.Is(err, ErrShotPromptInvalid) || !strings.Contains(err.Error(), "SECUENCIA or SEQUENCE") {
		t.Fatalf("got %v", err)
	}
	if f.chatCount() != 2 {
		t.Errorf("one retry, no more: %d calls", f.chatCount())
	}
}

func TestWriteShotPromptRefusalAndEmpty(t *testing.T) {
	a := setup(t, &fakeOllama{answer: "I'm sorry, I can't write that."})
	if _, err := a.WriteShotPrompt(context.Background(), ShotPromptInput{Idea: "x", Check: lengthCheck}); !errors.Is(err, ErrRefused) {
		t.Errorf("refusal: %v", err)
	}
	a = setup(t, &fakeOllama{answer: "<think>nothing</think>"})
	if _, err := a.WriteShotPrompt(context.Background(), ShotPromptInput{Idea: "x", Check: lengthCheck}); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty: %v", err)
	}
}

func TestWriteShotPromptValidatesTheInput(t *testing.T) {
	a := setup(t, &fakeOllama{answer: goodShot})
	for name, in := range map[string]ShotPromptInput{
		"no idea":      {Check: lengthCheck},
		"long idea":    {Idea: strings.Repeat("a", MaxShotIdeaLen+1), Check: lengthCheck},
		"language":     {Idea: "x", Language: "fr", Check: lengthCheck},
		"too short":    {Idea: "x", Seconds: 2, Check: lengthCheck},
		"too long":     {Idea: "x", Seconds: 300, Check: lengthCheck},
		"without read": {Idea: "x"},
	} {
		if _, err := a.WriteShotPrompt(context.Background(), in); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWriteShotPromptCarriesTheExamples(t *testing.T) {
	f := &fakeOllama{answer: goodShot}
	a := setup(t, f)
	ctx := WithExamples(context.Background(), []Example{{Prompt: strings.Repeat("EJEMPLO DE LA CASA ", 100)}})
	if _, err := a.WriteShotPrompt(ctx, ShotPromptInput{Idea: "x", Check: lengthCheck}); err != nil {
		t.Fatal(err)
	}
	msgs := f.chats[0]["messages"].([]any)
	user := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	if !strings.Contains(user, "Example 1: EJEMPLO DE LA CASA") || !strings.Contains(user, "never copy") {
		t.Errorf("the example is not in the context: %.200q", user)
	}
}

func TestValidateShotExamples(t *testing.T) {
	long := Example{Prompt: strings.Repeat("a", MaxShotExampleLen)}
	if err := ValidateShotExamples([]Example{long, long, long}); err != nil {
		t.Errorf("three of 6000 are fine: %v", err)
	}
	for name, ex := range map[string][]Example{
		"four":      {long, long, long, long},
		"too long":  {{Prompt: strings.Repeat("a", MaxShotExampleLen+1)}},
		"no prompt": {{Prompt: "  "}},
	} {
		if err := ValidateShotExamples(ex); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWriteShotPromptTheExampleIsInTheLanguageAsked(t *testing.T) {
	f := &fakeOllama{answer: goodShot}
	a := setup(t, f)
	if _, err := a.WriteShotPrompt(context.Background(), ShotPromptInput{Idea: "una mujer", Language: "es", Check: lengthCheck}); err != nil {
		t.Fatal(err)
	}
	msgs := f.chats[0]["messages"].([]any)
	sys := msgs[0].(map[string]any)["content"].(string)
	user := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	if !strings.Contains(sys, "SECUENCIA\n[0–5 s]") || strings.Contains(sys, "A fisherman of fifty") {
		t.Errorf("a Spanish take gets the Spanish example only: %q", sys[len(sys)-700:])
	}
	for _, want := range []string{"DURACIÓN, SUJETO, ENCUADRE Y CÁMARA", "Do not mix them with the English ones"} {
		if !strings.Contains(user, want) {
			t.Errorf("the user message lacks %q: %q", want, user)
		}
	}
}
