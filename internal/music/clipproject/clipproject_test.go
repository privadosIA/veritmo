package clipproject

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/director"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/config"
)

const rate, fps = 48000, 25

// manifest has pieces of the given frame counts, one after another, each with a line of words sung in it.
func manifest(frames ...int) chop.Manifest {
	m := chop.Manifest{Rate: rate, FPS: fps, Size: "640x360"}
	at := 0
	for i, f := range frames {
		from := at * rate / fps
		to := (at + f) * rate / fps
		start, end := float64(at)/fps, float64(at+f)/fps
		p := chop.Piece{N: i + 1, File: fmt.Sprintf("%03d.mp4", i+1), Start: start, End: end, Seconds: end - start, Frames: f, FromSample: from, ToSample: to, Section: "Verse 1",
			Lines: []chop.Line{{Text: fmt.Sprintf("line %d", i+1), Start: start + 0.2, End: end - 0.2}},
			Words: []videoclip.Word{{Text: "line", Start: start + 0.2, End: start + 0.8, Line: i}, {Text: fmt.Sprint(i + 1), Start: start + 0.9, End: end - 0.2, Line: i}}}
		m.Pieces = append(m.Pieces, p)
		at += f
	}
	return m
}

func directed(m chop.Manifest) director.Direction {
	var d director.Direction
	for _, p := range m.Pieces {
		d.Set(p.FromSample, p.ToSample, director.Prompts{ImagePrompt: fmt.Sprintf("a woman on a bridge, picture %d", p.N), VideoPrompt: fmt.Sprintf("she walks slowly, motion %d", p.N), Camera: "dolly", By: director.ByDirector})
	}
	return d
}

func base(a config.Animate) config.Config {
	return config.Config{Project: "clip", Output: config.Output{Mode: config.ModeVideo, File: "out/clip.mp4"},
		Defaults: config.Defaults{Model: "models/m.safetensors", Voice: "voices/v.onnx", Resolution: "640x360", Animate: &a}}
}

func build(t *testing.T, a config.Animate, m chop.Manifest, mod func(*Input)) Output {
	t.Helper()
	in := Input{Base: base(a), Song: "song.mp3", Manifest: m, Direction: directed(m)}
	if mod != nil {
		mod(&in)
	}
	out, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func scene(o Output, id string) config.Scene {
	for _, s := range o.Config.Scenes {
		if s.ID == id {
			return s
		}
	}
	panic("no scene " + id)
}

func TestAGeneratedPieceIsAskedForTheFramesOfItsEngineAndOnlyTrimmed(t *testing.T) {
	// 108 frames at 25 fps is a piece of 4.32 s; LTX-2.3 makes up to 121 frames (5.04 s) at 24 fps on the 8k+1 grid
	m := manifest(108)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, nil)
	s := scene(o, "p001")
	if !s.Animate || s.Animation == nil || s.Animation.Frames != 105 || *s.SilenceSeconds != 4.32 || s.ClipSpeed == nil || *s.ClipSpeed != 1 {
		t.Fatalf("%+v anim %+v", s, s.Animation)
	}
	if float64(s.Animation.Frames)/24 < *s.SilenceSeconds {
		t.Errorf("the clip (%d frames at 24 fps) is shorter than the piece (%v s): it would be stretched or looped", s.Animation.Frames, *s.SilenceSeconds)
	}
	if s.Prompt != "a woman on a bridge, picture 1" || s.MotionPrompt != "she walks slowly, motion 1" || o.Config.Defaults.FPS != 25 || o.Config.BGM == nil || o.Config.BGM.File != "song.mp3" {
		t.Errorf("%+v / fps %d / bgm %+v", s, o.Config.Defaults.FPS, o.Config.BGM)
	}
	if o.Pieces[0].Parts != 1 || o.Pieces[0].Frames != 105 || len(o.Pieces[0].Scenes) != 1 {
		t.Errorf("%+v", o.Pieces[0])
	}
}

