package gestures

// The engine that makes the motion: kimodo.cpp, run for one request. It loads the models once, makes the attempts and ends, so nothing of it stays
// on the card (design D2). Where the text encoder does not fit on the card it runs on the processor, which takes longer.

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"veritmo/internal/platform/reason"
)

// Place is where the engine ran.
type Place string

// The places, from the quickest.
const (
	OnCard             Place = "card"              // both models on the card
	EncoderOnProcessor Place = "encoder-processor" // the text encoder on the processor, the motion on the card
	OnProcessor        Place = "processor"         // both on the processor
)

// Slower says whether the attempts take longer than they would on a card with room for both models.
func (p Place) Slower() bool { return p != OnCard }

// The video memory each way takes, in MB: 4.7 GiB measured with the Q8 encoder a few layers at a time, and the motion model alone.
const (
	fullMB   = 4900
	motionMB = 1300
)

// The settings the motion of the trial was made with.
const (
	steps      = 100
	transition = 5
	layerChunk = 8
)

// Card is the graphics card the engine may use.
type Card struct {
	Use    bool   // false: there is none it can use
	Index  string // as Vulkan counts it; empty for the first
	FreeMB int    // its free video memory; 0 when it is not known
}

// place is where to try on the card: with no figure of its memory both models are tried on it.
func (c Card) place() Place {
	switch {
	case !c.Use:
		return OnProcessor
	case c.FreeMB <= 0 || c.FreeMB >= fullMB:
		return OnCard
	case c.FreeMB >= motionMB:
		return EncoderOnProcessor
	}
	return OnProcessor
}

// Engine is kimodo.cpp as this machine has it.
type Engine struct {
	Generate, Encode, Embedded string // kmd-generate, kmd-encode and kimodo-embedded
	MotionModel, TextModel     string // the GGUF files; the tokenizer is beside the text one
	// Turn takes the turn of the card and lets go of what else holds its memory; the function it gives back ends it. Nil: nothing to take.
	Turn func(context.Context) (func(), error)
	// Card says what card there is, asked once the turn is taken. Nil: none.
	Card func(context.Context) Card
}

// Request is the attempts asked for.
type Request struct {
	Sentence string   // in English, as the model is asked
	Frames   int      // 30 a second
	Seeds    []uint64 // one attempt each
	Dir      string   // a folder for the files of the run
	// Placed is told where the engine is going to run, again if it has to move off the card.
	Placed func(Place)
	// Made is given each attempt as it comes, in the order of the seeds.
	Made func(i int, m Motion)
}

// ErrNoMemory is a machine that cannot hold the engine.
var ErrNoMemory = reason.NoMemory(0, 0, errors.New("there is not enough memory to make the movement: close other programs that use the graphics card or the memory and try again"))

// Make makes the attempts and says where the last one ran. What was made before an error, or before ctx was cancelled, was given to Made.
func (e Engine) Make(ctx context.Context, r Request) (Place, error) {
	if len(r.Seeds) == 0 || r.Frames < MotionFPS || r.Frames > 10*MotionFPS {
		return "", fmt.Errorf("an engine run of %d attempts of %d frames", len(r.Seeds), r.Frames)
	}
	if e.Turn != nil {
		release, err := e.Turn(ctx)
		if err != nil {
			return "", err
		}
		defer release()
	}
	var card Card
	if e.Card != nil {
		card = e.Card(ctx)
	}
	prompt := filepath.Join(r.Dir, "prompt.txt")
	if err := os.WriteFile(prompt, []byte(r.Sentence), 0o600); err != nil {
		return "", err
	}
	place, done := card.place(), 0
	restarted := false
	for {
		if r.Placed != nil {
			r.Placed(place)
		}
		var err error
		if place == OnCard {
			err = e.onCard(ctx, card, r, prompt, &done)
		} else {
			err = e.encodedFirst(ctx, card, place, r, prompt, &done)
		}
		switch {
		case ctx.Err() != nil:
			return place, ctx.Err()
		case err == nil || done == len(r.Seeds): // one that fails as it closes made what was asked
			return place, nil
		case !outOfMemory(err) && !restarted && strings.Contains(err.Error(), "signal: "):
			restarted = true // it died, as a driver does now and then: once more for what is left
		case !outOfMemory(err):
			return place, err
		case place == OnCard:
			place = EncoderOnProcessor
		case place == EncoderOnProcessor:
			place = OnProcessor
		default:
			return place, fmt.Errorf("%w (%w)", ErrNoMemory, err)
		}
	}
}

// onCard runs the worker of kimodo.cpp: a line asks for a motion and a line answers.
func (e Engine) onCard(ctx context.Context, card Card, r Request, prompt string, done *int) error {
	cmd, log := e.command(ctx, card, "", e.Generate, "--server", e.MotionModel, e.TextModel)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("the engine does not start: %w", err)
	}
	lines := bufio.NewReader(out)
	err = e.attempts(r, done, func(seed uint64, dir string) error {
		// transition frames, steps, seed, output folder, and the one segment: its frames and its prompt
		if _, err := fmt.Fprintf(in, "%d\t%d\t%d\t%s\t%d\t%s\n", transition, steps, seed, dir, r.Frames, prompt); err != nil {
			return err
		}
		return ok(lines)
	})
	_ = in.Close()
	// how it died says more than its pipe closing; what it answered itself says more than how it ended
	if werr := cmd.Wait(); werr != nil && (err == nil || !strings.HasPrefix(err.Error(), "the engine: ")) {
		err = werr
	}
	return log.with(err)
}

