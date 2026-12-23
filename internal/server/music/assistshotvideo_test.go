package music

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/describe"
	"veritmo/internal/platform/runner"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/assistant"
)

const videoWords = `{"result":{"language":"en"},"transcription":[
 {"offsets":{"from":800,"to":1300},"text":" Welcome"},
 {"offsets":{"from":1300,"to":2500},"text":" friends."},
 {"offsets":{"from":9000,"to":9500},"text":" Later"},
 {"offsets":{"from":9500,"to":10400},"text":" on."}]}`

const shotVideoText = "DURATION: 12 s\nSUBJECT: A woman of thirty.\nSEQUENCE:\n[0–6 s]\n00:00 — She looks at the camera.\n00:01 — She says: \"Welcome friends.\"\n[6–12 s]\n00:07 — She looks away.\n00:09 — She says: \"Later on.\"\n"

// shotVideoFake answers the programs of the route: ffprobe (length and sound track), ffmpeg (the wav and the loudness) and Whisper.
func shotVideoFake(t *testing.T, s *testServer, seconds, loudness string, audio bool) {
	t.Helper()
	fr := whisperSetup(t, s, true, videoWords)
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		args := strings.Join(inv.Args, " ")
		switch inv.Name {
		case "ffprobe":
			if strings.Contains(args, "stream=codec_name") {
				if !audio {
					return runner.ScriptedResult{Stdout: []byte(`{"streams":[]}`)}
				}
				return runner.ScriptedResult{Stdout: []byte(`{"streams":[{"codec_name":"aac","sample_rate":"48000","channels":2}]}`)}
			}
			return runner.ScriptedResult{Stdout: []byte(`{"format":{"duration":"` + seconds + `"}}`)}
		case "ffmpeg":
			if strings.Contains(args, "ebur128") {
				return runner.ScriptedResult{Stdout: []byte("lavfi.r128.I=" + loudness + "\n")}
			}
			return runner.ScriptedResult{Err: os.WriteFile(inv.Args[len(inv.Args)-1], []byte("WAV"), 0o644)}
		case "/fake/whisper-cli":
			for i, a := range inv.Args {
				if a == "-of" {
					return runner.ScriptedResult{Err: os.WriteFile(inv.Args[i+1]+".json", []byte(videoWords), 0o644)}
				}
			}
		}
		return runner.ScriptedResult{}
	})
}

// shotVideoSeams makes the vision model and the writer answer without a model; it returns what the writer was told and how many times the vision ran.
func shotVideoSeams(s *testServer, seenErr error) (*assist.ShotPromptInput, *int) {
	vision := 0
	s.Assistant.SeeVideoRun = func(ctx context.Context, path, model string, lines []assist.HeardLine) (assistant.VideoSeen, error) {
		vision++
		if _, err := os.Stat(path); err != nil {
			return assistant.VideoSeen{}, err
		}
		if seenErr != nil {
			return assistant.VideoSeen{}, seenErr
		}
		return assistant.VideoSeen{Duration: 12, Model: "gemma4:26b", Frames: 6, Warnings: []string{"a block was merged"},
			Look: assist.VideoLook{Subject: "A woman of thirty", Framing: "Medium close-up", Lighting: "Window light"},
			Blocks: []assist.VideoBlock{
				{Start: 0, End: 6, Action: "She looks at the camera.", Face: true},
				{Start: 6, End: 12, Action: "She looks away.", Face: false},
			}}, nil
	}
	return shotWriteSeam(s, shotVideoText, nil), &vision
}