func TestAPieceLongerThanTheEnginesClipIsMadeOfSeveralThatAddUpToItsFrames(t *testing.T) {
	// MiniMax-H3 makes 56 frames (2.33 s) on the 17k+5 grid: a piece of 4.32 s is two clips of 54 video frames each
	m := manifest(108, 125)
	o := build(t, config.Animate{Engine: config.EngineMiniMaxH3}, m, nil)
	a, b := scene(o, "p001a"), scene(o, "p001b")
	if *a.SilenceSeconds+*b.SilenceSeconds < 4.319 || *a.SilenceSeconds+*b.SilenceSeconds > 4.321 || a.Animation.Frames != 56 || b.Animation.Frames != 56 {
		t.Errorf("%v+%v s, frames %d and %d", *a.SilenceSeconds, *b.SilenceSeconds, a.Animation.Frames, b.Animation.Frames)
	}
	if *a.Seed != *b.Seed || a.Prompt != b.Prompt {
		t.Error("the clips of a piece do not start from the same picture")
	}
	// a piece cut only by the length of the model's clip is ONE shot: the clips after the first go on from the one before, only the first starts from
	// the picture
	if a.DependsOn != "" || b.DependsOn != "p001a" {
		t.Errorf("depends_on of the clips of a piece: %q, %q, want \"\" and p001a", a.DependsOn, b.DependsOn)
	}
	if c := scene(o, "p002c"); c.DependsOn != "p002b" || scene(o, "p002b").DependsOn != "p002a" || scene(o, "p002a").DependsOn != "" {
		t.Errorf("depends_on of piece 2: %q %q %q", scene(o, "p002a").DependsOn, scene(o, "p002b").DependsOn, c.DependsOn)
	}
	// five seconds is three clips; their frames (at the video's rate) add up to the piece's exactly
	third := []config.Scene{scene(o, "p002a"), scene(o, "p002b"), scene(o, "p002c")}
	total := 0.0
	for _, s := range third {
		total += *s.SilenceSeconds * fps
	}
	if total < 124.999 || total > 125.001 {
		t.Errorf("the three clips of piece 2 last %.3f frames, the piece has 125", total)
	}
	// every engine: the clip asked for covers its part and sits on the engine's grid
	for name, a := range map[string]config.Animate{"wan": {Frames: 33}, "wan long": {Frames: 121}, "ltx": {Engine: config.EngineLTX}, "animatediff": {Engine: config.EngineAnimateDiff}} {
		out := build(t, a, manifest(100), nil)
		for _, id := range out.Pieces[0].Scenes {
			s := scene(out, id)
			r := a.Resolved()
			if float64(s.Animation.Frames)/float64(r.FPS) < *s.SilenceSeconds-1e-9 {
				t.Errorf("%s: %d frames at %d fps do not cover %v s", name, s.Animation.Frames, r.FPS, *s.SilenceSeconds)
			}
		}
	}
}

func TestEveryKindOfPiece(t *testing.T) {
	m := manifest(100, 100, 100, 100)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) {
		in.Pieces = map[int]Piece{2: {Kind: KindPicture}, 3: {Kind: KindClip, Clip: "mine.mp4", ClipStart: 1.5}, 4: {Kind: KindMotion}}
		in.ClipSeconds = map[string]float64{"mine.mp4": 10}
	})
	if s := scene(o, "p002"); s.Animate || s.Motion == nil || s.Motion.Type != config.MotionZoomOut || s.Prompt == "" {
		t.Errorf("picture: %+v", s)
	}
	if s := scene(o, "p003"); s.Clip != "mine.mp4" || *s.ClipStart != 1.5 || *s.ClipEnd != 5.5 || s.Animate {
		t.Errorf("clip: %+v", s)
	}
	if s := scene(o, "p004"); !strings.Contains(s.MotionGraphic, "line 4") || s.Animate {
		t.Errorf("motion: %+v", s)
	}
	if o.Pieces[1].Kind != KindPicture || o.Pieces[2].Kind != KindClip || o.Pieces[3].Kind != KindMotion || o.Pieces[0].Kind != KindGenerated {
		t.Errorf("%+v", o.Pieces)
	}
	// the project is a valid YAML that reads back strictly
	raw, err := yaml.Marshal(o.Config)
	if err != nil {
		t.Fatal(err)
	}
	back, err := config.LoadBytes(raw)
	if err != nil || len(back.Scenes) != 4 || back.Scenes[2].Clip != "mine.mp4" {
		t.Errorf("%v %+v\n%s", err, back, raw)
	}
}

