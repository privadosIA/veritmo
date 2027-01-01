package server

// core_fit.go: what the server gives the status of a model on this machine (capability.Fit): the machine, and whether the program of a service is there.

import (
	"context"
	"slices"
	"time"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/capability"
	"veritmo/internal/platform/machine"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/server/modelcat"
	"veritmo/internal/setup"
)

// machineNow is this machine as the installer reads it: the total RAM (in a container the container's) and the cards. It is read once a minute.
func (s *Server) machineNow() machine.Machine {
	s.machineMu.Lock()
	defer s.machineMu.Unlock()
	if s.machineAt.IsZero() || time.Since(s.machineAt) > time.Minute {
		read := s.machineOf
		if read == nil {
			read = machine.Detect
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s.machineVal, s.machineAt = read(ctx), time.Now()
	}
	return s.machineVal
}

// serviceMissing says the program of a service generator is not installed by any of the ways it can run (the .NET service, the container image).
func (s *Server) serviceMissing(kind string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, ok := s.music.Engines(ctx)[kind]
	if !ok || a.Available {
		return false
	}
	if len(a.Backends) == 0 {
		return a.Reason == musicsvc.ReasonNoService
	}
	for _, b := range a.Backends {
		if !slices.Contains(b.Missing, musicsvc.MissingService) && !slices.Contains(b.Missing, musicsvc.MissingImage) && !slices.Contains(b.Missing, musicsvc.MissingDocker) {
			return false // one way of running it has its program
		}
	}
	return true
}

// modelsSummary is what the models of a folder do on this machine, in a line and with the detail behind it: the folder is read for names and sizes only (never
// a file's content) and gives up after a few seconds if it does not answer. nil when it cannot be read or holds nothing to say.
func (s *Server) modelsSummary(dir string) *capability.Summary {
	f := setup.InspectFound(dir, SetupCatalog(), nil, foundBudget)
	if f == nil || f.Error != "" && len(f.Items) == 0 && len(f.Incomplete) == 0 {
		return nil
	}
	m := s.machineNow()
	byID := map[string]modelcat.Entry{}
	for _, e := range catalog {
		byID[e.ID] = e
	}
	var items []capability.SummaryItem
	add := func(fm setup.FoundModel, incomplete bool) {
		e, ok := byID[fm.ID]
		if !ok {
			return
		}
		e.Installed, e.Incomplete, e.MissingFiles = !incomplete, incomplete, fm.Missing
		items = append(items, capability.SummaryItem{ID: fm.ID, Name: fm.Name, NameEN: fm.NameEN, Fit: s.models.FitOf(e, m)})
	}
	for _, fm := range f.Items {
		add(fm, false)
	}
	for _, fm := range f.Incomplete {
		add(fm, true)
	}
	sum := capability.Summarize(items, f.OthersCount)
	return &sum
}

// ageJudgeMissing says there is no local model to check the age of what is uploaded, which the tool of motion control needs. The judge is looked for once a
// minute (it asks the model service what it has).
func (s *Server) ageJudgeMissing() bool {
	s.judgeMu.Lock()
	defer s.judgeMu.Unlock()
	if s.judgeAt.IsZero() || time.Since(s.judgeAt) > time.Minute {
		ready := s.ageJudge
		if ready == nil {
			ready = describe.FromEnv().JudgeReady
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		s.judgeGone, s.judgeAt = ready(ctx) != nil, time.Now()
	}
	return s.judgeGone
}
