package music

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/platform/runner"
)

// ownVideoServer is a server whose runs and whose reading of audio use the real ffmpeg and ffprobe, with a music project "songs" and a video of 6 s with a sine
// at 48 kHz kept in its sources (320x180 at 25 fps).
func ownVideoServer(t *testing.T) *testServer {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " is not installed")
		}
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := ownServer(t, false)
	s.MediaRunner = runner.NewExecRunner()
	putClip(t, s, "mi-video.mp4", "sine=frequency=330:duration=6:sample_rate=48000")
	return s
}

// putClip makes a video with ffmpeg (audio is the lavfi source, "" for none) and keeps it in the project's sources as a clip.
func putClip(t *testing.T, s *testServer, name, audio string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=duration=6:size=320x180:rate=25"}
	if audio != "" {
		args = append(args, "-f", "lavfi", "-i", audio, "-c:a", "aac", "-shortest")
	}
	args = append(args, "-c:v", "libx264", "-pix_fmt", "yuv420p", path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if rec := putSourceAs(t, s, "songs", name, "clip", raw); rec.Code != http.StatusCreated {
		t.Fatalf("upload the clip: %d %s", rec.Code, rec.Body)
	}
}

func ownVideoBody(extra map[string]any) map[string]any {
	b := map[string]any{"clip": "mi-video.mp4", "title": "Mi canción", "lyrics": "uno dos tres\ncuatro cinco seis", "vocal_language": "es", "verse_style": "karaoke",
		"transcribe": false, "rights_confirmed": true, "client": "dashboard"}
	for k, v := range extra {
		if v == nil {
			delete(b, k)
		} else {
			b[k] = v
		}
	}
	return b
}

func postOwnVideo(t *testing.T, s *testServer, body map[string]any) (int, []byte) {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/songs/songs/own-video", body)
	return rec.Code, rec.Body.Bytes()
}

// sourcesOf lists the files of the sources of a project and its definition: what a refused request must leave as it was.
func ownVideoState(t *testing.T, s *testServer) (files []string, definition string) {
	t.Helper()
	dir := s.Workspace.SourcesDir("songs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		files = append(files, e.Name())
	}
	sort.Strings(files)
	def, err := s.Workspace.ProjectDefinition("songs")
	if err != nil {
		t.Fatal(err)
	}
	return files, string(def)
}

func TestOwnVideo_MakesTheTrackAndAPieceOverTheVideo(t *testing.T) {
	s := ownVideoServer(t)
	code, body := postOwnVideo(t, s, ownVideoBody(nil))
	if code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	var ans OwnVideoAnswer
	if err := json.Unmarshal(body, &ans); err != nil || ans.TrackID != "mi-cancion" || ans.PieceID == "" || ans.RunID == "" {
		t.Fatalf("answer: %s (%v)", body, err)
	}
	// the track is an own song taken from the video, with the confirmation recorded
	def, err := s.Workspace.ProjectConfig("songs")
	if err != nil {
		t.Fatal(err)
	}
	var tr *struct{ own, video, client string }
	for _, c := range def.Tracks {
		if c.ID == ans.TrackID {
			tr = &struct{ own, video, client string }{c.OwnSong, c.OwnVideo, c.RightsClient}
			if !c.RightsConfirmed || c.RightsConfirmedAt == "" {
				t.Errorf("the confirmation is not recorded: %+v", c)
			}
		}
	}
	if tr == nil || tr.own != "mi-video.wav" || tr.video != "mi-video.mp4" || tr.client != "dashboard" {
		t.Fatalf("the track: %+v", tr)
	}
	// the audio is the video's, losslessly: a WAV at its own rate
	wav := filepath.Join(s.Workspace.SourcesDir("songs"), "mi-video.wav")
	out, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name,sample_rate", "-of", "csv=p=0", wav).Output()
	if strings.TrimSpace(string(out)) != "pcm_s16le,48000" {
		t.Errorf("the WAV: %q", out)
	}
	// the piece follows the picture of the video, with the verse style asked for
	v := pieceOf(t, s, ans.PieceID)
	if v.Width != 320 || v.Height != 180 || v.FPS != 24 || v.OwnVideo != "mi-video.mp4" || v.Source.TrackID != ans.TrackID || v.Client != "dashboard" {
		t.Errorf("the piece: %dx%d@%d own_video %q source %+v client %q", v.Width, v.Height, v.FPS, v.OwnVideo, v.Source, v.Client)
	}
	if v.Design == nil || v.Design.Design.VerseStyle != musicmotion.VerseStyleKaraoke {
		t.Errorf("the design: %+v", v.Design)
	}
	// the video is one locked item from second 0, at speed 1, and every piece over it leaves it visible
	if v.Script == nil || len(v.Script.Video) != 1 {
		t.Fatalf("the track of the script: %+v", v.Script)
	}
	it := v.Script.Video[0]
	if it.ID != "own-video" || !it.Locked || it.Clip != "mi-video.mp4" || it.Start != 0 || it.ClipStart == nil || *it.ClipStart != 0 || it.ClipSpeed == nil || *it.ClipSpeed != 1 ||
		it.Scrim == nil || *it.Scrim != 0.15 || it.End < 5.5 || it.End > 6.1 {
		t.Errorf("the item: %+v", it)
	}
	cat := s.mHandler.mmCatalog()
	for _, p := range v.Script.Pieces {
		if part, ok := cat.Get(p.Part); ok && !part.OverVideo && p.Blender == nil {
			t.Errorf("piece %s draws %s, which hides the video", p.ID, p.Part)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Workspace.ProjectDir(ans.PieceID), "sources", "mi-video.mp4")); err != nil {
		t.Errorf("the video is not kept in the piece: %v", err)
	}
}

func TestOwnVideo_TheNameOfTheWavIsNeverTaken(t *testing.T) {
	s := ownVideoServer(t)
	if rec := putSource(t, s, "songs", "mi-video.wav", []byte("RIFF mine")); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	code, body := postOwnVideo(t, s, ownVideoBody(nil))
	if code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	if got, _ := os.ReadFile(filepath.Join(s.Workspace.SourcesDir("songs"), "mi-video.wav")); string(got) != "RIFF mine" {
		t.Error("the WAV that was there was overwritten")
	}
	if _, err := os.Stat(filepath.Join(s.Workspace.SourcesDir("songs"), "mi-video-2.wav")); err != nil {
		t.Errorf("the audio of the video was not kept under another name: %v", err)
	}
}

// A refused request writes nothing: the sources and the definition are as they were.
func TestOwnVideo_RefusalsWriteNothing(t *testing.T) {
	s := ownVideoServer(t)
	putClip(t, s, "mudo.mp4", "")
	putClip(t, s, "otra.mp4", "sine=duration=6")
	for name, tc := range map[string]struct {
		body   map[string]any
		status int
		reason string
	}{
		"no confirmation":    {ownVideoBody(map[string]any{"rights_confirmed": nil}), http.StatusBadRequest, ReasonRightsConfirmationRequired},
		"a text true":        {ownVideoBody(map[string]any{"rights_confirmed": "true"}), http.StatusBadRequest, ReasonRightsConfirmationRequired},
		"not a video name":   {ownVideoBody(map[string]any{"clip": "mi-video.mp3"}), http.StatusUnprocessableEntity, ""},
		"not in the sources": {ownVideoBody(map[string]any{"clip": "nada.mp4"}), http.StatusUnprocessableEntity, ""},
		"a path":             {ownVideoBody(map[string]any{"clip": "../mi-video.mp4"}), http.StatusUnprocessableEntity, ""},
		"no sound":           {ownVideoBody(map[string]any{"clip": "mudo.mp4"}), http.StatusUnprocessableEntity, ""},
		"a style":            {ownVideoBody(map[string]any{"verse_style": "neon"}), http.StatusUnprocessableEntity, ""},
		"a scrim too high":   {ownVideoBody(map[string]any{"scrim": 0.9}), http.StatusUnprocessableEntity, ""},
		"a scrim below":      {ownVideoBody(map[string]any{"scrim": -0.1}), http.StatusUnprocessableEntity, ""},
		"a bad track id":     {ownVideoBody(map[string]any{"track_id": "no/vale"}), http.StatusUnprocessableEntity, ""},
		"a track that is":    {ownVideoBody(map[string]any{"track_id": "ballad"}), http.StatusConflict, ""},
	} {
		beforeFiles, beforeDef := ownVideoState(t, s)
		code, body := postOwnVideo(t, s, tc.body)
		if code != tc.status {
			t.Errorf("%s: %d %s, want %d", name, code, body, tc.status)
		}
		if tc.reason != "" && !strings.Contains(string(body), tc.reason) {
			t.Errorf("%s: %s, want the reason %q", name, body, tc.reason)
		}
		files, def := ownVideoState(t, s)
		if strings.Join(files, ",") != strings.Join(beforeFiles, ",") || def != beforeDef {
			t.Errorf("%s: it wrote something: %v -> %v", name, beforeFiles, files)
		}
	}
	if code, body := postOwnVideo(t, s, ownVideoBody(map[string]any{"clip": "mudo.mp4"})); !strings.Contains(string(body), "no sound") {
		t.Errorf("a silent video must say why: %d %s", code, body)
	}
}

func TestOwnVideo_AProjectThatIsNotAMusicOneIsRefused(t *testing.T) {
	s := ownVideoServer(t)
	createProject(t, s, "plain")
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/projects/plain/songs/own-video", ownVideoBody(nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// When a step after the track fails, nothing is left: the WAV, the track and the files of its run are gone, and the answer names the step.
func TestOwnVideo_AFailedStepLeavesNothing(t *testing.T) {
	s := ownVideoServer(t)
	beforeFiles, beforeDef := ownVideoState(t, s)
	code, body := postOwnVideo(t, s, ownVideoBody(map[string]any{"preset": "no-such-style"}))
	if code != http.StatusUnprocessableEntity || !strings.Contains(string(body), "the piece could not be made") {
		t.Fatalf("%d %s", code, body)
	}
	files, def := ownVideoState(t, s)
	if strings.Join(files, ",") != strings.Join(beforeFiles, ",") || def != beforeDef {
		t.Errorf("a failed request left something: %v -> %v", beforeFiles, files)
	}
	if rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/pieces", nil); strings.Contains(rec.Body.String(), `"track_id":"mi-cancion"`) {
		t.Errorf("a piece was left behind: %s", rec.Body)
	}
}

// The item of the video is locked to the picture: a script that moves, trims or re-speeds it, drops it or lengthens it is refused naming it, and the stored
// script stays as it was; its scrim and a shorter end are allowed.
func TestOwnVideo_TheLockedItemCannotBeMoved(t *testing.T) {
	s := ownVideoServer(t)
	code, body := postOwnVideo(t, s, ownVideoBody(nil))
	if code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
	var ans OwnVideoAnswer
	_ = json.Unmarshal(body, &ans)
	base := "/api/music-motion/pieces/" + ans.PieceID
	stored := pieceOf(t, s, ans.PieceID).Script
	with := func(f func(*musicmotion.VideoItem)) musicmotion.Script {
		sc := *stored
		sc.Video = append([]musicmotion.VideoItem(nil), stored.Video...)
		f(&sc.Video[0])
		return sc
	}
	f := func(v float64) *float64 { return &v }
	for name, change := range map[string]func(*musicmotion.VideoItem){
		"moved":      func(it *musicmotion.VideoItem) { it.Start = 2 },
		"trimmed":    func(it *musicmotion.VideoItem) { it.ClipStart = f(1) },
		"re-speeded": func(it *musicmotion.VideoItem) { it.ClipSpeed = f(0.5) },
		"unlocked":   func(it *musicmotion.VideoItem) { it.Locked = false },
		"longer":     func(it *musicmotion.VideoItem) { it.End += 3 },
	} {
		rec := doJSON(t, s.Handler(), http.MethodPut, base+"/script", with(change))
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `own-video`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	removed := *stored
	removed.Video = nil
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/script", removed); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "cannot be removed") {
		t.Errorf("removed: %d %s", rec.Code, rec.Body)
	}
	if got := pieceOf(t, s, ans.PieceID).Script; len(got.Video) != 1 || got.Video[0].Start != 0 || got.Video[0].End != stored.Video[0].End {
		t.Errorf("a refused script changed the stored one: %+v", got.Video)
	}
	// allowed: its scrim, and a shorter end
	if rec := doJSON(t, s.Handler(), http.MethodPut, base+"/script", with(func(it *musicmotion.VideoItem) { it.Scrim = f(0.4) })); rec.Code != http.StatusOK {
		t.Errorf("the scrim: %d %s", rec.Code, rec.Body)
	}
	// a script cannot lock an item that was not locked: the route is the only one that does
	if rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music-motion/pieces", map[string]any{"project": "songs", "track_id": ans.TrackID, "client": "x"}); rec.Code == http.StatusCreated {
		var other PieceView
		_ = json.Unmarshal(rec.Body.Bytes(), &other)
		putRaw(t, s, "/api/music-motion/pieces/"+other.ID+"/backgrounds/a.mp4", fakeVideo(6))
		forged := trackScript(other, musicmotion.VideoItem{ID: "v1", Clip: "a.mp4", Start: 0, End: 3, Locked: true})
		if rec := doJSON(t, s.Handler(), http.MethodPut, "/api/music-motion/pieces/"+other.ID+"/script", forged); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("a forged lock: %d %s", rec.Code, rec.Body)
		}
	}
}

