package music

// musicmotion_looks.go: pieces made in a look (spec film-looks). A look draws the whole film: the script of such a piece has one piece for each
// scene and no parts, and what each shows is in the plan of the film, which can be read and edited.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/video/motion"
)

// CatalogLook is a look as the catalog lists it, with where its picture is.
type CatalogLook struct {
	looks.Info
	// TotalSecondsPerSecond is how long the whole film takes for each second of song (hearing, planning, writing and drawing); SecondsPerSecond is
	// the drawing alone. Both corrected with what this machine has taken.
	TotalSecondsPerSecond float64 `json:"total_seconds_per_second"`
	VerticalTimes
	Still string `json:"still"`
}

// VerticalTimes is what a look takes for a vertical film of 1080x1920: the drawing alone and the whole film, as seconds_per_second and
// total_seconds_per_second are for a wide one of 1280x720.
type VerticalTimes struct {
	VerticalSecondsPerSecond      float64 `json:"vertical_seconds_per_second"`
	VerticalTotalSecondsPerSecond float64 `json:"vertical_total_seconds_per_second"`
}

func (h *Handler) verticalTimes(look string) VerticalTimes {
	return VerticalTimes{VerticalSecondsPerSecond: musicmotion.VerticalSecondsPerSecond(h.ws.Store(), look), VerticalTotalSecondsPerSecond: musicmotion.VerticalTotalSecondsPerSecond(h.ws.Store(), look)}
}

func (h *Handler) catalogLooks() []CatalogLook {
	out := []CatalogLook{}
	for _, i := range looks.Infos() {
		i.SecondsPerSecond = musicmotion.DrawSecondsPerSecond(h.ws.Store(), i.Name)
		out = append(out, CatalogLook{Info: i, TotalSecondsPerSecond: musicmotion.TotalSecondsPerSecond(h.ws.Store(), i.Name), VerticalTimes: h.verticalTimes(i.Name), Still: "/api/music-motion/looks/" + i.Name + "/still"})
	}
	return out
}

// GET /api/music-motion/looks/{name}/still
func (h *Handler) handleLookStill(w http.ResponseWriter, r *http.Request) {
	b, ok := looks.Still(r.PathValue("name"))
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("there is no look %q", r.PathValue("name")))
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(b)
}

func lookNames() string {
	var out []string
	for _, i := range looks.Infos() {
		out = append(out, i.Name)
	}
	return strings.Join(out, ", ")
}

// GET /api/music-motion/looks/{name}
func (h *Handler) handleLook(w http.ResponseWriter, r *http.Request) {
	detail, ok := looks.DetailOf(r.PathValue("name"))
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("there is no look %q: the looks are %s", r.PathValue("name"), lookNames()))
		return
	}
	detail.SecondsPerSecond = musicmotion.DrawSecondsPerSecond(h.ws.Store(), detail.Name)
	api.WriteJSON(w, http.StatusOK, LookDetail{Detail: detail, TotalSecondsPerSecond: musicmotion.TotalSecondsPerSecond(h.ws.Store(), detail.Name), VerticalTimes: h.verticalTimes(detail.Name), Still: "/api/music-motion/looks/" + detail.Name + "/still"})
}

// LookDetail is what GET /api/music-motion/looks/{name} answers.
type LookDetail struct {
	looks.Detail
	TotalSecondsPerSecond float64 `json:"total_seconds_per_second"`
	VerticalTimes
	Still string `json:"still"`
}

// checkLook refuses a look there is not, or a size its kit is not laid out for.
func checkLook(w http.ResponseWriter, look string, width, height int) bool {
	if _, ok := looks.InfoOf(look); !ok {
		api.Refuse(w, "there is no look %q: the looks are %s", look, lookNames())
		return false
	}
	if width*9 != height*16 && width*16 != height*9 {
		api.Refuse(w, "a look is drawn at 16:9 (1280x720, 1920x1080) or at 9:16 (1080x1920, 720x1280), and %dx%d is neither", width, height)
		return false
	}
	return true
}

