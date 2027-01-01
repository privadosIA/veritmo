package server

// core_folders_api.go: the folders of the models and of the projects, seen and changed from the API (spec folder-choice).

import (
	"errors"
	"net/http"
	"veritmo/internal/capability"

	"veritmo/internal/platform/folders"
	"veritmo/internal/server/api"
)

func (s *Server) registerFolderRoutes() {
	s.handle("GET /api/folders", s.handleFoldersGet)
	s.handle("POST /api/folders/check", s.handleFoldersCheck)
	s.handle("POST /api/folders/change", s.handleFoldersChange)
	s.handle("GET /api/folders/job", s.handleFoldersJob)
	s.handle("POST /api/folders/job/cancel", s.handleFoldersCancel)
	s.handle("POST /api/folders/job/resume", s.handleFoldersResume)
	s.handle("POST /api/folders/revert", s.handleFoldersRevert)
	s.handle("POST /api/folders/restart", s.handleFoldersRestart)
	s.handle("DELETE /api/folders/old", s.handleFoldersDeleteOld)
	s.handle("GET /api/folders/old/job", s.handleFoldersOldJob)
	s.handle("POST /api/folders/old/job/cancel", s.handleFoldersOldCancel)
}

// writeFolderError answers a refusal with the status, the code and what it lists; anything else is a 500.
func writeFolderError(w http.ResponseWriter, err error) {
	var ref *folders.Refusal
	if !errors.As(err, &ref) {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	body := map[string]any{"error": map[string]string{"code": ref.Code, "message": ref.Message, "reason": ref.Reason}}
	if len(ref.Problems) > 0 {
		body["problems"] = ref.Problems
	}
	if len(ref.Warnings) > 0 {
		body["warnings"] = ref.Warnings
	}
	if len(ref.Busy) > 0 {
		body["busy"] = ref.Busy
	}
	api.WriteJSON(w, ref.Status, body)
}

func (s *Server) handleFoldersGet(w http.ResponseWriter, r *http.Request) {
	v, err := s.folders.View(r.Context())
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, v)
}

func (s *Server) handleFoldersCheck(w http.ResponseWriter, r *http.Request) {
	var req folders.CheckRequest
	if !api.DecodeJSONLimited(w, r, &req, 1<<16) {
		return
	}
	if !req.Role.Valid() || req.Dir == "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "role (models or media) and dir are required")
		return
	}
	v, err := s.folders.Check(r.Context(), req)
	if err != nil {
		writeFolderError(w, err)
		return
	}
	out := struct {
		folders.Verdict
		// ModelsSummary is what the models that are in the folder do on this machine; only for the models folder, and absent when it holds none.
		ModelsSummary *capability.Summary `json:"models_summary,omitempty"`
	}{Verdict: v}
	if req.Role == folders.Models {
		if sum := s.modelsSummary(req.Dir); sum != nil && (sum.Total > 0 || sum.Others > 0) {
			out.ModelsSummary = sum
		}
	}
	api.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) handleFoldersChange(w http.ResponseWriter, r *http.Request) {
	var req folders.ChangeRequest
	if !api.DecodeJSONLimited(w, r, &req, 1<<16) {
		return
	}
	if !req.Role.Valid() || req.Dir == "" || (req.Mode != folders.UseThere && req.Mode != folders.Copy) {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "role (models or media), dir and mode (use or copy) are required")
		return
	}
	j, err := s.folders.Change(r.Context(), req)
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, j)
}

func (s *Server) handleFoldersJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.folders.Job(r.Context())
	if err != nil {
		writeFolderError(w, err)
		return
	}
	if j == nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "no folder has been changed")
		return
	}
	api.WriteJSON(w, http.StatusOK, j)
}

func (s *Server) handleFoldersCancel(w http.ResponseWriter, r *http.Request) {
	j, err := s.folders.Cancel(r.Context())
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, j)
}

func (s *Server) handleFoldersResume(w http.ResponseWriter, r *http.Request) {
	j, err := s.folders.Resume(r.Context())
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, j)
}

func (s *Server) handleFoldersRestart(w http.ResponseWriter, r *http.Request) {
	rs, restarting, err := s.folders.Restart(r.Context())
	if err != nil {
		writeFolderError(w, err)
		return
	}
	status := http.StatusOK
	if restarting {
		status = http.StatusAccepted
	}
	api.WriteJSON(w, status, rs)
}

func (s *Server) handleFoldersDeleteOld(w http.ResponseWriter, r *http.Request) {
	var req folders.DeleteOldRequest
	if !api.DecodeJSONLimited(w, r, &req, 1<<16) {
		return
	}
	if !req.Role.Valid() || req.Confirm == "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "role (models or media) and confirm (the old path) are required")
		return
	}
	// what can be refused is refused here; the rest goes on in the background whoever asked, so closing the page does not cut it
	out, err := s.folders.StartDeleteOld(r.Context(), req)
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, out)
}

func (s *Server) handleFoldersOldJob(w http.ResponseWriter, r *http.Request) {
	rm := s.folders.Removal()
	if rm == nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "no old folder has been deleted")
		return
	}
	api.WriteJSON(w, http.StatusOK, rm)
}

func (s *Server) handleFoldersOldCancel(w http.ResponseWriter, r *http.Request) {
	rm, err := s.folders.CancelRemoval()
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, rm)
}

func (s *Server) handleFoldersRevert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role folders.Role `json:"role"`
	}
	if r.ContentLength != 0 && !api.DecodeJSONLimited(w, r, &req, 1<<12) {
		return
	}
	v, err := s.folders.Revert(r.Context(), req.Role)
	if err != nil {
		writeFolderError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, v)
}
