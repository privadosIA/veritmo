package generation

// shotprompt.go: POST /api/import/shot-prompt (openspec change shot-prompt-as-dataset). A timed shot prompt (the text written for the big video services: one
// continuous take with a sequence of lines and acting) is read and cut into clips of the longest length the card holds; what comes back is a dataset, one entry
// for each clip, in the lines the import reads, and the clips for a timeline. Nothing is created: the dataset goes through POST /api/import/preview and /confirm
// like any other, with the picture of the subject in `pictures`.

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/project/config"
	"veritmo/internal/project/importer/shotprompt"
	"veritmo/internal/server/api"
	"veritmo/internal/story"
)

// maxShotPromptBody bounds the request: the text of the prompt.
const maxShotPromptBody = 4 << 20

type shotPromptRequest struct {
	// Text is the prompt: with its headings (Spanish or English), as the JSON form, or free text the assistant puts in the form.
	Text string `json:"text"`
	// SubjectImage is the name the picture of the subject will have in the project (a .png, .jpg or .webp); the picture itself goes in `pictures` of the import's
	// preview and confirmation. Empty draws the first picture from the text.
	SubjectImage string `json:"subject_image"`
	// Offscreen is "model" (the default: the video model says the off-screen lines too) or "separate" (a Chatbox voice says them, mixed over the clip); with
	// "separate" OffscreenVoice names the voice.
	Offscreen      string `json:"offscreen"`
	OffscreenVoice string `json:"offscreen_voice"`
	// Language of the subject's lines ("es" or "en"); empty reads it from the lines.
	Language string `json:"language"`
	// Continuity is how the clips join: "keyframes" (the default: every clip starts from its own picture, the subject redrawn by the editing model, and ends on the
	// first picture of the next) or "chain" (each clip goes on from the last frame of the one before).
	Continuity string `json:"continuity"`
	// Fit "stretch" lengthens a take in which more is said than the video model can say, without touching the words.
	Fit string `json:"fit"`
}

// shotPromptWriter is the assistant that puts a free text in the JSON form: the test seam, else the real one.
func (h *Handler) shotPromptWriter() shotprompt.Writer {
	if h.ShotPromptWriter != nil {
		return h.ShotPromptWriter
	}
	return func(ctx context.Context, text string) (string, error) {
		a, err := assist.ForContext(ctx, "")
		if err != nil {
			return "", err
		}
		return a.ShotPrompt(ctx, text)
	}
}

// POST /api/import/shot-prompt {text, subject_image?, offscreen?, offscreen_voice?, language?, continuity?, fit?}
//
//	-> 200 {"entries": [[id, title, lora_info, full_prompt]], "mode": "video", "clips": [{scene, block, start, end, seconds, frames, lines}], "seconds", "duration",
//	        "blocks", "used_model", "warnings", "blocking"}
//
// With anything in `blocking` (a line longer than a clip) the entries still come, so they can be fixed in the dataset. A text the reader cannot put in the form is a
// 422 with the reason.
func (h *Handler) handleShotPrompt(w http.ResponseWriter, r *http.Request) {
	var req shotPromptRequest
	if !api.DecodeJSONLimited(w, r, &req, maxShotPromptBody) {
		return
	}
	draft, p, usedModel, ok := h.buildShot(w, r, req)
	if !ok {
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{
		"entries": draft.Entries, "mode": "video", "clips": draft.Clips, "seconds": round1(draft.Seconds), "duration": round1(draft.Duration), "blocks": len(p.Blocks),
		"used_model": usedModel, "warnings": nonNil(draft.Warnings), "blocking": nonNil(draft.Blocking),
	})
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// buildShot reads the prompt and makes its dataset; it answers the failure itself and says whether it did not.
func (h *Handler) buildShot(w http.ResponseWriter, r *http.Request, req shotPromptRequest) (story.ShotDraft, *shotprompt.Prompt, bool, bool) {
	if strings.TrimSpace(req.Text) == "" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "text is empty")
		return story.ShotDraft{}, nil, false, false
	}
	if req.SubjectImage != "" && !config.ValidImageName(req.SubjectImage) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("subject_image %q must be the name of a .png, .jpg, .jpeg or .webp file", req.SubjectImage))
		return story.ShotDraft{}, nil, false, false
	}
	switch req.Offscreen {
	case "", "model", "separate":
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `offscreen must be "model" or "separate"`)
		return story.ShotDraft{}, nil, false, false
	}
	if req.Continuity != "" && req.Continuity != story.ContinuityKeyframes && req.Continuity != story.ContinuityChain {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `continuity must be "keyframes" or "chain"`)
		return story.ShotDraft{}, nil, false, false
	}
	if req.Language != "" && req.Language != "es" && req.Language != "en" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `language must be "es" or "en"`)
		return story.ShotDraft{}, nil, false, false
	}
	if req.Fit != "" && req.Fit != story.FitStretch {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `fit must be "stretch"`)
		return story.ShotDraft{}, nil, false, false
	}
	p, usedModel, err := shotprompt.ParseFree(r.Context(), req.Text, h.shotPromptWriter())
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return story.ShotDraft{}, nil, false, false
	}
	// the clips are whole frames of the engine that says the lines, and it has to be ready on this machine
	cfg := &config.Config{Project: "shot", Output: config.Output{Mode: config.ModeVideo}}
	UseAnimationEngine(cfg, config.EngineLTX)
	if err := story.ModelSpeech(cfg); err != nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, err.Error())
		return story.ShotDraft{}, nil, false, false
	}
	if _, err := h.FillEngine(cfg, "shot"); err != nil {
		api.WriteCoded(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Errorf("the video model that says the lines (LTX 2.3) is not ready: %w", err))
		return story.ShotDraft{}, nil, false, false
	}
	opts := story.ShotOptions{Base: *cfg, SubjectImage: req.SubjectImage, Offscreen: req.Offscreen, OffscreenVoice: req.OffscreenVoice, Language: req.Language, Continuity: req.Continuity, Fit: req.Fit}
	var notes []string
	if req.SubjectImage != "" {
		if _, err := h.RetouchEngine(RetouchEngineKontext); err == nil {
			opts.HasRetouch = true
		} else {
			notes = append(notes, err.Error())
		}
	}
	draft, err := story.BuildShot(p, opts)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return story.ShotDraft{}, nil, false, false
	}
	draft.Warnings = append(draft.Warnings, notes...)
	if usedModel {
		draft.Warnings = append(draft.Warnings, "the assistant put the text in the form of a shot prompt: check the times and the lines in the clips below")
	}
	return draft, p, usedModel, true
}
