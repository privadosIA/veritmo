package pipeline

import (
	"context"
	"os"
	"strings"
	"testing"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/reason"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// refusingJudge sees somebody whose age nobody can confirm in every picture, and counts how often it was asked.
type refusingJudge struct{ asked *int }

func (refusingJudge) ID(context.Context) (string, error) { return "model", nil }

func (j refusingJudge) Judge(context.Context, ...[][]byte) (agegate.Verdict, error) {
	*j.asked++
	return agegate.Unsure, nil
}

// copying is the gate's ffmpeg: what it writes is the file it read.
type copying struct{}

func (copying) Run(_ context.Context, name string, args []string, _ ...runner.Option) ([]byte, error) {
	if name == "ffprobe" {
		return []byte("3.0\n"), nil
	}
	in := ""
	for i, a := range args {
		if a == "-i" {
			in = args[i+1]
		}
	}
	data, err := os.ReadFile(in)
	if err != nil {
		return nil, err
	}
	return nil, os.WriteFile(strings.Replace(args[len(args)-1], "%05d", "00001", 1), data, 0o600)
}

// refuse puts a gate that refuses everybody in place of the trusting one of these tests.
func refuse(t *testing.T) *int {
	t.Helper()
	asked := new(int)
	t.Cleanup(agegate.Install(&agegate.Gate{Judge: refusingJudge{asked}, Runner: copying{}}))
	return asked
}

func engineRuns(fr *runner.FakeRunner) (n int) {
	for _, c := range fr.Calls() {
		if c.Name == "sd" || c.Name == "sd-ideogram" {
			n++
		}
	}
	return n
}

func withSource(t *testing.T, name string) {
	t.Helper()
	if err := os.MkdirAll(config.SourcesSubdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.SourcesSubdir+"/"+name, []byte("a person"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The engine never starts for a picture that did not pass: the run stops and names it, and the file stays.
func TestAge_ARefusedPictureNeverReachesTheEngine(t *testing.T) {
	for name, scene := range map[string]func(*config.Scene){
		"drawn from it": func(s *config.Scene) { s.InitImage = "me.png" },
		"animated":      func(s *config.Scene) { s.Image, s.Animate, s.MotionPrompt = "me.png", true, "walks" },
		"its end": func(s *config.Scene) {
			s.Image, s.EndImage, s.Animate, s.MotionPrompt = "me.png", "end.png", true, "walks"
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := animateProject(t)
			withSource(t, "me.png")
			withSource(t, "end.png")
			cfg.Scenes = cfg.Scenes[:1]
			cfg.Scenes[0].Animate, cfg.Scenes[0].MotionPrompt = false, ""
			scene(&cfg.Scenes[0])
			asked := refuse(t)
			fr := animateRunner(false)
			buf, err := runAnimateVideo(t, cfg, fr, &cache.Manifest{Scenes: map[string]cache.SceneEntry{}})
			if err == nil || !strings.Contains(err.Error(), "cannot be confirmed that the person in it is an adult") || !strings.Contains(err.Error(), ".png") {
				t.Fatalf("err = %v", err)
			}
			// a screen says it in its language: the error and its event carry the code and which file
			if code, values := reason.Of(err); code != agegate.CodeUnconfirmed || !strings.HasSuffix(values["file"].(string), ".png") {
				t.Errorf("code = %q %v", code, values)
			}
			if !strings.Contains(buf.String(), `"code":"age_unconfirmed"`) {
				t.Errorf("events without the code: %s", buf.String())
			}
			if n := engineRuns(fr); n != 0 || *asked == 0 {
				t.Errorf("sd ran %d times, the judge was asked %d", n, *asked)
			}
			if _, err := os.Stat(config.SourcesSubdir + "/me.png"); err != nil {
				t.Errorf("a file of the project was deleted: %v", err)
			}
		})
	}
}

// A lip sync over a clip that does not pass is not made: the service is never asked and the scene keeps its clip.
func TestAge_ARefusedClipIsNeverLipSynced(t *testing.T) {
	svc := &fakeLipsync{ready: true}
	f := newLipsyncFixture(t, true, svc)
	refuse(t)
	if out := f.apply(t); out != "cache/scene_s1.mp4" {
		t.Errorf("clip = %q", out)
	}
	if len(svc.jobs) != 0 {
		t.Errorf("the service was asked: %v", svc.jobs)
	}
	if !strings.Contains(f.buf.String(), "cannot be confirmed that the person in it is an adult") {
		t.Errorf("the reason is not said: %s", f.buf.String())
	}
}
