package shotprompt

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update-shotprompt", false, "rewrite the golden files of the shot prompt reader")

// The examples are written after the structure of the prompt the owner brought (2026-12-20): they are not its text.
func TestGoldenExamples(t *testing.T) {
	for _, name := range []string{"example.es", "example.en", "owner.es"} {
		t.Run(name, func(t *testing.T) {
			in, err := os.ReadFile(filepath.Join("testdata", name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			p, err := Parse(string(in))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := json.MarshalIndent(p, "", "  ")
			gold := filepath.Join("testdata", name+".golden.json")
			if *update {
				if err := os.WriteFile(gold, append(got, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(gold)
			if err != nil {
				t.Fatalf("%v (run with -update-shotprompt once)", err)
			}
			if strings.TrimSpace(string(want)) != string(got) {
				t.Errorf("%s differs from its golden file:\n%s", name, got)
			}
		})
	}
}

// The two languages describe the same take: same times, same kinds, same number of blocks and restrictions.
func TestLanguagesAgree(t *testing.T) {
	read := func(n string) *Prompt {
		in, _ := os.ReadFile(filepath.Join("testdata", n+".txt"))
		p, err := Parse(string(in))
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	es, en := read("example.es"), read("example.en")
	if es.Duration != 30 || en.Duration != 30 || len(es.Blocks) != 4 || len(en.Blocks) != 4 || len(es.Restrictions) != 3 || len(en.Restrictions) != 3 {
		t.Fatalf("duration/blocks/restrictions differ: es %v/%d/%d, en %v/%d/%d", es.Duration, len(es.Blocks), len(es.Restrictions), en.Duration, len(en.Blocks), len(en.Restrictions))
	}
	for i := range es.Blocks {
		if len(es.Blocks[i].Events) != len(en.Blocks[i].Events) {
			t.Fatalf("block %d: %d events in Spanish, %d in English", i+1, len(es.Blocks[i].Events), len(en.Blocks[i].Events))
		}
		for j, e := range es.Blocks[i].Events {
			o := en.Blocks[i].Events[j]
			if e.At != o.At || e.Kind != o.Kind {
				t.Errorf("block %d event %d: es %v %s, en %v %s", i+1, j+1, e.At, e.Kind, o.At, o.Kind)
			}
		}
	}
	if len(es.Warnings) != 0 || len(en.Warnings) != 0 {
		t.Errorf("warnings on the examples: %v %v", es.Warnings, en.Warnings)
	}
}

func TestSpeechKinds(t *testing.T) {
	in, _ := os.ReadFile(filepath.Join("testdata", "example.es.txt"))
	p, err := Parse(string(in))
	if err != nil {
		t.Fatal(err)
	}
	ev := p.Blocks[0].Events
	if ev[0].Kind != OffscreenSpeech || ev[0].Text != "Orgullo." || ev[1].Kind != Action || ev[2].Kind != SubjectSpeech || ev[2].Text != "Fuiste tú." || ev[2].At != 4 {
		t.Errorf("first block misread: %+v", ev)
	}
	if p.Blocks[1].Events[0].At != 7.5 || p.Blocks[1].Start != 7.5 || p.Blocks[3].End != 30 {
		t.Errorf("times misread: %+v %+v", p.Blocks[1], p.Blocks[3])
	}
}

func TestErrors(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"empty":         {"   ", "empty"},
		"no sequence":   {"SUJETO\nUna mujer\n", "no sequence"},
		"no timed line": {"SECUENCIA\nsolo texto\n", "no timed lines"},
		"bad block":     {"SECUENCIA\n[9–3s]\n00:04 — Ella dice: \"Hola.\"\n", "ends before it starts"},
		"overlap":       {"SECUENCIA\n[0–5s]\n00:01 — algo\n[4–8s]\n00:05 — algo\n", "before the block before it ends"},
		"bad duration":  {"DURACIÓN: mucho\nSECUENCIA\n[0–5s]\n00:01 — algo\n", "not a time"},
		"bad json":      {`{"duration": "x"}`, "JSON form"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(tc.in)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("want an error with %q, got %v", tc.want, err)
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"timecode outside its block": {"SECUENCIA\n[0–5s]\n00:01 — algo\n00:06 — otra cosa\n", "does not fit block 1"},
		"gap between blocks":         {"SECUENCIA\n[0–4s]\n00:01 — algo\n[5–8s]\n00:06 — algo\n", "gap of 1s"},
		"duration disagrees":         {"DURACIÓN: 20 s\nSECUENCIA\n[0–8s]\n00:01 — algo\n", "the blocks win"},
		"unknown heading":            {"MÚSICA:\nninguna\nSECUENCIA\n[0–8s]\n00:01 — algo\n", `unknown heading "MÚSICA"`},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := Parse(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(p.Warnings, "\n"), tc.want) {
				t.Errorf("want a warning with %q, got %v", tc.want, p.Warnings)
			}
		})
	}
}

func TestNoBlocksGroupsAtOffscreenLines(t *testing.T) {
	in := "DURATION: 12 s\nSEQUENCE\n00:00 — Off-screen voice: \"One.\"\n00:01 — She smiles.\n00:06 — Off-screen voice: \"Two.\"\n00:07 — She says: \"Yes.\"\n"
	p, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Blocks) != 2 || p.Blocks[0].End != 6 || p.Blocks[1].Start != 6 || p.Blocks[1].End != 12 || len(p.Blocks[1].Events) != 2 {
		t.Errorf("blocks: %+v", p.Blocks)
	}
	if p.Blocks[1].Events[1].Kind != SubjectSpeech {
		t.Errorf("subject line misread: %+v", p.Blocks[1].Events[1])
	}
}

func TestJSONForm(t *testing.T) {
	in := `{"duration": 8, "subject": "A man", "blocks": [{"start": 0, "end": 8, "events": [{"at": 1, "kind": "offscreen", "text": "Hi."}]}], "restrictions": ["NO music"]}`
	p, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Duration != 8 || p.Blocks[0].Events[0].Kind != OffscreenSpeech || p.Restrictions[0] != "NO music" {
		t.Errorf("JSON misread: %+v", p)
	}
	if _, err := Parse(`{"blocks": [{"start": 0, "end": 4}], "nope": 1}`); err == nil {
		t.Error("an unknown field of the JSON form was accepted")
	}
}

// The owner's own prompt (testdata/owner.es.txt, as he wrote it): four blocks of 7.5 s, restrictions on one line, an empty SUJETO and a rule that fixes the
// subject's line in English while the sequence says it in Spanish.
func TestOwnerPrompt(t *testing.T) {
	in, err := os.ReadFile(filepath.Join("testdata", "owner.es.txt"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(string(in))
	if err != nil {
		t.Fatal(err)
	}
	if p.Duration != 30 || len(p.Blocks) != 4 || len(p.Restrictions) != 9 {
		t.Fatalf("duration %v, blocks %d, restrictions %d", p.Duration, len(p.Blocks), len(p.Restrictions))
	}
	if p.Restrictions[0] != "NO mover la cámara ni hacer cortes" || p.Restrictions[8] != "NO agregar diálogos aparte de «It was you.»" {
		t.Errorf("restrictions misread: %q", p.Restrictions)
	}
	var subject int
	for i, b := range p.Blocks {
		if b.Events[0].Kind != OffscreenSpeech || len(b.Events) != 4 {
			t.Errorf("block %d: %+v", i+1, b.Events)
		}
		for _, ev := range b.Events {
			if ev.Kind == SubjectSpeech {
				subject++
				if ev.Text != "It was you." || ev.Written != "Fuiste tú" {
					t.Errorf("block %d: the rule did not replace the line: %+v", i+1, ev)
				}
			}
		}
	}
	if subject != 4 || p.Blocks[0].Events[0].Text != "Primera emoción: orgullo" || p.Blocks[2].Events[2].At != 18.5 {
		t.Errorf("speech misread: %d subject lines, %+v", subject, p.Blocks[0].Events[0])
	}
	all := strings.Join(p.Warnings, "\n")
	for _, want := range []string{"«Fuiste tú» (4 times)", "«It was you.»: the rules win", "the subject is empty"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing warning %q in %v", want, p.Warnings)
		}
	}
	if len(p.Warnings) != 2 {
		t.Errorf("want exactly the two warnings, got %v", p.Warnings)
	}
}

func TestParseFree(t *testing.T) {
	ctx := context.Background()
	never := func(context.Context, string) (string, error) {
		t.Fatal("the assistant was asked for a text the reader reads")
		return "", nil
	}
	in, _ := os.ReadFile(filepath.Join("testdata", "owner.es.txt"))
	if p, used, err := ParseFree(ctx, string(in), never); err != nil || used || len(p.Blocks) != 4 {
		t.Fatalf("structured text: %v %v", used, err)
	}
	if _, used, err := ParseFree(ctx, `{"blocks": [{"start": 0, "end": 4, "events": []}]}`, never); err != nil || used {
		t.Fatalf("JSON form: %v %v", used, err)
	}
	if _, _, err := ParseFree(ctx, "SECUENCIA\n[9–3s]\n00:04 — algo\n", never); err == nil || errors.Is(err, ErrUnreadable) {
		t.Fatalf("a wrong sequence is the person's error, not a job for the model: %v", err)
	}

	free := "A woman looks at the camera and says «It was you.» after an off-screen voice says «Pride.» Eight seconds, fixed camera."
	good := func(_ context.Context, got string) (string, error) {
		if got != free {
			t.Errorf("the model got %q", got)
		}
		return `{"duration": 8, "framing": "fixed camera", "blocks": [{"start": 0, "end": 8, "events": [` +
			`{"at": 0, "kind": "offscreen", "text": "Pride."}, {"at": 3, "kind": "subject", "text": "It was you."}]}]}`, nil
	}
	p, used, err := ParseFree(ctx, free, good)
	if err != nil || !used || p.Duration != 8 || p.Blocks[0].Events[1].Kind != SubjectSpeech || !strings.Contains(strings.Join(p.Warnings, " "), "the assistant read it") {
		t.Fatalf("free text: %+v %v %v", p, used, err)
	}
	for name, w := range map[string]Writer{
		"invalid": func(context.Context, string) (string, error) { return `{"blocks": [{"start": 5, "end": 2}]}`, nil },
		"unknown": func(context.Context, string) (string, error) {
			return `{"blocks": [{"start": 0, "end": 2}], "x": 1}`, nil
		},
		"failed":   func(context.Context, string) (string, error) { return "", errors.New("model refused") },
		"no model": nil,
	} {
		if _, _, err := ParseFree(ctx, free, w); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: want ErrUnreadable, got %v", name, err)
		}
	}
}
