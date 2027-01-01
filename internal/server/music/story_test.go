package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gopkg.in/yaml.v3"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/director"
	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/story"
)

// storyModel answers like a model that follows the formats of the story: the treatment, the beats and the prompts of the shots it is asked about.
type storyModel struct {
	treatments, beats, prompts, scores int
	beatsReply                         string
	seen                               []string
}

const storyTreatment = `{"logline": "Two siblings find a letter and walk to the pier.", "look": {"palette": "warm greys", "lens": "35 mm", "era": "today", "grain": "film grain"},
 "arc": "From doubt to relief.", "cast": [{"name": "Luna", "gender": "female", "description": "a girl of ten with a yellow raincoat"}, {"name": "Teo", "gender": "male", "description": "her older brother in a grey hoodie"}],
 "places": ["a hallway at night", "the pier in the rain"],
 "costumes": [{"member": "Luna", "place": "the pier in the rain", "look": "a yellow raincoat"}]}`

const storyBeats = `{"beats": [
 {"place": 0, "who": ["Luna", "Teo"], "action": "Luna finds the letter and Teo reads over her shoulder.", "lines": [{"who": "Luna", "text": "¿Quién ha dejado esto aquí en la puerta?"}, {"who": "Teo", "text": "No lo sé, ábrelo."}]},
 {"place": 1, "who": ["Luna"], "action": "Luna on the pier.", "lines": [{"who": "Luna", "text": "No ha venido nadie."}]},
 {"place": 1, "who": ["Luna"], "action": "The rain on the empty pier.", "seconds": 5}]}`

func (m *storyModel) Chat(_ context.Context, system, user string, _ int) (string, error) {
	m.seen = append(m.seen, system)
	switch {
	case strings.Contains(system, "logline"):
		m.treatments++
		return storyTreatment, nil
	case strings.Contains(system, "scenes of a short film"):
		m.beats++
		if m.beatsReply != "" {
			return m.beatsReply, nil
		}
		return storyBeats, nil
	case strings.Contains(system, "composer"):
		m.scores++
		return `{"prompt": "soft piano and strings, slow, instrumental"}`, nil
	case strings.Contains(system, "for each shot"):
		m.prompts++
		var shots []string
		for _, id := range regexp.MustCompile(`- id (b\d+[a-z]?):`).FindAllStringSubmatch(user, -1) {
			who := regexp.MustCompile(`id ` + id[1] + `: place "[^"]*"; people ([^;]*);`).FindStringSubmatch(user)
			cast := "[]"
			if who != nil && strings.TrimSpace(who[1]) != "" {
				var names []string
				for _, n := range strings.Split(who[1], ",") {
					names = append(names, strconv.Quote(strings.TrimSpace(n)))
				}
				cast = "[" + strings.Join(names, ",") + "]"
			}
			shots = append(shots, fmt.Sprintf(`{"id": %q, "image_prompt": "a medium shot of the scene %s", "video_prompt": "a slow push-in", "camera": "static", "shot_size": "medium", "cast": %s}`, id[1], id[1], cast))
		}
		return `{"shots": [` + strings.Join(shots, ",") + `]}`, nil
	}
	return "", errors.New("unexpected system prompt")
}

