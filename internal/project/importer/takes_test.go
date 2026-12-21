package importer

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"veritmo/internal/project/config"
)

func mapTake(t *testing.T, opts Options, entries ...Entry) *Result {
	t.Helper()
	if opts.Project == "" {
		opts.Project = "take"
	}
	opts.SilenceSeconds = 2
	res, err := Map(entries, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func rejectedWith(t *testing.T, res *Result, id, want string) {
	t.Helper()
	for _, r := range res.Reports {
		if r.ID == id {
			if !strings.Contains(r.Rejected, want) {
				t.Errorf("%s was rejected with %q, want it to say %q", id, r.Rejected, want)
			}
			return
		}
	}
	t.Errorf("no report for %s: %s", id, res.Report())
}

func TestTakeDurationIsWholeFramesOfTheEngine(t *testing.T) {
	ltx := &config.Animate{Engine: config.EngineLTX}
	res := mapTake(t, Options{Animate: ltx}, Entry{ID: "a", FullPrompt: "a face\nDuration: 4.5\nMotion: she looks up"})
	sc := res.Config.Scenes[0]
	// 4.5 s at 24 fps = 108 frames; LTX takes 8k+1, so 113
	if sc.Animation == nil || sc.Animation.Frames != 113 || sc.SilenceSeconds == nil || *sc.SilenceSeconds != 113.0/24 {
		t.Fatalf("scene = %+v animation %+v", sc, sc.Animation)
	}
	// the length a clip reports (frames over the rate, two decimals) gives the same frames back
	res = mapTake(t, Options{Animate: ltx}, Entry{ID: "a", FullPrompt: "a face\nDuration: 4.71\nMotion: she looks up"})
	if f := res.Config.Scenes[0].Animation.Frames; f != 113 {
		t.Errorf("4.71 s gave %d frames, want 113", f)
	}
	res = mapTake(t, Options{Animate: ltx}, Entry{ID: "a", FullPrompt: "a face\nDuration: 5.04\nMotion: she looks up"})
	if f := res.Config.Scenes[0].Animation.Frames; f != 121 {
		t.Errorf("5.04 s gave %d frames, want 121", f)
	}
}

func TestTakeDurationOverTheMeasuredClipIsRefused(t *testing.T) {
	res := mapTake(t, Options{Animate: &config.Animate{Engine: config.EngineLTX}}, Entry{ID: "long", FullPrompt: "a face\nDuration: 6\nMotion: x"})
	if res.Imported != 0 {
		t.Fatalf("imported %d", res.Imported)
	}
	rejectedWith(t, res, "long", "longer than the 5.04 s")
}

func TestTakeDurationOfAStillIsItsSilence(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "a", FullPrompt: "a face\nDuration: 3.5"})
	sc := res.Config.Scenes[0]
	if sc.SilenceSeconds == nil || *sc.SilenceSeconds != 3.5 || sc.Animate || sc.Animation != nil {
		t.Errorf("scene = %+v", sc)
	}
}

func TestTakeDurationIsBadWhenNotANumber(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "a", FullPrompt: "a face\nDuration: soon"})
	rejectedWith(t, res, "a", "Duration")
}

func TestTakeKeyframes(t *testing.T) {
	res := mapTake(t, Options{Animate: &config.Animate{Engine: config.EngineLTX}},
		Entry{ID: "s01", FullPrompt: "redraw\nEdit from: subject.png\nEnds on: s02\nSeed: 4242\nMotion: m1\nDuration: 4"},
		Entry{ID: "s02", FullPrompt: "redraw\nEdit from: subject.png\nSeed: 4242\nMotion: m2\nDuration: 4"})
	if res.Imported != 2 {
		t.Fatal(res.Report())
	}
	a, b := res.Config.Scenes[0], res.Config.Scenes[1]
	if a.Retouch != "subject.png" || a.EndFrom != "s02" || a.DependsOn != "" || b.Retouch != "subject.png" || b.EndFrom != "" {
		t.Errorf("a = %+v\nb = %+v", a, b)
	}
	if err := res.Validate(); err != nil {
		t.Errorf("the take does not pass the checks: %v", err)
	}
}

