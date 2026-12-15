package music

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/music/director"
)

// a model that says where it runs through the assistant it is
type countingChat struct{ progress [][2]int }

func (c *countingChat) Chat(context.Context, string, string, int) (string, error) { return "x", nil }
func (c *countingChat) Progress(done, of int)                                     { c.progress = append(c.progress, [2]int{done, of}) }

func TestTheRunSaysHowFarItIsAndHowLongItHasLeft(t *testing.T) {
	inner := &countingChat{}
	work := &directWork{task: "prompts", started: time.Now().Add(-100 * time.Second)}
	chat := trackedChat{inner, work}
	chat.Progress(0, 10)
	if s := work.snapshot(time.Now()); s.Done != 0 || s.Of != 10 || s.SecondsLeft != 0 || s.Task != "prompts" || s.Seconds < 99 {
		t.Errorf("before the first batch there is no estimate: %+v", s)
	}
	// 4 of 10 pieces took 40 s of the pieces' own time (the load of the model before is not counted): 60 s left
	work.mu.Lock()
	work.begun = time.Now().Add(-40 * time.Second)
	work.mu.Unlock()
	chat.Progress(4, 10)
	s := work.snapshot(time.Now())
	if s.Done != 4 || s.SecondsLeft < 59 || s.SecondsLeft > 61 {
		t.Errorf("%+v", s)
	}
	if len(inner.progress) != 2 || inner.progress[1] != [2]int{4, 10} {
		t.Errorf("the model under it hears the progress too: %v", inner.progress)
	}
	chat.Progress(10, 10)
	if s := work.snapshot(time.Now()); s.SecondsLeft != 0 {
		t.Errorf("nothing left: %+v", s)
	}
}

func TestTheRunKeepsWhereTheModelRunsAndHowFast(t *testing.T) {
	work := &directWork{started: time.Now()}
	a := &assist.Assistant{Model: "qwen3:27b", Device: assist.DeviceGPU, Chosen: assist.DeviceGPU, Placed: assist.PlacedCPU, Why: "w", Notice: "it runs on the CPU", TokensPerSecond: 5}
	work.note(a)
	s := work.snapshot(time.Now())
	if s.Where != assist.PlacedCPU || s.Notice == "" || s.TokensPerSecond != 5 {
		t.Errorf("%+v", s)
	}
	// a later call that did not measure does not wipe the speed
	a.TokensPerSecond = 0
	work.note(a)
	if s := work.snapshot(time.Now()); s.TokensPerSecond != 5 {
		t.Errorf("%+v", s)
	}
}

func TestTheAnswerOfADirectorRunCarriesWhereTheModelRan(t *testing.T) {
	h := &Handler{}
	a := &assist.Assistant{Model: "qwen3:27b", Host: "http://127.0.0.1:1", Device: assist.DeviceGPU, Chosen: assist.DeviceGPU, Placed: assist.PlacedSplit, Notice: "part of it runs on the CPU", TokensPerSecond: 31}
	rec := httptest.NewRecorder()
	h.answerDirection(rec, directedSong{}, director.Direction{}, askChatter{a: a, provider: "ollama"})
	var out directionResponse
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Placement == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if p := out.Placement; p.Placed != assist.PlacedSplit || !p.Reload || p.TokensPerSecond != 31 || p.Notice == "" {
		t.Errorf("%+v", p)
	}
	// a person that asks while a run goes sees the run
	dir := t.TempDir()
	work := &directWork{task: "prompts", started: time.Now()}
	directingNow.Store(dir, work)
	defer directingNow.Delete(dir)
	rec = httptest.NewRecorder()
	h.answerDirection(rec, directedSong{dir: dir}, director.Direction{})
	out = directionResponse{}
	if json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Working == nil || out.Working.Task != "prompts" || out.Placement != nil {
		t.Errorf("%s", rec.Body)
	}
}