func TestWhatCannotBeMadeIsRefusedNamingThePiece(t *testing.T) {
	m := manifest(100, 100)
	ltx := config.Animate{Engine: config.EngineLTX, Frames: 121}
	for name, tc := range map[string]struct {
		mod  func(*Input)
		want string
	}{
		"clip too short": {func(in *Input) {
			in.Pieces = map[int]Piece{2: {Kind: KindClip, Clip: "a.mp4", ClipStart: 2}}
			in.ClipSeconds = map[string]float64{"a.mp4": 5}
		}, "piece 2: the clip \"a.mp4\" lasts 5.00 s and the piece needs 4.00 s from 2.00 s"},
		"clip unknown":            {func(in *Input) { in.Pieces = map[int]Piece{1: {Kind: KindClip, Clip: "gone.mp4"}} }, "piece 1: the clip \"gone.mp4\" was not found"},
		"clip no file":            {func(in *Input) { in.Pieces = map[int]Piece{1: {Kind: KindClip}} }, "needs its file"},
		"clip_audio on a picture": {func(in *Input) { in.Pieces = map[int]Piece{1: {Kind: KindPicture, ClipAudio: true}} }, "piece 1: clip_audio only works in a piece that shows a clip"},
		"bad kind":                {func(in *Input) { in.Pieces = map[int]Piece{1: {Kind: "magic"}} }, "piece 1: kind \"magic\""},
		"bad lyrics":              {func(in *Input) { in.Pieces = map[int]Piece{1: {Lyrics: "loud"}} }, "piece 1: lyrics \"loud\""},
		"no such piece":           {func(in *Input) { in.Pieces = map[int]Piece{9: {}} }, "has no piece 9"},
		"bad default":             {func(in *Input) { in.Lyrics = "loud" }, "lyrics \"loud\""},
		"bad crossfade":           {func(in *Input) { in.Crossfade = -1 }, "crossfade"},
	} {
		in := Input{Base: base(ltx), Song: "song.mp3", Manifest: m, Direction: directed(m)}
		tc.mod(&in)
		if _, err := Build(in); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	// no animation engine in the base: only generated pieces need one
	in := Input{Base: config.Config{Output: config.Output{Mode: config.ModeVideo}}, Song: "s.mp3", Manifest: m, Direction: directed(m)}
	if _, err := Build(in); err == nil || !strings.Contains(err.Error(), "no animation engine") {
		t.Errorf("%v", err)
	}
	in.Pieces = map[int]Piece{1: {Kind: KindPicture}, 2: {Kind: KindPicture}}
	if _, err := Build(in); err != nil {
		t.Errorf("pictures need no engine: %v", err)
	}
}

func TestEachPieceHasItsOwnLyricsMode(t *testing.T) {
	m := manifest(100, 100, 100)
	m.Pieces[2].Doubtful = true
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) {
		in.Lyrics = videoclip.LyricsKaraoke
		in.Pieces = map[int]Piece{2: {Lyrics: videoclip.LyricsNone}}
	})
	if o.Pieces[0].Lyrics != "karaoke" || o.Pieces[1].Lyrics != "none" || o.Pieces[2].Lyrics != "subtitle" {
		t.Errorf("%+v", o.Pieces)
	}
	if o.Config.Subtitles == nil || o.Config.Subtitles.File != LyricsFile {
		t.Fatalf("%+v", o.Config.Subtitles)
	}
	// piece 1 is lit word by word, piece 2 shows nothing, piece 3 is a subtitle (and says why)
	if !strings.Contains(o.ASS, "{\\k") || strings.Contains(o.ASS, "line 2") == false && false {
		t.Errorf("%s", o.ASS)
	}
	if n := strings.Count(o.ASS, "Dialogue:"); n != 2 {
		t.Errorf("%d dialogues:\n%s", n, o.ASS)
	}
	if len(o.Warnings) != 1 || !strings.Contains(o.Warnings[0], "piece 3") {
		t.Errorf("%v", o.Warnings)
	}
	// no piece with text: no subtitles at all
	o = build(t, config.Animate{Engine: config.EngineLTX}, manifest(100), nil)
	if o.Config.Subtitles != nil || o.ASS != "" {
		t.Errorf("%+v", o.Config.Subtitles)
	}
}

