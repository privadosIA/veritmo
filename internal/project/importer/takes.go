package importer

// takes.go: the lines of a take in a video dataset (openspec change shot-prompt-as-dataset, D1). A take is a continuous shot cut into clips: each clip is an entry
// that says how long it lasts, where its first picture comes from, which clip it ends on or goes on from, whether the video model says the lines, and the lines
// and actions at a time inside the clip. The mapping turns them into the scene fields that exist (`animation.frames`, `image`, `retouch`, `end_from`,
// `depends_on`, `refresh`, `offscreen_lines`, the movement prompt and `defaults.animate.model_audio*`), with the checks those fields have.

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"veritmo/internal/project/config"
)

// takeSteadyFace is the sentence every clip whose lines the video model says ends with (measured: it keeps the face of the person the same along the clip).
const takeSteadyFace = "The face keeps the same features all along."

// timedLineRe is a line of a clip at a time of it: `Dialogue (<who>) at <s>: "…"`, `Offscreen at <s> (<effect>, <male|female>, voice <chatbox voice>): "…"` and
// `Action at <s>: …`.
var timedLineRe = regexp.MustCompile(`(?i)^(dialogue|offscreen|action)(?:\s*\(([^)]*)\))?\s+at\s+([0-9]+(?:\.[0-9]+)?)\s*(?:\(([^)]*)\))?\s*:\s*(.*)$`)

// speechRe is the value of a Speech line: `model`, with the language the lines are said in as an option (`model in English`).
var speechRe = regexp.MustCompile(`(?i)^model(?:\s+in\s+([a-z]+))?$`)

// timedLine is one line of a clip at a time of it.
type timedLine struct {
	kind   string // dialogue, offscreen or action
	who    string // who says a dialogue line
	at     float64
	effect string // radio, phone or megaphone (an off-screen line)
	gender string // male or female (an off-screen line)
	voice  string // a Chatbox voice that says an off-screen line apart from the video model
	text   string
}

// isTakeMarker says whether a marker (normalised) belongs to the take lines.
func isTakeMarker(name string) bool {
	switch name {
	case "image", "edit from", "ends on", "after", "refresh", "speech":
		return true
	}
	return false
}

// hasTake says the entry carries any line of a take.
func (s *sceneSettings) hasTake() bool {
	return s.duration > 0 || s.image != "" || s.editFrom != "" || s.endsOn != "" || s.after != "" || s.refresh != "" || s.speech || len(s.timedLines) > 0
}

// takeMarker reads one of the single-value lines of a take; ok says the name is one of them.
func (s *sceneSettings) takeMarker(name, val string, report *EntryReport) (ok bool, err error) {
	note := func(field, v string) { report.Mapped = append(report.Mapped, fmt.Sprintf("%s ← %s", field, v)) }
	picture := func(line string) error {
		if !config.ValidImageName(val) {
			return fmt.Errorf("%s %q must be the name of a .png, .jpg, .jpeg or .webp file of the sources, not a path or another scene", line, val)
		}
		return nil
	}
	switch name {
	case "duration":
		f, err := strconv.ParseFloat(strings.TrimSuffix(strings.ToLower(val), "s"), 64)
		if err != nil || f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) {
			return true, fmt.Errorf("Duration %q is not a number of seconds > 0", val)
		}
		s.duration = f
	case "image":
		if err := picture("Image"); err != nil {
			return true, err
		}
		s.image = val
		note("image", val)
	case "edit from":
		if err := picture("Edit from"); err != nil {
			return true, err
		}
		s.editFrom = val
		note("retouch", val)
	case "refresh":
		if err := picture("Refresh"); err != nil {
			return true, err
		}
		s.refresh = val
		note("refresh", val)
	case "ends on", "after":
		if val == "" || strings.ContainsAny(val, " \t") {
			return true, fmt.Errorf("%s %q must be the id of another entry", strings.ToUpper(name[:1])+name[1:], val)
		}
		if name == "ends on" {
			s.endsOn = val
			note("end_from", val)
		} else {
			s.after = val
			note("depends_on", val)
		}
	case "speech":
		m := speechRe.FindStringSubmatch(val)
		if m == nil {
			return true, fmt.Errorf("Speech %q must be \"model\" (the video model says the lines), optionally \"model in English\"", val)
		}
		s.speech, s.speechLang = true, capitalize(m[1])
		note("defaults.animate.model_audio", "true (the video model says the lines)")
	default:
		return false, nil
	}
	return true, nil
}