func TestTakeChain(t *testing.T) {
	res := mapTake(t, Options{Animate: &config.Animate{Engine: config.EngineLTX}},
		Entry{ID: "s01", FullPrompt: "a woman\nImage: subject.png\nMotion: m1\nDuration: 4"},
		Entry{ID: "s02", FullPrompt: "a woman\nAfter: s01\nRefresh: subject.png\nMotion: m2\nDuration: 4"})
	if res.Imported != 2 {
		t.Fatal(res.Report())
	}
	a, b := res.Config.Scenes[0], res.Config.Scenes[1]
	if a.Image != "subject.png" || b.DependsOn != "s01" || b.Refresh != "subject.png" || b.Image != "" {
		t.Errorf("a = %+v\nb = %+v", a, b)
	}
	if err := res.Validate(); err != nil {
		t.Errorf("the chain does not pass the checks: %v", err)
	}
}

func TestTakeRefusals(t *testing.T) {
	cases := []struct {
		name, want string
		entries    []Entry
	}{
		{"image and edit", "Image and Edit from", []Entry{{ID: "a", FullPrompt: "x\nImage: a.png\nEdit from: a.png\nMotion: m"}}},
		{"after and ends", "After and Ends on", []Entry{{ID: "a", FullPrompt: "x\nMotion: m"}, {ID: "b", FullPrompt: "x\nAfter: a\nEnds on: c\nMotion: m"}, {ID: "c", FullPrompt: "x"}}},
		{"refresh alone", "needs After", []Entry{{ID: "a", FullPrompt: "x\nRefresh: a.png\nMotion: m"}}},
		{"after with a picture", "cannot have Image or Edit from", []Entry{{ID: "a", FullPrompt: "x\nMotion: m"}, {ID: "b", FullPrompt: "x\nAfter: a\nImage: a.png\nMotion: m"}}},
		{"after unknown", "is not an entry", []Entry{{ID: "a", FullPrompt: "x\nAfter: nope\nMotion: m"}}},
		{"after later", "before this one", []Entry{{ID: "a", FullPrompt: "x\nAfter: b\nMotion: m"}, {ID: "b", FullPrompt: "x\nMotion: m"}}},
		{"ends on unknown", "is not an entry", []Entry{{ID: "a", FullPrompt: "x\nEnds on: nope\nMotion: m"}}},
		{"ends on earlier", "after this one", []Entry{{ID: "a", FullPrompt: "x\nMotion: m"}, {ID: "b", FullPrompt: "x\nEnds on: a\nMotion: m"}}},
		{"ends on a picture of its own", "draws its own picture", []Entry{{ID: "a", FullPrompt: "x\nEnds on: b\nMotion: m"}, {ID: "b", FullPrompt: "x\nImage: b.png"}}},
		{"after without motion", "needs a Motion line", []Entry{{ID: "a", FullPrompt: "x\nMotion: m"}, {ID: "b", FullPrompt: "x\nAfter: a"}}},
		{"edit from a scene", "must be the name of a .png", []Entry{{ID: "a", FullPrompt: "x\nEdit from: s01\nMotion: m"}}},
		{"image a path", "not a path", []Entry{{ID: "a", FullPrompt: "x\nImage: ../a.png"}}},
		{"speech not model", "must be \"model\"", []Entry{{ID: "a", FullPrompt: "x\nSpeech: piper"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := mapTake(t, Options{}, c.entries...)
			bad := ""
			for _, r := range res.Reports {
				if r.Rejected != "" {
					bad = r.ID
				}
			}
			if bad == "" {
				t.Fatalf("nothing was rejected: %s", res.Report())
			}
			rejectedWith(t, res, bad, c.want)
		})
	}
}

func TestTakeSpeechIsOnEveryEntryOrNone(t *testing.T) {
	_, err := Map([]Entry{
		{ID: "a", FullPrompt: "x\nSpeech: model\nMotion: m"},
		{ID: "b", FullPrompt: "x\nMotion: m"},
		{ID: "c", FullPrompt: "x\nMotion: m"},
	}, nil, Options{Project: "p", SilenceSeconds: 2})
	if err == nil || !strings.Contains(err.Error(), "b, c") || !strings.Contains(err.Error(), "a") {
		t.Fatalf("err = %v, want one that names the entries of both sides", err)
	}
}

func TestTakeSpeechByTheModelWritesTheLinesInOrder(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "s01", FullPrompt: strings.Join([]string{
		"redraw",
		"Speech: model in English",
		"Duration: 4",
		"Motion: Primer plano fijo",
		`Offscreen at 0.0 (radio, male): "Pride."`,
		`Dialogue (The woman) at 2.0: "It was you."`,
		`Action at 1.0: she frowns.`,
	}, "\n")})
	if res.Imported != 1 {
		t.Fatal(res.Report())
	}
	a := res.Config.Defaults.Animate
	if a == nil || !a.IsLTX() || !a.ModelAudio || !a.ModelAudioSpeech {
		t.Errorf("defaults.animate = %+v", a)
	}
	if res.Config.Defaults.Resolution == "" || res.Config.Defaults.FPS != 24 {
		t.Errorf("defaults = %+v", res.Config.Defaults)
	}
	want := `Primer plano fijo. An off-screen male voice through a small studio speaker, low-fidelity radio texture says: "Pride.". Then she frowns. Then The woman says clearly, in English: "It was you.". ` + takeSteadyFace
	if got := res.Config.Scenes[0].MotionPrompt; got != want {
		t.Errorf("motion prompt =\n%s\nwant\n%s", got, want)
	}
}