// filmOf makes the film of a piece by the fixed rule: the plan and the script that follows it. A model plans it again when the film is asked
// for.
func filmOf(info *pieceInfo, m songmap.Map) (looks.Plan, musicmotion.Script, error) {
	plan, _, err := looks.MakePlan(context.Background(), planInput(info, m), nil)
	if err != nil {
		return looks.Plan{}, musicmotion.Script{}, err
	}
	// a new film writes its large word behind the figure; a plan made again keeps what the old one said (KeepLetter)
	plan.Lettering = &looks.Lettering{Big: "behind"}
	return plan, musicmotion.LookScript(info.Look, plan, m), nil
}

// planInput is what the film of a piece is planned from.
func planInput(info *pieceInfo, m songmap.Map) looks.PlanInput {
	return looks.PlanInput{Look: info.Look, Title: info.Title, BPM: m.BPM, Scenes: looks.FilmScenes(m), Unsung: looks.Unsung(m),
		Prompt: info.Prompt, World: info.World, Device: info.Device, Hook: info.Hook}
}

// unsungNote tells of the written lines the film leaves out because the song does not sing them.
func unsungNote(lines []string) string {
	switch len(lines) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("a written line is not heard in the song and is left out of the film: %q", lines[0])
	}
	shown := lines[:min(5, len(lines))]
	note := fmt.Sprintf("%d written lines are not heard in the song and are left out of the film: \"%s\"", len(lines), strings.Join(shown, "\", \""))
	if len(lines) > len(shown) {
		note += " and others (the film plan lists them all)"
	}
	return note
}

// notForFilms answers 422 to what a piece in a look cannot take: its script is its film plan, and its look draws the whole frame.
func (h *Handler) notForFilms(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if info, ok := h.readPiece(r.PathValue("id")); ok && info.Look != "" {
			api.Refuse(w, "this piece is made in a look (%s): it has no script of parts, video track, backgrounds, layers, 3D pieces, review of parts nor scenes to write; what its scenes show is changed in its film plan", info.Look)
			return
		}
		next(w, r)
	}
}

// LookRequest is the body of PUT /api/music-motion/pieces/{id}/look.
type LookRequest struct {
	// Look is the look to make the piece in; empty takes the look off and the piece is made of parts again.
	Look string `json:"look"`
}

// LookAnswer is the piece after its look changed and what that asks of the person.
type LookAnswer struct {
	PieceView
	Note string `json:"note,omitempty"`
}

// PUT /api/music-motion/pieces/{id}/look
func (h *Handler) handleMusicMotionSetLook(w http.ResponseWriter, r *http.Request) {
	info, ok := h.pieceFromPath(w, r)
	if !ok || h.refuseIfRendering(w, info) {
		return
	}
	var req LookRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if req.Look == info.Look {
		api.WriteJSON(w, http.StatusOK, LookAnswer{PieceView: h.pieceViewOf(info, true)})
		return
	}
	m, okMap := h.pieceMap(info.ID)
	st, okDesign := musicmotion.LoadDesignAt(h.place(info.ID))
	if !okMap || !okDesign {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its song map or its design")
		return
	}
	note := ""
	if req.Look != "" {
		if !checkLook(w, req.Look, info.Width, info.Height) {
			return
		}
		if old, has := musicmotion.LoadScriptAt(h.place(info.ID)); has && old.Look == "" {
			if len(old.Video) > 0 || len(old.Layers) > 0 || slices.ContainsFunc(old.Pieces, func(p musicmotion.Piece) bool { return p.Blender != nil }) {
				api.Refuse(w, "a look draws the whole frame: take the video track, the layers and the 3D pieces off the script first")
				return
			}
		}
		info.Look = req.Look
		plan, script, err := filmOf(info, m)
		if err != nil {
			api.Refuse(w, "%v", err)
			return
		}
		if err := musicmotion.SaveFilmPlan(h.place(info.ID), plan); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		if err := musicmotion.SaveScriptAt(h.place(info.ID), script); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		info.ScriptSource, info.ScriptEdited = "rule", false
		note = "the film has a new plan, by the fixed rule: draw it in this look with POST /pieces/{id}/film; a video there was stays until then"
	} else {
		info.Look = ""
		script, notes, err := h.fixedScriptFor(info, m, st.Design)
		if err != nil {
			api.Refuse(w, "%v", err)
			return
		}
		if err := musicmotion.SaveScriptAt(h.place(info.ID), script); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		info.ScriptSource, info.ScriptEdited = "fallback", false
		note = strings.Join(notes, "; ")
	}
	if err := h.writePiece(info); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, LookAnswer{PieceView: h.pieceViewOf(info, true), Note: note})
}

