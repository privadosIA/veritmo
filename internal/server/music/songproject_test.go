package music

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/clipproject"
	"veritmo/internal/music/director"
	"veritmo/internal/music/songmap"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/config"
	"veritmo/internal/server/modelcat"
	"veritmo/internal/server/workspace"
)

const songProjectBase = `project: clip
output:
  mode: video
  file: out/clip.mp4
defaults:
  resolution: 160x90
  fps: 5
  animate:
    engine: ltx-2.3
    frames: 121
scenes:
  - id: placeholder
    prompt: x
`

type songProjectOut struct {
	ID       string   `json:"id"`
	YAML     string   `json:"yaml"`
	Warnings []string `json:"warnings"`
	Lyrics   bool     `json:"lyrics_file"`
	Pieces   []struct {
		N      int      `json:"n"`
		Kind   string   `json:"kind"`
		Lyrics string   `json:"lyrics"`
		Scenes []string `json:"scenes"`
		Frames int      `json:"frames"`
		Parts  int      `json:"parts"`
	} `json:"pieces"`
	Shots []clipproject.Shot `json:"shots"`
}

func TestSongProject_EachPieceBecomesScenesOfItsExactLength(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return &scriptedDirector{version: 1}, nil }
	post := func(path string, body any) (int, []byte) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+path, body)
		return rec.Code, rec.Body.Bytes()
	}
	// not chopped yet
	if code, _ := post("/project", map[string]any{"id": "clip", "yaml": songProjectBase}); code != http.StatusNotFound {
		t.Errorf("before the chop: %d", code)
	}
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	n := len(chopped.Manifest.Pieces)
	code, raw := post("/treatment", map[string]any{})
	var d directionResponse
	_ = json.Unmarshal(raw, &d)
	tr := *d.Direction.Treatment
	tr.Approved = true
	if rec := doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if code, raw = post("/prompts", map[string]any{}); code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}

	// a dry run answers without making anything (with the files of the animation engine in place: without them it is refused, as the real one is)
	// (a project reaches the shared models/ folder of the server's directory through a link: this one is a folder with stubs)
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "models", "video"), 0o755); err != nil {
		t.Fatal(err)
	}
	withModels := songProjectBase
	for _, f := range []string{"diffusion_model", "llm", "vae", "audio_vae", "connectors"} {
		rel := filepath.Join("models", "video", f+".bin")
		if err := os.WriteFile(filepath.Join(root, rel), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
		withModels = strings.Replace(withModels, "    frames: 121\n", "    frames: 121\n    "+f+": "+rel+"\n", 1)
	}
	code, raw = post("/project", map[string]any{"yaml": withModels, "dry_run": true, "lyrics": "subtitle"})
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	var out songProjectOut
	_ = json.Unmarshal(raw, &out)
	if len(out.Pieces) != n || out.ID != "" || strings.Contains(out.YAML, "placeholder") {
		t.Fatalf("%d pieces of %d, id %q\n%s", len(out.Pieces), n, out.ID, out.YAML)
	}
	if s.ws.ProjectExists("clip") {
		t.Fatal("a dry run made the project")
	}
	cfg, err := config.LoadBytes([]byte(out.YAML))
	if err != nil || len(cfg.Scenes) < n || cfg.BGM == nil || cfg.Defaults.FPS != 5 {
		t.Fatalf("%v\n%s", err, out.YAML)
	}
	for _, sc := range cfg.Scenes {
		if !sc.Animate || sc.Animation == nil || sc.Animation.Frames%8 != 1 {
			t.Errorf("scene %s: %+v is not on the 8k+1 grid of LTX-2.3", sc.ID, sc.Animation)
		}
	}

	// what the creation refuses, the dry run refuses too, with the same status and message
	for name, body := range map[string]map[string]any{
		"no output file":            {"yaml": strings.Replace(songProjectBase, "  file: out/clip.mp4\n", "", 1)},
		"no animation engine files": {"yaml": songProjectBase},
		"no clip":                   {"yaml": withModels, "pieces": map[string]any{"1": map[string]any{"kind": "clip", "clip": "gone.mp4"}}},
	} {
		dry := map[string]any{"dry_run": true}
		real := map[string]any{"id": "parity"}
		for k, v := range body {
			dry[k], real[k] = v, v
		}
		dryCode, dryRaw := post("/project", dry)
		realCode, realRaw := post("/project", real)
		if dryCode == http.StatusOK || dryCode != realCode {
			t.Errorf("%s: dry run %d, real %d\n%s\n%s", name, dryCode, realCode, dryRaw, realRaw)
		}
		if dryCode == http.StatusUnprocessableEntity && string(dryRaw) != string(realRaw) {
			t.Errorf("%s: the dry run says %s, the real one %s", name, dryRaw, realRaw)
		}
	}
	if s.ws.ProjectExists("parity") {
		t.Error("a refused creation left a project")
	}

	// the real one: the project, with the song and the lyrics file in its sources
	// (pictures with a slow camera: the models an animation needs are not in a test machine)
	pictures := map[string]any{}
	for i := 1; i <= n; i++ {
		pictures[strconv.Itoa(i)] = map[string]any{"kind": "picture"}
	}
	// (a base with no animation engine: a picture longer than 4 s is then cut into shots instead of being animated)
	noEngine := strings.Replace(songProjectBase, "  animate:\n    engine: ltx-2.3\n    frames: 121\n", "", 1)
	// (a client that is not a name is refused and makes nothing)
	if code, _ = post("/project", map[string]any{"id": "bad-client", "yaml": noEngine, "client": "Bad Name"}); code != http.StatusUnprocessableEntity || s.ws.ProjectExists("bad-client") {
		t.Errorf("a bad client: %d", code)
	}
	if code, raw = post("/project", map[string]any{"id": "clip", "yaml": noEngine, "lyrics": "subtitle", "pieces": pictures, "client": "video-studio"}); code != http.StatusCreated {
		t.Fatalf("%d %s", code, raw)
	}
	_ = json.Unmarshal(raw, &out)
	if out.ID != "clip" || !s.ws.ProjectExists("clip") {
		t.Fatalf("%+v", out)
	}
	// the project knows the song it was made from and who asked for it: the listing shows both and filters by the song
	var one workspace.ProjectSummary
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/clip", nil); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &one) != nil ||
		one.Client != "video-studio" || one.Song == nil || one.Song.Project != "songs" || one.Song.Track != "night_drive" || one.Song.Variant != 0 {
		t.Errorf("GET project: %d %+v %+v", rec.Code, one, one.Song)
	}
	listed := func(query string) (ids []string, code int) {
		var list []workspace.ProjectSummary
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects"+query, nil)
		_ = json.Unmarshal(rec.Body.Bytes(), &list)
		for _, p := range list {
			ids = append(ids, p.ID)
		}
		return ids, rec.Code
	}
	if ids, code := listed("?song_project=songs&song_track=night_drive&song_variant=0"); code != http.StatusOK || len(ids) != 1 || ids[0] != "clip" {
		t.Errorf("the videos of the song: %d %v", code, ids)
	}
	for _, q := range []string{"?song_project=songs&song_track=night_drive&song_variant=1", "?song_project=other", "?song_track=nothing"} {
		if ids, code := listed(q); code != http.StatusOK || len(ids) != 0 {
			t.Errorf("%s: %d %v", q, code, ids)
		}
	}
	if _, code := listed("?song_variant=x"); code != http.StatusBadRequest {
		t.Errorf("a bad variant: %d", code)
	}
	// (the test song has no words heard, so there is no lyrics file: clipproject's tests cover the text)
	if out.Lyrics {
		t.Error("a lyrics file without words")
	}
	for _, f := range []string{"song.mp3"} {
		if _, err := os.Stat(filepath.Join(s.ws.ProjectDir("clip"), "sources", f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	// the same id twice, a bad piece, a bad mode
	if code, _ = post("/project", map[string]any{"id": "clip", "yaml": songProjectBase}); code != http.StatusConflict {
		t.Errorf("twice: %d", code)
	}
	for name, body := range map[string]map[string]any{
		"no yaml mode": {"id": "c2", "yaml": "project: x\noutput:\n  mode: images\n  file: out/x.png\n"},
		"bad lyrics":   {"id": "c3", "yaml": songProjectBase, "lyrics": "loud"},
		"bad piece":    {"id": "c4", "yaml": songProjectBase, "pieces": map[string]any{"99": map[string]any{}}},
		"not a number": {"id": "c5", "yaml": songProjectBase, "pieces": map[string]any{"x": map[string]any{}}},
		"no clip":      {"id": "c6", "yaml": songProjectBase, "pieces": map[string]any{"1": map[string]any{"kind": "clip", "clip": "gone.mp4"}}},
	} {
		if code, raw := post("/project", body); code < 400 || s.ws.ProjectExists(body["id"].(string)) {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
}

// A piece that has no prompts (its cuts changed and it is a new piece) is asked of the director when the project is made: the fallback is not what a
// person with a model gets.
func TestSongProject_APieceWithoutPromptsIsAskedOfTheDirectorNotMadeFromTheFallback(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	model := &scriptedDirector{version: 1}
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return model, nil }
	post := func(path string, body any) (int, []byte) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+path, body)
		return rec.Code, rec.Body.Bytes()
	}
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	_, raw := post("/treatment", map[string]any{})
	var d directionResponse
	_ = json.Unmarshal(raw, &d)
	tr := *d.Direction.Treatment
	tr.Approved = true
	if rec := doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if code, raw := post("/prompts", map[string]any{}); code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "models", "video"), 0o755); err != nil {
		t.Fatal(err)
	}
	yaml := songProjectBase
	for _, f := range []string{"diffusion_model", "llm", "vae", "audio_vae", "connectors"} {
		rel := filepath.Join("models", "video", f+".bin")
		if err := os.WriteFile(filepath.Join(root, rel), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
		yaml = strings.Replace(yaml, "    frames: 121\n", "    frames: 121\n    "+f+": "+rel+"\n", 1)
	}
	// the prompts of piece 2 are gone
	got := chopped.Manifest.Pieces[1]
	dir := filepath.Join(s.ws.ProjectDir("songs"), filepath.FromSlash(chopped.Folder))
	dr, err := director.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var kept []director.Entry
	for _, e := range dr.Pieces {
		if e.FromSample != got.FromSample || e.ToSample != got.ToSample {
			kept = append(kept, e)
		}
	}
	dr.Pieces = kept
	if err := dr.Save(dir); err != nil {
		t.Fatal(err)
	}
	asked := len(model.asked)
	code, raw := post("/project", map[string]any{"yaml": yaml, "dry_run": true})
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	var out songProjectOut
	_ = json.Unmarshal(raw, &out)
	for _, w := range out.Warnings {
		if strings.Contains(w, "no prompts from the director") {
			t.Errorf("the piece was made from the fallback: %v", out.Warnings)
		}
	}
	// asked for that piece only (a batch the checks send back is asked once more)
	if len(model.asked) == asked {
		t.Fatal("the director was not asked")
	}
	for _, q := range model.asked[asked:] {
		if m := askedPiece.FindAllStringSubmatch(q, -1); len(m) != 1 || m[0][1] != strconv.Itoa(got.N) {
			t.Errorf("the director was asked for %v, want only piece %d", m, got.N)
		}
	}
	if after, _ := director.Load(dir); len(after.Pieces) != len(dr.Pieces)+1 {
		t.Errorf("the prompts that were written were not kept: %d entries, want %d", len(after.Pieces), len(dr.Pieces)+1)
	}
}

// A base that only names the engine is made like the rest: its model files and its output are the installed ones, and the answer says so.
func TestSongProject_ABaseThatOnlyNamesTheEngineIsCompletedWithTheInstalledFiles(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	s.directorSeam = func(context.Context, string) (director.Chatter, error) { return &scriptedDirector{version: 1}, nil }
	post := func(path string, body any) (int, []byte) {
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+path, body)
		return rec.Code, rec.Body.Bytes()
	}
	chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	code, raw := post("/treatment", map[string]any{})
	var d directionResponse
	_ = json.Unmarshal(raw, &d)
	tr := *d.Direction.Treatment
	tr.Approved = true
	if rec := doJSON(t, s.Handler(), http.MethodPut, chopPath+"/treatment", tr); rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if code, raw = post("/prompts", map[string]any{}); code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	root := t.TempDir()
	t.Chdir(root)
	if err := os.MkdirAll(filepath.Join(root, "models", "video"), 0o755); err != nil {
		t.Fatal(err)
	}
	ltx := modelcat.Entry{ID: "ltx", Kind: "video", Name: "LTX", Installed: true}
	for _, role := range []string{"model", "text_encoder", "vae", "audio_vae", "connectors"} {
		name := role + ".gguf"
		if err := os.WriteFile(filepath.Join(root, "models", "video", name), []byte("stub"), 0o644); err != nil {
			t.Fatal(err)
		}
		ltx.Files = append(ltx.Files, modelcat.File{Name: name, Role: role})
	}
	s.gen.GenCatalog = func() []modelcat.Entry { return []modelcat.Entry{ltx} }

	bare := "project: clip\noutput:\n  mode: video\ndefaults:\n  resolution: 160x90\n  fps: 5\n  animate:\n    engine: ltx-2.3\n    frames: 121\nscenes:\n  - id: placeholder\n    prompt: x\n"
	code, raw = post("/project", map[string]any{"yaml": bare, "dry_run": true, "id": "mine"})
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	var out songProjectOut
	_ = json.Unmarshal(raw, &out)
	cfg, err := config.LoadBytes([]byte(out.YAML))
	if err != nil || cfg.Output.File != "out/mine.mp4" || cfg.Defaults.Animate.Connectors != "models/video/connectors.gguf" || cfg.Defaults.Animate.VAE != "models/video/vae.gguf" {
		t.Fatalf("%v\n%s", err, out.YAML)
	}
	if w := strings.Join(out.Warnings, "\n"); !strings.Contains(w, "output.file was not set") || !strings.Contains(w, "defaults.animate.audio_vae was not set") {
		t.Fatalf("the answer says what it filled: %v", out.Warnings)
	}
	if w := strings.Join(out.Warnings, "\n"); !strings.Contains(w, "no image model is installed") {
		t.Fatalf("with no image model installed it says so: %v", out.Warnings)
	}
	// an image model that is not in this server's catalog is refused with the reason, and nothing is made
	code, raw = post("/project", map[string]any{"yaml": bare, "dry_run": true, "id": "mine", "image_model": "nope"})
	if code != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "is not in the catalog") {
		t.Fatalf("an unknown image_model: %d %s", code, raw)
	}
	// what the base writes wins over the installed files
	mine := strings.Replace(bare, "    frames: 121\n", "    frames: 121\n    vae: models/video/model.gguf\n", 1)
	code, raw = post("/project", map[string]any{"yaml": mine, "dry_run": true, "id": "mine"})
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, raw)
	}
	_ = json.Unmarshal(raw, &out)
	if cfg, err = config.LoadBytes([]byte(out.YAML)); err != nil || cfg.Defaults.Animate.VAE != "models/video/model.gguf" {
		t.Fatalf("%v\n%s", err, out.YAML)
	}
}

