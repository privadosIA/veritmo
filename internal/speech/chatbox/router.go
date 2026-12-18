package chatbox

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"veritmo/internal/platform/runner"
	"veritmo/internal/speech/tts"
)

// OutputRate is the sample rate of the clips Piper makes; a Chatbox clip is converted to it so that a scene never mixes two rates.
const OutputRate = 22050

// Router is a command runner that speaks a Chatbox voice instead of running Piper: the callers of tts.SynthesizeSpeaker (the pipeline, the story, the
// preview) hand it `piper --model chatbox:<id> ...` and get the WAV on stdout as with Piper. Anything else goes to Inner.
type Router struct {
	Inner runner.CommandRunner
	// Client returns the client of a running service (it may start it); Seed the seed a voice is spoken with.
	Client func(ctx context.Context) (*Client, error)
	Seed   func(id string) uint64
	// Check says whether a voice can be spoken (it is in the library, its engine has its models) before the service is asked for one: nil checks nothing.
	Check func(ref tts.ChatboxRef) error
}

// Run implements runner.CommandRunner.
func (r Router) Run(ctx context.Context, name string, args []string, opts ...runner.Option) ([]byte, error) {
	if name != tts.Binary {
		return r.Inner.Run(ctx, name, args, opts...)
	}
	model := flagValue(args, tts.Flags.Model)
	if !tts.IsChatbox(model) {
		return r.Inner.Run(ctx, name, args, opts...)
	}
	ref, err := tts.ParseChatbox(model)
	if err != nil {
		return nil, err
	}
	if v := flagValue(args, tts.Flags.Speaker); v != "" && v != "0" {
		return nil, fmt.Errorf("the voice %s has one speaker: speaker %s does not exist", model, v)
	}
	speed := 1.0
	if v := flagValue(args, tts.Flags.LengthScale); v != "" {
		ls, err := strconv.ParseFloat(v, 64)
		if err != nil || ls <= 0 {
			return nil, fmt.Errorf("bad length scale %q", v)
		}
		speed = 1 / ls
	}
	text := strings.TrimSpace(string(runner.StdinOf(opts)))
	if text == "" {
		return nil, fmt.Errorf("no text to speak")
	}
	if r.Check != nil {
		if err := r.Check(ref); err != nil {
			return nil, err
		}
	}
	c, err := r.Client(ctx)
	if err != nil {
		return nil, err
	}
	var seed uint64
	if r.Seed != nil {
		seed = r.Seed(ref.ID)
	}
	wav, err := c.Speak(ctx, ref.ID, ref.Engine, text, seed)
	if err != nil {
		return nil, fmt.Errorf("the voice %s could not speak: %w", model, err)
	}
	return r.convert(ctx, wav, speed)
}

// convert gives the WAV the rate and format of a Piper clip and applies the speed (atempo, which keeps the pitch).
func (r Router) convert(ctx context.Context, wav []byte, speed float64) ([]byte, error) {
	dir, err := os.MkdirTemp("", "vt-chatbox-say-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src, dst := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	if err := os.WriteFile(src, wav, 0o600); err != nil {
		return nil, err
	}
	args := []string{"-v", "error", "-y", "-i", src}
	if f := atempo(speed); f != "" {
		args = append(args, "-filter:a", f)
	}
	args = append(args, "-ar", strconv.Itoa(OutputRate), "-ac", "1", "-c:a", "pcm_s16le", dst)
	if _, err := r.Inner.Run(ctx, "ffmpeg", args); err != nil {
		return nil, fmt.Errorf("converting the clip of the voice: %w", err)
	}
	out, err := os.ReadFile(dst)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, fmt.Errorf("the voice made no audio")
	}
	return out, nil
}

// atempo is the ffmpeg filter for a speed (each atempo takes 0.5 to 2, so a larger change is chained); "" for no change.
func atempo(speed float64) string {
	if speed <= 0 || (speed > 0.999 && speed < 1.001) {
		return ""
	}
	var parts []string
	for speed > 2 {
		parts = append(parts, "atempo=2")
		speed /= 2
	}
	for speed < 0.5 {
		parts = append(parts, "atempo=0.5")
		speed /= 0.5
	}
	parts = append(parts, "atempo="+strconv.FormatFloat(speed, 'f', 4, 64))
	return strings.Join(parts, ",")
}

func flagValue(args []string, flag string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	return ""
}
