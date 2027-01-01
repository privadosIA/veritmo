// Package agecheck plugs the model that judges the age and the light people detector into the gate of internal/platform/agegate (openspec change
// check-age-of-uploads). The server and the command line install what it builds.
package agecheck

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
	"veritmo/internal/video/videovision"
)

// New is the gate of a program: records (nil: kept in memory, so everything uploaded is looked at again), the detector of the vision service
// that services runs (nil: none, and the judge looks at everything) and the verified model as the judge.
func New(records agegate.Store, services *musicsvc.ServiceHost) *agegate.Gate {
	g := &agegate.Gate{Judge: judge{}, Runner: runner.NewExecRunner(), Store: records}
	if services != nil {
		models, err := filepath.Abs(videovision.WeightsDir)
		if err == nil {
			g.Detector = &detector{engine: videovision.Engine{Runner: g.Runner, Models: models, Services: services}}
		}
	}
	return g
}

type judge struct{}

func (judge) ID(ctx context.Context) (string, error) { return describe.FromEnv().JudgeID(ctx) }

func (judge) Judge(ctx context.Context, sets ...[][]byte) (agegate.Verdict, error) {
	return verdict(describe.FromEnv().CheckPictureSets(ctx, sets...))
}

// verdict is what the gate is told of the answer of the judge. A model that will not answer cannot judge: it is doubt (design D5).
func verdict(err error) (agegate.Verdict, error) {
	var refused *describe.RefusedError
	switch {
	case err == nil:
		return agegate.Adult, nil
	case errors.Is(err, describe.ErrAgeUnclear):
		return agegate.Unsure, nil
	case errors.Is(err, describe.ErrMinor):
		return agegate.Minor, nil
	case errors.Is(err, describe.ErrRefused), errors.As(err, &refused):
		return agegate.Unsure, nil
	}
	return "", err
}

// detector asks the vision service. It starts it when it is installed and not running; one that does not answer is doubt, and the judge looks.
type detector struct {
	engine videovision.Engine
	mu     sync.Mutex
}

func (d *detector) Version() string { return videovision.PeopleVersion }

// startWait bounds the wait for a service that is started for the check.
const startWait = 60 * time.Second

func (d *detector) People(ctx context.Context, files []string) ([]float64, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if missing := videovision.Missing(d.engine.Models, videovision.PeopleFile); len(missing) > 0 {
		return nil, reason.Missing(videovision.PeopleFile, "model", "", fmt.Errorf("the people detector is not installed: %s is missing", missing[0]))
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	core := d.engine.Detector()
	core.StartTimeout, core.PollEvery = startWait, 200*time.Millisecond
	client, err := core.Open(ctx) // a service started here is left running: a video tool may be using it by the time this check ends
	if err != nil {
		return nil, err
	}
	// the gate writes the frames of one file in a folder of their own
	version, scores, err := videovision.People(ctx, client, filepath.Dir(files[0]))
	if err != nil {
		return nil, err
	}
	if version != videovision.PeopleVersion {
		return nil, fmt.Errorf("the vision service has another people detector (%s): build it again", version)
	}
	out := make([]float64, len(files))
	for i, f := range files {
		s, ok := scores[filepath.Base(f)]
		if !ok {
			return nil, fmt.Errorf("the people detector did not answer for %s", filepath.Base(f))
		}
		out[i] = s
	}
	return out, nil
}
