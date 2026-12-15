package config

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSceneLipsync_IsOffByDefaultAndMarshalsUnchangedWhenOff(t *testing.T) {
	silence := 2.0
	s := Scene{ID: "s", Prompt: "a singer", SilenceSeconds: &silence}
	raw, err := yaml.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "lipsync") {
		t.Errorf("a scene without the flag must not write it:\n%s", raw)
	}
	s.Lipsync = true
	raw, _ = yaml.Marshal(s)
	if !strings.Contains(string(raw), "lipsync: true") {
		t.Errorf("a scene with the flag writes it:\n%s", raw)
	}
	var back Scene
	if err := yaml.Unmarshal(raw, &back); err != nil || !back.Lipsync {
		t.Errorf("round trip = %+v, %v", back, err)
	}
}

func TestSceneLipsync_ValidOnAPictureAndOnAnOwnClip(t *testing.T) {
	dir := clipProject(t)
	silence := 1.5
	for name, s := range map[string]Scene{
		"picture":  {ID: "s", Prompt: "a singer", SilenceSeconds: &silence, Lipsync: true},
		"own clip": {ID: "s", Clip: "stand-up.mp4", SilenceSeconds: &silence, Lipsync: true},
	} {
		if err := videoCfg(s).ValidateInDir(linked(dir)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSceneLipsync_RejectedWhereThereIsNoFace(t *testing.T) {
	dir := clipProject(t)
	silence := 1.5
	for name, tc := range map[string]struct {
		s    Scene
		want string
	}{
		"graphic": {Scene{ID: "s", MotionGraphic: "a title", SilenceSeconds: &silence, Lipsync: true}, "motion graphic or a 3D scene"},
		"layer":   {Scene{ID: "s", MotionGraphic: "a title", Layer: true, SilenceSeconds: &silence, Lipsync: true}, "lipsync does not work with layer"},
	} {
		err := videoCfg(tc.s).ValidateInDir(linked(dir))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
}
