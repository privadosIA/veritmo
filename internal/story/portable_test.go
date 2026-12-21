package story

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseStateRefusesWhatItDoesNotRead(t *testing.T) {
	if _, err := ParseState([]byte(`{"version": 2}`)); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Errorf("another version: %v", err)
	}
	if _, err := ParseState([]byte(`not json`)); err == nil {
		t.Error("not JSON")
	}
	s, err := ParseState([]byte(`{"input": {"text": "x", "mode": "narrative", "language": "es"}}`))
	if err != nil || s.Version != 1 || s.Input.Text != "x" {
		t.Errorf("a state without version is read as version 1: %v %+v", err, s)
	}
}

func TestPicturesAreTheOnesTheStateNames(t *testing.T) {
	tr := approved(t)
	tr.Cast[0].Reference = "luna.png"
	tr.Costumes[0].Reference = "luna-pier-0123.png"
	cast, costumes := State{Treatment: &tr}.Pictures()
	if len(cast) != 1 || cast[0] != "luna.png" || len(costumes) != 1 || costumes[0] != "luna-pier-0123.png" {
		t.Errorf("%v %v", cast, costumes)
	}
	if c, k := (State{}).Pictures(); c != nil || k != nil {
		t.Error("no treatment, no pictures")
	}
}

func TestPortableScore(t *testing.T) {
	other := State{Score: &Score{Generate: true, Project: "film-score", Track: "score", Variant: 1, RunID: "run-1", Prompt: "calm"}}
	got, notes := Portable(other, "score.mp3")
	if got.Score == nil || got.Score.File != "score.mp3" || got.Score.Project != "" || got.Score.RunID != "" || got.Score.Generate || len(notes) != 1 {
		t.Errorf("a song of another project becomes the package's score: %+v %v", got.Score, notes)
	}
	got, notes = Portable(other, "")
	if got.Score == nil || got.Score.Left == "" || got.Score.File != "" || len(notes) != 1 || !strings.Contains(notes[0], "without music") {
		t.Errorf("with no file the film goes without music and says why: %+v %v", got.Score, notes)
	}
	for name, s := range map[string]State{
		"none":       {},
		"asked":      {Score: &Score{Generate: true}},
		"source":     {Score: &Score{File: "song.mp3"}},
		"left out":   {Score: &Score{Generate: true, Left: "no music engine"}},
		"voices too": {Score: nil, Voices: map[string]Voice{"Luna": {Voice: "voices/x.onnx"}}},
	} {
		got, notes := Portable(s, "score.mp3")
		a, _ := json.Marshal(s)
		b, _ := json.Marshal(got)
		if string(a) != string(b) || notes != nil {
			t.Errorf("%s: kept as it is, got %s %v", name, b, notes)
		}
	}
}
