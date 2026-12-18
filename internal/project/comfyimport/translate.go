package comfyimport

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"veritmo/internal/project/config"
)

// translator holds one translation: the graph, the result being made and the report lines already written.
type translator struct {
	g       *graph
	res     *Result
	seen    map[string]bool
	dropped int
	// clipTypes are the "type" inputs of the text-encoder loaders ("wan", "ltxv", ...), which tell the family of a video graph.
	clipTypes []string
}

// note adds a line to the report; left adds one and says that the scene will differ.
func (t *translator) note(format string, args ...any) { t.add(false, fmt.Sprintf(format, args...)) }
func (t *translator) left(format string, args ...any) { t.add(true, fmt.Sprintf(format, args...)) }

func (t *translator) add(left bool, msg string) {
	if left {
		t.res.Differs = true
	}
	if t.seen[msg] {
		return
	}
	t.seen[msg] = true
	if len(t.res.Report) >= MaxReport {
		t.dropped++
		return
	}
	t.res.Report = append(t.res.Report, msg)
	t.res.AddEntry(msg, left)
}

func (t *translator) finish() {
	if t.dropped > 0 {
		t.res.Report = append(t.res.Report, fmt.Sprintf("... and %d more lines", t.dropped))
	}
}

// get reads an input as a literal; a link to a node that is not a plain value is noted once and reads as absent.
func (t *translator) get(n *node, key string) (json.RawMessage, bool) {
	raw, st := t.g.value(n, key)
	if st == unresolved {
		t.note("%s: input %q comes from another node and was not read", describe(n), key)
	}
	return raw, st == literal
}

func (t *translator) optInt(n *node, key string) *int64 {
	if raw, ok := t.get(n, key); ok {
		if v, ok := asInt(raw); ok {
			return &v
		}
		if _, isNum := asNumber(raw); isNum {
			t.note("%s: %q is not a whole number in range and was not read", describe(n), key)
		}
	}
	return nil
}

func (t *translator) optNum(n *node, key string) *float64 {
	if raw, ok := t.get(n, key); ok {
		if v, ok := asNumber(raw); ok {
			return &v
		}
	}
	return nil
}

func (t *translator) optStr(n *node, key string) string {
	if raw, ok := t.get(n, key); ok {
		if v, ok := asString(raw); ok {
			return v
		}
	}
	return ""
}

// pending is a report line of a trace; it is written only if the trace is the one used.
type pending struct {
	left bool
	msg  string
}

// trace is what walking back from an output found: the samplers (the last one first), what the first of them starts from, and the frame rate.
type trace struct {
	samplers []*node
	base     *node
	// inplace is the node of the walk nearest to the empty latent that puts the start picture into it (LTXVImgToVideoInplace); nil when there is none.
	inplace *node
	fps     *float64
	notes   []pending
}

// walk goes back along the picture, video and latent inputs from start, with a visited set, until it reaches what the sampling starts from.
func (t *translator) walk(start *node) trace {
	var tr trace
	seen := map[string]bool{}
	cur := start
	for hops := 0; cur != nil && hops < MaxNodes && !seen[cur.id]; hops++ {
		seen[cur.id] = true
		c := cur.Class
		_, isBase := latentBases[c]
		if key, ok := fpsKeys[c]; ok && tr.fps == nil {
			if raw, st := t.g.value(cur, key); st == literal {
				if v, ok := asNumber(raw); ok {
					tr.fps = &v
				}
			}
		}
		switch {
		case samplers[c]:
			tr.samplers = append(tr.samplers, cur)
			cur = t.g.follow(cur, "latent_image")
		case encoders[c]:
			tr.base = cur
			return tr
		case isBase:
			tr.base = cur
			return tr
		case inplaceVideo[c]:
			tr.inplace = cur // the earlier one in the graph wins: it is the one the video starts from
			cur = t.g.follow(cur, "latent")
		case latentUpscales[c]:
			tr.notes = append(tr.notes, pending{true, fmt.Sprintf("hires-fix pass noted, not applied: %s", describe(cur))})
			cur = t.g.follow(cur, "samples")
		case imageUpscales[c]:
			tr.notes = append(tr.notes, pending{true, fmt.Sprintf("upscale pass noted, not applied: %s", describe(cur))})
			cur = t.g.follow(cur, "image")
		default:
			cur = t.followAny(cur, "video", "images", "image", "samples", "latent_image", "latent", "video_latent", "av_latent")
		}
	}
	return tr
}

