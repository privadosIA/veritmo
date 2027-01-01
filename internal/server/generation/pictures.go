package generation

// pictures.go draws a picture from a text alone, with the model the client chooses and with no project of its own to ask for (spec image-edit-api): it is an
// image edit that has no picture to start from, so it is followed, listed, relabelled and deleted as one.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// maxPictureSide is the longest side a picture asked for may have: a size beyond it is a mistake, not a picture any card here can draw.
const maxPictureSide = 8192

// POST /api/pictures
func (h *Handler) handlePictureCreate(w http.ResponseWriter, r *http.Request) {
	var req imageEditRequest
	if !api.DecodeJSONLimited(w, r, &req, 1<<20) {
		return
	}
	req.Prompt = strings.TrimSpace(req.Prompt)
	switch {
	case req.Prompt == "":
		api.Refuse(w, "the prompt is blank: say what to draw")
		return
	case len(req.Prompt) > 2000 || len(req.NegativePrompt) > 2000:
		api.Refuse(w, "the prompt is longer than 2000 characters")
		return
	case req.Strength != nil:
		api.Refuse(w, "a picture drawn from a text takes no strength: there is no picture to start from")
		return
	case (req.Width == 0) != (req.Height == 0):
		api.Refuse(w, "width and height go together: send both or neither")
		return
	case req.Width < 0 || req.Height < 0 || req.Width > maxPictureSide || req.Height > maxPictureSide:
		api.Refuse(w, "the size must be between 1 and %d pixels on each side", maxPictureSide)
		return
	case req.Seed != nil && *req.Seed < 0:
		api.Refuse(w, "the seed must be 0 or more")
		return
	}
	if h.host.RefuseAdultConfig(w, req.Adult) {
		return
	}
	client, ok := requestClient(w, req.Client)
	if !ok {
		return
	}
	req.Client = &client
	cat := h.catalogNow()
	m := h.machineNow()
	models := buildImageModels(cat, m)
	adultRequest := req.Adult != nil && *req.Adult
	model, ok := pickImageModel(w, &req.Model, adultRequest, cat, models)
	if !ok {
		return
	}
	if !model.TextToImage {
		api.Refuse(w, "model %s cannot draw a picture from a text alone", model.ID)
		return
	}
	if req.NegativePrompt != "" && !model.NegativePrompt {
		api.Refuse(w, "model %s does not take a negative prompt", model.ID)
		return
	}
	if req.Variants == 0 {
		req.Variants = 1
	}
	if req.Variants < 1 || req.Variants > model.MaxVariants {
		api.Refuse(w, "variants %d is outside what model %s makes: from 1 to %d", req.Variants, model.ID, model.MaxVariants)
		return
	}
	defaults, _, err := pictureModelDefaults(cat, m, model.ID)
	if err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, err.Error())
		return
	}
	var entry catalogEntry
	for _, e := range cat {
		if e.ID == model.ID {
			entry = e
		}
	}
	id := newManagedID(editPrefix)
	cfg := planPicture(id, &req, *model, entry, m, defaults)
	adult := entry.Adult // a picture made with a model for adults is labelled so, whatever the request says
	if req.Adult != nil {
		adult = adult || *req.Adult
	}
	cfg.Adult = &adult
	cfg.Client = client
	yml, err := scenesYAML(cfg)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	body, _ := json.Marshal(req)
	info := &managedInfo{ID: id, Kind: kindImageEdit, CreatedAt: time.Now().UTC(), Request: body}
	rec, lerr := h.ws.CreateManaged(info, yml, nil, "", "")
	if lerr != nil {
		if lerr.Reason != "" {
			api.WriteJSON(w, lerr.Status, api.APIError{Error: api.APIErrorBody{Code: lerr.Code, Message: lerr.Msg, Reason: lerr.Reason, Values: lerr.Values}})
			return
		}
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, h.imageEditViewOf(info, &rec))
}

// pictureResolution is the size a picture is drawn at: the one asked for rounded to the multiple the model needs (16 for the editing models, 64 for the
// others) and brought down to the pixels the card can draw with it; the model's own (a square) when none is asked.
func pictureResolution(width, height int, base string, instruction bool, entry catalogEntry, m planMachine) string {
	if width <= 0 || height <= 0 {
		return base
	}
	multiple := 64
	if instruction {
		multiple = 16
	}
	round := func(v int) int {
		n := (v + multiple/2) / multiple * multiple
		if n < multiple {
			n = multiple
		}
		return n
	}
	res := fmt.Sprintf("%dx%d", round(width), round(height))
	if mp := maxPicturePixels(&entry, m); mp > 0 {
		res = fitRes(res, mp)
	}
	return res
}

// planPicture turns a request into the project of a picture drawn from a text: one scene with the prompt and no picture to start from, with the model's
// settings of pictureModelDefaults. It writes the size and the seed really used into the request.
func planPicture(id string, req *imageEditRequest, model imageModelView, entry catalogEntry, m planMachine, defaults config.Defaults) *config.Config {
	defaults.FPS = 30
	defaults.Resolution = pictureResolution(req.Width, req.Height, defaults.Resolution, model.Kind == editKindInstruction, entry, m)
	if w, h, ok := parseRes(defaults.Resolution); ok {
		req.Width, req.Height = w, h
	}
	scene := config.Scene{ID: "imagen_1", Speed: 1, Prompt: req.Prompt, Seed: req.Seed}
	variants := req.Variants
	scene.Variants = &variants
	if model.NegativePrompt {
		scene.NegativePrompt = strings.TrimSpace(req.NegativePrompt)
	}
	return &config.Config{
		Project:  id,
		Output:   config.Output{Mode: config.ModeImages},
		Defaults: defaults,
		Scenes:   []config.Scene{scene},
	}
}
