package music

// songchop.go: POST /api/projects/{id}/songs/{track}/{variant}/chop cuts a song of a music project into logical pieces and writes them as files
// (see internal/music/chop and specs/music-videoclip, "A song can be exported as short black MP4 pieces that rebuild it").

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/export"
	"veritmo/internal/server/api"
)

// chopTimeout bounds one chop: decoding the song and encoding a black MP4 for each piece.
const chopTimeout = 20 * time.Minute

// choppingNow holds the folders being written, so two chops of one song do not write over each other.
var choppingNow sync.Map

type songChopRequest struct {
	// MinSeconds and MaxSeconds are the limits of a piece (4 and 8 when zero) and TargetSeconds the length the cuts aim at.
	MinSeconds    float64 `json:"min_seconds"`
	MaxSeconds    float64 `json:"max_seconds"`
	TargetSeconds float64 `json:"target_seconds"`
	// Size is the picture of the MP4s as WIDTHxHEIGHT (1280x720 when empty) and FPS its frame rate (25 when zero).
	Size string `json:"size"`
	FPS  int    `json:"fps"`
	// Way is how the song is cut: "auto" (the default: between min_seconds and max_seconds), "line" (one piece per sung line), "section" (one per section)
	// or "fixed" (every every_seconds, on the nearest beat).
	Way          string  `json:"way"`
	EverySeconds float64 `json:"every_seconds"`
	// Tail is what to do with a silent end of the song (more than 1 s under -50 dBFS): "trim" (the default) leaves it out of the pieces and of the video,
	// "outro" keeps it as the last piece, marked `outro`.
	Tail string `json:"tail"`
	// KeepEdits keeps the cuts and the lines the user corrected by hand in the earlier chop of the song; without it the new way replaces them.
	KeepEdits bool `json:"keep_edits"`
	// Audio is "aac" (NNN.mp4, the default) or "pcm" (NNN.mov with uncompressed audio, to edit the pieces without clicks at the joins).
	Audio string `json:"audio"`
}

type songChopResponse struct {
	// Folder is where the pieces are, relative to the project: its files are served at /api/projects/{id}/artifacts/{folder}/{file}.
	Folder string `json:"folder"`
	// WordsPiece is the music-motion piece whose heard words the cuts follow (empty when none was heard).
	WordsPiece string        `json:"words_piece,omitempty"`
	Manifest   chop.Manifest `json:"manifest"`
}

// chopFolder is where the pieces of a song are written, relative to its project.
func chopFolder(track string, variant int) string {
	return "out/chop/" + track + "_v" + strconv.Itoa(variant+1)
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop   (variant is 0-based)
//
// The song is cut at the words a music-motion piece of it heard (the newest piece with heard words), or on its beats and loudness when none did, and
// written to out/chop/<track>_v<N>/ of the project: NNN.mp4 (a black picture with the piece's audio; NNN.mov with uncompressed audio when `audio` is `pcm`), NNN.wav, preview.mov (all the pieces joined with the song's own audio) and pieces.json. The files of an earlier
// chop of the song are replaced. It answers pieces.json and says where the files are.
func (h *Handler) handleSongChop(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	variant, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || variant < 0 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "variant must be a non-negative integer")
		return
	}
	var req songChopRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return
		}
	}
	track := r.PathValue("track")
	song, _, err := h.ws.SongOf(id, track, variant)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if _, err := h.host.LookPath("ffmpeg"); err != nil {
		api.Refuse(w, "ffmpeg is needed to chop a song")
		return
	}
	folder := chopFolder(track, variant)
	dir, ok := h.ws.ConfinedArtifactPath(id, folder)
	if !ok {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid folder")
		return
	}
	opts := chop.Options{Audio: filepath.Join(h.ws.ProjectDir(id), filepath.FromSlash(song.File)), Dir: dir,
		Min: req.MinSeconds, Max: req.MaxSeconds, Target: req.TargetSeconds, Size: req.Size, FPS: req.FPS, AudioCodec: req.Audio, Way: req.Way, EverySeconds: req.EverySeconds, Tail: req.Tail, LineTags: videoclip.LineTags(songLyrics(song)), Run: h.host.Runner()}
	if req.KeepEdits {
		opts.KeepCuts = chop.HandCuts(dir)
		opts.KeepLines = chop.ReadLineEdits(dir)
	}
	if err := opts.Validate(); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	words := ""
	if !song.Instrumental {
		if st, found := h.SongTiming(id, track, variant); found {
			opts.Timing, words = &st.Timing, st.Piece
		}
	}
	if _, busy := choppingNow.LoadOrStore(dir, true); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this song is being chopped")
		return
	}
	defer choppingNow.Delete(dir)
	ctx, cancel := context.WithTimeout(r.Context(), chopTimeout)
	defer cancel()
	before, _ := chop.ReadManifest(dir) // the chop this one replaces: its pieces' prompts may carry over (zero when there was none)
	m, err := chop.Chop(ctx, opts)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		status, code := http.StatusUnprocessableEntity, api.CodeValidation
		if strings.Contains(err.Error(), "check:") { // the files were written and do not add up: not the request's fault
			status, code = http.StatusInternalServerError, api.CodeInternal
		}
		api.WriteError(w, status, code, err.Error())
		return
	}
	if err := exportDirection(dir, m, before); err != nil { // an earlier chop's prompts go back onto the pieces that are the same
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, songChopResponse{Folder: folder, WordsPiece: words, Manifest: m})
}

