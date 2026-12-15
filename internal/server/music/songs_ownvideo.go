package music

// songs_ownvideo.go makes a lyric video out of a video the person already has: POST /api/projects/{id}/songs/own-video (change add-own-video-lyrics). It does
// in one request what took five: it takes the audio of the video as an own song, makes a music-motion piece over the video with the video as one locked item
// of its track, and leaves the person to review the words and render.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// ownVideoStyles are the styles of the verse a lyric video offers.
var ownVideoStyles = []string{musicmotion.VerseStylePlain, musicmotion.VerseStyleHighlight, musicmotion.VerseStyleKaraoke}

// Defaults and limits of the request.
const (
	ownVideoDefaultScrim = 0.15 // a light veil: the picture is the person's own
	ownVideoRunTimeout   = 10 * time.Minute
	ownVideoRunPoll      = 100 * time.Millisecond
)

type ownVideoRequest struct {
	Clip          string   `json:"clip"`
	Title         string   `json:"title"`
	Lyrics        string   `json:"lyrics"`
	Instrumental  bool     `json:"instrumental"`
	VocalLanguage string   `json:"vocal_language"`
	VerseStyle    string   `json:"verse_style"`
	Preset        string   `json:"preset"`
	Scrim         *float64 `json:"scrim"`
	// Transcribe hears when each word is sung (default true); false leaves the words to the existing transcription route.
	Transcribe *bool  `json:"transcribe"`
	TrackID    string `json:"track_id"`
	// RightsConfirmed is read as it came: only the JSON value true confirms (see ownSongRequest).
	RightsConfirmed any    `json:"rights_confirmed"`
	Client          string `json:"client"`
}

// OwnVideoAnswer is what the route answers (202): the track of the song, the piece made over the video and the run that kept the song.
type OwnVideoAnswer struct {
	TrackID string `json:"track_id"`
	PieceID string `json:"piece_id"`
	RunID   string `json:"run_id"`
	// WordsNote says why the words were not heard when they were asked for.
	WordsNote string `json:"words_note,omitempty"`
}

