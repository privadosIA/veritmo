package recipeimport

// jsonfile.go opens a ComfyUI workflow saved as a .json file (what ComfyUI's Save (API format) writes and what people share), the same graph that is read
// from the `prompt` text of its pictures. The file is read by its content, never by its name or its content type: JSON has no signature, so a file whose
// first character is `{` or `[` is looked at, and it is a workflow only when it is a graph of nodes.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"

	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/recipe"
)

var (
	// ErrNotWorkflow is a JSON file that is not a ComfyUI graph (a dataset, a scenes.yaml written as JSON, anything else). It is the answer 415.
	ErrNotWorkflow = errors.New("this JSON file is not a ComfyUI workflow: Veritmo opens a workflow saved with «Save (API format)» in ComfyUI, an object whose keys are node ids, each with a class_type and its inputs")
	// ErrEditorWorkflow is a workflow in the editor format (`nodes` and `links`): it has the widgets by position, not by name, so it cannot be read. It is the
	// answer 422.
	ErrEditorWorkflow = errors.New("this is a ComfyUI workflow in the editor format (nodes and links), which Veritmo cannot read: save it again in ComfyUI with «Save (API format)» (enable «Dev mode options» in the settings if the menu does not show it) and open that file")
)

// readJSONText returns the text of a file that is JSON by its content (its first character, after a byte-order mark and blanks, is `{` or `[`), read up to
// the longest graph plus one byte so that a larger file is noticed without being loaded. ok is false for any other file.
func readJSONText(path string) (text []byte, ok bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, comfyimport.MaxJSONBytes+1))
	if err != nil {
		return nil, false, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first := bytes.TrimLeft(data, " \t\r\n")
	if len(first) == 0 || (first[0] != '{' && first[0] != '[') {
		return nil, false, nil
	}
	return data, true, nil
}

// fromJSON builds the plan of a ComfyUI workflow written as JSON. The API graph is the object itself; a file that wraps it as {"prompt": graph} (with the
// editor graph beside it as "workflow", as some tools save both) is read the same way, and the editor graph then only supplies the addresses of the models.
func fromJSON(data []byte, lookup Lookup) (*Plan, error) {
	if len(data) > comfyimport.MaxJSONBytes {
		return nil, comfyimport.ErrTooLarge
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return nil, ErrNotWorkflow
	}
	if isEditorFormat(top) {
		return fromEditor(data, lookup)
	}
	b := recipe.Blob{Comfy: string(data)}
	if prompt, ok := top["prompt"]; ok && len(top) <= 2 {
		if wf, has := top["workflow"]; has || len(top) == 1 {
			b = recipe.Blob{Comfy: string(prompt), Workflow: string(wf)}
		}
	}
	plan, err := FromBlob(b, lookup) // a nil lookup is handled there
	if errors.Is(err, comfyimport.ErrNotComfy) {
		return nil, ErrNotWorkflow
	}
	return plan, err
}

// isEditorFormat tells the file ComfyUI's Save button writes: `nodes` and `links` are lists, and there is no node with a class_type at the top.
func isEditorFormat(top map[string]json.RawMessage) bool {
	nodes, hasNodes := top["nodes"]
	links, hasLinks := top["links"]
	return hasNodes && hasLinks && isList(nodes) && isList(links)
}

func isList(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '['
}

// KindWorkflow is the kind of the plan of a workflow that cannot be made again (the editor format): it only lists the models the workflow names.
const KindWorkflow = "workflow"

// fromEditor is the plan of a workflow in the editor format. It cannot be translated (its widgets are by position and not by name), but the models it names
// with an address (`properties.models`, also those of its subgraphs) are what the person can have downloaded: the plan lists them, with what this server has of
// each, and says in `refused` why nothing is offered to make again. A workflow that names no model with an address has nothing to offer: ErrEditorWorkflow.
func fromEditor(data []byte, lookup Lookup) (*Plan, error) {
	urls := comfyimport.ModelURLs(data)
	if len(urls) == 0 {
		return nil, ErrEditorWorkflow
	}
	if lookup == nil {
		lookup = func(string) Info { return Info{} }
	}
	r := &recipe.Recipe{}
	for _, u := range urls {
		role := editorRole(u.Directory)
		if role == comfyimport.RoleLoRA {
			r.LoRAs = append(r.LoRAs, recipe.LoRA{File: u.Name})
		} else {
			r.Files = append(r.Files, recipe.File{File: u.Name, Role: role})
		}
	}
	p := &Plan{Source: SourceComfyUI, Kind: KindWorkflow, Differs: true}
	p.Models = modelsOf(r, lookup)
	for i := range p.Models {
		for _, u := range urls {
			if u.Name == p.Models[i].File {
				p.Models[i].URL = u.URL
			}
		}
	}
	p.Report = []string{"this workflow is in the editor format (nodes and links): Veritmo cannot read its settings from it, only the models it names"}
	p.Refused = ErrEditorWorkflow.Error()
	return p, nil
}

// editorRole is the role of a model from the folder ComfyUI keeps it in (the `directory` of the workflow's `models` list).
func editorRole(dir string) string {
	switch dir {
	case "loras":
		return comfyimport.RoleLoRA
	case "checkpoints":
		return comfyimport.RoleCheckpoint
	case "diffusion_models", "unet":
		return comfyimport.RoleDiffusionModel
	case "text_encoders", "clip":
		return comfyimport.RoleTextEncoder
	case "vae":
		return comfyimport.RoleVAE
	case "upscale_models":
		return comfyimport.RoleUpscale
	case "clip_vision":
		return comfyimport.RoleClipVision
	}
	return dir
}