func (t *translator) followAny(n *node, keys ...string) *node {
	for _, k := range keys {
		if f := t.g.follow(n, k); f != nil {
			return f
		}
	}
	return nil
}

func (t *translator) run() {
	g := t.g
	var roots, all []*node
	for _, id := range g.ids {
		n := g.nodes[id]
		all = append(all, n)
		if outputs[n.Class] {
			roots = append(roots, n)
		}
	}
	scope := roots
	if len(roots) == 0 {
		t.note("no output node (SaveImage, SaveVideo, ...) was found: the whole graph was read")
		scope = all
	}
	reach := g.reach(scope)
	if len(reach) < len(g.nodes) {
		t.note("%d node(s) not connected to an output were ignored", len(g.nodes)-len(reach))
	}
	t.scanModels(reach)

	var tr trace
	for _, r := range roots {
		if tr = t.walk(r); len(tr.samplers) > 0 {
			break
		}
	}
	if len(tr.samplers) == 0 {
		for _, id := range g.ids {
			if n := g.nodes[id]; reach[id] && samplers[n.Class] {
				tr = t.walk(n)
				break
			}
		}
	}
	for _, id := range g.ids {
		if n := g.nodes[id]; reach[id] && videoNodes[n.Class] {
			t.res.Kind = KindClip
		}
	}
	if len(tr.samplers) == 0 {
		t.left("no sampler node was found: nothing was translated")
		t.scanUnknown(reach)
		return
	}
	for _, p := range tr.notes {
		t.add(p.left, p.msg)
	}
	t.translate(tr, reach)
	t.scanUnknown(reach)
	t.scanInputs(reach)
}

// scanInputs asks for the files the graph loads that no sampling start used: Video Helper Suite's videos and folders of frames, and the pictures an IP-Adapter
// takes as reference. It also says how a Video Helper Suite combine saves the clip.
func (t *translator) scanInputs(reach map[string]bool) {
	for _, id := range t.g.ids {
		n := t.g.nodes[id]
		if !reach[id] {
			continue
		}
		switch {
		case videoLoaders[n.Class] != "" || imageSetLoaders[n.Class] != "":
			t.loadedFiles(n)
		case ipAdapterImage[n.Class] != "":
			t.image(n, ipAdapterImage[n.Class], RoleReference)
		case n.Class == "VHS_VideoCombine":
			if f := t.optStr(n, "format"); f != "" {
				t.note("%s: the clip is saved as %s (its frame rate and format are the clip's settings)", describe(n), clipText(f, 40))
			}
		}
	}
}

// scanUnknown reports every reached node the table does not know, by class and title.
func (t *translator) scanUnknown(reach map[string]bool) {
	for _, id := range t.g.ids {
		n := t.g.nodes[id]
		if !reach[id] || known[n.Class] || imagePassThrough[n.Class] {
			continue
		}
		kind := "custom node"
		if coreUnsupported[n.Class] {
			kind = "node"
		}
		t.res.CountUnknown(UnknownNode, n.Class)
		if effect, ok := effectOf(n.Class); ok {
			t.left("%s %s: not translated, %s", kind, describe(n), effect)
			continue
		}
		t.left("%s %s: not translated, the result will differ", kind, describe(n))
	}
}