// storyProject makes a video project with the models and the voices of a machine and the pieces the story flow needs: the model, the voices (one without a
// gender in its card, a female and a male), fake Piper and ffprobe, and the seams of the image and editing models.
func storyProject(t *testing.T) (*testServer, *storyModel, string) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s, _ := newProjectsServer(t)
	root, _ := os.Getwd()
	for _, f := range []string{"models/m.safetensors", "models/k.gguf", "models/ae.safetensors", "models/c.safetensors", "models/t.safetensors"} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(root, f), []byte("stub"), 0o644)
	}
	os.MkdirAll(filepath.Join(root, "voices"), 0o755)
	for name, lang := range map[string]string{"es_ES-davefx-medium": "es_ES", "es_AR-daniela-high": "es_AR", "es_MX-ald-medium": "es_MX", "en_US-amy-medium": "en_US"} {
		os.WriteFile(filepath.Join(root, "voices", name+".onnx"), []byte("stub"), 0o644)
		os.WriteFile(filepath.Join(root, "voices", name+".onnx.json"), []byte(`{"language":{"code":"`+lang+`"},"num_speakers":1}`), 0o644)
	}
	model := &storyModel{}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	s.castPicture = func(context.Context, string, string, int64, string) ([]byte, string, error) {
		return castPNG(32, 48), "the-default", nil
	}
	s.retouchDefaults = func(string) (*config.Retouch, error) {
		return &config.Retouch{ModelSet: config.ModelSet{DiffusionModel: "models/k.gguf", VAE: "models/ae.safetensors", ClipL: "models/c.safetensors", T5XXL: "models/t.safetensors"}}, nil
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case "piper":
			return runner.ScriptedResult{Stdout: append([]byte("RIFF"), inv.Stdin...)}
		case "ffprobe":
			data, _ := os.ReadFile(inv.Args[len(inv.Args)-1])
			return runner.ScriptedResult{Stdout: []byte(fmt.Sprintf(`{"format":{"duration":"%.2f"}}`, float64(len(data))/10))}
		}
		return runner.ScriptedResult{}
	})
	s.MediaRunner = fr
	s.Look = func(n string) (string, error) {
		if strings.HasPrefix(n, "ace-") {
			return "", errors.New("not installed")
		}
		return "/fake/" + n, nil
	}
	createProject(t, s, "film")
	return s, model, "/api/projects/film/story"
}

