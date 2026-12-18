// Package generatorimport turns what A1111, Forge, SD.Next, SwarmUI and InvokeAI write into their pictures into a Veritmo scene (change
// import-every-generator, design D3 and D4). The result has the shape of the ComfyUI translator's (comfyimport.Result): a scene, the project's defaults, the
// models the file names (with the hashes it gives), the pictures it started from and a report of what has no equivalent, each part with its effect.
//
// The text is untrusted: every read is bounded, numbers are range-checked and nothing panics.
package generatorimport

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"veritmo/internal/project/comfyimport"
	"veritmo/internal/project/config"
)

// The sources.
const (
	SourceA1111    = "a1111"
	SourceSwarmUI  = "swarmui"
	SourceInvokeAI = "invokeai"
)

// Bounds of a read.
const (
	// MaxTextBytes is the longest text read.
	MaxTextBytes = 256 << 10
	// MaxPromptBytes clips a prompt.
	MaxPromptBytes = 20000
	maxLoRAs       = 32
	maxReport      = 100
)

// Result is what a file says, in Veritmo's terms.
type Result struct {
	comfyimport.Result
	// Source is one of the Source constants.
	Source string `json:"source"`
}

// params is what the three formats have in common, once read.
type params struct {
	prompt, negative string
	seed             *int64
	steps            *int
	cfg              *float64
	sampler          string
	scheduler        string
	width, height    int
	model, vae       modelRef
	loras            []loraRef
	embeddings       []modelRef
	// strength is the denoising strength of an image-to-image start; initImage says the file started from a picture.
	strength  *float64
	initImage bool
	clipSkip  *int
}

type modelRef struct {
	name string
	// hash is the hash the file gives: AutoV2 (10 hex), the older 8 or 12 hex, or a full SHA-256.
	hash      string
	civitaiID int64
}

type loraRef struct {
	modelRef
	weight float64
}

// builder collects the report while a result is made.
type builder struct {
	res  *Result
	seen map[string]bool
	more int
}

func newBuilder(source string) *builder {
	r := &Result{Source: source}
	r.Kind = comfyimport.KindPicture
	r.Models, r.Inputs, r.Report = []comfyimport.ModelRef{}, []comfyimport.InputRef{}, []string{}
	return &builder{res: r, seen: map[string]bool{}}
}

// note adds a line to the report; left adds one and says that the scene will differ.
func (b *builder) note(format string, a ...any) { b.add(false, fmt.Sprintf(format, a...)) }
func (b *builder) left(format string, a ...any) { b.add(true, fmt.Sprintf(format, a...)) }

func (b *builder) add(left bool, msg string) {
	if left {
		b.res.Differs = true
	}
	if b.seen[msg] {
		return
	}
	b.seen[msg] = true
	if len(b.res.Report) >= maxReport {
		b.more++
		return
	}
	b.res.Report = append(b.res.Report, msg)
	b.res.AddEntry(msg, left)
}

func (b *builder) finish() *Result {
	if b.more > 0 {
		b.res.Report = append(b.res.Report, fmt.Sprintf("... and %d more lines", b.more))
	}
	return b.res
}

// clip cuts s to max bytes at a rune boundary and drops the control characters other than newline and tab.
func clip(s string, max int) string {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	out := make([]rune, 0, len(s))
	size := 0
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\t' || r == 0x7f {
			continue
		}
		n := utf8.RuneLen(r)
		if size+n > max {
			break
		}
		size += n
		out = append(out, r)
	}
	return string(out)
}

// fileOf is a model name as a file name: a directory and a trailing "[hash]" are dropped, and the usual extension is added when the name has none (A1111
// writes the model without it).
func fileOf(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndex(name, " ["); i > 0 && strings.HasSuffix(name, "]") {
		name = name[:i]
	}
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(clip(strings.ReplaceAll(name, "\n", ""), comfyimport.MaxNameBytes))
	if name == "" || name == "." || name == ".." {
		return ""
	}
	lower := strings.ToLower(name)
	for _, ext := range []string{".safetensors", ".gguf", ".ckpt", ".pt", ".pth", ".bin"} {
		if strings.HasSuffix(lower, ext) {
			return name
		}
	}
	return name + ".safetensors"
}

// samplerNames maps the sampler names of A1111 and its relatives, and the ones SwarmUI and InvokeAI write, to the name sd.cpp takes. One that is not here has
// no equivalent.
var samplerNames = map[string]string{
	"euler": "euler", "euler a": "euler_a", "euler_a": "euler_a", "euler_ancestral": "euler_a", "heun": "heun", "dpm2": "dpm2", "dpm_2": "dpm2",
	"dpm++ 2s a": "dpm++2s_a", "dpmpp_2s_ancestral": "dpm++2s_a", "dpm++ 2m": "dpm++2m", "dpmpp_2m": "dpm++2m", "lcm": "lcm", "ddim": "ddim_trailing",
	"ipndm": "ipndm", "ipndm_v": "ipndm_v", "tcd": "tcd",
}

