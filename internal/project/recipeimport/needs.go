package recipeimport

// needs.go: what an opened file needs installed to be made again, in the terms of the install plan (package installplan, design D3b).

import (
	"strings"

	"veritmo/internal/project/installplan"
)

// ComponentOf is the program (a component of components.json) an engine of a recipe runs on; empty when it needs none that is installed apart (a page drawn
// by the browser, the program itself).
func ComponentOf(engine string) string {
	e := strings.ToLower(engine)
	switch {
	case e == "sd", strings.HasPrefix(e, "sd-"), e == "wan", strings.HasPrefix(e, "wan"), strings.HasPrefix(e, "ltx"), strings.HasPrefix(e, "minimax"), e == "animatediff":
		return "sd"
	case e == "ace-step", e == "acestep":
		return "acestep"
	case e == "heartmula", e == "diffrhythm2":
		return e
	case e == "ace-music", e == "yue2", e == "stable-audio":
		return "audiocpp"
	case e == "triposr":
		return "triposr"
	}
	return ""
}

// NeedsOf lists what the plan of a file needs: each model and LoRA with its hash and address, a LoRA with the model it goes on, and the program of the engine.
func NeedsOf(p *Plan) []installplan.Need {
	var out []installplan.Need
	for _, m := range p.Models {
		n := installplan.Need{File: m.File, Role: m.Role, SHA256: m.SHA256, URL: m.URL, AutoV2: m.AutoV2, ShortHash: m.ShortHash, CivitaiVersionID: m.CivitaiVersionID}
		if m.Role == "lora" {
			n.Kind = installplan.KindLoRA
			if p.Base != "" && p.Base != m.File {
				n.Base = p.Base
			}
		}
		out = append(out, n)
	}
	engine := p.Engine
	if engine == "" && p.Source == SourceComfyUI {
		engine = "sd"
	}
	if c := ComponentOf(engine); c != "" {
		out = append(out, installplan.Need{File: c, Kind: installplan.KindComponent})
	}
	return out
}
