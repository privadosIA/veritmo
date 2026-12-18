package comfyimport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// editorTwin writes the editor-format workflow of an API graph the way ComfyUI's Save button lays it out: every node with its inputs array (the linked
// ones carry their link id), its outputs and the widget values by position from the table. It is built here and not saved from ComfyUI: the real files
// of the owner join the corpus (task 1.2).
func editorTwin(t *testing.T, api []byte) []byte {
	t.Helper()
	var g map[string]struct {
		Class  string                     `json:"class_type"`
		Inputs map[string]json.RawMessage `json:"inputs"`
		Meta   struct {
			Title string `json:"title"`
		} `json:"_meta"`
	}
	if err := json.Unmarshal(api, &g); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(g))
	for id := range g {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, _ := strconv.Atoi(ids[i])
		b, _ := strconv.Atoi(ids[j])
		return a < b
	})
	var nodes, links []any
	linkID := 0
	for _, id := range ids {
		n := g[id]
		spec, ok := widgetNames(n.Class)
		var inputs []map[string]any
		widgets := []any{}
		used := map[string]bool{}
		if ok {
			for _, name := range spec.names {
				if name == "-" {
					widgets = append(widgets, "randomize")
					continue
				}
				used[name] = true
				raw, has := n.Inputs[name]
				var v any
				if has && !isLinkJSON(raw) {
					_ = json.Unmarshal(raw, &v)
				} else if has {
					v = 0 // a widget converted to an input keeps its slot
				} else {
					v = 0
				}
				widgets = append(widgets, v)
			}
		}
		keys := make([]string, 0, len(n.Inputs))
		for k := range n.Inputs {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			raw := n.Inputs[k]
			if !isLinkJSON(raw) {
				if ok && !used[k] {
					t.Fatalf("node %s (%s): input %q has no place in the widget table", id, n.Class, k)
				}
				continue
			}
			var l []any
			_ = json.Unmarshal(raw, &l)
			from, _ := strconv.Atoi(l[0].(string))
			linkID++
			links = append(links, []any{linkID, from, int(l[1].(float64)), atoiOr(id), len(inputs), "*"})
			in := map[string]any{"name": k, "type": "*", "link": linkID}
			if used[k] {
				in["widget"] = map[string]any{"name": k}
			}
			inputs = append(inputs, in)
		}
		node := map[string]any{"id": atoiOr(id), "type": n.Class, "mode": 0, "inputs": inputs, "outputs": []any{}, "widgets_values": widgets}
		if n.Meta.Title != "" {
			node["title"] = n.Meta.Title
		}
		nodes = append(nodes, node)
	}
	out, err := json.Marshal(map[string]any{"nodes": nodes, "links": links, "version": 0.4})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func atoiOr(s string) int { n, _ := strconv.Atoi(s); return n }

func isLinkJSON(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]")
}

// Every API golden has its editor twin and both give the identical scene (change import-every-generator, 1.1).
func TestEditorTwinsGiveTheSameScene(t *testing.T) {
	for _, name := range []string{"t2i_default", "t2i_two_loras", "img2img", "wan22_i2v", "ltx_i2v", "ltx_i2v_inplace", "controlnet_custom"} {
		t.Run(name, func(t *testing.T) {
			api := load(t, name+".json")
			twin := editorTwin(t, api)
			if !IsEditorFormat(twin) {
				t.Fatal("the twin is not in the editor format")
			}
			want, err := json.Marshal(translate(t, api))
			if err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(translate(t, twin))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Errorf("the editor twin of %s gives another scene\n api:    %s\n editor: %s", name, want, got)
			}
		})
	}
}