// encodedFirst turns the sentence into its embedding on the processor and then loads the motion model alone, on the card unless the place says not.
func (e Engine) encodedFirst(ctx context.Context, card Card, place Place, r Request, prompt string, done *int) error {
	embedding := filepath.Join(r.Dir, "embedding.f32")
	if _, err := os.Stat(embedding); err != nil {
		encode, log := e.command(ctx, card, "cpu", e.Encode, e.TextModel, prompt, embedding)
		if err := encode.Run(); err != nil {
			_ = os.Remove(embedding) // half written, it would be taken for good on the next try
			return log.with(fmt.Errorf("reading the sentence: %w", err))
		}
	}
	args := []string{e.MotionModel, embedding, fmt.Sprint(r.Frames), fmt.Sprint(steps)}
	// the program makes one motion after another without waiting: every folder has to be there before it starts
	for i := *done; i < len(r.Seeds); i++ {
		if err := os.MkdirAll(attemptDir(r, i), 0o700); err != nil {
			return err
		}
		args = append(args, fmt.Sprint(r.Seeds[i]), attemptDir(r, i))
	}
	backend := ""
	if place == OnProcessor {
		backend = "cpu"
	}
	cmd, log := e.command(ctx, card, backend, e.Embedded, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("the engine does not start: %w", err)
	}
	lines := bufio.NewReader(out)
	err = e.attempts(r, done, func(uint64, string) error { return ok(lines) })
	if err != nil {
		_, _ = io.Copy(io.Discard, out)
	}
	if werr := cmd.Wait(); werr != nil {
		err = werr
	}
	return log.with(err)
}

// attempts makes those still to make, one after another, reading what each wrote.
func (e Engine) attempts(r Request, done *int, one func(seed uint64, dir string) error) error {
	for *done < len(r.Seeds) {
		i := *done
		dir := attemptDir(r, i)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		if err := one(r.Seeds[i], dir); err != nil {
			return err
		}
		m, err := readMotion(dir)
		if err != nil {
			return err
		}
		*done++
		if r.Made != nil {
			r.Made(i, m)
		}
	}
	return nil
}

func attemptDir(r Request, i int) string { return filepath.Join(r.Dir, fmt.Sprintf("attempt-%d", i+1)) }

// ok reads the answer of the programs for one motion.
func ok(lines *bufio.Reader) error {
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			return fmt.Errorf("the engine stopped: %w", err)
		}
		switch {
		case strings.HasPrefix(line, "OK"):
			return nil
		case strings.HasPrefix(line, "ERR"):
			return fmt.Errorf("the engine: %s", strings.TrimSpace(strings.TrimPrefix(line, "ERR")))
		}
	}
}

// command is one of the programs, ending with ctx. backend "cpu" keeps it off the card.
func (e Engine) command(ctx context.Context, card Card, backend, name string, args ...string) (*exec.Cmd, *tail) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = append(os.Environ(), fmt.Sprintf("KIMODO_TEXT_LAYER_CHUNK=%d", layerChunk))
	if backend == "cpu" || !card.Use {
		cmd.Env = append(cmd.Env, "KIMODO_BACKEND=cpu")
	} else if card.Index != "" {
		cmd.Env = append(cmd.Env, "GGML_VK_VISIBLE_DEVICES="+card.Index)
	}
	log := &tail{}
	cmd.Stderr = log
	return cmd, log
}

// tail keeps the end of what a program says, which is where it says why it failed.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = t.b[len(t.b)-4096:]
	}
	return len(p), nil
}

// with adds to an error the last lines the program said.
func (t *tail) with(err error) error {
	said := strings.TrimSpace(string(t.b))
	if err == nil || said == "" {
		return err
	}
	lines := strings.Split(said, "\n")
	return fmt.Errorf("%w: %s", err, strings.Join(lines[max(0, len(lines)-3):], " / "))
}

// memoryWords are how ggml, Vulkan and the system say there is no room.
var memoryWords = []string{"out of memory", "outofdevicememory", "outofhostmemory", "out_of_device_memory", "out_of_host_memory",
	"allocation failed", "failed to allocate", "memory allocation of size", "bad_alloc", "signal: killed"}

func outOfMemory(err error) bool {
	said := strings.ToLower(err.Error())
	for _, w := range memoryWords {
		if strings.Contains(said, w) {
			return true
		}
	}
	return false
}

// readMotion reads what the engine wrote in a folder and checks it.
func readMotion(dir string) (Motion, error) {
	root, err := readFloats(filepath.Join(dir, "root_positions.f32"))
	if err != nil {
		return Motion{}, err
	}
	turns, err := readFloats(filepath.Join(dir, "local_rotations_xyzw.f32"))
	if err != nil {
		return Motion{}, err
	}
	m := Motion{Root: root, Turns: turns}
	return m, m.Check()
}

// readFloats reads little-endian 32-bit floats, at most those of the longest motion.
func readFloats(path string) ([]float32, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the engine wrote no motion: %w", err)
	}
	defer func() { _ = f.Close() }()
	const most = 11 * MotionFPS * 30 * 4 * 4
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil || len(b) > most || len(b)%4 != 0 {
		return nil, fmt.Errorf("%s does not hold a motion (%d bytes)", filepath.Base(path), len(b))
	}
	out := make([]float32, len(b)/4)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return out, nil
}