// postVideo sends a multipart request with the given fields and, when file is not empty, a part `video` with that name.
func postVideo(t *testing.T, s *testServer, file string, fields map[string]string) (int, ShotPromptFromVideoAnswer, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if file != "" {
		fw, err := mw.CreateFormFile("video", file)
		if err != nil {
			t.Fatal(err)
		}
		fw.Write([]byte("not really a video"))
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/assist/shot-prompt/from-video", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var a ShotPromptFromVideoAnswer
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	return rec.Code, a, rec.Body.String()
}

func TestShotPromptFromVideo_WritesThePromptFromWhatWasSeenAndHeard(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12.04", "-23.0", true)
	seen, vision := shotVideoSeams(s, nil)

	code, a, body := postVideo(t, s, "take.mp4", map[string]string{"language": "en"})
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if a.Text != shotVideoText || a.Blocks != 2 || a.Model != "qwen3:8b" || a.VisionModel != "gemma4:26b" || a.FramesUsed != 6 || *vision != 1 {
		t.Fatalf("answer: %s", body)
	}
	if len(a.Heard) != 2 || a.Heard[0].Text != "Welcome friends." || a.Heard[0].Start != 0.8 || a.Heard[1].Text != "Later on." || a.Heard[1].Start != 9 {
		t.Errorf("heard = %+v", a.Heard)
	}
	// The guesses are data too, one for each line heard, with their second and who was given them.
	if len(a.Guessed) != 2 || a.Guessed[0] != (GuessedLineOut{Line: "Welcome friends.", At: 0.8, Speaker: "subject"}) || a.Guessed[1] != (GuessedLineOut{Line: "Later on.", At: 9, Speaker: "offscreen"}) {
		t.Errorf("guessed = %+v", a.Guessed)
	}
	if !strings.Contains(body, `"guessed":[{"line":"Welcome friends.","at":0.8,"speaker":"subject"}`) {
		t.Errorf("the body does not carry guessed: %s", body)
	}
	// The writer is given the notes, the length of the video and the checks.
	for _, want := range []string{"BLOCK 1 [0 s–6 s] (a face on screen)", `Heard at 00:00 (the person on screen, guessed): "Welcome friends."`,
		`Heard at 00:09 (voice off screen, guessed): "Later on."`, "Subject: A woman of thirty", "Sound: speech was heard (-23 LUFS)"} {
		if !strings.Contains(seen.Video.Text(), want) {
			t.Errorf("the notes lack %q:\n%s", want, seen.Video.Text())
		}
	}
	if seen.Idea != "" || seen.Language != "en" || seen.Seconds != 12 || seen.Check == nil || !seen.KeepProblems {
		t.Errorf("the writer is told: %+v", *seen)
	}
	// The guesses and the merge are said.
	joined := strings.Join(a.Warnings, "\n")
	for _, want := range []string{"a block was merged", "«Welcome friends.» at 00:00 was given to the person on screen", "«Later on.» at 00:09 was given to an off-screen voice"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings lack %q: %q", want, a.Warnings)
		}
	}
	// Nothing of the video is kept.
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "shotvideo-*")); len(left) != 0 {
		t.Errorf("the upload stays: %v", left)
	}
}

func TestShotPromptFromVideo_NoSpeechAndNoSoundTrack(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", false)
	seen, _ := shotVideoSeams(s, nil)
	code, a, body := postVideo(t, s, "take.webm", map[string]string{"language": "es"})
	if code != http.StatusOK || len(a.Heard) != 0 {
		t.Fatalf("%d %s", code, body)
	}
	if a.Guessed == nil || len(a.Guessed) != 0 || !strings.Contains(body, `"guessed":[]`) {
		t.Errorf("a video with no lines has an empty list, not a missing one: %s", body)
	}
	if !strings.Contains(seen.Video.Text(), "Speech: none was heard. Write no spoken line.") || !strings.Contains(seen.Video.Text(), "Sound: the video has no sound track") || seen.Language != "es" {
		t.Errorf("notes %q language %q", seen.Video.Text(), seen.Language)
	}
	for _, w := range a.Warnings {
		if strings.Contains(w, "guess") {
			t.Errorf("a video with no lines guesses no speaker: %q", w)
		}
	}
}

func TestShotPromptFromVideo_SilentSoundIsSaid(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-inf", true)
	seen, _ := shotVideoSeams(s, nil)
	if code, _, body := postVideo(t, s, "take.mp4", map[string]string{"language": "en"}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if !strings.Contains(seen.Video.Text(), "Sound: the sound track is silent") {
		t.Errorf("notes %q", seen.Video.Text())
	}
}

func TestShotPromptFromVideo_RefusesWhatItCannotRead(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", true)
	_, vision := shotVideoSeams(s, nil)
	for name, c := range map[string]struct {
		file   string
		fields map[string]string
	}{
		"no video":        {"", map[string]string{"language": "en"}},
		"not a video":     {"notes.txt", nil},
		"a picture":       {"a.png", nil},
		"language":        {"take.mp4", map[string]string{"language": "fr"}},
		"speech model":    {"take.mp4", map[string]string{"speech_model": "../x.bin"}},
		"absent model":    {"take.mp4", map[string]string{"speech_model": "nothing.bin"}},
		"field too large": {"take.mp4", map[string]string{"model": strings.Repeat("a", 5000)}},
	} {
		if code, _, body := postVideo(t, s, c.file, c.fields); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	shotVideoFake(t, s, "130", "-23.0", true)
	if code, _, body := postVideo(t, s, "take.mp4", nil); code != http.StatusBadRequest || !strings.Contains(body, "longest is 120 s") {
		t.Errorf("too long: %d %s", code, body)
	}
	shotVideoFake(t, s, "3.2", "-23.0", true)
	if code, _, body := postVideo(t, s, "take.mp4", nil); code != http.StatusBadRequest || !strings.Contains(body, "shortest is 5 s") {
		t.Errorf("too short: %d %s", code, body)
	}
	if *vision != 0 {
		t.Errorf("a refused video reaches the vision model %d times", *vision)
	}
}

func TestShotPromptFromVideo_NeedsWhisper(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", true)
	s.whisperDir = t.TempDir() // no model in it
	shotVideoSeams(s, nil)
	if code, _, body := postVideo(t, s, "take.mp4", nil); code != http.StatusServiceUnavailable || !strings.Contains(body, "get-whisper") {
		t.Errorf("%d %s", code, body)
	}
}

func TestShotPromptFromVideo_AMinorStopsItAndNamesTheBlocks(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", true)
	seen, _ := shotVideoSeams(s, &describe.MinorBlocksError{Blocks: []describe.MinorBlock{{Block: 2, ShotRange: describe.ShotRange{Start: 6, End: 12}}}})
	code, _, body := postVideo(t, s, "take.mp4", map[string]string{"language": "en"})
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "describe_minor") || !strings.Contains(body, "block 2 (6.0–12.0 s)") || !strings.Contains(body, "Cut those parts out") ||
		!strings.Contains(body, "photos, paintings or screens") || !strings.Contains(body, `"reason":"under_18"`) || !strings.Contains(body, `"ranges":[{"start":6,"end":12}]`) {
		t.Fatalf("%d %s", code, body)
	}
	if seen.Check != nil {
		t.Error("nothing is written when the age check stops the video")
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "shotvideo-*")); len(left) != 0 {
		t.Errorf("the upload stays: %v", left)
	}
}

