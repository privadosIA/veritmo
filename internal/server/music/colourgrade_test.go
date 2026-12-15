package music

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// chop/project makes the project with the colour grade unless the request says false, and then the project has neither the block nor the negative prompt of
// its own.
func TestChopProject_ColourGradeOnByDefaultAndOffWhenAskedNotTo(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	castSong(t, s)
	root := t.TempDir()
	t.Chdir(root)
	yaml := songProjectBase
	os.MkdirAll(filepath.Join(root, "models", "video"), 0o755)
	for _, f := range []string{"diffusion_model", "llm", "vae", "audio_vae", "connectors"} {
		rel := filepath.Join("models", "video", f+".bin")
		os.WriteFile(filepath.Join(root, rel), []byte("stub"), 0o644)
		yaml = strings.Replace(yaml, "    frames: 121\n", "    frames: 121\n    "+f+": "+rel+"\n", 1)
	}
	ask := func(body map[string]any) string {
		body["yaml"], body["dry_run"] = yaml, true
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", body)
		var out songProjectOut
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		return out.YAML
	}
	on := ask(map[string]any{})
	if !strings.Contains(on, "colour_grade:") || !strings.Contains(on, "oversaturated, red skin") {
		t.Errorf("by default the project has the colour grade and the negative prompt:\n%s", on)
	}
	off := ask(map[string]any{"colour_grade": false})
	if strings.Contains(off, "colour_grade") {
		t.Errorf("colour_grade false leaves the project without it:\n%s", off)
	}
	if !strings.Contains(ask(map[string]any{"colour_grade": true}), "colour_grade:") {
		t.Error("true is the default")
	}
}