// timedLine reads a line at a time of the clip.
func (s *sceneSettings) addTimedLine(line string, report *EntryReport) error {
	m := timedLineRe.FindStringSubmatch(line)
	if m == nil {
		return fmt.Errorf("line %q is not Dialogue (<who>) at <seconds>: \"…\", Offscreen at <seconds> (<effect>): \"…\" or Action at <seconds>: …", line)
	}
	at, _ := strconv.ParseFloat(m[3], 64)
	t := timedLine{kind: strings.ToLower(m[1]), who: strings.TrimSpace(m[2]), at: at}
	text := strings.TrimSpace(m[5])
	if t.kind != "action" {
		if len(text) < 2 || text[0] != '"' || text[len(text)-1] != '"' {
			return fmt.Errorf("the %s line at %s needs its text in double quotes", t.kind, m[3])
		}
		text = text[1 : len(text)-1]
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("the %s line at %s has no text", t.kind, m[3])
	}
	t.text = strings.TrimSpace(text)
	if t.kind != "offscreen" && strings.TrimSpace(m[4]) != "" {
		return fmt.Errorf("the brackets after the time are for Offscreen lines: %q", m[4])
	}
	for _, tok := range strings.Split(m[4], ",") {
		tok = strings.TrimSpace(tok)
		switch low := strings.ToLower(tok); {
		case tok == "":
		case low == "radio" || low == "phone" || low == "megaphone":
			t.effect = low
		case low == "male" || low == "female":
			t.gender = low
		case strings.HasPrefix(low, "voice "):
			t.voice = strings.TrimSpace(tok[len("voice "):])
		default:
			return fmt.Errorf("%q in the brackets of an Offscreen line is not an effect (radio, phone, megaphone), male, female or voice <chatbox voice>", tok)
		}
	}
	s.timedLines = append(s.timedLines, t)
	report.Mapped = append(report.Mapped, fmt.Sprintf("%s at %v ← %q", t.kind, t.at, t.text))
	return nil
}

// offscreenPhrase is how a voice that is not on screen is described to the video model (the form measured in task 2.0 of import-timed-shot-prompt).
func offscreenPhrase(gender, effect string) string {
	v := "An off-screen voice"
	switch gender {
	case "male":
		v = "An off-screen male voice"
	case "female":
		v = "An off-screen female voice"
	}
	switch effect {
	case "radio":
		v += " through a small studio speaker, low-fidelity radio texture,"
	case "phone":
		v += " heard over a telephone,"
	case "megaphone":
		v += " through a megaphone,"
	}
	return strings.TrimRight(v, ",")
}

func capitalize(w string) string {
	if w == "" {
		return ""
	}
	return strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
}

func quoteLine(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), `"`, "'") }

// The pace of a voice made by the video model. It says about calmWordsPerSecond on its own; asked to speak fast it was measured to say 18 words whole in a 5 s clip
// (openspec change shot-prompt-from-video), so the lines of a clip that need more than the calm pace ask for it.
const calmWordsPerSecond, speechBreath = 2.5, 0.3

// fastSpeech says the lines the video model says in this clip do not fit its length at a calm pace.
func (s *sceneSettings) fastSpeech() bool {
	words := 0
	for _, t := range s.timedLines {
		if t.kind == "dialogue" || (t.kind == "offscreen" && t.voice == "") {
			words += len(strings.Fields(t.text))
		}
	}
	return s.duration > 0 && float64(words) > calmWordsPerSecond*(s.duration-speechBreath)+1e-6
}

// takeDialogueText is the narration the timed Dialogue lines of an entry become when the video model does not say them: the lines in order, the times ignored.
func (s *sceneSettings) takeDialogueText() string {
	var said []string
	for _, t := range s.timedLines {
		if t.kind == "dialogue" {
			said = append(said, t.text)
		}
	}
	return strings.Join(said, " ")
}

