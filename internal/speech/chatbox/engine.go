// Package chatbox speaks with voices cloned from a reference clip, through Chatbox (the owner's .NET program on ONNX Runtime: Chatterbox and
// Qwen3-TTS). It runs as a service of this program like the music generators: bin/services/chatbox, started from the Environment screen or by the first
// preview. A voice is named `chatbox:<id>[@engine]` (see tts.ParseChatbox) wherever a scene names a voice, and [Router] makes it speak instead of Piper.
package chatbox

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"strconv"

	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
)

// What the engine is made of.
const (
	// Container is the name the program keeps the service's state under (there is no container: it is a process).
	Container = "vt-chatbox"
	// WeightsDir is where the models live, relative to the project root: chatterbox/<set>/ and qwen3/<build>/ as Chatbox's tools/fetch_*.sh lay them out.
	WeightsDir = "models/chatbox"
	// MinFreeMB is the free memory a card needs for one engine: Qwen3-TTS fp16 is 4.4 GB of files and Chatterbox about 3.3 GB; one engine is in memory at a time.
	MinFreeMB = 6000
	// AdminKeyID is the id of the key store entry that holds the token with which this program writes the voices of the service.
	AdminKeyID = "chatbox-admin"
	// Version is the version of the service this program is made for (the 0.x series of its API).
	Version = "0.1"
)

// ModelsHint says how the models are got: they are big and their licences are the ones of Chatbox's THIRD_PARTY.md, so the person asks for them.
const ModelsHint = "fetch them with Chatbox's tools/fetch_models.sh and tools/fetch_qwen3.sh (about 3.3 GB and 4.4 GB) into " + WeightsDir

// Missing returns what is missing in dir for the service to speak with at least one engine: nothing when Chatterbox or Qwen3-TTS is there.
// Which engine is there is answered by the service itself (GET /engines).
func Missing(dir string) []string {
	if len(Engines(dir)) > 0 {
		return nil
	}
	return []string{"chatterbox/<set>/tokenizer.json", "qwen3/<build>/<fp16|int8|int4>"}
}

// Engines returns the engines whose models are in dir (chatterbox, qwen3).
func Engines(dir string) []string {
	var out []string
	if m, _ := filepath.Glob(filepath.Join(dir, "chatterbox", "*", "tokenizer.json")); len(m) > 0 {
		out = append(out, "chatterbox")
	}
	for _, v := range []string{"fp16", "int8", "int4"} {
		if m, _ := filepath.Glob(filepath.Join(dir, "qwen3", "*", v)); len(m) > 0 {
			out = append(out, "qwen3")
			break
		}
	}
	return out
}

// Spec describes the service for the code that is the same for every service. voices is the folder of the library (the service reads it) and token
// the function that gives the one with which this program writes it (asked when the service starts).
func Spec(voices string, token func() string) musicsvc.Spec {
	return musicsvc.Spec{
		Name: "Chatbox voices (Chatterbox, Qwen3-TTS)", Version: Version, Container: Container, WeightsDir: WeightsDir,
		MinFreeMB: MinFreeMB, Sends: "text to speak",
		Missing: Missing, WeightsHint: ModelsHint,
		BuildHint:     "scripts/get-services.sh --only chatbox (a plain get-services.sh skips it; the Chatbox repository must be next to this one, or in VERITMO_CHATBOX_SRC)",
		ReadyOnAnswer: true, CPUOK: true, // its /health has no "ready"; on a machine with no card with room it speaks on the processor, slowly
		Service: musicsvc.ServiceSpec{
			Dir: "chatbox", DLL: "chatbox-service.dll", Prefix: "CHATBOX",
			EnvFor: func(port, gpu int) []string {
				env := []string{
					"CHATBOX_VOICES=" + voices,
					"CHATBOX_ADMIN_TOKEN=" + token(),
					"CHATBOX_LISTEN=http://127.0.0.1:" + strconv.Itoa(port),
					"CHATBOX_DEVICE=cuda",
				}
				if gpu < 0 {
					env[3] = "CHATBOX_DEVICE=cpu"
				}
				return env
			},
		},
	}
}

// Engine is the service on this machine; it never uses another machine's.
type Engine struct {
	Runner runner.CommandRunner
	// Models is the absolute path of the model folder (models/chatbox); Voices that of the library.
	Models, Voices string
	// Token gives the admin token of the service (made the first time it is asked).
	Token func() string
	// Services runs the .NET service (bin/services/chatbox).
	Services *musicsvc.ServiceHost
}

// Core is the shared engine, for the server to start and stop the service.
func (e Engine) Core() *musicsvc.Engine {
	spec := Spec(e.Voices, e.Token)
	return &musicsvc.Engine{
		Spec:    spec,
		Local:   musicsvc.Local{Spec: spec, Runner: e.Runner, Models: e.Models, Services: e.Services},
		NoStart: true,
	}
}

// Token returns the admin token of the service, made the first time and kept with get/set (the key store).
func Token(get func(id string) string, set func(id, key string) error) (string, error) {
	if t := get(AdminKeyID); t != "" {
		return t, nil
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("making the token of the Chatbox service: %w", err)
	}
	t := fmt.Sprintf("%x", b)
	return t, set(AdminKeyID, t)
}
