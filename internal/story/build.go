package story

import (
	"fmt"
	"strings"

	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
)

// SubtitlesFile is the name, in the project's sources, of the ASS file of the dialogue.
const SubtitlesFile = "dialogue.ass"

// BuildInput is what the video project of a film is made from.
type BuildInput struct {
	// Base is the project to complete: its defaults (the image model, the resolution, the engine of the clips) are kept and its scenes are replaced.
	Base  config.Config
	State State
	// Measured are the times the voices took to say the lines (from the voices step); a line with none is estimated.
	Measured Durations
	// Sources maps a picture of the story (cast/luna.png, costumes/luna-...png) to the name it has in the project's sources folder.
	Sources map[string]string
	// Retouch is the editing model that redraws the references in each shot.
	Retouch *config.Retouch
	// Score is the name, in the sources, of the music under the dialogue ("" for none).
	Score string
	// Subtitles asks for the dialogue as subtitles; Lipsync for the lip sync of the shots where it can be done.
	Subtitles, Lipsync bool
	// SpeechByModel has the video model say the lines (LTX 2.3: the voice and the mouth come out of the same clip) instead of the voices of the cast: each line
	// becomes a clip of its own, and Lipsync is not used. The base's animation must be LTX with its audio kept as speech (ModelSpeech).
	SpeechByModel bool
}

// ShotInfo says where a shot is on the film (written to sources/shots.json, as the videoclip's shots are).
type ShotInfo struct {
	Scene string   `json:"scene"`
	Beat  int      `json:"beat"`
	Place string   `json:"place"`
	Who   []string `json:"who"`
	Start float64  `json:"start"`
	End   float64  `json:"end"`
}

// Film is the project made.
type Film struct {
	Config config.Config
	Shots  []ShotInfo
	// Subtitles is the ASS file of the dialogue (empty when it was not asked for or nobody speaks).
	Subtitles string
	Warnings  []string
}

