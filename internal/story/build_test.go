package story

import (
	"context"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
)

func filmState(t *testing.T) State {
	t.Helper()
	tr := approved(t)
	tr.Cast[0].Reference, tr.Cast[1].Reference = "luna.png", "teo.png"
	tr.CastApproved = true
	tr.Costumes[0].Reference = "luna-the-pier-in-the-rain-0123456789.png"
	plan := Plan{Approved: true, Beats: []Beat{
		mustBeat(t, beatTalk), // place 0, Luna and Teo talk
		{Place: 1, Who: []string{"Luna"}, Action: "Luna on the pier.", Lines: []Line{{"Luna", "Nobody came."}}},
		mustBeat(t, beatPier), // silent, 6 s, Luna on the pier
	}}
	return State{Input: input(ModeNarrative, 0), Treatment: &tr, Plan: &plan,
		Voices: map[string]Voice{"Luna": {Voice: "voices/luna.onnx"}, "Teo": {Voice: "voices/teo.onnx"}}}
}

func baseConfig() config.Config {
	return config.Config{Project: "film", Output: config.Output{Mode: config.ModeVideo, File: "out/film.mp4"},
		Defaults: config.Defaults{Model: "m.safetensors", Resolution: "1280x720", Sampler: "euler", Steps: 4, FPS: 24, Voice: "voices/luna.onnx"}}
}

var sources = map[string]string{
	"cast/luna.png": "cast-luna.png", "cast/teo.png": "cast-teo.png",
	"costumes/luna-the-pier-in-the-rain-0123456789.png": "costume-luna-pier.png",
}

func TestBuildMakesAScenePerShotWithTheDialogueAsAudio(t *testing.T) {
	st := filmState(t)
	film, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources, Retouch: &config.Retouch{}, Score: "score.mp3", Subtitles: true, Lipsync: true,
		Measured: measured(2.1, 1.4, "¿Quién ha dejado esto aquí en la puerta?", "No lo sé, ábrelo.")})
	if err != nil {
		t.Fatal(err)
	}
	sc := film.Config.Scenes
	if len(sc) != 3 || sc[0].ID != "b01" || sc[1].ID != "b02" || sc[2].ID != "b03" {
		t.Fatalf("%d scenes: %+v", len(sc), sc)
	}
	if len(sc[0].Lines) != 2 || sc[0].Lines[0].Voice != "voices/luna.onnx" || sc[0].Lines[1].Voice != "voices/teo.onnx" || sc[0].Lines[1].Who != "Teo" || sc[0].TTSText != "" {
		t.Errorf("the dialogue is the audio of the scene: %+v", sc[0])
	}
	if sc[2].SilenceSeconds == nil || *sc[2].SilenceSeconds != 6 || len(sc[2].Lines) != 0 {
		t.Errorf("a silent beat lasts its seconds: %+v", sc[2])
	}
	if b := film.Config.BGM; b == nil || b.File != "score.mp3" || b.SongMaster || (b.Ducking != nil && !*b.Ducking) {
		t.Errorf("the score goes under the dialogue with ducking: %+v", b)
	}
	// the pier shot shows Luna in her raincoat: the costume's picture is the reference; the first shot shows both of them with their own
	if sc[1].Retouch != "costume-luna-pier.png" || !strings.Contains(sc[1].Prompt, "Luna") || sc[1].Seed == nil {
		t.Errorf("costume shot: %+v", sc[1])
	}
	if sc[0].Retouch != "cast-luna.png" || sc[0].RetouchRefs != nil {
		t.Errorf("one reference: the editing model of this test takes one: %+v", sc[0])
	}
	if !sc[1].Lipsync || sc[0].Lipsync {
		t.Errorf("lip sync for the one speaker on screen, not for two: %v %v", sc[1].Lipsync, sc[0].Lipsync)
	}
	var said []string
	for _, w := range film.Warnings {
		said = append(said, w)
	}
	text := strings.Join(said, "\n")
	if !strings.Contains(text, "shot b01: 2 people speak") || !strings.Contains(text, "left out of the redraw") {
		t.Errorf("warnings: %s", text)
	}
	if film.Config.Subtitles == nil || film.Config.Subtitles.File != SubtitlesFile || strings.Count(film.Subtitles, "Dialogue:") != 3 {
		t.Errorf("subtitles %+v\n%s", film.Config.Subtitles, film.Subtitles)
	}
	// the shots are on the film one after another
	if len(film.Shots) != 3 || film.Shots[0].Start != 0 || film.Shots[1].Start != film.Shots[0].End || film.Shots[2].End <= film.Shots[2].Start || film.Shots[1].Place != "the pier in the rain" {
		t.Errorf("%+v", film.Shots)
	}
	raw, err := yaml.Marshal(film.Config)
	if err != nil {
		t.Fatal(err)
	}
	back, err := config.LoadBytes(raw)
	if err != nil || len(back.Scenes[0].Lines) != 2 || back.Scenes[0].Lines[1].Who != "Teo" {
		t.Errorf("the project reads back: %v %+v", err, back)
	}
}

