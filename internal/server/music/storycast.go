package music

// storycast.go: the cast of a story and its costumes (design D4). Each member has a reference picture (drawn from the description or the person's own) and each
// costume a picture: the member's reference redrawn in the clothes, with the member's own seed. The person looks at them and approves them together; the
// film is made from them.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"veritmo/internal/music/director"
	"veritmo/internal/server/api"
	"veritmo/internal/server/generation"
	"veritmo/internal/story"
)

// storyMemberOf finds the member the path names in the story's treatment; it answers the error itself.
func storyMemberOf(w http.ResponseWriter, r *http.Request, st story.State) (director.CastMember, int, bool) {
	if st.Treatment == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this story has no treatment yet: write it first, its cast is where the references come from")
		return director.CastMember{}, 0, false
	}
	m, i, ok := st.Treatment.Member(r.PathValue("name"))
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the cast has no member %q", r.PathValue("name")))
		return m, 0, false
	}
	return m, i, true
}

// saveStoryReference writes a member's picture (replacing the one it had), points the cast at it, takes the approval of the cast back and forgets the pictures of
// the member's costumes (they were drawn from the old picture).
func saveStoryReference(c storyCtx, st *story.State, i int, data []byte, ext, source, model string) error {
	dir := filepath.Join(c.dir, director.CastDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m := &st.Treatment.Cast[i]
	name := director.Slug(m.Name) + ext
	if m.Reference != "" && m.Reference != name {
		_ = os.Remove(filepath.Join(dir, m.Reference))
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		return err
	}
	m.Reference, m.ReferenceSource, m.ReferenceModel = name, source, model
	st.Treatment.CastApproved = false
	for k := range st.Treatment.Costumes {
		if strings.EqualFold(st.Treatment.Costumes[k].Member, m.Name) {
			st.Treatment.Costumes[k].Reference, st.Treatment.Costumes[k].ReferenceSource = "", ""
		}
	}
	return st.Save(c.dir)
}

// POST /api/projects/{id}/story/cast/{name}/reference   {seed?, prompt?, model?}
//
// Draws the reference picture of a cast member with an image model (a new seed each time) and takes the approval of the cast back; see the videoclip's
// POST .../chop/cast/{name}/reference, which this is the same as.
func (h *Handler) handleStoryReferenceGenerate(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	var req struct {
		Seed   *int64  `json:"seed"`
		Prompt *string `json:"prompt"`
		Model  string  `json:"model"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return
		}
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	m, i, ok := storyMemberOf(w, r, st)
	if !ok {
		return
	}
	asked := strings.TrimSpace(m.ReferencePrompt)
	if req.Prompt != nil {
		asked = strings.TrimSpace(*req.Prompt)
	}
	what := asked
	if what == "" {
		what = strings.TrimSpace(m.Description)
	}
	if what == "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("%s has no description to draw and no text was sent", m.Name))
		return
	}
	seed := int64(crc32.ChecksumIEEE([]byte(m.Name))) + time.Now().UnixNano()%1_000_000
	if req.Seed != nil {
		seed = *req.Seed
	}
	data, used, err := h.castPictureFn()(r.Context(), referencePrompt(st.Treatment.Treatment, m, what), referenceNegative, seed, strings.TrimSpace(req.Model))
	if err != nil {
		var bad *generation.PictureModelError
		if errors.As(err, &bad) {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "cannot draw with that model: "+bad.Reason)
			return
		}
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "cannot draw the reference picture: "+err.Error())
		return
	}
	unlock := c.lock()
	defer unlock()
	if st, ok = h.loadStory(w, c); !ok {
		return
	}
	st.Treatment.Cast[i].ReferencePrompt = asked
	if err := saveStoryReference(c, &st, i, data, ".png", director.ReferenceGenerated, used); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// PUT /api/projects/{id}/story/cast/{name}/reference   (the picture as the body: png, jpeg or webp)
func (h *Handler) handleStoryReferenceUpload(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if _, _, ok := storyMemberOf(w, r, st); !ok {
		return
	}
	api.RaiseBodyLimit(w, r, maxReferenceBytes+1)
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReferenceBytes))
	if err != nil {
		api.WriteError(w, http.StatusRequestEntityTooLarge, api.CodeInvalid, fmt.Sprintf("the picture is bigger than %d MB or could not be read", maxReferenceBytes>>20))
		return
	}
	ext := ""
	switch http.DetectContentType(data) {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	default:
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the reference must be a png, jpeg or webp picture")
		return
	}
	unlock := c.lock()
	defer unlock()
	if st, ok = h.loadStory(w, c); !ok {
		return
	}
	_, i, _ := st.Treatment.Member(r.PathValue("name"))
	if err := saveStoryReference(c, &st, i, data, ext, director.ReferenceOwn, ""); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// GET /api/projects/{id}/story/cast/{name}/reference: the picture, to look at it.
func (h *Handler) handleStoryReferenceGet(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	m, _, ok := storyMemberOf(w, r, st)
	if !ok {
		return
	}
	writePicture(w, filepath.Join(c.dir, director.CastDir), m.Reference, m.Name+" has no reference picture yet")
}

// writePicture sends a picture of a folder by its bare file name.
func writePicture(w http.ResponseWriter, dir, name, none string) {
	if name == "" || name != filepath.Base(name) {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, none)
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, none)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

// storyRedrawFn is what redraws a reference picture for a costume.
func (h *Handler) storyRedrawFn() story.Redraw {
	if h.storyRedraw != nil {
		return func(ctx context.Context, ref []byte, instruction string, seed int64) ([]byte, error) {
			return h.storyRedraw(ctx, ref, instruction, seed, "")
		}
	}
	return func(ctx context.Context, ref []byte, instruction string, seed int64) ([]byte, error) {
		return h.gen.RedrawPicture(ctx, ref, instruction, seed, "")
	}
}

// POST /api/projects/{id}/story/costumes
//
// Makes the picture of each costume of the treatment: the member's reference redrawn in the clothes with the editing model, with the member's own seed (so the
// face stays theirs). A picture already made is reused, one whose member's picture or clothes changed is made again. It takes the approval of the cast back
// when it makes any: the person looks at the costumes with the cast and approves them together. The members who have no reference yet are in `warnings`.
func (h *Handler) handleStoryCostumes(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	work, locked := lockStoryWork(w, c.dir, "costumes")
	if !locked {
		return
	}
	defer directingNow.Delete(c.dir)
	_ = work
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil || !st.Treatment.Approved {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the treatment is not approved yet: the costumes are part of it")
		return
	}
	if len(st.Treatment.Costumes) == 0 {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the treatment has no costumes: every member wears what the cast says")
		return
	}
	redraw := h.storyRedrawFn()
	rep, err := story.MakeCostumes(r.Context(), c.dir, st.Treatment, redraw)
	if saveErr := st.Save(c.dir); saveErr != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, saveErr.Error())
		return
	}
	if err != nil {
		var bad *generation.PictureModelError
		status := http.StatusServiceUnavailable
		if errors.As(err, &bad) {
			status = http.StatusUnprocessableEntity
		}
		api.WriteError(w, status, api.CodeUnavailable, err.Error())
		return
	}
	v := h.storyViewOf(c, st)
	v.Warnings = append(v.Warnings, rep.Skipped...)
	api.WriteJSON(w, http.StatusOK, v)
}

// GET /api/projects/{id}/story/costumes/{file}: the picture of a costume, to look at it.
func (h *Handler) handleStoryCostumeGet(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	writePicture(w, filepath.Join(c.dir, story.CostumeDir), r.PathValue("file"), "no such costume picture")
}

// POST /api/projects/{id}/story/cast/approve
//
// The person approves the pictures of the cast and of its costumes as they are now: every member must have a reference and every costume a picture. Any later
// change of the cast or the costumes takes the approval back.
func (h *Handler) handleStoryCastApprove(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this story has no treatment yet: write it first")
		return
	}
	st.Treatment.CastApproved = true
	if err := st.Treatment.CostumesReady(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}
