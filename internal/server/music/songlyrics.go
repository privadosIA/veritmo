package music

// songlyrics.go: POST /api/projects/{id}/lyrics puts, changes or takes away the lyrics of a videoclip that exists. The project of a chopped song draws its
// words over the joined video from a subtitles file; this writes the file and its block again with the rules chop/project uses, and touches nothing else,
// so the clips already made are still good and a new run only draws the words again.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

type songLyricsRequest struct {
	// Lyrics is none, subtitle or karaoke: what the pieces that are not named in Pieces show.
	Lyrics string `json:"lyrics"`
	// Pieces says what each piece shows, by its number. A piece that is not named takes Lyrics (a page of typography, which already shows its lines, and
	// the silent end show none unless named); what was chosen when the project was made is not kept.
	Pieces map[string]string `json:"pieces"`
	// From says where the pieces and their words come from: chop (the default) takes the lines of the song's chop, which must have the project's pieces;
	// project takes the pieces of the project itself (where its scenes fall in the song) and the words heard in the song (POST
	// /api/music-motion/pieces/{id}/transcribe), spread over the pieces by their time, whatever the chop is now.
	From string `json:"from"`
}

type songLyricsResponse struct {
	// LyricsFile says whether the project has subtitles now (some piece shows words).
	LyricsFile bool                      `json:"lyrics_file"`
	Pieces     []clipproject.PieceLyrics `json:"pieces"`
	Warnings   []string                  `json:"warnings,omitempty"`
}

// The sources of the pieces and the words of a lyrics request (songLyricsRequest.From).
const (
	fromChop    = "chop"
	fromProject = "project"
)

// chopOfSource reads the chop of the song a project was made from; false when there is none.
func (h *Handler) chopOfSource(src *config.SongSource) (chop.Manifest, bool) {
	if !h.ws.ProjectExists(src.Project) {
		return chop.Manifest{}, false
	}
	dir, ok := h.ws.ConfinedArtifactPath(src.Project, chopFolder(src.Track, src.Variant))
	if !ok {
		return chop.Manifest{}, false
	}
	m, err := chop.ReadManifest(dir)
	return m, err == nil
}

// POST /api/projects/{id}/lyrics
func (h *Handler) handleProjectLyrics(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	var req songLyricsRequest
	if !api.DecodeJSONLimited(w, r, &req, 1<<20) {
		return
	}
	if !videoclip.ValidLyricsMode(req.Lyrics) {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("lyrics %q is not none, subtitle or karaoke", req.Lyrics))
		return
	}
	pieces := make(map[int]string, len(req.Pieces))
	for key, mode := range req.Pieces {
		n, err := strconv.Atoi(key)
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("pieces: %q is not a piece number", key))
			return
		}
		pieces[n] = mode
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	src := cfg.SongSource
	if src == nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("project %q was not made from a song's chop (it has no song_source): its lyrics are not made by this route", id))
		return
	}
	if cfg.Output.Mode != config.ModeVideo {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("project %q is not a video project", id))
		return
	}
	in := clipproject.LyricsInput{Config: *cfg, Lyrics: req.Lyrics, Pieces: pieces}
	switch req.From {
	case "", fromChop:
		manifest, ok := h.chopOfSource(src)
		if !ok {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("the song project %q was made from (%s/%s/%d) has no chop any more: chop it again, or send \"from\": \"project\" to use the pieces of the project and the words heard in the song", id, src.Project, src.Track, src.Variant))
			return
		}
		in.Manifest = manifest
	case fromProject:
		st, found := h.SongTiming(src.Project, src.Track, src.Variant)
		if !found {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("no words were heard in the song %s/%s/%d: hear them first with POST /api/music-motion/pieces/{id}/transcribe on a piece made from it", src.Project, src.Track, src.Variant))
			return
		}
		in.FromProject, in.Words, in.Checked = true, st.Timing.Words, st.Timing.Checked
	default:
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("from %q is not chop or project", req.From))
		return
	}
	out, err := clipproject.Lyrics(in)
	if err != nil {
		if errors.Is(err, clipproject.ErrChopChanged) {
			err = fmt.Errorf("%w (send \"from\": \"project\" to use the pieces of the project and the words heard in the song)", err)
		}
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if runID, busy := h.ws.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return
	}
	if status, err := h.ws.SetSubtitles(id, clipproject.LyricsFile, out.ASS); err != nil {
		h.writeSongVideoError(w, status, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, songLyricsResponse{LyricsFile: out.ASS != "", Pieces: out.Pieces, Warnings: out.Warnings})
}