// scanModels lists every model file the reached loaders name.
func (t *translator) scanModels(reach map[string]bool) {
	have := map[ModelRef]bool{}
	gguf := map[string]bool{}
	for _, id := range t.g.ids {
		n := t.g.nodes[id]
		l, ok := loaders[n.Class]
		if !ok || !reach[id] {
			continue
		}
		if l.gguf && !gguf[n.Class] {
			gguf[n.Class] = true
			t.note("GGUF loader (custom node) %s: read as a model loader", n.Class)
		}
		for _, k := range l.keys {
			f := baseName(t.optStr(n, k))
			if f == "" {
				continue
			}
			m := ModelRef{Role: l.role, File: f, Folder: l.folder}
			if !have[m] {
				have[m] = true
				t.res.Models = append(t.res.Models, m)
			}
		}
		if l.role == RoleTextEncoder {
			if raw, st := t.g.value(n, "type"); st == literal {
				if s, ok := asString(raw); ok {
					t.clipTypes = append(t.clipTypes, strings.ToLower(clipText(s, 40)))
				}
			}
		}
	}
}

// models are the files of one role, in node order.
func (t *translator) models(role string) []string {
	var out []string
	for _, m := range t.res.Models {
		if m.Role == role {
			out = append(out, m.File)
		}
	}
	return out
}

// loraRef is one LoRA of a chain.
type loraRef struct {
	file     string
	strength float64
	clip     *float64
}

// modelPath is the model a sampler runs: its file, the role of the loader and the LoRAs between the loader and the sampler, in chain order.
type modelPath struct {
	file  string
	role  string
	loras []loraRef
}

// modelPath walks back along the model links from a sampler.
func (t *translator) modelPath(raw json.RawMessage) modelPath {
	var mp modelPath
	n, _, ok := t.g.link(raw)
	seen := map[string]bool{}
	for hops := 0; ok && n != nil && hops < MaxNodes && !seen[n.id]; hops++ {
		seen[n.id] = true
		l, isLoader := loaders[n.Class]
		switch {
		case isLoader && (l.role == RoleCheckpoint || l.role == RoleDiffusionModel):
			mp.role = l.role
			mp.file = baseName(t.optStr(n, l.keys[0]))
			ok = false
		case isLoader && l.role == RoleLoRA:
			if len(mp.loras) < maxLoRAs {
				ref := loraRef{file: baseName(t.optStr(n, "lora_name")), strength: 1}
				if v := t.optNum(n, "strength_model"); v != nil {
					ref.strength = *v
				}
				ref.clip = t.optNum(n, "strength_clip")
				if ref.file != "" {
					mp.loras = append(mp.loras, ref)
				}
			}
			n = t.g.follow(n, "model")
		default:
			n = t.g.follow(n, "model")
		}
	}
	for i, j := 0, len(mp.loras)-1; i < j; i, j = i+1, j-1 {
		mp.loras[i], mp.loras[j] = mp.loras[j], mp.loras[i]
	}
	return mp
}

// sampling is what one sampler node says.
type sampling struct {
	n                         *node
	seed                      *int64
	steps                     *int64
	cfg                       *float64
	sampler, scheduler        string
	denoise                   *float64
	start, end                *int64
	model, positive, negative json.RawMessage
}

