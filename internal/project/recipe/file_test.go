package recipe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

// carrierFiles makes one small file of each kind that carries a recipe.
func carrierFiles(t *testing.T) map[string]string {
	t.Helper()
	if enc, _ := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output(); !strings.Contains(string(enc), "libwebp") {
		t.Skip("this ffmpeg has no libwebp encoder (the one of Homebrew has none): the .webp carrier cannot be made with it")
	}
	dir := t.TempDir()
	out := map[string]string{}
	ff := func(name string, args ...string) {
		p := filepath.Join(dir, name)
		a := append([]string{"-y", "-v", "error"}, args...)
		if o, err := exec.Command("ffmpeg", append(a, p)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, o)
		}
		out[name] = p
	}
	ff("a.mp3", "-f", "lavfi", "-i", "sine=duration=1")
	ff("a.wav", "-f", "lavfi", "-i", "sine=duration=1")
	ff("a.flac", "-f", "lavfi", "-i", "sine=duration=1")
	ff("a.mp4", "-f", "lavfi", "-i", "color=c=red:s=64x64:d=1", "-pix_fmt", "yuv420p")
	ff("a.webm", "-f", "lavfi", "-i", "color=c=red:s=64x64:d=1", "-c:v", "libvpx", "-pix_fmt", "yuv420p")
	ff("a.webp", "-f", "lavfi", "-i", "color=c=red:s=16x16", "-frames:v", "1")
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	out["a.png"] = writeTemp(t, "a.png", b.Bytes())
	out["a.glb"] = writeTemp(t, "a.glb", glbBytes(`{"asset":{"version":"2.0"}}`, binBytes(), nil))
	return out
}

func TestEveryContainerKeepsAndLosesTheRecipeThroughTheSameEntryPoints(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	ctx := context.Background()
	r := runner.NewExecRunner()
	kinds := map[string]Container{"a.mp3": ContainerMP3, "a.wav": ContainerWAV, "a.flac": ContainerFLAC, "a.mp4": ContainerVideo, "a.webm": ContainerVideo,
		"a.webp": ContainerWebP, "a.png": ContainerPNG, "a.glb": ContainerGLB}
	for name, path := range carrierFiles(t) {
		t.Run(name, func(t *testing.T) {
			if c, err := Sniff(path); err != nil || c != kinds[name] {
				t.Fatalf("Sniff = %q, %v", c, err)
			}
			rec := &Recipe{V: Version, Kind: "song", Engine: "ace-step", Settings: map[string]any{"seed": 7, "path": "/home/someone/x.gguf"}}
			if err := StampFile(ctx, r, path, LevelFull, rec, "a prompt, Steps: 4", json.RawMessage(`[["a","b"]]`)); err != nil {
				t.Fatal(err)
			}
			b, err := ReadFile(ctx, r, path)
			if err != nil || b.Recipe == "" || b.Dataset == "" {
				t.Fatalf("read %+v (%v)", b, err)
			}
			got, err := Parse(b.Recipe)
			if err != nil || got.Kind != "song" || got.Settings["path"] != "x.gguf" {
				t.Fatalf("recipe = %+v (%v)", got, err)
			}
			// the level dataset keeps the dataset and not the recipe
			if err := StampFile(ctx, r, path, LevelDataset, rec, "", json.RawMessage(`[["a","b"]]`)); err != nil {
				t.Fatal(err)
			}
			if b, _ := ReadFile(ctx, r, path); b.Dataset == "" {
				t.Errorf("level dataset lost the dataset: %+v", b)
			}
			// the level basic keeps no recipe and no dataset entry (only the text of the parameters, where the container has one), and none writes nothing
			if err := StripFile(ctx, r, path, true); err != nil {
				t.Fatal(err)
			}
			if err := StampFile(ctx, r, path, LevelBasic, rec, "a prompt, Steps: 4", nil); err != nil {
				t.Fatal(err)
			}
			if b, _ := ReadFile(ctx, r, path); b.Recipe != "" || b.Dataset != "" {
				t.Errorf("level basic left %+v", b)
			}
			if err := StampFile(ctx, r, path, LevelNone, rec, "a prompt", nil); err != nil {
				t.Fatal(err)
			}
			if b, _ := ReadFile(ctx, r, path); b.Recipe != "" || b.Dataset != "" {
				t.Errorf("level none left %+v", b)
			}
			if err := StampFile(ctx, r, path, LevelFull, rec, "", json.RawMessage(`[["a","b"]]`)); err != nil {
				t.Fatal(err)
			}
			if err := StripFile(ctx, r, path, false); err != nil {
				t.Fatal(err)
			}
			if b, _ := ReadFile(ctx, r, path); b.Recipe != "" || b.Dataset != "" {
				t.Errorf("strip left %+v", b)
			}
			// the file still plays
			if o, err := exec.Command("ffmpeg", "-v", "error", "-i", path, "-f", "null", "-").CombinedOutput(); err != nil && name != "a.glb" {
				t.Errorf("%s no longer decodes: %v %s", name, err, o)
			}
		})
	}
}

func TestAFileThatCannotCarryARecipeIsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := runner.NewExecRunner()
	if _, err := ReadFile(context.Background(), r, p); !errors.Is(err, ErrNotACarrier) {
		t.Errorf("ReadFile = %v", err)
	}
	if err := StampFile(context.Background(), r, p, LevelFull, &Recipe{V: 1, Kind: "x"}, "", nil); !errors.Is(err, ErrNotACarrier) {
		t.Errorf("StampFile = %v", err)
	}
	if err := StripFile(context.Background(), r, p, false); !errors.Is(err, ErrNotACarrier) {
		t.Errorf("StripFile = %v", err)
	}
}
