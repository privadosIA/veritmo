package story

import (
	"strings"
	"testing"

	"veritmo/internal/project/config"
	"veritmo/internal/project/importer/shotprompt"
)

func TestATakeThatSpeaksTooFastSaysHowLongItWouldLastAndIsStretchedOnAsk(t *testing.T) {
	// 16 words (about 4.7 s) every 3 s.
	line := "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen"
	text := "DURATION: 12 s\nSUBJECT: A man.\nSEQUENCE\n[0–6 s]\n00:00 — He stands.\n00:00 — The subject says: \"" + line + "\"\n00:03 — The subject says: \"" + line +
		"\"\n[6–12 s]\n00:06 — He waves.\n00:06 — The subject says: \"" + line + "\"\n00:09 — The subject says: \"" + line + "\"\n"
	p, err := shotprompt.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	base := config.Config{Project: "x", Output: config.Output{Mode: config.ModeVideo}}
	base.Defaults.Animate = &config.Animate{Engine: config.EngineLTX}
	kept, err := BuildShot(p, ShotOptions{Base: base})
	if err != nil {
		t.Fatal(err)
	}
	if len(kept.Blocking) != 1 || !strings.Contains(kept.Blocking[0], "the take lasts about 19 s instead of 12 s") || kept.Duration != 12 {
		t.Errorf("kept: %v %v", kept.Duration, kept.Blocking)
	}
	if got := CheckShotText(text).Problems; len(got) != 1 || got[0] != kept.Blocking[0] {
		t.Errorf("the check says the same: %v", got)
	}
	long, err := BuildShot(p, ShotOptions{Base: base, Fit: FitStretch})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, c := range long.Clips {
		said = append(said, c.Lines...)
	}
	if len(long.Blocking) != 0 || long.Duration < 18.7 || long.Duration > 19 || len(said) != 4 || said[0] != line {
		t.Errorf("stretched: %v %v %d lines", long.Duration, long.Blocking, len(said))
	}
	if p.Duration != 12 || p.Blocks[1].Start != 6 {
		t.Error("the prompt read is not changed")
	}
	if _, err := BuildShot(p, ShotOptions{Base: base, Fit: "cut"}); err == nil {
		t.Error("only stretch")
	}
}
