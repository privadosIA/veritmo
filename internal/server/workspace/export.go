package workspace

// export.go downloads a project: as a dataset in the format `orchestrator
// import` reads, or as a package with its scenes.yaml and sources (see
// specs/project-management).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	recipefile "veritmo/internal/project/recipe"

	"veritmo/internal/project/importer"
	"veritmo/internal/server/api"
)

// GET /api/projects/{id}/export?format=dataset|zip&lang=es|en (lang: the language of the recipe inside the zip)
func (h *Handler) handleProjectExport(w http.ResponseWriter, r *http.Request) {
	id, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "dataset"
	}
	switch format {
	case "dataset":
		cfg, err := h.ProjectConfig(id)
		if err != nil {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
			return
		}
		ds, err := importer.ExportDataset(cfg)
		if err != nil {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
			return
		}
		if _, err := os.Stat(filepath.Join(h.ProjectDir(id), importer.StoryDir, importer.StoryFile)); err == nil {
			ds.Notes = append(ds.Notes, "the story of the film (treatment, beats, cast and its pictures, voices, prompts, score) is not carried by the dataset format: it travels in the project package")
		}
		notes, _ := json.Marshal(ds.Notes)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".dataset.json"))
		w.Header().Set("X-Export-Notes", url.QueryEscape(string(notes)))
		w.Header().Set("X-Export-Count", fmt.Sprint(ds.Exported))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(ds.JSON)
	case "zip":
		// Written to a temporary file first, not to memory: a failure must not leave a half-written download, and a
		// project with big sources must not need that much memory.
		tmp, err := os.CreateTemp("", "project-export-*.zip")
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		defer func() { tmp.Close(); os.Remove(tmp.Name()) }()
		if err := h.MaterializeProject(id); err != nil { // the package is made from the folder
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		var filter importer.SourceFilter
		switch strip := r.URL.Query().Get("strip"); strip {
		case "":
		case "true", "all": // the sources go without the recipe they carry (the pictures a person made with Veritmo and brought back as sources)
			filter = func(path string) (string, func(), error) {
				cp, isMedia, err := h.strippedCopy(r.Context(), path, strip == "all")
				if errors.Is(err, recipefile.ErrNotACarrier) { // a file named like a picture that is not one carries nothing
					return path, nil, nil
				}
				if err != nil {
					return "", nil, err
				}
				if !isMedia {
					return path, nil, nil
				}
				return cp, func() { _ = os.Remove(cp) }, nil
			}
		default:
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "strip must be true or all")
			return
		}
		if err := writeProjectPackage(h.host.Catalog(), tmp, h.ProjectDir(id), h.host.AssetsRoot(), r.URL.Query().Get("lang"), filter); err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		size, err := tmp.Seek(0, io.SeekEnd)
		if err == nil {
			_, err = tmp.Seek(0, io.SeekStart)
		}
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", id+".zip"))
		w.Header().Set("Content-Length", fmt.Sprint(size))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, tmp)
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("format must be dataset or zip, got %q", format))
	}
}
