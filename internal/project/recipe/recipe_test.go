package recipe

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
)

func sample() *Recipe {
	return &Recipe{
		Veritmo: "test", Mode: "video", Kind: "picture",
		Project:  &Project{Name: "demo", Scene: "s01"},
		Engine:   "sd",
		Model:    &File{File: "/home/someone/models/krea2_turbo-Q4_K_M.gguf", SHA256: "abc"},
		Settings: map[string]any{"image": map[string]any{"prompt": "two cats", "seed": 201, "model": "/home/someone/models/x.gguf"}},
		LoRAs:    []LoRA{{File: "C:\\Users\\me\\loras\\a.safetensors", Weight: 0.8}},
		Adult:    false,
	}
}

func TestBuildLevelsWriteWhatTheyPromise(t *testing.T) {
	ds := json.RawMessage(`[["s01","t","","two cats"]]`)
	for _, c := range []struct {
		level                   string
		params, dataset, recipe bool
	}{
		{LevelFull, true, true, true}, {"", true, true, true}, {LevelDataset, true, true, false}, {LevelBasic, true, false, false}, {LevelNone, false, false, false},
	} {
		b, err := Build(c.level, sample(), "a cat\nSteps: 8", ds)
		if err != nil {
			t.Fatalf("%q: %v", c.level, err)
		}
		if (b.Parameters != "") != c.params || (b.Dataset != "") != c.dataset || (b.Recipe != "") != c.recipe {
			t.Errorf("%q: parameters %v dataset %v recipe %v", c.level, b.Parameters != "", b.Dataset != "", b.Recipe != "")
		}
	}
	if _, err := Build("everything", sample(), "", nil); err == nil {
		t.Error("an unknown level was accepted")
	}
}

