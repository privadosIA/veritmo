package music

// musicmotion_suggest.go: a scene of a film asked for in the person's words (spec film-looks). It is answered and not saved: the person takes it
// with PUT /film-plan.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/video/motion"
)

// suggestTimeout is the longest the model is waited for: a person is looking at the screen.
const suggestTimeout = 5 * time.Minute

// FilmSuggestRequest is the body of POST /api/music-motion/pieces/{id}/film-plan/scenes/{n}/suggest.
type FilmSuggestRequest struct {
	// Say is what the person wants of the scene, in their words.
	Say      string `json:"say"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// FilmSuggestAnswer is the scene asked for, not saved, what of the sentence the look cannot show, and whether it is a guess.
type FilmSuggestAnswer struct {
	Scene   looks.PlanScene `json:"scene"`
	LeftOut []string        `json:"left_out"`
	// Guessed says the sentence named nothing known and the model proposed the scene.
	Guessed bool `json:"guessed"`
}

// POST /api/music-motion/pieces/{id}/film-plan/scenes/{n}/suggest
func (h *Handler) handleFilmSuggest(w http.ResponseWriter, r *http.Request) {
	_, plan, ok := h.filmFromPath(w, r)
	if !ok {
		return
	}
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil || n < 1 || n > len(plan.Scenes) {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the film has scenes 1 to %d, not %q", len(plan.Scenes), r.PathValue("n")))
		return
	}
	var req FilmSuggestRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	req.Say, req.Model, req.Provider = strings.TrimSpace(req.Say), strings.TrimSpace(req.Model), strings.TrimSpace(req.Provider)
	if req.Say == "" || utf8.RuneCountInString(req.Say) > looks.MaxSay {
		api.Refuse(w, "say what you want of the scene, in up to %d characters", looks.MaxSay)
		return
	}
	if req.Provider != "" {
		if err := llm.Check(settings.TaskMotionGraphics, req.Provider); err != nil && api.WriteRoutingError(w, err) {
			return
		}
	}
	if err := h.checkModel(r.Context(), req.Provider, req.Model); err != nil {
		api.Refuse(w, "%v", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), suggestTimeout)
	defer cancel()
	ctx = motion.WithModel(llm.WithProvider(ctx, req.Provider), req.Model)
	writer, status, msg := h.planner(ctx)
	if writer == nil {
		api.WriteError(w, status, draftErrorCode(status), msg)
		return
	}
	got, err := looks.Suggest(ctx, plan, n-1, req.Say, writerAsker{writer})
	if err != nil {
		api.WriteError(w, http.StatusBadGateway, api.CodeUnavailable, "the model did not give a scene: "+err.Error())
		return
	}
	// a movement of the person is named by its title
	if m, ok := h.movements().Said(req.Say); ok {
		got = got.WithMovement(m.Does(), m.Title)
	}
	api.WriteJSON(w, http.StatusOK, FilmSuggestAnswer{Scene: got.Scene, LeftOut: got.LeftOut, Guessed: got.Guessed})
}
