// Package recipeimport opens what a PNG or an MP4 says about how it was made (the recipe Veritmo writes in its files, or the graph ComfyUI leaves in its own)
// and offers the two things that can be done with it: make it again (a scenes.yaml with the same settings and seed) and use it as an entry of a dataset (the
// text the import reads). It also says, for every model the file names, whether it is on this server, whether the catalog has it to install, or whether its
// licence has not been accepted yet. It runs nothing and reads no model; the server gives it what it knows about its models (change embed-generation-recipe).
package recipeimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"veritmo/internal/platform/cache"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/config"
	"veritmo/internal/project/generatorimport"
	"veritmo/internal/project/recipe"
)

// What the models of a file are on this server: StatePresent (the file is installed), StateMissing (the catalog has the model and it is not installed, so it
// can be installed), StateUnknown (the model is not in the catalog: it is named, not installable by the program) and StateLicence (the model needs a licence
// that has not been accepted; the item is refused until it is).
const (
	StatePresent = "present"
	StateMissing = "missing"
	StateUnknown = "unknown"
	StateLicence = "licence"
)

// The sources of a recipe: SourceVeritmo (a file Veritmo made), SourceComfyUI (a graph of ComfyUI) and the generators whose text is read into a scene.
const (
	SourceVeritmo  = "veritmo"
	SourceComfyUI  = "comfyui"
	SourceA1111    = generatorimport.SourceA1111
	SourceSwarmUI  = generatorimport.SourceSwarmUI
	SourceInvokeAI = generatorimport.SourceInvokeAI
)

// ErrNoRecipe says the file carries nothing to open.
var ErrNoRecipe = errors.New("the file has no recipe: it was not made by Veritmo or ComfyUI, or its metadata was removed")

// Info is what the server knows of a model file, by its name.
type Info struct {
	// Known says the catalog has a model with a file of that name; CatalogID and Name are then its entry's.
	Known           bool
	CatalogID, Name string
	// Path is where the file goes under the models folder ("video/x.gguf"); empty when the catalog does not say.
	Path string
	// Present says the file is installed.
	Present bool
	// Licence is the id of the licence the model needs accepted ("" when it needs none) and Accepted says it has been.
	Licence  string
	Accepted bool
}

// Lookup answers for a model file by its base name.
type Lookup func(file string) Info

// Model is one model a file names, with what this server can say of it.
type Model struct {
	File      string `json:"file"`
	Role      string `json:"role,omitempty"`
	State     string `json:"state"`
	CatalogID string `json:"catalog_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Licence   string `json:"licence,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	// AutoV2 (the first 10 hex characters of the SHA-256), ShortHash (another prefix) and CivitaiVersionID are what the file gave to find the model by when its
	// name is not the installed file's.
	AutoV2           string `json:"autov2,omitempty"`
	ShortHash        string `json:"short_hash,omitempty"`
	CivitaiVersionID int64  `json:"civitai_version_id,omitempty"`
	// InstalledAs is the installed file the model was found as, and MatchedBy how: "name", "sha256", "autov2" or "short_hash".
	InstalledAs string `json:"installed_as,omitempty"`
	MatchedBy   string `json:"matched_by,omitempty"`
	// URL is the address a ComfyUI workflow says the file can be had at (a proposal: it is never followed by itself, see package installplan).
	URL string `json:"url,omitempty"`
}