func (t *translator) readSampler(n *node) sampling {
	s := sampling{n: n, model: n.Inputs["model"], positive: n.Inputs["positive"], negative: n.Inputs["negative"]}
	switch n.Class {
	case "KSampler":
		s.seed = t.optInt(n, "seed")
		s.steps = t.optInt(n, "steps")
		s.cfg = t.optNum(n, "cfg")
		s.sampler = t.optStr(n, "sampler_name")
		s.scheduler = t.optStr(n, "scheduler")
		s.denoise = t.optNum(n, "denoise")
	case "KSamplerAdvanced":
		s.seed = t.optInt(n, "noise_seed")
		s.steps = t.optInt(n, "steps")
		s.cfg = t.optNum(n, "cfg")
		s.sampler = t.optStr(n, "sampler_name")
		s.scheduler = t.optStr(n, "scheduler")
		s.start = t.optInt(n, "start_at_step")
		s.end = t.optInt(n, "end_at_step")
	case "SamplerCustom":
		s.seed = t.optInt(n, "noise_seed")
		s.cfg = t.optNum(n, "cfg")
		t.readSampleSelect(&s, t.g.follow(n, "sampler"))
		t.readSigmas(&s, t.g.follow(n, "sigmas"))
	case "SamplerCustomAdvanced":
		if nn := t.g.follow(n, "noise"); nn != nil && nn.Class == "RandomNoise" {
			s.seed = t.optInt(nn, "noise_seed")
		}
		s.model, s.positive, s.negative = nil, nil, nil
		if gd := t.g.follow(n, "guider"); gd != nil {
			s.model = gd.Inputs["model"]
			switch gd.Class {
			case "CFGGuider":
				s.cfg = t.optNum(gd, "cfg")
				s.positive, s.negative = gd.Inputs["positive"], gd.Inputs["negative"]
			case "BasicGuider":
				s.positive = gd.Inputs["conditioning"]
			case "DualCFGGuider":
				s.cfg = t.optNum(gd, "cfg_conds")
				s.positive, s.negative = gd.Inputs["cond1"], gd.Inputs["negative"]
			}
		}
		t.readSampleSelect(&s, t.g.follow(n, "sampler"))
		t.readSigmas(&s, t.g.follow(n, "sigmas"))
	}
	return s
}

func (t *translator) readSampleSelect(s *sampling, n *node) {
	if n != nil && n.Class == "KSamplerSelect" {
		s.sampler = t.optStr(n, "sampler_name")
	}
}

// readSigmas takes the steps (and the scheduler) of a custom sampler from the node that makes its sigmas.
func (t *translator) readSigmas(s *sampling, n *node) {
	seen := map[string]bool{}
	for hops := 0; n != nil && hops < 8 && !seen[n.id]; hops++ {
		seen[n.id] = true
		switch {
		case sigmaSplitters[n.Class]:
			n = t.g.follow(n, "sigmas")
		case n.Class == "ManualSigmas":
			// The schedule is written out: its steps are the numbers it lists minus the last (the final sigma is where it ends).
			if list := t.optStr(n, "sigmas"); list != "" {
				if count := len(strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' })); count > 1 {
					v := int64(count - 1)
					s.steps = &v
				}
			}
			return
		case sigmaNodes[n.Class]:
			s.steps = t.optInt(n, "steps")
			if n.Class == "BasicScheduler" {
				s.scheduler = t.optStr(n, "scheduler")
			} else {
				s.scheduler = strings.ToLower(strings.TrimSuffix(n.Class, "Scheduler"))
			}
			s.denoise = t.optNum(n, "denoise")
			return
		default:
			return
		}
	}
}

// effectiveSteps are the steps a sampler runs of its schedule: the whole of it, or the part start_at_step and end_at_step cut (a two-expert
// graph gives each sampler half).
func (s sampling) effectiveSteps() *int64 {
	if s.steps == nil {
		return nil
	}
	total := *s.steps
	end, start := total, int64(0)
	if s.end != nil && *s.end < total {
		end = *s.end
	}
	if s.start != nil && *s.start > 0 {
		start = *s.start
	}
	if end-start <= 0 {
		return &total
	}
	v := end - start
	return &v
}

// condOut is the text a conditioning input leads to.
type condOut struct {
	text     string
	found    bool
	guidance *float64
}

var conditioningKeys = []string{"conditioning", "conditioning_to", "conditioning_1", "conditioning_from"}

