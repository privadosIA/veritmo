package comfyimport

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files from the current output")

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func translate(t *testing.T, graph []byte) *Result {
	t.Helper()
	r, err := Translate(graph)
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	return r
}

// golden compares the result with testdata/<name>.golden.json.
func golden(t *testing.T, name string, r *Result) {
	t.Helper()
	got, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", name+".golden.json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from its golden file (run with -update to rewrite it):\n%s", name, got)
	}
}

func TestGoldenGraphs(t *testing.T) {
	for _, name := range []string{"t2i_default", "t2i_two_loras", "img2img", "wan22_i2v", "ltx_i2v", "ltx_i2v_inplace", "controlnet_custom"} {
		t.Run(name, func(t *testing.T) {
			golden(t, name, translate(t, load(t, name+".json")))
		})
	}
}

func hasLine(r *Result, sub string) bool {
	for _, l := range r.Report {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func TestDefaultTextToImage(t *testing.T) {
	r := translate(t, load(t, "t2i_default.json"))
	if r.Kind != KindPicture || r.Differs {
		t.Errorf("kind %q differs %v, want a picture that does not differ: %v", r.Kind, r.Differs, r.Report)
	}
	s := r.Scene
	if s.Prompt != "beautiful scenery nature glass bottle landscape, , purple galaxy bottle," || s.NegativePrompt != "text, watermark" {
		t.Errorf("prompts: %q / %q", s.Prompt, s.NegativePrompt)
	}
	if s.Seed == nil || *s.Seed != 156680208700286 {
		t.Errorf("seed: %v", s.Seed)
	}
	if r.Defaults.Model != "v1-5-pruned-emaonly-fp16.safetensors" || r.Defaults.Resolution != "512x512" || r.Defaults.Steps != 20 || r.Defaults.Sampler != "euler" {
		t.Errorf("defaults: %+v", r.Defaults)
	}
	if s.Render == nil || s.Render.CfgScale == nil || *s.Render.CfgScale != 8 {
		t.Errorf("render: %+v", s.Render)
	}
}

func TestTwoLoRAChainKeepsOrderAndBaseNames(t *testing.T) {
	r := translate(t, load(t, "t2i_two_loras.json"))
	l := r.Scene.LoRAs
	if len(l) != 2 || l[0].File != "watercolor.safetensors" || l[1].File != "detail.safetensors" {
		t.Fatalf("loras: %+v", l)
	}
	if l[0].Weight == nil || *l[0].Weight != 0.8 || l[1].Weight == nil || *l[1].Weight != 0.5 {
		t.Errorf("weights: %v %v", l[0].Weight, l[1].Weight)
	}
	if r.Defaults.Model != "juggernautXL_v9.safetensors" {
		t.Errorf("model: %q", r.Defaults.Model)
	}
	if r.Defaults.Sampler != "dpm++2m" {
		t.Errorf("sampler: %q", r.Defaults.Sampler)
	}
	if !hasLine(r, "clip strength 1 differs") || !hasLine(r, `scheduler "karras"`) {
		t.Errorf("report: %v", r.Report)
	}
	for _, m := range r.Models {
		if strings.ContainsAny(m.File, `/\`) {
			t.Errorf("model keeps a directory: %q", m.File)
		}
	}
}

func TestImageToImage(t *testing.T) {
	r := translate(t, load(t, "img2img.json"))
	if r.Scene.Strength == nil || *r.Scene.Strength != 0.6 {
		t.Errorf("strength: %v", r.Scene.Strength)
	}
	if len(r.Inputs) != 1 || r.Inputs[0] != (InputRef{Role: RoleInitImage, Name: "cat.png"}) {
		t.Errorf("inputs: %+v", r.Inputs)
	}
	if r.Scene.InitImage != "" || r.Scene.Image != "" {
		t.Errorf("the scene must not name a file the workflow does not hold: %+v", r.Scene)
	}
	if r.Defaults.Sampler != "euler_a" {
		t.Errorf("sampler: %q", r.Defaults.Sampler)
	}
}

func TestWanTwoExpert(t *testing.T) {
	r := translate(t, load(t, "wan22_i2v.json"))
	if r.Kind != KindClip || !r.Scene.Animate || r.Scene.MotionPrompt != r.Scene.Prompt {
		t.Errorf("kind %q animate %v motion %q", r.Kind, r.Scene.Animate, r.Scene.MotionPrompt)
	}
	a := r.Defaults.Animate
	if a == nil || a.Engine != "wan" || a.Frames != 81 || a.FPS != 16 || a.Resolution != "640x640" {
		t.Fatalf("animate: %+v", a)
	}
	if !strings.Contains(a.HighNoiseDiffusionModel, "high_noise") || !strings.Contains(a.DiffusionModel, "low_noise") || a.HighNoiseSteps != 2 || a.Steps != 2 {
		t.Errorf("experts: %+v", a)
	}
	if len(r.Inputs) != 1 || r.Inputs[0].Role != RoleFirstFrame || r.Inputs[0].Name != "kite_start.png" {
		t.Errorf("inputs: %+v", r.Inputs)
	}
	if !r.Differs || !hasLine(r, "LoRA wan2.2_i2v_lightx2v_4steps_lora_v1_high_noise.safetensors is not applied") {
		t.Errorf("the LoRAs of the experts are not applied and the result must say so: %v", r.Report)
	}
	if hasLine(r, "second sampling pass") {
		t.Errorf("two experts are not a hires pass: %v", r.Report)
	}
}

func TestLTX(t *testing.T) {
	r := translate(t, load(t, "ltx_i2v.json"))
	a := r.Defaults.Animate
	if r.Kind != KindClip || a == nil || a.Engine != "ltx-2.3" || a.Frames != 97 || a.FPS != 24 || a.Resolution != "768x512" || a.Steps != 30 {
		t.Fatalf("kind %q animate %+v", r.Kind, a)
	}
	if a.CfgScale == nil || *a.CfgScale != 3 || r.Scene.Seed == nil || *r.Scene.Seed != 42 {
		t.Errorf("cfg %v seed %v", a.CfgScale, r.Scene.Seed)
	}
	if len(r.Inputs) != 1 || r.Inputs[0].Name != "portrait.png" || r.Inputs[0].Role != RoleFirstFrame {
		t.Errorf("inputs: %+v", r.Inputs)
	}
	if r.Scene.Prompt != "a woman turns her head and smiles, soft light" || r.Scene.NegativePrompt == "" {
		t.Errorf("prompts: %q / %q", r.Scene.Prompt, r.Scene.NegativePrompt)
	}
}

func TestControlNetAndCustomNodeAreReported(t *testing.T) {
	r := translate(t, load(t, "controlnet_custom.json"))
	if !r.Differs {
		t.Error("Differs must be true")
	}
	for _, want := range []string{
		`node ControlNetApplyAdvanced ("Apply ControlNet"): not translated, the result will not follow the ControlNet guide picture`,
		`node ControlNetLoader`,
		`custom node FilmGrainFoo ("My title"): not translated, the result will differ`,
		`sampler "uni_pc" has no Veritmo equivalent`,
	} {
		if !hasLine(r, want) {
			t.Errorf("report lacks %q: %v", want, r.Report)
		}
	}
	if r.Scene.Prompt != "a robot reading a book in a library" || r.Scene.NegativePrompt != "lowres" || r.Defaults.Resolution != "832x1216" {
		t.Errorf("the rest must be translated: %+v %+v", r.Scene, r.Defaults)
	}
	if len(r.Inputs) != 0 {
		t.Errorf("the ControlNet's picture is not an input: %+v", r.Inputs)
	}
}

func TestCyclesTerminate(t *testing.T) {
	g := `{
	  "1": {"class_type": "KSampler", "inputs": {"seed": 1, "steps": 5, "cfg": 2, "sampler_name": "euler", "model": ["4", 0], "positive": ["2", 0], "negative": ["2", 0], "latent_image": ["1", 0]}},
	  "2": {"class_type": "ConditioningCombine", "inputs": {"conditioning_1": ["3", 0], "conditioning_2": ["2", 0]}},
	  "3": {"class_type": "FluxGuidance", "inputs": {"guidance": 3, "conditioning": ["2", 0]}},
	  "4": {"class_type": "LoraLoader", "inputs": {"lora_name": "a.safetensors", "model": ["5", 0]}},
	  "5": {"class_type": "LoraLoaderModelOnly", "inputs": {"lora_name": "b.safetensors", "model": ["4", 0]}},
	  "6": {"class_type": "VAEDecode", "inputs": {"samples": ["1", 0]}},
	  "7": {"class_type": "SaveImage", "inputs": {"images": ["7", 0]}},
	  "8": {"class_type": "SaveImage", "inputs": {"images": ["6", 0]}}
	}`
	r := translate(t, []byte(g))
	if r.Scene.Seed == nil || *r.Scene.Seed != 1 {
		t.Errorf("scene: %+v report %v", r.Scene, r.Report)
	}
	// Nothing translatable but a cycle: still a result, with an empty scene.
	r = translate(t, []byte(`{"1": {"class_type": "SaveImage", "inputs": {"images": ["1", 0]}}}`))
	if r.Scene.Prompt != "" || r.Scene.ID != "" || !r.Differs || len(r.Report) == 0 {
		t.Errorf("result: %+v", r)
	}
}

func TestNothingTranslatable(t *testing.T) {
	r := translate(t, []byte(`{"1": {"class_type": "SomeCustomThing", "inputs": {}, "_meta": {"title": "Thing"}}, "2": {"class_type": "SaveImage", "inputs": {"images": ["1", 0]}}}`))
	if r.Scene.ID != "" || r.Kind != KindPicture || !r.Differs {
		t.Errorf("result: %+v", r)
	}
	if !hasLine(r, `custom node SomeCustomThing ("Thing")`) || !hasLine(r, "no sampler node") {
		t.Errorf("report: %v", r.Report)
	}
}

func TestBounds(t *testing.T) {
	var b strings.Builder
	b.WriteString("{")
	for i := 0; i <= MaxNodes; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"%d": {"class_type": "Note", "inputs": {}}`, i)
	}
	b.WriteString("}")
	if _, err := Translate([]byte(b.String())); !errors.Is(err, ErrTooManyNodes) {
		t.Errorf("2001 nodes: %v", err)
	}
	// Exactly MaxNodes is fine.
	small := strings.Replace(b.String(), `,"2000": {"class_type": "Note", "inputs": {}}`, "", 1)
	if _, err := Translate([]byte(small)); err != nil {
		t.Errorf("2000 nodes: %v", err)
	}
	if _, err := Translate(append([]byte(`{"1": {"class_type": "Note", "inputs": {"text": "`), bytes.Repeat([]byte("a"), MaxJSONBytes)...)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a graph over 4 MiB: %v", err)
	}
}

func TestNotAComfyGraph(t *testing.T) {
	for name, in := range map[string]string{
		"empty":            ``,
		"invalid":          `{"1": {`,
		"array":            `[1, 2, 3]`,
		"number":           `42`,
		"empty object":     `{}`,
		"other json":       `{"name": "x", "version": 2}`,
		"nodes not a list": `{"nodes": {"1": {"id": 1, "type": "KSampler"}}, "links": []}`,
		"no class":         `{"1": {"inputs": {}}}`,
		"bad inputs":       `{"1": {"class_type": "KSampler", "inputs": [1]}}`,
	} {
		t.Run(name, func(t *testing.T) {
			r, err := Translate([]byte(in))
			if err == nil || r != nil {
				t.Errorf("want an error, got %+v, %v", r, err)
			}
		})
	}
}

func TestPromptWrapperIsAccepted(t *testing.T) {
	g := `{"prompt": ` + string(load(t, "t2i_default.json")) + `}`
	if r := translate(t, []byte(g)); r.Scene.Seed == nil {
		t.Errorf("result: %+v", r)
	}
}

func TestHugeNumbersAreRangeChecked(t *testing.T) {
	g := `{
	  "1": {"class_type": "KSampler", "inputs": {"seed": 18446744073709551615, "steps": 1000000000, "cfg": 1e300, "sampler_name": "euler", "model": ["2", 0], "positive": ["3", 0], "negative": ["3", 0], "latent_image": ["4", 0]}},
	  "2": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": "../../etc/model.safetensors"}},
	  "3": {"class_type": "CLIPTextEncode", "inputs": {"text": "x", "clip": ["2", 1]}},
	  "4": {"class_type": "EmptyLatentImage", "inputs": {"width": 99999999, "height": 512, "batch_size": 1}},
	  "5": {"class_type": "SaveImage", "inputs": {"images": ["6", 0]}},
	  "6": {"class_type": "VAEDecode", "inputs": {"samples": ["1", 0]}}
	}`
	r := translate(t, []byte(g))
	if r.Scene.Seed != nil || r.Defaults.Steps != 0 || r.Defaults.Resolution != "" {
		t.Errorf("out-of-range values were kept: %+v %+v", r.Scene, r.Defaults)
	}
	if r.Scene.Render != nil && r.Scene.Render.CfgScale != nil {
		t.Errorf("cfg kept: %v", *r.Scene.Render.CfgScale)
	}
	for _, want := range []string{"seed", "steps 1000000000", "cfg 1e+300", "size"} {
		if !hasLine(r, want) {
			t.Errorf("report lacks %q: %v", want, r.Report)
		}
	}
	if r.Defaults.Model != "model.safetensors" {
		t.Errorf("model: %q", r.Defaults.Model)
	}
	r = translate(t, []byte(strings.Replace(g, `"seed": 18446744073709551615`, `"seed": -3`, 1)))
	if r.Scene.Seed != nil {
		t.Error("a negative seed was kept")
	}
}

func TestBaseName(t *testing.T) {
	for in, want := range map[string]string{
		"model.safetensors":            "model.safetensors",
		"a/b/model.safetensors":        "model.safetensors",
		`a\b\model.safetensors`:        "model.safetensors",
		`C:\Users\x\model.safetensors`: "model.safetensors",
		"/abs/path/m.ckpt":             "m.ckpt",
		"../../m.ckpt":                 "m.ckpt",
		"photos/cat.png [input]":       "cat.png",
		"..":                           "",
		"dir/..":                       "",
		"dir/":                         "",
		"  ":                           "",
		"a\x00b.png":                   "ab.png",
	} {
		if got := baseName(in); got != want {
			t.Errorf("baseName(%q) = %q, want %q", in, got, want)
		}
	}
	long := baseName(strings.Repeat("é", 400))
	if len(long) > MaxNameBytes {
		t.Errorf("long name: %d bytes", len(long))
	}
}

func TestNoPathEverReachesTheResult(t *testing.T) {
	g := strings.Replace(string(load(t, "wan22_i2v.json")), `"kite_start.png"`, `"/home/someone/inputs/../kite_start.png"`, 1)
	r := translate(t, []byte(g))
	raw, _ := json.Marshal(r)
	if bytes.Contains(raw, []byte("/home/")) || bytes.Contains(raw, []byte("..")) {
		t.Errorf("a path leaked: %s", raw)
	}
}

func TestPrimitiveNodesAreReadThrough(t *testing.T) {
	g := strings.Replace(string(load(t, "t2i_default.json")), `"steps": 20`, `"steps": ["20", 0]`, 1)
	g = strings.Replace(g, `"9": {`, `"20": {"inputs": {"value": 12}, "class_type": "PrimitiveNode", "_meta": {"title": "steps"}}, "9": {`, 1)
	r := translate(t, []byte(g))
	if r.Defaults.Steps != 12 {
		t.Errorf("steps: %d, report %v", r.Defaults.Steps, r.Report)
	}
}

func TestUnresolvedLinkIsNotedNotPanicked(t *testing.T) {
	g := strings.Replace(string(load(t, "t2i_default.json")), `"seed": 156680208700286`, `"seed": ["4", 0]`, 1)
	r := translate(t, []byte(g))
	if r.Scene.Seed != nil || !hasLine(r, `input "seed" comes from another node`) {
		t.Errorf("seed %v report %v", r.Scene.Seed, r.Report)
	}
}

func TestReportIsBounded(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"1": {"class_type": "SaveImage", "inputs": {"images": ["2", 0]}}`)
	for i := 2; i < 500; i++ {
		fmt.Fprintf(&b, `,"%d": {"class_type": "Custom%d", "inputs": {"images": ["%d", 0]}}`, i, i, i+1)
	}
	b.WriteString(`,"500": {"class_type": "Custom500", "inputs": {}}}`)
	r := translate(t, []byte(b.String()))
	if len(r.Report) > MaxReport+1 {
		t.Errorf("report has %d lines", len(r.Report))
	}
	if !strings.Contains(r.Report[len(r.Report)-1], "more lines") {
		t.Errorf("last line: %q", r.Report[len(r.Report)-1])
	}
}

// TestMutatedGraphsNeverPanic cuts the sample graphs at many places and points every link at other nodes: the result may be an error or an odd
// scene, never a panic or a hang.
func TestMutatedGraphsNeverPanic(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "*.json"))
	for _, f := range files {
		if strings.HasSuffix(f, ".golden.json") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(raw); i += 11 {
			_, _ = Translate(raw[:i])
		}
		for _, target := range []string{"1", "3", "4", "6", "8", "57", "63", "999"} {
			var g map[string]map[string]any
			if json.Unmarshal(raw, &g) != nil {
				t.Fatalf("%s: not a graph", f)
			}
			for _, n := range g {
				in, _ := n["inputs"].(map[string]any)
				for k, v := range in {
					if l, ok := v.([]any); ok && len(l) == 2 {
						in[k] = []any{target, 0}
					}
				}
			}
			mutated, _ := json.Marshal(g)
			if _, err := Translate(mutated); err != nil {
				t.Errorf("%s -> %s: %v", f, target, err)
			}
		}
	}
}

// An LTX 2.3 image-to-video graph that prepares its picture with ResizeImageMaskNode and ResizeImagesByLongerEdge and puts it into an empty latent
// with LTXVImgToVideoInplace asks for its start picture, in the LTX family, with the clip's prompt. (The graph is built after the owner's real
// workflow, `ai-on-the-lot-2026-ltx-2-3-i2v`, with its prompt and file names replaced.)
func TestLTXInplaceImageToVideoAsksForItsPicture(t *testing.T) {
	r := translate(t, load(t, "ltx_i2v_inplace.json"))
	if len(r.Inputs) != 1 || r.Inputs[0].Role != RoleFirstFrame || r.Inputs[0].Name != "start-frame.png" {
		t.Fatalf("inputs: %+v", r.Inputs)
	}
	if r.Kind != KindClip || r.Defaults.Animate == nil || r.Defaults.Animate.Engine != "ltx-2.3" {
		t.Fatalf("kind %q, animate %+v", r.Kind, r.Defaults.Animate)
	}
	if !strings.Contains(r.Scene.MotionPrompt, "cyclist") || !strings.Contains(r.Scene.Prompt, "cyclist") {
		t.Errorf("prompt %q, motion %q", r.Scene.Prompt, r.Scene.MotionPrompt)
	}
	for _, l := range r.Report {
		if strings.Contains(l, "LTXVImgToVideoInplace") || strings.Contains(l, "ResizeImage") {
			t.Errorf("the picture-preparing nodes are not untranslated: %q", l)
		}
	}
}

// A video workflow with Video Helper Suite: the video is asked for as an input, the combine's frame rate and format are kept and the scene is made.
func TestVideoHelperSuiteWorkflow(t *testing.T) {
	g := `{
	  "1": {"class_type": "VHS_LoadVideo", "inputs": {"video": "dance.mp4", "force_rate": 0, "frame_load_cap": 48}},
	  "2": {"class_type": "ImageResizeKJv2", "inputs": {"image": ["1", 0], "width": 512, "height": 512}},
	  "3": {"class_type": "CheckpointLoaderSimple", "inputs": {"ckpt_name": "m.safetensors"}},
	  "4": {"class_type": "CLIPTextEncode", "inputs": {"text": "a dancer in the rain", "clip": ["3", 1]}},
	  "5": {"class_type": "CLIPTextEncode", "inputs": {"text": "blurry", "clip": ["3", 1]}},
	  "6": {"class_type": "VAEEncode", "inputs": {"pixels": ["2", 0], "vae": ["3", 2]}},
	  "7": {"class_type": "KSampler", "inputs": {"seed": 5, "steps": 20, "cfg": 7, "sampler_name": "euler", "scheduler": "normal", "denoise": 0.6,
	     "model": ["3", 0], "positive": ["4", 0], "negative": ["5", 0], "latent_image": ["6", 0]}},
	  "8": {"class_type": "VAEDecode", "inputs": {"samples": ["7", 0], "vae": ["3", 2]}},
	  "9": {"class_type": "VHS_VideoCombine", "inputs": {"images": ["8", 0], "frame_rate": 12, "format": "video/h264-mp4", "filename_prefix": "x"}}
	}`
	r := translate(t, []byte(g))
	if r.Kind != KindClip || r.Scene.Prompt != "a dancer in the rain" {
		t.Errorf("the scene is made: %+v", r.Scene)
	}
	if len(r.Inputs) != 1 || r.Inputs[0].Role != RoleInputVideo || r.Inputs[0].Name != "dance.mp4" {
		t.Errorf("the video is asked for: %+v", r.Inputs)
	}
	if !hasLine(r, "VHS_VideoCombine: the clip is saved as video/h264-mp4 (its frame rate and format are the clip's settings)") {
		t.Errorf("the combine's format is not kept: %v", r.Report)
	}
	for _, line := range r.Report {
		if strings.Contains(line, "VHS_LoadVideo") || strings.Contains(line, "ImageResizeKJv2") {
			t.Errorf("a recognised node is reported as untranslated: %q", line)
		}
	}
}

// An IP-Adapter's picture is asked for as a reference and the effect is said.
func TestIPAdapterAsksForItsReferenceAndSaysItsEffect(t *testing.T) {
	g := load(t, "t2i_default.json")
	var m map[string]any
	_ = json.Unmarshal(g, &m)
	m["20"] = map[string]any{"class_type": "LoadImage", "inputs": map[string]any{"image": "style.png"}}
	m["21"] = map[string]any{"class_type": "IPAdapterAdvanced", "inputs": map[string]any{"image": []any{"20", 0}, "model": []any{"4", 0}, "weight": 0.8}}
	m["3"].(map[string]any)["inputs"].(map[string]any)["model"] = []any{"21", 0}
	raw, _ := json.Marshal(m)
	r := translate(t, raw)
	if len(r.Inputs) != 1 || r.Inputs[0].Role != RoleReference || r.Inputs[0].Name != "style.png" {
		t.Errorf("the reference is asked for: %+v", r.Inputs)
	}
	if !hasLine(r, `custom node IPAdapterAdvanced: not translated, the style or subject of its reference picture will not guide the result (use the picture as the scene's reference with an engine that takes one)`) {
		t.Errorf("the effect is not said: %v", r.Report)
	}
}

func TestPreprocessorsAndOnlineNodesSayTheirEffect(t *testing.T) {
	for class, want := range map[string]string{
		"DepthAnythingV2Preprocessor": "its control map is not used",
		"GeminiImage2Node":            "calls an online service",
	} {
		if e, ok := effectOf(class); !ok || !strings.Contains(e, want) {
			t.Errorf("%s: %q %v", class, e, ok)
		}
	}
}