func TestShotPromptFromVideo_RefusalsOfTheModels(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", true)
	shotVideoSeams(s, &describe.RefusedError{Model: "gemma4:26b"})
	if code, _, body := postVideo(t, s, "take.mp4", map[string]string{"language": "en"}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "describe_refused") {
		t.Errorf("the vision model refuses: %d %s", code, body)
	}
	shotVideoSeams(s, nil)
	shotWriteSeam(s, "", assist.ErrRefused)
	if code, _, body := postVideo(t, s, "take.mp4", map[string]string{"language": "en"}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "assist_refused") {
		t.Errorf("the writer refuses: %d %s", code, body)
	}
	shotWriteSeam(s, "", errors.New("the model fell over"))
	if code, _, _ := postVideo(t, s, "take.mp4", map[string]string{"language": "en"}); code != http.StatusBadGateway {
		t.Errorf("a failure of the writer: %d", code)
	}
}

func TestShotPromptFromVideo_AProblemOfTheReaderIsAWarningNotAFailure(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", true)
	shotVideoSeams(s, nil)
	s.Assistant.AssistShotPromptRun = func(ctx context.Context, in assist.ShotPromptInput, model string) (assist.ShotPromptResult, error) {
		return assist.ShotPromptResult{Text: shotVideoText, Blocks: 2, Seconds: 10, Model: "qwen3:8b",
			Warnings: []string{"the reader found: a line is longer than a clip (correct it in the text before converting it)"}}, nil
	}
	code, a, body := postVideo(t, s, "take.mp4", map[string]string{"language": "en"})
	joined := strings.Join(a.Warnings, "\n")
	if code != http.StatusOK || !strings.Contains(joined, "the reader found") || !strings.Contains(joined, "the video lasts 12 seconds and the text lasts 10") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestShotPromptFromVideo_ARemoteProviderNeedsConsentForFramesOfTheVideo(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12", "-23.0", true)
	_, vision := shotVideoSeams(s, nil)
	if _, err := settings.AddProvider(settings.Provider{ID: "cloud", Name: "Cloud", Type: settings.TypeOpenAI, BaseURL: "https://example.com/v1", TextModel: "m", VisionModel: "v"}); err != nil {
		t.Fatal(err)
	}
	code, _, body := postVideo(t, s, "take.mp4", map[string]string{"provider": "cloud", "language": "en"})
	if code != http.StatusBadRequest || !strings.Contains(body, "consent_required") || !strings.Contains(body, "frames of your videos") {
		t.Fatalf("%d %s", code, body)
	}
	if *vision != 0 {
		t.Error("a refused call reaches the vision model")
	}
}

func TestShotPromptFromVideo_IsListedInTheFeatures(t *testing.T) {
	s := mmServer(t)
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/catalog", nil)
	if !strings.Contains(rec.Body.String(), `"shot_prompt_from_video"`) {
		t.Errorf("features: %s", rec.Body.String()[:min(400, rec.Body.Len())])
	}
}

func TestShotPromptFromVideo_APersonNotJudgedLeavesTheSubjectBlank(t *testing.T) {
	s, _ := newProjectsServer(t)
	shotVideoFake(t, s, "12.0", "-20", true)
	in, _ := shotVideoSeams(s, nil)
	see := s.Assistant.SeeVideoRun
	s.Assistant.SeeVideoRun = func(ctx context.Context, path, model string, lines []assist.HeardLine) (assistant.VideoSeen, error) {
		seen, err := see(ctx, path, model, lines)
		seen.SubjectUnknown, seen.Look.Subject = true, ""
		return seen, err
	}
	code, a, body := postVideo(t, s, "a.mp4", nil)
	if code != http.StatusOK || !a.SubjectUnknown {
		t.Fatalf("%d %s", code, body)
	}
	if !in.Video.SubjectUnknown || !strings.Contains(in.Video.Text(), "Leave SUBJECT blank") {
		t.Errorf("the writer is not told: %s", in.Video.Text())
	}
}
