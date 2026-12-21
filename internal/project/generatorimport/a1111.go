package generatorimport

// a1111.go reads the `parameters` text of A1111, Forge, SD.Next and the programs that write the same text (design D3):
//
//	<prompt>
//	Negative prompt: <negative>
//	Steps: 30, Sampler: DPM++ 2M, Schedule type: Karras, CFG scale: 6, Seed: 7, Size: 832x1216, Model hash: abcdef1234, Model: juggernaut, ...

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"veritmo/internal/project/comfyimport"
)

// ErrNotA1111 is a text that has no settings line.
var ErrNotA1111 = errors.New("generatorimport: not an A1111 parameters text")

// IsA1111 tells a text that has the settings line the format ends with, and is not SwarmUI's JSON.
func IsA1111(text string) bool {
	if strings.HasPrefix(strings.TrimSpace(text), "{") {
		return false
	}
	_, _, _, ok := splitText(text)
	return ok
}

var (
	loraTag  = regexp.MustCompile(`<(lora|lyco):([^:<>]+)(?::([^:<>]+))?(?::[^<>]*)?>`)
	hyperTag = regexp.MustCompile(`<hypernet:[^<>]*>`)
	// keyStart finds the "Key: " that starts the next setting after a ", ".
	keyStart = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _/.()+-]{0,40}: `)
	hashPair = regexp.MustCompile(`([^:,]+):\s*([0-9a-fA-F]{8,64})`)
)

// splitText divides the text into the prompt, the negative prompt and the settings line.
func splitText(text string) (prompt, negative, settings string, ok bool) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	pi := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "Steps: ") {
			pi = i
			break
		}
	}
	if pi < 0 {
		return "", "", "", false
	}
	head := strings.Join(lines[:pi], "\n")
	const marker = "Negative prompt:"
	switch {
	case strings.HasPrefix(head, marker):
		return "", strings.TrimSpace(head[len(marker):]), lines[pi], true
	default:
		if i := strings.Index(head, "\n"+marker); i >= 0 {
			return head[:i], strings.TrimSpace(head[i+1+len(marker):]), lines[pi], true
		}
	}
	return head, "", lines[pi], true
}

// setting is one "Key: value" of the settings line, with the value's quotes taken off.
type setting struct{ key, value string }

// splitSettings divides the settings line by its keys. A value can be a quoted string (ADetailer's prompt, a ControlNet unit), a JSON array or object
// (Civitai resources, Hashes) or plain text up to the next ", Key: ".
func splitSettings(line string) []setting {
	var out []setting
	for len(line) > 0 {
		line = strings.TrimLeft(line, ", ")
		i := strings.Index(line, ": ")
		if i <= 0 || !keyStart.MatchString(line) {
			break
		}
		key := line[:i]
		rest := line[i+2:]
		var value string
		switch {
		case strings.HasPrefix(rest, `"`):
			end := closingQuote(rest)
			if end < 0 {
				value, rest = rest, ""
			} else {
				value, rest = unquote(rest[:end+1]), rest[end+1:]
			}
		case strings.HasPrefix(rest, "[") || strings.HasPrefix(rest, "{"):
			end := closingBracket(rest)
			if end < 0 {
				value, rest = rest, ""
			} else {
				value, rest = rest[:end+1], rest[end+1:]
			}
		default:
			end := len(rest)
			for j := 0; j+2 < len(rest); j++ {
				if rest[j] == ',' && rest[j+1] == ' ' && keyStart.MatchString(rest[j+2:]) {
					end = j
					break
				}
			}
			value, rest = strings.TrimSpace(rest[:end]), rest[end:]
		}
		out = append(out, setting{key: key, value: value})
		line = rest
	}
	return out
}

func closingQuote(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i
		}
	}
	return -1
}

func unquote(s string) string {
	var out string
	if json.Unmarshal([]byte(s), &out) == nil {
		return out
	}
	return strings.Trim(s, `"`)
}

