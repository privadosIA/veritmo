package gestures

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"veritmo/internal/platform/store"
)

func keptStore(t *testing.T) Store {
	t.Helper()
	reg := store.NewRegistry()
	RegisterStore(reg)
	st, err := store.OpenMemory(reg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	return NewStore(st)
}

func TestKeptMovements(t *testing.T) {
	s := keptStore(t)
	motion := house(t, "wave")
	m, err := s.Keep(Movement{Title: "  mi  saludo ", Say: "saluda", EN: "a person waves", You: "una persona saluda", Seed: math.MaxUint64, Motion: motion})
	if err != nil {
		t.Fatal(err)
	}
	if m.Title != "mi saludo" || m.Seconds < 1 || m.Take.Data == "" || !strings.HasPrefix(m.Does(), "mine:") {
		t.Fatalf("%+v", m)
	}
	got, ok := s.Get(m.Does())
	if !ok || got.Seed != math.MaxUint64 || got.Take.Data != m.Take.Data || got.Motion.Base64() != motion.Base64() {
		t.Fatalf("read back: %v %+v", ok, got)
	}
	if move, ok := s.Find(m.Does()); !ok || move.Title != "mi saludo" || move.Data != m.Take.Data {
		t.Errorf("the copy of a film: %v %+v", ok, move)
	}
	if said, ok := s.Said("que haga mi saludo al final"); !ok || said.ID != m.ID {
		t.Errorf("by its title: %v %+v", ok, said)
	}
	if _, ok := s.Said("que salude"); ok {
		t.Error("a sentence without the title found it")
	}
	renamed, ok, err := s.Rename(m.ID, "otro")
	if !ok || err != nil || renamed.Title != "otro" {
		t.Errorf("%v %v %+v", ok, err, renamed)
	}
	if _, _, err := s.Rename(m.ID, " "); !errors.Is(err, ErrNotKept) {
		t.Errorf("an empty title: %v", err)
	}
	if all, err := s.List(); err != nil || len(all) != 1 {
		t.Errorf("%v %d", err, len(all))
	}
	if ok, err := s.Delete(m.ID); !ok || err != nil {
		t.Errorf("%v %v", ok, err)
	}
	if _, ok := s.Get(m.ID); ok {
		t.Error("it is still there")
	}
	if ok, _ := s.Delete(m.ID); ok {
		t.Error("deleted twice")
	}
}

func TestExportAndImport(t *testing.T) {
	motion := house(t, "wave")
	m := Movement{Title: "saludo", Say: "saluda", EN: "a person waves", Seed: 11, Seconds: 5, Motion: motion}
	raw, err := Export(m)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Import(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "saludo" || got.Seed != 11 || got.From == "" || got.Motion.Base64() != motion.Base64() || got.Take.Data != "" {
		t.Errorf("%+v", got)
	}
	spoiled := func(change func(f map[string]any)) []byte {
		var f map[string]any
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		change(f)
		out, _ := json.Marshal(f)
		return out
	}
	bad := Motion{Root: append([]float32{}, motion.Root...), Turns: motion.Turns}
	bad.Root[4] = float32(math.NaN())
	n := motion.Frames()
	extra := Motion{Root: motion.Root, Turns: append(append([]float32{}, motion.Turns...), make([]float32, n*4)...)}
	for name, file := range map[string][]byte{
		"not JSON":             []byte("alert(1)"),
		"an extra word":        spoiled(func(f map[string]any) { f["script"] = "x" }),
		"something after":      append(append([]byte{}, raw...), []byte("{}")...),
		"another kind":         spoiled(func(f map[string]any) { f["kind"] = "other" }),
		"a new version":        spoiled(func(f map[string]any) { f["version"] = 2 }),
		"extra joints":         spoiled(func(f map[string]any) { f["joints"] = 31 }),
		"joints in the motion": spoiled(func(f map[string]any) { f["motion"] = extra.Base64() }),
		"wrong size":           spoiled(func(f map[string]any) { f["motion"] = motion.Base64()[:400] }),
		"not a number":         spoiled(func(f map[string]any) { f["motion"] = bad.Base64() }),
		"not base64":           spoiled(func(f map[string]any) { f["motion"] = "***" }),
		"no title":             spoiled(func(f map[string]any) { f["title"] = "" }),
		"a long text":          spoiled(func(f map[string]any) { f["say"] = strings.Repeat("a", 501) }),
		"too large":            make([]byte, MaxFile+1),
	} {
		if _, err := Import(file); !errors.Is(err, ErrNotKept) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
