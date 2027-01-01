package gestures

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fake is an engine of shell scripts that write a standing motion. Each program says in calls.txt how it was run; a file named oom-<program> makes it
// fail as one with no memory, one named slow makes the worker stop answering after its first motion, one named dies makes it die after its first
// motion, once, and one named closing makes it die when it has answered all.
func fake(t *testing.T, card Card) (Engine, string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake engine is a shell script")
	}
	dir := t.TempDir()
	floats := func(name string, values []float32) {
		b := make([]byte, 0, 4*len(values))
		for _, v := range values {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const n = 60
	root, turns := make([]float32, n*3), make([]float32, n*30*4)
	for i := range n {
		root[3*i+1] = 1
	}
	for i := 3; i < len(turns); i += 4 {
		turns[i] = 1
	}
	floats("root", root)
	floats("turns", turns)
	script := func(name, body string) string {
		path := filepath.Join(dir, name)
		head := "#!/bin/sh\nd=" + dir + "\necho \"" + name + " backend=$KIMODO_BACKEND card=$GGML_VK_VISIBLE_DEVICES chunk=$KIMODO_TEXT_LAYER_CHUNK $*\" >> $d/calls.txt\n" +
			"if [ -e $d/oom-" + name + " ]; then echo 'ggml_vulkan: Device memory allocation of size 1 failed: out of memory' >&2; exit 1; fi\n" +
			"motion() { cp $d/root \"$1/root_positions.f32\"; cp $d/turns \"$1/local_rotations_xyzw.f32\"; }\n"
		if err := os.WriteFile(path, []byte(head+body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	e := Engine{
		MotionModel: "motion.gguf", TextModel: "text.gguf",
		Generate: script("generate", "tab=$(printf '\\t'); while IFS=$tab read -r tr st seed out fr prompt; do motion \"$out\"; printf 'OK\\t%s\\t30\\n' $fr; if [ -e $d/slow ]; then exec sleep 30; fi; if [ -e $d/dies ]; then rm $d/dies; ulimit -c 0; kill -ABRT $$; fi; done\n"+
			"if [ -e $d/closing ]; then ulimit -c 0; kill -ABRT $$; fi\n"),
		Encode:   script("encode", "echo x > \"$3\"\n"),
		Embedded: script("embedded", "shift 4; while [ $# -ge 2 ]; do motion \"$2\"; echo OK; shift 2; done\n"),
		Card:     func(context.Context) Card { return card },
	}
	return e, dir
}

func run(t *testing.T, ctx context.Context, e Engine, made func(int)) (Place, []Place, int, error) {
	t.Helper()
	var placed []Place
	count := 0
	at, err := e.Make(ctx, Request{Sentence: "a person waves", Frames: 60, Seeds: []uint64{11, 4242, 90210}, Dir: t.TempDir(),
		Placed: func(p Place) { placed = append(placed, p) },
		Made: func(i int, m Motion) {
			if i != count || m.Frames() != 60 {
				t.Errorf("attempt %d came after %d, with %d moments", i, count, m.Frames())
			}
			count++
			if made != nil {
				made(i)
			}
		}})
	return at, placed, count, err
}

func calls(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "calls.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEngineStartsOnceForTheAttemptsAndGivesTheCardBack(t *testing.T) {
	e, dir := fake(t, Card{Use: true, Index: "1", FreeMB: 8000})
	turn := []string{}
	e.Turn = func(context.Context) (func(), error) {
		turn = append(turn, "taken")
		return func() { turn = append(turn, "given") }, nil
	}
	at, _, count, err := run(t, t.Context(), e, nil)
	said := calls(t, dir)
	if err != nil || at != OnCard || at.Slower() || count != 3 {
		t.Fatalf("%v %s %d", err, at, count)
	}
	if strings.Count(said, "\n") != 1 || !strings.HasPrefix(said, "generate backend= card=1 chunk=8 --server motion.gguf text.gguf") {
		t.Errorf("run as:\n%s", said)
	}
	if strings.Join(turn, " ") != "taken given" {
		t.Errorf("the turn of the card: %v", turn)
	}
}

func TestEngineReadsTheSentenceOnTheProcessorWhereItDoesNotFit(t *testing.T) {
	for _, c := range []struct {
		card Card
		at   Place
		want []string
	}{
		{Card{Use: true, FreeMB: 2000}, EncoderOnProcessor, []string{"encode backend=cpu", "embedded backend= "}},
		{Card{Use: true, FreeMB: 500}, OnProcessor, []string{"encode backend=cpu", "embedded backend=cpu"}},
		{Card{}, OnProcessor, []string{"encode backend=cpu", "embedded backend=cpu"}},
	} {
		e, dir := fake(t, c.card)
		at, _, count, err := run(t, t.Context(), e, nil)
		if err != nil || at != c.at || !at.Slower() || count != 3 {
			t.Fatalf("%+v: %v %s %d", c.card, err, at, count)
		}
		for _, w := range c.want {
			if said := calls(t, dir); !strings.Contains(said, w) {
				t.Errorf("%+v: no %q in:\n%s", c.card, w, said)
			}
		}
	}
}

func TestEngineOutOfMemory(t *testing.T) {
	oom := func(dir string, programs ...string) {
		for _, p := range programs {
			if err := os.WriteFile(filepath.Join(dir, "oom-"+p), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	e, dir := fake(t, Card{Use: true})
	oom(dir, "generate")
	at, placed, count, err := run(t, t.Context(), e, nil)
	if err != nil || at != EncoderOnProcessor || count != 3 || len(placed) != 2 {
		t.Fatalf("with no room for both: %v %s %v %d", err, at, placed, count)
	}
	e, dir = fake(t, Card{Use: true})
	oom(dir, "generate", "embedded")
	_, placed, count, err = run(t, t.Context(), e, nil)
	if !errors.Is(err, ErrNoMemory) || count != 0 || len(placed) != 3 {
		t.Fatalf("with no room at all: %v %v %d", err, placed, count)
	}
}

func TestEngineStops(t *testing.T) {
	e, dir := fake(t, Card{Use: true})
	if err := os.WriteFile(filepath.Join(dir, "slow"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	given := false
	e.Turn = func(context.Context) (func(), error) { return func() { given = true }, nil }
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	began := time.Now()
	_, _, count, err := run(t, ctx, e, func(int) { stop() })
	if !errors.Is(err, context.Canceled) || count != 1 || !given {
		t.Errorf("%v, %d attempts, card given back %v", err, count, given)
	}
	if time.Since(began) > 20*time.Second {
		t.Error("the program was not ended")
	}
}

func TestEngineSaysWhatFailed(t *testing.T) {
	e, _ := fake(t, Card{Use: true})
	e.Generate = filepath.Join(t.TempDir(), "nowhere")
	if _, _, _, err := run(t, t.Context(), e, nil); err == nil || errors.Is(err, ErrNoMemory) || !strings.Contains(err.Error(), "does not start") {
		t.Errorf("%v", err)
	}
}

func TestAnEngineThatDies(t *testing.T) {
	for _, how := range []string{"dies", "closing"} {
		e, dir := fake(t, Card{Use: true})
		if err := os.WriteFile(filepath.Join(dir, how), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		at, _, made, err := run(t, t.Context(), e, nil)
		if err != nil || made != 3 || at != OnCard {
			t.Errorf("%s: %d made at %s: %v", how, made, at, err)
		}
		if how == "dies" && strings.Count(calls(t, dir), "generate ") != 2 {
			t.Errorf("started again once: %s", calls(t, dir))
		}
	}
}
