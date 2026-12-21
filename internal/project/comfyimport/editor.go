package comfyimport

// editor.go converts a ComfyUI workflow in the editor format (what the Save button writes: `nodes` and `links`, the widget values by position) into the API
// graph the translator reads, so that it opens exactly as its API export would (change import-every-generator, design D1). Nothing is executed: the
// conversion names the widget values from the table in widgets.go, rebuilds the links and resolves the nodes that only exist in the editor.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// The most levels of subgraphs inside subgraphs that are expanded.
const maxSubgraphDepth = 8

// The modes of an editor node that matter: a muted one is not run, a bypassed one passes its inputs through.
const (
	modeNever  = 2
	modeBypass = 4
)

// IsEditorFormat tells the file ComfyUI's Save button writes: `nodes` and `links` are lists.
func IsEditorFormat(data []byte) bool {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return false
	}
	return isList(top["nodes"]) && isList(top["links"])
}

func isList(raw json.RawMessage) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) > 0 && raw[0] == '['
}

// ConvertEditor turns an editor-format workflow into an API graph (JSON) and says what it could not read: the nodes whose settings did not match the widget
// table (their links are kept, their values never guessed) and the parts that were left out.
func ConvertEditor(data []byte) (api []byte, notes []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			api, notes, err = nil, nil, fmt.Errorf("comfyimport: internal error: %v", r)
		}
	}()
	if len(data) > MaxJSONBytes {
		return nil, nil, ErrTooLarge
	}
	var wf editorWorkflow
	if json.Unmarshal(data, &wf) != nil {
		return nil, nil, ErrNotComfy
	}
	if len(wf.Nodes) > MaxNodes {
		return nil, nil, ErrTooManyNodes
	}
	b := &builder{nodes: map[string]*flatNode{}, subgraphs: map[string]*subgraphDef{}, groups: wf.Extra.GroupNodes, seen: map[string]bool{}, overrides: map[string]json.RawMessage{}}
	for i := range wf.Definitions.Subgraphs {
		d := &wf.Definitions.Subgraphs[i]
		b.subgraphs[d.ID] = d
	}
	if err := b.expandIn(wf.Nodes, parseLinks(wf.Links), "", "", 0); err != nil {
		return nil, nil, err
	}
	out := b.api()
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, nil, err
	}
	return raw, b.notes, nil
}

// editorWorkflow is the part of the file the conversion reads.
type editorWorkflow struct {
	Nodes       []editorNode    `json:"nodes"`
	Links       json.RawMessage `json:"links"`
	Definitions struct {
		Subgraphs []subgraphDef `json:"subgraphs"`
	} `json:"definitions"`
	Extra struct {
		GroupNodes map[string]groupDef `json:"groupNodes"`
	} `json:"extra"`
}

type editorNode struct {
	ID      json.RawMessage `json:"id"`
	Type    string          `json:"type"`
	Mode    int             `json:"mode"`
	Title   string          `json:"title"`
	Inputs  []editorInput   `json:"inputs"`
	Outputs []editorOutput  `json:"outputs"`
	Widgets json.RawMessage `json:"widgets_values"`
	// Properties.ProxyWidgets lists, for a subgraph node, the widgets of its inner nodes it shows ([inner node id, widget name]); its widgets_values are theirs.
	Properties struct {
		ProxyWidgets [][]string `json:"proxyWidgets"`
	} `json:"properties"`
}

type editorInput struct {
	Name   string          `json:"name"`
	Type   string          `json:"type"`
	Link   *int            `json:"link"`
	Widget json.RawMessage `json:"widget"`
}

type editorOutput struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// subgraphDef is a subgraph of the workflow: a node whose type is its id stands for these nodes, with the node's inputs and outputs wired through the
// virtual nodes -10 (inputs) and -20 (outputs).
type subgraphDef struct {
	ID    string          `json:"id"`
	Nodes []editorNode    `json:"nodes"`
	Links json.RawMessage `json:"links"`
}