// POST /api/projects/{id}/songs/own-video {clip, title, lyrics?, instrumental?, vocal_language?, verse_style?, preset?, scrim?, transcribe?, track_id?, rights_confirmed, client?}
func (h *Handler) handleSongOwnVideo(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	var req ownVideoRequest
	if !api.DecodeJSONLimited(w, r, &req, api.MaxConfigBody) {
		return
	}
	if confirmed, _ := req.RightsConfirmed.(bool); !confirmed {
		api.WriteJSON(w, http.StatusBadRequest, api.APIError{Error: api.APIErrorBody{Code: api.CodeInvalid, Reason: ReasonRightsConfirmationRequired,
			Message: "send rights_confirmed: true after the person said that the video, its music and its lyrics are theirs, or that they may use them. The server never confirms it for anyone."}})
		return
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil || cfg.Output.Mode != config.ModeMusic {
		api.Refuse(w, "project %q is not a music project", id)
		return
	}
	if req.VerseStyle == "" {
		req.VerseStyle = musicmotion.VerseStyleKaraoke
	}
	scrim := ownVideoDefaultScrim
	if req.Scrim != nil {
		scrim = *req.Scrim
	}
	switch {
	case !config.ValidClipName(req.Clip):
		api.Refuse(w, "clip %q must be the name of a video kept in the project's sources (.mp4, .mov, .webm or .mkv): upload it with ?as=clip first", req.Clip)
		return
	case !slices.Contains(ownVideoStyles, req.VerseStyle):
		api.Refuse(w, "verse_style %q is not one of %s", req.VerseStyle, strings.Join(ownVideoStyles, ", "))
		return
	case scrim < 0 || scrim > musicmotion.MaxScrim:
		api.Refuse(w, "scrim is %v: it goes from 0 to %v", scrim, musicmotion.MaxScrim)
		return
	case len(req.Title) > 200 || len(req.Lyrics) > maxOwnSongLyrics || len(req.VocalLanguage) > 16:
		api.Refuse(w, "the title (200 characters), the lyrics (20000) or the language is too long")
		return
	}
	sources := h.ws.SourcesDir(id)
	if fi, err := os.Stat(filepath.Join(sources, req.Clip)); err != nil || !fi.Mode().IsRegular() {
		api.Refuse(w, "clip %q is not in the project's sources: upload it with ?as=clip first", req.Clip)
		return
	}
	if !ffmpegAvailable() || !ffprobeAvailable() {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "ffmpeg and ffprobe are needed to take the audio out of a video and read it")
		return
	}
	clip, err := musicmotion.ProbeClip(r.Context(), filepath.Join(sources, req.Clip))
	if err != nil {
		api.Refuse(w, "clip %q cannot be read as a video: %v", req.Clip, err)
		return
	}
	exec := runner.NewExecRunner()
	if _, err := probe.AudioStream(r.Context(), exec, filepath.Join(sources, req.Clip)); err != nil {
		if err == probe.ErrNoAudio {
			api.Refuse(w, "clip %q has no sound: there is nothing to time the words on", req.Clip)
		} else {
			api.Refuse(w, "clip %q cannot be read: %v", req.Clip, err)
		}
		return
	}
	if runID, busy := h.ws.ProjectBusy(id); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("project %q has an active or queued run (%s)", id, runID))
		return
	}
	track := strings.TrimSpace(req.TrackID)
	switch {
	case track == "":
		track = ownTrackID(req.Title, req.Clip, cfg)
	case !config.ValidTrackID(track):
		api.Refuse(w, "track_id %q is invalid: use letters, digits, '.', '_' or '-'", track)
		return
	case slices.ContainsFunc(cfg.Tracks, func(t config.Track) bool { return t.ID == track }):
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("the project already has a track %q", track))
		return
	}
	client := strings.TrimSpace(req.Client)
	if len(client) > 64 {
		client = client[:64]
	}

	// From here on each step undoes what the ones before it made when it fails (the answer names the step).
	var undo []func()
	failed := func(step string, status int, err error) {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		if r.Context().Err() == nil {
			api.WriteError(w, status, api.CodeInternal, fmt.Sprintf("%s: %v", step, err))
		}
	}

	// 2. the audio of the video, as a WAV source
	wav, err := extractOwnVideoAudio(r.Context(), exec, sources, req.Clip)
	if err != nil {
		failed("the audio of the video could not be taken", http.StatusInternalServerError, err)
		return
	}
	undo = append(undo, func() { _ = os.Remove(filepath.Join(sources, wav)) })

	// 3. the own-song track, and the run that keeps it
	previous, lerr := h.ws.AddTrack(id, config.Track{
		ID: track, OwnSong: wav, OwnVideo: req.Clip, Title: strings.TrimSpace(req.Title), Lyrics: req.Lyrics, Instrumental: req.Instrumental,
		VocalLanguage: strings.TrimSpace(req.VocalLanguage), RightsConfirmed: true,
		RightsConfirmedAt: time.Now().UTC().Format(time.RFC3339), RightsClient: client,
	})
	if lerr != nil {
		failed("the song could not be added to the project", lerr.Status, fmt.Errorf("%s", lerr.Msg))
		return
	}
	undo = append(undo, func() { // the database and the folder (the run wrote the track there) both go back
		_ = h.ws.SaveProjectDefinition(id, previous, "own video not added")
		_ = h.ws.MaterializeProject(id)
	})
	rec, _, lerr := h.ws.Launch(id, runRequest{Only: track})
	if lerr != nil {
		failed("the song could not be kept", lerr.Status, fmt.Errorf("%s", lerr.Msg))
		return
	}
	if err := h.awaitRun(r.Context(), rec.ID); err != nil {
		failed("the song could not be kept", http.StatusBadGateway, err)
		return
	}
	if song, _, err := h.ws.SongOf(id, track, 0); err == nil { // the files the run made for the track go with it
		undo = append(undo, func() { _ = os.Remove(filepath.Join(h.ws.ProjectDir(id), filepath.FromSlash(song.File))) })
	}

	// 4. the piece, over the video
	width, height, fps := musicmotion.OwnVideoSize(clip)
	var pieceClient *string // no label when the person gave none: an empty one is not a client name
	if client != "" {
		pieceClient = &client
	}
	pieceBody, _ := json.Marshal(PieceRequest{Project: id, TrackID: track, Resolution: fmt.Sprintf("%dx%d", width, height), FPS: fps, Client: pieceClient,
		Transcribe: req.Transcribe == nil || *req.Transcribe, Preset: req.Preset})
	view, status, perr := h.createPieceInternal(r.Context(), pieceBody)
	if perr != "" {
		failed("the piece could not be made", status, fmt.Errorf("%s", perr))
		return
	}
	undo = append(undo, func() { h.removePiece(view.ID) })

	// 5. the video in the piece, and its script
	info, found := h.readPiece(view.ID)
	if !found {
		failed("the piece could not be read", http.StatusInternalServerError, fmt.Errorf("it was made and cannot be found"))
		return
	}
	if err := h.keepOwnVideo(r.Context(), info, filepath.Join(sources, req.Clip), req.Clip, clip); err != nil {
		failed("the video could not be kept in the piece", http.StatusInternalServerError, err)
		return
	}
	if err := h.writeOwnVideoScript(r.Context(), info, req, clip, scrim); err != nil {
		failed("the script could not be made", http.StatusInternalServerError, err)
		return
	}
	api.WriteJSON(w, http.StatusAccepted, OwnVideoAnswer{TrackID: track, PieceID: info.ID, RunID: rec.ID, WordsNote: view.WordsNote})
}