// splitSampler takes the schedule that older A1111 names carry out of the sampler name ("DPM++ 2M Karras" -> "DPM++ 2M" and "karras").
func splitSampler(name string) (sampler, schedule string) {
	name = strings.TrimSpace(name)
	lower := strings.ToLower(name)
	for _, s := range []string{" karras", " exponential", " polyexponential", " sgm uniform", " uniform", " simple", " beta", " automatic"} {
		if strings.HasSuffix(lower, s) {
			return strings.TrimSpace(name[:len(name)-len(s)]), strings.TrimSpace(s)
		}
	}
	return name, ""
}

// build makes the result from the common parameters.
func build(source string, p params, extra func(*builder)) *Result {
	b := newBuilder(source)
	sc, d := &b.res.Scene, &b.res.Defaults
	sc.ID = "scene-1"
	sc.Prompt = clip(strings.TrimSpace(p.prompt), MaxPromptBytes)
	sc.NegativePrompt = clip(strings.TrimSpace(p.negative), MaxPromptBytes)
	if p.seed != nil && *p.seed >= 0 {
		v := int(*p.seed)
		sc.Seed = &v
	}
	if p.sampler != "" {
		sampler, schedule := splitSampler(p.sampler)
		if p.scheduler == "" {
			p.scheduler = schedule
		}
		if name, ok := samplerNames[strings.ToLower(sampler)]; ok {
			d.Sampler = name
		} else {
			b.note("sampler %q has no Veritmo equivalent: the default sampler is used", clip(sampler, 60))
		}
	}
	if p.scheduler != "" && !strings.EqualFold(p.scheduler, "automatic") {
		b.note("scheduler %q is not applied: Veritmo has no scheduler setting", clip(p.scheduler, 60))
	}
	r := config.SceneRender{}
	if p.steps != nil && *p.steps >= 1 && *p.steps <= config.MaxSteps {
		r.Steps, d.Steps = *p.steps, *p.steps
	} else if p.steps != nil {
		b.left("steps %d are outside 1..%d and were not used", *p.steps, config.MaxSteps)
	}
	if p.cfg != nil && !math.IsNaN(*p.cfg) && *p.cfg >= 0 && *p.cfg <= 100 {
		v := *p.cfg
		r.CfgScale = &v
	}
	if p.width >= 64 && p.height >= 64 && p.width <= 8192 && p.height <= 8192 {
		r.Resolution = fmt.Sprintf("%dx%d", p.width, p.height)
		d.Resolution = r.Resolution
	}
	if r != (config.SceneRender{}) {
		sc.Render = &r
	}
	if p.clipSkip != nil && *p.clipSkip > 1 {
		b.note("clip skip %d is not applied: Veritmo has no clip skip setting", *p.clipSkip)
	}

	if f := fileOf(p.model.name); f != "" {
		d.Model = f
		b.addModel(comfyimport.RoleCheckpoint, "checkpoints", f, p.model)
	}
	if f := fileOf(p.vae.name); f != "" && !strings.EqualFold(p.vae.name, "automatic") && !strings.EqualFold(p.vae.name, "none") {
		b.addModel(comfyimport.RoleVAE, "vae", f, p.vae)
		b.note("VAE %s: named as a model to find; the scene uses the one its model carries", f)
	}
	for i, l := range p.loras {
		if i >= maxLoRAs {
			b.note("%d more LoRAs were not read", len(p.loras)-maxLoRAs)
			break
		}
		f := fileOf(l.name)
		if f == "" {
			continue
		}
		lo := config.LoRA{File: f}
		w := l.weight
		if w < -10 || w > 10 || math.IsNaN(w) {
			b.left("LoRA %s: strength %g is outside -10..10 and was not used", f, w)
		} else if w != 1 {
			lo.Weight = &w
		}
		sc.LoRAs = append(sc.LoRAs, lo)
		b.addModel(comfyimport.RoleLoRA, "loras", f, l.modelRef)
	}
	for _, e := range p.embeddings {
		if f := fileOf(e.name); f != "" {
			b.addModel("embedding", "embeddings", f, e)
			b.note("embedding %s: named as a model to find; Veritmo does not load embeddings, so the words that use it will not have its effect", f)
			b.res.Differs = true
		}
	}
	if p.initImage {
		b.res.Inputs = append(b.res.Inputs, comfyimport.InputRef{Role: comfyimport.RoleInitImage})
		if p.strength != nil && *p.strength > 0 && *p.strength < 1 {
			v := *p.strength
			sc.Strength = &v
		}
		b.note("image to image: the picture it started from is not in the file, give it as the scene's init_image")
	}
	if extra != nil {
		extra(b)
	}
	return b.finish()
}

// addModel records a model the file names, once, with the hashes it gave.
func (b *builder) addModel(role, folder, file string, m modelRef) {
	for _, have := range b.res.Models {
		if have.File == file && have.Role == role {
			return
		}
	}
	ref := comfyimport.ModelRef{Role: role, File: file, Folder: folder, CivitaiVersionID: m.civitaiID}
	switch h := strings.ToLower(strings.TrimSpace(m.hash)); {
	case isHex(h) && len(h) == 64:
		ref.SHA256 = h
	case isHex(h) && len(h) == 10:
		ref.AutoV2 = h
	case isHex(h) && len(h) >= 8 && len(h) < 64:
		ref.ShortHash = h
	}
	b.res.Models = append(b.res.Models, ref)
}

func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
