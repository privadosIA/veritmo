package story

import (
	"fmt"
	"strings"

	"veritmo/internal/project/config"
)

// The speech by the model (LTX 2.3 says the line itself: the voice and the mouth come out of one clip). Measured on a 7 s clip of a woman with an 18-word line:
// the model says about 2.5 words a second, starts a moment after the clip does and needs a breath after the last word, or that word is cut.
const (
	modelWordsPerSecond = 2.5
	modelSpeechLead     = 1.2
	// modelClipSeconds is the longest clip a line is given (a longer line is cut at its pauses): 185 frames at 24 fps. Measured on the 16 GB card at 768x416:
	// 177 and 185 frames start, 193 and more fail while the weights are prepared.
	modelClipSeconds = 185.0 / 24
	// modelSpeechOffset and modelSpeechTail place the subtitle inside its clip: the voice does not start at the first frame and ends before the last.
	modelSpeechOffset = 0.5
	modelSpeechTail   = 0.3
)

// ModelSpeech makes the project's animation the one the speech by the model needs: LTX 2.3 with its audio kept as a voice. A project with another engine is
// an error: only LTX has been measured to say a line in Spanish.
func ModelSpeech(cfg *config.Config) error {
	a := cfg.Defaults.Animate
	if a == nil {
		a = &config.Animate{Engine: config.EngineLTX}
	}
	if !a.IsLTX() {
		return fmt.Errorf("the speech by the model needs the ltx-2.3 engine, and the project animates with %s", a.Engine)
	}
	a.ModelAudio, a.ModelAudioSpeech = true, true
	cfg.Defaults.Animate = a
	return nil
}

// speechClip is one clip of the film made by the speech by the model: its scene, how long it lasts and, when somebody speaks in it, the line with its times
// inside the clip.
type speechClip struct {
	Scene   config.Scene
	Seconds float64
	Cue     *Cue
}

// modelSpeechScenes turns a shot into its clips: one for each line (a line too long for a clip is cut at its pauses, in several) and, for a silent shot, one that
// lasts its seconds. base is the shot's scene with its picture chosen (prompt, retouch, seed); every clip starts from that same picture. Each clip lasts what
// the frames of the engine allow for what is said in it.
func modelSpeechScenes(anim *config.Animate, base config.Scene, s Shot, t Treatment, language, movement string) ([]speechClip, error) {
	clip := func(id string, secs float64, prompt string) (config.Scene, float64, error) {
		fit, err := anim.FitClip(secs, modelClipSeconds)
		if err != nil {
			return config.Scene{}, 0, err
		}
		sc := base
		sc.ID = id
		sc.Lines, sc.TTSText = nil, ""
		length := float64(fit.Frames) / float64(fit.FPS)
		sc.SilenceSeconds = &length
		sc.Animate = true
		sc.MotionPrompt = prompt
		sc.Animation = &config.SceneAnimation{Frames: fit.Frames}
		return sc, length, nil
	}
	if len(s.Lines) == 0 {
		sc, length, err := clip(base.ID, s.Seconds, movement)
		if err != nil {
			return nil, err
		}
		return []speechClip{{Scene: sc, Seconds: length}}, nil
	}
	var pieces []Line
	for _, l := range s.Lines {
		for _, p := range splitLine(l, float64(len(strings.Fields(l.Text)))/modelWordsPerSecond, modelClipSeconds-modelSpeechLead) {
			pieces = append(pieces, p.Line)
		}
	}
	out := make([]speechClip, 0, len(pieces))
	for i, l := range pieces {
		id := base.ID
		if len(pieces) > 1 {
			id = fmt.Sprintf("%s-%d", base.ID, i+1)
		}
		secs := float64(len(strings.Fields(l.Text)))/modelWordsPerSecond + modelSpeechLead
		sc, length, err := clip(id, secs, SpeechPrompt(t, l, language, movement))
		if err != nil {
			return nil, err
		}
		end := length - modelSpeechTail
		if end < modelSpeechOffset+0.5 {
			end = length
		}
		out = append(out, speechClip{Scene: sc, Seconds: length, Cue: &Cue{Who: l.Who, Text: l.Text, Start: modelSpeechOffset, End: end}})
	}
	return out, nil
}

// SteadyActing is said to the video model with every line: what it does badly when it is left alone is to change the face along the clip, to repeat a gesture
// and to speak to the lens. It is short, because the model follows the end of a prompt less the longer it is.
const SteadyActing = "The face keeps the same features all along. Calm, natural acting: one gesture at most, never repeated, and the eyes stay on the person spoken to."

// spokenNames are the languages a line can be asked for by name.
var spokenNames = map[string]string{"es": "Spanish", "en": "English", "fr": "French", "de": "German", "it": "Italian", "pt": "Portuguese",
	"ca": "Catalan", "nl": "Dutch", "pl": "Polish", "ru": "Russian", "ja": "Japanese", "zh": "Chinese", "ko": "Korean"}

// SpeechPrompt is what the video model is asked for a line: the movement of the shot and who says what, in the story's language (a code such as "es" or
// "en_US"; one with no name here is not named, and the model reads it from the words) and with feeling. The speaker is named with
// what the story says of them (the man, the woman), because the shot may show two people and the model must know whose mouth moves.
func SpeechPrompt(t Treatment, l Line, language, movement string) string {
	who := l.Who
	switch t.Genders[l.Who] {
	case GenderFemale:
		who = "The woman " + l.Who
	case GenderMale:
		who = "The man " + l.Who
	}
	code, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(language)), "-", "_"), "_")
	in := ""
	if name := spokenNames[code]; name != "" {
		in = " in " + name
	}
	said := fmt.Sprintf(`%s says clearly%s, with feeling: "%s"`, who, in, strings.ReplaceAll(strings.TrimSpace(l.Text), `"`, "'"))
	movement = strings.TrimSpace(movement)
	if movement == "" {
		return said + " " + SteadyActing
	}
	return strings.TrimRight(movement, ". ") + ". " + said + " " + SteadyActing
}
