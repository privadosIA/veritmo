package music

// storyfilm.go: the last steps of a story: the prompts of each shot, the score and the film itself (design D6 and D7).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/director"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
	"veritmo/internal/server/generation"
	"veritmo/internal/server/workspace"
	"veritmo/internal/story"
)

// storyShots are the shots the story's beats make now (empty until the beats exist).
func storyShots(st story.State) ([]story.Shot, map[int]int) {
	if st.Plan == nil {
		return nil, nil
	}
	shots := story.Shots(st.Plan.Beats, st.Voices, st.Measured)
	return shots, story.PartsOf(shots)
}

// POST /api/projects/{id}/story/prompts   {provider?, model?, only_missing?, only_review?}
//
// From the approved treatment and beats, the director writes the image prompt, the movement, the camera and the shot size of each shot, eight at a time. A
// shot where someone speaks is never wide, and only the people of the shot are shown; faults are asked again once and what stays is in the `review` of the
// shot's prompts. only_missing writes the shots that have none, only_review the ones that ended with faults or were written by the fallback.
func (h *Handler) handleStoryPromptsWrite(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeDirector(w, r)
	if !ok {
		return
	}
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil || !st.Treatment.Approved || st.Plan == nil || !st.Plan.Approved {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the treatment and the beats are not approved yet: the prompts are written from them")
		return
	}
	shots, parts := storyShots(st)
	only := map[string]bool{}
	for _, s := range shots {
		id := s.ID(parts[s.Beat])
		p, has := st.Prompts[id]
		switch {
		case !req.OnlyMissing && !req.OnlyReview:
			only[id] = true
		case req.OnlyMissing && !has:
			only[id] = true
		case req.OnlyReview && has && (len(p.Review) > 0 || p.By == director.ByFallback):
			only[id] = true
		}
	}
	chat, ctx, done, ok := h.storyWriter(w, r, c, req, "prompts")
	if !ok {
		return
	}
	defer done()
	got, err := story.WritePrompts(ctx, chat, *st.Treatment, st.Input, shots, only)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, err.Error())
		return
	}
	unlock := c.lock()
	defer unlock()
	if st, ok = h.loadStory(w, c); !ok {
		return
	}
	if st.Prompts == nil {
		st.Prompts = map[string]director.Prompts{}
	}
	for id, p := range got {
		st.Prompts[id] = p
	}
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// shotOf finds the shot the path names ({scene}); it answers the error itself.
func storyShotOf(w http.ResponseWriter, r *http.Request, st story.State) (story.Shot, map[int]int, bool) {
	shots, parts := storyShots(st)
	for _, s := range shots {
		if s.ID(parts[s.Beat]) == r.PathValue("scene") {
			return s, parts, true
		}
	}
	api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("the film has no shot %q", r.PathValue("scene")))
	return story.Shot{}, nil, false
}

