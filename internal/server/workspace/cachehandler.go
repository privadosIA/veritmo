package workspace

// cachehandler.go: giving back the space of the cache (spec storage). cache/ lives between runs and no run deletes it; `veritmo cache clean` and these
// routes are how it is emptied: all of it, or only what the current definition of the project no longer uses.

import (
	"encoding/json"
	"fmt"
	"net/http"

	"veritmo/internal/platform/store"
	"veritmo/internal/project/config"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/server/api"
)

// cacheCleanOf cleans the cache of a project that is not busy and keeps the new sizes. The scenes the definition has are the ones that are in use.
func (h *Handler) cacheCleanOf(id string, unused bool) pipeline.CacheClean {
	ids := map[string]bool{}
	if raw, err := h.ProjectDefinition(id); err == nil {
		if cfg, err := config.LoadBytes(raw); err == nil {
			ids = pipeline.SceneIDs(cfg.Scenes)
		}
	}
	res := pipeline.CleanCache(h.ProjectDir(id), ids, unused)
	h.keepSizeOf(id)
	h.StorageChanged(id)
	return res
}

type cacheCleanBody struct {
	// Unused removes only what the project's current definition no longer uses (the artifacts of scenes it no longer has); otherwise all of the cache.
	Unused bool `json:"unused"`
	// All confirms POST /api/cache/clean: every project.
	All bool `json:"all"`
}

func decodeCacheClean(w http.ResponseWriter, r *http.Request) (cacheCleanBody, bool) {
	var body cacheCleanBody
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return body, false
		}
	}
	return body, true
}

// POST /api/projects/{id}/cache/clean   {"unused"?: bool}
//
// Empties the cache of one project (the same as `veritmo cache clean --project`): everything in cache/ and tmp/, or with `unused` only the artifacts of
// scenes the project no longer has. Never out/, sources/ or the definition. `409` while the project has a run active or queued.
func (h *Handler) handleProjectCacheClean(w http.ResponseWriter, r *http.Request) {
	id, ok := h.RequireProject(w, r)
	if !ok {
		return
	}
	body, ok := decodeCacheClean(w, r)
	if !ok {
		return
	}
	if runID, busy := h.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return
	}
	res := h.cacheCleanOf(id, body.Unused)
	api.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "files": res.Files, "freed_bytes": res.FreedBytes, "cache_bytes": h.projectCacheBytes(id)})
}

// projectCacheBytes is what the cache of the project takes now.
func (h *Handler) projectCacheBytes(id string) int64 {
	parts, _ := h.projectStorage(id)
	return cacheOf(parts)
}

// POST /api/cache/clean   {"all": true, "unused"?: bool}
//
// The same for every project the server shows (the same as `veritmo cache clean --all`). `all` must be true: a body without it is a `400`, so a cache is
// never emptied by an empty request. A project with a run active or queued is left alone and named in `skipped`.
func (h *Handler) handleCacheClean(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeCacheClean(w, r)
	if !ok {
		return
	}
	if !body.All {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `expected {"all": true}: to clean one project use POST /api/projects/{id}/cache/clean`)
		return
	}
	pf := ProjectFilter{IncludeManaged: true, IncludeAnimations: true}
	pf.HideAdult, pf.OnlyReviewed = h.host.ContentFilter()
	list, _, err := h.projects.List(pf, store.ListParams{})
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	type cleaned struct {
		ID         string `json:"id"`
		Files      int    `json:"files"`
		FreedBytes int64  `json:"freed_bytes"`
	}
	type skipped struct {
		ID     string `json:"id"`
		Reason string `json:"reason"`
	}
	out := struct {
		Files      int       `json:"files"`
		FreedBytes int64     `json:"freed_bytes"`
		Projects   []cleaned `json:"projects"`
		Skipped    []skipped `json:"skipped"`
	}{Projects: []cleaned{}, Skipped: []skipped{}}
	for _, p := range list {
		if runID, busy := h.ProjectBusy(p.ID); busy {
			out.Skipped = append(out.Skipped, skipped{ID: p.ID, Reason: fmt.Sprintf("it has an active or queued run (%s)", runID)})
			continue
		}
		res := h.cacheCleanOf(p.ID, body.Unused)
		if res.Files == 0 {
			continue
		}
		out.Files += res.Files
		out.FreedBytes += res.FreedBytes
		out.Projects = append(out.Projects, cleaned{ID: p.ID, Files: res.Files, FreedBytes: res.FreedBytes})
	}
	api.WriteJSON(w, http.StatusOK, out)
}