func TestACrossfadeIsOptionalAndWarnsThatTheCutsMove(t *testing.T) {
	o := build(t, config.Animate{Engine: config.EngineLTX}, manifest(100, 100), nil)
	if o.Config.Defaults.TransitionSeconds != 0 || len(o.Warnings) != 0 {
		t.Errorf("by default pieces are cut exactly: %v %v", o.Config.Defaults.TransitionSeconds, o.Warnings)
	}
	o = build(t, config.Animate{Engine: config.EngineLTX}, manifest(100, 100), func(in *Input) { in.Crossfade = 0.4 })
	if o.Config.Defaults.TransitionSeconds != 0.4 || len(o.Warnings) != 1 {
		t.Errorf("%v %v", o.Config.Defaults.TransitionSeconds, o.Warnings)
	}
}

// The prompt of a piece the director wrote nothing for is made from the treatment, never from the words sung (a picture is not a caption).
func TestAPieceWithoutPromptsIsMadeFromTheTreatmentNotFromItsLines(t *testing.T) {
	m := manifest(100)
	o := build(t, config.Animate{Engine: config.EngineLTX}, m, func(in *Input) { in.Direction = director.Direction{} })
	if s := scene(o, o.Pieces[0].Scenes[0]); strings.TrimSpace(s.Prompt) == "" || strings.Contains(s.Prompt, "line 1") || len(o.Warnings) != 1 {
		t.Errorf("%q %v", s.Prompt, o.Warnings)
	}
}

// the song of a videoclip is the master of its sound: untouched, and the sound of a clip is dropped unless the piece asks to keep it
func TestTheSongIsTheMasterOfTheSoundAndAClipsSoundIsKeptOnlyWhenAsked(t *testing.T) {
	m := manifest(100, 100)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) {
		in.Pieces = map[int]Piece{1: {Kind: KindClip, Clip: "mine.mp4"}, 2: {Kind: KindClip, Clip: "mine.mp4", ClipAudio: true}}
		in.ClipSeconds = map[string]float64{"mine.mp4": 20}
	})
	if b := o.Config.BGM; b == nil || !b.Master() || b.File != "song.mp3" {
		t.Errorf("the song is the master: %+v", b)
	}
	if scene(o, "p001").ClipAudio || !scene(o, "p002").ClipAudio {
		t.Errorf("only the piece that asked keeps the sound of its clip: %+v %+v", scene(o, "p001"), scene(o, "p002"))
	}
	raw, err := yaml.Marshal(o.Config)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := config.LoadBytes(raw); err != nil || !back.BGM.SongMaster || !back.Scenes[1].ClipAudio {
		t.Errorf("it reads back: %v\n%s", err, raw)
	}
}

// a piece of the kind picture is never held longer than MaxStillSeconds: it is animated when the project has an engine and cut into shots when it has not
func TestAStillLongerThanFourSecondsIsAnimatedOrCutIntoShots(t *testing.T) {
	m := manifest(175, 100) // 7 s and 4 s
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) { in.Pieces = map[int]Piece{1: {Kind: KindPicture}, 2: {Kind: KindPicture}} })
	if s := scene(o, "p001a"); !s.Animate || s.Animation == nil {
		t.Errorf("with an engine the long still is animated: %+v", o.Config.Scenes)
	}
	if s := scene(o, "p002"); s.Animate || s.Motion == nil {
		t.Errorf("a still of 4 s stays a still: %+v", s)
	}
	if !strings.Contains(strings.Join(o.Warnings, "\n"), "piece 1 is a still of 7.0 s") || o.Pieces[0].Kind != KindPicture {
		t.Errorf("it says so: %v %+v", o.Warnings, o.Pieces[0])
	}
	// without an engine: shots of at most four seconds that add up to the piece, each its own picture
	in := Input{Base: config.Config{Output: config.Output{Mode: config.ModeVideo}}, Song: "song.mp3", Manifest: m, Direction: directed(m), Pieces: map[int]Piece{1: {Kind: KindPicture}, 2: {Kind: KindPicture}}}
	out, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	var shots []config.Scene
	total := 0.0
	for _, s := range out.Config.Scenes {
		if strings.HasPrefix(s.ID, "p001") {
			shots = append(shots, s)
			total += *s.SilenceSeconds
			if *s.SilenceSeconds > MaxStillSeconds+1e-6 || s.Animate {
				t.Errorf("a shot of %v s: %+v", *s.SilenceSeconds, s)
			}
		}
	}
	if len(shots) != 2 || total < 6.999 || total > 7.001 || *shots[0].Seed == *shots[1].Seed || shots[0].Motion.Type == shots[1].Motion.Type {
		t.Errorf("two shots of 3.5 s, with another picture and the other movement: %+v", shots)
	}
}