// PUT /api/projects/{id}/story/prompts/{scene}   {image_prompt?, video_prompt?, camera?, shot_size?, cast?}
//
// The person's own prompts of a shot: what is sent replaces what was there, the rest stays; the shot is marked as the person's. The look of the treatment is put
// at the end of the image prompt once.
func (h *Handler) handleStoryPromptsEdit(w http.ResponseWriter, r *http.Request) {
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	var in struct {
		ImagePrompt *string   `json:"image_prompt"`
		VideoPrompt *string   `json:"video_prompt"`
		Camera      *string   `json:"camera"`
		ShotSize    *string   `json:"shot_size"`
		Cast        *[]string `json:"cast"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	s, parts, ok := storyShotOf(w, r, st)
	if !ok {
		return
	}
	id := s.ID(parts[s.Beat])
	p := st.Prompts[id]
	if in.ImagePrompt != nil {
		p.ImagePrompt = strings.TrimSpace(*in.ImagePrompt)
	}
	if in.VideoPrompt != nil {
		p.VideoPrompt = strings.TrimSpace(*in.VideoPrompt)
	}
	if in.Camera != nil {
		p.Camera = strings.TrimSpace(*in.Camera)
	}
	if in.ShotSize != nil {
		p.ShotSize = strings.ToLower(strings.TrimSpace(*in.ShotSize))
	}
	if in.Cast != nil {
		p.Cast = *in.Cast
	}
	if strings.TrimSpace(p.ImagePrompt) == "" {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "a shot needs an image prompt")
		return
	}
	p.ImagePrompt = director.WithStyle(p.ImagePrompt, st.Treatment.Treatment)
	p.By, p.Note, p.Provider, p.Model = director.ByUser, "", "", ""
	p.Review = nil
	if st.Prompts == nil {
		st.Prompts = map[string]director.Prompts{}
	}
	st.Prompts[id] = p
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// POST /api/projects/{id}/story/prompts/{scene}/rewrite   {instruction, provider?, model?}
//
// The director writes the prompts of one shot again as the person asks ("closer on her face"), keeping the rest as it is.
func (h *Handler) handleStoryPromptsRewrite(w http.ResponseWriter, r *http.Request) {
	req, ok := h.decodeDirector(w, r)
	if !ok {
		return
	}
	if strings.TrimSpace(req.Instruction) == "" || len([]rune(req.Instruction)) > maxInstruction {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("instruction is what to change in the shot, up to %d characters", maxInstruction))
		return
	}
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	s, parts, ok := storyShotOf(w, r, st)
	if !ok {
		return
	}
	id := s.ID(parts[s.Beat])
	cur, has := st.Prompts[id]
	if !has {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this shot has no prompts yet: write them first")
		return
	}
	chat, ctx, done, ok := h.storyWriter(w, r, c, req, "rewrite")
	if !ok {
		return
	}
	defer done()
	p, err := story.RewritePrompt(ctx, chat, *st.Treatment, st.Input, s, parts, cur, req.Instruction)
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	unlock := c.lock()
	defer unlock()
	if st, ok = h.loadStory(w, c); !ok {
		return
	}
	st.Prompts[id] = p
	if err := st.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, st)
}

// scoreProjectID is the music project that makes the score of the story of a project.
func scoreProjectID(id string) string { return id + "-score" }

// musicEngineReady says whether this machine can make music (the ACE-Step programs are installed), and why not.
func (h *Handler) musicEngineReady() (bool, string) {
	for _, bin := range []string{"ace-lm", "ace-synth"} {
		if _, err := h.host.LookPath(bin); err != nil {
			return false, fmt.Sprintf("%s is not installed (bash scripts/build-acestep.sh builds it)", bin)
		}
	}
	return true, ""
}

// POST /api/projects/{id}/story/score   {generate: true} | {track, variant?, project} | {file} | {none: true}
//
// What plays under the dialogue (it is mixed lowered while someone speaks). generate makes an instrumental track with the music mode in the project
// `<id>-score`, from a prompt the director writes out of the look and the arc and as long as the film; the run that makes it is in `score.run_id`. Without a
// music engine the film is made without music and the answer says so (`score.left`). track takes a song of a music project, file a music file of this
// project's sources, none no music.
func (h *Handler) handleStoryScore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Generate bool   `json:"generate"`
		Project  string `json:"project"`
		Track    string `json:"track"`
		Variant  int    `json:"variant"`
		File     string `json:"file"`
		None     bool   `json:"none"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "this story has no treatment yet: the score is made from its look and its arc")
		return
	}
	switch {
	case req.None:
		st.Score = nil
	case req.File != "":
		if msg := ownSongSourceProblem(h.ws.SourcesDir(c.id), req.File); msg != "" {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, msg)
			return
		}
		st.Score = &story.Score{File: req.File}
	case req.Track != "":
		if req.Project == "" {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "project is the music project the track is of")
			return
		}
		if _, _, err := h.ws.SongOf(req.Project, req.Track, req.Variant); err != nil {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
			return
		}
		st.Score = &story.Score{Project: req.Project, Track: req.Track, Variant: req.Variant}
	case req.Generate:
		sc, status, err := h.generateScore(w, r, c, st, directorRequest{Provider: req.Provider, Model: req.Model})
		if err != nil {
			if status != 0 {
				api.WriteError(w, status, api.CodeValidation, err.Error())
			}
			return
		}
		st.Score = sc
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "say what plays: generate, track (with project), file or none")
		return
	}
	unlock := c.lock()
	defer unlock()
	cur, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	cur.Score = st.Score
	if err := cur.Save(c.dir); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	h.answerStory(w, c, cur)
}

// generateScore asks the music mode for the score. It answers the error itself when it returns a status; with a status of 0 the answer was written.
func (h *Handler) generateScore(w http.ResponseWriter, r *http.Request, c storyCtx, st story.State, req directorRequest) (*story.Score, int, error) {
	if ready, why := h.musicEngineReady(); !ready {
		return &story.Score{Generate: true, Left: "no music engine: " + why + ". The film is made without music"}, 0, nil
	}
	chat, ctx, done, ok := h.storyWriter(w, r, c, req, "score")
	if !ok {
		return nil, 0, fmt.Errorf("model not available")
	}
	prompt, _ := story.ScorePrompt(ctx, chat, *st.Treatment)
	done()
	shots, _ := storyShots(st)
	secs := story.ScoreSeconds(shots)
	if len(shots) == 0 {
		secs = 60
	}
	id := scoreProjectID(c.id)
	for n := 2; h.ws.ProjectExists(id); n++ { // an earlier score is kept: the new one is another project
		id = fmt.Sprintf("%s-%d", scoreProjectID(c.id), n)
	}
	cfg := config.Config{Project: id, Output: config.Output{Mode: config.ModeMusic}, Defaults: config.Defaults{Music: &config.Music{}},
		Tracks: []config.Track{{ID: "score", Prompt: prompt, Instrumental: true, DurationSeconds: &secs}}}
	raw, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if status, err := h.ws.CreateProjectFromYAML(id, raw); err != nil {
		if status == http.StatusUnprocessableEntity { // the music models are not installed, say
			return &story.Score{Generate: true, Left: "the music mode cannot make it here: " + err.Error() + ". The film is made without music"}, 0, nil
		}
		return nil, status, err
	}
	rec, _, lerr := h.ws.Launch(id, workspace.RunRequest{})
	if lerr != nil {
		return nil, lerr.Status, fmt.Errorf("the score project was made but its run was refused: %s", lerr.Msg)
	}
	return &story.Score{Generate: true, Project: id, Track: "score", Prompt: prompt, RunID: rec.ID}, 0, nil
}