// groupDef is a legacy group node (extra.groupNodes): its nodes by index, the links between them as [from index, from slot, to index, to slot, type] and the
// outputs it exposes as [index, slot, type].
type groupDef struct {
	Nodes    []editorNode        `json:"nodes"`
	Links    [][]json.RawMessage `json:"links"`
	External [][]json.RawMessage `json:"external"`
}

// linkRec is one link of the editor: where it comes from and where it goes.
type linkRec struct {
	From, FromSlot, To, ToSlot int
}

// parseLinks reads the links of a workflow keyed by link id; both the list form [id, from, fromSlot, to, toSlot, type] and the object form of the newer
// editor are understood.
func parseLinks(raw json.RawMessage) map[int]linkRec {
	out := map[int]linkRec{}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return out
	}
	for _, item := range list {
		var arr []json.RawMessage
		if json.Unmarshal(item, &arr) == nil && len(arr) >= 5 {
			var v [5]int
			ok := true
			for i := 0; i < 5; i++ {
				if json.Unmarshal(arr[i], &v[i]) != nil {
					ok = false
				}
			}
			if ok {
				out[v[0]] = linkRec{From: v[1], FromSlot: v[2], To: v[3], ToSlot: v[4]}
			}
			continue
		}
		var obj struct {
			ID         int `json:"id"`
			OriginID   int `json:"origin_id"`
			OriginSlot int `json:"origin_slot"`
			TargetID   int `json:"target_id"`
			TargetSlot int `json:"target_slot"`
		}
		if json.Unmarshal(item, &obj) == nil {
			out[obj.ID] = linkRec{From: obj.OriginID, FromSlot: obj.OriginSlot, To: obj.TargetID, ToSlot: obj.TargetSlot}
		}
	}
	return out
}

// src is the output of a node a value comes from.
type src struct {
	node string
	slot int
}

// flatInput is one input of a node: where it is linked from, when it is.
type flatInput struct {
	name, typ string
	from      *src
	widget    bool
}

// The kinds of flat node.
const (
	kindNormal   = iota
	kindInstance // a subgraph or a group node: its outputs come from inside
	kindSubInput // the inputs of a subgraph seen from inside
)

type flatNode struct {
	id, class, title string
	mode             int
	kind             int
	ins              []flatInput
	outTypes         []string
	widgets          json.RawMessage
	proxy            [][]string
	// outSrc is, for an instance, the inner output each of its outputs is.
	outSrc map[int]src
	// inst is, for the inputs of a subgraph, the instance they stand for.
	inst *flatNode
}

type builder struct {
	nodes     map[string]*flatNode
	order     []string
	subgraphs map[string]*subgraphDef
	groups    map[string]groupDef
	notes     []string
	seen      map[string]bool
	// overrides are the values a subgraph node holds for widgets of its inner nodes ("<node id>|<widget>").
	overrides map[string]json.RawMessage
}

func (b *builder) note(msg string) {
	if b.seen[msg] || len(b.notes) >= MaxReport {
		return
	}
	b.seen[msg] = true
	b.notes = append(b.notes, msg)
}

// nodeID is the id of an editor node as text; a node without one (a workflow written by hand) takes its position, so that it cannot collide.
func nodeID(raw json.RawMessage, index int) string {
	if s := strings.Trim(strings.TrimSpace(string(raw)), `"`); s != "" && s != "null" {
		return s
	}
	return "n" + strconv.Itoa(index)
}

// add records a flat node, refusing a graph that grows past the bound.
func (b *builder) add(n *flatNode) error {
	if len(b.nodes) >= MaxNodes*2 {
		return ErrTooManyNodes
	}
	b.nodes[n.id] = n
	b.order = append(b.order, n.id)
	return nil
}

// flatOf makes the flat node of an editor node: its inputs with where they link from (links are those of the scope the node is in; subIn is the id of the
// virtual node a link from -10 comes from).
func flatOf(n editorNode, id, prefix, subIn string, links map[int]linkRec) *flatNode {
	f := &flatNode{id: id, class: n.Type, title: n.Title, mode: n.Mode, widgets: n.Widgets, proxy: n.Properties.ProxyWidgets}
	for _, in := range n.Inputs {
		fi := flatInput{name: in.Name, typ: in.Type, widget: len(in.Widget) > 0 && string(bytes.TrimSpace(in.Widget)) != "null"}
		if in.Link != nil {
			if l, ok := links[*in.Link]; ok {
				fi.from = originOf(l, prefix, subIn)
			}
		}
		f.ins = append(f.ins, fi)
	}
	for _, o := range n.Outputs {
		f.outTypes = append(f.outTypes, o.Type)
	}
	return f
}

