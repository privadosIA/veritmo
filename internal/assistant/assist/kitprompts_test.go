package assist

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestParseKitPrompts(t *testing.T) {
	reply := "<think>the user wants lo-fi</think>\n```\nKICK: warm round kick with a short thump, dusty tape\n- **SNARE**: \"soft snare with vinyl crackle and a small room\"\nhat: closed hat, quiet, dull\nCLAP:\nTOM: not asked for\n```"
	got := ParseKitPrompts(reply, []string{"kick", "snare", "hat", "clap"})
	want := KitPrompts{"kick": "warm round kick with a short thump, dusty tape", "snare": "soft snare with vinyl crackle and a small room", "hat": "closed hat, quiet, dull"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if _, ok := got["clap"]; ok {
		t.Error("an empty line was kept")
	}
	if len(ParseKitPrompts("I cannot help with that", []string{"kick"})) != 0 {
		t.Error("a refusal gave prompts")
	}
}

func TestWriteKitPromptsAsksOnePerKind(t *testing.T) {
	f := &fakeOllama{answer: "KICK: round kick, dusty\nSNARE: soft snare, vinyl\nHAT: closed hat, dull"}
	a := setup(t, f)
	got, err := a.WriteKitPrompts(context.Background(), "a lo-fi drum kit", []string{"kick", "snare", "hat"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got["hat"] != "closed hat, dull" {
		t.Errorf("%v", got)
	}
	if f.chatCount() != 1 {
		t.Errorf("%d calls", f.chatCount())
	}
	msgs := f.chats[0]["messages"].([]any)
	user := msgs[len(msgs)-1].(map[string]any)["content"].(string)
	for _, want := range []string{"a lo-fi drum kit", "KICK, SNARE, HAT"} {
		if !strings.Contains(user, want) {
			t.Errorf("the message lacks %q: %q", want, user)
		}
	}
	if _, err := a.WriteKitPrompts(context.Background(), "  ", []string{"kick"}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("an empty description: %v", err)
	}
	if _, err := a.WriteKitPrompts(context.Background(), "x", nil); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("no kinds: %v", err)
	}
	if _, err := a.WriteKitPrompts(context.Background(), strings.Repeat("x", MaxKitStyleLen+1), []string{"kick"}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("a long description: %v", err)
	}
}