// Input is a picture the file was made from that is not in it: the one who opens the file must give it to make the item again with it.
type Input struct {
	Role   string `json:"role"`
	Name   string `json:"name,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// Source is something the file was made on that is not in it and that no server can download: a song the person brought. The one who opens the file
// has to bring it.
type Source struct {
	Kind    string  `json:"kind"` // song
	Title   string  `json:"title,omitempty"`
	SHA256  string  `json:"sha256,omitempty"`
	Seconds float64 `json:"seconds,omitempty"`
	// State is "bring": the song is theirs, it cannot be downloaded.
	State string `json:"state"`
}

// SourceKindSong is the kind of a song the person brought, and SourceKindVideo that of a video of theirs (the picture of a lyric video).
const (
	SourceKindSong  = "song"
	SourceKindVideo = "video"
)

// Plan is what a file offers.
type Plan struct {
	// Source is SourceVeritmo or SourceComfyUI; Kind is what the file is: picture, clip, video (a final video) or, for a graph, picture or clip.
	Source string `json:"source"`
	Kind   string `json:"kind"`
	// Recipe is the recipe of a file Veritmo made (nil for a ComfyUI one).
	Recipe *recipe.Recipe `json:"recipe,omitempty"`
	// Parameters is the text of the file's `parameters` layer, when it has one.
	Parameters string  `json:"parameters,omitempty"`
	Models     []Model `json:"models"`
	// Base is the file of the model the item was made on and Engine the engine that made it: what a LoRA goes on and what program the item needs.
	Base   string  `json:"base,omitempty"`
	Engine string  `json:"engine,omitempty"`
	Inputs []Input `json:"inputs,omitempty"`
	// Sources are what the file was made on that nobody can download (a song the person brought).
	Sources []Source `json:"sources,omitempty"`
	Report  []string `json:"report,omitempty"`
	// Entries is the report read as data: the part, what it was, what the result lacks, and whether it was left out, approximated or asked of the person.
	Entries []comfyimport.ReportEntry `json:"entries,omitempty"`
	// Untranslated is the redacted file the person can save and send about what was not translated; it holds no prompt, name or path.
	Untranslated *Untranslated `json:"untranslated,omitempty"`
	// Differs says that what is offered is not exactly what made the file (a graph with parts that were not translated, a picture it started from).
	Differs bool `json:"differs"`
	// Again is what makes the item again: a scenes.yaml. It is empty when the item is refused, and Refused says why.
	Again   string `json:"again,omitempty"`
	Refused string `json:"refused,omitempty"`
	// Dataset is the text of the dataset to import to use the item as an entry: the file's own layer, or the entry written from its settings.
	Dataset string `json:"dataset,omitempty"`
	// Notes are what the server did to Again for this machine (the files of the animation engine it filled, or that the engine is not installed); the
	// importer itself writes none.
	Notes []string `json:"notes,omitempty"`
}

// FromBlob builds the plan of what a file carries. The lookup says what this server has of the models; nil treats every model as unknown.
func FromBlob(b recipe.Blob, lookup Lookup, opts ...Option) (*Plan, error) {
	if lookup == nil {
		lookup = func(string) Info { return Info{} }
	}
	o := optionsOf(opts)
	switch {
	case b.Recipe != "":
		return fromRecipe(b, lookup)
	case b.Comfy != "":
		return fromComfy(b, lookup, o)
	case b.Invoke != "":
		if res, err := generatorimport.FromInvokeAI(b.Invoke, b.InvokeGraph); err == nil {
			return fromGenerator(res, b.Invoke, lookup, o)
		}
	case generatorimport.IsSwarmUI(b.Parameters):
		if res, err := generatorimport.FromSwarmUI(b.Parameters); err == nil {
			return fromGenerator(res, b.Parameters, lookup, o)
		}
	case generatorimport.IsA1111(b.Parameters):
		if res, err := generatorimport.FromA1111(b.Parameters); err == nil {
			return fromGenerator(res, b.Parameters, lookup, o)
		}
	}
	return nil, ErrNoRecipe
}

func fromRecipe(b recipe.Blob, lookup Lookup) (*Plan, error) {
	r, err := recipe.Parse(b.Recipe)
	if err != nil {
		return nil, err
	}
	p := &Plan{Source: SourceVeritmo, Kind: r.Kind, Recipe: r, Parameters: b.Parameters}
	p.Models = modelsOf(r, lookup)
	p.Engine = r.Engine
	if r.Model != nil {
		p.Base = filepath.Base(r.Model.File)
	}
	for _, ref := range r.References {
		p.Inputs = append(p.Inputs, Input{Role: ref.Role, SHA256: ref.SHA256})
	}
	if len(p.Inputs) > 0 {
		p.Differs = true
		p.Report = append(p.Report, "the file was made from pictures it does not carry: give them again to get the same result")
	}
	if o := r.OwnSong; o != nil {
		p.Sources = append(p.Sources, Source{Kind: SourceKindSong, Title: o.Title, SHA256: o.SHA256, Seconds: o.Seconds, State: "bring"})
		p.Differs = true
		p.Report = append(p.Report, "the file was made on a song its maker brought: it is not in the file and cannot be downloaded; bring that song (by its hash) to make the video again")
	}
	if o := r.OwnVideo; o != nil {
		p.Sources = append(p.Sources, Source{Kind: SourceKindVideo, Title: o.Title, SHA256: o.SHA256, Seconds: o.Seconds, State: "bring"})
		p.Differs = true
		p.Report = append(p.Report, "the file was drawn over a video its maker brought: it is not in the file and cannot be downloaded; bring that video (by its hash) to make the lyric video again")
	}
	if r.Note != "" {
		p.Report = append(p.Report, r.Note)
	}
	p.Dataset = b.Dataset
	cfg, notes := configOf(r)
	if cfg != nil && p.Dataset == "" {
		p.Dataset = datasetOf(cfg)
	}
	switch reason := licenceRefusal(p.Models); {
	case reason != "":
		p.Refused = reason
	case r.Kind == "piece":
		p.Refused = pieceRefusal(r)
	case cfg == nil:
		p.Refused = fmt.Sprintf("a file of kind %q cannot be made again from its recipe yet", r.Kind)
	default:
		raw, err := yaml.Marshal(cfg)
		if err != nil {
			return nil, err
		}
		p.Again = string(raw)
		p.Report = append(p.Report, notes...)
	}
	return p, nil
}

func modelsOf(r *recipe.Recipe, lookup Lookup) []Model {
	var out []Model
	seen := map[string]bool{}
	add := func(file, role, sha string) {
		file = filepath.Base(strings.TrimSpace(file))
		if file == "" || file == "." || seen[file] {
			return
		}
		seen[file] = true
		m := Model{File: file, Role: role, SHA256: sha}
		info := lookup(file)
		m.CatalogID, m.Name, m.Licence = info.CatalogID, info.Name, info.Licence
		switch {
		case info.Licence != "" && !info.Accepted:
			m.State = StateLicence
		case info.Present:
			m.State = StatePresent
		case info.Known:
			m.State = StateMissing
		default:
			m.State = StateUnknown
		}
		out = append(out, m)
	}
	for _, f := range r.Files {
		add(f.File, f.Role, f.SHA256)
	}
	for _, l := range r.LoRAs {
		add(l.File, "lora", l.SHA256)
	}
	return out
}

// licenceRefusal is why the item is refused when a model needs a licence nobody accepted here ("" when none does).
func licenceRefusal(models []Model) string {
	var names []string
	for _, m := range models {
		if m.State == StateLicence {
			names = append(names, m.File+" (licence "+m.Licence+")")
		}
	}
	if len(names) == 0 {
		return ""
	}
	return "the licence of " + strings.Join(names, ", ") + " has not been accepted on this server: accept it first (the models page shows its terms)"
}

// asParams reads a settings group of the recipe back into the structure the cache keys are built from.
func asParams(settings map[string]any, key string, into any) bool {
	v, ok := settings[key]
	if !ok {
		return false
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return false
	}
	return json.Unmarshal(raw, into) == nil
}

// modelPath is how a project file names a model: under the project's models folder, by the path of its file.
func modelPath(file string) string {
	file = strings.TrimSpace(file)
	if file == "" {
		return ""
	}
	if strings.HasPrefix(file, "models/") && !strings.Contains(file, "..") {
		return path.Clean(file)
	}
	return "models/" + filepath.Base(file)
}

// configOf is the project that makes the item of a recipe again, with notes of what it could not carry; nil when the kind cannot be made again.
func configOf(r *recipe.Recipe) (*config.Config, []string) {
	switch r.Kind {
	case "picture":
		return pictureConfig(r)
	case "clip":
		return clipConfig(r)
	case "song":
		return songConfig(r)
	case "model3d":
		return modelConfig(r)
	case "graphic":
		return graphicConfig(r)
	case "video":
		return videoConfig(r)
	}
	return nil, nil
}

func projectName(r *recipe.Recipe) string {
	name := "again"
	if r.Project != nil && r.Project.Name != "" {
		name = r.Project.Name + "-again"
	}
	return name
}

func sceneID(r *recipe.Recipe) string {
	if r.Project != nil && r.Project.Scene != "" {
		return r.Project.Scene
	}
	return "scene-1"
}

func intPtr(n int64) *int { v := int(n); return &v }

// applyImage sets the picture settings of a recipe on a project and its first scene.
func applyImage(cfg *config.Config, sc *config.Scene, ip cache.ImageParams, loras []recipe.LoRA) {
	sc.Prompt = ip.Prompt
	sc.NegativePrompt = ip.NegativePrompt
	sc.Seed = intPtr(ip.Seed)
	d := &cfg.Defaults
	d.Resolution, d.Sampler, d.Steps = ip.Resolution, ip.Sampler, ip.Steps
	d.SubjectPrompt, d.NegativePrompt = ip.SubjectPrompt, ip.GlobalNegativePrompt
	if ip.DiffusionModel != "" {
		d.Model = ""
		ms := &config.ModelSet{DiffusionModel: modelPath(ip.DiffusionModel), LLM: modelPath(ip.LLM), VAE: modelPath(ip.VAE), Edit: ip.Edit,
			ClipL: modelPath(ip.EditClipL), T5XXL: modelPath(ip.EditT5XXL), LLMVision: modelPath(ip.EditLLMVision)}
		if ip.CfgScale != 0 {
			c := ip.CfgScale
			ms.CfgScale = &c
		}
		d.ModelSet = ms
	} else {
		d.Model = modelPath(ip.Model)
	}
	for _, l := range loras {
		lo := config.LoRA{File: filepath.Base(l.File), Trigger: l.Trigger}
		if l.Weight != 0 && l.Weight != 1 {
			w := l.Weight
			lo.Weight = &w
		}
		sc.LoRAs = append(sc.LoRAs, lo)
	}
}

func baseConfig(r *recipe.Recipe, mode config.OutputMode) *config.Config {
	cfg := &config.Config{Project: projectName(r), Adult: nil}
	cfg.Output = config.Output{Mode: mode, File: "again.mp4"}
	if mode == config.ModeImages {
		cfg.Output.File = ""
	}
	cfg.Defaults.Voice = ""
	return cfg
}

func pictureConfig(r *recipe.Recipe) (*config.Config, []string) {
	var ip cache.ImageParams
	if !asParams(r.Settings, "image", &ip) {
		return nil, nil
	}
	cfg := baseConfig(r, config.ModeImages)
	one := 1
	sc := config.Scene{ID: sceneID(r), Variants: &one}
	applyImage(cfg, &sc, ip, r.LoRAs)
	cfg.Scenes = []config.Scene{sc}
	var notes []string
	if ip.Edit || ip.InitImage != "" {
		notes = append(notes, "the picture was an edit of another one: the scene needs that picture as its init_image to give the same result")
	}
	return cfg, notes
}

func clipConfig(r *recipe.Recipe) (*config.Config, []string) {
	var ip cache.ImageParams
	var ap cache.AnimateParams
	hasImage := asParams(r.Settings, "image", &ip)
	hasAnim := asParams(r.Settings, "animate", &ap)
	if !hasImage && !hasAnim {
		return nil, nil
	}
	cfg := baseConfig(r, config.ModeVideo)
	two := 2.0
	sc := config.Scene{ID: sceneID(r), SilenceSeconds: &two}
	picLoRAs, animLoRAs := splitLoRAs(r, ap)
	if hasImage {
		applyImage(cfg, &sc, ip, picLoRAs)
	}
	var notes []string
	if hasAnim {
		sc.Animate = true
		sc.MotionPrompt = ap.Prompt
		if sc.Seed == nil {
			sc.Seed = intPtr(ap.Seed)
		}
		cfg.Defaults.Animate = animateOf(ap, animLoRAs)
	} else {
		notes = append(notes, "the clip was not animated: it is the scene's picture held for its time")
	}
	if cfg.Defaults.Resolution == "" {
		cfg.Defaults.Resolution = ap.Resolution
	}
	cfg.Scenes = []config.Scene{sc}
	return cfg, notes
}

func animateOf(ap cache.AnimateParams, loras []recipe.LoRA) *config.Animate {
	a := &config.Animate{Engine: ap.Engine, DiffusionModel: modelPath(ap.DiffusionModel), T5XXL: modelPath(ap.T5XXL), VAE: modelPath(ap.VAE),
		LLM: modelPath(ap.LLM), AudioVAE: modelPath(ap.AudioVAE), Connectors: modelPath(ap.Connectors), Resolution: ap.Resolution, Frames: ap.Frames, FPS: ap.FPS, Steps: ap.Steps,
		Checkpoint: modelPath(ap.Checkpoint), MotionModule: modelPath(ap.MotionModule), HighNoiseDiffusionModel: modelPath(ap.HighNoiseModel), HighNoiseSteps: ap.HighNoiseSteps,
		FirstFrame: ap.FirstFrame}
	if ap.CfgScale != 0 {
		c := ap.CfgScale
		a.CfgScale = &c
	}
	if ap.HighNoiseCfgScale != 0 {
		c := ap.HighNoiseCfgScale
		a.HighNoiseCfgScale = &c
	}
	if ap.Strength != 0 {
		s := ap.Strength
		a.Strength = &s
	}
	for _, l := range loras {
		lo := config.LoRA{File: modelPath(l.File), Trigger: l.Trigger, Turbo: l.Turbo}
		if l.Weight != 0 && l.Weight != 1 {
			w := l.Weight
			lo.Weight = &w
		}
		a.LoRAs = append(a.LoRAs, lo)
	}
	return a
}

// splitLoRAs tells the LoRAs of a clip's recipe apart: it lists the picture's first and the animation's after, and the animation's are the ones the
// animation settings name (a turbo one is always the animation's).
func splitLoRAs(r *recipe.Recipe, ap cache.AnimateParams) (picture, animation []recipe.LoRA) {
	for _, l := range r.LoRAs {
		if l.Turbo || strings.Contains(ap.LoRA, filepath.Base(l.File)) {
			animation = append(animation, l)
		} else {
			picture = append(picture, l)
		}
	}
	return picture, animation
}

// datasetOf writes the entry of the dataset for a project of one scene: the tuple the import reads, with the lines it understands.
func datasetOf(cfg *config.Config) string {
	var rows [][]string
	for _, s := range cfg.Scenes {
		text := s.Prompt
		if s.NegativePrompt != "" {
			text += "\nNegative: " + s.NegativePrompt
		}
		if s.MotionPrompt != "" {
			text += "\nMotion: " + s.MotionPrompt
		}
		if s.Seed != nil {
			text += fmt.Sprintf("\nSeed: %d", *s.Seed)
		}
		rows = append(rows, []string{s.ID, s.ID, "", text})
	}
	raw, _ := json.Marshal(rows)
	return string(raw)
}

func fromComfy(b recipe.Blob, lookup Lookup, o options) (*Plan, error) {
	res, err := comfyimport.Translate([]byte(b.Comfy))
	if err != nil {
		return nil, fmt.Errorf("the ComfyUI graph in the file cannot be read: %w", err)
	}
	return planOfResult(SourceComfyUI, res, b.Workflow, "comfy-again", lookup, o)
}

// fromGenerator is the plan of a picture made by A1111, Forge, SD.Next, SwarmUI or InvokeAI: its text read into a scene. parameters is the text itself, kept in
// the plan.
func fromGenerator(g *generatorimport.Result, parameters string, lookup Lookup, o options) (*Plan, error) {
	p, err := planOfResult(g.Source, &g.Result, "", g.Source+"-again", lookup, o)
	if err != nil {
		return nil, err
	}
	p.Parameters = parameters
	return p, nil
}

// planOfResult builds the plan of a translated graph or text: the models it names (found by name, hash or catalog), the pictures it needs, its report and the
// scenes.yaml that makes it again. workflow is the editor graph, when there is one, whose models carry addresses.
func planOfResult(source string, res *comfyimport.Result, workflow, project string, lookup Lookup, o options) (*Plan, error) {
	if o.matcher != nil {
		matchModels(res, lookup, o.matcher)
	}
	p := &Plan{Source: source, Kind: res.Kind, Report: res.Report, Entries: append([]comfyimport.ReportEntry(nil), res.Entries...), Differs: res.Differs}
	for _, in := range res.Inputs {
		p.Inputs = append(p.Inputs, Input{Role: in.Role, Name: in.Name})
	}
	r := &recipe.Recipe{}
	for _, m := range res.Models {
		if m.Role == comfyimport.RoleLoRA {
			r.LoRAs = append(r.LoRAs, recipe.LoRA{File: m.File, SHA256: m.SHA256})
			continue
		}
		r.Files = append(r.Files, recipe.File{File: m.File, Role: m.Role, SHA256: m.SHA256})
	}
	p.Models = modelsOf(r, lookup)
	urls := map[string]string{}
	for _, u := range comfyimport.ModelURLs([]byte(workflow)) {
		urls[u.Name] = u.URL
	}
	for i := range p.Models {
		p.Models[i].URL = urls[p.Models[i].File]
		for _, ref := range res.Models {
			if ref.File == p.Models[i].File {
				p.Models[i].AutoV2, p.Models[i].ShortHash, p.Models[i].CivitaiVersionID = ref.AutoV2, ref.ShortHash, ref.CivitaiVersionID
				if ref.Matched != "" {
					p.Models[i].InstalledAs, p.Models[i].MatchedBy = ref.File, ref.Matched
					p.Models[i].State = StatePresent
				}
			}
		}
	}
	cfg := &config.Config{Project: project, Defaults: res.Defaults}
	sc := res.Scene
	if sc.ID == "" {
		sc.ID = "scene-1"
	}
	if res.Kind == comfyimport.KindClip {
		cfg.Output = config.Output{Mode: config.ModeVideo, File: "again.mp4"}
		two := 2.0
		sc.SilenceSeconds = &two
	} else {
		cfg.Output = config.Output{Mode: config.ModeImages}
	}
	cfg.Scenes = []config.Scene{sc}
	p.Dataset = datasetOf(cfg)
	if reason := licenceRefusal(p.Models); reason != "" {
		p.Refused = reason
		p.Untranslated = untranslatedOf(source, res, p.Entries)
		return p, nil
	}
	if len(p.Inputs) > 0 {
		p.Differs = true
		line := "the file was made from pictures it does not carry: give them to the scene as its images"
		if source == SourceComfyUI {
			line = "the graph used pictures the file does not carry: give them to the scene as its images"
		}
		p.Report = append(p.Report, line)
		if e, ok := comfyimport.Classify(line, true); ok {
			p.Entries = append(p.Entries, e)
		}
	}
	p.Untranslated = untranslatedOf(source, res, p.Entries)
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	p.Again = string(raw)
	return p, nil
}

// Open reads a file that can carry a recipe (a PNG, a WebP, a video, a song, a GLB, or a ComfyUI workflow in JSON; by its content, not its name) and builds the plan of what it carries. The
// runner is the one that runs ffprobe for a video. A file of another kind is recipe.ErrNotACarrier.
func Open(ctx context.Context, r runner.CommandRunner, file string, lookup Lookup, opts ...Option) (*Plan, error) {
	// A ComfyUI workflow saved as .json has no signature: it is read by its first character and, if it is a graph, translated like the one in a picture.
	if text, isJSON, err := readJSONText(file); err != nil {
		return nil, err
	} else if isJSON {
		return fromJSON(text, lookup, opts...)
	}
	b, err := recipe.ReadFile(ctx, r, file)
	if err != nil {
		return nil, err
	}
	return FromBlob(b, lookup, opts...)
}