func originOf(l linkRec, prefix, subIn string) *src {
	if l.From == -10 {
		if subIn == "" {
			return nil
		}
		return &src{node: subIn, slot: l.FromSlot}
	}
	return &src{node: prefix + strconv.Itoa(l.From), slot: l.FromSlot}
}

// expandIn adds the nodes of a scope (the workflow, or the inside of a subgraph) under a prefix.
func (b *builder) expandIn(nodes []editorNode, links map[int]linkRec, prefix, subIn string, depth int) error {
	for i, n := range nodes {
		id := prefix + nodeID(n.ID, i)
		f := flatOf(n, id, prefix, subIn, links)
		if def := b.subgraphs[n.Type]; def != nil {
			if depth >= maxSubgraphDepth {
				b.note(fmt.Sprintf("a subgraph nested more than %d levels deep was not expanded", maxSubgraphDepth))
				if err := b.add(f); err != nil {
					return err
				}
				continue
			}
			if err := b.instantiateSubgraph(f, def, depth); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(n.Type, "workflow>") {
			if g, ok := b.groups[strings.TrimPrefix(n.Type, "workflow>")]; ok {
				if err := b.instantiateGroup(f, g); err != nil {
					return err
				}
				continue
			}
		}
		if err := b.add(f); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) instantiateSubgraph(inst *flatNode, def *subgraphDef, depth int) error {
	inst.kind = kindInstance
	inst.outSrc = map[int]src{}
	if err := b.add(inst); err != nil {
		return err
	}
	subIn := &flatNode{id: inst.id + ":in", kind: kindSubInput, inst: inst}
	if err := b.add(subIn); err != nil {
		return err
	}
	var proxied []json.RawMessage
	if json.Unmarshal(inst.widgets, &proxied) == nil && len(proxied) == len(inst.proxy) {
		for i, pw := range inst.proxy {
			if len(pw) == 2 {
				b.overrides[inst.id+":"+pw[0]+"|"+pw[1]] = proxied[i]
			}
		}
	}
	links := parseLinks(def.Links)
	for _, l := range links {
		if l.To == -20 {
			if o := originOf(l, inst.id+":", subIn.id); o != nil {
				inst.outSrc[l.ToSlot] = *o
			}
		}
	}
	return b.expandIn(def.Nodes, links, inst.id+":", subIn.id, depth+1)
}

// instantiateGroup expands a legacy group node. Its inner nodes take, in order, the instance's linked inputs that are not widgets, and its widget values are
// the inner nodes' own, one after the other.
func (b *builder) instantiateGroup(inst *flatNode, g groupDef) error {
	inst.kind = kindInstance
	inst.outSrc = map[int]src{}
	if err := b.add(inst); err != nil {
		return err
	}
	var external []*src
	for _, in := range inst.ins {
		if !in.widget {
			external = append(external, in.from)
		}
	}
	type edge struct{ idx, slot int }
	internal := map[edge]src{}
	for _, l := range g.Links {
		var v [4]int
		if len(l) < 4 {
			continue
		}
		ok := true
		for i := 0; i < 4; i++ {
			if json.Unmarshal(l[i], &v[i]) != nil {
				ok = false
			}
		}
		if ok {
			internal[edge{v[2], v[3]}] = src{node: inst.id + ":" + strconv.Itoa(v[0]), slot: v[1]}
		}
	}
	var values []json.RawMessage
	_ = json.Unmarshal(inst.widgets, &values)
	next := 0
	for i, n := range g.Nodes {
		idx := i
		f := &flatNode{id: inst.id + ":" + strconv.Itoa(idx), class: n.Type, title: n.Title, mode: n.Mode}
		for slot, in := range n.Inputs {
			fi := flatInput{name: in.Name, typ: in.Type, widget: len(in.Widget) > 0 && string(bytes.TrimSpace(in.Widget)) != "null"}
			if s, ok := internal[edge{idx, slot}]; ok {
				cp := s
				fi.from = &cp
			} else if !fi.widget && len(external) > 0 {
				fi.from = external[0]
				external = external[1:]
			}
			f.ins = append(f.ins, fi)
		}
		for _, o := range n.Outputs {
			f.outTypes = append(f.outTypes, o.Type)
		}
		if spec, ok := widgetNames(n.Type); ok {
			end := next + len(spec.names)
			if end > len(values) {
				end = len(values)
			}
			f.widgets, _ = json.Marshal(values[min(next, end):end])
			next += len(spec.names)
		} else {
			b.note(fmt.Sprintf("%s inside a group node: its settings could not be read (its widgets cannot be told apart in the group); its links are kept", n.Type))
			next = len(values)
		}
		if err := b.add(f); err != nil {
			return err
		}
	}
	for j, e := range g.External {
		if len(e) < 2 {
			continue
		}
		var idx, slot int
		if json.Unmarshal(e[0], &idx) == nil && json.Unmarshal(e[1], &slot) == nil {
			inst.outSrc[j] = src{node: inst.id + ":" + strconv.Itoa(idx), slot: slot}
		}
	}
	return nil
}

// resolved is where a value ends up once the editor-only nodes are followed: a node output, a literal or nothing.
type resolved struct {
	src   src
	lit   json.RawMessage
	has   bool // a node output or a literal was found
	isLit bool
	// open says the value is an input of a subgraph that nothing outside links: the inner node keeps the value of its own widget.
	open bool
}

// resolve follows s through the nodes that exist only in the editor (subgraph instances and their inputs, Reroute, PrimitiveNode) and the ones that
// do not run (muted: nothing; bypassed: the input of the same type).
func (b *builder) resolve(s src) resolved {
	for depth := 0; depth < 200; depth++ {
		n := b.nodes[s.node]
		if n == nil {
			return resolved{}
		}
		if n.mode == modeNever {
			return resolved{}
		}
		if n.mode == modeBypass {
			next, ok := passThrough(n, s.slot)
			if !ok {
				return resolved{}
			}
			s = next
			continue
		}
		switch {
		case n.kind == kindInstance:
			next, ok := n.outSrc[s.slot]
			if !ok {
				return resolved{}
			}
			s = next
		case n.kind == kindSubInput:
			if n.inst == nil || s.slot < 0 || s.slot >= len(n.inst.ins) {
				return resolved{}
			}
			if n.inst.ins[s.slot].from == nil {
				return resolved{open: true}
			}
			s = *n.inst.ins[s.slot].from
		case n.class == "Reroute":
			if len(n.ins) == 0 || n.ins[0].from == nil {
				return resolved{}
			}
			s = *n.ins[0].from
		case n.class == "SetNode":
			if len(n.ins) == 0 || n.ins[0].from == nil {
				return resolved{}
			}
			s = *n.ins[0].from
		case n.class == "GetNode":
			setter := b.setter(n)
			if setter == nil || len(setter.ins) == 0 || setter.ins[0].from == nil {
				return resolved{}
			}
			s = *setter.ins[0].from
		case n.class == "PrimitiveNode":
			var vals []json.RawMessage
			if json.Unmarshal(n.widgets, &vals) != nil || len(vals) == 0 {
				return resolved{}
			}
			return resolved{lit: vals[0], has: true, isLit: true}
		default:
			return resolved{src: s, has: true}
		}
	}
	return resolved{}
}

// setter is the SetNode of KJNodes that a GetNode takes its value from: the one with the same name in its first widget. Both exist only in the editor.
func (b *builder) setter(get *flatNode) *flatNode {
	name := firstWidget(get)
	if name == "" {
		return nil
	}
	for _, id := range b.order {
		if n := b.nodes[id]; n.class == "SetNode" && firstWidget(n) == name {
			return n
		}
	}
	return nil
}

func firstWidget(n *flatNode) string {
	var vals []string
	if json.Unmarshal(n.widgets, &vals) != nil || len(vals) == 0 {
		return ""
	}
	return vals[0]
}

// passThrough is where output `slot` of a bypassed node takes its value from: the first linked input with the type of that output.
func passThrough(n *flatNode, slot int) (src, bool) {
	typ := ""
	if slot >= 0 && slot < len(n.outTypes) {
		typ = n.outTypes[slot]
	}
	for _, in := range n.ins {
		if in.from != nil && !in.widget && (in.typ == typ || in.typ == "*" || typ == "*") {
			return *in.from, true
		}
	}
	return src{}, false
}

// apiNode is a node of the API graph being written.
type apiNode struct {
	Class  string                     `json:"class_type"`
	Inputs map[string]json.RawMessage `json:"inputs"`
	Meta   *struct {
		Title string `json:"title"`
	} `json:"_meta,omitempty"`
}

// dropped are the nodes that exist only in the editor: the API format never has them.
var droppedInEditor = map[string]bool{"Reroute": true, "PrimitiveNode": true, "Note": true, "MarkdownNote": true, "SetNode": true, "GetNode": true}

// api writes the API graph.
func (b *builder) api() map[string]*apiNode {
	out := map[string]*apiNode{}
	for _, id := range b.order {
		n := b.nodes[id]
		if n.kind != kindNormal || n.mode == modeNever || n.mode == modeBypass || droppedInEditor[n.class] || n.class == "" {
			continue
		}
		an := &apiNode{Class: n.class, Inputs: map[string]json.RawMessage{}}
		if n.title != "" && n.title != n.class {
			an.Meta = &struct {
				Title string `json:"title"`
			}{Title: n.title}
		}
		b.widgetInputs(n, an)
		b.applyOverrides(n, an)
		for _, in := range n.ins {
			if in.from == nil {
				continue
			}
			r := b.resolve(*in.from)
			switch {
			case r.open:
				// nothing outside the subgraph gives this input: the inner node's own widget value stays
			case !r.has:
				delete(an.Inputs, in.name)
			case r.isLit:
				an.Inputs[in.name] = r.lit
			default:
				link, _ := json.Marshal([]any{r.src.node, r.src.slot})
				an.Inputs[in.name] = link
			}
		}
		out[id] = an
	}
	return out
}

// widgetInputs names the widget values of a node from the table of its class. A node whose count does not match the table is reported and its values are
// not read; a class with no table keeps its links only.
func (b *builder) widgetInputs(n *flatNode, an *apiNode) {
	raw := bytes.TrimSpace(n.widgets)
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	// Some custom nodes (Video Helper Suite) store their widgets as an object by name.
	if raw[0] == '{' {
		var m map[string]json.RawMessage
		if json.Unmarshal(raw, &m) == nil {
			for k, v := range m {
				if t := bytes.TrimSpace(v); len(t) > 0 && t[0] != '{' && t[0] != '[' {
					an.Inputs[k] = v
				}
			}
		}
		return
	}
	var vals []json.RawMessage
	if json.Unmarshal(raw, &vals) != nil {
		return
	}
	spec, ok := widgetNames(n.class)
	if !ok {
		return
	}
	least := len(spec.names) - spec.optional
	if len(vals) > len(spec.names) || len(vals) < least {
		if !plumbing[n.class] {
			b.note(fmt.Sprintf("%s: this node's settings could not be read (it has %d values and Veritmo's table of this node has %d); its links are kept",
				describeFlat(n), len(vals), len(spec.names)))
		}
		return
	}
	for i, v := range vals {
		if name := spec.names[i]; name != "-" {
			an.Inputs[name] = v
		}
	}
}

// applyOverrides sets the values a subgraph node holds for the widgets of this node.
func (b *builder) applyOverrides(n *flatNode, an *apiNode) {
	prefix := n.id + "|"
	for k, v := range b.overrides {
		if strings.HasPrefix(k, prefix) {
			an.Inputs[strings.TrimPrefix(k, prefix)] = v
		}
	}
}

func describeFlat(n *flatNode) string {
	if n.title == "" || n.title == n.class {
		return n.class
	}
	return n.class + " (" + strconv.Quote(n.title) + ")"
}