// awaitRun waits for a run to end and says why when it did not succeed.
func (h *Handler) awaitRun(ctx context.Context, runID string) error {
	ctx, cancel := context.WithTimeout(ctx, ownVideoRunTimeout)
	defer cancel()
	tick := time.NewTicker(ownVideoRunPoll)
	defer tick.Stop()
	for {
		rec, err := h.ws.RunRecord(runID)
		if err == nil && rec != nil {
			switch rec.State {
			case "succeeded":
				return nil
			case "failed", "cancelled", "interrupted":
				if rec.Error != "" {
					return fmt.Errorf("the run %s ended %s: %s", runID, rec.State, rec.Error)
				}
				return fmt.Errorf("the run %s ended %s", runID, rec.State)
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the run %s did not end in time", runID)
		case <-tick.C:
		}
	}
}

// answerRecorder keeps what a handler answers, so that a route can use another route as a step.
type answerRecorder struct {
	status int
	header http.Header
	body   bytes.Buffer
}

func (a *answerRecorder) Header() http.Header         { return a.header }
func (a *answerRecorder) Write(b []byte) (int, error) { return a.body.Write(b) }
func (a *answerRecorder) WriteHeader(code int)        { a.status = code }

// createPieceInternal makes a piece the way POST /api/music-motion/pieces does, for a route that has the request in hand. It answers the piece, or the
// status and the message of the refusal.
func (h *Handler) createPieceInternal(ctx context.Context, body []byte) (PieceView, int, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/api/music-motion/pieces", bytes.NewReader(body))
	if err != nil {
		return PieceView{}, http.StatusInternalServerError, err.Error()
	}
	rec := &answerRecorder{status: http.StatusOK, header: http.Header{}}
	h.handleMusicMotionCreate(rec, req)
	if rec.status != http.StatusCreated {
		var e api.APIError
		msg := strings.TrimSpace(rec.body.String())
		if json.Unmarshal(rec.body.Bytes(), &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		return PieceView{}, rec.status, msg
	}
	var v PieceView
	if err := json.Unmarshal(rec.body.Bytes(), &v); err != nil {
		return PieceView{}, http.StatusInternalServerError, err.Error()
	}
	return v, http.StatusCreated, ""
}

// removePiece deletes a piece and everything kept for it (what DELETE /api/music-motion/pieces/{id} does once the piece is found).
func (h *Handler) removePiece(id string) {
	h.proposals.cancel(id)
	_ = h.ws.RemoveManaged(id)
	h.deletePieceRows(id)
	h.deleteScenesOf(id)
}

// keepOwnVideo copies the person's video into the piece as one of its backgrounds. A video with a variable frame rate (a phone's) is written again at a constant
// one, with the sound untouched: the words keep their time over the whole video only if frame n is always n/fps seconds in.
func (h *Handler) keepOwnVideo(ctx context.Context, info *pieceInfo, src, name string, clip musicmotion.ClipInfo) error {
	dir := h.pieceSources(info.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, name)
	if clip.VariableRate {
		_, _, fps := musicmotion.OwnVideoSize(clip)
		args := []string{"-v", "error", "-y", "-i", src, "-map", "0:v:0", "-map", "0:a:0?", "-vf", fmt.Sprintf("fps=%d", fps), "-c:v", "libx264", "-crf", "16", "-preset", "veryfast",
			"-pix_fmt", "yuv420p", "-c:a", "copy", "-movflags", "+faststart", dst}
		if _, err := runner.NewExecRunner().Run(ctx, "ffmpeg", args); err != nil {
			return fmt.Errorf("cannot write the video at a constant frame rate: %w", err)
		}
	} else if err := copyFile(src, dst); err != nil {
		return err
	}
	srcs := h.readBackgroundSources(info.ID)
	srcs[name] = "own-video"
	return h.writeBackgroundSources(info.ID, srcs)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// writeOwnVideoScript gives the piece its design's verse style and the script of a lyric video: the video as one locked item from second 0 to the end of the
// song or of the video, and the pieces of the fixed rule over it (only parts that leave the video visible).
func (h *Handler) writeOwnVideoScript(ctx context.Context, info *pieceInfo, req ownVideoRequest, clip musicmotion.ClipInfo, scrim float64) error {
	m, ok := h.pieceMap(info.ID)
	st, hasDesign := musicmotion.LoadDesignAt(h.place(info.ID))
	if !ok || !hasDesign {
		return fmt.Errorf("the piece has lost its song map or its design")
	}
	d := st.Design
	d.VerseStyle = req.VerseStyle
	if _, err := musicmotion.SetDesignAt(h.place(info.ID), d); err != nil {
		return err
	}
	end := min(m.Duration, clip.Seconds)
	in := musicmotion.ScriptInput{Map: m, Design: d, Level: info.Level, Cat: h.mmCatalog(), Sources: h.pieceSources(info.ID),
		Video: []musicmotion.VideoItem{musicmotion.NewOwnVideoItem(req.Clip, end, scrim)}}
	if info.Preset != "" {
		if p, err := h.gen.PresetStore().Get(info.Preset); err == nil {
			in.Parts, in.Rhythm = p.Parts, p.Rhythm
		}
	}
	prop, err := musicmotion.ProposeScript(ctx, nil, in)
	if err != nil {
		return err
	}
	if info.Style == musicmotion.StyleIllustrated {
		musicmotion.AddStages(&prop.Script, h.mmLibrary(), d)
	}
	if err := prop.Script.WithSources(h.pieceSources(info.ID)).ValidateAll(h.mmCatalog(), h.mmLibrary(), m, d, info.Width, info.Height); err != nil {
		return err
	}
	if err := musicmotion.SaveScriptAt(h.place(info.ID), prop.Script); err != nil {
		return err
	}
	info.OwnVideo, info.ScriptSource = req.Clip, prop.Source
	return h.writePiece(info)
}