// A video with a variable frame rate (a phone's) is kept in the piece at a constant one, with its sound untouched: the words keep their time over the whole
// video. One with a constant rate is copied as it is.
func TestOwnVideo_AVariableFrameRateIsKeptConstant(t *testing.T) {
	s := ownVideoServer(t)
	dir := t.TempDir()
	vfr := filepath.Join(dir, "vfr.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=duration=6:size=320x180:rate=30", "-f", "lavfi", "-i", "sine=duration=6:sample_rate=48000",
		"-vf", "select='not(mod(n,3))+gt(mod(n,50),40)'", "-fps_mode", "vfr", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", vfr).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	clip, err := musicmotion.ProbeClip(t.Context(), vfr)
	if err != nil || !clip.VariableRate {
		t.Fatalf("the fixture must be a variable-rate video: %+v, %v", clip, err)
	}
	info := &pieceInfo{ID: "mmp_vfrtest"}
	if err := s.mHandler.keepOwnVideo(t.Context(), info, vfr, "vfr.mp4", clip); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(s.mHandler.pieceSources(info.ID), "vfr.mp4")
	got, err := musicmotion.ProbeClip(t.Context(), kept)
	if err != nil || got.VariableRate {
		t.Errorf("the kept copy is still variable: %+v, %v", got, err)
	}
	if got.Width != 320 || got.Height != 180 || got.Seconds < 5.5 || got.Seconds > 6.2 {
		t.Errorf("the kept copy changed the picture: %+v", got)
	}
	hash := func(p string) string {
		out, err := exec.Command("ffmpeg", "-v", "error", "-i", p, "-map", "0:a:0", "-c", "copy", "-f", "md5", "-").CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	if hash(kept) != hash(vfr) {
		t.Error("the sound of the video was not kept as it is")
	}
	// a constant rate is copied byte for byte
	cfr := filepath.Join(s.Workspace.SourcesDir("songs"), "mi-video.mp4")
	cinfo, _ := musicmotion.ProbeClip(t.Context(), cfr)
	if cinfo.VariableRate {
		t.Fatal("the constant-rate fixture reads as variable")
	}
	info2 := &pieceInfo{ID: "mmp_cfrtest"}
	if err := s.mHandler.keepOwnVideo(t.Context(), info2, cfr, "mi-video.mp4", cinfo); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(cfr)
	b, _ := os.ReadFile(filepath.Join(s.mHandler.pieceSources(info2.ID), "mi-video.mp4"))
	if string(a) != string(b) {
		t.Error("a constant-rate video must be copied as it is")
	}
}

// A request without client is as good as one with it (the contract says client is optional): the piece is made with no label.
func TestOwnVideo_ClientIsOptional(t *testing.T) {
	s := ownVideoServer(t)
	code, body := postOwnVideo(t, s, ownVideoBody(map[string]any{"client": nil}))
	if code != http.StatusAccepted {
		t.Fatalf("%d %s", code, body)
	}
}

// A failed request is undone for good: the definition kept in the database and the one in the folder both lose the track, and the next request neither
// numbers its track after it nor reuses its WAV.
func TestOwnVideo_AFailedRequestIsUndoneInTheDatabaseAndTheFolder(t *testing.T) {
	s := ownVideoServer(t)
	beforeFiles, beforeDef := ownVideoState(t, s)
	for i := 0; i < 2; i++ {
		if code, body := postOwnVideo(t, s, ownVideoBody(map[string]any{"preset": "no-such-style"})); code != http.StatusUnprocessableEntity {
			t.Fatalf("%d %s", code, body)
		}
	}
	files, def := ownVideoState(t, s)
	if strings.Join(files, ",") != strings.Join(beforeFiles, ",") || def != beforeDef {
		t.Fatalf("a failed request left something: %v -> %v\n%s", beforeFiles, files, def)
	}
	if on, err := os.ReadFile(filepath.Join(s.Workspace.ProjectDir("songs"), "scenes.yaml")); err == nil && strings.Contains(string(on), "own_song") {
		t.Errorf("the definition in the folder still has the track:\n%s", on)
	}
	code, body := postOwnVideo(t, s, ownVideoBody(nil))
	if code != http.StatusAccepted || !strings.Contains(string(body), `"track_id":"mi-cancion"`) {
		t.Fatalf("the next request should have the first name: %d %s", code, body)
	}
}