// A videoclip that exists gets its lyrics put, changed or taken away without its scenes changing: only the subtitles file and its block are written.
func TestProjectLyrics_ChangeTheWordsOfAVideoclipAndNothingElse(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	noEngine := strings.Replace(songProjectBase, "  animate:\n    engine: ltx-2.3\n    frames: 121\n", "", 1)
	black := map[string]any{}
	for i := 1; i <= len(chopped.Manifest.Pieces); i++ {
		black[strconv.Itoa(i)] = map[string]any{"kind": "black"}
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"id": "words", "yaml": noEngine, "pieces": black})
	if rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// (the test song has no words heard: the chop gets some, as a song with a transcription would)
	folder := filepath.Join(s.ws.ProjectDir("songs"), "out", "chop", "night_drive_v1")
	m, err := chop.ReadManifest(folder)
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.Pieces {
		p := &m.Pieces[i]
		p.Outro = false
		p.Words = []videoclip.Word{{Text: "hello", Start: p.Start + 0.1, End: p.Start + 0.6, Line: 0}, {Text: "world", Start: p.Start + 0.7, End: p.End - 0.1, Line: 0}}
	}
	raw, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(folder, chop.ManifestFile), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	scenesBefore, _ := s.ws.ProjectDefinition("words")
	var before config.Config
	if c, err := config.LoadBytes(scenesBefore); err != nil || c.Subtitles != nil {
		t.Fatalf("a video of black pieces has no subtitles: %v %+v", err, c.Subtitles)
	} else {
		before = *c
	}
	ass := filepath.Join(s.ws.ProjectDir("words"), "sources", clipproject.LyricsFile)
	post := func(body map[string]any) (int, songLyricsResponse) {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/words/lyrics", body)
		var out songLyricsResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	// subtitles for all but the first piece, which sings as a karaoke
	code, out := post(map[string]any{"lyrics": "subtitle", "pieces": map[string]string{"1": "karaoke"}})
	if code != http.StatusOK || !out.LyricsFile || len(out.Pieces) != len(m.Pieces) || out.Pieces[0].Lyrics != "karaoke" || out.Pieces[1].Lyrics != "subtitle" {
		t.Fatalf("%d %+v", code, out)
	}
	text, err := os.ReadFile(ass)
	if err != nil || !strings.Contains(string(text), "Dialogue:") {
		t.Fatalf("no lyrics file: %v", err)
	}
	def, _ := s.ws.ProjectDefinition("words")
	after, err := config.LoadBytes(def)
	if err != nil || after.Subtitles == nil || after.Subtitles.File != clipproject.LyricsFile {
		t.Fatalf("subtitles block: %v %+v", err, after.Subtitles)
	}
	if !reflect.DeepEqual(after.Scenes, before.Scenes) || after.BGM.File != before.BGM.File || after.SongSource == nil {
		t.Error("the scenes, the soundtrack or the song of the project changed")
	}

	// another mode writes the file again
	if code, out = post(map[string]any{"lyrics": "karaoke"}); code != http.StatusOK || out.Pieces[0].Lyrics != "karaoke" {
		t.Fatalf("%d %+v", code, out)
	}
	if again, _ := os.ReadFile(ass); string(again) == string(text) {
		t.Error("the file was not written again")
	}

	// none takes the block and the file away
	if code, out = post(map[string]any{"lyrics": "none"}); code != http.StatusOK || out.LyricsFile {
		t.Fatalf("%d %+v", code, out)
	}
	def, _ = s.ws.ProjectDefinition("words")
	if c, err := config.LoadBytes(def); err != nil || c.Subtitles != nil {
		t.Errorf("subtitles are still there: %v %+v", err, c.Subtitles)
	}
	if _, err := os.Stat(ass); !os.IsNotExist(err) {
		t.Errorf("the lyrics file is still there: %v", err)
	}

	// what it refuses
	for name, body := range map[string]map[string]any{
		"bad mode":       {"lyrics": "loud"},
		"bad piece":      {"lyrics": "subtitle", "pieces": map[string]string{"99": "karaoke"}},
		"bad piece mode": {"lyrics": "subtitle", "pieces": map[string]string{"1": "loud"}},
	} {
		if code, _ := post(body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, code)
		}
	}
	if code, _ := post(map[string]any{"lyrics": "subtitle", "pieces": map[string]string{"x": "karaoke"}}); code != http.StatusBadRequest {
		t.Errorf("a piece that is not a number: %d", code)
	}
	// a project that is not from a chop
	createProject(t, s, "plain")
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/plain/lyrics", map[string]any{"lyrics": "subtitle"}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a project with no song_source: %d %s", rec.Code, rec.Body)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/nothing/lyrics", map[string]any{"lyrics": "subtitle"}); rec.Code != http.StatusNotFound {
		t.Errorf("a project that does not exist: %d", rec.Code)
	}
	// the song was chopped again since: the pieces are not the project's
	m.Pieces = m.Pieces[:len(m.Pieces)-1]
	raw, _ = json.Marshal(m)
	_ = os.WriteFile(filepath.Join(folder, chop.ManifestFile), raw, 0o644)
	if code, _ := post(map[string]any{"lyrics": "subtitle"}); code != http.StatusUnprocessableEntity {
		t.Errorf("a chop with other pieces: %d", code)
	}
}