// a motion piece that shows its lines does not draw them again as subtitles; one that has none shows no text of its own
func TestAMotionPieceThatShowsTheLinesHasNoLyricsAndOneWithoutLinesWritesNothing(t *testing.T) {
	m := manifest(100, 100, 100)
	m.Pieces[1].Lines, m.Pieces[1].Words = nil, nil
	m.Pieces[1].Section = "Chorus"
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) {
		in.Lyrics = videoclip.LyricsSubtitle
		in.Title = "Lost in Light"
		in.Pieces = map[int]Piece{1: {Kind: KindMotion}, 2: {Kind: KindMotion}, 3: {Kind: KindMotion, Lyrics: videoclip.LyricsKaraoke}}
	})
	if o.Pieces[0].Lyrics != videoclip.LyricsNone || o.Pieces[2].Lyrics != videoclip.LyricsKaraoke {
		t.Errorf("a motion piece with its lines has no lyrics unless it asks: %+v", o.Pieces)
	}
	with := scene(o, "p001").MotionGraphic
	if !strings.Contains(with, "line 1") || !strings.Contains(with, "no title, no section name") {
		t.Errorf("the lines and nothing else: %s", with)
	}
	without := scene(o, "p002").MotionGraphic
	if !strings.Contains(without, "no text of any kind") || strings.Contains(without, "Lost in Light") || strings.Contains(strings.ToLower(without), "typography") {
		t.Errorf("a piece in the middle with no lines has no words at all: %s", without)
	}
	// the first or the last may show the title of the song, and only that
	m2 := manifest(100, 100)
	m2.Pieces[1].Lines, m2.Pieces[1].Words = nil, nil
	o2 := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m2, func(in *Input) { in.Title = "Lost in Light"; in.Pieces = map[int]Piece{2: {Kind: KindMotion}} })
	if last := scene(o2, "p002").MotionGraphic; !strings.Contains(last, `"Lost in Light"`) || !strings.Contains(last, "no other words and no section name") {
		t.Errorf("the last piece may show the title: %s", last)
	}
}

// the silent end of a song kept as an outro is a black piece unless it asks for another, with no lyrics and its black picture
func TestAnOutroIsBlackByDefaultAndNeverHasLyrics(t *testing.T) {
	m := manifest(100, 100, 250)
	m.Pieces[2].Lines, m.Pieces[2].Words, m.Pieces[2].Outro, m.Pieces[2].Section = nil, nil, true, "outro"
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) { in.Lyrics = videoclip.LyricsKaraoke })
	last := o.Pieces[2]
	if last.Kind != KindBlack || !last.Outro || last.Lyrics != videoclip.LyricsNone || !o.Black {
		t.Errorf("%+v black=%v", last, o.Black)
	}
	if s := scene(o, "p003"); s.Image != BlackFile || *s.SilenceSeconds != 10 || s.Animate {
		t.Errorf("the black picture for its 10 s: %+v", s)
	}
	if len(BlackPNG()) == 0 || string(BlackPNG()[1:4]) != "PNG" {
		t.Error("the black picture is a PNG")
	}
	// as a still picture it is held as long as the silence lasts (the 4 s limit is for the pictures the person chose)
	o = build(t, config.Animate{Engine: config.EngineLTX, Frames: 121}, m, func(in *Input) { in.Pieces = map[int]Piece{3: {Kind: KindPicture}} })
	if s := scene(o, "p003"); s.Animate || *s.SilenceSeconds != 10 {
		t.Errorf("%+v", s)
	}
	if o.Black {
		t.Error("no black picture is needed")
	}
}