// storyScoreFile resolves the score of a story to a file to copy into the film's sources ("" and a reason when there is none): a generated score is the song
// of its project once the run has made it.
func (h *Handler) storyScoreFile(c storyCtx, sc *story.Score) (name, src, why string) {
	if sc == nil {
		return "", "", ""
	}
	if sc.File != "" {
		return sc.File, filepath.Join(h.ws.SourcesDir(c.id), sc.File), ""
	}
	if sc.Left != "" {
		return "", "", sc.Left
	}
	entry, _, err := h.ws.SongOf(sc.Project, sc.Track, sc.Variant)
	if err != nil {
		if sc.Generate {
			return "", "", fmt.Sprintf("the score is not made yet (run %s): %v", sc.RunID, err)
		}
		return "", "", err.Error()
	}
	return "score" + filepath.Ext(entry.File), filepath.Join(h.ws.ProjectDir(sc.Project), entry.File), ""
}

// storyProjectRequest is the body of POST .../story/project.
type storyProjectRequest struct {
	// DryRun checks the film and answers it without making it.
	DryRun bool `json:"dry_run"`
	// Subtitles puts the dialogue on the screen; Lipsync asks for the lip sync where it can be done (experimental).
	Subtitles bool `json:"subtitles"`
	Lipsync   bool `json:"lipsync"`
	// Speech says who says the lines: "voices" (the default: the voices of the cast, Piper) or "model" (the video model, LTX 2.3: each line is a clip where the
	// person speaks, the voice and the mouth from the same model; it needs no voices and ignores Lipsync).
	Speech string `json:"speech"`
	// ImageModel and RetouchEngine choose the image model and the editing engine ("" the best of this machine).
	ImageModel    string `json:"image_model"`
	RetouchEngine string `json:"retouch_engine"`
	// AnimationEngine is the model that moves the pictures: "ltx-2.3" or "minimax-h3" ("" keeps the project's animation, if it has one).
	AnimationEngine string `json:"animation_engine"`
}

// storyProjectResponse is what the film is answered with.
type storyProjectResponse struct {
	ID           string           `json:"id"`
	Scenes       int              `json:"scenes"`
	Seconds      float64          `json:"seconds"`
	YAML         string           `json:"yaml"`
	Shots        []story.ShotInfo `json:"shots"`
	Warnings     []string         `json:"warnings,omitempty"`
	Subtitles    bool             `json:"subtitles"`
	Score        string           `json:"score,omitempty"`
	ScoreLeftOut string           `json:"score_left_out,omitempty"`
	DryRun       bool             `json:"dry_run,omitempty"`
	// AnimationEngine is the model that moves the film's pictures (empty when the film is not animated).
	AnimationEngine string `json:"animation_engine"`
}