// keepSample writes an answer under the folder the STORY_SAMPLES variable names (the sample answers are made this way, from the real
// handlers with a scripted model); without the variable it does nothing.
func keepSample(t *testing.T, name string, body []byte) {
	t.Helper()
	dir := os.Getenv("STORY_SAMPLES")
	if dir == "" {
		return
	}
	var pretty any
	if json.Unmarshal(body, &pretty) != nil {
		return
	}
	out, _ := json.MarshalIndent(pretty, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, "story-"+name+".json"), append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// storyDo sends a request and decodes the view the story answers.
func storyDo(t *testing.T, s *testServer, method, path string, body any, want int) storyView {
	t.Helper()
	rec := doJSON(t, s.Handler(), method, path, body)
	if rec.Code != want {
		t.Fatalf("%s %s: %d (want %d) %s", method, path, rec.Code, want, rec.Body)
	}
	var v storyView
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	keepSample(t, strings.ToLower(method)+"-"+strings.NewReplacer("/api/projects/film/story", "", "/", "-").Replace(path[len("/api/projects/film/story"):]+"-"+v.Next), rec.Body.Bytes())
	return v
}

// storyToCast walks the story to its approved beats.
func storyToCast(t *testing.T, s *testServer, base string) storyView {
	t.Helper()
	v := storyDo(t, s, http.MethodPost, base, map[string]any{"text": "Luna finds a letter under the door and goes to the pier with Teo.", "mode": "narrative", "language": "es"}, http.StatusOK)
	if v.Next != "approve-treatment" || v.Treatment == nil || v.Treatment.Approved || len(v.Treatment.Cast) != 2 || v.Treatment.Genders["Teo"] != "male" {
		t.Fatalf("treatment: next %q %+v", v.Next, v.Treatment)
	}
	tr := *v.Treatment
	tr.Approved = true
	v = storyDo(t, s, http.MethodPut, base+"/treatment", tr, http.StatusOK)
	if v.Next != "beats" || !v.Treatment.Approved {
		t.Fatalf("approved treatment: %q", v.Next)
	}
	v = storyDo(t, s, http.MethodPost, base+"/beats", map[string]any{}, http.StatusOK)
	if v.Next != "approve-beats" || v.Plan == nil || len(v.Plan.Beats) != 3 || len(v.Faults) != 0 {
		t.Fatalf("beats: %q %+v faults %v", v.Next, v.Plan, v.Faults)
	}
	return storyDo(t, s, http.MethodPut, base+"/beats", map[string]any{"beats": v.Plan.Beats, "approved": true}, http.StatusOK)
}

func TestStory_FromAStoryToTheFilm(t *testing.T) {
	s, model, base := storyProject(t)
	v := storyToCast(t, s, base)
	if v.Next != "cast" || len(v.Shots) != 3 {
		t.Fatalf("approved beats: %q %d shots", v.Next, len(v.Shots))
	}
	// the voices: each member a voice of the language that the story's gender and the voices' cards agree on
	vv := storyDo(t, s, http.MethodPost, base+"/voices", nil, http.StatusOK)
	var voices storyVoicesView
	rec := doJSON(t, s.Handler(), http.MethodGet, base+"/voices", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &voices)
	_ = vv
	byName := map[string]storyMemberVoice{}
	for _, m := range voices.Members {
		byName[m.Name] = m
	}
	if byName["Luna"].Voice == nil || !strings.Contains(byName["Luna"].Voice.Voice, "daniela") || byName["Teo"].Voice == nil || !strings.Contains(byName["Teo"].Voice.Voice, "ald") {
		t.Fatalf("voices by gender: %+v", voices.Members)
	}
	if len(voices.Offered.Female) != 1 || len(voices.Offered.Male) != 1 || len(voices.Offered.Unspoken) != 1 || byName["Luna"].Sample != "¿Quién ha dejado esto aquí en la puerta?" {
		t.Errorf("offered %+v samples %+v", voices.Offered, voices.Members)
	}
	// a voice that is not installed is refused, and the person's choice goes through
	storyDo(t, s, http.MethodPut, base+"/voices", map[string]any{"voices": map[string]any{"Luna": map[string]any{"voice": "voices/es_ES-nope.onnx"}}}, http.StatusUnprocessableEntity)
	storyDo(t, s, http.MethodPut, base+"/voices", map[string]any{"voices": map[string]any{
		"Luna": map[string]any{"voice": "voices/es_AR-daniela-high.onnx"}, "Teo": map[string]any{"voice": "voices/es_ES-davefx-medium.onnx"}}}, http.StatusOK)
	// the cast, its costume and their approval
	for _, name := range []string{"Luna", "Teo"} {
		storyDo(t, s, http.MethodPost, base+"/cast/"+name+"/reference", nil, http.StatusOK)
	}
	storyDo(t, s, http.MethodPost, base+"/cast/approve", nil, http.StatusUnprocessableEntity) // Luna's costume has no picture yet
	var redrawn []string
	s.storyRedraw = func(_ context.Context, ref []byte, instruction string, seed int64, _ string) ([]byte, error) {
		redrawn = append(redrawn, fmt.Sprintf("%d:%s", seed, instruction))
		return castPNG(32, 48), nil
	}
	v = storyDo(t, s, http.MethodPost, base+"/costumes", nil, http.StatusOK)
	if len(redrawn) != 1 || !strings.Contains(redrawn[0], "a yellow raincoat") || !strings.HasPrefix(redrawn[0], strconv.Itoa(clipprojectSeed("Luna"))+":") {
		t.Fatalf("the costume is drawn once with Luna's seed: %v", redrawn)
	}
	storyDo(t, s, http.MethodPost, base+"/costumes", nil, http.StatusOK)
	if len(redrawn) != 1 {
		t.Errorf("the same costume is not drawn again: %v", redrawn)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, base+"/costumes/"+v.Treatment.Costumes[0].Reference, nil); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "image/png") {
		t.Errorf("the picture of the costume: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	v = storyDo(t, s, http.MethodPost, base+"/cast/approve", nil, http.StatusOK)
	if v.Next != "prompts" || !v.Treatment.CastApproved {
		t.Fatalf("after the cast: %q", v.Next)
	}
	// the prompts of each shot
	v = storyDo(t, s, http.MethodPost, base+"/prompts", map[string]any{}, http.StatusOK)
	if v.Next != "project" || len(v.Prompts) != 3 || model.prompts != 1 || !strings.Contains(v.Prompts["b01"].ImagePrompt, "warm greys") {
		t.Fatalf("prompts: %q %d %+v", v.Next, model.prompts, v.Prompts)
	}
	// editing one by hand marks it as the person's; a missing shot is a 404
	v = storyDo(t, s, http.MethodPut, base+"/prompts/b02", map[string]any{"image_prompt": "Luna, close on her face, rain"}, http.StatusOK)
	if v.Prompts["b02"].By != director.ByUser || !strings.HasPrefix(v.Prompts["b02"].ImagePrompt, "Luna, close on her face, rain") {
		t.Errorf("%+v", v.Prompts["b02"])
	}
	storyDo(t, s, http.MethodPut, base+"/prompts/b09", map[string]any{"image_prompt": "x"}, http.StatusNotFound)
	// the score: with no music engine the film is made without music and says so
	v = storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"generate": true}, http.StatusOK)
	if v.Score == nil || !strings.Contains(v.Score.Left, "no music engine") {
		t.Fatalf("score: %+v", v.Score)
	}
	// the film
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"subtitles": true, "dry_run": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("dry run: %d %s", rec.Code, rec.Body)
	}
	if def, _ := s.Workspace.ProjectDefinition("film"); strings.Contains(string(def), "lines:") {
		t.Fatal("a dry run changes nothing")
	}
	// the model says the lines (LTX 2.3): a word that is not one of the two is refused, and with the engine not installed the film says so and changes nothing
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"speech": "robot", "dry_run": true}); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown speech: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"speech": "model", "dry_run": true}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "ltx-2.3") {
		t.Errorf("the model speaks with LTX, which is not installed here: %d %s", rec.Code, rec.Body)
	}
	// the engine that moves the pictures is chosen by the call: another word is a 400 that names the two, an engine that is not installed is a 422 with its name,
	// and the model cannot say the lines with MiniMax H3 (409); none of them changes the project
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"animation_engine": "wan", "dry_run": true}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "minimax-h3") || !strings.Contains(rec.Body.String(), "ltx-2.3") {
		t.Errorf("an unknown animation engine: %d %s", rec.Code, rec.Body)
	}
	for _, engine := range []string{"minimax-h3", "ltx-2.3"} {
		if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"animation_engine": engine, "dry_run": true}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), engine) {
			t.Errorf("%s is not installed here: %d %s", engine, rec.Code, rec.Body)
		}
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"animation_engine": "minimax-h3", "speech": "model", "dry_run": true}); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ltx-2.3") {
		t.Errorf("MiniMax H3 does not say the lines: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"subtitles": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("project: %d %s", rec.Code, rec.Body)
	}
	keepSample(t, "post-project", rec.Body.Bytes())
	if rec := doJSON(t, s.Handler(), http.MethodGet, base+"/voices", nil); rec.Code == http.StatusOK {
		keepSample(t, "get-voices", rec.Body.Bytes())
	}
	var out storyProjectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.AnimationEngine != "" {
		t.Errorf("a film that is not animated names no engine: %q", out.AnimationEngine)
	}
	if out.Scenes != 3 || !out.Subtitles || out.Score != "" || !strings.Contains(out.ScoreLeftOut, "no music engine") || !strings.Contains(strings.Join(out.Warnings, "\n"), "score: no music engine") {
		t.Errorf("answer: %+v", out)
	}
	// a project that animates without writing the engine animates with Wan, and the answer says so
	plain, _ := s.Workspace.ProjectDefinition("film")
	wanCfg, err := config.LoadBytes(plain)
	if err != nil {
		t.Fatal(err)
	}
	wanCfg.Defaults.Animate = &config.Animate{Frames: 17, DiffusionModel: "models/k.gguf", T5XXL: "models/t.safetensors", VAE: "models/ae.safetensors"}
	animated, _ := yaml.Marshal(wanCfg)
	if err := s.Workspace.SaveProjectDefinition("film", animated, "test"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, base+"/project", map[string]any{"dry_run": true})
	var wan storyProjectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &wan)
	if rec.Code != http.StatusOK || wan.AnimationEngine != config.EngineWan {
		t.Errorf("a film moved by Wan: %d %q %s", rec.Code, wan.AnimationEngine, rec.Body)
	}
	if err := s.Workspace.SaveProjectDefinition("film", plain, "test"); err != nil {
		t.Fatal(err)
	}
	def, _ := s.Workspace.ProjectDefinition("film")
	cfg, err := config.LoadBytes(def)
	if err != nil || len(cfg.Scenes) != 3 || len(cfg.Scenes[0].Lines) != 2 || cfg.Scenes[0].Lines[0].Voice != "voices/es_AR-daniela-high.onnx" || cfg.Scenes[0].Lines[1].Voice != "voices/es_ES-davefx-medium.onnx" || cfg.BGM != nil || cfg.Subtitles == nil {
		t.Fatalf("the project: %v\n%s", err, def)
	}
	if cfg.Scenes[1].Retouch != "costumes-"+strings.TrimSuffix(v.Treatment.Costumes[0].Reference, ".png")+".png" || cfg.Scenes[2].SilenceSeconds == nil {
		t.Errorf("the pier scene redraws Luna in her costume and the last is silent: %+v %+v", cfg.Scenes[1], cfg.Scenes[2])
	}
	for _, f := range []string{"dialogue.ass", "shots.json", "cast-luna.png", cfg.Scenes[1].Retouch} {
		if _, err := os.Stat(filepath.Join(s.ProjectsDir, "film", "sources", f)); err != nil {
			t.Errorf("sources/%s: %v", f, err)
		}
	}
}

