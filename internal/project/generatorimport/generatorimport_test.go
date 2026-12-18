package generatorimport

import (
	"strings"
	"testing"

	"veritmo/internal/project/comfyimport"
)

func hasLine(r *Result, sub string) bool {
	for _, l := range r.Report {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func findModel(r *Result, role, file string) *comfyimport.ModelRef {
	for i := range r.Models {
		if r.Models[i].Role == role && r.Models[i].File == file {
			return &r.Models[i]
		}
	}
	return nil
}

// The picture of the spec: a Civitai picture with a LoRA tag, a schedule, a model hash and ADetailer.
func TestA1111CivitaiPicture(t *testing.T) {
	r, err := FromA1111("a castle <lora:detail:0.6>\nNegative prompt: blurry\nSteps: 30, Sampler: DPM++ 2M, Schedule type: Karras, CFG scale: 6, Seed: 7, Size: 832x1216, Model hash: abcdef1234, Model: juggernaut, ADetailer model: face_yolov8n.pt")
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceA1111 || r.Scene.Prompt != "a castle" || r.Scene.NegativePrompt != "blurry" {
		t.Errorf("prompts: %+v", r.Scene)
	}
	if len(r.Scene.LoRAs) != 1 || r.Scene.LoRAs[0].File != "detail.safetensors" || r.Scene.LoRAs[0].Weight == nil || *r.Scene.LoRAs[0].Weight != 0.6 {
		t.Errorf("LoRA: %+v", r.Scene.LoRAs)
	}
	if r.Scene.Seed == nil || *r.Scene.Seed != 7 || r.Defaults.Steps != 30 || r.Defaults.Sampler != "dpm++2m" || r.Defaults.Resolution != "832x1216" {
		t.Errorf("settings: %+v %+v", r.Scene, r.Defaults)
	}
	if r.Scene.Render == nil || r.Scene.Render.CfgScale == nil || *r.Scene.Render.CfgScale != 6 {
		t.Errorf("cfg: %+v", r.Scene.Render)
	}
	m := findModel(r, comfyimport.RoleCheckpoint, "juggernaut.safetensors")
	if m == nil || m.AutoV2 != "abcdef1234" || r.Defaults.Model != "juggernaut.safetensors" {
		t.Errorf("model: %+v %q", m, r.Defaults.Model)
	}
	if !hasLine(r, "ADetailer face_yolov8n.pt: not translated, the faces will not be redrawn") || !hasLine(r, `scheduler "Karras" is not applied`) {
		t.Errorf("report: %v", r.Report)
	}
	if !r.Differs {
		t.Error("an unread extension must make the scene differ")
	}
	if len(r.Inputs) != 0 {
		t.Errorf("text to image asks for no picture: %+v", r.Inputs)
	}
}

func TestA1111ImageToImage(t *testing.T) {
	r, err := FromA1111("a cat\nSteps: 20, Sampler: Euler a, CFG scale: 7, Seed: 1, Size: 512x512, Denoising strength: 0.4")
	if err != nil {
		t.Fatal(err)
	}
	if r.Scene.Strength == nil || *r.Scene.Strength != 0.4 || len(r.Inputs) != 1 || r.Inputs[0].Role != comfyimport.RoleInitImage {
		t.Errorf("img2img: %+v %+v", r.Scene.Strength, r.Inputs)
	}
	if r.Defaults.Sampler != "euler_a" {
		t.Errorf("sampler: %q", r.Defaults.Sampler)
	}
}

// A Forge picture with a hires fix: the denoising strength belongs to the second pass, so it is not image to image.
func TestA1111HiresFixIsApproximatedNotImageToImage(t *testing.T) {
	r, err := FromA1111("1girl, solo\nNegative prompt: lowres\nSteps: 25, Sampler: Euler, Schedule type: Automatic, CFG scale: 5, Seed: 99, Size: 512x768, Denoising strength: 0.5, Hires upscale: 2, Hires steps: 10, Hires upscaler: 4x-UltraSharp, Version: f1.0.2")
	if err != nil {
		t.Fatal(err)
	}
	if r.Scene.Strength != nil || len(r.Inputs) != 0 {
		t.Errorf("hires is not img2img: %v %+v", r.Scene.Strength, r.Inputs)
	}
	if !hasLine(r, "hires fix x2 with 4x-UltraSharp: approximated") {
		t.Errorf("report: %v", r.Report)
	}
	if hasLine(r, "Automatic") || hasLine(r, "Version") {
		t.Errorf("harmless settings are reported: %v", r.Report)
	}
}

// Quoted values with commas (ADetailer's prompt, a ControlNet unit), JSON (Civitai resources) and the hashes of LoRAs and embeddings.
func TestA1111QuotedAndJSONValues(t *testing.T) {
	text := "masterpiece <lora:add_detail:0.7> <lyco:style:1> <hypernet:old:1>\nNegative prompt: easynegative, bad\n" +
		`Steps: 28, Sampler: DPM++ 2M Karras, CFG scale: 7, Seed: 5, Size: 512x512, Model hash: a1b2c3d4e5, Model: dreamshaper_8, ` +
		`Lora hashes: "add_detail: 7c9d8e1f2a3b, style: 0123456789ab", TI hashes: "easynegative: 66a7279a88dd", ` +
		`ADetailer model: hand_yolov8n.pt, ADetailer prompt: "perfect hands, detailed, sharp", ADetailer confidence: 0.3, ` +
		`ControlNet 0: "Module: canny, Model: control_v11p_sd15_canny [d14c016b], Weight: 1, Resize Mode: Crop and Resize", ` +
		`Civitai resources: [{"type":"checkpoint","modelName":"DreamShaper","modelVersionName":"8","modelVersionId":128713},{"type":"lora","weight":0.7,"modelName":"Add Detail","modelVersionId":87153}], ` +
		`Mystery key: 12`
	r, err := FromA1111(text)
	if err != nil {
		t.Fatal(err)
	}
	if r.Scene.Prompt != "masterpiece" || r.Defaults.Sampler != "dpm++2m" {
		t.Errorf("prompt %q sampler %q", r.Scene.Prompt, r.Defaults.Sampler)
	}
	if len(r.Scene.LoRAs) != 2 {
		t.Fatalf("LoRAs: %+v", r.Scene.LoRAs)
	}
	if m := findModel(r, comfyimport.RoleLoRA, "add_detail.safetensors"); m == nil || m.ShortHash != "7c9d8e1f2a3b" || m.CivitaiVersionID != 87153 {
		t.Errorf("add_detail: %+v", m)
	}
	if m := findModel(r, comfyimport.RoleCheckpoint, "dreamshaper_8.safetensors"); m == nil || m.AutoV2 != "a1b2c3d4e5" || m.CivitaiVersionID != 128713 {
		t.Errorf("checkpoint: %+v", m)
	}
	if m := findModel(r, "embedding", "easynegative.safetensors"); m == nil || m.ShortHash != "66a7279a88dd" {
		t.Errorf("embedding: %+v", m)
	}
	for _, want := range []string{"ADetailer hand_yolov8n.pt: not translated, the hands will not be redrawn", "ControlNet 0 (canny): not translated", "hypernetwork tag", "Mystery key"} {
		if !hasLine(r, want) {
			t.Errorf("report lacks %q: %v", want, r.Report)
		}
	}
	if hasLine(r, "ADetailer prompt") || hasLine(r, "ADetailer confidence") {
		t.Errorf("the options of ADetailer are reported as parts: %v", r.Report)
	}
}

func TestA1111NotAParametersText(t *testing.T) {
	for _, in := range []string{"", "just a caption", `{"sui_image_params": {}}`, "a cat\nSampler: x"} {
		if IsA1111(in) {
			t.Errorf("%q is not A1111 text", in)
		}
	}
	if _, err := FromA1111("no settings here"); err == nil {
		t.Error("a text without the settings line is refused")
	}
}

func TestA1111Bounds(t *testing.T) {
	huge := strings.Repeat("word, ", MaxTextBytes) + "\nSteps: 20, Size: 512x512"
	r, err := FromA1111(huge)
	if err == nil && len(r.Scene.Prompt) > MaxPromptBytes {
		t.Errorf("the prompt is not bounded: %d", len(r.Scene.Prompt))
	}
	r, err = FromA1111("x\nSteps: 999999, CFG scale: 9999, Size: 99999x99999, Seed: -5")
	if err != nil {
		t.Fatal(err)
	}
	if r.Scene.Seed != nil || r.Scene.Render != nil && (r.Scene.Render.Steps != 0 || r.Scene.Render.CfgScale != nil || r.Scene.Render.Resolution != "") {
		t.Errorf("out of range values were used: %+v %v", r.Scene.Render, r.Scene.Seed)
	}
}

func TestSwarmUI(t *testing.T) {
	text := `{"sui_image_params": {"prompt": "a harbour at dawn", "negativeprompt": "blurry", "model": "sdxl_base.safetensors", "seed": 123, "steps": 25, "cfgscale": 7.5,
	  "width": 1024, "height": 768, "sampler": "euler_ancestral", "loras": ["detail", "style"], "loraweights": ["0.5", "0.8"], "initimage": "x.png", "initimagecreativity": 0.5,
	  "images": 1, "swarm_version": "0.9.4", "controlnetmodel": "canny"},
	  "sui_models": [{"name": "sdxl_base.safetensors", "param": "model", "hash": "0x" ` + `}]}`
	text = strings.Replace(text, `"hash": "0x" }]}`, `"hash": "0x31e35c80fc4829d14f90153f4c74cd59c90b779f6afe05a74cd6120b893f7e5b"}]}`, 1)
	r, err := FromSwarmUI(text)
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceSwarmUI || r.Scene.Prompt != "a harbour at dawn" || r.Defaults.Sampler != "euler_a" || r.Defaults.Resolution != "1024x768" {
		t.Errorf("settings: %+v %+v", r.Scene, r.Defaults)
	}
	if len(r.Scene.LoRAs) != 2 || *r.Scene.LoRAs[0].Weight != 0.5 || *r.Scene.LoRAs[1].Weight != 0.8 {
		t.Errorf("LoRAs: %+v", r.Scene.LoRAs)
	}
	if r.Scene.Strength == nil || *r.Scene.Strength != 0.5 || len(r.Inputs) != 1 {
		t.Errorf("init image: %v %+v", r.Scene.Strength, r.Inputs)
	}
	if m := findModel(r, comfyimport.RoleCheckpoint, "sdxl_base.safetensors"); m == nil || len(m.SHA256) != 64 {
		t.Errorf("model hash: %+v", m)
	}
	if !hasLine(r, "controlnetmodel: not translated") {
		t.Errorf("report: %v", r.Report)
	}
	if hasLine(r, "swarm_version") || hasLine(r, "images") {
		t.Errorf("known keys are reported: %v", r.Report)
	}
}

func TestInvokeAI(t *testing.T) {
	meta := `{"generation_mode": "sdxl_txt2img", "positive_prompt": "a lighthouse", "negative_prompt": "lowres", "width": 1024, "height": 1024, "seed": 42, "steps": 30,
	  "cfg_scale": 6.5, "scheduler": "dpmpp_2m", "model": {"key": "k1", "hash": "blake3:abcd", "name": "Juggernaut XL", "base": "sdxl", "type": "main"},
	  "loras": [{"model": {"key": "k2", "hash": "blake3:ef01", "name": "detail_xl", "base": "sdxl", "type": "lora"}, "weight": 0.75}]}`
	r, err := FromInvokeAI(meta, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Source != SourceInvokeAI || r.Scene.Prompt != "a lighthouse" || r.Defaults.Sampler != "dpm++2m" || r.Defaults.Steps != 30 {
		t.Errorf("settings: %+v %+v", r.Scene, r.Defaults)
	}
	if m := findModel(r, comfyimport.RoleCheckpoint, "Juggernaut XL.safetensors"); m == nil {
		t.Errorf("model: %+v", r.Models)
	}
	if len(r.Scene.LoRAs) != 1 || *r.Scene.LoRAs[0].Weight != 0.75 {
		t.Errorf("LoRAs: %+v", r.Scene.LoRAs)
	}
	if _, err := FromInvokeAI(`{"nothing": 1}`, ""); err == nil {
		t.Error("metadata with nothing of InvokeAI is refused")
	}
}
