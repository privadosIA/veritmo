package story

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"veritmo/internal/speech/tts"
)

// SpeakerInfo is one speaker of a voice that holds several (Piper's speaker_id_map); Gender is what the voice's metadata says of it, or empty.
type SpeakerInfo struct {
	ID     int    `json:"id"`
	Name   string `json:"name,omitempty"`
	Gender string `json:"gender,omitempty"`
}

// VoiceInfo is an installed Piper voice and what is known of it: File is how a project names it (voices/es_ES-davefx-medium.onnx), Language the code of its
// language (es_ES), Gender what its metadata says of its voice (GenderFemale, GenderMale or empty when nothing says) and Speakers the speakers of a voice with
// several, each with its own gender.
type VoiceInfo struct {
	File     string        `json:"file"`
	Language string        `json:"language"`
	Gender   string        `json:"gender,omitempty"`
	Speakers []SpeakerInfo `json:"speakers,omitempty"`
}

// Candidate is a voice a character can have: a voice and one of its speakers.
type Candidate struct {
	Voice    string `json:"voice"`
	Speaker  int    `json:"speaker,omitempty"`
	Gender   string `json:"gender,omitempty"`
	Language string `json:"language"`
	// Label says what it is, for a person who chooses.
	Label string `json:"label"`
	// Engine is the engine that speaks a voice cloned from a clip (chatterbox, qwen3); empty for a Piper voice.
	Engine string `json:"engine,omitempty"`
}

// Candidates are the voices a story in the language can use: each installed voice of the language (one entry per speaker for a voice with several), the ones
// of the exact language first.
func Candidates(infos []VoiceInfo, language string) []Candidate {
	var out []Candidate
	for _, v := range infos {
		if languageScore(language, v.Language) == 0 {
			continue
		}
		base := baseName(v.File)
		if len(v.Speakers) < 2 {
			out = append(out, Candidate{Voice: v.File, Gender: v.Gender, Language: v.Language, Label: base})
			continue
		}
		for _, sp := range v.Speakers {
			name := sp.Name
			if name == "" {
				name = fmt.Sprint(sp.ID)
			}
			g := sp.Gender
			if g == "" {
				g = v.Gender
			}
			out = append(out, Candidate{Voice: v.File, Speaker: sp.ID, Gender: g, Language: v.Language, Label: base + " (" + name + ")"})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		si, sj := languageScore(language, out[i].Language), languageScore(language, out[j].Language)
		if si != sj {
			return si > sj
		}
		return out[i].Label < out[j].Label
	})
	return out
}

// Offered are the candidates of a language by gender, to offer apart: the voices that are female, those that are male and those nothing says anything of.
type Offered struct {
	Female   []Candidate `json:"female"`
	Male     []Candidate `json:"male"`
	Unspoken []Candidate `json:"unspecified"`
	// Chatbox are the voices of the library of reference voices (cloned from a clip), one for each engine that can speak them; the person chooses them,
	// Assign never does.
	Chatbox []Candidate `json:"chatbox"`
}

// Offer groups the candidates by the gender of their metadata.
func Offer(infos []VoiceInfo, language string) Offered {
	o := Offered{Female: []Candidate{}, Male: []Candidate{}, Unspoken: []Candidate{}, Chatbox: []Candidate{}}
	for _, c := range Candidates(infos, language) {
		switch c.Gender {
		case GenderFemale:
			o.Female = append(o.Female, c)
		case GenderMale:
			o.Male = append(o.Male, c)
		default:
			o.Unspoken = append(o.Unspoken, c)
		}
	}
	return o
}

// Assignment is the voices given to a cast: the voice of each member by name, the members for whom no voice of the language is installed and what the person
// should know of the choice.
type Assignment struct {
	Voices  map[string]Voice `json:"voices"`
	Missing []string         `json:"missing,omitempty"`
	Notes   []string         `json:"notes,omitempty"`
}