// FilmPlanAnswer is the plan of a film.
type FilmPlanAnswer struct {
	FilmPlan looks.Plan `json:"film_plan"`
	// Planning says the model is planning the film now (POST /film-plan); Error that the last such request failed, and the plan is the one there was.
	Planning bool   `json:"planning,omitempty"`
	Error    string `json:"error,omitempty"`
}

func (h *Handler) filmPlanAnswer(id string, plan looks.Plan) FilmPlanAnswer {
	out := FilmPlanAnswer{FilmPlan: plan}
	out.Planning, out.Error = h.planning.state(id)
	return out
}

func (h *Handler) filmFromPath(w http.ResponseWriter, r *http.Request) (*pieceInfo, looks.Plan, bool) {
	info, ok := h.pieceFromPath(w, r)
	if !ok {
		return nil, looks.Plan{}, false
	}
	plan, has := musicmotion.LoadFilmPlan(h.place(info.ID))
	if info.Look == "" || !has {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("piece %q is not made in a look: it has no film plan", info.ID))
		return nil, looks.Plan{}, false
	}
	return info, plan, true
}

// GET /api/music-motion/pieces/{id}/film-plan
func (h *Handler) handleFilmPlanGet(w http.ResponseWriter, r *http.Request) {
	info, plan, ok := h.filmFromPath(w, r)
	if !ok {
		return
	}
	api.WriteJSON(w, http.StatusOK, h.filmPlanAnswer(info.ID, plan))
}

// PUT /api/music-motion/pieces/{id}/film-plan: the person changes what the scenes show; when they are and what is sung in them is the song's.
func (h *Handler) handleFilmPlanPut(w http.ResponseWriter, r *http.Request) {
	info, plan, ok := h.filmFromPath(w, r)
	if !ok || h.refuseIfRendering(w, info) {
		return
	}
	var next looks.Plan
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&next); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	next, ok = takenPlan(w, plan, next, h.movements().Find)
	if !ok {
		return
	}
	if err := musicmotion.SaveFilmPlan(h.place(info.ID), next); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, h.filmPlanAnswer(info.ID, next))
}

// takenPlan is the plan a screen sends, over the one there is: the song and what the server says of it stay as they are, a scene that changed is
// the person's, and one that cannot be drawn is refused with why. The takes of the person's movements are the server's: those the plan had, and
// those kept for the scenes that name another; what the screen sends of them is not read.
func takenPlan(w http.ResponseWriter, plan, next looks.Plan, find func(string) (looks.Move, bool)) (looks.Plan, bool) {
	if len(next.Scenes) != len(plan.Scenes) {
		api.Refuse(w, "the film has %d scenes, as the song is cut: the plan sent has %d", len(plan.Scenes), len(next.Scenes))
		return next, false
	}
	if next.Lettering != nil && *next.Lettering == (looks.Lettering{}) {
		next.Lettering = nil
	}
	for i := range next.Scenes {
		next.Scenes[i].FilmScene, next.Scenes[i].By = plan.Scenes[i].FilmScene, plan.Scenes[i].By
		looks.Tidy(&next.Scenes[i], plan.Scenes[i])
		if musicmotion.PlanFingerprint(next.Scenes[i]) != musicmotion.PlanFingerprint(plan.Scenes[i]) {
			next.Scenes[i].By = looks.ByPerson
		}
	}
	next.Version, next.Look = plan.Version, plan.Look
	next.Unsung = plan.Unsung
	next.CarryMoves(find, plan)
	if problems := next.Check(); len(problems) > 0 {
		api.Refuse(w, "the plan cannot be drawn: %s", strings.Join(problems, "; "))
		return next, false
	}
	return next, true
}