// Build makes the video project of the film: one scene for each shot, with the dialogue as the scene's audio (or a silence of the beat's length), the picture
// redrawn from the references of the people in it, the music under the dialogue with ducking and, when asked, the dialogue as subtitles.
func Build(in BuildInput) (Film, error) {
	st := in.State
	if st.Treatment == nil || !st.Treatment.Approved {
		return Film{}, fmt.Errorf("the treatment is not approved yet")
	}
	if st.Plan == nil || !st.Plan.Approved || len(st.Plan.Beats) == 0 {
		return Film{}, fmt.Errorf("the beats are not approved yet")
	}
	t := *st.Treatment
	if err := t.CostumesReady(); err != nil {
		return Film{}, err
	}
	shots := Shots(st.Plan.Beats, st.Voices, in.Measured)
	parts := PartsOf(shots)
	cfg := in.Base
	if in.SpeechByModel {
		if a := cfg.Defaults.Animate; a == nil || !a.IsLTX() || !a.ModelAudio || !a.ModelAudioSpeech {
			return Film{}, fmt.Errorf("the speech by the model needs defaults.animate with the ltx-2.3 engine, model_audio and model_audio_speech")
		}
	}
	cfg.Scenes = nil
	if strings.TrimSpace(cfg.Defaults.NegativePrompt) == "" {
		cfg.Defaults.NegativePrompt = clipproject.DefaultNegativePrompt
	}
	limit := 1
	if in.Retouch != nil {
		r := *in.Retouch
		if r.Resolution == "" {
			r.Resolution = clipproject.RetouchResolution(cfg.Defaults.Resolution)
		}
		cfg.Defaults.Retouch = &r
		if r.ModelSet.Ideogram {
			limit = config.MaxReferences
		}
	}
	if in.Score != "" {
		cfg.BGM = &config.BGM{File: in.Score} // the default volume and fade, and the ducking under the dialogue
	} else {
		cfg.BGM = nil
	}
	cfg.Subtitles = nil
	var film Film
	var cues []Cue // only of the speech by the model: the others are laid from the voices below
	at := 0.0
	for i, s := range shots {
		id := s.ID(parts[s.Beat])
		place := ""
		if s.Place >= 0 && s.Place < len(t.Sets) {
			place = t.Sets[s.Place]
		}
		p, ok := st.Prompts[id]
		if !ok {
			p = FallbackPrompts(t, s)
			p.ImagePrompt = director.WithStyle(p.ImagePrompt, t.Treatment)
			film.Warnings = append(film.Warnings, fmt.Sprintf("shot %s has no prompts: it is made from its beat", id))
		}
		sc := config.Scene{ID: id, Prompt: p.ImagePrompt, Speed: 1}
		if in.SpeechByModel {
			// the lines and the lasting of the scene are made below, once the picture is chosen
		} else if len(s.Lines) > 0 {
			lines, err := s.SceneLines(st.Voices)
			if err != nil {
				return Film{}, fmt.Errorf("shot %s: %w", id, err)
			}
			sc.Lines = lines
		} else {
			secs := s.Seconds
			sc.SilenceSeconds = &secs
		}
		if cfg.Defaults.Animate != nil {
			sc.Animate = true
			sc.MotionPrompt = p.VideoPrompt
		}
		if in.SpeechByModel && in.Lipsync && len(s.Lines) > 0 {
			film.Warnings = append(film.Warnings, fmt.Sprintf("shot %s: the model says the lines, so the lip sync is not used", id))
		}
		shown, onScreen := in.refsFor(t, s, place, p, limit, id, &film)
		if len(shown) > 0 {
			files := make([]string, len(shown))
			members := make([]director.CastMember, len(shown))
			for k, r := range shown {
				files[k], members[k] = r.file, r.member
			}
			sc.Retouch = files[0]
			seed := clipproject.MemberSeed(members[0].Name)
			sc.Seed = &seed
			if len(members) == 1 {
				sc.Prompt = clipproject.RetouchInstruction(members[0], sc.Prompt)
			} else {
				sc.RetouchRefs = files[1:]
				sc.Prompt = clipproject.MultiRetouchInstruction(members, sc.Prompt)
			}
		} else {
			seed := 1000 + i
			sc.Seed = &seed
		}
		if in.SpeechByModel {
			clips, err := modelSpeechScenes(cfg.Defaults.Animate, sc, s, t, st.Input.Language, p.VideoPrompt)
			if err != nil {
				return Film{}, fmt.Errorf("shot %s: %w", id, err)
			}
			for _, c := range clips {
				cfg.Scenes = append(cfg.Scenes, c.Scene)
				film.Shots = append(film.Shots, ShotInfo{Scene: c.Scene.ID, Beat: s.Beat + 1, Place: place, Who: s.Who, Start: at, End: at + c.Seconds})
				if c.Cue != nil {
					cues = append(cues, Cue{Who: c.Cue.Who, Text: c.Cue.Text, Start: at + c.Cue.Start, End: at + c.Cue.End})
				}
				at += c.Seconds
			}
			continue
		}
		if in.Lipsync && len(s.Lines) > 0 {
			switch n := speakers(s); {
			case n == 1 && onScreen <= 1 && closeUp(p.ShotSize): // a close-up shows the faults of the lip sync (the mouth is redrawn at low resolution): a medium shot hides them
				film.Warnings = append(film.Warnings, fmt.Sprintf("shot %s is a close-up and the lip sync shows its faults there: this shot has no lip sync (ask for a medium shot in its prompts to have it)", id))
			case n == 1 && onScreen <= 1: // the people on screen, not the references the editing model takes: a second face is on screen even when it is not redrawn
				sc.Lipsync = true
			case n > 1:
				film.Warnings = append(film.Warnings, fmt.Sprintf("shot %s: %d people speak and the lip sync service cannot tell their faces apart: this shot has no lip sync", id, n))
			default:
				film.Warnings = append(film.Warnings, fmt.Sprintf("shot %s: %d people are on screen and the lip sync service follows one face: this shot has no lip sync", id, onScreen))
			}
		}
		cfg.Scenes = append(cfg.Scenes, sc)
		film.Shots = append(film.Shots, ShotInfo{Scene: id, Beat: s.Beat + 1, Place: place, Who: s.Who, Start: at, End: at + s.Seconds})
		at += s.Seconds
	}
	if in.Subtitles {
		if !in.SpeechByModel {
			cues = Cues(shots, st.Voices, in.Measured)
		}
		if len(cues) > 0 {
			w, h := 1280, 720
			fmt.Sscanf(cfg.Defaults.Resolution, "%dx%d", &w, &h)
			film.Subtitles = Subtitles(cues, w, h)
			cfg.Subtitles = &config.Subtitles{File: SubtitlesFile}
		}
	}
	film.Config = cfg
	return film, nil
}

type shownRef struct {
	member director.CastMember
	file   string
}

// refsFor are the references of the people a shot shows (the ones its prompts name, else the ones the beat has), each as the file it has in the project's sources:
// the costume that covers the shot, or else the member's own picture. A person the editing model has no room for is said in the warnings.
func (in BuildInput) refsFor(t Treatment, s Shot, place string, p director.Prompts, limit int, id string, film *Film) (shown []shownRef, onScreen int) {
	names := p.Cast
	if len(names) == 0 {
		names = s.Who
	}
	var out []shownRef
	seen := map[string]bool{}
	for _, n := range names {
		m, _, ok := t.Member(n)
		if !ok {
			continue
		}
		rel := t.ReferenceFor(m.Name, place, s.Beat+1)
		file := in.Sources[rel]
		if rel == "" || file == "" || seen[file] {
			continue
		}
		seen[file] = true
		out = append(out, shownRef{m, file})
	}
	onScreen = len(out)
	if len(out) > limit {
		var left []string
		for _, r := range out[limit:] {
			left = append(left, r.member.Name)
		}
		film.Warnings = append(film.Warnings, fmt.Sprintf("shot %s shows %d people but the editing model takes %d reference(s): %s left out of the redraw", id, len(out), limit, strings.Join(left, ", ")))
		out = out[:limit]
	}
	return out, onScreen
}

// speakers is how many different people say the lines of a shot.
func speakers(s Shot) int {
	seen := map[string]bool{}
	for _, l := range s.Lines {
		seen[strings.ToLower(strings.TrimSpace(l.Who))] = true
	}
	return len(seen)
}

// closeUp says a shot size is a close-up or closer.
func closeUp(size string) bool {
	size = strings.ToLower(strings.TrimSpace(size))
	return strings.HasPrefix(size, "close") || strings.HasPrefix(size, "extreme") || strings.Contains(size, "close-up")
}