func TestARecipeNeverCarriesAPath(t *testing.T) {
	b, err := Build(LevelFull, sample(), "model /home/someone/models/x.gguf, seed 3", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{b.Recipe, b.Parameters} {
		for _, bad := range []string{"/home/someone", "C:\\Users", "someone", "Users"} {
			if strings.Contains(s, bad) {
				t.Errorf("%q leaked in %s", bad, s)
			}
		}
	}
	if !strings.Contains(b.Recipe, "krea2_turbo-Q4_K_M.gguf") || !strings.Contains(b.Recipe, "a.safetensors") {
		t.Errorf("the base names were lost: %s", b.Recipe)
	}
}

func TestRedactLeavesProseAlone(t *testing.T) {
	for _, s := range []string{"a cat and/or a dog", "ratio 16/9, 1/2 of it", "http://example.com/x", "a // b"} {
		if got := Redact(s); got != s {
			t.Errorf("%q was changed to %q", s, got)
		}
	}
	if got := Redact("see /home/me/x/y.png now"); got != "see y.png now" {
		t.Errorf("got %q", got)
	}
}

func TestValueRoundTripAndBounds(t *testing.T) {
	small := `{"v":1}`
	if enc, _ := EncodeValue(small); enc != small {
		t.Errorf("a small value is kept as it is: %q", enc)
	}
	big := strings.Repeat(`{"a":"hello hello hello"},`, 400)
	enc, err := EncodeValue(big)
	if err != nil || !strings.HasPrefix(enc, "deflate:") {
		t.Fatalf("%v %q", err, enc[:20])
	}
	if dec, err := DecodeValue(enc); err != nil || dec != big {
		t.Errorf("round trip: %v", err)
	}
	// a bomb: a small value that inflates past the bound is refused
	bomb := strings.Repeat("a", MaxInflated+10)
	var buf bytes.Buffer
	buf.WriteString(bomb)
	if e, err := EncodeValue(buf.String()); err == nil {
		if _, err := DecodeValue(e); err == nil {
			t.Error("an inflated value over the bound was accepted")
		}
	}
	for _, bad := range []string{"deflate:!!!", "deflate:" + "QUJD"} {
		if _, err := DecodeValue(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestParseRefusesWhatIsNotARecipe(t *testing.T) {
	if _, err := Parse(`{"kind":"picture"}`); err == nil {
		t.Error("a recipe without a version was accepted")
	}
	if _, err := Parse(`not json`); err == nil {
		t.Error("garbage was accepted")
	}
	r, err := Parse(`{"v":9,"kind":"picture","model":{"file":"/a/b/c.gguf"}}`)
	if err != nil || !strings.Contains(r.Note, "newer") || r.Model.File != "c.gguf" {
		t.Errorf("a newer version: %v %+v", err, r)
	}
	parts := strings.Repeat(`{},`, MaxParts+1)
	if _, err := Parse(`{"v":1,"kind":"video","parts":[` + strings.TrimSuffix(parts, ",") + `]}`); err == nil {
		t.Error("a recipe with too many parts was accepted")
	}
}

func makePNG(t *testing.T) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "x.png")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPNGWriteReadBackAndStillDecodes(t *testing.T) {
	p := makePNG(t)
	b, _ := Build(LevelFull, sample(), "two cats\nSteps: 8, Seed: 201", json.RawMessage(`[["s01","t","","two cats"]]`))
	if err := WritePNG(p, b.Texts()); err != nil {
		t.Fatal(err)
	}
	got, err := ReadPNG(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != b {
		t.Errorf("read back differs:\n%+v\n%+v", got, b)
	}
	f, _ := os.Open(p)
	defer f.Close()
	if _, err := png.Decode(f); err != nil {
		t.Errorf("the PNG no longer decodes: %v", err)
	}
	// writing again replaces, never duplicates
	b2, _ := Build(LevelFull, &Recipe{Kind: "picture", Engine: "second"}, "", nil)
	if err := WritePNG(p, b2.Texts()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if n := bytes.Count(data, []byte(KeyRecipe)); n != 1 {
		t.Errorf("the recipe chunk appears %d times", n)
	}
	got, _ = ReadPNG(p)
	if !strings.Contains(got.Recipe, "second") {
		t.Errorf("not replaced: %s", got.Recipe)
	}
}

func TestPNGFuzzishInputs(t *testing.T) {
	p := makePNG(t)
	b, _ := Build(LevelFull, sample(), "", nil)
	if err := WritePNG(p, b.Texts()); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	for _, n := range []int{0, 7, 8, 20, 40, len(data) / 2, len(data) - 1} {
		_ = BlobFromPNG(data[:n]) // truncated: must not panic
	}
	mangled := append([]byte(nil), data...)
	for i := 40; i < len(mangled)-12; i += 7 {
		mangled[i] ^= 0xff
	}
	_ = BlobFromPNG(mangled)
	if !BlobFromPNG([]byte("not a png")).Empty() {
		t.Error("garbage yielded a blob")
	}
	if _, err := InsertPNG([]byte("nope"), map[string]string{"a": "b"}); err == nil {
		t.Error("a non-PNG was accepted by the writer")
	}
	if _, err := InsertPNG(data, map[string]string{strings.Repeat("k", 80): "b"}); err == nil {
		t.Error("a keyword over 79 bytes was accepted")
	}
}

func ffmpegRunner(t *testing.T) runner.CommandRunner {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("no ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("no ffprobe")
	}
	return runner.NewExecRunner()
}

func TestMP4WriteReadBackKeepsTheOldCommentAndPlays(t *testing.T) {
	r := ffmpegRunner(t)
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.mp4")
	if out, err := exec.Command("ffmpeg", "-y", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=64x64:d=1", "-metadata", "comment=mo-extended=1", "-pix_fmt", "yuv420p", p).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	big := sample()
	big.Settings = map[string]any{"image": map[string]any{"prompt": strings.Repeat("a long prompt with words ", 3000)}} // over the length of a command line
	b, err := Build(LevelFull, big, "two cats\nSteps: 8", json.RawMessage(`[["s01","t","","two cats"]]`))
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteVideo(context.Background(), r, p, b.Texts()); err != nil {
		t.Fatal(err)
	}
	got, err := ReadVideo(context.Background(), r, p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Recipe != b.Recipe || got.Dataset != b.Dataset {
		t.Errorf("read back differs: recipe %v dataset %v", got.Recipe == b.Recipe, got.Dataset == b.Dataset)
	}
	if out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format_tags=comment", "-of", "csv=p=0", p).Output(); err != nil || !strings.Contains(string(out), "mo-extended=1") {
		t.Errorf("the old comment was lost: %q %v", out, err)
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-i", p, "-f", "null", "-").CombinedOutput(); err != nil || len(out) > 0 {
		t.Errorf("the clip no longer decodes: %v %s", err, out)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".recipe-*")); len(left) > 0 {
		t.Errorf("leftovers: %v", left)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.recipe.mp4")); len(left) > 0 {
		t.Errorf("leftovers: %v", left)
	}
}

func TestBlobFromTagsIgnoresOtherComments(t *testing.T) {
	b := BlobFromTags(map[string]string{"comment": "just a comment", "VERITMO_RECIPE": `{"v":1,"kind":"clip"}`})
	if b.Parameters != "" || b.Recipe == "" {
		t.Errorf("%+v", b)
	}
	b = BlobFromTags(map[string]string{"comment": "a cat\nSteps: 8, Seed: 1"})
	if b.Parameters == "" {
		t.Error("the parameters text of stable-diffusion.cpp was not seen")
	}
}