func loadEditor(t *testing.T, name string) []byte {
	t.Helper()
	b, err := loadFile(filepath.Join("testdata", "editor", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The plumbing of the editor: Reroutes are followed, a Primitive feeds two seeds, a muted preview is dropped and a bypassed LoRA loader is not applied.
func TestEditorPlumbing(t *testing.T) {
	r := translate(t, loadEditor(t, "plumbing.json"))
	if r.Scene.Prompt != "a lighthouse at dusk" || r.Scene.NegativePrompt != "blurry" {
		t.Errorf("prompts through the Reroutes: %q / %q", r.Scene.Prompt, r.Scene.NegativePrompt)
	}
	if len(r.Scene.LoRAs) != 0 {
		t.Errorf("the bypassed LoRA was applied: %+v", r.Scene.LoRAs)
	}
	for _, m := range r.Models {
		if m.Role == RoleLoRA {
			t.Errorf("the bypassed LoRA is listed as a model: %+v", m)
		}
	}
	if r.Scene.Seed == nil || *r.Scene.Seed != 4242 {
		t.Errorf("seed from the Primitive: %v", r.Scene.Seed)
	}
	if r.Differs {
		t.Errorf("a plain editor workflow reports it differs: %v", r.Report)
	}
}

// The sampler and its encoders inside a subgraph give the same scene as outside it.
func TestEditorSubgraphIsExpanded(t *testing.T) {
	inside := translate(t, loadEditor(t, "subgraph.json"))
	outside := translate(t, loadEditor(t, "flat.json"))
	a, _ := json.Marshal(inside)
	b, _ := json.Marshal(outside)
	if string(a) != string(b) {
		t.Errorf("the subgraph changes the scene:\n inside:  %s\n outside: %s", a, b)
	}
	if inside.Scene.Prompt == "" || len(inside.Models) == 0 {
		t.Errorf("nothing was read through the subgraph: %+v", inside)
	}
}

// A node with more values than its table names is reported and not read by position; its links are kept.
func TestEditorTableMismatchIsReportedNotGuessed(t *testing.T) {
	r := translate(t, loadEditor(t, "mismatch.json"))
	found := false
	for _, line := range r.Report {
		if strings.Contains(line, "KSampler") && strings.Contains(line, "could not be read") {
			found = true
		}
	}
	if !found {
		t.Fatalf("the unreadable KSampler is not reported: %v", r.Report)
	}
	if !r.Differs {
		t.Error("an unreadable node must make the scene differ")
	}
	if r.Scene.Seed != nil {
		t.Errorf("a seed was read from a table that does not match: %d", *r.Scene.Seed)
	}
	if r.Scene.Prompt != "a lighthouse at dusk" {
		t.Errorf("the links were not kept: prompt %q", r.Scene.Prompt)
	}
}

func TestEditorLinksInObjectForm(t *testing.T) {
	api := load(t, "t2i_default.json")
	twin := editorTwin(t, api)
	var wf map[string]json.RawMessage
	_ = json.Unmarshal(twin, &wf)
	var list [][]any
	_ = json.Unmarshal(wf["links"], &list)
	objs := make([]any, 0, len(list))
	for _, l := range list {
		objs = append(objs, map[string]any{"id": l[0], "origin_id": l[1], "origin_slot": l[2], "target_id": l[3], "target_slot": l[4], "type": l[5]})
	}
	wf["links"], _ = json.Marshal(objs)
	obj, _ := json.Marshal(wf)
	want, _ := json.Marshal(translate(t, api))
	got, _ := json.Marshal(translate(t, obj))
	if string(got) != string(want) {
		t.Errorf("links in object form give another scene:\n %s\n %s", want, got)
	}
}

func TestEditorMutedOutputNodeAndBounds(t *testing.T) {
	r, err := Translate([]byte(`{"nodes":[],"links":[]}`))
	if err != nil || r.Scene.Prompt != "" || len(r.Report) == 0 {
		t.Errorf("an editor workflow with no node is said to have nothing, not refused: %+v %v", r, err)
	}
	if _, err := Translate([]byte(`{"nodes":"x","links":[]}`)); err == nil {
		t.Error("nodes that are not a list are not an editor workflow")
	}
}

func loadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// A legacy group node is expanded with its inner nodes: the scene is the same as with the node outside the group.
func TestEditorGroupNodeIsExpanded(t *testing.T) {
	a, _ := json.Marshal(translate(t, loadEditor(t, "groupnode.json")))
	b, _ := json.Marshal(translate(t, loadEditor(t, "flat.json")))
	if string(a) != string(b) {
		t.Errorf("the group node changes the scene:\n group: %s\n flat:  %s", a, b)
	}
}

// KJNodes' Set and Get nodes exist only in the editor: a Get takes the value of the Set with its name.
func TestEditorSetAndGetNodes(t *testing.T) {
	var wf map[string]any
	_ = json.Unmarshal(loadEditor(t, "flat.json"), &wf)
	nodes := wf["nodes"].([]any)
	links := wf["links"].([]any)
	// The model goes through a SetNode "model" and a GetNode "model" before the sampler (link 3: node 1 slot 0 -> node 8 slot 0).
	nodes = append(nodes,
		map[string]any{"id": 20, "type": "SetNode", "mode": 0, "inputs": []any{map[string]any{"name": "MODEL", "type": "MODEL", "link": 30}}, "outputs": []any{map[string]any{"name": "MODEL", "type": "MODEL"}}, "widgets_values": []any{"model"}},
		map[string]any{"id": 21, "type": "GetNode", "mode": 0, "inputs": []any{}, "outputs": []any{map[string]any{"name": "MODEL", "type": "MODEL"}}, "widgets_values": []any{"model"}},
	)
	for _, l := range links {
		if row := l.([]any); row[0].(float64) == 3 {
			row[1], row[2] = 21, 0
		}
	}
	links = append(links, []any{30, 1, 0, 20, 0, "MODEL"})
	wf["nodes"], wf["links"] = nodes, links
	raw, _ := json.Marshal(wf)
	a, _ := json.Marshal(translate(t, raw))
	b, _ := json.Marshal(translate(t, loadEditor(t, "flat.json")))
	if string(a) != string(b) {
		t.Errorf("Set and Get change the scene:\n %s\n %s", a, b)
	}
}
