package workspace

// importfile.go: POST /api/import/file opens a PNG, WebP, video, song or GLB, or a ComfyUI workflow in JSON, and answers what it says about how it was made (change embed-generation-recipe): its recipe
// (the one Veritmo writes in its files, or the graph ComfyUI leaves in its own), the models it names with what this server has of them, the project that
// makes it again and the entry of the dataset it can be used as. It creates nothing: the client confirms the project with /api/import/confirm or sends the
// dataset to /api/import/preview.

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"

	"veritmo/internal/platform/settings"
	recipefile "veritmo/internal/project/recipe"
	"veritmo/internal/project/recipeimport"
	"veritmo/internal/server/api"
)

// maxImportFile is the largest file that is opened: a clip of a few minutes.
const maxImportFile = 512 << 20

// modelLookup says, for a model file by its base name, what this server has of it: the catalog entry that has it, whether it is installed and whether its
// licence needs an acceptance that was not given.
func (h *Handler) modelLookup() recipeimport.Lookup {
	root := filepath.Join(h.host.AssetsRoot(), "models")
	return func(file string) recipeimport.Info {
		for _, e := range h.host.Catalog() {
			for _, f := range e.Files {
				if filepath.Base(f.Name) != file {
					continue
				}
				fi, err := os.Stat(filepath.Join(root, f.Name))
				return recipeimport.Info{Known: true, CatalogID: e.ID, Name: e.Name, Path: f.Name, Present: err == nil && fi.Mode().IsRegular(),
					Licence: e.LicenceID, Accepted: e.LicenceID == "" || settings.LicenceAccepted(e.LicenceID)}
			}
		}
		return recipeimport.Info{}
	}
}

// receiveFile saves the file of the request (the body, or the `file` part of a form) in a temporary one with the extension its content needs.
func receiveFile(w http.ResponseWriter, r *http.Request) (string, bool) {
	// the server gives every handler a body of 1 MiB; a file is much more than that, so the limit is raised here (a MaxBytesReader of its own over the
	// default one would keep the smaller limit and refuse any file over 1 MB)
	api.RaiseBodyLimit(w, r, maxImportFile)
	var src io.Reader = r.Body
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
		mr, err := r.MultipartReader()
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the form cannot be read: "+err.Error())
			return "", false
		}
		found := false
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			if part.FormName() == "file" {
				src, found = part, true
				break
			}
		}
		if !found {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the form has no `file` part")
			return "", false
		}
	}
	tmp, err := os.CreateTemp("", "vt-import-*.bin")
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return "", false
	}
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			api.WriteError(w, http.StatusRequestEntityTooLarge, api.CodeInvalid, "the file is larger than 512 MB, the most Veritmo opens")
		} else { // a connection that dropped, a form cut short: not a matter of size
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the file could not be read: "+err.Error())
		}
		return "", false
	}
	_ = tmp.Close()
	return tmp.Name(), true
}

// POST /api/import/file  (the file as the body, or as the `file` part of a multipart form)
func (h *Handler) handleImportFile(w http.ResponseWriter, r *http.Request) {
	path, ok := receiveFile(w, r)
	if !ok {
		return
	}
	defer os.Remove(path)
	// A video is read by ffprobe, which picks the format by content; the tags are written back only by the program, so the name does not matter here.
	plan, err := recipeimport.Open(r.Context(), h.host.Runner(), path, h.modelLookup(), recipeimport.WithMatcher(h.modelMatcher()))
	switch {
	case errors.Is(err, recipeimport.ErrNoRecipe):
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
	case errors.Is(err, recipefile.ErrNotACarrier), errors.Is(err, recipeimport.ErrNotWorkflow):
		api.WriteError(w, http.StatusUnsupportedMediaType, api.CodeInvalid, err.Error())
	case err != nil:
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
	case r.URL.Query().Get("report") == "export":
		h.writeUntranslated(w, plan)
	default:
		api.WriteJSON(w, http.StatusOK, h.answerWithInstall(plan))
	}
}

// writeUntranslated answers ?report=export: the redacted file of what was not translated, as a download. It holds counts of names the programs define and
// nothing of the file; the server sends it nowhere. A file with nothing left out has none: 404.
func (h *Handler) writeUntranslated(w http.ResponseWriter, plan *recipeimport.Plan) {
	if plan.Untranslated == nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "nothing was left out of this file: there is nothing to save")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="untranslated.json"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(plan.Untranslated.JSON())
}
