package music

// songproject.go: POST /api/projects/{id}/songs/{track}/{variant}/chop/project makes the video project of a chopped song: each piece is a scene (or a few)
// of exactly its length, made from what the director wrote for it, from a clip of the user's or as typography, the song is its soundtrack and the lyrics
// are drawn over the video, each piece in its own mode (see internal/music/clipproject and specs/music-videoclip, "Each piece is the unit of work").

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/director"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/reason"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/server/generation"
	"veritmo/internal/server/workspace"
)

type songProjectRequest struct {
	// ID is the new project; YAML is the project it is made like: its output, defaults (models, resolution, the animation engine) and look. Its scenes,
	// soundtrack and subtitles are replaced.
	ID   string `json:"id"`
	YAML string `json:"yaml"`
	// Lyrics is what the pieces that choose nothing show: none (the default), subtitle or karaoke.
	Lyrics string `json:"lyrics"`
	// Crossfade is the dissolve between pieces in seconds: none by default, so the video is cut exactly at the pieces' boundaries.
	Crossfade float64 `json:"crossfade"`
	// MaxClipSeconds is the longest clip of the animation engine when the one of the project's settings is not the wanted one.
	MaxClipSeconds float64 `json:"max_clip_seconds"`
	// Pieces says what each piece shows, by its number; a piece that is not named is generated.
	Pieces map[string]clipproject.Piece `json:"pieces"`
	// DryRun answers what would be made without creating the project.
	DryRun bool `json:"dry_run"`
	// Continuity is look (the default: every picture is drawn from its prompt), cast (the first picture of a shot that shows a member of the cast is that
	// member's reference picture redrawn in the shot; the references must be approved) or continuous (cast, and inside a section each piece goes on from
	// the last frame of the one before, up to chain_clips clips in a row) or keyframes (cast, and every clip has its own picture redrawn from the reference and ends on the one the next clip starts from).
	Continuity string `json:"continuity"`
	// RetouchEngine chooses the editing model that redraws the cast's references: empty (the default) is Ideogram 4.6 when it is ready (installed, built, it
	// fits the machine and its non-commercial licence is accepted), else the best of FLUX.1 Kontext and Qwen-Image-Edit; with continuity continuous the
	// default is Kontext or Qwen when one is installed, because only they refresh the chained clips with the reference. "ideogram" asks for Ideogram 4.6, which
	// shows a shot every member of the cast it names (up to four) instead of one, and is refused (422) with the reason when it cannot be used; "kontext" asks for
	// the best of FLUX.1 Kontext and Qwen-Image-Edit (one member per shot).
	RetouchEngine string `json:"retouch_engine"`
	// ChainClips is, with continuity continuous, how many clips a chain may have before the next piece starts again from its own picture (0: the default, 4).
	ChainClips int `json:"chain_clips"`
	// Lipsync turns on the EXPERIMENTAL lip sync (poor quality, off by default) for the shots where the singer is on camera while a line is sung: their
	// scenes say `lipsync: true` and the warnings carry the sentence that says what it is.
	Lipsync bool `json:"lipsync"`
	// ColourGrade is the colour grade of the clips, on unless it says false: before the clips are joined, each one whose skin is more colourful than the
	// cast's reference picture (the first picture of the run when there is no cast) has its saturation brought down (output.colour_grade in the project).
	ColourGrade *bool `json:"colour_grade"`
	// ImageModel is the id of the image model the pictures are drawn with, one of the `image_models` of the answer (empty: the one the project names, or the
	// best installed that fits the machine when it names none).
	ImageModel string `json:"image_model"`
	// Client is the dashboard that makes the project (config.ValidClient): the project carries it as its label, as one made with POST /api/projects does
	// (absent: the one the base project names, else embedded).
	Client *string `json:"client"`
	// Provider and Model say which model writes the prompts of the pieces that have none (empty: the one the assistant task is routed to).
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type songProjectResponse struct {
	ID       string                 `json:"id,omitempty"`
	YAML     string                 `json:"yaml"`
	Pieces   []clipproject.PieceOut `json:"pieces"`
	Warnings []string               `json:"warnings,omitempty"`
	Lyrics   bool                   `json:"lyrics_file"`
	// ImageModels are the image models installed here that the pictures can be drawn with, each with what choosing it means on this machine (memory, seconds
	// per picture, licence); `current` is the one the project has. Send an `id` as `image_model` to draw with it.
	ImageModels []generation.ImageChoice `json:"image_models,omitempty"`
	// Shots are the clips of the generated pieces at their place in the song, each marked when the singer is on camera while a line is sung (kept in the
	// project's sources as shots.json).
	Shots []clipproject.Shot `json:"shots,omitempty"`
	// LipsyncScenes is how many scenes were marked for lip sync (only when it was asked for).
	LipsyncScenes int `json:"lipsync_scenes,omitempty"`
}

// POST /api/projects/{id}/songs/{track}/{variant}/chop/project
func (h *Handler) handleSongProject(w http.ResponseWriter, r *http.Request) {
	var req songProjectRequest
	api.RaiseBodyLimit(w, r, 4<<20)
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	s, ok := h.directed(w, r, "")
	if !ok {
		return
	}
	if !req.DryRun && !api.ProjectIDPattern.MatchString(req.ID) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid project id %q", req.ID))
		return
	}
	base, err := config.LoadBytes([]byte(req.YAML))
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	if !req.DryRun && h.ws.ProjectExists(req.ID) { // said before the base is completed: an id already taken is the first thing to know
		h.writeSongVideoError(w, http.StatusConflict, fmt.Errorf("project %q already exists", req.ID))
		return
	}
	if req.Client != nil && !config.ValidClient(*req.Client) {
		api.Refuse(w, "client %q is not a client name: use %s, one to 32 lowercase letters, digits or hyphens", *req.Client, config.ClientPatternText)
		return
	}
	// what the base leaves empty of its engine and its output is completed with what is installed; what it says stays
	filled, err := h.gen.FillEngineWith(base, firstOf(req.ID, base.Project, "videoclip"), req.ImageModel)
	if err != nil {
		api.WriteCoded(w, http.StatusUnprocessableEntity, api.CodeValidation, err)
		return
	}
	variant, _ := strconv.Atoi(r.PathValue("variant"))
	entry, _, err := h.ws.SongOf(s.id, r.PathValue("track"), variant)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	dir, err := director.Load(s.dir)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	pieces := make(map[int]clipproject.Piece, len(req.Pieces))
	var clips []string
	seconds := map[string]float64{}
	for key, p := range req.Pieces {
		n, err := strconv.Atoi(key)
		if err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("pieces: %q is not a piece number", key))
			return
		}
		pieces[n] = p
		if p.Kind != clipproject.KindClip || p.Clip == "" {
			continue
		}
		path, ok := h.ws.SourceClip(s.id, p.Clip)
		if !ok {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("piece %d: the clip %q is not in the sources of this project", n, p.Clip))
			return
		}
		if _, done := seconds[p.Clip]; !done {
			d, err := probe.Duration(r.Context(), h.host.Runner(), path)
			if err != nil {
				api.WriteCoded(w, http.StatusUnprocessableEntity, api.CodeValidation, reason.Unreadable(p.Clip, fmt.Errorf("piece %d: the clip %q cannot be read: %v", n, p.Clip, err)))
				return
			}
			seconds[p.Clip] = d.Seconds()
			clips = append(clips, p.Clip)
		}
	}
	sort.Strings(clips)
	// a piece that shows a picture or a page and has no prompts (its cuts changed and it is a new piece) is asked of the director, not made from the
	// fallback: the fallback is what is left when no model is there, and it says so in the warnings
	if dir.Treatment != nil && dir.Treatment.Approved && missingPrompts(s.manifest, dir, pieces) {
		d, _, ok := h.writePrompts(w, r, s, directorRequest{Provider: req.Provider, Model: req.Model, OnlyMissing: true}, dir)
		if !ok {
			return
		}
		dir = d
	}
	castFiles, retouch, castPics, status, err := h.castForProject(req.Continuity, req.RetouchEngine, s, dir)
	if err != nil {
		api.WriteCoded(w, status, api.CodeValidation, err)
		return
	}
	songName := "song" + filepath.Ext(entry.File)
	if base.BGM != nil && base.BGM.File != "" {
		songName = base.BGM.File
	}
	ownSong := ""
	if entry.Origin == "own" { // the recipe of the video names the song as a source to bring
		if ownSong = strings.TrimSpace(entry.Title); ownSong == "" {
			ownSong = entry.TrackID
		}
	}
	out, err := clipproject.Build(clipproject.Input{Base: *base, OwnSong: ownSong, Song: songName, Manifest: s.manifest, Direction: dir, Pieces: pieces,
		Lyrics: req.Lyrics, Style: videoclip.LyricsStyle{}, Crossfade: req.Crossfade, MaxClipSeconds: req.MaxClipSeconds, ClipSeconds: seconds, Title: entry.Title, CastFiles: castFiles, Retouch: retouch, Continuous: req.Continuity == "continuous", Keyframes: req.Continuity == "keyframes", MaxChainClips: req.ChainClips, Lipsync: req.Lipsync, ColourGrade: req.ColourGrade == nil || *req.ColourGrade})
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	// the project says which song it was made from, and who asked for it
	out.Config.SongSource = &config.SongSource{Project: s.id, Track: entry.TrackID, Variant: entry.Variant}
	if req.Client != nil {
		out.Config.Client = *req.Client
	}
	raw, err := yaml.Marshal(out.Config)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if req.Lipsync {
		// asked for while the service cannot do it: the project is made all the same (it can be started before the run), and the answer says so
		if e := h.experimentalFeatures(r.Context()); len(e) > 0 && !e[0].Available {
			out.Warnings = append(out.Warnings, "lipsync: the service cannot be used now ("+e[0].Reason+"): a run keeps the plain clips until it can")
		}
	}
	out.Warnings = append(out.Warnings, filled...)
	res := songProjectResponse{ImageModels: h.gen.ImageChoices(&out.Config), YAML: string(raw), Pieces: out.Pieces, Warnings: out.Warnings, Lyrics: out.ASS != "", Shots: out.Shots, LipsyncScenes: out.LipsyncScenes}
	files := map[string]string{}
	if out.ASS != "" {
		files[clipproject.LyricsFile] = out.ASS
	}
	if out.Black {
		files[clipproject.BlackFile] = string(clipproject.BlackPNG())
	}
	for name, data := range castPics {
		files[name] = string(data)
	}
	if len(out.Shots) > 0 {
		shots, err := json.MarshalIndent(out.Shots, "", "  ")
		if err != nil {
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
		files[clipproject.ShotsFile] = string(shots) + "\n"
	}
	video := workspace.SongVideo{ID: req.ID, YAML: raw, Source: s.id, Song: entry, Clips: clips, Files: files}
	if req.DryRun {
		// the same checks as the creation: what is refused for real is refused here
		if status, err := h.ws.CheckSongVideo(video); err != nil {
			h.writeSongVideoError(w, status, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
		return
	}
	if status, err := h.ws.CreateSongVideo(video); err != nil {
		h.writeSongVideoError(w, status, err)
		return
	}
	res.ID = req.ID
	api.WriteJSON(w, http.StatusCreated, res)
}

// writeSongVideoError answers what the creation (or its trial) refused with, with the code of its status.
func (h *Handler) writeSongVideoError(w http.ResponseWriter, status int, err error) {
	code := api.CodeValidation
	switch status {
	case http.StatusConflict:
		code = api.CodeConflict
	case http.StatusInternalServerError:
		code = api.CodeInternal
	}
	api.WriteError(w, status, code, err.Error())
}

// missingPrompts says whether a piece that is made from prompts (a generated one, a picture or a page of motion) has none written.
func missingPrompts(m chop.Manifest, d director.Direction, pieces map[int]clipproject.Piece) bool {
	for _, p := range m.Pieces {
		kind := pieces[p.N].Kind
		if kind == "" {
			kind = clipproject.KindGenerated
			if p.Outro {
				kind = clipproject.KindBlack
			}
		}
		if kind != clipproject.KindGenerated && kind != clipproject.KindPicture && kind != clipproject.KindMotion {
			continue
		}
		if _, has := d.For(p.FromSample, p.ToSample); !has {
			return true
		}
	}
	return false
}

// castForProject is what a video with continuity cast needs on top of the rest: the files (in the new project's sources) of the references by the name of the
// member, the editing model that redraws them, and the pictures. Continuity look needs nothing. The status is the HTTP one when it cannot be done: the
// treatment has no approved cast, or no editing model is installed.
func (h *Handler) castForProject(continuity, engine string, s directedSong, dir director.Direction) (map[string]string, *config.Retouch, map[string][]byte, int, error) {
	switch continuity {
	case "", "look":
		return nil, nil, nil, 0, nil
	case "cast", "continuous", "keyframes":
	default:
		return nil, nil, nil, http.StatusUnprocessableEntity, fmt.Errorf("continuity %q is not look, cast, continuous or keyframes", continuity)
	}
	if dir.Treatment == nil {
		return nil, nil, nil, http.StatusUnprocessableEntity, fmt.Errorf("continuity %s needs the treatment of the video: write it and its cast first", continuity)
	}
	if err := dir.Treatment.CastReady(); err != nil {
		return nil, nil, nil, http.StatusUnprocessableEntity, err
	}
	retouchFn := h.retouchDefaults
	if retouchFn == nil {
		retouchFn = h.gen.RetouchEngine
	}
	var retouch *config.Retouch
	var err error
	if engine == "" && continuity == "continuous" {
		// the refresh of the chained clips is measured with Kontext and Qwen only: without a choice, they keep it; Ideogram is taken when it is the only
		// one installed (the response then says that the clips are not refreshed)
		retouch, err = retouchFn(generation.RetouchEngineKontext)
	}
	if retouch == nil {
		if retouch, err = retouchFn(engine); err != nil {
			return nil, nil, nil, http.StatusUnprocessableEntity, err
		}
	}
	files, pics := map[string]string{}, map[string][]byte{}
	for _, m := range dir.Treatment.Cast {
		data, err := os.ReadFile(filepath.Join(s.dir, director.CastDir, filepath.Base(m.Reference)))
		if err != nil {
			return nil, nil, nil, http.StatusUnprocessableEntity, reason.Unreadable(filepath.Base(m.Reference), fmt.Errorf("the reference picture of %s cannot be read: generate or upload it again", m.Name))
		}
		name := "cast-" + director.Slug(m.Name) + filepath.Ext(m.Reference)
		files[m.Name], pics[name] = name, data
	}
	return files, retouch, pics, 0, nil
}

// firstOf is the first of the texts that is not empty.
func firstOf(texts ...string) string {
	for _, t := range texts {
		if strings.TrimSpace(t) != "" {
			return t
		}
	}
	return ""
}