// applyTakes completes the scenes of the entries that carry the lines of a take, once all the entries are known (the speech is the project's, and the pictures
// and the clips the entries name are other entries). The entries that cannot be are rejected with the reason.
func (r *Result) applyTakes(ok []parsed, opts Options) ([]parsed, error) {
	var speaking, quiet []string
	any := false
	for _, p := range ok {
		if p.set.hasTake() {
			any = true
		}
		if p.set.speech {
			speaking = append(speaking, p.entry.ID)
		} else {
			quiet = append(quiet, p.entry.ID)
		}
	}
	if !any {
		return ok, nil
	}
	if len(speaking) > 0 && len(quiet) > 0 {
		return nil, fmt.Errorf("import: Speech: model is on %s and not on %s: the video model says the lines of the whole project or of none of it (put the line on every entry or take it out)", idList(speaking), idList(quiet))
	}
	engine := config.Animate{}
	if opts.Animate != nil {
		engine = *opts.Animate
	}
	if len(speaking) > 0 {
		a := config.Animate{Engine: config.EngineLTX, ModelAudio: true, ModelAudioSpeech: true}
		if opts.Animate != nil && opts.Animate.IsLTX() {
			a = *opts.Animate
			a.ModelAudio, a.ModelAudioSpeech = true, true
		}
		engine = a
		r.Config.Defaults.Animate = &a
		res := a.Resolved()
		if r.Config.Defaults.Resolution == "" {
			r.Config.Defaults.Resolution = res.Resolution
		}
		if r.Config.Defaults.FPS == 0 {
			r.Config.Defaults.FPS = res.FPS
		}
	}
	index := map[string]int{}
	for i, p := range ok {
		index[p.entry.ID] = i
	}
	var kept []parsed
	for i := range ok {
		p := &ok[i]
		if why := r.takeScene(p, ok, index, i, engine); why != "" {
			p.report.Rejected = why
			r.Reports = append(r.Reports, p.report)
			r.Rejected++
			continue
		}
		kept = append(kept, *p)
	}
	return kept, nil
}

func idList(ids []string) string {
	if len(ids) > 8 {
		return strings.Join(ids[:8], ", ") + fmt.Sprintf(" and %d more", len(ids)-8)
	}
	return strings.Join(ids, ", ")
}

