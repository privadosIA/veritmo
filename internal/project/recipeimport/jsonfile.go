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
	ErrNotWorkflow = errors.New("this JSON file is not a ComfyUI workflow: Veritmo opens a workflow saved from ComfyUI, either in the editor format (an object with `nodes` and `links`) or in the API format (an object whose keys are node ids, each with a class_type and its inputs)")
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
func fromJSON(data []byte, lookup Lookup, opts ...Option) (*Plan, error) {
	if len(data) > comfyimport.MaxJSONBytes {
		return nil, comfyimport.ErrTooLarge
	}
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return nil, ErrNotWorkflow
	}
	if isEditorFormat(top) {
		return fromEditor(data, lookup, optionsOf(opts))
	}
	b := recipe.Blob{Comfy: string(data)}
	if prompt, ok := top["prompt"]; ok && len(top) <= 2 {
		if wf, has := top["workflow"]; has || len(top) == 1 {
			b = recipe.Blob{Comfy: string(prompt), Workflow: string(wf)}
		}
	}
	plan, err := FromBlob(b, lookup, opts...) // a nil lookup is handled there
	if errors.Is(err, comfyimport.ErrNotComfy) {
		return nil, ErrNotWorkflow
	}
	return plan, err
}

// isEditorFormat tells the file ComfyUI's Save button writes: `nodes` and `links` are lists.
func isEditorFormat(top map[string]json.RawMessage) bool {
	nodes, hasNodes := top["nodes"]
	links, hasLinks := top["links"]
	return hasNodes && hasLinks && isList(nodes) && isList(links)
}

func isList(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '['
}

// fromEditor is the plan of a workflow in the editor format: it is converted to the API graph (widgets named from the table of each node, links rebuilt,
// subgraphs expanded) and opens exactly as its API export would. The models it names with an address (`properties.models`, also those of its subgraphs) are
// added to the plan when the graph did not reach them, with their address, so that the person can have them downloaded.
func fromEditor(data []byte, lookup Lookup, o options) (*Plan, error) {
	p, err := fromComfy(recipe.Blob{Comfy: string(data), Workflow: string(data)}, lookupOrNone(lookup), o)
	if err != nil {
		if errors.Is(err, comfyimport.ErrNotComfy) {
			return nil, ErrNotWorkflow
		}
		return nil, err
	}
	lookup = lookupOrNone(lookup)
	have := map[string]bool{}
	for _, m := range p.Models {
		have[m.File] = true
	}
	r := &recipe.Recipe{}
	var extra []comfyimport.ModelURL
	for _, u := range comfyimport.ModelURLs(data) {
		if have[u.Name] {
			continue
		}
		extra = append(extra, u)
		if role := editorRole(u.Directory); role == comfyimport.RoleLoRA {
			r.LoRAs = append(r.LoRAs, recipe.LoRA{File: u.Name})
		} else {
			r.Files = append(r.Files, recipe.File{File: u.Name, Role: role})
		}
	}
	for _, m := range modelsOf(r, lookup) {
		for _, u := range extra {
			if u.Name == m.File {
				m.URL = u.URL
			}
		}
		p.Models = append(p.Models, m)
	}
	if reason := licenceRefusal(p.Models); reason != "" && p.Refused == "" {
		p.Refused, p.Again = reason, ""
	}
	return p, nil
}

func lookupOrNone(lookup Lookup) Lookup {
	if lookup == nil {
		return func(string) Info { return Info{} }
	}
	return lookup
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
