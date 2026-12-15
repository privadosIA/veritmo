package comfyimport

import (
	"encoding/json"
	"path"
	"strings"
)

// ModelURL is a model a ComfyUI workflow says where to get: recent workflows carry a `models` list (name, url, directory) for the "missing models" dialog of
// ComfyUI. The address is only a proposal: Veritmo shows it and downloads from it only on an allowed host, in a safe format and after the person has seen it.
type ModelURL struct {
	Name      string `json:"name"`
	URL       string `json:"url"`
	Directory string `json:"directory,omitempty"`
}

const (
	maxModelURLs = 200
	maxURLBytes  = 2048
)

// ModelURLs reads the models a workflow (the editor graph, the "workflow" text of a ComfyUI file or a workflow .json) lists with an address: the top-level
// list, `extra.models`, the `properties.models` of its nodes and those of the nodes of its subgraphs (`definitions.subgraphs`). Names are base names; an entry with no name or with an address that is not http(s) is left out.
// It is bounded like Translate: a text over MaxJSONBytes or a graph over MaxNodes nodes gives nothing.
func ModelURLs(workflow []byte) []ModelURL {
	if len(workflow) == 0 || len(workflow) > MaxJSONBytes {
		return nil
	}
	var doc struct {
		Models []json.RawMessage `json:"models"`
		Extra  struct {
			Models []json.RawMessage `json:"models"`
		} `json:"extra"`
		Nodes []struct {
			Properties struct {
				Models []json.RawMessage `json:"models"`
			} `json:"properties"`
		} `json:"nodes"`
		// Definitions holds the subgraphs of a workflow (a node that stands for a graph of its own): their nodes carry the models too.
		Definitions struct {
			Subgraphs []struct {
				Nodes []struct {
					Properties struct {
						Models []json.RawMessage `json:"models"`
					} `json:"properties"`
				} `json:"nodes"`
			} `json:"subgraphs"`
		} `json:"definitions"`
	}
	if json.Unmarshal(workflow, &doc) != nil || len(doc.Nodes) > MaxNodes {
		return nil
	}
	var out []ModelURL
	seen := map[string]bool{}
	add := func(list []json.RawMessage) {
		for _, raw := range list {
			if len(out) >= maxModelURLs {
				return
			}
			var m struct {
				Name      string `json:"name"`
				URL       string `json:"url"`
				Directory string `json:"directory"`
			}
			if json.Unmarshal(raw, &m) != nil {
				continue
			}
			name := path.Base(strings.ReplaceAll(strings.TrimSpace(m.Name), `\`, "/"))
			url := strings.TrimSpace(m.URL)
			if name == "" || name == "." || name == "/" || len(name) > MaxNameBytes || len(url) > maxURLBytes ||
				(!strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://")) || seen[name] {
				continue
			}
			seen[name] = true
			out = append(out, ModelURL{Name: name, URL: url, Directory: path.Base(m.Directory)})
		}
	}
	add(doc.Models)
	add(doc.Extra.Models)
	for _, n := range doc.Nodes {
		add(n.Properties.Models)
	}
	for _, sg := range doc.Definitions.Subgraphs {
		if len(sg.Nodes) > MaxNodes {
			continue
		}
		for _, n := range sg.Nodes {
			add(n.Properties.Models)
		}
	}
	return out
}
