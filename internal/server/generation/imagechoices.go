package generation

// imagechoices.go: the image models a project can draw its pictures with, told with what choosing each one means on this machine (the memory it needs, the
// seconds a picture takes, its licence), so a person who sees "defaults.model was not set" knows what else they have and what it would cost.

import (
	"fmt"
	"veritmo/internal/capability"

	"veritmo/internal/platform/reason"
	"veritmo/internal/project/config"
)

// ImageChoice is one image model installed here that the pictures of a project can be drawn with. Choosing it is sending its `id` as `image_model`, or
// writing its `value` in defaults.model of the project (a model made of several files names them in defaults.model_set; `id` is the simple way).
type ImageChoice struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Styles      []string `json:"styles,omitempty"`
	// Value is what the project names as its model: the file, or the diffusion model of a model made of several.
	Value string `json:"value"`
	// Current is the model the project has now (the one it names, or the one the server completed it with); Default the one the server picks when the
	// project names none.
	Current bool `json:"current,omitempty"`
	Default bool `json:"default,omitempty"`
	// Fits says whether the model runs on this machine as it is (the card's memory and the RAM); Reason says why not.
	Fits   bool   `json:"fits"`
	Reason string `json:"reason,omitempty"`
	// Fit is the same said in full: the status and every reason, in both languages, as GET /api/assets/catalog says it for this `id`.
	Fit *capability.Fit `json:"fit,omitempty"`
	// VRAMMB and MinRAMGB are what it needs; SizeBytes what its files weigh on the disk.
	VRAMMB    int   `json:"vram_mb,omitempty"`
	MinRAMGB  int   `json:"min_ram_gb,omitempty"`
	SizeBytes int64 `json:"size_bytes,omitempty"`
	// Steps is what the project would draw with if this one is chosen (the model's own recommendation, else the project's), and SecondsPerPicture the time
	// a picture takes on this machine at the video's resolution and those steps; Measured says whether that comes from a measure of this model (else it
	// is a rule of thumb). Zero when it cannot be told.
	Steps             int  `json:"steps,omitempty"`
	SecondsPerPicture int  `json:"seconds_per_picture,omitempty"`
	Measured          bool `json:"measured,omitempty"`
	// Quality is the catalog's own word for it, and Commercial, License and CommercialNote what the licence allows.
	Quality        string `json:"quality,omitempty"`
	Commercial     string `json:"commercial,omitempty"`
	License        string `json:"license,omitempty"`
	CommercialNote string `json:"commercial_note,omitempty"`
	// NoAdult and Adult say that the model is not used for pictures labelled for adults, or is made for them.
	NoAdult bool `json:"no_adult,omitempty"`
	Adult   bool `json:"adult,omitempty"`
}

// imageEntries are the catalog entries a picture can be drawn from: installed models that draw (not the editing ones) under a licence the person accepted.
func imageEntries(cat []catalogEntry) []catalogEntry {
	var out []catalogEntry
	for _, e := range cat {
		if e.Kind == "model" && !e.Edit && e.Installed && !awaitsAcceptance(e) {
			out = append(out, e)
		}
	}
	return out
}

// modelValue is what a project names as its model when it is drawn with the entry.
func modelValue(e catalogEntry) string {
	probe := &config.Config{}
	applyStyleEntryTo(probe, e)
	if probe.Defaults.ModelSet != nil {
		return probe.Defaults.ModelSet.DiffusionModel
	}
	return probe.Defaults.Model
}

// ImageChoices lists the image models installed here with what each one means for cfg's project: whether it fits, how long a picture takes at the project's
// resolution, and its licence. Those that do not fit are listed with the reason, so the person sees why they are not an option.
func (h *Handler) ImageChoices(cfg *config.Config) []ImageChoice {
	cat, m := h.catalogNow(), h.machineNow()
	best := stillEntry(cat, m)
	current := cfg.Defaults.Model
	if cfg.Defaults.ModelSet != nil {
		current = cfg.Defaults.ModelSet.DiffusionModel
	}
	var out []ImageChoice
	for _, e := range imageEntries(cat) {
		c := ImageChoice{ID: e.ID, Name: e.Name, Description: e.Description, Styles: e.Styles, Value: modelValue(e), Fits: fitsMachine(e, m),
			VRAMMB: e.VRAMMB, MinRAMGB: e.MinRAMGB, SizeBytes: e.SizeBytes, Quality: e.Quality,
			Commercial: e.Commercial, License: e.License, CommercialNote: e.CommercialNote, NoAdult: e.NoAdult, Adult: e.Adult}
		if f := h.models.FitHere(e); true {
			c.Fit = &f
		}
		c.Current = current != "" && c.Value == current
		c.Default = best != nil && best.ID == e.ID
		if !c.Fits {
			c.Reason = needsText(e, m)
		}
		c.Steps = cfg.Defaults.Steps
		if e.Preset != nil && e.Preset.Steps > 0 {
			c.Steps = e.Preset.Steps
		}
		if c.Steps <= 0 {
			c.Steps = config.DefaultSteps
		}
		if res := cfg.Defaults.Resolution; res != "" && resPixels(res) > 0 {
			c.SecondsPerPicture = int(pictureSeconds(&e, res, c.Steps) + 0.5)
			c.Measured = e.Timing != nil && e.Timing.Measured
		}
		out = append(out, c)
	}
	return out
}

// imageChoiceByID is the entry a request names with `image_model`, or an error that says what the ids are and why this one cannot be used.
func (h *Handler) imageChoiceByID(id string) (catalogEntry, error) {
	cat, m := h.catalogNow(), h.machineNow()
	for _, e := range cat {
		if e.ID != id {
			continue
		}
		switch {
		case e.Kind != "model" || e.Edit:
			return catalogEntry{}, fmt.Errorf("image_model %q is not a model that draws pictures: the ids are the image_models of the answer", id)
		case !e.Installed:
			return catalogEntry{}, reason.Missing(id, "model", "", fmt.Errorf("image_model %q is not installed on this server", id))
		case awaitsAcceptance(e):
			return catalogEntry{}, fmt.Errorf("image_model %q has a licence that has not been accepted yet", id)
		case !fitsMachine(e, m):
			return catalogEntry{}, fmt.Errorf("image_model %q: %s", id, needsText(e, m))
		}
		return e, nil
	}
	return catalogEntry{}, fmt.Errorf("image_model %q is not in the catalog of this server: the ids are the image_models of the answer", id)
}