func closingBracket(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			j := closingQuote(s[i:])
			if j < 0 {
				return -1
			}
			i += j
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// FromA1111 turns an A1111 `parameters` text into a scene.
func FromA1111(text string) (*Result, error) {
	if len(text) > MaxTextBytes {
		text = text[:MaxTextBytes]
	}
	prompt, negative, line, ok := splitText(text)
	if !ok {
		return nil, ErrNotA1111
	}
	var p params
	p.negative = negative
	var extensions []setting
	var hires = map[string]string{}
	var lora, ti = map[string]string{}, map[string]string{}
	var resources []civitaiResource
	var denoise string
	var unknown []string
	for _, s := range splitSettings(line) {
		v := s.value
		switch key := s.key; {
		case key == "Steps":
			if n, err := strconv.Atoi(v); err == nil {
				p.steps = &n
			}
		case key == "Sampler":
			p.sampler = v
		case key == "Schedule type":
			p.scheduler = v
		case key == "CFG scale":
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				p.cfg = &f
			}
		case key == "Seed":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				p.seed = &n
			}
		case key == "Size":
			p.width, p.height = parseSize(v)
		case key == "Model hash":
			p.model.hash = v
		case key == "Model":
			p.model.name = v
		case key == "VAE hash":
			p.vae.hash = v
		case key == "VAE":
			p.vae.name = v
		case key == "Clip skip":
			if n, err := strconv.Atoi(v); err == nil {
				p.clipSkip = &n
			}
		case key == "Denoising strength":
			denoise = v
		case strings.HasPrefix(key, "Hires "):
			hires[key] = v
		case key == "Lora hashes":
			for _, m := range hashPair.FindAllStringSubmatch(v, -1) {
				lora[strings.TrimSpace(m[1])] = m[2]
			}
		case key == "TI hashes":
			for _, m := range hashPair.FindAllStringSubmatch(v, -1) {
				ti[strings.TrimSpace(m[1])] = m[2]
			}
		case key == "Civitai resources":
			_ = json.Unmarshal([]byte(v), &resources)
		case key == "Hashes":
			var h map[string]string
			if json.Unmarshal([]byte(v), &h) == nil {
				if p.model.hash == "" {
					p.model.hash = h["model"]
				}
				if p.vae.hash == "" {
					p.vae.hash = h["vae"]
				}
				for k, hv := range h {
					if strings.HasPrefix(k, "lora:") {
						lora[strings.TrimPrefix(k, "lora:")] = hv
					} else if strings.HasPrefix(k, "embed:") {
						ti[strings.TrimPrefix(k, "embed:")] = hv
					}
				}
			}
		case strings.HasPrefix(key, "ADetailer "), strings.HasPrefix(key, "ControlNet "), strings.HasPrefix(key, "Mask "), strings.HasPrefix(key, "Inpaint "):
			extensions = append(extensions, s)
		case harmless[key], key == "Civitai metadata":
		default:
			unknown = append(unknown, key)
		}
	}

	// LoRAs and hypernetworks out of the prompt.
	var hypernets int
	strip := func(t string) string {
		hypernets += len(hyperTag.FindAllString(t, -1))
		t = hyperTag.ReplaceAllString(t, "")
		return loraTag.ReplaceAllStringFunc(t, func(tag string) string {
			m := loraTag.FindStringSubmatch(tag)
			w := 1.0
			if m[3] != "" {
				if f, err := strconv.ParseFloat(strings.TrimSpace(m[3]), 64); err == nil {
					w = f
				}
			}
			name := strings.TrimSpace(m[2])
			p.loras = append(p.loras, loraRef{modelRef: modelRef{name: name, hash: lora[name]}, weight: w})
			return ""
		})
	}
	p.prompt = tidy(strip(prompt))
	p.negative = tidy(strip(p.negative))
	for name, h := range ti {
		p.embeddings = append(p.embeddings, modelRef{name: name, hash: h})
	}
	sortEmbeddings(p.embeddings)

	// Hires fix, image to image.
	hasHires := hires["Hires upscale"] != "" || hires["Hires resize"] != "" || hires["Hires upscaler"] != ""
	if f, err := strconv.ParseFloat(denoise, 64); err == nil && !hasHires {
		p.strength, p.initImage = &f, true
	}
	return build(SourceA1111, p, func(b *builder) {
		applyCivitai(b, resources)
		if hypernets > 0 {
			b.res.CountUnknown(comfyimport.UnknownExtension, "hypernetwork")
			b.left("hypernetwork tag: not translated, the hypernetwork's effect on the picture will be missing")
		}
		if hasHires {
			b.res.CountUnknown(comfyimport.UnknownSetting, "Hires fix")
			scale := firstNonEmpty(hires["Hires upscale"], hires["Hires resize"])
			upscaler := hires["Hires upscaler"]
			b.left("hires fix x%s with %s: approximated, the picture is made once at the size above and not redrawn at the larger one", orQuestion(scale), orQuestion(upscaler))
		}
		for _, s := range extensions {
			b.reportExtension(s)
		}
		for _, k := range unknown {
			b.res.CountUnknown(comfyimport.UnknownSetting, k)
		}
		if len(unknown) > 0 {
			b.note("settings not read (no Veritmo equivalent): %s", strings.Join(limit(unknown, 12), ", "))
		}
	}), nil
}

// harmless are the keys that say nothing a scene has a place for and change nothing: the program's version, how the text weights words, the seed variation
// and the like. They are read, not reported.
var harmless = map[string]bool{
	"Version": true, "Emphasis": true, "Module 1": true, "Module 2": true, "Module 3": true, "RNG": true, "Eta": true, "Mimic scale": true,
	"Threshold percentile": true, "Wildcard prompt": true, "Wildcard negative prompt": true, "Template": true, "Negative Template": true,
	"Dynamic thresholding enabled": true, "Token merging ratio": true, "Pad conds": true, "Hashes": true,
	"Distilled CFG Scale": true, "User": true, "Backend": true, "App": true, "Operations": true, "Parser": true, "Prompt Parser": true,
}

