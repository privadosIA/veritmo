package generatorimport

// invoke.go reads InvokeAI's `invokeai_metadata` (design D4). Its `invokeai_graph` is only looked at for a picture the generation started from or a control
// picture; its nodes are not translated one by one.

import (
	"encoding/json"
	"errors"
	"strings"

	"veritmo/internal/project/comfyimport"
)

// ErrNotInvokeAI is a text that is not InvokeAI's metadata.
var ErrNotInvokeAI = errors.New("generatorimport: not InvokeAI metadata")

type invokeModel struct {
	Key  string `json:"key"`
	Hash string `json:"hash"`
	Name string `json:"name"`
	// Older versions write model_name.
	ModelName string `json:"model_name"`
	Base      string `json:"base"`
	Type      string `json:"type"`
}

func (m invokeModel) ref() modelRef {
	name := m.Name
	if name == "" {
		name = m.ModelName
	}
	h := strings.ToLower(strings.TrimSpace(m.Hash))
	// InvokeAI hashes with BLAKE3 ("blake3:..."): Veritmo indexes SHA-256, so only a SHA-256 is kept as a hash; the others find the model by its name.
	switch {
	case strings.HasPrefix(h, "sha256:"):
		h = strings.TrimPrefix(h, "sha256:")
	default:
		h = ""
	}
	return modelRef{name: name, hash: h}
}

type invokeMeta struct {
	Mode      string          `json:"generation_mode"`
	Prompt    string          `json:"positive_prompt"`
	Negative  string          `json:"negative_prompt"`
	Width     int             `json:"width"`
	Height    int             `json:"height"`
	Seed      *int64          `json:"seed"`
	Steps     *int            `json:"steps"`
	CfgScale  *float64        `json:"cfg_scale"`
	Scheduler string          `json:"scheduler"`
	Model     invokeModel     `json:"model"`
	VAE       *invokeModel    `json:"vae"`
	Strength  *float64        `json:"strength"`
	InitImage json.RawMessage `json:"init_image"`
	CLIPSkip  *int            `json:"clip_skip"`
	LoRAs     []struct {
		Model  invokeModel `json:"model"`
		Weight float64     `json:"weight"`
	} `json:"loras"`
	ControlLayers json.RawMessage `json:"controlnets"`
	IPAdapters    json.RawMessage `json:"ipAdapters"`
	Extra         map[string]any  `json:"-"`
}

// FromInvokeAI turns InvokeAI's metadata JSON (and, when given, its graph) into a scene.
func FromInvokeAI(metadata, graph string) (*Result, error) {
	if len(metadata) > MaxTextBytes {
		return nil, ErrNotInvokeAI
	}
	var m invokeMeta
	if json.Unmarshal([]byte(metadata), &m) != nil || (m.Prompt == "" && m.Model.Name == "" && m.Model.ModelName == "") {
		return nil, ErrNotInvokeAI
	}
	p := params{prompt: m.Prompt, negative: m.Negative, seed: m.Seed, steps: m.Steps, cfg: m.CfgScale, width: m.Width, height: m.Height,
		model: m.Model.ref(), clipSkip: m.CLIPSkip}
	// InvokeAI's schedulers are the sampler names ("euler", "dpmpp_2m", "euler_a"): they go to the sampler, with no schedule.
	p.sampler = m.Scheduler
	if m.VAE != nil {
		p.vae = m.VAE.ref()
	}
	for _, l := range m.LoRAs {
		p.loras = append(p.loras, loraRef{modelRef: l.Model.ref(), weight: l.Weight})
	}
	hasInit := len(m.InitImage) > 0 && string(m.InitImage) != "null" || strings.Contains(m.Mode, "img2img") || strings.Contains(m.Mode, "inpaint")
	if hasInit {
		p.initImage, p.strength = true, m.Strength
	}
	return build(SourceInvokeAI, p, func(b *builder) {
		if nonEmptyList(m.ControlLayers) {
			b.res.CountUnknown(comfyimport.UnknownExtension, "ControlNet")
			b.left("ControlNet: not translated, the result will not follow the guide picture (Veritmo's renderers take no ControlNet)")
		}
		if nonEmptyList(m.IPAdapters) {
			b.res.CountUnknown(comfyimport.UnknownExtension, "IP-Adapter")
			b.left("IP-Adapter: not translated, the style or subject of its reference picture will not guide the result")
		}
		if strings.Contains(m.Mode, "inpaint") || strings.Contains(m.Mode, "outpaint") {
			b.res.CountUnknown(comfyimport.UnknownExtension, "Inpaint")
			b.left("%s: not translated, the mask is not used and the whole picture is redrawn", m.Mode)
		}
		if graph != "" && !hasInit && strings.Contains(graph, `"image"`) && strings.Contains(graph, "image_name") {
			b.note("the graph loads a picture: give it as the scene's init_image if the result was made from one")
		}
	}), nil
}

func nonEmptyList(raw json.RawMessage) bool {
	var l []json.RawMessage
	return json.Unmarshal(raw, &l) == nil && len(l) > 0
}
