package workspace

// packagestory.go is the story of a film in a project package (change story-in-package): what the preview says of it and what the confirmation writes.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"veritmo/internal/project/config"
	"veritmo/internal/project/importer"
	"veritmo/internal/speech/tts"
	"veritmo/internal/story"
)

// storySummary is what a package says of the story it brings.
type storySummary struct {
	// Cast are the names of the people of the story; Beats how many beats it has.
	Cast  []string `json:"cast"`
	Beats int      `json:"beats"`
	// The approvals the story had when it was exported.
	TreatmentApproved bool `json:"treatment_approved"`
	BeatsApproved     bool `json:"beats_approved"`
	CastApproved      bool `json:"cast_approved"`
	// Score says what music the film will have: "file <name>", "left out: <why>", "to be made" or "" when the story has none.
	Score string `json:"score"`
	// MissingVoices are the voices of the story this machine does not have (the story step offers installed ones).
	MissingVoices []string `json:"missing_voices"`
}

// packageStory reads the story a package brings. usable says it can be written to a project: it parses, it is of a version this server reads and every picture it
// names is in the package; what keeps it from being usable is in problems. The state is already made portable (story.Portable). A package without a story has
// none of it all.
func (h *Handler) packageStory(pc *packageContent, cfg *config.Config) (st story.State, summary *storySummary, problems []string, usable bool) {
	if pc.story == nil {
		return story.State{}, nil, nil, false
	}
	st, err := story.ParseState(pc.story)
	if err != nil {
		return story.State{}, nil, []string{"the story of the package cannot be read: " + err.Error()}, false
	}
	cast, costumes := st.Pictures()
	for _, f := range cast {
		if _, ok := pc.storyPics["cast/"+f]; !ok {
			problems = append(problems, fmt.Sprintf("the story's cast picture %s is not in the package", f))
		}
	}
	for _, f := range costumes {
		if _, ok := pc.storyPics["costumes/"+f]; !ok {
			problems = append(problems, fmt.Sprintf("the story's costume picture %s is not in the package", f))
		}
	}
	bgm := ""
	if cfg != nil && cfg.BGM != nil && cfg.BGM.File != "" {
		if _, ok := pc.sources[cfg.BGM.File]; ok {
			bgm = cfg.BGM.File
		}
	}
	st, _ = story.Portable(st, bgm)
	sum := &storySummary{Cast: []string{}, MissingVoices: []string{}}
	if t := st.Treatment; t != nil {
		for _, m := range t.Cast {
			sum.Cast = append(sum.Cast, m.Name)
		}
		sum.TreatmentApproved, sum.CastApproved = t.Approved, t.CastApproved
	}
	if st.Plan != nil {
		sum.Beats, sum.BeatsApproved = len(st.Plan.Beats), st.Plan.Approved
	}
	switch sc := st.Score; {
	case sc == nil:
	case sc.File != "":
		sum.Score = "file " + sc.File
	case sc.Left != "":
		sum.Score = "left out: " + sc.Left
	default:
		sum.Score = "to be made"
	}
	seen := map[string]bool{}
	for _, v := range st.Voices {
		if v.Voice == "" || seen[v.Voice] {
			continue
		}
		seen[v.Voice] = true
		file := filepath.Join(h.host.AssetsRoot(), filepath.FromSlash(v.Voice))
		if ref, err := tts.ParseChatbox(v.Voice); err == nil {
			// a voice cloned from a clip is in the library of reference voices of this machine (the package carries its name, never the clip)
			file = filepath.Join(h.host.AssetsRoot(), "chatbox-voices", ref.ID, "voice.json")
		}
		if _, err := os.Stat(file); err != nil {
			sum.MissingVoices = append(sum.MissingVoices, v.Voice)
		}
	}
	sort.Strings(sum.MissingVoices)
	return st, sum, problems, len(problems) == 0
}

// writePackageStory writes the story of a package into the project's folder: the state (already portable) and its pictures, one by one.
func (h *Handler) writePackageStory(id string, pc *packageContent, st story.State) error {
	dir := filepath.Join(h.ProjectDir(id), importer.StoryDir)
	if err := st.Save(dir); err != nil {
		return err
	}
	for key, f := range pc.storyPics {
		dst := filepath.Join(dir, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := copyEntry(f, key, dst); err != nil {
			return err
		}
	}
	return nil
}
