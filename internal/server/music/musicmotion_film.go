package music

// musicmotion_film.go: the plan of the film of a piece in a look and what its pages are drawn from. A model plans; the scenes are written from
// the plan by the fixed rule, when they are drawn.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"

	"veritmo/internal/assistant/llm"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/video/motion"
)

// filmFor makes the film of a piece in a look: what its pages are drawn from.
func (h *Handler) filmFor(ctx context.Context, info *pieceInfo) (*musicmotion.Film, error) {
	m, ok := h.pieceMap(info.ID)
	plan, has := musicmotion.LoadFilmPlan(h.place(info.ID))
	if !ok || !has {
		return nil, errors.New("the piece has lost its song map or its film plan")
	}
	b, err := h.ws.MotionBrowserFor()
	if err != nil {
		return nil, fmt.Errorf("there is no Chrome or Chromium to draw the film: %w", err)
	}
	return musicmotion.FilmOf(ctx, b.Path, info.Look, m, plan, info.Height > info.Width)
}

// planner is the model that plans a film, taken from ctx (provider and model); else the status and the reason there is none: 503 with no
// assistant, 409 while a run holds the memory the model needs.
func (h *Handler) planner(ctx context.Context) (motion.Writer, int, string) {
	if err := llm.Check(settings.TaskMotionGraphics, llm.ProviderFrom(ctx)); err != nil {
		return nil, http.StatusServiceUnavailable, "there is no assistant to plan the film: " + err.Error()
	}
	newWriter := h.host.MotionWriter()
	if newWriter == nil {
		newWriter = motion.NewWriter
	}
	writer, _, err := newWriter(ctx)
	if err != nil {
		return nil, http.StatusServiceUnavailable, "there is no assistant to plan the film: " + err.Error()
	}
	if id, busy := h.ws.AnyBusy(); busy && api.NeedsLocalMemory(ctx, settings.TaskMotionGraphics) {
		return nil, http.StatusConflict, fmt.Sprintf("run %s is queued or active: the model needs several GB of memory, so the plan waits until no run is in progress", id)
	}
	return writer, 0, ""
}

// The context a local model is asked for to plan: at least planContext, in steps of planContextStep. A card of 8 GB holds qwen3:8b with 8192
// (6.3 GB, measured), and Ollama's own default there, 4096, does not hold the answer of a song of two minutes.
const (
	planContext     = 8192
	planContextStep = 4096
)

// planRoom is the context a question of the plan needs: its text (a token for three letters, rounded up) and the longest answer asked.
func planRoom(system, user string, maxTokens int) int {
	need := (len(system)+len(user))/3 + maxTokens + 256
	return max(planContext, (need+planContextStep-1)/planContextStep*planContextStep)
}

// writerAsker asks the model the question of the plan.
type writerAsker struct{ w motion.Writer }

func (a writerAsker) Ask(ctx context.Context, system, user string, maxTokens int) (string, error) {
	return a.w.Write(motion.WithContextTokens(ctx, planRoom(system, user, maxTokens)), system, user, maxTokens)
}

// byRuleOnly says whether no model has planned the film: every scene is the rule's, or the person's, which a plan leaves as they are.
func byRuleOnly(p looks.Plan) bool {
	return !slices.ContainsFunc(p.Scenes, func(s looks.PlanScene) bool { return s.By == looks.ByModel })
}

// planFilm has the model plan the film and keeps it, unless the song was cut otherwise meanwhile. The scenes the person changed stay as they
// are and are told to the model, so that the rest fits them; with all, they are planned again too.
func (h *Handler) planFilm(ctx context.Context, writer motion.Writer, info *pieceInfo, old looks.Plan, all bool) error {
	m, ok := h.pieceMap(info.ID)
	if !ok {
		return errors.New("the piece has lost its song map")
	}
	in := planInput(info, m)
	if !all {
		in.Fixed = personScenes(old)
	}
	plan, _, err := looks.MakePlan(ctx, in, writerAsker{writer})
	if err != nil {
		return err
	}
	if len(plan.Scenes) != len(old.Scenes) {
		return errors.New("the song is cut otherwise now")
	}
	// what the person changed while the model was thinking stays too, and how the letter looks is theirs whatever is planned again
	plan.KeepLetter(old)
	before := []looks.Plan{old}
	if now, has := musicmotion.LoadFilmPlan(h.place(info.ID)); has && len(now.Scenes) == len(plan.Scenes) {
		plan.KeepLetter(now)
		if !all {
			for i, s := range personScenes(now) {
				plan.Scenes[i] = s
			}
		}
		before = []looks.Plan{now, old}
	}
	plan.CarryMoves(h.movements().Find, before...)
	return musicmotion.SaveFilmPlan(h.place(info.ID), plan)
}

// personScenes are the scenes of a plan the person changed, by their number.
func personScenes(p looks.Plan) map[int]looks.PlanScene {
	out := map[int]looks.PlanScene{}
	for i, s := range p.Scenes {
		if s.By == looks.ByPerson {
			out[i] = s
		}
	}
	return out
}

// writeFilmFrame answers the PNG of second t of a film with a plan.
func (h *Handler) writeFilmFrame(w http.ResponseWriter, r *http.Request, info *pieceInfo, plan looks.Plan, t float64) {
	i := slices.IndexFunc(plan.Scenes, func(s looks.PlanScene) bool { return t >= s.Start && t < s.End })
	if math.IsNaN(t) || i < 0 {
		api.Refuse(w, "t=%g is outside the film (0 to %g)", t, plan.Scenes[len(plan.Scenes)-1].End)
		return
	}
	m, ok := h.pieceMap(info.ID)
	if !ok {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its song map")
		return
	}
	b, err := h.ws.MotionBrowserFor()
	if err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "there is no Chrome or Chromium to draw the frame: "+err.Error())
		return
	}
	film, err := musicmotion.FilmOf(r.Context(), b.Path, info.Look, m, plan, info.Height > info.Width)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	page, err := looks.ScenePage(info.Look, film.Song, film.Codes, i, film.History)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	page.Width, page.Height = info.Width, info.Height
	looks.Extend(&page)
	s, err := motion.Open(r.Context(), b.Path, page, motion.Limits{})
	if err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, err.Error())
		return
	}
	defer s.Close()
	png, err := s.Frame(r.Context(), t-film.Song.Scenes[i].Start)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
