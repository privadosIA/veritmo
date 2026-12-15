package clipproject

import (
	"strings"
	"testing"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
)

func castDirection(m chop.Manifest) director.Direction {
	d := director.Direction{Treatment: &director.Treatment{Cast: []director.CastMember{
		{Name: "Evan", Description: "a tall man in a blue coat", Reference: "evan.png", ReferenceSource: director.ReferenceGenerated},
		{Name: "Mara", Description: "a woman in a red jacket", Reference: "mara.png", Singer: true}}, CastApproved: true}}
	for _, p := range m.Pieces {
		pr := director.Prompts{ImagePrompt: "Evan walks across a bridge at dusk, wide shot", VideoPrompt: "he walks", By: director.ByDirector}
		switch p.N {
		case 2:
			pr.ImagePrompt = "an empty bridge at dusk" // nobody of the cast
		case 3:
			pr.ImagePrompt, pr.Cast, pr.SingerOnCamera = "a close shot of her face", []string{"Mara"}, true
		}
		d.Set(p.FromSample, p.ToSample, pr)
	}
	return d
}

var castRetouch = &config.Retouch{ModelSet: config.ModelSet{DiffusionModel: "k.gguf", VAE: "ae.safetensors", ClipL: "c.safetensors", T5XXL: "t.safetensors"}}

// With continuity cast the first picture of a shot that shows a member is that member's reference redrawn: the scene takes the reference as `retouch` and the
// shot's prompt as an instruction; a shot that shows nobody is drawn as before, and the clips that go on from the first keep going on from it.
func TestCastShotsStartFromTheReferenceOfWhoTheyShow(t *testing.T) {
	m := manifest(150, 50, 50) // 6 s (cut in several clips with LTX), 2 s, 2 s
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.Direction = castDirection(m)
		in.CastFiles = map[string]string{"Evan": "cast-evan.png", "Mara": "cast-mara.png"}
		in.Retouch = castRetouch
	})
	first := scene(o, "p001a")
	if first.Retouch != "cast-evan.png" || !strings.Contains(first.Prompt, "Evan walks across a bridge at dusk") || !strings.HasPrefix(first.Prompt, "Redraw this person, Evan") {
		t.Errorf("the first clip of piece 1 must redraw Evan's reference with the shot as instruction: %+v", first)
	}
	if next := scene(o, "p001b"); next.Retouch != "" || next.DependsOn != "p001a" {
		t.Errorf("the clips that go on from the first draw nothing: %+v", next)
	}
	if two := scene(o, "p002"); two.Retouch != "" || two.Prompt != "an empty bridge at dusk" {
		t.Errorf("a shot of nobody is drawn as before: %+v", two)
	}
	if three := scene(o, "p003"); three.Retouch != "cast-mara.png" {
		t.Errorf("a shot of the singer redraws her reference: %+v", three)
	}
	if r := o.Config.Defaults.Retouch; r == nil || r.ModelSet != castRetouch.ModelSet || r.Resolution != "" && r.Resolution != RetouchResolution(o.Config.Defaults.Resolution) {
		t.Errorf("the project must carry the editing model: %+v", r)
	}
	if o.Pieces[0].Cast != "Evan" || o.Pieces[1].Cast != "" || o.Pieces[2].Cast != "Mara" {
		t.Errorf("the pieces say whose reference they redraw: %+v", o.Pieces)
	}
	if err := o.Config.Validate(); err != nil && strings.Contains(err.Error(), "retouch") && !strings.Contains(err.Error(), "not found") && !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("the project's retouch is not valid: %v", err)
	}
}

func TestContinuityLookDrawsNothingFromTheCast(t *testing.T) {
	m := manifest(150)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m) })
	for _, s := range o.Config.Scenes {
		if s.Retouch != "" {
			t.Errorf("scene %s retouches without continuity cast", s.ID)
		}
	}
	if o.Config.Defaults.Retouch != nil {
		t.Error("no editing model without continuity cast")
	}
}

