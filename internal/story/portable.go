package story

import (
	"encoding/json"
	"fmt"
)

// ParseState reads a state file that came from somewhere else (a project package): a version this server does not read, or JSON that is not a state, is an error.
// The state of a project of this server is read by Load.
func ParseState(raw []byte) (State, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", File, err)
	}
	if head.Version != 0 && head.Version != 1 {
		return State{}, fmt.Errorf("%s is of version %d and this server reads version 1", File, head.Version)
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return State{}, fmt.Errorf("%s cannot be read: %w", File, err)
	}
	s.Version = 1
	return s, nil
}

// Pictures are the files of the cast and of the costumes a state names, each as the folder it is in and its name: what a package must carry for the story step to
// show them.
func (s State) Pictures() (cast, costumes []string) {
	if s.Treatment == nil {
		return nil, nil
	}
	for _, m := range s.Treatment.Cast {
		if m.Reference != "" {
			cast = append(cast, m.Reference)
		}
	}
	for _, c := range s.Treatment.Costumes {
		if c.Reference != "" {
			costumes = append(costumes, c.Reference)
		}
	}
	return cast, costumes
}

// Portable makes a state that was written in one project fit for another, and says what it changed. The only thing a state names that lives outside its project is
// the score: a song of another project (project, track, variant) or the run that was making it. It becomes bgm, the source of the package the film plays under its
// dialogue ("" when the package carries none), or else a score the film goes without, with the reason; a score that was only asked for (generate, with nothing made
// yet) and a score that is a source of the project are kept as they are. Everything else (the voices included: the machine may not have them, and the story step
// says so) is kept.
func Portable(s State, bgm string) (State, []string) {
	sc := s.Score
	if sc == nil || (sc.Project == "" && sc.Track == "" && sc.RunID == "") {
		return s, nil
	}
	if bgm != "" {
		s.Score = &Score{File: bgm}
		return s, []string{fmt.Sprintf("the score was a song of another project: it is now the file %s of the package", bgm)}
	}
	reason := "the score was a song of another project and the package does not carry its music"
	s.Score = &Score{Left: reason}
	return s, []string{reason + ": the film is made without music until one is chosen"}
}
