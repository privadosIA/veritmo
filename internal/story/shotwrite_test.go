package story

import (
	"os"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/project/importer/shotprompt"
)

func TestCheckShotTextAcceptsTheOwnersPrompt(t *testing.T) {
	for _, name := range []string{"owner.es.txt", "example.en.txt", "example.es.txt"} {
		raw, err := os.ReadFile("../project/importer/shotprompt/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		got := CheckShotText(string(raw))
		if len(got.Problems) != 0 || got.Blocks == 0 || got.Seconds == 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestCheckShotTextSaysWhatIsWrong(t *testing.T) {
	const head = "DURATION: 10 s\nSEQUENCE:\n"
	for name, tc := range map[string]struct{ text, want string }{
		"no sequence":   {"A woman smiles.", "no sequence"},
		"duration":      {head + "[0–6 s]\n00:00 — She looks.\n", "the duration says 10s"},
		"gap":           {"DURATION: 10 s\nSEQUENCE:\n[0–4 s]\n00:00 — She looks.\n[6–10 s]\n00:06 — She smiles.\n", "a gap of"},
		"outside":       {head + "[0–10 s]\n00:12 — She looks.\n", "does not fit block 1"},
		"long line":     {head + "[0–10 s]\n00:00 — She says: \"" + strings.Repeat("palabra ", 20) + "\"\n", "no clip holds more than"},
		"ends before":   {head + "[5–2 s]\n00:00 — She looks.\n", "ends before it starts"},
		"block overlap": {head + "[0–6 s]\n00:00 — She looks.\n[4–10 s]\n00:05 — She smiles.\n", "before the block before it ends"},
	} {
		got := CheckShotText(tc.text)
		if !strings.Contains(strings.Join(got.Problems, "|"), tc.want) {
			t.Errorf("%s: problems %q lack %q", name, got.Problems, tc.want)
		}
	}
	// what is only doubtful is not a fault of the text
	if got := CheckShotText("DURATION: 10 s\nSEQUENCE:\n[0–10 s]\n00:00 — She smiles.\n"); len(got.Problems) != 0 {
		t.Errorf("a missing subject is for the person to read: %q", got.Problems)
	}
}

func TestShotPromptSkeletonsAreGoodTakesOfTenSecondsInTwoBlocks(t *testing.T) {
	for name, text := range map[string]string{"en": assist.ShotPromptSkeleton, "es": assist.ShotPromptSkeletonES} {
		checkSkeleton(t, name, text)
	}
}

func checkSkeleton(t *testing.T, name, text string) {
	t.Helper()
	got := CheckShotText(text)
	if len(got.Problems) != 0 || got.Blocks != 2 || got.Seconds != 10 {
		t.Fatalf("%s: %+v", name, got)
	}
	p, err := shotprompt.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []shotprompt.Kind
	for _, b := range p.Blocks {
		for _, e := range b.Events {
			kinds = append(kinds, e.Kind)
		}
	}
	has := func(k shotprompt.Kind) bool {
		for _, x := range kinds {
			if x == k {
				return true
			}
		}
		return false
	}
	if !has(shotprompt.Action) || !has(shotprompt.OffscreenSpeech) || !has(shotprompt.SubjectSpeech) {
		t.Errorf("%s: the example shows an action, an off-screen line and a line of the subject: %v", name, kinds)
	}
	if strings.Contains(strings.ToLower(text), "casting") || strings.Contains(text, "Fuiste") {
		t.Error("the example is not the owner's casting")
	}
}