func (b *builder) reportExtension(s setting) {
	switch {
	case strings.HasPrefix(s.key, "ADetailer "):
		// "ADetailer model: face_yolov8n.pt" says what it redraws; the other ADetailer keys are its options.
		if s.key == "ADetailer model" || strings.HasPrefix(s.key, "ADetailer model ") {
			b.res.CountUnknown(comfyimport.UnknownExtension, "ADetailer")
			b.left("ADetailer %s: not translated, %s", clip(s.value, 80), adetailerEffect(s.value))
		}
	case strings.HasPrefix(s.key, "ControlNet "):
		module := unitField(s.value, "Module")
		b.res.CountUnknown(comfyimport.UnknownExtension, "ControlNet")
		b.left("%s (%s): not translated, the result will not follow its guide picture (Veritmo's renderers take no ControlNet)", s.key, orQuestion(module))
	case strings.HasPrefix(s.key, "Mask ") || strings.HasPrefix(s.key, "Inpaint "):
		b.res.CountUnknown(comfyimport.UnknownExtension, "Inpaint")
		b.left("%s: not translated, the inpainting mask is not used and the whole picture is redrawn", s.key)
	}
}

func adetailerEffect(model string) string {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "face"):
		return "the faces will not be redrawn"
	case strings.Contains(m, "hand"):
		return "the hands will not be redrawn"
	case strings.Contains(m, "person") || strings.Contains(m, "body"):
		return "the people will not be redrawn"
	}
	return "the detected areas will not be redrawn"
}

// unitField reads a "Key: value" of a ControlNet unit ("Module: canny, Model: ..., Weight: 1").
func unitField(unit, key string) string {
	for _, s := range splitSettings(unit) {
		if s.key == key {
			return s.value
		}
	}
	return ""
}

type civitaiResource struct {
	Type             string   `json:"type"`
	ModelName        string   `json:"modelName"`
	ModelVersionName string   `json:"modelVersionName"`
	ModelVersionID   int64    `json:"modelVersionId"`
	Weight           *float64 `json:"weight"`
}

// applyCivitai gives the models the Civitai version ids the resource list names, and adds what the list has and the settings did not name.
func applyCivitai(b *builder, resources []civitaiResource) {
	for _, r := range resources {
		if r.ModelVersionID <= 0 {
			continue
		}
		role := ""
		switch strings.ToLower(r.Type) {
		case "checkpoint":
			role = "checkpoint"
		case "lora", "locon", "lycoris":
			role = "lora"
		case "embed", "textualinversion":
			role = "embedding"
		default:
			continue
		}
		matched := false
		for i := range b.res.Models {
			m := &b.res.Models[i]
			if m.Role == role && sameModel(m.File, r.ModelName) && m.CivitaiVersionID == 0 {
				m.CivitaiVersionID = r.ModelVersionID
				matched = true
				break
			}
		}
		if matched || role != "checkpoint" && role != "lora" && role != "embedding" {
			continue
		}
		file := fileOf(r.ModelName)
		if file == "" {
			continue
		}
		folder := map[string]string{"checkpoint": "checkpoints", "lora": "loras", "embedding": "embeddings"}[role]
		b.res.Models = append(b.res.Models, modelRefOf(role, folder, file, r.ModelVersionID))
	}
}

func modelRefOf(role, folder, file string, civitai int64) comfyimport.ModelRef {
	return comfyimport.ModelRef{Role: role, File: file, Folder: folder, CivitaiVersionID: civitai}
}

// sameModel tells a file name from a Civitai model name: equal once the extension, case and separators are left out.
func sameModel(file, name string) bool {
	norm := func(s string) string {
		s = strings.ToLower(s)
		for _, ext := range []string{".safetensors", ".gguf", ".ckpt", ".pt"} {
			s = strings.TrimSuffix(s, ext)
		}
		return strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, s)
	}
	a, c := norm(file), norm(name)
	return a != "" && c != "" && (a == c || strings.Contains(a, c) || strings.Contains(c, a))
}

func parseSize(s string) (w, h int) {
	parts := strings.SplitN(strings.ToLower(strings.TrimSpace(s)), "x", 2)
	if len(parts) != 2 {
		return 0, 0
	}
	w, _ = strconv.Atoi(strings.TrimSpace(parts[0]))
	h, _ = strconv.Atoi(strings.TrimSpace(parts[1]))
	return w, h
}

// tidy removes what a tag left behind: doubled commas and spaces at the ends.
func tidy(s string) string {
	s = strings.TrimSpace(s)
	for strings.Contains(s, ",  ,") || strings.Contains(s, ", ,") {
		s = strings.ReplaceAll(strings.ReplaceAll(s, ",  ,", ","), ", ,", ",")
	}
	s = strings.Trim(s, ", \n\t")
	return strings.TrimSpace(s)
}

func sortEmbeddings(e []modelRef) {
	for i := 1; i < len(e); i++ {
		for j := i; j > 0 && e[j].name < e[j-1].name; j-- {
			e[j], e[j-1] = e[j-1], e[j]
		}
	}
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

func orQuestion(s string) string {
	if s == "" {
		return "?"
	}
	return clip(s, 80)
}

func limit(s []string, n int) []string {
	if len(s) > n {
		return append(append([]string(nil), s[:n]...), "...")
	}
	return s
}