// POST /api/projects/{id}/story/project   {dry_run?, subtitles?, lipsync?, speech?, image_model?, retouch_engine?, animation_engine?}
//
// Makes the film: the project's scenes become the shots (the dialogue is each scene's audio, with the voices of the cast; the picture is redrawn from the
// references of the people in it, in their costume), with the score under the dialogue lowered while someone speaks and, when asked, the dialogue as subtitles.
// Everything must be approved (the treatment, the beats and the cast with its costumes) and every speaker must have an installed voice. Without a score that
// can be had (no music engine, or the run that makes it has not ended) the film is made with the dialogue alone and the answer says so in `score_left_out`.
// The definition the project had is kept as a version.
func (h *Handler) handleStoryProject(w http.ResponseWriter, r *http.Request) {
	var req storyProjectRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
			return
		}
	}
	c, ok := h.storyOf(w, r)
	if !ok {
		return
	}
	unlock := c.lock()
	defer unlock()
	st, ok := h.loadStory(w, c)
	if !ok {
		return
	}
	if st.Treatment == nil || !st.Treatment.Approved || st.Plan == nil || !st.Plan.Approved {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, "the treatment and the beats are not approved yet")
		return
	}
	if err := st.Treatment.CostumesReady(); err != nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, err.Error())
		return
	}
	byModel := false
	switch req.Speech {
	case "", "voices":
	case "model":
		byModel = true
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, `speech must be "voices" or "model"`)
		return
	}
	if !byModel {
		if faults := story.CheckVoices(*st.Treatment, *st.Plan, st.Voices, h.storyVoicesChecked()); len(faults) > 0 {
			api.WriteError(w, http.StatusConflict, api.CodeConflict, strings.Join(faults, "; ")+": choose the voices first")
			return
		}
		// the lines are spoken again where their voice or text changed, so the shots are cut by what the voices really take
		if err := h.measureStory(r.Context(), c, &st); err != nil {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
			return
		}
	}
	switch req.AnimationEngine {
	case "", config.EngineLTX, config.EngineMiniMaxH3:
	default:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("animation_engine must be %q or %q", config.EngineLTX, config.EngineMiniMaxH3))
		return
	}
	cfg, err := h.ws.ProjectConfig(c.id)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	if req.AnimationEngine != "" {
		generation.UseAnimationEngine(cfg, req.AnimationEngine)
	}
	if byModel {
		if err := story.ModelSpeech(cfg); err != nil {
			api.WriteError(w, http.StatusConflict, api.CodeConflict, err.Error())
			return
		}
	}
	filled, err := h.gen.FillEngineWith(cfg, c.id, req.ImageModel)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	retouch, err := h.retouchFor(req.RetouchEngine)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, err.Error())
		return
	}
	// the pictures of the cast and of its costumes go to the sources with names that say what they are
	files := map[string][]byte{}
	copies := map[string]string{}
	names := map[string]string{}
	add := func(rel string) {
		if rel == "" {
			return
		}
		name := strings.ReplaceAll(strings.TrimSuffix(rel, filepath.Ext(rel)), "/", "-") + filepath.Ext(rel)
		names[rel] = name
		copies[name] = filepath.Join(c.dir, filepath.FromSlash(rel))
	}
	for _, m := range st.Treatment.Cast {
		if m.Reference != "" {
			add(director.CastDir + "/" + m.Reference)
		}
	}
	for _, k := range st.Treatment.Costumes {
		if k.Reference != "" {
			add(story.CostumeDir + "/" + k.Reference)
		}
	}
	scoreName, scoreSrc, left := h.storyScoreFile(c, st.Score)
	if scoreName != "" {
		copies[scoreName] = scoreSrc
	}
	film, err := story.Build(story.BuildInput{Base: *cfg, State: st, Measured: st.Measured, Sources: names, Retouch: retouch, Score: scoreName,
		Subtitles: req.Subtitles, Lipsync: req.Lipsync, SpeechByModel: byModel})
	if err != nil {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, err.Error())
		return
	}
	if film.Subtitles != "" {
		files[story.SubtitlesFile] = []byte(film.Subtitles)
	}
	shots, _ := json.MarshalIndent(film.Shots, "", "  ")
	files[clipproject.ShotsFile] = append(shots, '\n')
	raw, err := yaml.Marshal(film.Config)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	for name, src := range copies {
		if _, err := os.Stat(src); err != nil {
			api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("%s is not there: %v", name, err))
			return
		}
	}
	if status, err := h.ws.ApplyStoryFilm(workspace.StoryFilm{ID: c.id, YAML: raw, Files: files, Copies: copies}, req.DryRun); err != nil {
		code := api.CodeValidation
		if status == http.StatusConflict {
			code = api.CodeConflict
		}
		api.WriteError(w, status, code, err.Error())
		return
	}
	if !req.DryRun {
		if err := st.Save(c.dir); err != nil { // the measured times
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
			return
		}
	}
	engine := ""
	if a := cfg.Defaults.Animate; a != nil {
		engine = a.Engine
	}
	res := storyProjectResponse{AnimationEngine: engine, ID: c.id, Scenes: len(film.Config.Scenes), YAML: string(raw), Shots: film.Shots, Warnings: append(filled, film.Warnings...),
		Subtitles: film.Subtitles != "", Score: scoreName, ScoreLeftOut: left, DryRun: req.DryRun}
	for _, s := range film.Shots {
		res.Seconds = s.End
	}
	if left != "" {
		res.Warnings = append(res.Warnings, "score: "+left)
	}
	api.WriteJSON(w, http.StatusOK, res)
}

// retouchFor is the editing model of an engine for the film, or nil when none is installed (a film with no costumes and no references needs none).
func (h *Handler) retouchFor(engine string) (*config.Retouch, error) {
	fn := h.retouchDefaults
	if fn == nil {
		fn = h.gen.RetouchEngine
	}
	return fn(engine)
}
