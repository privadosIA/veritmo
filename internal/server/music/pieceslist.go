package music

// pieceslist.go: the list of the pieces in pages and the edit of their details (spec music-motion, "The pieces can be paged and their details
// edited").

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/platform/store"
	"veritmo/internal/server/api"
)

// piecesListSpec says what the list of pieces can be sorted and searched by.
var piecesListSpec = store.ListSpec{
	Sortable:   map[string]string{"created_at": "created_at", "title": "title"},
	Searchable: []string{"title", "song_title"},
	Default:    "-created_at",
	Tie:        "id",
}

// pieceFilter narrows the list of pieces: the client that made them and the song they were made from (the music project, its track and the
// version of the track, counted from 0 as everywhere in the API). A field left empty (Variant nil) filters nothing.
type pieceFilter struct {
	Client  string
	Project string
	TrackID string
	Variant *int
	// Look keeps the pieces made in that look, in any with "any" or in none with "none"; empty keeps all.
	Look string
	// States keeps the pieces in any of these states; empty keeps all (the counts leave it out).
	States []string
}

// scopes are the conditions of a list of pieces: what the content mode shows and the filters. withState leaves the state out for the counts, which
// count every state under the other filters.
func (f pieceFilter) scopes(showAdult, withState bool) []func(*gorm.DB) *gorm.DB {
	var scopes []func(*gorm.DB) *gorm.DB
	if !showAdult {
		// a server that does not show content for adults leaves the pieces marked for them out, and counts without them
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where("doc NOT LIKE ?", `%"adult":true%`) })
	}
	for column, want := range map[string]string{"client": f.Client, "project": f.Project, "track_id": f.TrackID} {
		if want != "" {
			scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where(column+" = ?", want) })
		}
	}
	// the look is in the document of the piece, where a text of the person's cannot read as this: its quotes are escaped
	switch f.Look {
	case "":
	case anyLook:
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where("doc LIKE ?", `%"look":"%`) })
	case noLook:
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where("doc NOT LIKE ?", `%"look":"%`) })
	default:
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where("doc LIKE ?", `%"look":"`+f.Look+`"%`) })
	}
	if f.Variant != nil {
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where("variant = ?", *f.Variant) })
	}
	if withState && len(f.States) > 0 {
		scopes = append(scopes, func(db *gorm.DB) *gorm.DB { return db.Where("state IN ?", f.States) })
	}
	return scopes
}

// anyLook asks for the pieces made in a look, whichever; noLook for those made in none, which are edited by parts.
const (
	anyLook = "any"
	noLook  = "none"
)

// list reads a page of pieces, newest first unless the parameters say another order, and how many match in all.
func (p pieceStore) list(params store.ListParams, f pieceFilter, showAdult bool) ([]pieceInfo, int64, error) {
	rows, total, err := store.NewRepo[pieceRow](p.st, "id").List(params, piecesListSpec, f.scopes(showAdult, true)...)
	if err != nil {
		return nil, 0, err
	}
	out := make([]pieceInfo, 0, len(rows))
	for _, r := range rows {
		info := r.Doc.V
		info.State = r.State
		out = append(out, info)
	}
	return out, total, nil
}

// PieceCounts is how many pieces there are in each state under some filters (GET /api/music-motion/pieces/counts).
type PieceCounts struct {
	Draft   int64 `json:"draft"`
	Queued  int64 `json:"queued"`
	Running int64 `json:"running"`
	Done    int64 `json:"done"`
	Failed  int64 `json:"failed"`
	Total   int64 `json:"total"`
}

// counts says how many pieces there are in each state under the filters of the list except the state. A piece whose state was never kept is a draft.
func (p pieceStore) counts(q string, f pieceFilter, showAdult bool) (PieceCounts, error) {
	db := p.st.DB.Model(&pieceRow{})
	for _, scope := range f.scopes(showAdult, false) {
		db = scope(db)
	}
	db = store.Filter(db, store.ListParams{Q: q}, piecesListSpec)
	var rows []struct {
		State string
		N     int64
	}
	if err := db.Select("state, COUNT(*) AS n").Group("state").Scan(&rows).Error; err != nil {
		return PieceCounts{}, err
	}
	var c PieceCounts
	for _, r := range rows {
		switch r.State {
		case pieceQueued:
			c.Queued += r.N
		case pieceRunning:
			c.Running += r.N
		case pieceDone:
			c.Done += r.N
		case pieceFailed:
			c.Failed += r.N
		default:
			c.Draft += r.N
		}
		c.Total += r.N
	}
	return c, nil
}

// GET /api/music-motion/pieces/counts?client=&project=&track_id=&variant=&look=&q=
//
// How many pieces there are in each state, under the filters of the list except `state`, `sort`, `limit` and `offset` (they are not read), for the
// chips of a screen that pages the list.
func (h *Handler) handleMusicMotionCounts(w http.ResponseWriter, r *http.Request) {
	filter, err := pieceFilterOf(r)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	counts, err := h.pieces().counts(r.URL.Query().Get("q"), filter, h.host.ShowsAdult())
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, counts)
}