// cond follows a conditioning link back to its text encoder, through the nodes that pass the conditioning on. role is "positive" or "negative".
func (t *translator) cond(raw json.RawMessage, role string) condOut {
	var out condOut
	n, idx, ok := t.g.link(raw)
	seen := map[string]bool{}
	for hops := 0; ok && hops < MaxNodes && !seen[n.id]; hops++ {
		seen[n.id] = true
		if key, isText := textEncoders[n.Class]; isText {
			out.text = clipText(strings.TrimSpace(t.optStr(n, key)), MaxTextBytes)
			out.found = true
			if n.Class == "CLIPTextEncodeFlux" {
				t.note("%s: only its t5xxl text is read, not clip_l", describe(n))
			}
			if n.Class == "CLIPTextEncodeSDXL" {
				t.note("%s: only text_g is read, not text_l", describe(n))
			}
			return out
		}
		var next json.RawMessage
		switch n.Class {
		case "ConditioningZeroOut":
			t.note("%s: the %s prompt is empty", describe(n), role)
			out.found = true
			return out
		case "FluxGuidance":
			if out.guidance == nil {
				out.guidance = t.optNum(n, "guidance")
			}
		case "ConditioningSetTimestepRange":
			t.note("%s: the timestep range is not applied", describe(n))
		}
		_, hasPos := n.Inputs["positive"]
		_, hasNeg := n.Inputs["negative"]
		switch {
		case hasPos && hasNeg:
			pick := role
			if idx == 0 {
				pick = "positive"
			} else if idx == 1 {
				pick = "negative"
			}
			next = n.Inputs[pick]
		default:
			for _, k := range conditioningKeys {
				if v, has := n.Inputs[k]; has {
					next = v
					break
				}
			}
		}
		n, idx, ok = t.g.link(next)
	}
	return out
}

// image follows a picture input back through the nodes that only prepare it to a LoadImage, and records the file as an input to ask for.
// loadedFiles records the video or the folder of pictures a Video Helper Suite loader names as an input the person gives again.
func (t *translator) loadedFiles(n *node) {
	role, key := RoleInputVideo, videoLoaders[n.Class]
	if key == "" {
		role, key = RoleInputPictures, imageSetLoaders[n.Class]
	}
	if name := baseName(t.optStr(n, key)); name != "" {
		t.addInput(InputRef{Role: role, Name: name})
	}
}

func (t *translator) addInput(ref InputRef) {
	for _, have := range t.res.Inputs {
		if have == ref {
			return
		}
	}
	t.res.Inputs = append(t.res.Inputs, ref)
}

func (t *translator) image(n *node, key, role string) {
	cur := t.g.follow(n, key)
	seen := map[string]bool{}
	for hops := 0; cur != nil && hops < 32 && !seen[cur.id]; hops++ {
		seen[cur.id] = true
		switch {
		case cur.Class == "LoadImage":
			if name := baseName(t.optStr(cur, "image")); name != "" {
				ref := InputRef{Role: role, Name: name}
				for _, have := range t.res.Inputs {
					if have == ref {
						return
					}
				}
				t.res.Inputs = append(t.res.Inputs, ref)
			}
			return
		case videoLoaders[cur.Class] != "" || imageSetLoaders[cur.Class] != "":
			t.loadedFiles(cur)
			return
		case imagePassThrough[cur.Class]:
			cur = t.followAny(cur, "image", "images", "pixels", "input")
		default:
			t.note("the %s picture comes from %s, not from a loaded file: it is not an input", role, describe(cur))
			return
		}
	}
}

// family tells a video graph's family ("wan", "ltx" or "") from its start node, its text-encoder type and its model files.
func (t *translator) family(base *node) string {
	if base != nil {
		if f := latentBases[base.Class].family; f != "" {
			return f
		}
	}
	for _, ty := range t.clipTypes {
		switch ty {
		case "wan":
			return "wan"
		case "ltxv":
			return "ltx"
		}
	}
	for _, m := range t.res.Models {
		f := strings.ToLower(m.File)
		switch {
		case strings.Contains(f, "wan"):
			return "wan"
		case strings.Contains(f, "ltx"):
			return "ltx"
		}
	}
	return ""
}

// The ranges numbers are checked against; Veritmo's own limits (config.Max*) where it has them.
const (
	minSide = 8
	maxCfg  = 100.0
)

