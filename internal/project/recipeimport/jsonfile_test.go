package recipeimport

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/project/comfyimport"
)

// graph is the API graph of a plain text-to-image workflow, the one the translator's own tests use.
func graph(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "comfyimport", "testdata", "t2i_default.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func openText(t *testing.T, text string) (*Plan, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "workflow.bin") // the name says nothing: the content decides
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return Open(context.Background(), nil, p, nil)
}

func TestOpen_AComfyUIWorkflowInJSONIsReadLikeThePictureThatCarriesIt(t *testing.T) {
	plan, err := openText(t, graph(t))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Source != SourceComfyUI || plan.Kind == "" || plan.Again == "" {
		t.Fatalf("source %q kind %q again %d bytes", plan.Source, plan.Kind, len(plan.Again))
	}
	if plan.Dataset == "" || len(plan.Models) == 0 {
		t.Fatalf("a workflow offers its dataset entry and names its models: %+v", plan)
	}
}

func TestOpen_AWorkflowWrappedAsPromptAndABOMAreRead(t *testing.T) {
	wrapped := `{"prompt": ` + graph(t) + `, "workflow": {"nodes": [], "links": []}}`
	for name, text := range map[string]string{
		"wrapped":         wrapped,
		"prompt only":     `{"prompt": ` + graph(t) + `}`,
		"byte-order mark": "\xef\xbb\xbf  \n" + graph(t),
	} {
		plan, err := openText(t, text)
		if err != nil || plan.Source != SourceComfyUI {
			t.Fatalf("%s: %v %+v", name, err, plan)
		}
	}
}

func TestOpen_AnEditorWorkflowIsConvertedAndOpenedLikeItsAPIExport(t *testing.T) {
	editor, err := os.ReadFile(filepath.Join("..", "comfyimport", "testdata", "editor", "flat.json"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := openText(t, string(editor))
	if err != nil {
		t.Fatal(err)
	}
	if plan.Source != SourceComfyUI || plan.Again == "" || plan.Refused != "" || !strings.Contains(plan.Again, "a lighthouse at dusk") {
		t.Fatalf("an editor workflow opens as a scene: %+v", plan)
	}
	if len(plan.Models) != 1 || plan.Models[0].File != "model.safetensors" {
		t.Fatalf("models: %+v", plan.Models)
	}
}

func TestOpen_AnyOtherJSONIsNotAWorkflow(t *testing.T) {
	for name, text := range map[string]string{
		"a dataset":   `{"scenes": [{"id": "a", "prompt": "a cat"}]}`,
		"a list":      `[1, 2, 3]`,
		"a prompt":    `{"prompt": "a cat on a roof"}`,
		"empty":       `{}`,
		"not a node":  `{"1": {"inputs": {}}}`,
		"broken JSON": `{"1": `,
	} {
		_, err := openText(t, text)
		if !errors.Is(err, ErrNotWorkflow) {
			t.Fatalf("%s: got %v", name, err)
		}
	}
}

func TestOpen_AJSONOverTheGraphLimitIsRefusedWithoutBeingLoaded(t *testing.T) {
	_, err := openText(t, `{"1": {"class_type": "X", "inputs": {"text": "`+strings.Repeat("a", comfyimport.MaxJSONBytes)+`"}}}`)
	if !errors.Is(err, comfyimport.ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

// editorWithModels is a workflow in the editor format whose models (with their addresses) are inside a subgraph, as ComfyUI saves the newer ones.
const editorWithModels = `{"nodes": [{"id": 9, "type": "SaveImage"}], "links": [],
	"definitions": {"subgraphs": [{"nodes": [
		{"id": 2, "type": "UNETLoader", "properties": {"models": [{"name": "qwen_edit.safetensors", "url": "https://huggingface.co/Org/Edit/resolve/main/qwen_edit.safetensors", "directory": "diffusion_models"}]}},
		{"id": 3, "type": "VAELoader", "properties": {"models": [{"name": "vae.safetensors", "url": "https://huggingface.co/Org/Edit/resolve/main/vae.safetensors", "directory": "vae"}]}},
		{"id": 4, "type": "LoraLoaderModelOnly", "properties": {"models": [{"name": "light.safetensors", "url": "https://huggingface.co/Other/Light/resolve/main/light.safetensors", "directory": "loras"}]}}]}]}}`

func TestOpen_AnEditorWorkflowThatNamesModelsOffersThemToDownload(t *testing.T) {
	plan, err := openText(t, editorWithModels)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Source != SourceComfyUI || plan.Again == "" || plan.Refused != "" {
		t.Fatalf("an editor workflow is converted and offered again: %+v", plan)
	}
	if len(plan.Models) != 3 {
		t.Fatalf("models: %+v", plan.Models)
	}
	for _, m := range plan.Models {
		if m.URL == "" || m.State != StateUnknown {
			t.Errorf("%+v", m)
		}
	}
	if plan.Models[2].Role != "lora" || plan.Models[0].Role != "diffusion_model" || plan.Models[1].Role != "vae" {
		t.Errorf("roles: %+v", plan.Models)
	}
	programs := 0
	for _, n := range NeedsOf(plan) {
		if n.Kind == "component" {
			programs++
		}
	}
	if programs != 1 {
		t.Errorf("a workflow that is made again needs its program: %+v", NeedsOf(plan))
	}
}

// The LTX 2.3 image-to-video workflow that prepares its picture and puts it into an empty latent asks for the picture, and the clip's prompt is in the
// dataset entry and in what makes the item again.
func TestOpen_AnLTXInplaceWorkflowAsksForItsPictureAndCarriesItsPrompt(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "comfyimport", "testdata", "ltx_i2v_inplace.json"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := openText(t, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Inputs) != 1 || plan.Inputs[0].Role != "first_frame" || plan.Inputs[0].Name != "start-frame.png" {
		t.Fatalf("inputs: %+v", plan.Inputs)
	}
	const prompt = "a calm street at dusk, the camera pushes slowly forward, a cyclist rides past"
	if !strings.Contains(plan.Dataset, prompt) || !strings.Contains(plan.Dataset, "Motion:") {
		t.Errorf("the dataset entry lacks the clip's prompt: %s", plan.Dataset)
	}
	if plan.Kind != "clip" || !strings.Contains(plan.Again, "motion_prompt: "+prompt) {
		t.Errorf("kind %q, again: %s", plan.Kind, plan.Again)
	}
	if !plan.Differs {
		t.Error("a picture the file does not carry makes the result differ")
	}
}
