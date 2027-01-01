package music

// musicmotion_gesturepreviews.go: the short silent picture of any movement of the figure, in a look: those the person keeps and those of the house
// (add-written-gestures D7). One is drawn the first time it is asked for and kept in the cache of the program; what names it is the page it is drawn
// from, so that a change of the kit or of the movement draws it again.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/paths"
	"veritmo/internal/server/api"
	"veritmo/internal/video/motion"
)

// gesturePreviews are the pictures kept and the turn to draw one: one at a time, so that a screen full of them does not take the machine.
type gesturePreviews struct {
	turn chan struct{}
}

func previewsDir() string {
	if dir := paths.Cache(); dir != "" {
		return filepath.Join(dir, "gesture-previews")
	}
	return filepath.Join(os.TempDir(), "veritmo-gesture-previews")
}

// GET /api/music-motion/looks/{name}/gestures/{gesture}/preview
func (h *Handler) handleHousePreview(w http.ResponseWriter, r *http.Request) {
	look, gesture := r.PathValue("name"), r.PathValue("gesture")
	if looks.Kits[look].Script == "" {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("there is no look %q: the looks are %s", look, lookNames()))
		return
	}
	page, _, there, err := looks.GesturePage(look, gesture)
	switch {
	case !there:
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("there is no movement %q", gesture))
	case err != nil:
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
	default:
		h.servePreview(w, r, "house-"+gesture+"-"+look, page)
	}
}

// GET /api/music-motion/gestures/kept/{id}/preview?look=miniature
func (h *Handler) handleKeptPreview(w http.ResponseWriter, r *http.Request) {
	m, ok := h.keptFromPath(w, r)
	if !ok {
		return
	}
	look := r.URL.Query().Get("look")
	if look == "" {
		look = looks.Miniature
	}
	if looks.Kits[look].Script == "" {
		api.Refuse(w, "there is no look %q: the looks are %s", look, lookNames())
		return
	}
	page, err := looks.MovePage(look, m.Move(), float64(m.Motion.Frames())/gestures.MotionFPS)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.servePreview(w, r, keptPreview(m.ID)+look, page)
}

// keptPreview is how the files of the pictures of a kept movement start.
func keptPreview(id string) string { return "kept-" + id + "-" }

// forgetPreviews drops the pictures whose files start so.
func forgetPreviews(start string) {
	old, _ := filepath.Glob(filepath.Join(previewsDir(), start+"*.mp4"))
	for _, file := range old {
		_ = os.Remove(file)
	}
}

// servePreview answers the picture of a page, drawing it when it is not kept.
func (h *Handler) servePreview(w http.ResponseWriter, r *http.Request, name string, page motion.Page) {
	raw, err := json.Marshal([]any{page.HTML, page.Width, page.Height, page.Duration, gesturePicture})
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	sum := sha256.Sum256(raw)
	file := filepath.Join(previewsDir(), name+"-"+hex.EncodeToString(sum[:8])+".mp4")
	if _, err := os.Stat(file); err != nil {
		if code, status, err := h.drawPreview(r.Context(), name, file, page); err != nil {
			api.WriteError(w, status, code, err.Error())
			return
		}
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "no-cache") // the same address shows another picture when the kit changes: it is asked whether it did
	http.ServeFile(w, r, file)
}

// drawPreview draws a page into a file of the cache, waiting its turn.
func (h *Handler) drawPreview(ctx context.Context, name, file string, page motion.Page) (string, int, error) {
	select {
	case h.previews.turn <- struct{}{}:
		defer func() { <-h.previews.turn }()
	case <-ctx.Done():
		return api.CodeUnavailable, http.StatusServiceUnavailable, ctx.Err()
	}
	if _, err := os.Stat(file); err == nil { // drawn while this one waited
		return "", 0, nil
	}
	draw := h.gesturePicture
	if draw == nil {
		browser, err := h.ws.MotionBrowserFor()
		if err != nil {
			return api.CodeUnavailable, http.StatusServiceUnavailable, fmt.Errorf("there is no Chrome or Chromium to draw the movement: %w", err)
		}
		draw = func(ctx context.Context, p motion.Page, out string) error {
			return drawMovement(ctx, browser.Path, p, out)
		}
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return api.CodeInternal, http.StatusInternalServerError, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), "drawing-*.mp4")
	if err != nil {
		return api.CodeInternal, http.StatusInternalServerError, err
	}
	_ = tmp.Close()
	defer os.Remove(tmp.Name())
	if err := draw(ctx, page, tmp.Name()); err != nil {
		return api.CodeInternal, http.StatusInternalServerError, fmt.Errorf("the movement could not be drawn: %w", err)
	}
	forgetPreviews(name + "-") // what it showed before
	if err := os.Rename(tmp.Name(), file); err != nil {
		return api.CodeInternal, http.StatusInternalServerError, err
	}
	return "", 0, nil
}
