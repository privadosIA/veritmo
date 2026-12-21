package comfyimport

import (
	"bytes"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

// node is one node of an API graph.
type node struct {
	Class  string                     `json:"class_type"`
	Inputs map[string]json.RawMessage `json:"inputs"`
	Meta   struct {
		Title string `json:"title"`
	} `json:"_meta"`
	id string
}

// graph is the nodes of an API graph, by id, and the ids in a stable order (numeric ids by number, the rest by text).
type graph struct {
	nodes map[string]*node
	ids   []string
}

// parseGraph reads the text of an API graph, bounded. A {"prompt": graph} wrapper (as some tools save it) is accepted.
func parseGraph(data []byte) (*graph, error) {
	if len(data) > MaxJSONBytes {
		return nil, ErrTooLarge
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, ErrNotComfy
	}
	if inner, ok := top["prompt"]; ok && len(top) == 1 {
		var in map[string]json.RawMessage
		if json.Unmarshal(inner, &in) != nil {
			return nil, ErrNotComfy
		}
		top = in
	}
	if len(top) > MaxNodes {
		return nil, ErrTooManyNodes
	}
	if len(top) == 0 {
		return nil, ErrNotComfy
	}
	g := &graph{nodes: make(map[string]*node, len(top))}
	for id, raw := range top {
		var n node
		if err := json.Unmarshal(raw, &n); err != nil || n.Class == "" {
			// The editor format has "nodes" and "links" arrays, and anything else is not a node.
			return nil, ErrNotComfy
		}
		n.id = id
		n.Class = clipText(n.Class, 120)
		n.Meta.Title = clipText(n.Meta.Title, 120)
		g.nodes[id] = &n
		g.ids = append(g.ids, id)
	}
	sort.Slice(g.ids, func(i, j int) bool {
		a, ea := strconv.Atoi(g.ids[i])
		b, eb := strconv.Atoi(g.ids[j])
		if ea == nil && eb == nil && a != b {
			return a < b
		}
		if (ea == nil) != (eb == nil) {
			return ea == nil
		}
		return g.ids[i] < g.ids[j]
	})
	return g, nil
}

// link decodes ["<id>", <output>] and returns the node it points to and the output index. A pair that points to no node is not a link.
func (g *graph) link(raw json.RawMessage) (*node, int, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) < 5 || raw[0] != '[' {
		return nil, 0, false
	}
	var l []json.RawMessage
	if json.Unmarshal(raw, &l) != nil || len(l) != 2 {
		return nil, 0, false
	}
	var id string
	if json.Unmarshal(l[0], &id) != nil {
		var f json.Number
		if json.Unmarshal(l[0], &f) != nil {
			return nil, 0, false
		}
		i, err := f.Int64()
		if err != nil {
			return nil, 0, false
		}
		id = strconv.FormatInt(i, 10)
	}
	n := g.nodes[id]
	if n == nil {
		return nil, 0, false
	}
	var out json.Number
	if json.Unmarshal(l[1], &out) != nil {
		return nil, 0, false
	}
	o, err := out.Int64()
	if err != nil || o < 0 || o > 64 {
		return nil, 0, false
	}
	// A switch only chooses between two inputs: the link goes on to the one its switch selects.
	for depth := 0; n.Class == "ComfySwitchNode" && depth < 8; depth++ {
		key := "on_false"
		if raw, st := g.value(n, "switch"); st == literal && string(bytes.TrimSpace(raw)) == "true" {
			key = "on_true"
		}
		next, no, ok := g.link(n.Inputs[key])
		if !ok {
			break
		}
		n, o = next, int64(no)
	}
	return n, int(o), true
}

// follow is the node an input of n is linked to, or nil.
func (g *graph) follow(n *node, key string) *node {
	if n == nil {
		return nil
	}
	t, _, _ := g.link(n.Inputs[key])
	return t
}

// links are the nodes n takes its inputs from, in the order of the input names.
func (g *graph) links(n *node) []*node {
	keys := make([]string, 0, len(n.Inputs))
	for k := range n.Inputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []*node
	for _, k := range keys {
		if t, _, ok := g.link(n.Inputs[k]); ok {
			out = append(out, t)
		}
	}
	return out
}

// reach is the set of nodes that can be reached from roots along the links, roots included.
func (g *graph) reach(roots []*node) map[string]bool {
	seen := map[string]bool{}
	stack := append([]*node(nil), roots...)
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[n.id] {
			continue
		}
		seen[n.id] = true
		stack = append(stack, g.links(n)...)
	}
	return seen
}

// status says what reading an input found.
type status int

const (
	absent     status = iota // the node has no such input
	literal                  // a value was found
	unresolved               // the input is linked to a node that is not a plain value
)

// value reads an input as a literal, going through the nodes that only hold a value (primitives).
func (g *graph) value(n *node, key string) (json.RawMessage, status) {
	raw, ok := n.Inputs[key]
	if !ok {
		return nil, absent
	}
	for depth := 0; depth < 8; depth++ {
		if string(bytes.TrimSpace(raw)) == "null" {
			return nil, absent
		}
		t, _, isLink := g.link(raw)
		if !isLink {
			return raw, literal
		}
		if !primitives[t.Class] {
			return nil, unresolved
		}
		raw, ok = t.Inputs["value"]
		if !ok {
			return nil, unresolved
		}
	}
	return nil, unresolved
}

func asNumber(raw json.RawMessage) (float64, bool) {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func asInt(raw json.RawMessage) (int64, bool) {
	var n json.Number
	if json.Unmarshal(raw, &n) != nil {
		return 0, false
	}
	if i, err := n.Int64(); err == nil {
		return i, true
	}
	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil || math.IsNaN(f) || math.Abs(f) >= 9e18 || f != math.Trunc(f) {
		return 0, false
	}
	return int64(f), true
}

func asString(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// baseName is a file name as the graph wrote it reduced to its last part: no directory (either separator), no ComfyUI " [input]" annotation, no
// control characters, never "." or "..".
func baseName(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "]") {
		if i := strings.LastIndex(s, " ["); i > 0 {
			s = s[:i]
		}
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(clipText(strings.ReplaceAll(s, "\n", ""), MaxNameBytes))
	if s == "." || s == ".." {
		return ""
	}
	return s
}

// describe is how a node is named in the report: its class and, when it has one, its title.
func describe(n *node) string {
	if n.Meta.Title == "" || n.Meta.Title == n.Class {
		return n.Class
	}
	return n.Class + " (" + strconv.Quote(n.Meta.Title) + ")"
}