func (t *translator) intIn(v *int64, lo, hi int64, what string) (int, bool) {
	if v == nil {
		return 0, false
	}
	if *v < lo || *v > hi {
		t.note("%s %d is outside %d..%d and was not used", what, *v, lo, hi)
		return 0, false
	}
	return int(*v), true
}

func (t *translator) cfgIn(v *float64) (float64, bool) {
	if v == nil {
		return 0, false
	}
	if *v < 0 || *v > maxCfg {
		t.note("cfg %s is outside 0..%d and was not used", fmtNum(*v), int(maxCfg))
		return 0, false
	}
	return *v, true
}

// size reads width and height from the start node and returns "WxH" when both are inside Veritmo's limits.
func (t *translator) size(base *node) string {
	if base == nil {
		return ""
	}
	w, h := t.optInt(base, "width"), t.optInt(base, "height")
	if w == nil || h == nil {
		return ""
	}
	if *w < minSide || *w > config.MaxSide || *h < minSide || *h > config.MaxSide || *w**h > config.MaxPixels {
		t.note("the size %dx%d is outside Veritmo's limits and was not used", *w, *h)
		return ""
	}
	return fmt.Sprintf("%dx%d", *w, *h)
}

// wantsSampler maps the sampler name, with a report line when it has no equivalent.
func (t *translator) samplerName(name string) string {
	if name == "" {
		return ""
	}
	if v, ok := samplerNames[name]; ok {
		return v
	}
	t.res.CountUnknown(UnknownSampler, name)
	t.left("sampler %q has no Veritmo equivalent: the default sampler is used", clipText(name, 60))
	return ""
}

// translate fills the result from the samplers found and what they start from.
func (t *translator) translate(tr trace, reach map[string]bool) {
	chain := make([]sampling, 0, len(tr.samplers))
	for i := len(tr.samplers) - 1; i >= 0; i-- {
		chain = append(chain, t.readSampler(tr.samplers[i]))
	}
	first := chain[0]
	bs := latentBases[""]
	if tr.base != nil {
		bs = latentBases[tr.base.Class]
	}
	video := bs.video || t.res.Kind == KindClip
	family := ""
	if video {
		t.res.Kind = KindClip
		family = t.family(tr.base)
	}

	// The model of each sampler, and whether two samplers are the two experts of one clip.
	paths := make([]modelPath, len(chain))
	for i, s := range chain {
		paths[i] = t.modelPath(s.model)
	}
	twoExpert := video && family == "wan" && len(chain) == 2 && paths[0].file != "" && paths[1].file != "" && paths[0].file != paths[1].file
	if !twoExpert {
		for _, s := range chain[1:] {
			t.left("a second sampling pass (%s, a hires fix or a refiner) was not translated", describe(s.n))
		}
	}

	if !twoExpert && first.steps != nil && ((first.start != nil && *first.start > 0) || (first.end != nil && *first.end < *first.steps)) {
		t.left("%s start_at_step and end_at_step: approximated, the whole run of %d steps is sampled", describe(first.n), *first.steps)
	}

	// Prompts, seed and sampler come from the first sampler.
	pos, neg := t.cond(first.positive, "positive"), t.cond(first.negative, "negative")
	if !pos.found {
		t.note("no prompt text was found")
	}
	cfg := first.cfg
	if cfg == nil && pos.guidance != nil {
		cfg = pos.guidance
	}
	sc := &t.res.Scene
	sc.ID = "scene-1"
	sc.Prompt, sc.NegativePrompt = pos.text, neg.text
	if first.seed != nil {
		if v, ok := t.intIn(first.seed, 0, math.MaxInt64, "seed"); ok {
			sc.Seed = &v
		}
	}
	d := &t.res.Defaults
	d.Sampler = t.samplerName(first.sampler)
	if first.scheduler != "" {
		t.note("scheduler %q is not applied: Veritmo has no scheduler setting", clipText(first.scheduler, 60))
	}
	res := t.size(tr.base)

	if video {
		t.applyClip(tr, chain, paths, family, twoExpert, cfg, res, pos.text)
	} else {
		t.applyPicture(tr, first, paths[0], cfg, res)
	}
}

