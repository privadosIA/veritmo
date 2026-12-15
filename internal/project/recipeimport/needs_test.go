package recipeimport

import (
	"testing"

	"veritmo/internal/project/installplan"
)

func TestComponentOf_TheProgramEachEngineRunsOn(t *testing.T) {
	for engine, want := range map[string]string{"sd": "sd", "wan2.2": "sd", "ltx-2.3": "sd", "minimax-h3": "sd", "ace-step": "acestep", "heartmula": "heartmula", "diffrhythm2": "diffrhythm2", "triposr": "triposr", "": "", "browser": ""} {
		if got := ComponentOf(engine); got != want {
			t.Errorf("ComponentOf(%q) = %q, want %q", engine, got, want)
		}
	}
}

func TestNeedsOf_ModelsLorasTheirBaseAndTheProgram(t *testing.T) {
	p := &Plan{Engine: "sd", Base: "base.safetensors", Models: []Model{
		{File: "base.safetensors", Role: "diffusion_model", SHA256: "aa"},
		{File: "style.safetensors", Role: "lora", URL: "https://huggingface.co/x/style.safetensors"}}}
	needs := NeedsOf(p)
	if len(needs) != 3 {
		t.Fatalf("needs = %+v", needs)
	}
	if needs[0].File != "base.safetensors" || needs[0].SHA256 != "aa" || needs[0].Kind == installplan.KindLoRA {
		t.Errorf("model = %+v", needs[0])
	}
	if needs[1].Kind != installplan.KindLoRA || needs[1].Base != "base.safetensors" || needs[1].URL == "" {
		t.Errorf("lora = %+v", needs[1])
	}
	if needs[2].Kind != installplan.KindComponent || needs[2].File != "sd" {
		t.Errorf("program = %+v", needs[2])
	}
	// a ComfyUI picture runs on sd even though it records no engine; a model that is its own base lists no base
	c := NeedsOf(&Plan{Source: SourceComfyUI, Base: "m.safetensors", Models: []Model{{File: "m.safetensors", Role: "lora"}}})
	if len(c) != 2 || c[0].Base != "" || c[1].File != "sd" {
		t.Errorf("comfyui = %+v", c)
	}
	if len(NeedsOf(&Plan{})) != 0 {
		t.Error("an empty plan needs nothing")
	}
}
