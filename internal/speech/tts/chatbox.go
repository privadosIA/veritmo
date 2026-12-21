package tts

// chatbox.go: the names of the voices that the Chatbox service speaks (cloned from a reference clip) and what they add to the cache key.
// A voice is `chatbox:<id>` or `chatbox:<id>@<engine>`; the program that speaks it is not here (see internal/speech/chatbox).

import (
	"fmt"
	"regexp"
	"strings"
)

// ChatboxPrefix starts the name of a Chatbox voice.
const ChatboxPrefix = "chatbox:"

// The engines of Chatbox a voice can name.
const (
	EngineChatterbox = "chatterbox"
	EngineQwen3      = "qwen3"
)

var chatboxID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// ChatboxRef is a Chatbox voice: the id of the voice in the library and the engine that speaks it ("" is the engine the voice itself names).
type ChatboxRef struct {
	ID     string
	Engine string
}

// String is the name of the voice as a scene writes it.
func (r ChatboxRef) String() string {
	if r.Engine == "" {
		return ChatboxPrefix + r.ID
	}
	return ChatboxPrefix + r.ID + "@" + r.Engine
}

// IsChatbox says whether a voice is named as a Chatbox one (it may still be badly written: ParseChatbox says).
func IsChatbox(voice string) bool { return strings.HasPrefix(voice, ChatboxPrefix) }

// ValidChatboxID says whether an id can be the id of a voice of the library.
func ValidChatboxID(id string) bool { return chatboxID.MatchString(id) }

// ValidChatboxEngine says whether an engine is one Chatbox has.
func ValidChatboxEngine(engine string) bool {
	return engine == EngineChatterbox || engine == EngineQwen3
}

// ParseChatbox reads the name of a Chatbox voice.
func ParseChatbox(voice string) (ChatboxRef, error) {
	rest, ok := strings.CutPrefix(voice, ChatboxPrefix)
	if !ok {
		return ChatboxRef{}, fmt.Errorf("%q is not a Chatbox voice (chatbox:<id> or chatbox:<id>@%s|%s)", voice, EngineChatterbox, EngineQwen3)
	}
	id, engine, _ := strings.Cut(rest, "@")
	if !ValidChatboxID(id) {
		return ChatboxRef{}, fmt.Errorf("the voice %q has no valid id: lowercase letters, digits and hyphens, up to 64 characters", voice)
	}
	if engine != "" && !ValidChatboxEngine(engine) {
		return ChatboxRef{}, fmt.Errorf("the voice %q names the engine %q: use %s or %s", voice, engine, EngineChatterbox, EngineQwen3)
	}
	return ChatboxRef{ID: id, Engine: engine}, nil
}

// Revision is set by the server: what identifies the clip and the seed a Chatbox voice is spoken with now ("" for a voice it does not know). A voice
// that is replaced by another clip with the same id must not find the audio of the old one in the cache.
var Revision func(voice string) string

// CacheVoice is the voice as the cache key of its audio names it: a Piper voice is itself, a Chatbox voice carries its revision.
func CacheVoice(voice string) string {
	if !IsChatbox(voice) || Revision == nil {
		return voice
	}
	if rev := Revision(voice); rev != "" {
		return voice + "#" + rev
	}
	return voice
}
