package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sources is every non-test Go file of the program.
func sources(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, root := range []string{"..", filepath.Join("..", "..", "cmd")} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(p)] = string(data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// engines are the files that hand a picture or a video to an engine that can make or change a person, with the line by which each asks for the proof that
// it went through the age check (openspec change check-age-of-uploads, D7). An engine launched from anywhere else fails this test: add the file here only
// with its guard.
var engines = map[string]string{
	"../video/render/render.go":           "cleared.Covers(Inputs(scene)...)",
	"../video/animate/animate.go":         "p.Cleared.Covers(",
	"../video/videoedit/motioncontrol.go": "cleared.Covers(job.Image)",
	"../video/lipsync/lipsync.go":         "cleared.Covers(req.Video)",
	"../assets3d/generate/client.go":      "cleared.CoversBytes(image)",
}

// launch is how those engines are started: sd (by its names), the lip-sync service and the 3D service; picture is the flags sd reads a person from.
var (
	launch  = regexp.MustCompile(`Run\(ctx, (render\.Binary|BinaryOf\()|\.RunSD\(|"/lipsync"|"/generate\?`)
	picture = regexp.MustCompile(`"--(init-img|ref-image|end-img|ref-video|control-video)"|Flags\.(InitImage|RefImage|InitImg|EndImg|RefVideo)\b`)
)

func TestEveryEngineThatReadsAPersonAsksForTheAgeCheck(t *testing.T) {
	// sd's arguments are built beside the functions that run it
	builders := map[string]bool{"../video/animate/inputs.go": true}
	found := map[string]bool{}
	for file, text := range sources(t) {
		starts := launch.MatchString(text)
		if picture.MatchString(text) && !builders[file] && engines[file] == "" {
			t.Errorf("%s names a flag sd reads a picture from: the engine that runs it must ask for an agegate.Cleared (see engines)", file)
		}
		if !starts {
			continue
		}
		guard, ok := engines[file]
		if !ok {
			t.Errorf("%s launches an engine: it must ask for an agegate.Cleared before, and be listed in engines", file)
			continue
		}
		found[file] = true
		if !strings.Contains(text, guard) {
			t.Errorf("%s no longer asks for the age check (%q)", file, guard)
		}
	}
	for file := range engines {
		if !found[file] {
			t.Errorf("%s is listed in engines and launches none: the test no longer sees it", file)
		}
	}
}

func TestOnlyTheGateAndItsWiringMakeAGate(t *testing.T) {
	may := map[string]bool{"../platform/agegate/store.go": true, "../video/agecheck/agecheck.go": true, "../video/videoedit/agegate.go": true,
		"../platform/agegate/gatetest/gatetest.go": true}
	for file, text := range sources(t) {
		if strings.Contains(text, "agegate.Gate{") && !may[file] || strings.Contains(text, "&Gate{") && strings.HasPrefix(file, "../platform/agegate/") && !may[file] {
			t.Errorf("%s makes a gate of its own", file)
		}
		if strings.Contains(text, "Trusting: true") && file != "../platform/agegate/gatetest/gatetest.go" {
			t.Errorf("%s makes a gate that lets everything through: only tests may", file)
		}
		if strings.Contains(text, `"veritmo/internal/platform/agegate/gatetest"`) {
			t.Errorf("%s imports gatetest, which is for tests", file)
		}
	}
}
