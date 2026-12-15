package music

// songs_own.go adds a song the person already has to a music project: POST /api/projects/{id}/songs/own. The song is a track of the project (`own_song`), so it
// lives in scenes.yaml, a run copies it as it is and every route that takes a song of a project finds it as {track}/0 (change add-own-song).

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// ReasonRightsConfirmationRequired is the reason of the 400 an own song gets when the request does not say the person has the rights.
const ReasonRightsConfirmationRequired = "rights_confirmation_required"

// maxOwnSongLyrics is the longest lyrics an own song takes (the same limit a track has elsewhere).
const maxOwnSongLyrics = 20000

type ownSongRequest struct {
	Source        string `json:"source"`
	Title         string `json:"title"`
	Lyrics        string `json:"lyrics"`
	Instrumental  bool   `json:"instrumental"`
	VocalLanguage string `json:"vocal_language"`
	TrackID       string `json:"track_id"`
	// RightsConfirmed is read as it came: only the JSON value true confirms (a text "true", a 1 or a missing field do not).
	RightsConfirmed any `json:"rights_confirmed"`
	// Client is the label of the client that sends the request; it is kept with the confirmation.
	Client string `json:"client"`
}

// OwnSongAnswer is what the route answers (202): the song is `{track_id}/{variant}` when the run ends.
type OwnSongAnswer struct {
	TrackID string `json:"track_id"`
	Variant int    `json:"variant"`
	RunID   string `json:"run_id"`
}

// POST /api/projects/{id}/songs/own {source, title, lyrics?, instrumental?, vocal_language?, track_id?, rights_confirmed, client?}
func (h *Handler) handleSongOwn(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	var req ownSongRequest
	if !api.DecodeJSONLimited(w, r, &req, api.MaxConfigBody) {
		return
	}
	if confirmed, _ := req.RightsConfirmed.(bool); !confirmed {
		api.WriteJSON(w, http.StatusBadRequest, api.APIError{Error: api.APIErrorBody{Code: api.CodeInvalid, Reason: ReasonRightsConfirmationRequired,
			Message: "send rights_confirmed: true after the person said that the song and its lyrics are theirs, or that they may use them. The server never confirms it for anyone."}})
		return
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("project %q is not a music project", id))
		return
	}
	if msg := ownSongSourceProblem(h.ws.SourcesDir(id), req.Source); msg != "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, msg)
		return
	}
	if len(req.Title) > 200 || len(req.Lyrics) > maxOwnSongLyrics || len(req.VocalLanguage) > 16 {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the title (200 characters), the lyrics (20000) or the language is too long")
		return
	}
	if runID, busy := h.ws.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return
	}
	track := strings.TrimSpace(req.TrackID)
	switch {
	case track == "":
		track = ownTrackID(req.Title, req.Source, cfg)
	case !config.ValidTrackID(track):
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("track_id %q is invalid: use letters, digits, '.', '_' or '-'", track))
		return
	}
	client := strings.TrimSpace(req.Client)
	if len(client) > 64 {
		client = client[:64]
	}
	previous, lerr := h.ws.AddTrack(id, config.Track{
		ID: track, OwnSong: req.Source, Title: strings.TrimSpace(req.Title), Lyrics: req.Lyrics, Instrumental: req.Instrumental,
		VocalLanguage: strings.TrimSpace(req.VocalLanguage), RightsConfirmed: true,
		RightsConfirmedAt: time.Now().UTC().Format(time.RFC3339), RightsClient: client,
	})
	if lerr != nil {
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	rec, _, lerr := h.ws.Launch(id, runRequest{Only: track})
	if lerr != nil { // the track is not left behind in a project whose run was refused
		_ = h.ws.SaveProjectDefinition(id, previous, "own song not added")
		_ = h.ws.MaterializeProject(id)
		api.WriteError(w, lerr.Status, lerr.Code, lerr.Msg)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, OwnSongAnswer{TrackID: track, Variant: 0, RunID: rec.ID})
}

// ownSongSourceProblem says why a file of sources/ cannot be an own song ("" when it can): it is an MP3 or a WAV and it is there.
func ownSongSourceProblem(sourcesDir, name string) string {
	switch ext := strings.ToLower(filepath.Ext(name)); {
	case strings.TrimSpace(name) == "":
		return "source is needed: the name of an MP3 or WAV uploaded to the project's sources"
	case strings.ContainsAny(name, `/\`) || name == "." || name == "..":
		return fmt.Sprintf("source %q must be the name of a file in the project's sources, not a path", name)
	case ext == ".flac" || ext == ".m4a" || ext == ".ogg" || ext == ".opus" || ext == ".aac":
		return fmt.Sprintf("source %q is not an MP3 or a WAV: %s", name, config.OwnSongFormatHint)
	case !config.ValidSourceName(name):
		return fmt.Sprintf("source %q must be the name of an .mp3 or .wav file", name)
	}
	if fi, err := os.Stat(filepath.Join(sourcesDir, name)); err != nil || !fi.Mode().IsRegular() {
		return fmt.Sprintf("source %q is not in the project's sources: upload it first", name)
	}
	return ""
}

var (
	ownIDUnsafe  = regexp.MustCompile(`[^a-z0-9]+`)
	ownIDAccents = strings.NewReplacer("á", "a", "à", "a", "ä", "a", "â", "a", "é", "e", "è", "e", "ë", "e", "ê", "e", "í", "i", "ì", "i", "ï", "i", "î", "i",
		"ó", "o", "ò", "o", "ö", "o", "ô", "o", "ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c")
)

// ownTrackID makes the id of a track from the title of the song (the name of its file when it has none), made unique among the tracks of the project.
func ownTrackID(title, source string, cfg *config.Config) string {
	base := strings.TrimSpace(title)
	if base == "" {
		base = strings.TrimSuffix(source, filepath.Ext(source))
	}
	slug := strings.Trim(ownIDUnsafe.ReplaceAllString(ownIDAccents.Replace(strings.ToLower(base)), "-"), "-")
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
	}
	if slug == "" {
		slug = "cancion"
	}
	taken := map[string]bool{}
	for _, t := range cfg.Tracks {
		taken[t.ID] = true
	}
	id := slug
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s-%d", slug, n)
	}
	return id
}

// ownSongTitle is the title the recipe of a piece's video names its song by, or "" when the song is not one the person brought.
func ownSongTitle(info *pieceInfo) string {
	if !info.OwnSong {
		return ""
	}
	if t := strings.TrimSpace(info.Title); t != "" {
		return t
	}
	return info.TrackID
}
