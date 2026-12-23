package music

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
	"veritmo/internal/project/export"
	"veritmo/internal/project/pipeline"
)

const partsSongYAML = `project: faro
output: {mode: music}
defaults:
  music:
    synth_model: acestep-v15-sft-Q8_0.gguf
tracks:
  - id: song
    prompt: folk ballad
`

// partsServer is a server whose runs find every program and whose music engine makes nothing (the runs of the tests end failed, which is what the reading of a
// failure is tested with), with the project "faro" of one song.
func partsServer(t *testing.T, def string) *testServer {
	t.Helper()
	s, _ := newProjectsServer(t)
	installMusicModels(t)
	if err := os.WriteFile(filepath.Join("models", "music", "acestep-v15-sft-Q8_0.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.Look = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	s.MediaRunner = runner.NewFakeRunner()
	if err := os.WriteFile(filepath.Join("models", "music", "acestep-v15-base-Q8_0.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.mHandler.demucsDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(s.mHandler.demucsDir, "ggml-model-htdemucs-4s-f16.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	createProject(t, s, "faro")
	if err := s.Workspace.SaveProjectDefinition("faro", []byte(def), "test"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(s.Workspace.ProjectDir("faro"), "out", "faro")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "song.mp3"), []byte("the song"), 0o644); err != nil {
		t.Fatal(err)
	}
	return s
}

func partsPath(suffix string) string { return "/api/projects/faro/songs/song/parts" + suffix }

type startedBody struct {
	RunID  string   `json:"run_id"`
	Tracks []string `json:"tracks"`
	Mix    string   `json:"mix"`
}

func waitRunDone(t *testing.T, s *testServer, runID string) string {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		rec := doJSON(t, s.Handler(), http.MethodGet, "/api/runs/"+runID, nil)
		var r struct {
			Run struct {
				State string `json:"state"`
			} `json:"run"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		switch r.Run.State {
		case "succeeded", "failed", "cancelled":
			return r.Run.State
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the run did not end")
	return ""
}

func getPartsView(t *testing.T, s *testServer) PartsView {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, partsPath(""), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET parts: %d %s", rec.Code, rec.Body)
	}
	var v PartsView
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func partOf(v PartsView, name string) *PartView {
	for i := range v.Parts {
		if v.Parts[i].Part == name {
			return &v.Parts[i]
		}
	}
	return nil
}

func TestSongParts_SplitIsOneRunAndAFailureHasItsReason(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	if v := getPartsView(t, s); len(v.Parts) != 0 || v.Mix != nil {
		t.Fatalf("a song with no parts: %+v", v)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums", "bass"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("split: %d %s", rec.Code, rec.Body)
	}
	var started startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &started)
	if started.RunID == "" || !slices.Equal(started.Tracks, []string{"song-vocals", "song-drums", "song-bass", "song-other"}) || started.Mix != "song-parts" {
		t.Fatalf("answer: %+v", started)
	}
	cfg, err := config.LoadBytes([]byte(definitionOf(t, s, "faro")))
	if err != nil || len(cfg.PartTracks("song")) != 4 || mixOf(cfg, "song-parts") == nil {
		t.Fatalf("definition: %v\n%s", err, definitionOf(t, s, "faro"))
	}
	waitRunDone(t, s, started.RunID)
	v := getPartsView(t, s)
	d := partOf(v, "drums")
	if d == nil || d.State != PartFailed || d.Reason == "" || len(d.Takes) != 1 || d.Take != 1 || d.Volume != 1 || d.Mute || d.Solo {
		t.Fatalf("drums after a run that made nothing: %+v", d)
	}
	if v.Mix == nil || v.Mix.ID != "song-parts" || !strings.HasSuffix(v.Mix.Stems, "/mixes/song-parts/stems") {
		t.Errorf("mix: %+v", v.Mix)
	}
	// everything is there: the answer is 200 with the parts and no run is started
	rec = doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("a second split: %d %s", rec.Code, rec.Body)
	}
}

// With the SFT model installed the parts use it, whatever the project names for its songs: a turbo model and another generator alike.
func TestSongParts_SplitOfATurboOrHeartMuLaProject(t *testing.T) {
	turbo := strings.Replace(partsSongYAML, "acestep-v15-sft-Q8_0.gguf", config.DefaultMusicSynth, 1)
	heartmula := strings.Replace(partsSongYAML, "synth_model: acestep-v15-sft-Q8_0.gguf", "generator: heartmula", 1)
	heartmula = strings.Replace(heartmula, "prompt: folk ballad", "prompt: folk ballad\n    tags: folk\n    lyrics: |\n      [verse]\n      la la", 1)
	for name, def := range map[string]string{"turbo": turbo, "heartmula": heartmula} {
		s := partsServer(t, def)
		rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums"}})
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Body)
		}
		var started startedBody
		_ = json.Unmarshal(rec.Body.Bytes(), &started)
		waitRunDone(t, s, started.RunID)
	}
}

// A song that was never made is made by the run of its split, first.
func TestSongParts_SplitOfASongNotMadeYetMakesItToo(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	if err := os.Remove(filepath.Join(s.Workspace.ProjectDir("faro"), "out", "faro", "song.mp3")); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("split: %d %s", rec.Code, rec.Body)
	}
	var started startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &started)
	if !slices.Equal(started.Tracks, []string{"song", "song-vocals", "song-drums", "song-bass", "song-other"}) {
		t.Fatalf("the run makes the song before its part: %v", started.Tracks)
	}
	waitRunDone(t, s, started.RunID)
}

func TestSongParts_SplitRefusals(t *testing.T) {
	// a split needs no model of the engine: a turbo project with no SFT installed splits all the same; adding a part does need the base model
	turbo := strings.Replace(partsSongYAML, "acestep-v15-sft-Q8_0.gguf", config.DefaultMusicSynth, 1)
	s := partsServer(t, turbo)
	if err := os.Remove(filepath.Join("models", "music", "acestep-v15-sft-Q8_0.gguf")); err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("turbo: %d %s", rec.Code, rec.Body)
	}
	var first startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &first)
	waitRunDone(t, s, first.RunID)

	s = partsServer(t, partsSongYAML)
	for name, tc := range map[string]struct {
		path string
		body any
		want int
	}{
		"no such track":   {"/api/projects/faro/songs/nope/parts", map[string]any{"parts": []string{"drums"}}, http.StatusNotFound},
		"not a stem":      {partsPath(""), map[string]any{"parts": []string{"kazoo"}}, http.StatusUnprocessableEntity},
		"without weights": {partsPath(""), map[string]any{"parts": []string{"guitar"}}, http.StatusServiceUnavailable},
		"no parts":        {partsPath(""), map[string]any{}, http.StatusUnprocessableEntity},
		"a take it lacks": {partsPath(""), map[string]any{"parts": []string{"drums"}, "variant": 4}, http.StatusBadRequest},
		"no such part":    {partsPath("/drums/change"), map[string]any{"prompt": "x"}, http.StatusNotFound},
	} {
		if rec := doJSON(t, s.Handler(), http.MethodPost, tc.path, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
	// a part is not a song
	rec = doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var st startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	waitRunDone(t, s, st.RunID)
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/faro/songs/song-drums/parts", nil); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a part asked for parts: %d %s", rec.Code, rec.Body)
	}
}

func TestSongParts_AnotherTakeOfTheSongIsAConflict(t *testing.T) {
	s := partsServer(t, partsSongYAML+"    variants: 2\n")
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums"}, "variant": 0})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var st startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	waitRunDone(t, s, st.RunID)
	rec = doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"bass"}, "variant": 1})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "take 0") {
		t.Fatalf("another take: %d %s", rec.Code, rec.Body)
	}
}

// seededParts is a project whose song has three parts, the drums with two takes, all made (a tone each) and in the manifest.
func seededParts(t *testing.T) *testServer {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	s := partsServer(t, partsSongYAML)
	def, _, err := config.MaterializeSongParts([]byte(partsSongYAML + "    song_parts: [drums, bass, vocals]\n"))
	if err != nil {
		t.Fatal(err)
	}
	seed := 5
	plan, err := config.ChangePart(def, "song", "drums", "slow brush kit", &seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Workspace.SaveProjectDefinition("faro", plan.Definition, "seed"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadBytes(plan.Definition)
	if err != nil {
		t.Fatal(err)
	}
	base := s.Workspace.ProjectDir("faro")
	m := export.MusicManifest{Project: "faro", Mode: "music"}
	for i, tr := range cfg.Tracks {
		rel, _ := cfg.TrackFile(tr.ID, 1)
		serverTone(t, filepath.Join(base, rel), []string{"220", "330", "440", "550", "660", "770"}[i%6], "2")
		e := export.MusicEntry{TrackID: tr.ID, Variant: 0, EffectiveSeed: int64(i + 1), File: rel, AudioSeconds: 2, SHA256: tr.ID + "-exported", SynthSHA256: tr.ID + "-sha"}
		if ref, err := config.ParseSource(tr.Source); err == nil && ref.Kind == config.SourceSong {
			e.Task, e.Source, e.SourceSHA = tr.Task, tr.Source, ref.Name+"-sha" // what the run records: the hash of the song as the engine made it
		}
		m.Tracks = append(m.Tracks, e)
	}
	if err := os.MkdirAll(filepath.Join(base, cfg.ExportDir()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := export.WriteMusicManifest(filepath.Join(base, cfg.ExportDir(), "manifest.json"), m); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSongParts_ReadAndMixer(t *testing.T) {
	s := seededParts(t)
	v := getPartsView(t, s)
	if len(v.Parts) != 4 || v.Variant == nil || *v.Variant != 0 {
		t.Fatalf("view: %+v", v)
	}
	for _, p := range v.Parts {
		if p.State != PartReady {
			t.Errorf("a part that was made from the song as it is must be ready, not %s: %+v", p.State, p)
		}
	}
	d := partOf(v, "drums")
	if d.State != PartReady || d.Take != 2 || len(d.Takes) != 2 || d.Audio == "" || !d.Takes[1].Current || d.Takes[0].Current || d.Takes[1].Prompt != "slow brush kit" {
		t.Fatalf("drums: %+v", d)
	}
	if !strings.HasPrefix(d.Audio, "/api/projects/faro/artifacts/out/faro/") {
		t.Errorf("audio url: %s", d.Audio)
	}
	// a volume out of range is refused and nothing changes
	before := definitionOf(t, s, "faro")
	rec := doJSON(t, s.Handler(), http.MethodPatch, partsPath("/mix"), map[string]any{"bass": map[string]any{"volume": 3}})
	if rec.Code != http.StatusBadRequest || definitionOf(t, s, "faro") != before {
		t.Fatalf("volume 3: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodPatch, partsPath("/mix"), map[string]any{"bass": map[string]any{"volume": 0.5, "solo": true}, "vocals": map[string]any{"mute": true}})
	if rec.Code != http.StatusOK {
		t.Fatalf("mixer: %d %s", rec.Code, rec.Body)
	}
	v = getPartsView(t, s)
	b := partOf(v, "bass")
	if b.Volume != 0.5 || !b.Solo || !partOf(v, "vocals").Mute || partOf(v, "drums").Solo {
		t.Fatalf("after the mixer: %+v", v.Parts)
	}
	if v.Mix.Audio == "" {
		t.Error("the parts mix was not rendered by the mixer")
	}
	if rec := doJSON(t, s.Handler(), http.MethodPatch, partsPath("/mix"), map[string]any{"kazoo": map[string]any{"mute": true}}); rec.Code != http.StatusBadRequest {
		t.Errorf("a part that is not one: %d", rec.Code)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPatch, partsPath("/mix"), map[string]any{"strings": map[string]any{"mute": true}}); rec.Code != http.StatusNotFound {
		t.Errorf("a part the song does not have: %d", rec.Code)
	}
}

func TestSongParts_TakesCurrentAndKeep(t *testing.T) {
	s := seededParts(t)
	if rec := doJSON(t, s.Handler(), http.MethodPut, partsPath("/drums/current"), map[string]any{"take": 1}); rec.Code != http.StatusOK {
		t.Fatalf("current: %d %s", rec.Code, rec.Body)
	}
	d := partOf(getPartsView(t, s), "drums")
	if d.Take != 1 || len(d.Takes) != 2 {
		t.Fatalf("back to the first take: %+v", d)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPut, partsPath("/drums/current"), map[string]any{"take": 9}); rec.Code != http.StatusNotFound {
		t.Errorf("a take never made: %d", rec.Code)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, partsPath("/drums/takes/2/keep"), map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Errorf("no confirmation: %d", rec.Code)
	}
	if got := partOf(getPartsView(t, s), "drums"); len(got.Takes) != 2 {
		t.Fatal("a keep without confirmation deleted something")
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, partsPath("/drums/takes/9/keep"), map[string]any{"confirm": true}); rec.Code != http.StatusNotFound {
		t.Errorf("keep a take never made: %d", rec.Code)
	}
	base := s.Workspace.ProjectDir("faro")
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath("/drums/takes/2/keep"), map[string]any{"confirm": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("keep: %d %s", rec.Code, rec.Body)
	}
	var ans struct {
		Kept    int      `json:"kept"`
		Removed []string `json:"removed"`
		Mixes   []struct {
			ID string `json:"id"`
		} `json:"mixes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ans)
	if ans.Kept != 2 || !slices.Equal(ans.Removed, []string{"song-drums"}) || len(ans.Mixes) != 1 || ans.Mixes[0].ID != "song-parts" {
		t.Fatalf("answer: %s", rec.Body)
	}
	d = partOf(getPartsView(t, s), "drums")
	if len(d.Takes) != 1 || d.Take != 2 || d.State != PartReady {
		t.Fatalf("after the keep: %+v", d)
	}
	if _, err := os.Stat(filepath.Join(base, "out", "faro", "song-drums.mp3")); err == nil {
		// the file of the removed take is gone (its name depends on the format)
		t.Error("the file of the take that went is still there")
	}
	m, err := export.ReadMusicManifest(filepath.Join(base, "out", "faro", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Tracks {
		if e.TrackID == "song-drums" {
			t.Error("the entry of the take that went is still in the manifest")
		}
	}
}

func TestSongParts_RemoveAndSplitAgain(t *testing.T) {
	s := seededParts(t)
	if rec := doJSON(t, s.Handler(), http.MethodDelete, partsPath("/bass"), nil); rec.Code != http.StatusOK {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	v := getPartsView(t, s)
	if partOf(v, "bass") != nil || len(v.Parts) != 3 {
		t.Fatalf("after removing: %+v", v.Parts)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, partsPath("/bass"), nil); rec.Code != http.StatusNotFound {
		t.Errorf("removing it again: %d", rec.Code)
	}
	// split again with the bass: it joins the mix with the take it had and no run is started
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"bass"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("split again: %d %s", rec.Code, rec.Body)
	}
	if b := partOf(getPartsView(t, s), "bass"); b == nil || b.State != PartReady {
		t.Errorf("the bass did not come back: %+v", b)
	}
}

func TestSongParts_ChangeAndAddStartOneRun(t *testing.T) {
	s := seededParts(t)
	seed := 9
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath("/bass/change"), map[string]any{"prompt": "a deep fuzz bass", "seed": seed})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	var st startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !slices.Equal(st.Tracks, []string{"song-bass-2"}) || st.Mix != "song-parts" {
		t.Fatalf("answer: %s", rec.Body)
	}
	cfg, _ := config.LoadBytes([]byte(definitionOf(t, s, "faro")))
	if take := trackOf(cfg, "song-bass-2"); take == nil || take.Task != config.TaskAdd || take.PartRaw || take.Prompt != "a deep fuzz bass" {
		t.Fatalf("take: %+v", take)
	}
	if cfg.PartTakeOf("song", "bass") != "song-bass-2" {
		t.Error("the new take must be the current one")
	}
	waitRunDone(t, s, st.RunID)
	if b := partOf(getPartsView(t, s), "bass"); len(b.Takes) != 2 {
		t.Errorf("takes of the bass: %+v", b.Takes)
	}
	// the same request is the same take
	rec = doJSON(t, s.Handler(), http.MethodPost, partsPath("/bass/change"), map[string]any{"prompt": "a deep fuzz bass", "seed": seed})
	var again startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &again)
	if rec.Code != http.StatusAccepted || !slices.Equal(again.Tracks, st.Tracks) {
		t.Fatalf("the same change: %d %s", rec.Code, rec.Body)
	}
	waitRunDone(t, s, again.RunID)

	// add: one part, several parts, and a part that is there
	rec = doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"part": "strings", "prompt": "slow strings"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	waitRunDone(t, s, st.RunID)
	if partOf(getPartsView(t, s), "strings") == nil {
		t.Error("the new part is not listed")
	}
	rec = doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"brass", "synth"}, "prompt": "fanfare"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("add several: %d %s", rec.Code, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !slices.Equal(st.Tracks, []string{"song-brass", "song-synth"}) {
		t.Errorf("one add each: %v", st.Tracks)
	}
	waitRunDone(t, s, st.RunID)
	if rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"part": "drums", "prompt": "x"}); rec.Code != http.StatusConflict {
		t.Errorf("add a part that is there: %d %s", rec.Code, rec.Body)
	}
}

// The stems of the parts mix are the download of all the parts: a muted part is not in the zip, and a solo does not take the others out of it.
func TestSongParts_StemsZipIgnoresSoloAndLeavesOutAMutedPart(t *testing.T) {
	s := seededParts(t)
	if rec := doJSON(t, s.Handler(), http.MethodPatch, partsPath("/mix"), map[string]any{"bass": map[string]any{"solo": true}, "vocals": map[string]any{"mute": true}}); rec.Code != http.StatusOK {
		t.Fatalf("mixer: %d %s", rec.Code, rec.Body)
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/projects/faro/mixes/song-parts/stems", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("stems: %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{"song-drums-2.wav", "song-bass.wav"} {
		if !strings.Contains(body, want) {
			t.Errorf("the zip lacks %s", want)
		}
	}
	if strings.Contains(body, "song-vocals.wav") {
		t.Error("a muted part is in the zip")
	}
}

// While a run is active nothing that edits the parts is accepted.
func TestSongParts_ARunInProgressIsAConflict(t *testing.T) {
	s := seededParts(t)
	release := make(chan struct{})
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "ace-synth" {
			<-release
		}
		return runner.ScriptedResult{}
	})
	s.MediaRunner = fr
	seed := 4
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath("/bass/change"), map[string]any{"prompt": "x", "seed": seed})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	var st startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	for name, tc := range map[string]struct {
		method, path string
		body         any
	}{
		"change":  {http.MethodPost, partsPath("/bass/change"), map[string]any{"prompt": "y"}},
		"add":     {http.MethodPost, partsPath(""), map[string]any{"part": "strings", "prompt": "y"}},
		"remove":  {http.MethodDelete, partsPath("/bass"), nil},
		"mixer":   {http.MethodPatch, partsPath("/mix"), map[string]any{"bass": map[string]any{"mute": true}}},
		"current": {http.MethodPut, partsPath("/drums/current"), map[string]any{"take": 1}},
		"keep":    {http.MethodPost, partsPath("/drums/takes/1/keep"), map[string]any{"confirm": true}},
	} {
		if rec := doJSON(t, s.Handler(), tc.method, tc.path, tc.body); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), st.RunID) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// reading is allowed, and the part that the run makes is running
	if b := partOf(getPartsView(t, s), "bass"); b == nil || b.Takes[len(b.Takes)-1].State != PartRunning {
		t.Errorf("the take being made is not running: %+v", b)
	}
	close(release)
	waitRunDone(t, s, st.RunID)
}