func TestBuildWithIdeogramShowsEveryoneAndWithoutScoreHasNoMusic(t *testing.T) {
	st := filmState(t)
	film, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources, Retouch: &config.Retouch{ModelSet: config.ModelSet{Ideogram: true}}})
	if err != nil {
		t.Fatal(err)
	}
	b01 := film.Config.Scenes[0]
	if b01.Retouch != "cast-luna.png" || len(b01.RetouchRefs) != 1 || b01.RetouchRefs[0] != "cast-teo.png" || !strings.Contains(b01.Prompt, "Redraw these people together") {
		t.Errorf("two references: %+v", b01)
	}
	if film.Config.BGM != nil || film.Config.Subtitles != nil || film.Subtitles != "" {
		t.Error("no score and no subtitles were asked for")
	}
}

func TestBuildNeedsTheApprovals(t *testing.T) {
	st := filmState(t)
	st.Plan.Approved = false
	if _, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources}); err == nil || !strings.Contains(err.Error(), "beats are not approved") {
		t.Errorf("%v", err)
	}
	st = filmState(t)
	st.Treatment.CastApproved = false
	if _, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources}); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Errorf("%v", err)
	}
	st = filmState(t)
	st.Voices = map[string]Voice{"Luna": {Voice: "voices/luna.onnx"}}
	if _, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources}); err == nil || !strings.Contains(err.Error(), "Teo has no voice") {
		t.Errorf("%v", err)
	}
}

const promptsReply = `{"shots": [
 {"id": "b01", "image_prompt": "Luna in a yellow raincoat and Teo in a grey hoodie in a dim hallway at night, a letter on the floor", "video_prompt": "Luna bends to pick the letter", "camera": "static", "shot_size": "medium", "cast": ["Luna", "Teo"]},
 {"id": "b02", "image_prompt": "Luna on a wet pier, close on her face", "video_prompt": "rain falls", "camera": "slow push-in", "shot_size": "close", "cast": ["Luna"]},
 {"id": "b03", "image_prompt": "the pier in the rain, empty", "video_prompt": "waves", "camera": "static", "shot_size": "wide", "cast": []}]}`

