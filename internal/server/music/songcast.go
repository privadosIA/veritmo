package music

// songcast.go: the reference pictures of the cast of a song's videoclip (spec music-videoclip, "The video has a cast with reference pictures"). Each member of the
// treatment's cast has one picture, made from its description with the image model or given by the person; the person looks at them and approves them, and only
// then a video with continuity cast can be made from them (see handleSongProject).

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
)

// maxReferenceBytes is the biggest reference picture a person can upload.
const maxReferenceBytes = 10 << 20

// referencePrompt is what the image model is asked to draw for a member of the cast: the person alone, in a neutral pose on a plain background, as the
// treatment describes them and in its look, so that every shot can redraw them in its own scene.
// what is the text to draw: the person's own (reference_prompt) when they gave one, else the description of the member.
func referencePrompt(t director.Treatment, m director.CastMember, what string) string {
	parts := []string{strings.TrimSpace(what) + ", full body portrait, standing in a neutral pose, looking at the camera, plain light grey background, even soft light"}
	if l := strings.TrimSpace(t.Look.Palette); l != "" {
		parts = append(parts, l)
	}
	if l := strings.TrimSpace(t.Look.Lens); l != "" {
		parts = append(parts, l)
	}
	return strings.Join(parts, ", ")
}

// referenceNegative is what a reference picture must not have.
const referenceNegative = "text, watermark, several people, crowd, busy background, cropped, blurry, deformed"

// castPictureFn makes a picture of a prompt with the model asked for ("" the best of this machine) and gives the id of the model that drew it (the test seam
// of the image model).
func (h *Handler) castPictureFn() func(ctx context.Context, prompt, negative string, seed int64, model string) ([]byte, string, error) {
	if h.castPicture != nil {
		return h.castPicture
	}
	return h.gen.MakePictureWith
}

// castMemberOf finds the member the path names.
func (h *Handler) castMemberOf(w http.ResponseWriter, r *http.Request, s directedSong) (director.Direction, director.CastMember, int, bool) {
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return d, director.CastMember{}, 0, false
	}
	if d.Treatment == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this song has no treatment yet: write it first, its cast is where the references come from")
		return d, director.CastMember{}, 0, false
	}
	m, i, ok := d.Treatment.Member(r.PathValue("name"))
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the cast has no member %q", r.PathValue("name")))
		return d, director.CastMember{}, 0, false
	}
	return d, m, i, true
}

// saveReference writes a member's picture (replacing the one it had), points the cast at it and takes the approval of the cast back.
func saveReference(s directedSong, d *director.Direction, i int, data []byte, ext, source, model string) error {
	dir := filepath.Join(s.dir, director.CastDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	m := &d.Treatment.Cast[i]
	name := director.Slug(m.Name) + ext
	if m.Reference != "" && m.Reference != name {
		_ = os.Remove(filepath.Join(dir, m.Reference))
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		return err
	}
	m.Reference, m.ReferenceSource, m.ReferenceModel = name, source, model
	d.Treatment.CastApproved = false
	return d.Save(s.dir)
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference   {seed?, prompt?, model?}
//
// Draws the reference picture of a cast member with an image model (a new seed each time, so asking again gives another picture) and takes the approval of
// the cast back. prompt is what the person wants drawn instead of the member's description (the look of the treatment, the neutral pose and the plain
// background are still added); it is kept in the member (reference_prompt) and used again when the next draw sends none, and an empty one forgets it. model
// is an id of image_models in GET /api/generation/options ("" the best of this machine); one that cannot draw now is a 422 and nothing changes.
func (h *Handler) handleCastReferenceGenerate(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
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
	d, m, i, ok := h.castMemberOf(w, r, s)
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
	prompt := referencePrompt(*d.Treatment, m, what)
	seed := int64(crc32.ChecksumIEEE([]byte(m.Name))) + time.Now().UnixNano()%1_000_000
	if req.Seed != nil {
		seed = *req.Seed
	}
	data, used, err := h.castPictureFn()(r.Context(), prompt, referenceNegative, seed, strings.TrimSpace(req.Model))
	if err != nil {
		var bad *generation.PictureModelError
		if errors.As(err, &bad) {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "cannot draw with that model: "+bad.Reason)
			return
		}
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "cannot draw the reference picture: "+err.Error())
		return
	}
	d.Treatment.Cast[i].ReferencePrompt = asked
	if err := saveReference(s, &d, i, data, ".png", director.ReferenceGenerated, used); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d)
}

// PUT /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference   (the picture as the body: png, jpeg or webp)
//
// The person's own picture of a cast member, instead of one drawn from the description.
func (h *Handler) handleCastReferenceUpload(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	d, _, i, ok := h.castMemberOf(w, r, s)
	if !ok {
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
	if err := saveReference(s, &d, i, data, ext, director.ReferenceOwn, ""); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d)
}

// GET /api/projects/{id}/songs/{track}/{variant}/chop/cast/{name}/reference
//
// The reference picture of a cast member, to look at it.
func (h *Handler) handleCastReferenceGet(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	_, m, _, ok := h.castMemberOf(w, r, s)
	if !ok {
		return
	}
	if m.Reference == "" || m.Reference != filepath.Base(m.Reference) {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("%s has no reference picture yet", m.Name))
		return
	}
	data, err := os.ReadFile(filepath.Join(s.dir, director.CastDir, m.Reference))
	if err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("%s has no reference picture yet", m.Name))
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/cast/approve
//
// The person approves the reference pictures of the cast as they are now: every member must have one. Any later change of the cast takes the approval back.
func (h *Handler) handleCastApprove(w http.ResponseWriter, r *http.Request) {
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	d, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if d.Treatment == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this song has no treatment yet: write it first")
		return
	}
	d.Treatment.CastApproved = true
	if err := d.Treatment.CastReady(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if err := d.Save(s.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerDirection(w, s, d)
}