// pieceFilterOf reads the filters of the list from the query: client, project, track_id, variant and state. variant is a whole number from 0 and
// only means something with the song's other fields, so it is read apart; a value that is not one is an error to say.
func pieceFilterOf(r *http.Request) (pieceFilter, error) {
	q := r.URL.Query()
	f := pieceFilter{Client: q.Get("client"), Project: q.Get("project"), TrackID: q.Get("track_id")}
	if raw := q.Get("variant"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return f, fmt.Errorf("variant must be a whole number from 0 (the version of the song), not %q", raw)
		}
		f.Variant = &v
	}
	if raw := q.Get("state"); raw != "" {
		for _, name := range strings.Split(raw, ",") {
			name = strings.TrimSpace(name)
			if !slices.Contains(pieceStates, name) {
				return f, fmt.Errorf("state %q is not one of %s (comma separated for several)", name, strings.Join(pieceStates, ", "))
			}
			if !slices.Contains(f.States, name) {
				f.States = append(f.States, name)
			}
		}
	}
	if raw := q.Get("look"); raw != "" {
		if _, ok := looks.InfoOf(raw); raw != anyLook && raw != noLook && !ok {
			return f, fmt.Errorf("look %q is not one of %s, %q for every look or %q for the pieces with no look", raw, lookNames(), anyLook, noLook)
		}
		f.Look = raw
	}
	return f, nil
}

// GET /api/music-motion/pieces?client=&project=&track_id=&variant=&look=&state=&q=&sort=&limit=&offset=
//
// The pieces, newest first. project, track_id and variant keep only the pieces made from that song (the videoclips of a song). With limit, offset, sort or q it is a page (X-Total-Count and Link say where the others are); without them it
// answers every piece as it always did.
func (h *Handler) handleMusicMotionList(w http.ResponseWriter, r *http.Request) {
	params, err := store.ParseList(r, piecesListSpec)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	filter, err := pieceFilterOf(r)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	out := []PieceView{}
	if !params.Paged {
		infos, _, lerr := h.pieces().list(store.ListParams{}, filter, h.host.ShowsAdult())
		if lerr != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, lerr.Error())
			return
		}
		for i := range infos {
			out = append(out, h.pieceViewOf(&infos[i], false))
		}
		sortPieces(out) // the order of always: newest first, a later id first on the same second
		api.WriteJSON(w, http.StatusOK, out)
		return
	}
	infos, total, lerr := h.pieces().list(params, filter, h.host.ShowsAdult())
	if lerr != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, lerr.Error())
		return
	}
	for i := range infos {
		out = append(out, h.pieceViewOf(&infos[i], false))
	}
	store.WriteListHeaders(w, r, total, params)
	api.WriteJSON(w, http.StatusOK, out)
}

// PiecePatch is the body of PATCH /api/music-motion/pieces/{id}: every field is optional. The handler reads the body as a map, to name a
// field that cannot be changed this way, and this type says what the fields are.
type PiecePatch struct {
	Title  *string `json:"title,omitempty"`
	Client *string `json:"client,omitempty"`
	Prompt *string `json:"prompt,omitempty"`
	World  *string `json:"world,omitempty"`
	Device *string `json:"device,omitempty"`
	Hook   *string `json:"hook,omitempty"`
}

// patchableFields are the details of a piece that PATCH changes.
var patchableFields = []string{"title", "client", "prompt", "world", "device", "hook"}

const maxTitle = 200

// PATCH /api/music-motion/pieces/{id} {title?, client?, prompt?, world?, device?, hook?}
func (h *Handler) handleMusicMotionPatch(w http.ResponseWriter, r *http.Request) {
	info, ok := h.pieceFromPath(w, r)
	if !ok {
		return
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	for k := range body {
		if !slices.Contains(patchableFields, k) {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("%q cannot be changed this way: use one of %s", k, strings.Join(patchableFields, ", ")))
			return
		}
	}
	if h.refuseIfProposing(w, info) {
		return
	}
	text := func(key string) (string, bool, bool) { // value, sent, valid
		raw, sent := body[key]
		if !sent {
			return "", false, true
		}
		var v *string
		if err := json.Unmarshal(raw, &v); err != nil {
			api.Refuse(w, "%s must be text", key)
			return "", true, false
		}
		if v == nil {
			return "", true, true
		}
		return *v, true, true
	}
	var updated pieceInfo = *info
	if v, sent, valid := text("title"); !valid {
		return
	} else if sent {
		v = strings.TrimSpace(v)
		if n := len([]rune(v)); n == 0 || n > maxTitle {
			api.Refuse(w, "the title must have from 1 to %d characters", maxTitle)
			return
		}
		updated.Title = v
	}
	if raw, sent := body["client"]; sent {
		var c *string
		if err := json.Unmarshal(raw, &c); err != nil {
			api.Refuse(w, "client must be text")
			return
		}
		client, okc := requestClient(w, c)
		if !okc {
			return
		}
		updated.Client = client
	}
	if v, sent, valid := text("prompt"); !valid {
		return
	} else if sent {
		if n := len([]rune(v)); n > musicmotion.MaxPrompt {
			api.Refuse(w, "the prompt has %d characters: at most %d", n, musicmotion.MaxPrompt)
			return
		}
		updated.Prompt = strings.TrimSpace(v)
	}
	if v, sent, valid := text("device"); !valid {
		return
	} else if sent {
		if v != "" && !slices.Contains(assist.PlanDevices, v) {
			api.Refuse(w, "device %q is not one of %s", v, strings.Join(assist.PlanDevices, ", "))
			return
		}
		updated.Device = v
	}
	for _, key := range []string{"world", "hook"} {
		v, sent, valid := text(key)
		if !valid {
			return
		}
		if sent {
			if len([]rune(v)) > assist.MaxPlanLine {
				api.Refuse(w, "world and hook are one line each: at most %d characters", assist.MaxPlanLine)
				return
			}
			if key == "world" {
				updated.World = clipLine(v)
			} else {
				updated.Hook = clipLine(v)
			}
		}
	}
	// the project of the piece (it has one from its first render) keeps the label too, because the shared listings read it there
	if updated.Client != info.Client && h.ws.ProjectExists(info.ID) {
		label := updated.Client
		if lerr := h.ws.SetProjectClient(info.ID, &label); lerr != nil {
			api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
			return
		}
	}
	if err := h.writePiece(&updated); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, h.pieceViewOf(&updated, true))
}