// FilmPreviewRequest is the body of POST /api/music-motion/pieces/{id}/film-plan/preview.
type FilmPreviewRequest struct {
	// Plan is the film plan as it would be saved; without it, the one saved.
	Plan *looks.Plan `json:"plan,omitempty"`
	// T is the second of the song to draw.
	T float64 `json:"t"`
}

// POST /api/music-motion/pieces/{id}/film-plan/preview: the picture of one second of the film with a plan that is not saved, so that a choice is
// seen without drawing the film.
func (h *Handler) handleFilmPlanPreview(w http.ResponseWriter, r *http.Request) {
	info, plan, ok := h.filmFromPath(w, r)
	if !ok {
		return
	}
	var req FilmPreviewRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	if req.Plan != nil {
		if plan, ok = takenPlan(w, plan, *req.Plan, h.movements().Find); !ok {
			return
		}
	}
	h.writeFilmFrame(w, r, info, plan, req.T)
}

// planningState is the films a model is planning, and why the last request of each failed.
type planningState struct {
	mu     sync.Mutex
	doing  map[string]bool
	failed map[string]string
}

func (p *planningState) set(id string, doing bool, failed string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.doing == nil {
		p.doing, p.failed = map[string]bool{}, map[string]string{}
	}
	p.doing[id], p.failed[id] = doing, failed
}

func (p *planningState) state(id string) (bool, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.doing[id], p.failed[id]
}

// FilmPlanRequest is the body of POST /api/music-motion/pieces/{id}/film-plan.
type FilmPlanRequest struct {
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
	// All plans also the scenes the person changed; without it they stay as they are and the rest is planned to fit them.
	All bool `json:"all,omitempty"`
}

// POST /api/music-motion/pieces/{id}/film-plan: the model plans the film again, in the background; the answer of GET says when it is done.
func (h *Handler) handleFilmPlanPost(w http.ResponseWriter, r *http.Request) {
	info, plan, ok := h.filmFromPath(w, r)
	if !ok || h.refuseIfRendering(w, info) {
		return
	}
	var req FilmPlanRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	req.Model, req.Provider = strings.TrimSpace(req.Model), strings.TrimSpace(req.Provider)
	if req.Provider != "" {
		if err := llm.Check(settings.TaskMotionGraphics, req.Provider); err != nil && api.WriteRoutingError(w, err) {
			return
		}
	}
	if err := h.checkModel(r.Context(), req.Provider, req.Model); err != nil {
		api.Refuse(w, "%v", err)
		return
	}
	writer, status, msg := h.planner(motion.WithModel(llm.WithProvider(r.Context(), req.Provider), req.Model))
	if writer == nil {
		api.WriteError(w, status, draftErrorCode(status), msg)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), draftTimeout)
	if !h.proposals.start(info.ID, cancel) {
		cancel()
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "a proposal or the film of this piece is still being made: wait for it")
		return
	}
	h.planning.set(info.ID, true, "")
	h.drafts.wg.Add(1)
	go func() {
		defer h.drafts.wg.Done()
		failed := ""
		if err := h.planFilm(ctx, writer, info, plan, req.All); err != nil {
			failed = "the model did not plan the film: " + err.Error()
		}
		h.planning.set(info.ID, false, failed) // before the piece is free: a request that comes in between must not be left as done
		h.proposals.end(info.ID)
	}()
	api.WriteJSON(w, http.StatusAccepted, h.filmPlanAnswer(info.ID, plan))
}

// movements are the movements the person keeps.
func (h *Handler) movements() gestures.Store { return gestures.NewStore(h.ws.Store()) }