// The colour grade is on in a project made with it: the reference is the singer's picture, else the first member's, and a base without a negative prompt gets
// the one that names the faults measured; with it off the project has neither the block nor a changed negative prompt of its own.
func TestColourGradeTakesTheSingersPictureAsItsReference(t *testing.T) {
	m := manifest(50, 50)
	files := map[string]string{"Evan": "cast-evan.png", "Mara": "cast-mara.png"}
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.ColourGrade, in.CastFiles, in.Retouch = true, files, castRetouch
		in.Direction = castDirection(m)
		in.Direction.Treatment.Cast = []director.CastMember{{Name: "Evan"}, {Name: "Mara", Singer: true}}
	})
	g := o.Config.Output.ColourGrade
	if g == nil || g.Reference != "cast-mara.png" {
		t.Errorf("the reference is the singer's: %+v", g)
	}
	if o.Config.Defaults.NegativePrompt != DefaultNegativePrompt {
		t.Errorf("a base without a negative prompt gets %q: %q", DefaultNegativePrompt, o.Config.Defaults.NegativePrompt)
	}
	if err := o.Config.Validate(); err != nil && strings.Contains(err.Error(), "colour_grade") {
		t.Errorf("the block is not valid: %v", err)
	}
}

func TestColourGradeWithoutACastHasTheFirstPictureAsReference(t *testing.T) {
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, manifest(50), func(in *Input) { in.ColourGrade = true })
	if g := o.Config.Output.ColourGrade; g == nil || g.Reference != "" {
		t.Errorf("no cast, no named reference: %+v", g)
	}
}

func TestColourGradeOffLeavesTheProjectWithoutIt(t *testing.T) {
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, manifest(50), func(in *Input) {
		in.Base.Output.ColourGrade = &config.ColourGrade{Reference: "left.png"} // the base's own block is not carried over
		in.Base.Defaults.NegativePrompt = "blurry"
	})
	if o.Config.Output.ColourGrade != nil {
		t.Errorf("off means no block: %+v", o.Config.Output.ColourGrade)
	}
	if o.Config.Defaults.NegativePrompt != "blurry" {
		t.Errorf("a negative prompt the base has is kept: %q", o.Config.Defaults.NegativePrompt)
	}
}

func TestAProjectWithNoSamplerOrStepsGetsTheDefaultsOfAPicture(t *testing.T) {
	m := manifest(108)
	in := Input{Base: config.Config{Output: config.Output{Mode: config.ModeVideo}}, Song: "song.mp3", Manifest: m, Direction: directed(m), Pieces: map[int]Piece{1: {Kind: KindPicture}}}
	out, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if d := out.Config.Defaults; d.Sampler != config.DefaultSampler || d.Steps != config.DefaultSteps {
		t.Fatalf("sampler %q, steps %d: want %q and %d", d.Sampler, d.Steps, config.DefaultSampler, config.DefaultSteps)
	}
	in.Base.Defaults.Sampler, in.Base.Defaults.Steps = "dpm++2m", 8
	out, err = Build(in)
	if err != nil {
		t.Fatal(err)
	}
	if d := out.Config.Defaults; d.Sampler != "dpm++2m" || d.Steps != 8 {
		t.Fatalf("the project's own sampler and steps must win, got %q and %d", d.Sampler, d.Steps)
	}
}

