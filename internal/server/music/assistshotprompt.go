package music

// assistshotprompt.go: POST /api/assist/shot-prompt (openspec change assist-write-shot-prompt). The assistant writes a whole timed shot prompt from an idea, as
// text in the headings format that POST /api/import/shot-prompt reads, so the person reads and edits it before converting it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/server/assistant"
	"veritmo/internal/story"
)

// ShotPromptWriteRequest is the body of POST /api/assist/shot-prompt.
type ShotPromptWriteRequest struct {
	Idea     string `json:"idea"`
	Language string `json:"language,omitempty"`
	// Seconds is the length of the take; 0 lets the model pick the one that fits the idea.
	Seconds  float64          `json:"seconds,omitempty"`
	Examples []assist.Example `json:"examples,omitempty"`
	Model    string           `json:"model,omitempty"`
	Provider string           `json:"provider,omitempty"`
}

// ShotPromptWriteAnswer is the answer: the text and what the reader made of it.
type ShotPromptWriteAnswer struct {
	Text    string  `json:"text"`
	Blocks  int     `json:"blocks"`
	Seconds float64 `json:"seconds"`
	// Model is the model that wrote the text.
	Model    string   `json:"model"`
	Warnings []string `json:"warnings"`
}

// POST /api/assist/shot-prompt {"idea", "language"?, "seconds"?, "examples"?, "model"?, "provider"?} -> ShotPromptWriteAnswer
//
// The text is checked with the reader before it is returned: it parses, its blocks add up to its duration and every line fits a clip. What fails is written
// again once with the reader's errors; a second failure is 422 validation_failed with them. It has the guards of every task of the assistant: routing and
// consent for a remote provider, the wait for a run in progress, the memory rule and the model's refusal.
func (h *Handler) handleAssistShotPrompt(w http.ResponseWriter, r *http.Request) {
	var req ShotPromptWriteRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	bad := func(err error) { api.WriteAssistError(w, err) }
	in := assist.ShotPromptInput{Idea: strings.TrimSpace(req.Idea), Language: req.Language, Seconds: req.Seconds, Check: story.CheckShotText}
	switch {
	case in.Idea == "":
		bad(fmt.Errorf("%w: the idea is empty", assist.ErrInvalidInput))
		return
	case len([]rune(in.Idea)) > assist.MaxShotIdeaLen:
		bad(fmt.Errorf("%w: the idea is longer than %d characters", assist.ErrInvalidInput, assist.MaxShotIdeaLen))
		return
	case in.Language != "" && in.Language != "es" && in.Language != "en":
		bad(fmt.Errorf("%w: language must be \"es\" or \"en\": the reader knows the headings of those two", assist.ErrInvalidInput))
		return
	case in.Seconds != 0 && (in.Seconds < assist.MinShotSeconds || in.Seconds > assist.MaxShotSeconds):
		bad(fmt.Errorf("%w: seconds must be between %d and %d", assist.ErrInvalidInput, assist.MinShotSeconds, assist.MaxShotSeconds))
		return
	}
	if err := assist.ValidateShotExamples(req.Examples); err != nil {
		bad(err)
		return
	}
	ctx, ok := h.assistant.GateTask(w, r, strings.TrimSpace(req.Provider), settings.TaskShotPrompt)
	if !ok {
		return
	}
	ctx = assist.WithExamples(ctx, req.Examples)
	run := h.assistant.AssistShotPromptRun
	if run == nil {
		run = assistant.DefaultAssistShotPrompt
	}
	got, err := run(ctx, in, req.Model)
	if errors.Is(err, assist.ErrShotPromptInvalid) {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if err != nil {
		api.WriteAssistError(w, err)
		return
	}
	ans := ShotPromptWriteAnswer{Text: got.Text, Blocks: got.Blocks, Seconds: got.Seconds, Model: got.Model, Warnings: append([]string{}, got.Warnings...)}
	if in.Seconds > 0 && got.Seconds != in.Seconds {
		ans.Warnings = append(ans.Warnings, fmt.Sprintf("%g seconds were asked and the text lasts %g: check the times before converting it", in.Seconds, got.Seconds))
	}
	api.WriteJSON(w, http.StatusOK, ans)
}