// Assign gives each member of the cast a voice of the story's language: one that matches the gender the story says of them (Treatment.Genders) when there is
// one, and a voice no other member has when there is one. It never reads the gender from a name. A member for whom nothing of the language is installed is in
// Missing, and a choice that is not what the story says (a voice of the other gender, a voice two members share) is in Notes.
func Assign(t Treatment, infos []VoiceInfo, language string) Assignment {
	a := Assignment{Voices: map[string]Voice{}}
	cands := Candidates(infos, language)
	used := map[string]int{}
	key := func(c Candidate) string { return fmt.Sprintf("%s#%d", c.Voice, c.Speaker) }
	for _, m := range t.Cast {
		want := t.Genders[m.Name]
		best, bestScore := -1, -1
		for i, c := range cands {
			score := languageScore(language, c.Language) * 100
			switch {
			case want == "" || c.Gender == want:
				score += 30
			case c.Gender == "":
				score += 20
			}
			if used[key(c)] == 0 {
				score += 10
			}
			if score > bestScore {
				best, bestScore = i, score
			}
		}
		if best < 0 {
			a.Missing = append(a.Missing, m.Name)
			continue
		}
		c := cands[best]
		a.Voices[m.Name] = Voice{Voice: c.Voice, Speaker: c.Speaker}
		if want != "" && c.Gender != "" && c.Gender != want {
			a.Notes = append(a.Notes, fmt.Sprintf("%s is %s in the story and no %s voice is installed: they have %s (%s)", m.Name, want, want, c.Label, c.Gender))
		}
		if used[key(c)] > 0 {
			a.Notes = append(a.Notes, fmt.Sprintf("%s shares the voice %s with another character: install more voices of the language to tell them apart", m.Name, c.Label))
		}
		used[key(c)]++
	}
	return a
}

// CheckVoices says what is wrong with the voices of a story: a speaking member with none, or with a voice that is not installed.
func CheckVoices(t Treatment, plan Plan, voices map[string]Voice, infos []VoiceInfo) []string {
	installed := map[string]bool{}
	for _, v := range infos {
		installed[v.File] = true
	}
	speaks := map[string]bool{}
	for _, b := range plan.Beats {
		for _, l := range b.Lines {
			speaks[strings.ToLower(strings.TrimSpace(l.Who))] = true
		}
	}
	var out []string
	for _, m := range t.Cast {
		if !speaks[strings.ToLower(strings.TrimSpace(m.Name))] {
			continue
		}
		v, ok := voices[m.Name]
		switch {
		case !ok || v.Voice == "":
			out = append(out, fmt.Sprintf("%s speaks and has no voice", m.Name))
		case !installed[v.Voice]:
			out = append(out, fmt.Sprintf("the voice %s of %s is not installed", v.Voice, m.Name))
		}
	}
	return out
}

// languageScore is how well a voice's language is the story's: 2 for the same code (es_MX and es_MX), 1 for the same language (es and es_MX, es_MX and es_ES),
// 0 for another.
func languageScore(story, voice string) int {
	s, v := normLang(story), normLang(voice)
	if s == "" || v == "" {
		return 0
	}
	if s == v {
		return 2
	}
	if family(s) == family(v) {
		return 1
	}
	return 0
}

func normLang(l string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(l), "-", "_"))
}

func family(l string) string { return strings.SplitN(l, "_", 2)[0] }

func baseName(file string) string {
	if i := strings.LastIndex(file, "/"); i >= 0 {
		file = file[i+1:]
	}
	return strings.TrimSuffix(file, ".onnx")
}

// ReadVoices lists the Piper voices installed in dir (each .onnx with its companion .onnx.json) as VoiceInfo, named prefix+file (how a project refers to them).
// The language is the one the voice's own config says (or its file name's, es_ES-davefx-medium); the gender of a whole voice comes from gender (the catalog's card,
// by file name; nil for none) and that of a speaker of a voice with several from the name its config gives it (M, F, male, female).
func ReadVoices(dir, prefix string, gender func(file string) string) []VoiceInfo {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []VoiceInfo
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".onnx") || e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name+".json")); err != nil {
			continue // a voice without its config does not run
		}
		v := VoiceInfo{File: prefix + name, Language: voiceLanguage(filepath.Join(dir, name))}
		if gender != nil {
			v.Gender = gender(name)
		}
		for _, sp := range tts.Speakers(filepath.Join(dir, name)) {
			g := ""
			switch strings.ToLower(sp.Name) {
			case "m", "male":
				g = GenderMale
			case "f", "female":
				g = GenderFemale
			}
			v.Speakers = append(v.Speakers, SpeakerInfo{ID: sp.ID, Name: sp.Name, Gender: g})
		}
		out = append(out, v)
	}
	return out
}

func voiceLanguage(onnx string) string {
	if raw, err := os.ReadFile(onnx + ".json"); err == nil {
		var cfg struct {
			Language struct {
				Code string `json:"code"`
			} `json:"language"`
		}
		if json.Unmarshal(raw, &cfg) == nil && cfg.Language.Code != "" {
			return cfg.Language.Code
		}
	}
	base := filepath.Base(onnx)
	if i := strings.Index(base, "-"); i > 0 {
		return base[:i]
	}
	return ""
}