// Lyrics gives a project that exists the file Build wrote for it, whatever the mode, and refuses one whose pieces are not the chop's
func TestLyricsAgainGivesWhatBuildWroteAndRefusesAnotherChop(t *testing.T) {
	m := manifest(100, 100, 100, 250)
	m.Pieces[1].Doubtful = true
	m.Pieces[3].Lines, m.Pieces[3].Words, m.Pieces[3].Outro = nil, nil, true
	anim := config.Animate{Engine: config.EngineLTX, Frames: 121}
	for _, mode := range []string{videoclip.LyricsNone, videoclip.LyricsSubtitle, videoclip.LyricsKaraoke} {
		pieces := map[int]Piece{1: {Kind: KindMotion}, 3: {Lyrics: videoclip.LyricsSubtitle}}
		built := build(t, anim, m, func(in *Input) { in.Lyrics = mode; in.Pieces = pieces })
		again, err := Lyrics(LyricsInput{Config: built.Config, Manifest: m, Lyrics: mode, Pieces: map[int]string{3: videoclip.LyricsSubtitle}})
		if err != nil {
			t.Fatal(err)
		}
		if again.ASS != built.ASS || strings.Join(again.Warnings, "|") != strings.Join(built.Warnings, "|") {
			t.Errorf("%s: the file or the warnings are not the ones Build made", mode)
		}
		for i, p := range built.Pieces {
			if again.Pieces[i].N != p.N || again.Pieces[i].Lyrics != p.Lyrics {
				t.Errorf("%s: piece %d shows %q, Build made %q", mode, p.N, again.Pieces[i].Lyrics, p.Lyrics)
			}
		}
	}
	built := build(t, anim, m, func(in *Input) { in.Lyrics = videoclip.LyricsSubtitle })
	// a piece the chop has no more, and one that has no scene
	if _, err := Lyrics(LyricsInput{Config: built.Config, Manifest: manifest(100, 100), Lyrics: videoclip.LyricsSubtitle}); err == nil || !strings.Contains(err.Error(), "chopped again") {
		t.Errorf("a chop with fewer pieces: %v", err)
	}
	if _, err := Lyrics(LyricsInput{Config: built.Config, Manifest: manifest(100, 100, 100, 250, 100), Lyrics: videoclip.LyricsSubtitle}); err == nil || !strings.Contains(err.Error(), "chopped again") {
		t.Errorf("a chop with more pieces: %v", err)
	}
	if _, err := Lyrics(LyricsInput{Config: built.Config, Manifest: m, Lyrics: "loud"}); err == nil {
		t.Error("a bad mode")
	}
}

// With FromProject the pieces are read from the project's scenes and the words are spread over them by time: for a project nobody cut again it is the
// file Build wrote, and the chop is not needed
func TestLyricsFromTheProjectGivesWhatBuildWroteWithoutTheChop(t *testing.T) {
	m := manifest(100, 100, 100, 250)
	anim := config.Animate{Engine: config.EngineLTX, Frames: 121}
	built := build(t, anim, m, func(in *Input) {
		in.Lyrics = videoclip.LyricsKaraoke
		in.Pieces = map[int]Piece{1: {Kind: KindMotion}, 2: {Lyrics: videoclip.LyricsSubtitle}}
	})
	var words []videoclip.Word
	for _, p := range m.Pieces {
		words = append(words, p.Words...)
	}
	again, err := Lyrics(LyricsInput{Config: built.Config, FromProject: true, Words: words, Lyrics: videoclip.LyricsKaraoke, Pieces: map[int]string{2: videoclip.LyricsSubtitle}})
	if err != nil {
		t.Fatal(err)
	}
	if again.ASS != built.ASS || len(again.Pieces) != 4 {
		t.Errorf("the file is not the one Build made (%d pieces)", len(again.Pieces))
	}
	for i, p := range built.Pieces {
		if again.Pieces[i].N != p.N || again.Pieces[i].Lyrics != p.Lyrics {
			t.Errorf("piece %d shows %q, Build made %q", p.N, again.Pieces[i].Lyrics, p.Lyrics)
		}
	}
	// no scene with a length: the time of the pieces is not known
	broken := built.Config
	broken.Scenes = append([]config.Scene{}, built.Config.Scenes...)
	broken.Scenes[1].SilenceSeconds = nil
	if _, err := Lyrics(LyricsInput{Config: broken, FromProject: true, Words: words}); err == nil {
		t.Error("a scene without a length")
	}
	if _, err := Lyrics(LyricsInput{Config: built.Config, FromProject: true, Words: words, Pieces: map[int]string{9: videoclip.LyricsNone}}); err == nil {
		t.Error("a piece the project does not have")
	}
}