func TestWritePromptsAsksAgainForASpeakingWideShot(t *testing.T) {
	st := filmState(t)
	shots := Shots(st.Plan.Beats, st.Voices, nil)
	wide := strings.Replace(promptsReply, `"shot_size": "medium", "cast": ["Luna", "Teo"]`, `"shot_size": "wide", "cast": ["Luna", "Teo", "Ana"]`, 1)
	f := &fake{replies: []string{wide, promptsReply}}
	got, err := WritePrompts(context.Background(), f, *st.Treatment, st.Input, shots, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 2 || !strings.Contains(f.calls[1], "cannot be wide") || !strings.Contains(f.calls[1], "Ana is shown but is not in the shot") {
		t.Fatalf("asked again once with the faults: %d calls %v", len(f.calls), f.calls)
	}
	if len(got) != 3 || got["b01"].ShotSize != "medium" || got["b01"].By != director.ByDirector || len(got["b01"].Review) != 0 {
		t.Errorf("%+v", got["b01"])
	}
	if !strings.Contains(got["b01"].ImagePrompt, "warm greys") {
		t.Errorf("the look of the treatment is at the end of every prompt: %q", got["b01"].ImagePrompt)
	}
	// the faults that stay are kept in the review; a shot with no answer is the fallback
	f = &fake{replies: []string{strings.Replace(wide, `{"id": "b02"`, `{"id": "zz"`, 1)}}
	got, _ = WritePrompts(context.Background(), f, *st.Treatment, st.Input, shots, nil)
	if len(got["b01"].Review) == 0 || got["b02"].By != director.ByFallback || got["b02"].Note == "" {
		t.Errorf("b01 %+v b02 %+v", got["b01"], got["b02"])
	}
	// only the shots asked for
	f = &fake{replies: []string{promptsReply}}
	got, _ = WritePrompts(context.Background(), f, *st.Treatment, st.Input, shots, map[string]bool{"b02": true})
	if len(got) != 1 || got["b02"].ImagePrompt == "" {
		t.Errorf("%+v", got)
	}
	// no model at all
	f = &fake{replies: []string{"ERR:down"}}
	got, _ = WritePrompts(context.Background(), f, *st.Treatment, st.Input, shots, nil)
	if got["b01"].By != director.ByFallback || !strings.Contains(got["b01"].Note, "down") {
		t.Errorf("%+v", got["b01"])
	}
}

// A shot with one speaker and a second person on screen is not lip-synced even when the editing model takes one reference (so only one face is redrawn): the
// service follows one face, and the other is still in the picture (found in the first real film: the listener's face was in the shot).
func TestBuildDoesNotLipSyncAShotWithAnotherFaceOnScreen(t *testing.T) {
	st := filmState(t)
	st.Plan.Beats[1].Who = []string{"Luna", "Teo"}
	st.Prompts = map[string]director.Prompts{"b02": {ImagePrompt: "Luna on the pier, Teo beside her", Cast: []string{"Luna", "Teo"}}}
	film, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources, Retouch: &config.Retouch{}, Lipsync: true, Measured: Durations{}})
	if err != nil {
		t.Fatal(err)
	}
	if film.Config.Scenes[1].Lipsync {
		t.Error("two people on screen: no lip sync")
	}
	if !strings.Contains(strings.Join(film.Warnings, "\n"), "shot b02: 2 people are on screen") {
		t.Errorf("warnings: %v", film.Warnings)
	}
}

func TestBuildDoesNotLipSyncACloseUp(t *testing.T) {
	st := filmState(t)
	st.Prompts = map[string]director.Prompts{"b02": {ImagePrompt: "Luna on the pier", Cast: []string{"Luna"}, ShotSize: "close"}}
	film, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources, Retouch: &config.Retouch{}, Lipsync: true, Measured: Durations{}})
	if err != nil {
		t.Fatal(err)
	}
	if film.Config.Scenes[1].Lipsync || !strings.Contains(strings.Join(film.Warnings, "\n"), "shot b02 is a close-up") {
		t.Errorf("a close-up is not lip-synced: %v %v", film.Config.Scenes[1].Lipsync, film.Warnings)
	}
	st.Prompts["b02"] = director.Prompts{ImagePrompt: "Luna on the pier", Cast: []string{"Luna"}, ShotSize: "medium"}
	film, _ = Build(BuildInput{Base: baseConfig(), State: st, Sources: sources, Retouch: &config.Retouch{}, Lipsync: true, Measured: Durations{}})
	if !film.Config.Scenes[1].Lipsync {
		t.Error("a medium shot is lip-synced")
	}
}

func ltxConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := baseConfig()
	cfg.Defaults.Animate = &config.Animate{Engine: config.EngineLTX}
	if err := ModelSpeech(&cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestBuildWithTheSpeechByTheModelMakesAClipForEachLine(t *testing.T) {
	st := filmState(t)
	st.Voices = nil // the model speaks: no voice is needed
	film, err := Build(BuildInput{Base: ltxConfig(t), State: st, Sources: sources, Retouch: &config.Retouch{}, Subtitles: true, Lipsync: true, SpeechByModel: true})
	if err != nil {
		t.Fatal(err)
	}
	sc := film.Config.Scenes
	if len(sc) != 4 || sc[0].ID != "b01-1" || sc[1].ID != "b01-2" || sc[2].ID != "b02" || sc[3].ID != "b03" {
		t.Fatalf("a scene for each line, and for the silent beat: %+v", sc)
	}
	for _, s := range sc {
		if len(s.Lines) != 0 || s.TTSText != "" || !s.Animate || s.Lipsync || s.SilenceSeconds == nil || s.Animation == nil || (s.Animation.Frames-1)%8 != 0 {
			t.Errorf("a clip of the model: %+v", s)
		}
		if got := float64(s.Animation.Frames) / 24; got != *s.SilenceSeconds {
			t.Errorf("%s lasts what its frames last: %v frames, %v s", s.ID, s.Animation.Frames, *s.SilenceSeconds)
		}
	}
	if !strings.Contains(sc[0].MotionPrompt, `Luna says clearly in Spanish, with feeling: "¿Quién ha dejado esto aquí en la puerta?"`) || !strings.Contains(sc[1].MotionPrompt, "Teo says") {
		t.Errorf("the prompts say who speaks: %q / %q", sc[0].MotionPrompt, sc[1].MotionPrompt)
	}
	if sc[0].Retouch != sc[1].Retouch || sc[0].Seed == nil || *sc[0].Seed != *sc[1].Seed || sc[0].Prompt != sc[1].Prompt {
		t.Errorf("both clips start from the same picture: %+v / %+v", sc[0], sc[1])
	}
	if !strings.Contains(strings.Join(film.Warnings, "\n"), "the model says the lines, so the lip sync is not used") {
		t.Errorf("warnings: %v", film.Warnings)
	}
	if strings.Count(film.Subtitles, "Dialogue:") != 3 || len(film.Shots) != 4 || film.Shots[1].Start != film.Shots[0].End {
		t.Errorf("subtitles and shots follow the clips: %d\n%+v", strings.Count(film.Subtitles, "Dialogue:"), film.Shots)
	}
	if _, err := yaml.Marshal(film.Config); err != nil {
		t.Fatal(err)
	}
}

func TestBuildWithTheSpeechByTheModelNeedsLTX(t *testing.T) {
	st := filmState(t)
	if _, err := Build(BuildInput{Base: baseConfig(), State: st, Sources: sources, SpeechByModel: true}); err == nil || !strings.Contains(err.Error(), "ltx-2.3") {
		t.Errorf("a project without LTX cannot have the model speak: %v", err)
	}
	cfg := baseConfig()
	cfg.Defaults.Animate = &config.Animate{Engine: config.EngineMiniMaxH3}
	if err := ModelSpeech(&cfg); err == nil {
		t.Error("only LTX has been measured to speak")
	}
	cfg = baseConfig()
	if err := ModelSpeech(&cfg); err != nil || !cfg.Defaults.Animate.IsLTX() || !cfg.Defaults.Animate.ModelAudioSpeech {
		t.Errorf("a project with no animation gets LTX with its speech: %v %+v", err, cfg.Defaults.Animate)
	}
}

func TestSpeechPromptNamesTheSpeaker(t *testing.T) {
	tr := Treatment{Genders: map[string]string{"Marta": GenderFemale, "Julián": GenderMale}}
	got := SpeechPrompt(tr, Line{Who: "Julián", Text: `Dijo "no".`}, "es", "He shakes the rain from his sweater.")
	if got != `He shakes the rain from his sweater. The man Julián says clearly in Spanish, with feeling: "Dijo 'no'." `+SteadyActing {
		t.Errorf("%q", got)
	}
	if got := SpeechPrompt(tr, Line{Who: "Marta", Text: "Hola"}, "es_ES", ""); got != `The woman Marta says clearly in Spanish, with feeling: "Hola" `+SteadyActing {
		t.Errorf("%q", got)
	}
}

// The line is asked for in the language of the story, and one with no name here is left to the model.
func TestSpeechPromptSaysTheStorysLanguage(t *testing.T) {
	for code, want := range map[string]string{"en_US": " says clearly in English, with feeling: ", "fr": " says clearly in French, with feeling: ", "eu": " says clearly, with feeling: "} {
		if got := SpeechPrompt(Treatment{}, Line{Who: "Marta", Text: "Hi"}, code, ""); !strings.Contains(got, want) {
			t.Errorf("%s: %q", code, got)
		}
	}
}

func TestAClipOfTheModelNeverPassesWhatTheCardStarts(t *testing.T) {
	cfg := ltxConfig(t)
	long := strings.Repeat("Cuarenta años parado, abuelo. ¿Por qué me dijiste que no lo tocara nunca? ", 2) // 26 words
	clips, err := modelSpeechScenes(cfg.Defaults.Animate, config.Scene{ID: "b01", Prompt: "p"}, Shot{Lines: []Line{{"Marta", long}}}, Treatment{}, "es", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(clips) < 2 || clips[0].Scene.ID != "b01-1" {
		t.Fatalf("a long line is cut at its pauses into clips: %d", len(clips))
	}
	for _, c := range clips {
		if c.Scene.Animation.Frames > 185 || c.Cue == nil || c.Cue.End <= c.Cue.Start {
			t.Errorf("%s: %d frames, cue %+v", c.Scene.ID, c.Scene.Animation.Frames, c.Cue)
		}
	}
}
