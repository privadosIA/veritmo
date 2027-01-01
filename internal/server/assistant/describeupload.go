package assistant

// describeupload.go: POST /api/describe with the picture itself (multipart), for a screen that has a picture that is in no project. Nothing is kept: the
// file is in a folder of its own while it is read, and the folder goes with the answer, whatever it is. The checks are those of the other form.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/assistant/describe"
	"veritmo/internal/assistant/llm"
	"veritmo/internal/server/api"
)

func (h *Handler) handleDescribeUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, describe.MaxImageBytes+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var big *http.MaxBytesError
		if errors.As(err, &big) {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("the picture is larger than %d MB", describe.MaxImageBytes>>20))
			return
		}
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid form: %v", err))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	use := r.FormValue("for")
	if use != "" && use != describe.ForMotionControl {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("for %q is not %s", use, describe.ForMotionControl))
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the image part is missing")
		return
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if kind, err := describe.KindOf("picture" + ext); err != nil || kind != describe.KindImage {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "image must be a png, jpg, jpeg or webp picture")
		return
	}
	provider := r.FormValue("provider")
	task := describe.TaskOf(describe.KindImage)
	ctx := llm.WithProvider(r.Context(), provider)
	if err := llm.Check(task, provider); err != nil && api.WriteRoutingError(w, err) {
		return
	}
	if id, busy := h.host.AnyBusy(); busy && api.NeedsLocalMemory(ctx, task) {
		api.WriteError(w, http.StatusConflict, api.CodeConflict,
			fmt.Sprintf("run %s is queued or active: the vision model needs several GB of memory, so describing waits until no run is in progress", id))
		return
	}
	res, err := h.describeKept(ctx, file, ext, describe.Options{Model: r.FormValue("model"), For: use})
	if err != nil {
		writeDescribeError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, res)
}

// describeKept reads a picture from a folder of its own, which is gone when it returns.
func (h *Handler) describeKept(ctx context.Context, picture io.Reader, ext string, opts describe.Options) (describe.Result, error) {
	dir, err := os.MkdirTemp("", "describe-*")
	if err != nil {
		return describe.Result{}, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "picture"+ext)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return describe.Result{}, err
	}
	_, err = io.Copy(out, picture)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return describe.Result{}, err
	}
	run := h.DescribeRun
	if run == nil {
		run = defaultDescribeRun
	}
	return run(ctx, path, opts)
}
