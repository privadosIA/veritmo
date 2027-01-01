package server

// core_install.go: the installation of the folder the server runs in, for the uninstall screens of the dashboard (spec dashboard-uninstall): what is
// installed in groups, the plan of a removal and the removal. The engine is internal/setup (the same one `veritmo setup` uses).

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/platform/edition"
	"veritmo/internal/server/api"
	srvmodels "veritmo/internal/server/models"
	"veritmo/internal/setup"
)

// installDir is the folder of the install this server runs in: the one its start script moved to, where install-record.json is.
func (s *Server) installDir() string {
	if s.assetsRoot != "" {
		return s.assetsRoot
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

// modelName is the name the catalog gives to the model of an item key ("model/sd-1-5/" -> "Stable Diffusion 1.5"), "" when it is not in the catalog.
func modelName(key string) string {
	id := strings.Trim(strings.TrimPrefix(key, "model/"), "/")
	for _, e := range catalog {
		if e.ID == id {
			return e.Name
		}
	}
	return ""
}

// foundBudget is how long the list of what was already in the folder of models may take: a network folder that does not answer must not hang the page.
const foundBudget = 3 * time.Second

// SetupCatalog gives the setup the part of the model catalog it reads (the setup does not import the server).
func SetupCatalog() []setup.Model {
	var out []setup.Model
	for _, e := range Catalog() {
		m := setup.Model{ID: e.ID, Name: e.Name, NameEN: e.NameEN, Kind: e.Kind, Commercial: e.Commercial, VRAMMB: e.VRAMMB, MinRAMGB: e.MinRAMGB, MinRAMAdvised: e.MinRAMAdvised, SizeBytes: e.SizeBytes, Licence: e.Licence, RequiresToken: e.RequiresToken}
		// the folder the server looks in for this kind of model (models/music, models/video…): the files go there, not all in models/
		if k, ok := srvmodels.FindKind(e.Kind); ok {
			m.Dest = filepath.ToSlash(k.Dir)
		}
		for _, f := range e.Files {
			mf := setup.ModelFile{Name: f.Name, URL: f.URL, Convert: f.Convert, Size: f.Size, SHA256: f.SHA256}
			if len(e.Files) == 1 && f.Convert == "" && mf.Size == 0 {
				mf.Size = e.SizeBytes // a model of one file: the catalog's size is the file's
			}
			m.Files = append(m.Files, mf)
		}
		out = append(out, m)
	}
	return out
}

// modelsInUse is the folder of models the server reads: the one chosen, or models/ of the install.
func (s *Server) modelsInUse() string {
	if s.cfg.ModelsDir != "" {
		return s.cfg.ModelsDir
	}
	return filepath.Join(s.installDir(), "models")
}

type installAnswer struct {
	setup.Installed
	// Found is what the folder of models in use has that this install did not put there (models of another install, copied by hand): listed apart, never in
	// Groups, never in TotalBytes, and never deleted by an uninstall.
	Found   *setup.FoundModels `json:"found,omitempty"`
	Version string             `json:"version,omitempty"`
	Server  struct {
		PID int `json:"pid"`
	} `json:"server"`
}

// GET /api/install
func (s *Server) handleInstallGet(w http.ResponseWriter, r *http.Request) {
	var out installAnswer
	out.Installed = setup.InspectInstall(s.installDir(), modelName)
	out.Found = setup.InspectFound(s.modelsInUse(), SetupCatalog(), setup.OwnedModels(s.installDir()), foundBudget)
	out.Version, out.Server.PID = edition.Version, os.Getpid()
	api.WriteJSON(w, http.StatusOK, out)
}

// uninstallStatus is the HTTP status of each refusal of the plan.
func writeUninstallError(w http.ResponseWriter, err error) {
	var ue setup.UninstallError
	if !errors.As(err, &ue) {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	switch ue.Code {
	case setup.CodeInvalid, setup.CodeConfirmRequired:
		api.WriteError(w, http.StatusBadRequest, ue.Code, ue.Msg)
	default: // no-record, unsupported, nothing-to-remove
		api.WriteError(w, http.StatusConflict, ue.Code, ue.Msg)
	}
}

func readUninstallRequest(w http.ResponseWriter, r *http.Request) (setup.UninstallRequest, bool) {
	var req setup.UninstallRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the request is not valid JSON: "+err.Error())
		return req, false
	}
	return req, true
}

// POST /api/install/uninstall/plan: what a removal would do; it writes nothing.
func (s *Server) handleUninstallPlan(w http.ResponseWriter, r *http.Request) {
	req, ok := readUninstallRequest(w, r)
	if !ok {
		return
	}
	plan, err := setup.PlanUninstall(s.installDir(), req)
	if err != nil {
		writeUninstallError(w, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, plan)
}

// POST /api/install/uninstall: the removal of the plan the person confirmed. Models only are removed here (200); anything that touches a program, or
// everything, is left to a helper that starts apart and removes once this server has stopped (202), because a process cannot delete itself.
func (s *Server) handleUninstall(w http.ResponseWriter, r *http.Request) {
	req, ok := readUninstallRequest(w, r)
	if !ok {
		return
	}
	if req.PlanID == "" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "plan_id is required: ask for the plan first")
		return
	}
	if req.WithData && !setup.ConfirmOK(req.ConfirmText) {
		api.WriteError(w, http.StatusBadRequest, setup.CodeConfirmRequired, "deleting the data needs confirm_text: \"delete my data\" (or \"borrar mis datos\")")
		return
	}
	dir := s.installDir()
	busyNow, activeIn := s.workspace.AnyBusy, setup.ActiveIn
	if s.installSeams.busy != nil {
		busyNow = s.installSeams.busy
	}
	if s.installSeams.activeIn != nil {
		activeIn = s.installSeams.activeIn
	}
	if what, busy := busyNow(); busy {
		api.WriteError(w, http.StatusConflict, "busy", "a run is going on ("+what+"): wait for it or cancel it first")
		return
	}
	if a, active := activeIn(dir); active {
		api.WriteError(w, http.StatusConflict, "busy", "veritmo setup is installing in this folder (pid "+strconv.Itoa(a.PID)+"): cancel it first")
		return
	}
	plan, err := setup.PlanUninstall(dir, req)
	if err != nil {
		writeUninstallError(w, err)
		return
	}
	if plan.PlanID != req.PlanID {
		api.WriteJSON(w, http.StatusConflict, map[string]any{"error": api.APIErrorBody{Code: setup.CodePlanChanged, Message: "what the folder holds is not what the plan said: confirm the new plan"}, "plan": plan})
		return
	}
	if plan.StopsServer {
		if s.cfg.Stop == nil {
			api.WriteError(w, http.StatusConflict, "unsupported", "this server was not started by `veritmo serve`, so it cannot stop itself to be removed: run `veritmo setup` in this folder")
			return
		}
		file, err := s.startUninstall(setup.UninstallJob{Dir: dir, Request: req, ServerPID: os.Getpid(), ListenAddr: s.cfg.Addr})
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		api.WriteJSON(w, http.StatusAccepted, map[string]any{"state": "scheduled", "result_file": file})
		go func() { // after the answer is out
			time.Sleep(500 * time.Millisecond)
			s.cfg.Stop()
		}()
		return
	}
	res, err := setup.ExecuteUninstall(r.Context(), dir, plan, false)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	s.workspace.DropAvailability()
	s.music.BumpEngines()
	api.WriteJSON(w, http.StatusOK, map[string]any{"state": "done", "removed_files": res.RemovedFiles, "freed_bytes": res.FreedBytes, "kept": res.Kept})
}

// handleUninstallResult is GET /api/install/uninstall/result. This server never has it: after a removal that stops the server the helper that removes
// answers on the same address, so a page that stayed open can say it is done. Here it is always 404, so that the result of an earlier removal is never
// taken for the one that was just asked.
func (s *Server) handleUninstallResult(w http.ResponseWriter, _ *http.Request) {
	api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "no removal has ended: only the helper of a removal that stopped this server answers here")
}
