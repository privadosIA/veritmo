package tts

import "testing"

func TestParseChatbox(t *testing.T) {
	cases := []struct {
		in      string
		want    ChatboxRef
		wantErr bool
	}{
		{"chatbox:marta", ChatboxRef{ID: "marta"}, false},
		{"chatbox:marta@qwen3", ChatboxRef{ID: "marta", Engine: "qwen3"}, false},
		{"chatbox:voz-1@chatterbox", ChatboxRef{ID: "voz-1", Engine: "chatterbox"}, false},
		{"chatbox:", ChatboxRef{}, true},
		{"chatbox:Marta", ChatboxRef{}, true},
		{"chatbox:marta_2", ChatboxRef{}, true},
		{"chatbox:marta@piper", ChatboxRef{}, true},
		{"voices/es.onnx", ChatboxRef{}, true},
	}
	for _, c := range cases {
		got, err := ParseChatbox(c.in)
		if (err != nil) != c.wantErr || got != c.want {
			t.Errorf("ParseChatbox(%q) = %+v, %v; want %+v (error %v)", c.in, got, err, c.want, c.wantErr)
		}
	}
	if s := (ChatboxRef{ID: "a", Engine: "qwen3"}).String(); s != "chatbox:a@qwen3" {
		t.Errorf("String = %q", s)
	}
}

func TestCacheVoiceCarriesTheRevisionOfAChatboxVoiceOnly(t *testing.T) {
	old := Revision
	defer func() { Revision = old }()
	Revision = func(v string) string {
		if v == "chatbox:marta" {
			return "abc.7"
		}
		return ""
	}
	if got := CacheVoice("voices/es.onnx"); got != "voices/es.onnx" {
		t.Errorf("a Piper voice is its own key, got %q", got)
	}
	if got := CacheVoice("chatbox:marta"); got != "chatbox:marta#abc.7" {
		t.Errorf("got %q", got)
	}
	if got := CacheVoice("chatbox:other"); got != "chatbox:other" {
		t.Errorf("a voice with no revision is its name, got %q", got)
	}
	Revision = nil
	if got := CacheVoice("chatbox:marta"); got != "chatbox:marta" {
		t.Errorf("without a hook the name is the key, got %q", got)
	}
}