func TestTakeAnOffscreenVoiceOfItsOwnIsMixedOverTheClip(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "s01", FullPrompt: strings.Join([]string{
		"redraw", "Speech: model", "Duration: 4", "Motion: still",
		`Offscreen at 0.5 (radio, voice chatbox:radio): "Pride."`,
	}, "\n")})
	sc := res.Config.Scenes[0]
	if len(sc.OffscreenLines) != 1 || sc.OffscreenLines[0] != (config.OffscreenLine{Text: "Pride.", Voice: "chatbox:radio", At: 0.5, Effect: "radio"}) {
		t.Fatalf("offscreen lines = %+v", sc.OffscreenLines)
	}
	if strings.Contains(sc.MotionPrompt, "Pride") {
		t.Errorf("a line of its own voice is not in the movement prompt: %s", sc.MotionPrompt)
	}
	if err := res.Validate(); err != nil {
		t.Errorf("%v", err)
	}
}

func TestTakeAnOffscreenVoiceOfItsOwnNeedsTheSpeech(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "a", FullPrompt: "x\nMotion: m\n" + `Offscreen at 0 (voice chatbox:x): "Hi."`})
	rejectedWith(t, res, "a", "needs Speech: model")
}

func TestTakeTimedDialogueWithoutTheSpeechIsNarrated(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "a", FullPrompt: "x\n" + `Dialogue (Marta) at 1.2: "One."` + "\n" + `Dialogue (Marta) at 3: "Two."`})
	sc := res.Config.Scenes[0]
	if sc.TTSText != "One. Two." || sc.SilenceSeconds != nil {
		t.Errorf("scene = %+v", sc)
	}
	if !strings.Contains(res.Report(), "the times of the Dialogue lines") {
		t.Errorf("the report does not say the times were ignored:\n%s", res.Report())
	}
}

func TestTakeTimedLineErrors(t *testing.T) {
	for _, line := range []string{
		`Dialogue (Marta) at 1: not quoted`,
		`Offscreen at 1 (loud): "x"`,
		`Action at 1 (radio): x`,
		`Dialogue at 1: ""`,
	} {
		res := mapTake(t, Options{}, Entry{ID: "a", FullPrompt: "x\nMotion: m\n" + line})
		if res.Imported != 0 || res.Rejected != 1 {
			t.Errorf("%q: imported %d rejected %d\n%s", line, res.Imported, res.Rejected, res.Report())
		}
	}
}

func TestTakeLinesAreNotReadByTheGraphics(t *testing.T) {
	res, err := MapMotion([]Entry{{ID: "a", FullPrompt: "a spinning logo\nImage: x.png\nDuration: 3"}}, nil, Options{Project: "p", SilenceSeconds: 2, Parts: nil})
	if err != nil {
		t.Fatal(err)
	}
	sc := res.Config.Scenes[0]
	if sc.Image != "" || !strings.Contains(sc.MotionGraphic, "Image: x.png") || sc.SilenceSeconds == nil || *sc.SilenceSeconds != 3 {
		t.Errorf("scene = %+v", sc)
	}
}