type songChopEditResponse struct {
	Folder string `json:"folder"`
	// Wrote are the files the change wrote: the pieces it touched, the preview and pieces.json. The other files of the folder were not written again.
	Wrote    []string      `json:"wrote"`
	Manifest chop.Manifest `json:"manifest"`
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/edit   (variant is 0-based)
//
// Changes the cuts of the song's chop by hand: {op: move|split|join|delete_cut, piece, at?, no_snap?}. The new cut goes to the nearest word start or
// beat unless no_snap, then onto a frame boundary. Only the pieces whose limits changed are written again. It answers like the chop, and says which files it wrote.
func (h *Handler) handleSongChopEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	variant, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || variant < 0 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "variant must be a non-negative integer")
		return
	}
	var req chop.EditOp
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	track := r.PathValue("track")
	song, _, err := h.ws.SongOf(id, track, variant)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if _, err := h.host.LookPath("ffmpeg"); err != nil {
		api.Refuse(w, "ffmpeg is needed to change the pieces of a song")
		return
	}
	folder := chopFolder(track, variant)
	dir, ok := h.ws.ConfinedArtifactPath(id, folder)
	if !ok {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid folder")
		return
	}
	if _, err := chop.ReadManifest(dir); err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "this song has not been chopped: chop it first")
		return
	}
	opts := chop.Options{Audio: filepath.Join(h.ws.ProjectDir(id), filepath.FromSlash(song.File)), Dir: dir, LineTags: videoclip.LineTags(songLyrics(song)), Run: h.host.Runner()}
	if !song.Instrumental {
		if st, found := h.SongTiming(id, track, variant); found {
			opts.Timing = &st.Timing
		}
	}
	if _, busy := choppingNow.LoadOrStore(dir, true); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this song is being chopped")
		return
	}
	defer choppingNow.Delete(dir)
	ctx, cancel := context.WithTimeout(r.Context(), chopTimeout)
	defer cancel()
	before, _ := chop.ReadManifest(dir)
	m, wrote, err := chop.Edit(ctx, opts, req)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		status, code := http.StatusUnprocessableEntity, api.CodeValidation
		if strings.Contains(err.Error(), "check:") {
			status, code = http.StatusInternalServerError, api.CodeInternal
		}
		api.WriteError(w, status, code, err.Error())
		return
	}
	if err := exportDirection(dir, m, before); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, songChopEditResponse{Folder: folder, Wrote: wrote, Manifest: m})
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/lines   (variant is 0-based)
//
// Corrects by hand the lines of a piece of the song's chop: {op: edit, piece, line, text} puts the text of a line right, {op: delete, piece, line} takes out a
// line that was written and never sung, {op: add, piece, after, text, start?, end?} puts in one that was sung and is not in the lyrics. The words of the piece
// take the new text with their times shared out inside the line, the line counts as sung as written (the piece stops being doubtful for it) and the correction
// is kept with the chop: a later chop with keep_edits puts it back. Only pieces.json is written. It answers like chop/edit.
func (h *Handler) handleSongChopLines(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	variant, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || variant < 0 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "variant must be a non-negative integer")
		return
	}
	var req chop.LinesOp
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	track := r.PathValue("track")
	if _, _, err := h.ws.SongOf(id, track, variant); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	folder := chopFolder(track, variant)
	dir, ok := h.ws.ConfinedArtifactPath(id, folder)
	if !ok {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid folder")
		return
	}
	if _, err := chop.ReadManifest(dir); err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "this song has not been chopped: chop it first")
		return
	}
	if _, busy := choppingNow.LoadOrStore(dir, true); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this song is being chopped")
		return
	}
	defer choppingNow.Delete(dir)
	m, err := chop.EditLines(dir, req)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	api.WriteJSON(w, http.StatusOK, songChopEditResponse{Folder: folder, Wrote: []string{chop.ManifestFile, chop.LinesFile}, Manifest: m})
}

// songLyrics are the written lyrics of a song: what was sung, or what was asked for when that was not kept.
func songLyrics(song export.MusicEntry) string {
	if song.LyricsSung != "" {
		return song.LyricsSung
	}
	return song.LyricsRequested
}

// DELETE /api/projects/{id}/songs/{track}/{variant}/chop   (variant is 0-based)
//
// Leaves the song as if it had never been chopped: its folder out/chop/<track>_v<N>/ goes whole, with the pieces, the preview, the cuts and lines
// corrected by hand, the treatment, the prompts of every piece and the cast with its approved pictures. The song itself (its audio, its cover, its
// lyrics, its variants), the music-motion pieces and the video projects already made from the cut are not touched (a project keeps what it copied).
// 404 when the song has not been chopped; 409 while it is being chopped, while the director writes for it or while the project has a run.
func (h *Handler) handleSongChopDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	variant, err := strconv.Atoi(r.PathValue("variant"))
	if err != nil || variant < 0 {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "variant must be a non-negative integer")
		return
	}
	track := r.PathValue("track")
	if _, _, err := h.ws.SongOf(id, track, variant); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	dir, ok := h.ws.ConfinedArtifactPath(id, chopFolder(track, variant))
	if !ok {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "invalid folder")
		return
	}
	if _, err := chop.ReadManifest(dir); err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "this song has not been chopped: there is nothing to delete")
		return
	}
	if runID, busy := h.ws.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return
	}
	if _, ok := lockDirecting(w, dir, "delete"); !ok {
		return
	}
	defer directingNow.Delete(dir)
	if _, busy := choppingNow.LoadOrStore(dir, true); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this song is being chopped")
		return
	}
	defer choppingNow.Delete(dir)
	if err := os.RemoveAll(dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
