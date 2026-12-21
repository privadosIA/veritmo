package generatorimport

// swarm.go reads SwarmUI's `sui_image_params` (design D4): the JSON a SwarmUI picture keeps in its `parameters` text, with the models it used in `sui_models`.

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"veritmo/internal/project/comfyimport"
)

// ErrNotSwarmUI is a text that is not SwarmUI's JSON.
var ErrNotSwarmUI = errors.New("generatorimport: not SwarmUI parameters")

// IsSwarmUI tells SwarmUI's JSON by its `sui_image_params` key.
func IsSwarmUI(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "{") && strings.Contains(t, `"sui_image_params"`)
}

type swarmFile struct {
	Params map[string]json.RawMessage `json:"sui_image_params"`
	Models []struct {
		Name  string `json:"name"`
		Param string `json:"param"`
		Hash  string `json:"hash"`
	} `json:"sui_models"`
}

// FromSwarmUI turns SwarmUI's parameters JSON into a scene.
func FromSwarmUI(text string) (*Result, error) {
	if len(text) > MaxTextBytes {
		return nil, ErrNotSwarmUI
	}
	var f swarmFile
	if json.Unmarshal([]byte(text), &f) != nil || len(f.Params) == 0 {
		return nil, ErrNotSwarmUI
	}
	str := func(key string) string {
		var s string
		if json.Unmarshal(f.Params[key], &s) != nil {
			return numText(f.Params[key])
		}
		return s
	}
	num := func(key string) *float64 {
		var n json.Number
		if json.Unmarshal(f.Params[key], &n) == nil {
			if v, err := n.Float64(); err == nil {
				return &v
			}
		}
		if s := str(key); s != "" {
			if v, err := strconv.ParseFloat(s, 64); err == nil {
				return &v
			}
		}
		return nil
	}
	var p params
	p.prompt, p.negative = str("prompt"), str("negativeprompt")
	p.model.name, p.vae.name = str("model"), str("vae")
	p.sampler, p.scheduler = str("sampler"), str("scheduler")
	if v := num("seed"); v != nil {
		n := int64(*v)
		p.seed = &n
	}
	if v := num("steps"); v != nil {
		n := int(*v)
		p.steps = &n
	}
	p.cfg = num("cfgscale")
	if v := num("width"); v != nil {
		p.width = int(*v)
	}
	if v := num("height"); v != nil {
		p.height = int(*v)
	}
	if v := num("clipstopatlayer"); v != nil && *v < -1 {
		n := int(-*v)
		p.clipSkip = &n
	}
	// The hashes come in sui_models, by the parameter they were used for.
	for _, m := range f.Models {
		h := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(m.Hash)), "0x")
		switch m.Param {
		case "model":
			if p.model.hash == "" {
				p.model.hash = h
			}
		case "vae":
			if p.vae.hash == "" {
				p.vae.hash = h
			}
		}
	}
	loraNames := splitList(str("loras"), f.Params["loras"])
	loraWeights := splitList(str("loraweights"), f.Params["loraweights"])
	for i, name := range loraNames {
		w := 1.0
		if i < len(loraWeights) {
			if v, err := strconv.ParseFloat(strings.TrimSpace(loraWeights[i]), 64); err == nil {
				w = v
			}
		}
		l := loraRef{modelRef: modelRef{name: name}, weight: w}
		for _, m := range f.Models {
			if m.Param == "loras" && (m.Name == name || strings.TrimSuffix(m.Name, ".safetensors") == name) {
				l.hash = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(m.Hash)), "0x")
			}
		}
		p.loras = append(p.loras, l)
	}
	if _, ok := f.Params["initimage"]; ok {
		p.initImage = true
		p.strength = num("initimagecreativity")
	}
	return build(SourceSwarmUI, p, func(b *builder) {
		var skipped []string
		for key := range f.Params {
			if !swarmKnown[key] {
				skipped = append(skipped, key)
			}
		}
		sortStrings(skipped)
		for _, k := range skipped {
			b.res.CountUnknown(comfyimport.UnknownSetting, k)
		}
		if len(skipped) > 0 {
			b.note("settings not read (no Veritmo equivalent): %s", strings.Join(limit(skipped, 12), ", "))
		}
		for _, key := range []string{"controlnetmodel", "refinermodel", "refinercontrolpercentage", "regionalprompt", "segmentmodel", "maskimage"} {
			if _, ok := f.Params[key]; ok {
				b.res.CountUnknown(comfyimport.UnknownSetting, key)
				b.left("%s: not translated, %s", key, swarmEffect[key])
			}
		}
	}), nil
}

// swarmKnown are the parameters that are read or that change nothing a scene has a place for.
var swarmKnown = map[string]bool{
	"prompt": true, "negativeprompt": true, "model": true, "vae": true, "sampler": true, "scheduler": true, "seed": true, "steps": true,
	"cfgscale": true, "width": true, "height": true, "loras": true, "loraweights": true, "initimage": true, "initimagecreativity": true,
	"images": true, "aspectratio": true, "clipstopatlayer": true, "seedbehavior": true, "variationseed": true, "variationseedstrength": true,
	"automaticvae": true, "swarm_version": true, "date": true, "generation_time": true, "prep_time": true, "sd3textencs": true,
	"loraSectionConfinement": true, "lorasectionconfinement": true, "refinercontrolpercentage": true, "controlnetmodel": true, "refinermodel": true,
	"regionalprompt": true, "segmentmodel": true, "maskimage": true,
}

var swarmEffect = map[string]string{
	"controlnetmodel":          "the result will not follow the ControlNet guide picture",
	"refinermodel":             "the refiner pass is not made",
	"refinercontrolpercentage": "the refiner pass is not made",
	"regionalprompt":           "the regions of the picture will not have their own prompts",
	"segmentmodel":             "the segment redraw (faces, hands) is not made",
	"maskimage":                "the inpainting mask is not used and the whole picture is redrawn",
}

// splitList reads a list SwarmUI writes either as a comma-separated string or as a JSON array.
func splitList(text string, raw json.RawMessage) []string {
	var arr []any
	if json.Unmarshal(raw, &arr) == nil {
		var out []string
		for _, v := range arr {
			switch t := v.(type) {
			case string:
				out = append(out, t)
			case float64:
				out = append(out, strconv.FormatFloat(t, 'g', -1, 64))
			}
		}
		return out
	}
	if text == "" {
		return nil
	}
	var out []string
	for _, s := range strings.Split(text, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func numText(raw json.RawMessage) string {
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