func clipprojectSeed(name string) int { return clipproject.MemberSeed(name) }

func TestStory_TheStepsAreGatedByTheApprovals(t *testing.T) {
	s, _, base := storyProject(t)
	storyDo(t, s, http.MethodPost, base+"/beats", map[string]any{}, http.StatusConflict) // no treatment
	storyDo(t, s, http.MethodPost, base+"/voices", nil, http.StatusConflict)
	storyDo(t, s, http.MethodPost, base+"/prompts", map[string]any{}, http.StatusConflict)
	storyDo(t, s, http.MethodPost, base+"/project", map[string]any{}, http.StatusConflict)
	storyDo(t, s, http.MethodPost, base, map[string]any{"text": "", "mode": "narrative", "language": "es"}, http.StatusUnprocessableEntity)
	storyDo(t, s, http.MethodPost, base, map[string]any{"text": "x", "mode": "timed", "seconds": 3, "language": "es"}, http.StatusUnprocessableEntity)
	// a project that is not a video one is refused
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/nope/story", nil)
	if rec.Code != http.StatusNotFound {
		t.Errorf("no such project: %d", rec.Code)
	}
	v := storyToCast(t, s, base)
	// the beats cannot be approved with faults: a line by someone who is not in the beat
	bad := v.Plan.Beats
	bad[1].Lines = []story.Line{{Who: "Teo", Text: "Hola."}}
	rec = doJSON(t, s.Handler(), http.MethodPut, base+"/beats", map[string]any{"beats": bad, "approved": true})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "who is not in the scene") {
		t.Errorf("approving beats with a fault: %d %s", rec.Code, rec.Body)
	}
	v = storyDo(t, s, http.MethodPut, base+"/beats", map[string]any{"beats": bad}, http.StatusOK)
	if v.Plan.Approved || len(v.Plan.Beats[1].Review) == 0 || len(v.Faults) == 0 || v.Plan.By != director.ByUser {
		t.Errorf("saved without approval, with the fault in the beat: %+v", v.Plan)
	}
}

