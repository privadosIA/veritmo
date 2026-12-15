package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// LoRA is one LoRA of an animation or of a picture: its file, how strongly it is applied, the word that wakes it up and whether it is the turbo one
// (the one that cuts the steps, so that the default steps are the turbo's). sd takes a LoRA as a tag in the prompt, found by its file name in the folder
// --lora-model-dir names; every LoRA of one list has to be in the same folder.
type LoRA struct {
	File string `yaml:"file" json:"file"`
	// Weight is the strength of the tag; absent means 1.
	Weight *float64 `yaml:"weight,omitempty" json:"weight,omitempty"`
	// Trigger is the word or phrase the LoRA needs in the prompt; the triggers of a list lead the prompt, in the list's order.
	Trigger string `yaml:"trigger,omitempty" json:"trigger,omitempty"`
	// Turbo says that the LoRA is the one that makes the model run in few steps (MiniMax H3's): with it the default steps are the turbo ones.
	Turbo bool `yaml:"turbo,omitempty" json:"turbo,omitempty"`
}

// Strength is the weight of the tag: 1 when none was written.
func (l LoRA) Strength() float64 {
	if l.Weight == nil {
		return 1
	}
	return *l.Weight
}

// Name is the file name without its extension: what the tag says and sd looks for.
func (l LoRA) Name() string {
	return strings.TrimSuffix(filepath.Base(l.File), filepath.Ext(l.File))
}

// Tag is the tag the prompt carries for the LoRA: <lora:name:weight>.
func (l LoRA) Tag() string {
	return "<lora:" + l.Name() + ":" + strconv.FormatFloat(l.Strength(), 'g', -1, 64) + ">"
}

// LoRAPrompt puts the LoRAs in a prompt: the triggers first, in the list's order, then the prompt, then one tag for each LoRA.
func LoRAPrompt(list []LoRA, prompt string) string {
	if len(list) == 0 {
		return prompt
	}
	var lead, tags []string
	for _, l := range list {
		if t := strings.TrimSpace(l.Trigger); t != "" {
			lead = append(lead, t)
		}
		tags = append(tags, l.Tag())
	}
	parts := append(append(lead, prompt), tags...)
	return strings.Join(parts, " ")
}

// LoRAFolder is the folder sd is told to look in (--lora-model-dir): the one the LoRAs of the list share. It is an error when they are in two folders.
func LoRAFolder(list []LoRA) (string, error) {
	folder := ""
	for i, l := range list {
		dir := filepath.Dir(l.File)
		if i == 0 {
			folder = dir
		} else if dir != folder {
			return "", fmt.Errorf("the LoRAs %q and %q are in different folders (%s and %s): sd looks for them in one, put them together", list[0].File, l.File, folder, dir)
		}
	}
	return folder, nil
}

// LoRAKey is what a list adds to the hash of what is drawn: nothing for no LoRAs, the file alone for one plain turbo LoRA or one plain LoRA (what the single
// `lora` was, so the pictures and clips made before the list keep their hashes), and every file with its weight, trigger and turbo flag otherwise.
func LoRAKey(list []LoRA) string {
	switch {
	case len(list) == 0:
		return ""
	case len(list) == 1 && list[0].Weight == nil && list[0].Trigger == "":
		return list[0].File
	}
	parts := make([]string, len(list))
	for i, l := range list {
		parts[i] = fmt.Sprintf("%s@%s#%s#%t", l.File, strconv.FormatFloat(l.Strength(), 'g', -1, 64), l.Trigger, l.Turbo)
	}
	return strings.Join(parts, "|")
}

// LoRAFiles are the files of the list.
func LoRAFiles(list []LoRA) []string {
	files := make([]string, len(list))
	for i, l := range list {
		files[i] = l.File
	}
	return files
}

// LoRAList is the animation's LoRAs: `loras`, or the old single `lora` read as a list of one (the turbo LoRA, as it always was).
func (a Animate) LoRAList() []LoRA {
	if len(a.LoRAs) > 0 {
		return a.LoRAs
	}
	if a.LoRA != "" {
		return []LoRA{{File: a.LoRA, Turbo: true}}
	}
	return nil
}

// HasTurboLoRA says whether the animation uses the turbo LoRA, which changes the steps and the time.
func (a Animate) HasTurboLoRA() bool {
	for _, l := range a.LoRAList() {
		if l.Turbo {
			return true
		}
	}
	return false
}

// PictureLoRAs are the LoRAs of a scene's picture: its own list, or the project's when the scene has none.
func (d Defaults) PictureLoRAs(s Scene) []LoRA {
	if len(s.LoRAs) > 0 {
		return s.LoRAs
	}
	return d.LoRAs
}

// loraErrors checks a list: files written (and inside the project), weights in a sane range, one folder, no turbo flag where there is no turbo, no repeats.
func loraErrors(where string, list []LoRA, turboAllowed bool) []error {
	var errs []error
	seen := map[string]bool{}
	for i, l := range list {
		at := fmt.Sprintf("%s[%d]", where, i)
		switch {
		case l.File == "":
			errs = append(errs, fmt.Errorf("config: %s.file is empty", at))
			continue
		case seen[l.File]:
			errs = append(errs, fmt.Errorf("config: %s.file %q is listed twice", at, l.File))
		}
		seen[l.File] = true
		if l.Weight != nil && (*l.Weight <= 0 || *l.Weight > 4) {
			errs = append(errs, fmt.Errorf("config: %s.weight must be above 0 and at most 4, got %g", at, *l.Weight))
		}
		if l.Turbo && !turboAllowed {
			errs = append(errs, fmt.Errorf("config: %s.turbo only applies to an animation", at))
		}
	}
	if _, err := LoRAFolder(list); err != nil {
		errs = append(errs, fmt.Errorf("config: %s: %w", where, err))
	}
	return errs
}

// loraFileErrors says which LoRA files are not there.
func loraFileErrors(where string, list []LoRA, statPath func(string) string) []error {
	var errs []error
	for i, l := range list {
		if l.File == "" {
			continue
		}
		if _, err := os.Stat(statPath(l.File)); err != nil {
			errs = append(errs, fmt.Errorf("config: %s[%d].file %q does not exist: %w", where, i, l.File, err))
		}
	}
	return errs
}
