package story

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"veritmo/internal/music/clipproject"
	"veritmo/internal/project/config"
	"veritmo/internal/project/importer"
	"veritmo/internal/project/importer/shotprompt"
)

func ownerPrompt(t *testing.T) *shotprompt.Prompt {
	t.Helper()
	raw, err := os.ReadFile("../project/importer/shotprompt/testdata/owner.es.txt")
	if err != nil {
		t.Fatal(err)
	}
	p, err := shotprompt.Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// takeProject is what the import's preview makes of a draft: the dataset read by the mapping, and the editing model the server fills in for the entries that
// edit a picture.
func takeProject(t *testing.T, d ShotDraft) *importer.Result {
	t.Helper()
	raw, err := json.Marshal(d.Entries)
	if err != nil {
		t.Fatal(err)
	}
	entries, rej, err := importer.LoadBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	res, err := importer.Map(entries, rej, importer.Options{Project: "casting", SilenceSeconds: 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rejected != 0 {
		t.Fatalf("the draft is not read back:\n%s", res.Report())
	}
	for _, sc := range res.Config.Scenes {
		if sc.Retouch != "" || sc.Refresh != "" {
			rt := &config.Retouch{ModelSet: config.ModelSet{Edit: true}}
			if sc.Retouch != "" {
				rt.Resolution = clipproject.RetouchResolution(res.Config.Defaults.Resolution)
			}
			res.Config.Defaults.Retouch = rt
			break
		}
	}
	return res
}

func owner(t *testing.T, o ShotOptions) ShotDraft {
	t.Helper()
	d, err := BuildShot(ownerPrompt(t), o)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var withPicture = ShotOptions{Base: config.Config{Project: "casting"}, SubjectImage: "subject.png", HasRetouch: true}

func TestBuildShot_OwnerCastingTest(t *testing.T) {
	p := ownerPrompt(t)
	o := withPicture
	o.Continuity = ContinuityChain
	draft := owner(t, o)
	if len(draft.Blocking) != 0 {
		t.Fatalf("blocking: %v", draft.Blocking)
	}
	// four blocks of 7.5 s, each cut in two clips of at most 5.04 s
	if n := len(draft.Clips); n != 8 || len(draft.Entries) != 8 {
		t.Fatalf("clips = %d, entries = %d, want 8: %+v", n, len(draft.Entries), draft.Clips)
	}
	res := takeProject(t, draft)
	a := res.Config.Defaults.Animate
	if a == nil || !a.IsLTX() || !a.ModelAudio || !a.ModelAudioSpeech {
		t.Fatalf("the model must speak with LTX 2.3: %+v", a)
	}
	for i, sc := range res.Config.Scenes {
		if sc.Animation == nil || sc.Animation.Frames > 121 {
			t.Errorf("%s: frames %+v", sc.ID, sc.Animation)
		}
		if i == 0 {
			if sc.Image != "subject.png" || sc.DependsOn != "" {
				t.Errorf("first scene: %+v", sc)
			}
			continue
		}
		if sc.DependsOn != res.Config.Scenes[i-1].ID || sc.Refresh != "subject.png" || sc.Image != "" {
			t.Errorf("%s does not chain from the one before: %+v", sc.ID, sc)
		}
		if len(sc.OffscreenLines) != 0 {
			t.Errorf("%s: no off-screen lines by default", sc.ID)
		}
	}
	// no line crosses a join: every line is whole inside the clip that holds it
	for _, b := range p.Blocks {
		for _, e := range b.Events {
			if e.Kind == shotprompt.Action {
				continue
			}
			end := e.At + spokenSeconds(e.Text)
			var held bool
			for _, c := range draft.Clips {
				if e.At >= c.Start-1e-9 && end <= c.End+1e-9 {
					held = true
				}
			}
			if !held {
				t.Errorf("the line %q at %.1f s (to %.1f) is cut by a join: %+v", e.Text, e.At, end, draft.Clips)
			}
		}
	}
	if n := res.Config.Defaults.NegativePrompt; !strings.Contains(n, "mover la cámara") || strings.Contains(n, "NO mover") {
		t.Errorf("negative prompt: %q", n)
	}
	if res.Config.BGM != nil {
		t.Error("no music")
	}
	first := res.Config.Scenes[0].MotionPrompt
	if !strings.Contains(first, `says: "Primera emoción: orgullo"`) {
		t.Errorf("the off-screen line is not in the prompt: %s", first)
	}
	var all []string
	for _, s := range res.Config.Scenes {
		all = append(all, s.MotionPrompt)
	}
	if !strings.Contains(strings.Join(all, "|"), "It was you.") {
		t.Errorf("the acting rule's line is not used: %v", all)
	}
	if d := res.Config.Defaults; d.Resolution != "768x416" || d.FPS != 24 {
		t.Errorf("resolution %q, fps %d: the engine's own (768x416 at 24) were expected", d.Resolution, d.FPS)
	}
}

func TestBuildShot_AnEntryIsWrittenInTheLinesOfTheImport(t *testing.T) {
	draft := owner(t, withPicture)
	e := draft.Entries[0]
	if e[0] != "s01" || !strings.HasPrefix(e[1], "Block 1") {
		t.Errorf("id and title: %q %q", e[0], e[1])
	}
	for _, want := range []string{"\nDuration: 4.04\n", "\nSeed: 4242\n", "\nNegative: ", "\nSpeech: model in English\n", "\nEdit from: subject.png\n", "\nEnds on: s02\n", "\nMotion: Primer plano fijo",
		"\nOffscreen at 0 (radio, male): \"Primera emoción: orgullo\"", "\nAction at "} {
		if !strings.Contains(e[3], want) {
			t.Errorf("the entry lacks %q:\n%s", want, e[3])
		}
	}
	if strings.Contains(draft.Entries[len(draft.Entries)-1][3], "Ends on") {
		t.Error("the last clip ends free")
	}
}

func TestBuildShot_SeparateOffscreenLines(t *testing.T) {
	o := withPicture
	o.Offscreen, o.OffscreenVoice = "separate", "chatbox:director"
	res := takeProject(t, owner(t, o))
	var with int
	for _, sc := range res.Config.Scenes {
		for _, l := range sc.OffscreenLines {
			with++
			if l.Effect != "radio" || l.Voice != "chatbox:director" {
				t.Errorf("%s: %+v", sc.ID, l)
			}
			if strings.Contains(sc.MotionPrompt, l.Text) {
				t.Errorf("%s: the off-screen line is in the model's prompt too", sc.ID)
			}
		}
	}
	if with != 4 {
		t.Errorf("off-screen lines = %d, want 4", with)
	}
}

func TestBuildShot_LineLongerThanAClipBlocks(t *testing.T) {
	long := strings.Repeat("palabra ", 20)
	p := &shotprompt.Prompt{Duration: 10, Blocks: []shotprompt.Block{{Start: 0, End: 10, Events: []shotprompt.Event{{At: 0.5, Kind: shotprompt.SubjectSpeech, Text: long}}}}}
	draft, err := BuildShot(p, ShotOptions{Base: config.Config{Project: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(draft.Blocking) != 1 || !strings.Contains(draft.Blocking[0], "no clip holds more") {
		t.Errorf("blocking = %v", draft.Blocking)
	}
	if len(draft.Entries) == 0 {
		t.Error("the entries still come, so they can be fixed in the dataset")
	}
}

func TestBuildShot_NoSubjectPictureWarns(t *testing.T) {
	draft := owner(t, ShotOptions{Base: config.Config{Project: "casting"}})
	found := false
	for _, w := range draft.Warnings {
		if strings.Contains(w, "no picture of the subject") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings: %v", draft.Warnings)
	}
}

func TestBuildShot_OnlyLTXSpeaks(t *testing.T) {
	_, err := BuildShot(ownerPrompt(t), ShotOptions{Base: config.Config{Defaults: config.Defaults{Animate: &config.Animate{Engine: config.EngineMiniMaxH3}}}})
	if err == nil {
		t.Fatal("MiniMax must be refused")
	}
}

func TestBuildShot_KeyframesAreTheDefault(t *testing.T) {
	res := takeProject(t, owner(t, withPicture))
	sc := res.Config.Scenes
	if len(sc) != 8 {
		t.Fatalf("scenes = %d", len(sc))
	}
	for i, s := range sc {
		if s.Retouch != "subject.png" || s.Image != "" || s.DependsOn != "" || s.Refresh != "" || s.EndImage != "" {
			t.Errorf("%s: a keyframe is the subject redrawn, with no chain and no refresh: %+v", s.ID, s)
		}
		if s.Seed == nil || *s.Seed != shotKeyframeSeed || s.Prompt != oneLineText(keyframeInstruction(ownerPrompt(t))) {
			t.Errorf("%s: one seed and one instruction for all", s.ID)
		}
		want := ""
		if i+1 < len(sc) {
			want = sc[i+1].ID
		}
		if s.EndFrom != want {
			t.Errorf("%s ends on %q, want %q (the last clip ends free)", s.ID, s.EndFrom, want)
		}
	}
	if r := res.Config.Defaults.Retouch; r == nil || r.Resolution != "1024x560" {
		t.Errorf("the editing model draws at 1024x560 for a 768x416 video: %+v", r)
	}
	for _, w := range owner(t, withPicture).Warnings {
		if strings.Contains(w, "drift") || strings.Contains(w, "chained") {
			t.Errorf("keyframes have nothing to warn of: %s", w)
		}
	}
}

func TestBuildShot_KeyframesFallBackToTheChainWithAWarning(t *testing.T) {
	for name, o := range map[string]ShotOptions{
		"no editing model": {Base: config.Config{Project: "x"}, SubjectImage: "subject.png"},
		"no picture":       {Base: config.Config{Project: "x"}, HasRetouch: true},
	} {
		draft := owner(t, o)
		res := takeProject(t, draft)
		if res.Config.Scenes[1].DependsOn != "s01" || res.Config.Scenes[0].EndFrom != "" || res.Config.Scenes[0].Retouch != "" {
			t.Errorf("%s: the clips are chained from the last frame: %+v", name, res.Config.Scenes[1])
		}
		if !strings.Contains(strings.Join(draft.Warnings, "|"), "keyframes need the picture of the subject and an editing model") {
			t.Errorf("%s: %v", name, draft.Warnings)
		}
	}
}

func TestBuildShot_ContinuityIsChecked(t *testing.T) {
	if _, err := BuildShot(ownerPrompt(t), ShotOptions{Base: config.Config{Project: "x"}, Continuity: "zigzag"}); err == nil {
		t.Fatal("an unknown continuity must be refused")
	}
	// asking for the chain on purpose is not a fallback: no warning about keyframes
	o := withPicture
	o.Continuity = ContinuityChain
	if w := strings.Join(owner(t, o).Warnings, "|"); strings.Contains(w, "keyframes need") {
		t.Errorf("%v", w)
	}
}

func TestKeyframeInstructionCarriesTheFramingOfTheTake(t *testing.T) {
	got := keyframeInstruction(ownerPrompt(t))
	for _, want := range []string{"Keep exactly the same face", "Primer plano fijo, solo el rostro", "Una sola luz principal"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in the instruction: %s", want, got)
		}
	}
	if got := keyframeInstruction(&shotprompt.Prompt{}); !strings.Contains(got, "neutral expression") || strings.Contains(got, ":  ") {
		t.Errorf("without a framing: %q", got)
	}
}

// The proof of the split (design D3): the owner's prompt, converted to a dataset and read by the import, is the project that BuildShot used to write directly.
// The goldens are what it wrote (testdata/owner.*.config.yaml), for the keyframes of casting-keyframes, the chain of casting-prueba and the off-screen voices
// mixed over the clip.
func TestTheDatasetOfTheOwnersPromptGivesTheProjectsOfBefore(t *testing.T) {
	for name, o := range map[string]ShotOptions{
		"keyframes": {Continuity: ContinuityKeyframes},
		"chain":     {Continuity: ContinuityChain},
		"separate":  {Continuity: ContinuityKeyframes, Offscreen: "separate", OffscreenVoice: "chatbox:radio"},
	} {
		t.Run(name, func(t *testing.T) {
			o.Base, o.SubjectImage, o.HasRetouch = config.Config{Project: "casting"}, "subject.png", true
			res := takeProject(t, owner(t, o))

			var want, got goldenProject
			raw, err := os.ReadFile("testdata/owner." + name + ".config.yaml")
			if err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal(raw, &want); err != nil {
				t.Fatal(err)
			}
			// the project as the import writes it, read back as a file is
			if err := yaml.Unmarshal(res.EmitYAML(), &got); err != nil {
				t.Fatalf("%v\n%s", err, res.EmitYAML())
			}
			// the engine is written as a commented example, which the preview of the server replaces with the engine of the machine: what the take decides of it
			// is in the mapping
			if a := res.Config.Defaults.Animate; a != nil {
				got.Defaults.Animate = &struct {
					Engine           string `yaml:"engine"`
					ModelAudio       bool   `yaml:"model_audio"`
					ModelAudioSpeech bool   `yaml:"model_audio_speech"`
				}{a.Engine, a.ModelAudio, a.ModelAudioSpeech}
			}
			want.normalise()
			got.normalise()
			if len(got.Scenes) != len(want.Scenes) {
				t.Fatalf("scenes = %d, want %d", len(got.Scenes), len(want.Scenes))
			}
			for i := range want.Scenes {
				a, _ := yaml.Marshal(want.Scenes[i])
				b, _ := yaml.Marshal(got.Scenes[i])
				if string(a) != string(b) {
					t.Errorf("scene %s differs:\n--- before\n%s\n--- now\n%s", want.Scenes[i].ID, a, b)
				}
			}
			a, _ := yaml.Marshal(want.Defaults)
			b, _ := yaml.Marshal(got.Defaults)
			if string(a) != string(b) {
				t.Errorf("defaults differ:\n--- before\n%s\n--- now\n%s", a, b)
			}
		})
	}
}

// goldenProject is what the equivalence compares of a project: its scenes and the defaults a take decides.
type goldenProject struct {
	Defaults struct {
		Resolution     string          `yaml:"resolution"`
		FPS            int             `yaml:"fps"`
		NegativePrompt string          `yaml:"negative_prompt"`
		Retouch        *config.Retouch `yaml:"retouch"`
		Animate        *struct {
			Engine           string `yaml:"engine"`
			ModelAudio       bool   `yaml:"model_audio"`
			ModelAudioSpeech bool   `yaml:"model_audio_speech"`
		} `yaml:"animate"`
	} `yaml:"defaults"`
	Scenes []config.Scene `yaml:"scenes"`
}

// normalise drops what the two writers say differently without meaning it: a speed of 1 and the empty fields of the old marshaller.
func (g *goldenProject) normalise() {
	for i := range g.Scenes {
		s := &g.Scenes[i]
		if s.Speed == 1 {
			s.Speed = 0
		}
		s.NegativePrompt = "" // the defaults carry it
	}
}

func TestBuildShot_ABlankSubjectNeedsFillingOrAPicture(t *testing.T) {
	p := ownerPrompt(t)
	p.Subject, p.SubjectBlank = "", true
	if _, err := BuildShot(p, ShotOptions{Base: config.Config{}}); err == nil || !strings.Contains(err.Error(), "the subject is blank") {
		t.Fatalf("a blank subject is not converted: %v", err)
	}
	if d := owner(t, ShotOptions{SubjectImage: "her.png"}); len(d.Entries) == 0 {
		t.Fatal("the fixture converts")
	}
}
