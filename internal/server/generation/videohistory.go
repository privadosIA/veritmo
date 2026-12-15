package generation

// videohistory.go: the history of what was made with video, generations and video edits together (GET /api/video/history), one list in one order that
// a screen can page, search and filter without reading two lists and merging them (change paginate-lists-on-server).

import (
	"encoding/json"
	"fmt"
	"net/http"

	"veritmo/internal/platform/store"
	"veritmo/internal/server/api"
	"veritmo/internal/server/workspace"
)

// historyKinds are the values of `kind` of the history of video.
const (
	historyGeneration = "generation"
	historyVideoEdit  = "video_edit"
)

// withKind answers the body a route gives for a record with `kind` added to it, so that the item of the history is what the route of its kind answers.
func withKind(kind string, view any) (json.RawMessage, error) {
	raw, err := json.Marshal(view)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	fields["kind"], _ = json.Marshal(kind)
	return json.Marshal(fields)
}

// GET /api/video/history?kind=&client=&q=&limit=&offset=
//
// The generations and the video edits in one list, newest first (`created_at` is the only sort), each with `kind` (`generation` or `video_edit`) and the
// body of its own route. `kind` keeps one of them, `client` keeps those of the clients named (comma separated) and `q` is searched, without regard to
// case, in the prompt or the instruction each one was made from. X-Total-Count and Link say how many there are and where the other pages are. What the
// server does not show (content for adults on a server that hides it) is left out and not counted.
func (h *Handler) handleVideoHistory(w http.ResponseWriter, r *http.Request) {
	params, clients, ok := workspace.ManagedPageParams(w, r)
	if !ok {
		return
	}
	prefixes := []string{genPrefix, videoPrefix}
	switch kind := r.URL.Query().Get("kind"); kind {
	case "":
	case historyGeneration:
		prefixes = []string{genPrefix}
	case historyVideoEdit:
		prefixes = []string{videoPrefix}
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("kind must be %s or %s", historyGeneration, historyVideoEdit))
		return
	}
	if params.Sort != "" && params.Sort != "created_at" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "sort must be created_at")
		return
	}
	infos, total, err := h.ws.ManagedPageOf(prefixes, clients, r.URL.Query().Get("q"), params)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	out := make([]json.RawMessage, 0, len(infos))
	for _, info := range infos {
		var item json.RawMessage
		switch info.Kind {
		case kindGeneration:
			if v, ok := h.generationOf(info.ID); ok {
				item, err = withKind(historyGeneration, v)
			}
		case kindVideoEdit:
			if v, ok := h.videoEditOf(info.ID); ok {
				item, err = withKind(historyVideoEdit, v)
			}
		}
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		if item != nil {
			out = append(out, item)
		}
	}
	params.Paged = true
	store.WriteListHeaders(w, r, total, params)
	api.WriteJSON(w, http.StatusOK, out)
}