func TestTakeEmitsEveryFieldInTheYAML(t *testing.T) {
	rt := &config.Retouch{ModelSet: config.ModelSet{Edit: true}, Resolution: "1024x560"}
	res := mapTake(t, Options{},
		Entry{ID: "s01", FullPrompt: "redraw\nSpeech: model\nEdit from: subject.png\nEnds on: s02\nDuration: 4\nMotion: m1\n" + `Offscreen at 0.5 (radio, voice chatbox:radio): "Pride."`},
		Entry{ID: "s02", FullPrompt: "redraw\nSpeech: model\nEdit from: subject.png\nDuration: 4\nMotion: m2"})
	res.Config.Defaults.Retouch = rt
	var got struct {
		Defaults struct {
			Resolution string          `yaml:"resolution"`
			FPS        int             `yaml:"fps"`
			Retouch    *config.Retouch `yaml:"retouch"`
		} `yaml:"defaults"`
		Scenes []config.Scene `yaml:"scenes"`
	}
	if err := yaml.Unmarshal(res.EmitYAML(), &got); err != nil {
		t.Fatalf("%v\n%s", err, res.EmitYAML())
	}
	if got.Defaults.FPS != 24 || got.Defaults.Resolution == "" || got.Defaults.Retouch == nil || got.Defaults.Retouch.Resolution != "1024x560" {
		t.Errorf("defaults = %+v", got.Defaults)
	}
	a := got.Scenes[0]
	if a.Retouch != "subject.png" || a.EndFrom != "s02" || a.Animation == nil || a.Animation.Frames != 97 || len(a.OffscreenLines) != 1 || a.OffscreenLines[0].At != 0.5 {
		t.Errorf("s01 = %+v", a)
	}
}

// roundTrip exports the project of a take as a dataset and reads it again.
func roundTrip(t *testing.T, res *Result, opts Options) *Result {
	t.Helper()
	ds, err := ExportDataset(res.Config)
	if err != nil {
		t.Fatal(err)
	}
	entries, rej, err := LoadBytes(ds.JSON)
	if err != nil {
		t.Fatal(err)
	}
	opts.Project, opts.SilenceSeconds = "take", 2
	again, err := Map(entries, rej, opts)
	if err != nil {
		t.Fatal(err)
	}
	if again.Rejected != 0 {
		t.Fatalf("the exported dataset is not read back:\n%s\n%s", ds.JSON, again.Report())
	}
	return again
}

func sameScenes(t *testing.T, a, b []config.Scene) {
	t.Helper()
	ra, _ := yaml.Marshal(a)
	rb, _ := yaml.Marshal(b)
	if string(ra) != string(rb) {
		t.Errorf("the scenes are not the same:\n--- before\n%s\n--- after\n%s", ra, rb)
	}
}

func TestExportRoundTripOfAKeyframesTake(t *testing.T) {
	res := mapTake(t, Options{},
		Entry{ID: "s01", FullPrompt: "redraw\nSpeech: model in English\nEdit from: subject.png\nEnds on: s02\nSeed: 4242\nNegative: no music\nDuration: 4\nMotion: Primer plano\n" +
			`Offscreen at 0.5 (radio, voice chatbox:radio): "Pride."` + "\n" + `Dialogue (The woman) at 2: "It was you."`},
		Entry{ID: "s02", FullPrompt: "redraw\nSpeech: model in English\nEdit from: subject.png\nSeed: 4242\nNegative: no music\nDuration: 3\nMotion: Primer plano"})
	if res.Imported != 2 {
		t.Fatal(res.Report())
	}
	again := roundTrip(t, res, Options{})
	sameScenes(t, res.Config.Scenes, again.Config.Scenes)
	if again.Config.Defaults.Animate == nil || !again.Config.Defaults.Animate.ModelAudioSpeech || again.Config.Defaults.NegativePrompt != "no music" {
		t.Errorf("defaults = %+v", again.Config.Defaults)
	}
}

func TestExportRoundTripOfAChainTake(t *testing.T) {
	res := mapTake(t, Options{Animate: &config.Animate{Engine: config.EngineLTX}},
		Entry{ID: "s01", FullPrompt: "a woman\nImage: subject.png\nSeed: 1\nDuration: 4\nMotion: m1"},
		Entry{ID: "s02", FullPrompt: "a woman\nAfter: s01\nRefresh: subject.png\nSeed: 1\nDuration: 3\nMotion: m2"})
	if res.Imported != 2 {
		t.Fatal(res.Report())
	}
	// the export does not carry the engine: the second reading is measured with the same one
	again := roundTrip(t, res, Options{Animate: &config.Animate{Engine: config.EngineLTX}})
	sameScenes(t, res.Config.Scenes, again.Config.Scenes)
}

func TestExportOfATakeNamesThePicturesItDoesNotCarry(t *testing.T) {
	res := mapTake(t, Options{}, Entry{ID: "s01", FullPrompt: "redraw\nEdit from: subject.png\nMotion: m"})
	ds, err := ExportDataset(res.Config)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(ds.Notes, "\n"), "subject.png") {
		t.Errorf("notes = %v", ds.Notes)
	}
}