func TestStory_ATimedStoryIsAskedAgainOnceWhenItIsTooLong(t *testing.T) {
	s, model, base := storyProject(t)
	model.beatsReply = storyBeats // about 12 s of film, asked for 30
	storyDo(t, s, http.MethodPost, base, map[string]any{"text": "A letter.", "mode": "timed", "seconds": 30, "language": "es"}, http.StatusOK)
	v := storyDo(t, s, http.MethodGet, base, nil, http.StatusOK)
	tr := *v.Treatment
	tr.Approved = true
	storyDo(t, s, http.MethodPut, base+"/treatment", tr, http.StatusOK)
	v = storyDo(t, s, http.MethodPost, base+"/beats", map[string]any{}, http.StatusOK)
	if model.beats != 2 || !strings.Contains(v.Plan.Note, "add up to") || len(v.Faults) == 0 {
		t.Errorf("asked %d times, note %q faults %v", model.beats, v.Plan.Note, v.Faults)
	}
}

func TestStory_TheScoreIsChosenOrMadeOrLeftOut(t *testing.T) {
	s, model, base := storyProject(t)
	storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"none": true}, http.StatusConflict) // nothing to base it on yet
	storyToCast(t, s, base)
	storyDo(t, s, http.MethodPost, base+"/score", map[string]any{}, http.StatusBadRequest)
	storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"file": "../x.mp3"}, http.StatusUnprocessableEntity)
	storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"track": "t1", "project": "nope"}, http.StatusUnprocessableEntity)
	if v := storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"none": true}, http.StatusOK); v.Score != nil {
		t.Errorf("none: %+v", v.Score)
	}
	// the engines are there but not their models: the film is made without music, with the reason
	s.Look = fakeLook
	if v := storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"generate": true}, http.StatusOK); v.Score == nil || !strings.Contains(v.Score.Left, "not found in models/music") || s.Workspace.ProjectExists("film-score") {
		t.Fatalf("without the music models: %+v", v.Score)
	}
	root, _ := os.Getwd()
	os.MkdirAll(filepath.Join(root, "models", "music"), 0o755)
	for _, f := range []string{"acestep-v15-xl-turbo-Q8_0.gguf", "acestep-5Hz-lm-1.7B-Q8_0.gguf", "Qwen3-Embedding-0.6B-Q8_0.gguf", "vae-music.gguf"} {
		os.WriteFile(filepath.Join(root, "models", "music", f), []byte("stub"), 0o644)
	}
	// with the engines installed the score is a track of its own project, written by the director, and its run is in the answer
	v := storyDo(t, s, http.MethodPost, base+"/score", map[string]any{"generate": true}, http.StatusOK)
	if v.Score == nil || v.Score.Left != "" || v.Score.Project != "film-score" || v.Score.Track != "score" || v.Score.RunID == "" || model.scores != 2 || !strings.Contains(v.Score.Prompt, "piano") {
		t.Fatalf("generate: %+v (asked %d)", v.Score, model.scores)
	}
	if def, err := s.Workspace.ProjectDefinition("film-score"); err != nil || !strings.Contains(string(def), "instrumental") {
		t.Errorf("the score project: %v\n%s", err, def)
	}
	// until the run has made the song, the film is made without music and says so
	cfg, _ := s.Workspace.ProjectConfig("film")
	_ = cfg
	if name, _, why := s.mHandler.storyScoreFile(storyCtx{id: "film"}, v.Score); name != "" || !strings.Contains(why, "not made yet") {
		t.Errorf("the song is not there yet: %q %q", name, why)
	}
}