// applyPicture fills a picture: model, size, steps, cfg, LoRAs and, for an image-to-image start, the strength and the input picture.
func (t *translator) applyPicture(tr trace, s sampling, mp modelPath, cfg *float64, res string) {
	sc, d := &t.res.Scene, &t.res.Defaults
	steps, hasSteps := t.intIn(s.steps, 1, config.MaxSteps, "steps")
	c, hasCfg := t.cfgIn(cfg)
	r := config.SceneRender{Resolution: res}
	if hasSteps {
		r.Steps = steps
		d.Steps = steps
	}
	if hasCfg {
		r.CfgScale = &c
	}
	if r != (config.SceneRender{}) {
		sc.Render = &r
	}
	d.Resolution = res

	switch mp.role {
	case RoleCheckpoint:
		d.Model = mp.file
	case RoleDiffusionModel:
		ms := &config.ModelSet{DiffusionModel: mp.file}
		if te := t.models(RoleTextEncoder); len(te) == 1 {
			ms.LLM = te[0]
		} else if len(te) > 1 {
			t.note("the graph has %d text encoders: Veritmo's model set takes one, they are listed in the models", len(te))
		}
		if v := t.models(RoleVAE); len(v) > 0 {
			ms.VAE = v[0]
		}
		if hasCfg {
			ms.CfgScale = &c
		}
		d.ModelSet = ms
	}
	for _, l := range mp.loras {
		sc.LoRAs = append(sc.LoRAs, t.lora(l))
	}

	if tr.base != nil && encoders[tr.base.Class] {
		t.image(tr.base, "pixels", RoleInitImage)
		if res == "" {
			t.note("the size follows the input picture: the graph does not give one")
		}
		if s.denoise != nil && *s.denoise > 0 && *s.denoise < 1 {
			v := *s.denoise
			sc.Strength = &v
		} else if s.start != nil && s.steps != nil && *s.start > 0 && *s.start < *s.steps {
			v := 1 - float64(*s.start)/float64(*s.steps)
			sc.Strength = &v
		}
	}
}

// lora is a LoRA of the scene, weighted by the model strength.
func (t *translator) lora(l loraRef) config.LoRA {
	out := config.LoRA{File: l.file}
	w := l.strength
	if w < -10 || w > 10 {
		t.left("LoRA %s: strength %s is outside -10..10 and was not used", l.file, fmtNum(w))
	} else if w != 1 {
		out.Weight = &w
	}
	if l.clip != nil && math.Abs(*l.clip-l.strength) > 1e-6 {
		t.note("LoRA %s: clip strength %s differs from the model strength and is not applied", l.file, fmtNum(*l.clip))
	}
	return out
}

