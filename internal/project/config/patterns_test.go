package config

import (
	"errors"
	"strings"
	"testing"
)

// backbeat is a pattern of 16 steps: a kick on 1 and 9, a snare on 5 and 13, and a hat on every other step with a half velocity on the off beats.
func backbeat() Pattern {
	cells := func(on ...int) []PatternCell {
		out := make([]PatternCell, 16)
		for _, i := range on {
			out[i] = PatternCell{On: true}
		}
		return out
	}
	hat := cells(0, 2, 4, 6, 8, 10, 12, 14)
	for _, i := range []int{2, 6, 10, 14} {
		hat[i].Velocity = fp(0.5)
	}
	hat[14].Repeat = 2
	return Pattern{Name: "groove", Kit: "lofi", Steps: 16, Step: "1/16", FromBar: 9, ToBar: 17, Rows: []PatternRow{
		{Sound: "kick", Cells: cells(0, 8)},
		{Sound: "snare", Cells: cells(4, 12), Volume: fp(0.8), Pan: fp(-0.2)},
		{Sound: "hat", Cells: hat, Mute: false},
	}}
}

func TestPatternCheckRefusals(t *testing.T) {
	if err := backbeat().Check(); err != nil {
		t.Fatalf("a good pattern: %v", err)
	}
	cases := []struct {
		name string
		edit func(*Pattern)
		says string
	}{
		{"name", func(p *Pattern) { p.Name = "Not Valid" }, "name"},
		{"kit", func(p *Pattern) { p.Kit = "../x" }, "kit"},
		{"few steps", func(p *Pattern) { p.Steps = 4 }, "steps"},
		{"many steps", func(p *Pattern) { p.Steps = 65 }, "steps"},
		{"step", func(p *Pattern) { p.Step = "1/4" }, "step"},
		{"from bar", func(p *Pattern) { p.FromBar = 0 }, "from_bar"},
		{"to bar", func(p *Pattern) { p.ToBar = 9 }, "to_bar"},
		{"too long", func(p *Pattern) { p.ToBar = 9 + PatternMaxBars + 1 }, "at most 256 bars"},
		{"no rows", func(p *Pattern) { p.Rows = nil }, "rows"},
		{"sound", func(p *Pattern) { p.Rows[0].Sound = "" }, "row 1: sound"},
		{"cells", func(p *Pattern) { p.Rows[1].Cells = p.Rows[1].Cells[:15] }, "row 2: cells: 15 cells for 16 steps"},
		{"volume", func(p *Pattern) { p.Rows[1].Volume = fp(3) }, "row 2: volume"},
		{"pan", func(p *Pattern) { p.Rows[1].Pan = fp(-2) }, "row 2: pan"},
		{"velocity", func(p *Pattern) { p.Rows[0].Cells[0].Velocity = fp(1.5) }, "cell 1: velocity"},
		{"repeat", func(p *Pattern) { p.Rows[0].Cells[0].Repeat = 5 }, "cell 1: repeat"},
	}
	for _, c := range cases {
		p := backbeat()
		c.edit(&p)
		err := p.Check()
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	many := backbeat()
	for len(many.Rows) <= PatternMaxRows {
		many.Rows = append(many.Rows, many.Rows[0])
	}
	if err := many.Check(); err == nil || !strings.Contains(err.Error(), "at most 16 rows") {
		t.Errorf("rows: %v", err)
	}
}

func TestPatternDefaults(t *testing.T) {
	p := backbeat()
	if p.StepBeats() != 0.25 {
		t.Errorf("1/16 = %v beats", p.StepBeats())
	}
	p.Step = ""
	if p.ResolvedStep() != "1/16" || p.StepBeats() != 0.25 {
		t.Error("the default step is 1/16")
	}
	p.Step = "1/8"
	if p.StepBeats() != 0.5 {
		t.Error("1/8")
	}
	p.Step = "1/32"
	if p.StepBeats() != 0.125 {
		t.Error("1/32")
	}
	c := PatternCell{}
	if c.VelocityOf() != 1 || c.RepeatOf() != 1 {
		t.Errorf("cell defaults %v %v", c.VelocityOf(), c.RepeatOf())
	}
	r := PatternRow{}
	if r.VolumeOf() != 1 || r.PanOf() != 0 {
		t.Error("row defaults")
	}
	if PatternPart("groove") != "pattern-groove" || PatternOfPart("pattern-groove") != "groove" || PatternOfPart("drums") != "" || PatternOfPart("pattern-") != "" || PatternFile("song", "groove") != "song-pattern-groove.wav" {
		t.Error("part names")
	}
}

func TestSetPatternWritesIntoTheSongAndKeepsTheRest(t *testing.T) {
	def, err := SetPattern([]byte(partsBase), "song", backbeat())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(def), "# the song") {
		t.Error("the comments were lost")
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		t.Fatalf("the result does not load: %v\n%s", err, def)
	}
	got, ok := cfg.PatternOf("song", "groove")
	if !ok || got.Kit != "lofi" || len(got.Rows) != 3 || got.Rows[1].VolumeOf() != 0.8 || got.Rows[2].Cells[2].VelocityOf() != 0.5 || got.Rows[2].Cells[14].RepeatOf() != 2 {
		t.Fatalf("read back: %+v", got)
	}
	if !got.Rows[0].Cells[0].On || got.Rows[0].Cells[1].On {
		t.Error("the steps of the kick")
	}
	// replacing it by name does not add a second one
	p := backbeat()
	p.ToBar = 33
	def, err = SetPattern(def, "song", p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = LoadBytes(def)
	if n := len(cfg.Tracks[0].Patterns); n != 1 || cfg.Tracks[0].Patterns[0].ToBar != 33 {
		t.Errorf("%d patterns, to_bar %d", n, cfg.Tracks[0].Patterns[0].ToBar)
	}
	// and a second one is another
	p.Name = "fill"
	def, err = SetPattern(def, "song", p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = LoadBytes(def)
	if len(cfg.Tracks[0].Patterns) != 2 {
		t.Errorf("%d patterns", len(cfg.Tracks[0].Patterns))
	}
	if !strings.Contains(string(def), `- {"on": true}`) {
		t.Errorf("each cell should be on a line:\n%s", def)
	}
}

func TestSetPatternRefusals(t *testing.T) {
	var pe *PartsError
	if _, err := SetPattern([]byte(partsBase), "ghost", backbeat()); !errors.As(err, &pe) || pe.Kind != PartsNotFound {
		t.Errorf("a song that is not there: %v", err)
	}
	bad := backbeat()
	bad.Steps = 3
	if _, err := SetPattern([]byte(partsBase), "song", bad); !errors.As(err, &pe) || pe.Kind != PartsInvalid {
		t.Errorf("a pattern that is not one: %v", err)
	}
	plan, err := EnsureSongParts([]byte(partsBase), "song", []string{"drums"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SetPattern(plan.Definition, "song-drums", backbeat()); !errors.As(err, &pe) || pe.Kind != PartsInvalid || !strings.Contains(pe.Msg, "part of") {
		t.Errorf("a pattern on a part: %v", err)
	}
	def := []byte(partsBase)
	for i := 0; i < MaxPatterns; i++ {
		p := backbeat()
		p.Name = "p" + string(rune('a'+i))
		def, err = SetPattern(def, "song", p)
		if err != nil {
			t.Fatalf("pattern %d: %v", i, err)
		}
	}
	p := backbeat()
	p.Name = "one-more"
	if _, err := SetPattern(def, "song", p); !errors.As(err, &pe) || pe.Kind != PartsConflict {
		t.Errorf("a seventeenth pattern: %v", err)
	}
}

func TestRemovePattern(t *testing.T) {
	def, _ := SetPattern([]byte(partsBase), "song", backbeat())
	out, err := RemovePattern(def, "song", "groove")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "patterns") {
		t.Errorf("the empty list stays:\n%s", out)
	}
	if cfg, err := LoadBytes(out); err != nil || len(cfg.Tracks) != 1 || cfg.Tracks[0].ID != "song" || !strings.Contains(string(out), "# the song") {
		t.Errorf("the definition is not what it was: %v\n%s", err, out)
	}
	var pe *PartsError
	if _, err := RemovePattern(out, "song", "groove"); !errors.As(err, &pe) || pe.Kind != PartsNotFound {
		t.Errorf("removing twice: %v", err)
	}
	if _, err := RemovePattern(out, "ghost", "groove"); !errors.As(err, &pe) || pe.Kind != PartsNotFound {
		t.Errorf("a song that is not there: %v", err)
	}
}

func TestPatternsInADefinitionAreChecked(t *testing.T) {
	base := partsBase + "    patterns:\n"
	good := base + "      - {name: a, kit: lofi, steps: 8, from_bar: 1, to_bar: 3, rows: [{sound: kick, cells: [" + strings.TrimSuffix(strings.Repeat("{on: true}, ", 8), ", ") + "]}]}\n"
	load := func(def string) error {
		cfg, err := LoadBytes([]byte(def))
		if err != nil {
			return err
		}
		return errors.Join(cfg.validatePatterns()...)
	}
	if err := load(good); err != nil {
		t.Fatalf("a pattern written by hand: %v", err)
	}
	dup := good + strings.SplitN(good, "patterns:\n", 2)[1]
	if err := load(dup); err == nil || !strings.Contains(err.Error(), "repeated") {
		t.Errorf("a repeated name: %v", err)
	}
	short := strings.Replace(good, "steps: 8", "steps: 16", 1)
	if err := load(short); err == nil || !strings.Contains(err.Error(), "8 cells for 16 steps") {
		t.Errorf("cells that are not the steps: %v", err)
	}
	// a definition with no patterns loads and is not changed by the new field
	cfg, err := LoadBytes([]byte(partsBase))
	if err != nil || len(cfg.Tracks[0].Patterns) != 0 {
		t.Errorf("%v", err)
	}
}

func TestPatternClipInThePartsMix(t *testing.T) {
	plan, err := EnsureSongParts([]byte(partsBase), "song", []string{"drums", "bass"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	def, err := SetPattern(plan.Definition, "song", backbeat())
	if err != nil {
		t.Fatal(err)
	}
	// without a parts mix there is nowhere to join
	bare, _ := SetPattern([]byte(partsBase), "song", backbeat())
	var pe *PartsError
	if _, err := AddPatternClip(bare, "song", "groove"); !errors.As(err, &pe) || pe.Kind != PartsConflict {
		t.Errorf("no parts mix: %v", err)
	}
	if _, err := AddPatternClip(def, "song", "ghost"); !errors.As(err, &pe) || pe.Kind != PartsNotFound {
		t.Errorf("a pattern that is not there: %v", err)
	}
	def, err = AddPatternClip(def, "song", "groove")
	if err != nil {
		t.Fatal(err)
	}
	again, err := AddPatternClip(def, "song", "groove")
	if err != nil || string(again) != string(def) {
		t.Errorf("adding it twice changes the definition: %v", err)
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		t.Fatalf("%v\n%s", err, def)
	}
	cl, ok := cfg.PatternClip("song", "groove")
	if !ok || cl.File != "song-pattern-groove.wav" || !cfg.HasPatternClip("song", "groove") || cfg.HasPatternClip("song", "other") {
		t.Fatalf("clip %+v", cl)
	}
	// the mixer sets its volume, mute and solo like those of any part
	vol, yes := 0.6, true
	def, err = SetPartsMix(def, "song", map[string]PartMix{"pattern-groove": {Volume: &vol, Mute: &yes}, "drums": {Solo: &yes}})
	if err != nil {
		t.Fatal(err)
	}
	cfg, _ = LoadBytes(def)
	cl, _ = cfg.PatternClip("song", "groove")
	if cl.Gain == nil || *cl.Gain != 0.6 || !cl.Mute || cl.Solo {
		t.Errorf("mixer: %+v", cl)
	}
	if _, err := SetPartsMix(def, "song", map[string]PartMix{"pattern-ghost": {Mute: &yes}}); !errors.As(err, &pe) || pe.Kind != PartsNotFound {
		t.Errorf("a pattern that was not rendered: %v", err)
	}
	// taking it out
	out, had, err := RemovePatternClip(def, "song", "groove")
	if err != nil || !had {
		t.Fatalf("%v %v", had, err)
	}
	if cfg, _ = LoadBytes(out); cfg.HasPatternClip("song", "groove") || len(cfg.Mixes[0].Clips) != 4 {
		t.Errorf("the clip is still there: %+v", cfg.Mixes[0].Clips)
	}
	if _, had, _ = RemovePatternClip(out, "song", "groove"); had {
		t.Error("it was not there")
	}
}

func TestPatternAdjustmentsAreChecked(t *testing.T) {
	for name, edit := range map[string]func(*Pattern){
		"offset_steps": func(p *Pattern) { p.OffsetSteps = 33 },
		"offset_ms":    func(p *Pattern) { p.OffsetMS = -2001 },
		"tempo_ratio":  func(p *Pattern) { p.TempoRatio = 0.1 },
	} {
		p := backbeat()
		edit(&p)
		if err := p.Check(); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	p := backbeat()
	p.OffsetSteps, p.OffsetMS, p.TempoRatio = -2.5, 12, 1.5
	if err := p.Check(); err != nil {
		t.Fatal(err)
	}
	if backbeat().Ratio() != 1 || p.Ratio() != 1.5 || p.GridStepBeats() != 0.25/1.5 {
		t.Errorf("ratio %v %v", backbeat().Ratio(), p.GridStepBeats())
	}
	def, err := SetPattern([]byte(partsBase), "song", p)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadBytes(def)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := cfg.PatternOf("song", "groove")
	if got.OffsetSteps != -2.5 || got.OffsetMS != 12 || got.TempoRatio != 1.5 {
		t.Errorf("read back: %+v", got)
	}
	// unset they stay out of the file
	def, _ = SetPattern([]byte(partsBase), "song", backbeat())
	if strings.Contains(string(def), "offset") || strings.Contains(string(def), "tempo_ratio") {
		t.Errorf("the defaults are written:\n%s", def)
	}
}