func estimateOf(t *testing.T, s *testServer, query string) PartsEstimate {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, partsPath("/estimate")+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("estimate %s: %d %s", query, rec.Code, rec.Body)
	}
	var e PartsEstimate
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	return e
}

// The estimate is given before anything is written, fewer parts is less time, a machine with no card is told it will be slow and is still accepted.
func TestSongParts_EstimateBeforeAndWithTheRun(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	s.EnvRunner = runner.NewFakeRunner() // nvidia-smi lists no card
	before := definitionOf(t, s, "faro")
	five := estimateOf(t, s, "?action=add&parts=strings,brass,synth,fx,woodwinds")
	two := estimateOf(t, s, "?action=add&parts=strings,brass")
	if definitionOf(t, s, "faro") != before {
		t.Fatal("asking for the estimate wrote to the project")
	}
	if five.Device != "cpu" || len(five.Notices) != 1 || five.Notices[0].Code != "cpu_slow" || two.Seconds >= five.Seconds || len(five.PerPartSeconds) != 5 || five.SongSeconds == 0 {
		t.Fatalf("five: %+v two: %+v", five, two)
	}
	split := estimateOf(t, s, "?action=split&parts=drums,bass")
	if len(split.Notices) != 0 || split.SharedSeconds == 0 {
		t.Fatalf("split: %+v", split)
	}
	for q, want := range map[string]int{"?action=nope&parts=drums": http.StatusBadRequest, "?action=split": http.StatusBadRequest, "?action=split&parts=kazoo": http.StatusBadRequest,
		"?action=change&parts=drums,bass": http.StatusBadRequest} {
		if rec := doJSON(t, s.Handler(), http.MethodGet, partsPath("/estimate")+q, nil); rec.Code != want {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
	// the 202 carries the figures of what the run makes, and the slow warning does not refuse it
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"strings", "brass"}, "prompt": "fanfare"})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("add on a machine with no card: %d %s", rec.Code, rec.Body)
	}
	var st struct {
		RunID    string         `json:"run_id"`
		Estimate *PartsEstimate `json:"estimate"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Estimate == nil || st.Estimate.Seconds != two.Seconds || st.Estimate.Device != "cpu" {
		t.Errorf("estimate of the 202: %+v against %+v", st.Estimate, two)
	}
	waitRunDone(t, s, st.RunID)
}

// A part is stale when the song it was extracted from is not the audio it read.
func TestSongParts_AMadeAgainSongLeavesItsPartsStale(t *testing.T) {
	s := seededParts(t)
	base := s.Workspace.ProjectDir("faro")
	path := filepath.Join(base, "out", "faro", "manifest.json")
	m, err := export.ReadMusicManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.Tracks {
		if m.Tracks[i].TrackID == "song" {
			m.Tracks[i].SynthSHA256 = "another-audio"
		}
	}
	if err := export.WriteMusicManifest(path, m); err != nil {
		t.Fatal(err)
	}
	v := getPartsView(t, s)
	if d := partOf(v, "bass"); d.State != PartStale || d.Audio == "" {
		t.Errorf("bass: %+v", d)
	}
	// the second take of the drums is new material: the song it was played over does not make it stale
	d := partOf(v, "drums")
	if d.State != PartReady || d.Takes[0].State != PartStale {
		t.Errorf("drums: %+v", d)
	}
}

// The parts made with extract are stale, and say why.
func TestSongParts_AnOldExtractPartIsStale(t *testing.T) {
	s := seededParts(t)
	def := strings.Replace(definitionOf(t, s, "faro"), "task: separate", "task: extract", 1)
	if err := s.Workspace.SaveProjectDefinition("faro", []byte(def), "test"); err != nil {
		t.Fatal(err)
	}
	p := partOf(getPartsView(t, s), "vocals")
	if p == nil || p.State != PartStale || !strings.Contains(p.Reason, "old method") {
		t.Errorf("vocals: %+v", p)
	}
}

// Without a base model nothing is changed nor added.
func TestSongParts_ChangeAndAddNeedTheBaseModel(t *testing.T) {
	s := seededParts(t)
	if err := os.Remove(filepath.Join("models", "music", "acestep-v15-base-Q8_0.gguf")); err != nil {
		t.Fatal(err)
	}
	before := definitionOf(t, s, "faro")
	for path, body := range map[string]any{partsPath("/bass/change"): map[string]any{"prompt": "x"}, partsPath(""): map[string]any{"part": "strings", "prompt": "x"}} {
		rec := doJSON(t, s.Handler(), http.MethodPost, path, body)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), config.PartBaseModel) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if definitionOf(t, s, "faro") != before {
		t.Error("a refusal wrote to the project")
	}
}

// Deleting all the parts needs a confirmation, leaves the definition without them and the song's audio where it was.
func TestSongParts_DeleteAll(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"drums", "bass"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("split: %d %s", rec.Code, rec.Body)
	}
	var started startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &started)
	waitRunDone(t, s, started.RunID)
	v := getPartsView(t, s)
	if d := partOf(v, "drums"); d == nil || d.State != PartFailed || len(d.Reason) == 0 || len([]rune(d.Reason)) > maxReason || strings.Contains(d.Reason, "\n") {
		t.Fatalf("a failure in one sentence: %+v", d)
	}
	// the run stopped at the first part: the other does not wait for ever
	if b := partOf(v, "bass"); b == nil || b.State != PartFailed {
		t.Fatalf("bass is not pending: %+v", b)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, partsPath(""), map[string]any{}); rec.Code != http.StatusBadRequest {
		t.Fatalf("no confirm: %d %s", rec.Code, rec.Body)
	}
	rec = doJSON(t, s.Handler(), http.MethodDelete, partsPath(""), map[string]any{"confirm": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("delete all: %d %s", rec.Code, rec.Body)
	}
	cfg, err := config.LoadBytes([]byte(definitionOf(t, s, "faro")))
	if err != nil || len(cfg.Tracks) != 1 || len(cfg.Mixes) != 0 || len(cfg.Tracks[0].SongParts) != 0 {
		t.Fatalf("as before the split: %v\n%s", err, definitionOf(t, s, "faro"))
	}
	if _, err := os.Stat(filepath.Join(s.Workspace.ProjectDir("faro"), "out", "faro", "song.mp3")); err != nil {
		t.Errorf("the song is untouched: %v", err)
	}
	if rec := doJSON(t, s.Handler(), http.MethodDelete, partsPath(""), map[string]any{"confirm": true}); rec.Code != http.StatusNotFound {
		t.Errorf("no parts left: %d %s", rec.Code, rec.Body)
	}
}

func TestShortReason(t *testing.T) {
	msg := "synth failed: runner: /opt/bin/ace-synth --models models/music --request x.json: exit status 1 (stderr: loading\nout of memory)"
	short, log := shortReason(msg)
	if short != "synth failed: the engine program ace-synth failed (exit status 1)" || log != msg {
		t.Errorf("%q %q", short, log)
	}
	if short, log := shortReason("plain"); short != "plain" || log != "" {
		t.Errorf("%q %q", short, log)
	}
}

// Guitar and keyboard are of ACE-Step songs: asked for, they join with the four and the estimate counts the second separation. Another engine, or a song the person
// brought, keeps them in the rest.
func TestSongParts_GuitarAndKeyboardByEngine(t *testing.T) {
	s := partsServer(t, partsSongYAML)
	if err := os.WriteFile(filepath.Join(s.mHandler.demucsDir, "ggml-model-htdemucs-6s-f16.bin"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if v := getPartsView(t, s); !slices.Contains(v.Splittable, "guitar") || !slices.Contains(v.Splittable, "keyboard") {
		t.Fatalf("splittable: %v", v.Splittable)
	}
	four, six := estimateOf(t, s, "?action=split&parts=drums"), estimateOf(t, s, "?action=split&parts=drums,guitar")
	if six.SharedSeconds < 2*four.SharedSeconds-1 {
		t.Errorf("the second separation is not counted: %d and %d", four.SharedSeconds, six.SharedSeconds)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"guitar", "keyboard"}})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("split: %d %s", rec.Code, rec.Body)
	}
	var started startedBody
	_ = json.Unmarshal(rec.Body.Bytes(), &started)
	want := []string{"song-vocals", "song-drums", "song-bass", "song-guitar", "song-keyboard", "song-other"}
	if !slices.Equal(started.Tracks, want) {
		t.Fatalf("tracks: %v", started.Tracks)
	}
	waitRunDone(t, s, started.RunID)

	heartmula := strings.Replace(partsSongYAML, "synth_model: acestep-v15-sft-Q8_0.gguf", "generator: heartmula", 1)
	heartmula = strings.Replace(heartmula, "prompt: folk ballad", "prompt: folk ballad\n    tags: folk\n    lyrics: |\n      [verse]\n      la la", 1)
	s = partsServer(t, heartmula)
	if v := getPartsView(t, s); slices.Contains(v.Splittable, "guitar") {
		t.Fatalf("splittable of heartmula: %v", v.Splittable)
	}
	if rec := doJSON(t, s.Handler(), http.MethodPost, partsPath(""), map[string]any{"parts": []string{"guitar"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("guitar of a heartmula song: %d %s", rec.Code, rec.Body)
	}
}

// A part of the four marked as empty is listed in `absent` and stays among the parts with its audio.
func TestSongParts_AnEmptyPartIsListedAndKept(t *testing.T) {
	s := seededParts(t)
	cfg, err := config.LoadBytes([]byte(definitionOf(t, s, "faro")))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Workspace.ProjectDir("faro"), pipeline.AbsentFile(cfg, "song-bass")), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	v := getPartsView(t, s)
	if len(v.Parts) != 4 {
		t.Fatalf("parts: %+v", v.Parts)
	}
	if b := partOf(v, "bass"); b == nil || b.Audio == "" || len(v.Absent) != 1 || v.Absent[0].Part != "bass" {
		t.Fatalf("bass %+v, absent %+v", partOf(v, "bass"), v.Absent)
	}
}
