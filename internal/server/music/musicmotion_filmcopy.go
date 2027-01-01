package music

// musicmotion_filmcopy.go: POST /api/music-motion/pieces/{id}/editable-copy (add-film-hand-edits D5): a new piece made of parts, of the same song,
// with the film without its letter as its video track and what each scene read as a part over it. The film is not touched.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/music/songmap"
	"veritmo/internal/server/api"
	"veritmo/internal/server/generation"
)

// FilmCopyRequest is the body of POST .../editable-copy; every field is optional, and so is the body.
type FilmCopyRequest struct {
	// BigWord false leaves the large words of the film out of the video of the copy. They are part of the drawing, not of the letter, so they are
	// drawn into it unless this says otherwise.
	BigWord *bool `json:"big_word,omitempty"`
}

// filmCopyClip is the video of a copy, as the piece keeps it; filmCopyItem its item of the video track.
const (
	filmCopyClip = "film.mp4"
	filmCopyItem = "film"
)

// copyDrawing is what drawing the video of a copy takes.
type copyDrawing struct {
	info  *pieceInfo
	plan  looks.Plan // drawn with no word on it
	m     songmap.Map
	state filmState
}

func (h *Handler) handleFilmCopy(w http.ResponseWriter, r *http.Request) {
	from, plan, ok := h.filmFromPath(w, r)
	if !ok || h.refuseIfRendering(w, from) {
		return
	}
	var req FilmCopyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	m, okMap := h.pieceMap(from.ID)
	st, okDesign := musicmotion.LoadDesignAt(h.place(from.ID))
	if !okMap || !okDesign {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its song map or its design")
		return
	}
	song, ok := h.pieceSong(w, from)
	if !ok {
		return
	}
	// a film with no letter that is drawn and up to date is the video the copy needs; else it is drawn into the copy
	drawn := !plan.Lettered() && h.hasVideo(from) && from.DrawnFrom != "" && from.DrawnFrom == h.printOf(from.ID)
	if !drawn {
		if _, err := h.ws.MotionBrowserFor(); err != nil {
			api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "there is no Chrome or Chromium to draw the film: "+err.Error())
			return
		}
	}
	words, script, design := musicmotion.FilmCopy(plan, m, st.Design)
	err := script.Validate(h.mmCatalog(), words, design)
	if err != nil {
		api.Refuse(w, "the film cannot be copied: %v", err)
		return
	}
	noScrim := 0.0 // the film is shown as it was
	script.Video = []musicmotion.VideoItem{{ID: filmCopyItem, Clip: filmCopyClip, Start: 0, End: m.Duration, Scrim: &noScrim}}

	info := *from
	info.ID, info.CreatedAt, info.Look, info.FromFilm = newPieceID(), time.Now().UTC(), "", from.ID
	info.VersionOf = nil // it is a copy of that version
	info.ScriptEdited, info.ScriptSource, info.State = true, "user", pieceDraft
	info.RunID, info.Renders, info.Recorded, info.DrawnFrom = "", 0, false, ""
	info.SizeBytes, info.SizeRunID = nil, ""
	dir := h.pieceDir(info.ID)
	fail := func(err error) {
		_ = os.RemoveAll(dir)
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
	}
	if err := os.MkdirAll(h.pieceSources(info.ID), 0o755); err != nil {
		fail(err)
		return
	}
	if err := copyFile(song, filepath.Join(dir, info.SongFile)); err != nil {
		fail(err)
		return
	}
	if drawn {
		if err := copyFile(filepath.Join(h.pieceDir(from.ID), "out", from.ID+".mp4"), filepath.Join(h.pieceSources(info.ID), filmCopyClip)); err != nil {
			fail(err)
			return
		}
	}
	docs := musicmotion.NewMemPlace()
	raw, err := songmap.Encode(words)
	if err == nil {
		err = docs.WriteDoc(musicmotion.DocSongMap, raw)
	}
	if err == nil {
		_, err = musicmotion.SetDesignAt(docs, design)
	}
	if err == nil {
		err = musicmotion.SaveScriptAt(docs, script)
	}
	if err == nil {
		err = h.pieces().create(&info, docs.Docs)
	}
	if err != nil {
		fail(err)
		return
	}

	now := time.Now().UTC()
	work := &copyDrawing{info: &info, plan: plan, m: m, state: filmState{FilmStatus: FilmStatus{Step: filmDone, Notes: []string{}, StartedAt: now}}}
	// the video is framed as the film was seen, so that the letter of the copy stands where the film's did and over nothing
	work.plan.Bare = plan.Lettered()
	work.plan.BareWord = req.BigWord == nil || *req.BigWord
	if drawn {
		work.state.FinishedAt = &now
		h.saveFilmState(info.ID, work.state)
		api.WriteJSON(w, http.StatusAccepted, h.pieceViewOf(&info, true))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), draftTimeout*time.Duration(len(plan.Scenes)+4))
	h.proposals.start(info.ID, cancel) // nothing else is done to it while its video is drawn
	work.state.Step, work.state.StepStartedAt = musicmotion.FilmDraw, &now
	work.state.Ahead = map[string]float64{musicmotion.FilmDraw: musicmotion.FilmDrawSeconds(from.Look, work.plan, m.Duration, info.Width, info.Height, info.FPS)}
	job := &filmJob{cancel: cancel, done: make(chan struct{})}
	h.films.add(info.ID, job)
	h.saveFilmState(info.ID, work.state)
	view := h.pieceViewOf(&info, true)
	h.drafts.wg.Add(1)
	go func() {
		defer h.drafts.wg.Done()
		defer close(job.done)
		defer cancel()
		h.makeFilmCopy(ctx, from.Look, work, job)
	}()
	api.WriteJSON(w, http.StatusAccepted, view)
}