// applyClip fills a clip: the scene animates, and the engine settings go to defaults.animate.
func (t *translator) applyClip(tr trace, chain []sampling, paths []modelPath, family string, twoExpert bool, cfg *float64, res, prompt string) {
	sc, d := &t.res.Scene, &t.res.Defaults
	sc.Animate = true
	sc.MotionPrompt = prompt

	bs := latentBases[""]
	if tr.base != nil {
		bs = latentBases[tr.base.Class]
		if bs.first != "" {
			t.image(tr.base, bs.first, RoleFirstFrame)
		}
		if bs.last != "" {
			t.image(tr.base, bs.last, RoleLastFrame)
		}
	}
	if tr.inplace != nil {
		t.image(tr.inplace, "image", RoleFirstFrame)
	}
	first := chain[0]
	steps, hasSteps := t.intIn(first.steps, 1, config.MaxSteps, "steps")
	if twoExpert {
		steps, hasSteps = t.intIn(chain[1].effectiveSteps(), 1, config.MaxSteps, "steps")
	}
	c, hasCfg := t.cfgIn(cfg)

	var frames, fps int
	var hasFrames, hasFPS bool
	if tr.base != nil {
		frames, hasFrames = t.intIn(t.optInt(tr.base, "length"), 1, config.MaxFrames, "length")
	}
	if tr.fps == nil {
		for _, id := range t.g.ids {
			if n := t.g.nodes[id]; n.Class == "LTXVConditioning" {
				if raw, st := t.g.value(n, "frame_rate"); st == literal {
					if v, ok := asNumber(raw); ok {
						tr.fps = &v
						break
					}
				}
			}
		}
	}
	if tr.fps != nil {
		if *tr.fps < 1 || *tr.fps > config.MaxFPS {
			t.note("the frame rate %s is outside 1..%d and was not used", fmtNum(*tr.fps), config.MaxFPS)
		} else {
			fps, hasFPS = int(math.Round(*tr.fps)), true
			if float64(fps) != *tr.fps {
				t.note("the frame rate %s was rounded to %d", fmtNum(*tr.fps), fps)
			}
		}
	}

	a := &config.Animate{Resolution: res}
	if hasSteps {
		a.Steps = steps
	}
	if hasCfg {
		a.CfgScale = &c
	}
	if hasFrames {
		a.Frames = frames
	}
	if hasFPS {
		a.FPS = fps
		d.FPS = fps
	}
	te := t.models(RoleTextEncoder)
	vae := t.models(RoleVAE)

	switch family {
	case "wan":
		a.Engine = config.EngineWan
		a.DiffusionModel = paths[0].file
		if len(te) > 0 {
			a.T5XXL = te[0]
		}
		if len(vae) > 0 {
			a.VAE = vae[0]
		}
		if twoExpert {
			// The first sampler runs the high-noise expert, the second the low-noise one that DiffusionModel names.
			a.DiffusionModel = paths[1].file
			a.HighNoiseDiffusionModel = paths[0].file
			if hs, ok := t.intIn(first.effectiveSteps(), 1, config.MaxSteps, "steps"); ok {
				a.HighNoiseSteps = hs
			}
			if hc, ok := t.cfgIn(first.cfg); ok {
				a.HighNoiseCfgScale = &hc
			}
			if lc, ok := t.cfgIn(chain[1].cfg); ok {
				a.CfgScale = &lc
			}
		}
		d.Animate = a
	case "ltx":
		a.Engine = config.EngineLTX
		a.DiffusionModel = paths[0].file
		if len(te) > 0 {
			a.LLM = te[0]
		}
		if len(vae) > 0 {
			a.VAE = vae[0]
		}
		d.Animate = a
		t.note("LTX graph: Veritmo's %s engine has its own model files (Gemma encoder, connectors); the files of the graph are listed in the models", config.EngineLTX)
		if hasFPS && fps != config.LTXFPS {
			t.note("the %s engine makes %d fps; the graph has %d", config.EngineLTX, config.LTXFPS, fps)
		}
		if hasFrames && (frames-1)%8 != 0 {
			t.note("the %s engine takes 8k+1 frames; the graph has %d", config.EngineLTX, frames)
		}
		if a.Resolution != "" {
			var w, h int
			if n, _ := fmt.Sscanf(a.Resolution, "%dx%d", &w, &h); n == 2 && (w%config.LTXSideMultiple != 0 || h%config.LTXSideMultiple != 0) {
				t.note("the %s engine takes sides that are multiples of %d; the graph has %s", config.EngineLTX, config.LTXSideMultiple, a.Resolution)
			}
		}
	default:
		t.note("a video graph of a family Veritmo has no engine for: the scene is a clip, with no animate settings")
	}
	for _, p := range paths {
		for _, l := range p.loras {
			t.left("LoRA %s is not applied: Veritmo's animation takes no LoRAs for this engine", l.file)
		}
	}
	d.Resolution = res
}