// A videoclip made from a chop that heard no words gets its lyrics later from the pieces of the project and the words heard in the song, whatever the
// chop is now: the clips already made stay.
func TestProjectLyrics_FromTheProjectsOwnPiecesAndTheWordsHeardAfterwards(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	chopped := chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 5})
	noEngine := strings.Replace(songProjectBase, "  animate:\n    engine: ltx-2.3\n    frames: 121\n", "", 1)
	black := map[string]any{}
	for i := 1; i <= len(chopped.Manifest.Pieces); i++ {
		black[strconv.Itoa(i)] = map[string]any{"kind": "black"}
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", map[string]any{"id": "later", "yaml": noEngine, "pieces": black}); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	pieces := len(chopped.Manifest.Pieces)
	def, _ := s.ws.ProjectDefinition("later")
	scenesBefore, _ := config.LoadBytes(def)
	post := func(body map[string]any) (int, songLyricsResponse, string) {
		rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/later/lyrics", body)
		var out songLyricsResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Body.String()
	}

	// no words were heard yet
	if code, _, body := post(map[string]any{"lyrics": "subtitle", "from": "project"}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "transcribe") {
		t.Errorf("no words heard: %d %s", code, body)
	}
	// the words are heard afterwards, and the song is chopped in other pieces
	piece := newPiece(t, s, nil)
	m, ok := s.mHandler.pieceMap(piece.ID)
	if !ok {
		t.Fatal("no map")
	}
	m.WordsEstimated, m.WordsSource = false, songmap.SourceHeard
	m.Words = []songmap.Word{{Text: "hello", Start: 0.5, End: 1, Line: 0, Heard: true}, {Text: "world", Start: 6, End: 6.5, Line: 0, Heard: true},
		{Text: "again", Start: 11, End: 11.5, Line: 1, Heard: true}, {Text: "end", Start: 17, End: 18, Line: 1, Heard: true}}
	if err := s.mHandler.savePieceMap(piece.ID, m); err != nil {
		t.Fatal(err)
	}
	chopOf(t, s, map[string]any{"size": "160x90", "fps": 5, "way": "fixed", "every_seconds": 10})

	// the chop has other pieces: the default refuses, and says what to send
	if code, _, body := post(map[string]any{"lyrics": "subtitle"}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "project and the words heard") {
		t.Errorf("another chop: %d %s", code, body)
	}
	code, out, body := post(map[string]any{"lyrics": "subtitle", "from": "project", "pieces": map[string]string{"2": "none"}})
	if code != http.StatusOK || !out.LyricsFile || len(out.Pieces) != pieces || out.Pieces[0].Lyrics != "subtitle" || out.Pieces[1].Lyrics != "none" {
		t.Fatalf("%d %s", code, body)
	}
	text, err := os.ReadFile(filepath.Join(s.ws.ProjectDir("later"), "sources", clipproject.LyricsFile))
	if err != nil {
		t.Fatal(err)
	}
	for word, want := range map[string]bool{"hello": true, "world": false, "again": true, "end": true} { // "world" is in piece 2, which shows none
		if strings.Contains(string(text), word) != want {
			t.Errorf("%q in the lyrics file: want %v\n%s", word, want, text)
		}
	}
	def, _ = s.ws.ProjectDefinition("later")
	after, err := config.LoadBytes(def)
	if err != nil || after.Subtitles == nil || !reflect.DeepEqual(after.Scenes, scenesBefore.Scenes) {
		t.Errorf("the subtitles are not there or the scenes changed: %v", err)
	}
	if code, _, body := post(map[string]any{"lyrics": "subtitle", "from": "elsewhere"}); code != http.StatusUnprocessableEntity {
		t.Errorf("a bad source: %d %s", code, body)
	}
	if code, _, body := post(map[string]any{"lyrics": "subtitle", "from": "project", "pieces": map[string]string{"99": "none"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("a piece the project does not have: %d %s", code, body)
	}
}