// makeFilmCopy draws the video of a copy and keeps how it ends.
func (h *Handler) makeFilmCopy(ctx context.Context, look string, work *copyDrawing, job *filmJob) {
	id := work.info.ID
	end := func(step, msg string) {
		if _, there := h.readPiece(id); there {
			now := time.Now().UTC()
			work.state.Step, work.state.Error, work.state.FinishedAt, work.state.StepStartedAt, work.state.Ahead = step, msg, &now, nil, nil
			h.saveFilmState(id, work.state)
		}
		h.proposals.end(id)
		h.films.remove(id, job)
	}
	defer func() {
		if rec := recover(); rec != nil {
			end(filmFailed, fmt.Sprintf("the copy broke: %v", rec))
		}
	}()
	err := h.drawCopy(ctx, look, work)
	switch {
	case ctx.Err() != nil:
		end(filmCancelled, "")
	case err != nil:
		end(filmFailed, err.Error())
	default:
		end(filmDone, "")
	}
}

// drawCopy draws the film without its letter in the folder of the copy and keeps the video as its clip.
func (h *Handler) drawCopy(ctx context.Context, look string, work *copyDrawing) error {
	info := work.info
	b, err := h.ws.MotionBrowserFor()
	if err != nil {
		return err
	}
	film, err := musicmotion.FilmOf(ctx, b.Path, look, work.m, work.plan, info.Height > info.Width)
	if err != nil {
		return err
	}
	st, ok := musicmotion.LoadDesignAt(h.place(info.ID))
	if !ok {
		return fmt.Errorf("the copy has lost its design")
	}
	dir := h.pieceDir(info.ID)
	spec := musicmotion.ProjectSpec{Dir: dir, Name: info.ID, SongFile: filepath.Join(dir, info.SongFile), Map: work.m, Design: st.Design,
		Script: musicmotion.LookScript(look, work.plan, work.m), Cat: h.mmCatalog(), Lib: h.mmLibrary(), FPS: info.FPS, Width: info.Width, Height: info.Height,
		Client: info.Client, Adult: info.Adult, OwnSong: ownSongTitle(info), Film: film}
	if _, err := musicmotion.WriteProject(spec); err != nil {
		return err
	}
	if err := h.ws.SyncProjectFromFolder(info.ID, "run"); err != nil {
		return err
	}
	if err := h.ws.AdoptProject(info.ID); err != nil {
		return err
	}
	rec, _, lerr := h.ws.Launch(info.ID, h.ws.PlanRun(info.ID, runRequest{}))
	if lerr != nil {
		return fmt.Errorf("%s", lerr.Msg)
	}
	work.state.RunID = rec.ID
	h.saveFilmState(info.ID, work.state)
	tick := time.NewTicker(filmDrawEvery)
	defer tick.Stop()
	for {
		run, err := h.ws.RunRecord(rec.ID)
		if err != nil {
			return fmt.Errorf("the render is not in the history any more: %w", err)
		}
		switch state, msg := generation.StateOf(run); state {
		case generation.GenDone:
			out := filepath.Join(dir, "out", info.ID+".mp4")
			clip := filepath.Join(h.pieceSources(info.ID), filmCopyClip)
			if err := copyFile(out, clip); err != nil {
				return fmt.Errorf("the video was not kept: %w", err)
			}
			return os.Remove(out) // the video of the piece is the one its parts will make
		case generation.GenFailed:
			return fmt.Errorf("the video was not drawn: %s", msg)
		}
		select {
		case <-ctx.Done():
			_, _ = h.ws.CancelRun(rec.ID)
			return ctx.Err()
		case <-tick.C:
		}
	}
}