func TestCastWithoutAnEditingModelIsRefused(t *testing.T) {
	m := manifest(150)
	in := Input{Base: base(config.Animate{Engine: config.EngineLTX, Frames: 49}), Song: "song.mp3", Manifest: m, Direction: castDirection(m), CastFiles: map[string]string{"Evan": "cast-evan.png"}}
	if _, err := Build(in); err == nil || !strings.Contains(err.Error(), "editing model") {
		t.Fatalf("err = %v", err)
	}
}

// The editing model draws larger than the video (it keeps a face better): the same shape, long side 1024, sides multiples of 16; a video that large already
// is drawn at its own size.
func TestRetouchResolutionIsTheVideoShapeWithALongSideOf1024(t *testing.T) {
	for video, want := range map[string]string{"768x416": "1024x560", "640x360": "1024x576", "832x480": "1024x592", "1280x720": "", "1024x576": "", "": "", "x": ""} {
		if got := RetouchResolution(video); got != want {
			t.Errorf("RetouchResolution(%q) = %q, want %q", video, got, want)
		}
	}
	m := manifest(50)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.Direction = castDirection(m)
		in.CastFiles = map[string]string{"Evan": "cast-evan.png"}
		in.Retouch = castRetouch
	})
	if r := o.Config.Defaults.Retouch; r == nil || r.Resolution != RetouchResolution(o.Config.Defaults.Resolution) {
		t.Errorf("the project's retouch carries the larger size: %+v", r)
	}
	if castRetouch.Resolution != "" {
		t.Error("the caller's own settings are not changed")
	}
}

var ideogramRetouch = &config.Retouch{ModelSet: config.ModelSet{Ideogram: true, DiffusionModel: "i.gguf", LLM: "q.gguf", VAE: "ae.safetensors"}}

// duoDirection has the first piece show two members, the second four, the third nobody.
func duoDirection(m chop.Manifest, names ...string) (director.Direction, map[string]string) {
	tr := &director.Treatment{CastApproved: true}
	files := map[string]string{}
	looks := []string{"a tall man in a blue coat", "a woman in a red jacket", "an old man with a grey beard", "a girl in a yellow dress", "a boy with a drum"}
	for i, n := range []string{"Evan", "Mara", "Tomas", "Lia", "Pau"} {
		tr.Cast = append(tr.Cast, director.CastMember{Name: n, Description: looks[i], Reference: strings.ToLower(n) + ".png"})
		files[n] = "cast-" + strings.ToLower(n) + ".png"
	}
	d := director.Direction{Treatment: tr}
	for _, p := range m.Pieces {
		pr := director.Prompts{ImagePrompt: "everybody on a bridge at dusk, wide shot", VideoPrompt: "they walk", By: director.ByDirector}
		if p.N == 1 {
			pr.Cast = names
		}
		d.Set(p.FromSample, p.ToSample, pr)
	}
	return d, files
}

// With the Ideogram editing model a shot that shows several members redraws all of them: the first reference is `retouch`, the rest `retouch_refs`, and the
// instruction names each one by the position of their picture and by their look.
func TestIdeogramRetouchGivesTheShotEveryMemberItShows(t *testing.T) {
	m := manifest(150, 50)
	d, files := duoDirection(m, "Evan", "Mara")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction, in.CastFiles, in.Retouch = d, files, ideogramRetouch })
	first := scene(o, "p001a")
	if first.Retouch != "cast-evan.png" || len(first.RetouchRefs) != 1 || first.RetouchRefs[0] != "cast-mara.png" {
		t.Fatalf("Evan is the retouch picture and Mara follows: %+v", first)
	}
	for _, want := range []string{"the first image is Evan (a tall man in a blue coat)", "the second image is Mara (a woman in a red jacket)", "everybody on a bridge at dusk"} {
		if !strings.Contains(first.Prompt, want) {
			t.Errorf("no %q in %q", want, first.Prompt)
		}
	}
	if o.Pieces[0].Cast != "Evan, Mara" {
		t.Errorf("the piece says whose references it redraws: %q", o.Pieces[0].Cast)
	}
	for _, w := range o.Warnings {
		if strings.Contains(w, "left out") {
			t.Errorf("nobody is left out: %s", w)
		}
	}
}