func TestStory_StartingFromScratchThrowsTheStoryAway(t *testing.T) {
	s, _, base := storyProject(t)
	// no story yet: 204 all the same, and as many times as asked
	for i := 0; i < 2; i++ {
		if rec := doJSON(t, s.Handler(), http.MethodDelete, base, nil); rec.Code != http.StatusNoContent {
			t.Fatalf("deleting a story that is not there: %d %s", rec.Code, rec.Body)
		}
	}
	v := storyToCast(t, s, base)
	if v.Next != "cast" || v.Treatment == nil {
		t.Fatalf("the story is at the cast: %q", v.Next)
	}
	dir := filepath.Join(s.ProjectsDir, "film", "story")
	if _, err := os.Stat(filepath.Join(dir, "story.json")); err != nil {
		t.Fatal(err)
	}
	// the work of a model on the story keeps it from being thrown away
	directingNow.Store(dir, &directWork{task: "beats", started: time.Now()})
	if rec := doJSON(t, s.Handler(), http.MethodDelete, base, nil); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "is being written") {
		t.Errorf("while a model writes: %d %s", rec.Code, rec.Body)
	}
	directingNow.Delete(dir)
	if _, err := os.Stat(filepath.Join(dir, "story.json")); err != nil {
		t.Fatal("the refused deletion changed nothing")
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, base, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("the story folder goes with the story")
	}
	if _, busy := directingNow.Load(dir); busy {
		t.Error("the deletion does not leave the story marked as being written")
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, base, nil)
	var after storyView
	_ = json.Unmarshal(rec.Body.Bytes(), &after)
	if rec.Code != http.StatusOK || after.Next != "story" || after.Input != nil || after.Treatment != nil {
		t.Errorf("a blank story: %d %q %+v", rec.Code, after.Next, after)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, "/api/projects/nope/story", nil); rec.Code != http.StatusNotFound {
		t.Errorf("no such project: %d", rec.Code)
	}
}
