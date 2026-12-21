package workspace

// songparts.go writes the parts of a song into the definition of a music project (change add-song-parts, design D3): the extract tracks, the parts mix and the
// names in song_parts, in one edit that is checked as a run would check it. What is written is decided by config.EnsureSongParts; this puts it in the project
// and turns what went wrong into answers.

import (
	"errors"
	"net/http"

	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// partsLaunchError turns an error of the parts functions into the answer to the request.
func partsLaunchError(err error) *LaunchError {
	var pe *config.PartsError
	if errors.As(err, &pe) {
		switch pe.Kind {
		case config.PartsNotFound:
			return &LaunchError{Status: http.StatusNotFound, Code: api.CodeNotFound, Msg: pe.Msg}
		case config.PartsBadRequest:
			return &LaunchError{Status: http.StatusBadRequest, Code: api.CodeInvalid, Msg: pe.Msg}
		case config.PartsConflict:
			return &LaunchError{Status: http.StatusConflict, Code: api.CodeConflict, Msg: pe.Msg}
		}
		return &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: pe.Msg}
	}
	return &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
}

// EnsureSongParts makes sure the project has the parts of the song: the tracks and the mix that are missing are written, and nothing when all is there. It
// answers the plan (what a run has to make) and the definition it replaced, so that a caller whose next step fails can put it back (nil when nothing was
// written); a *LaunchError (404 no such song, 409 an id taken by something that is not a part or parts of another take, 422 a name or a take that cannot be)
// changes nothing.
func (h *Handler) EnsureSongParts(id, song string, parts []string, variant int) (plan *config.PartsPlan, previous []byte, lerr *LaunchError) {
	old, err := h.ProjectDefinition(id)
	if err != nil {
		return nil, nil, internalError(err)
	}
	plan, err = config.EnsureSongParts(old, song, parts, variant)
	if err != nil {
		return nil, nil, partsLaunchError(err)
	}
	if plan.Unchanged {
		return plan, nil, nil
	}
	cfg, err := config.LoadBytes(plan.Definition)
	if err != nil {
		return nil, nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	if err := h.validateInDir(cfg, h.ProjectDir(id)); err != nil {
		return nil, nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	if err := h.SaveProjectDefinition(id, plan.Definition, "song parts"); err != nil {
		return nil, nil, internalError(err)
	}
	return plan, old, nil
}

// EditDefinition applies an edit of the text of the definition (the functions of config that write parts), checks the result as a run would and saves it. It
// answers the definition it replaced, so that a caller whose next step fails can put it back; a *LaunchError changes nothing.
func (h *Handler) EditDefinition(id, reason string, edit func(def []byte) ([]byte, error)) (previous []byte, lerr *LaunchError) {
	old, err := h.ProjectDefinition(id)
	if err != nil {
		return nil, internalError(err)
	}
	out, err := edit(old)
	if err != nil {
		return nil, partsLaunchError(err)
	}
	cfg, err := config.LoadBytes(out)
	if err != nil {
		return nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	if err := h.validateInDir(cfg, h.ProjectDir(id)); err != nil {
		return nil, &LaunchError{Status: http.StatusUnprocessableEntity, Code: api.CodeValidation, Msg: err.Error()}
	}
	if err := h.SaveProjectDefinition(id, out, reason); err != nil {
		return nil, internalError(err)
	}
	return old, nil
}

// RecentRuns are the latest stored runs of a project, newest first.
func (h *Handler) RecentRuns(project string, limit int) ([]Run, error) {
	return h.rm.hist.listRuns(project, limit)
}

// PartsLaunchError turns an error of the functions that write parts into the answer a route gives.
func PartsLaunchError(err error) *LaunchError { return partsLaunchError(err) }