// takeScene writes the take lines of one entry into its scene; it answers why the entry cannot be, or "".
func (r *Result) takeScene(p *parsed, all []parsed, index map[string]int, idx int, engine config.Animate) string {
	s, sc, rep := &p.set, &p.scene, &p.report
	if !s.hasTake() {
		return ""
	}
	if s.image != "" && s.editFrom != "" {
		return "Image and Edit from on the same entry: the first picture is the file or the file edited, not both"
	}
	if s.after != "" && s.endsOn != "" {
		return "After and Ends on on the same entry: a clip that goes on from another cannot end on a picture"
	}
	if s.refresh != "" && s.after == "" {
		return "Refresh refreshes the frame an entry goes on from: it needs After"
	}
	if s.after != "" && (s.image != "" || s.editFrom != "") {
		return "After takes the first picture from the entry it goes on from: the entry cannot have Image or Edit from"
	}
	sc.Image, sc.Retouch, sc.DependsOn, sc.Refresh, sc.EndFrom = s.image, s.editFrom, s.after, s.refresh, s.endsOn

	if s.after != "" {
		j, found := index[s.after]
		switch {
		case !found:
			return fmt.Sprintf("After %q is not an entry of the dataset", s.after)
		case j >= idx:
			return fmt.Sprintf("After %q must be an entry before this one", s.after)
		}
	}
	if s.endsOn != "" {
		j, found := index[s.endsOn]
		switch {
		case !found:
			return fmt.Sprintf("Ends on %q is not an entry of the dataset", s.endsOn)
		case j <= idx:
			return fmt.Sprintf("Ends on %q must be an entry after this one", s.endsOn)
		case all[j].set.image != "" || all[j].set.after != "":
			return fmt.Sprintf("Ends on %q must be an entry that draws its own picture (no Image or After)", s.endsOn)
		}
	}

	// the lines at a time and the movement prompt
	lines := append([]timedLine(nil), s.timedLines...)
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].at < lines[j].at })
	var beats []string
	fast := s.fastSpeech()
	for _, t := range lines {
		switch t.kind {
		case "action":
			beats = append(beats, strings.TrimRight(strings.TrimSpace(t.text), ". "))
		case "dialogue":
			if !s.speech {
				continue // the narration says it (see mapScenes)
			}
			who := t.who
			if who == "" {
				who = "The person"
			}
			in := ""
			if s.speechLang != "" {
				in = ", in " + s.speechLang
			}
			said := "says clearly" + in
			if fast {
				said = "speaks very fast, without any pause," + in + " and says"
			}
			beats = append(beats, fmt.Sprintf("%s %s: \"%s\"", who, said, quoteLine(t.text)))
		case "offscreen":
			switch {
			case t.voice != "":
				if !s.speech {
					return fmt.Sprintf("the Offscreen line at %v has a voice of its own, which is mixed over the model's audio: it needs Speech: model", t.at)
				}
				sc.OffscreenLines = append(sc.OffscreenLines, config.OffscreenLine{Text: t.text, Voice: t.voice, At: t.at, Effect: t.effect})
			case s.speech:
				said := "says"
				if fast {
					said = "speaks very fast, without any pause, and says"
				}
				beats = append(beats, fmt.Sprintf("%s %s: \"%s\"", offscreenPhrase(t.gender, t.effect), said, quoteLine(t.text)))
			default:
				rep.Discarded = append(rep.Discarded, fmt.Sprintf("Offscreen at %v %q: it needs Speech: model (or a voice of its own)", t.at, t.text))
			}
		}
	}
	if s.speech && (len(beats) > 0 || sc.Animate || len(sc.OffscreenLines) > 0) {
		prompt := strings.TrimSpace(sc.MotionPrompt)
		if len(beats) > 0 {
			prompt = strings.TrimRight(prompt, ". ")
			if prompt != "" {
				prompt += ". "
			}
			prompt += strings.Join(beats, ". Then ") + "."
		}
		if !strings.HasSuffix(prompt, takeSteadyFace) {
			prompt += " " + takeSteadyFace
		}
		sc.Animate, sc.MotionPrompt = true, strings.TrimSpace(prompt)
		rep.Mapped = append(rep.Mapped, fmt.Sprintf("motion_prompt ← %d chars (the lines in order)", len(sc.MotionPrompt)))
	} else if len(beats) > 0 {
		prompt := strings.Join(beats, ". Then ") + "."
		if sc.MotionPrompt != "" {
			prompt = strings.TrimRight(sc.MotionPrompt, ". ") + ". " + prompt
		}
		sc.Animate, sc.MotionPrompt = true, prompt
	}
	if len(sc.OffscreenLines) > 0 && !sc.Animate {
		return "the Offscreen lines are mixed over the clip: the entry needs a Motion line"
	}
	if (s.after != "" || s.endsOn != "") && !sc.Animate {
		return "After and Ends on join animated clips: the entry needs a Motion line"
	}

	// how long the clip lasts
	if s.duration > 0 {
		if sc.TTSText != "" {
			rep.Discarded = append(rep.Discarded, fmt.Sprintf("Duration %v: the scene has a dialogue, so its length is the narration's", s.duration))
			return ""
		}
		fps := float64(engine.Resolved().FPS)
		if fps <= 0 {
			return "the frame rate of the animation engine is not known"
		}
		longest := engine.MeasuredClipSeconds()
		secs := math.Round(s.duration*fps) / fps
		if secs <= 0 {
			secs = 1 / fps
		}
		if sc.Animate {
			if longest > 0 && secs > longest+1e-9 {
				return fmt.Sprintf("Duration %v s is longer than the %.2f s that the engine makes in one clip: cut the entry in two", s.duration, longest)
			}
			fit, err := engine.FitClip(secs, longest)
			if err != nil {
				return err.Error()
			}
			length := float64(fit.Frames) / float64(fit.FPS)
			sc.SilenceSeconds = &length
			sc.Animation = &config.SceneAnimation{Frames: fit.Frames}
			rep.Mapped = append(rep.Mapped, fmt.Sprintf("animation.frames ← %d (Duration %v s at %d fps)", fit.Frames, s.duration, fit.FPS))
		} else {
			v := s.duration
			sc.SilenceSeconds = &v
			rep.Mapped = append(rep.Mapped, fmt.Sprintf("silence_seconds ← %v (Duration)", v))
		}
	}
	return ""
}