func TestIdeogramRetouchTakesFourMembersAndSaysWhoIsLeftOut(t *testing.T) {
	m := manifest(150, 50)
	d, files := duoDirection(m, "Evan", "Mara", "Tomas", "Lia", "Pau")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction, in.CastFiles, in.Retouch = d, files, ideogramRetouch })
	first := scene(o, "p001a")
	if len(first.RetouchRefs) != config.MaxRetouchRefs || o.Pieces[0].Cast != "Evan, Mara, Tomas, Lia" {
		t.Errorf("four references at most: %+v cast %q", first.RetouchRefs, o.Pieces[0].Cast)
	}
	if !strings.Contains(strings.Join(o.Warnings, "|"), "Pau is left out") {
		t.Errorf("warnings = %v", o.Warnings)
	}
}

// Without Ideogram (FLUX.1 Kontext and Qwen-Image-Edit edit one picture) the shot keeps the first member and says who was left out.
func TestAnEditingModelOfOnePictureRedrawsTheFirstMemberAndWarnsAboutTheRest(t *testing.T) {
	m := manifest(150, 50)
	d, files := duoDirection(m, "Evan", "Mara")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction, in.CastFiles, in.Retouch = d, files, castRetouch })
	first := scene(o, "p001a")
	if first.Retouch != "cast-evan.png" || len(first.RetouchRefs) != 0 || !strings.HasPrefix(first.Prompt, "Redraw this person, Evan") {
		t.Errorf("one reference, as before: %+v", first)
	}
	if o.Pieces[0].Cast != "Evan" {
		t.Errorf("cast = %q", o.Pieces[0].Cast)
	}
	w := strings.Join(o.Warnings, "|")
	if !strings.Contains(w, "piece 1 shows Evan, Mara") || !strings.Contains(w, "Mara is left out") || !strings.Contains(w, "Ideogram") {
		t.Errorf("the warning names the piece, who was left out and the engine that would take them: %v", o.Warnings)
	}
}

func TestIdeogramRetouchDoesNotRefreshAChainAndSaysSo(t *testing.T) {
	m := manifest(150, 50)
	d, files := duoDirection(m, "Evan")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.Direction, in.CastFiles, in.Retouch, in.Continuous = d, files, ideogramRetouch, true
	})
	for _, s := range o.Config.Scenes {
		if s.Refresh != "" {
			t.Errorf("scene %s is refreshed, which is not offered with Ideogram", s.ID)
		}
	}
	if !strings.Contains(strings.Join(o.Warnings, "|"), "not refreshed") {
		t.Errorf("warnings = %v", o.Warnings)
	}
}

// The instruction names the person with what the cast says they look like, and every piece redraws its member with the same seed (the first picture of each
// piece), not the seed of the piece.
func TestTheRetouchNamesTheLookAndSharesTheSeedOfTheMember(t *testing.T) {
	m := manifest(50, 50) // two pieces, both with Evan
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.Direction = castDirection(m)
		in.CastFiles = map[string]string{"Evan": "cast-evan.png", "Mara": "cast-mara.png"}
		in.Retouch = castRetouch
	})
	a, b := scene(o, "p001"), scene(o, "p002")
	_ = b
	if !strings.HasPrefix(a.Prompt, "Redraw this person, Evan (a tall man in a blue coat), in this scene") {
		t.Errorf("the instruction must carry the look: %q", a.Prompt)
	}
	if a.Seed == nil || *a.Seed != memberSeed("Evan") || memberSeed("Evan") == memberSeed("Mara") {
		t.Errorf("seed = %v, want the one of Evan (%d), different from Mara's (%d)", a.Seed, memberSeed("Evan"), memberSeed("Mara"))
	}
	two := manifest(50, 50, 50)
	d := castDirection(two)
	o = build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, two, func(in *Input) {
		in.Direction, in.CastFiles, in.Retouch = d, map[string]string{"Evan": "cast-evan.png", "Mara": "cast-mara.png"}, castRetouch
	})
	if p1, p3 := scene(o, "p001"), scene(o, "p003"); p1.Seed == nil || *p1.Seed != memberSeed("Evan") || p3.Seed == nil || *p3.Seed != memberSeed("Mara") {
		t.Errorf("each piece redraws its member with the member's seed: %v %v", p1.Seed, p3.Seed)
	}
}
