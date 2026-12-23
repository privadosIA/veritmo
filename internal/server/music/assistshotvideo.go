package music

// assistshotvideo.go: POST /api/assist/shot-prompt/from-video (openspec change shot-prompt-from-video). The person uploads a video, from anywhere, and gets a timed
// shot prompt that describes it: the vision model says what happens in each block between its cuts, Whisper gives the words with their seconds and the writer puts
// both in the headings format. Nothing is created and nothing is kept: the upload lives in a temporary folder that is removed when the answer leaves.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/assistant/describe"
	"veritmo/internal/music/transcribe"
	"veritmo/internal/platform/probe"
	"veritmo/internal/platform/settings"
	"veritmo/internal/server/api"
	"veritmo/internal/server/assistant"
	"veritmo/internal/story"
)

// shotVideoTimeout bounds the whole work: the cuts, the frames, Whisper, the vision model and the writer.
const shotVideoTimeout = 30 * time.Minute

// What the notes say of a video with nothing to hear.
const (
	noSoundTrack = "the video has no sound track"
	silentSound  = "the sound track is silent"
)

// shotVideoFieldMax is the longest a text field of the upload can be.
const shotVideoFieldMax = 4096

// speechModelRe is what the name of a Whisper model file can be: a file of the models folder, never a path.
var speechModelRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.bin$`)

// HeardLineOut is a line Whisper heard in the video, with its seconds.
type HeardLineOut struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// GuessedLineOut is a line whose speaker was guessed, as data (the same lines the warnings name in words): the text, the second it starts and who was given it,
// `subject` (a face is on screen in its block) or `offscreen` (no face).
type GuessedLineOut struct {
	Line    string  `json:"line"`
	At      float64 `json:"at"`
	Speaker string  `json:"speaker"`
}

// ShotPromptFromVideoAnswer is the answer of POST /api/assist/shot-prompt/from-video: the answer of the writer from an idea plus what was heard and seen.
type ShotPromptFromVideoAnswer struct {
	ShotPromptWriteAnswer
	// Heard are the lines Whisper heard, with their seconds (the lines of the text come from them).
	Heard []HeardLineOut `json:"heard"`
	// Guessed are the lines whose speaker is a guess, one for each line heard (the text of the prompt names the speaker of each): a client can show them to correct.
	Guessed []GuessedLineOut `json:"guessed"`
	// SubjectUnknown: the age of a person could not be judged: the text describes the video without them and its subject is blank, to be filled in.
	SubjectUnknown bool `json:"subject_unknown"`
	// FramesUsed is how many frames of the video were shown to the vision model.
	FramesUsed int `json:"frames_used"`
	// VisionModel is the model that looked at the frames.
	VisionModel string `json:"vision_model"`
}

// POST /api/assist/shot-prompt/from-video  multipart: video, language?, model?, vision_model?, provider?, speech_model?
//
//	-> ShotPromptWriteAnswer + {"heard": [{start, end, text}], "frames_used", "vision_model"}
//
// The video (at most 120 s and at least 5 s) is cut at its shot changes into blocks; a few frames of each go to the vision model of the describing task, Whisper
// gives the words with their seconds and the text model of the shot prompt task writes the prompt from those notes, checked by the reader with one retry. Who says
// each line is a guess (a face on screen is the subject), and a warning lists the lines it guessed. `provider` replaces the routing of both tasks for this call;
// `model` is the model that writes and `vision_model` the one that looks. A remote provider needs the consent it already needs: frames of the video leave this
// computer. The age check stops a video in which someone is, or looks, under 18, and says which blocks; when an age cannot be judged the video is described
// without the person (`subject_unknown`), and refused if it shows nudity. It has the guards of every task
// of the assistant (409 with a run in progress, the memory rule, the model's refusal). Nothing of the video is kept.
func (h *Handler) handleAssistShotPromptFromVideo(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp("", "shotvideo-*")
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	fields, video, ok := readShotVideoUpload(w, r, dir)
	if !ok {
		return
	}
	bad := func(msg string) { api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, msg) }
	language := strings.TrimSpace(fields["language"])
	if language != "" && language != "es" && language != "en" {
		bad(`language must be "es" or "en": the reader knows the headings of those two`)
		return
	}
	speechModel := strings.TrimSpace(fields["speech_model"])
	if speechModel != "" && !speechModelRe.MatchString(speechModel) {
		bad("speech_model must be the name of a Whisper model file (a .bin of models/whisper)")
		return
	}
	provider := strings.TrimSpace(fields["provider"])

	// Both tasks answer to the same provider for this call; each one checks its routing, its consent and the run in progress.
	ctx, ok := h.assistant.GateTask(w, r, provider, settings.TaskDescribeVideo)
	if !ok {
		return
	}
	if _, ok := h.assistant.GateTask(w, r, provider, settings.TaskShotPrompt); !ok {
		return
	}
	bin, whisperPath, modelSize, problem := h.whisperReady()
	if problem != nil {
		problem.write(w)
		return
	}
	if speechModel != "" {
		path := filepath.Join(h.whisperDir, speechModel)
		fi, err := os.Stat(path)
		if err != nil || !fi.Mode().IsRegular() {
			bad(fmt.Sprintf("the Whisper model %q is not in models/whisper", speechModel))
			return
		}
		whisperPath, modelSize = path, fi.Size()
	}
	if problem := h.whisperRoom(modelSize); problem != nil {
		problem.write(w)
		return
	}

	ctx, cancel := context.WithTimeout(ctx, shotVideoTimeout)
	defer cancel()
	run := h.host.Runner()
	dur, err := probe.Duration(ctx, run, video)
	if err != nil {
		if r.Context().Err() == nil {
			bad(fmt.Sprintf("cannot read this video: %s", api.LastLines(err.Error(), 3)))
		}
		return
	}
	secs := dur.Seconds()
	switch {
	case secs > assist.MaxVideoSeconds:
		bad(fmt.Sprintf("the video lasts %d s and the longest is %d s: cut it or send a part", int(secs), assist.MaxVideoSeconds))
		return
	case secs < assist.MinShotSeconds:
		bad(fmt.Sprintf("the video lasts %.1f s and the shortest is %d s", secs, assist.MinShotSeconds))
		return
	}

	// What is heard.
	tool := transcribe.Tool{Runner: run, Binary: bin, Model: whisperPath, KeepRepeats: true}
	lines, spoken, sound, ok := h.hearShotVideo(w, r, ctx, tool, video, dir, language)
	if !ok {
		return
	}

	// What is seen.
	see := h.assistant.SeeVideoRun
	if see == nil {
		see = assistant.DefaultSeeVideo
	}
	seen, err := see(ctx, video, strings.TrimSpace(fields["vision_model"]), lines)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		h.writeShotVideoError(w, err)
		return
	}

	// What is written.
	notes := assist.ShotNotes{Duration: seen.Duration, Language: spoken, Blocks: seen.Blocks, Look: seen.Look, Lines: lines, Sound: sound,
		SubjectUnknown: seen.SubjectUnknown, Cuts: seen.Cuts,
		Silent: sound == silentSound || sound == noSoundTrack}
	warnings := append([]string{}, seen.Warnings...)
	writeLang := language
	if writeLang == "" {
		writeLang = "en"
		if spoken == "es" {
			writeLang = "es"
		} else if len(lines) > 0 && spoken != "en" {
			warnings = append(warnings, fmt.Sprintf("the words were heard in %q and the headings are in English: the lines are kept as heard", spoken))
		}
	}
	in := assist.ShotPromptInput{Video: &notes, Language: writeLang, Seconds: math.Round(secs), Check: story.CheckShotText, KeepProblems: true}
	write := h.assistant.AssistShotPromptRun
	if write == nil {
		write = assistant.DefaultAssistShotPrompt
	}
	got, err := write(ctx, in, strings.TrimSpace(fields["model"]))
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		h.writeShotVideoError(w, err)
		return
	}
	warnings = append(warnings, notes.Warnings()...)
	warnings = append(warnings, got.Warnings...)
	if got.Seconds != in.Seconds {
		warnings = append(warnings, fmt.Sprintf("the video lasts %g seconds and the text lasts %g: check the times before converting it", in.Seconds, got.Seconds))
	}
	heard := make([]HeardLineOut, len(lines))
	for i, l := range lines {
		heard[i] = HeardLineOut{Start: round2(l.Start), End: round2(l.End), Text: l.Text}
	}
	guessed := []GuessedLineOut{}
	for _, p := range notes.Place() {
		guessed = append(guessed, GuessedLineOut{Line: p.Text, At: round2(p.Start), Speaker: p.Speaker})
	}
	api.WriteJSON(w, http.StatusOK, ShotPromptFromVideoAnswer{
		ShotPromptWriteAnswer: ShotPromptWriteAnswer{Text: got.Text, Blocks: got.Blocks, Seconds: got.Seconds, Model: got.Model, Warnings: warnings},
		Heard:                 heard, Guessed: guessed, SubjectUnknown: seen.SubjectUnknown, FramesUsed: seen.Frames, VisionModel: seen.Model,
	})
}

// hearShotVideo reads the words of the video with their seconds and says what the sound track is. A video with no sound track has no lines and says so; a failure
// of Whisper is answered here (ok is false then).
func (h *Handler) hearShotVideo(w http.ResponseWriter, r *http.Request, ctx context.Context, tool transcribe.Tool, video, dir, language string) (lines []assist.HeardLine, spoken, sound string, ok bool) {
	run := h.host.Runner()
	if _, err := probe.AudioStream(ctx, run, video); err != nil {
		if errors.Is(err, probe.ErrNoAudio) {
			return nil, "", noSoundTrack, true
		}
		if r.Context().Err() == nil {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("cannot read the sound of this video: %s", api.LastLines(err.Error(), 3)))
		}
		return nil, "", "", false
	}
	wav := filepath.Join(dir, "audio.wav")
	if !h.toWhisperWAV(w, r, ctx, video, wav, 0) {
		return nil, "", "", false
	}
	heard, err := tool.RunWords(ctx, wav, language)
	if err != nil {
		if r.Context().Err() != nil {
			return nil, "", "", false
		}
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			api.WriteError(w, http.StatusGatewayTimeout, api.CodeInternal, "reading the video took too long and was stopped")
			return nil, "", "", false
		}
		api.WriteError(w, http.StatusBadGateway, api.CodeInternal, err.Error())
		return nil, "", "", false
	}
	words := make([]assist.HeardWord, len(heard.Words))
	for i, x := range heard.Words {
		words[i] = assist.HeardWord{Text: x.Text, Start: x.Start, End: x.End}
	}
	lines = assist.LinesFromWords(words, 0)
	spoken = heard.Language
	if spoken == "" {
		spoken = language
	}
	if len(lines) == 0 {
		spoken = ""
	}
	switch lufs, err := probe.Loudness(ctx, run, video); {
	case errors.Is(err, probe.ErrSilent):
		sound = silentSound
	case err != nil:
		// not measured: nothing is said of it
	case len(lines) == 0:
		sound = fmt.Sprintf("there is sound (%.0f LUFS) and no speech was heard in it: music or ambience, which the video's own audio does not tell apart", lufs)
	default:
		sound = fmt.Sprintf("speech was heard (%.0f LUFS); whether music plays under it is not known", lufs)
	}
	return lines, spoken, sound, true
}

// writeShotVideoError answers the failures of the vision and writing steps with their own statuses.
func (h *Handler) writeShotVideoError(w http.ResponseWriter, err error) {
	if assistant.IsDescribeError(err) {
		assistant.WriteDescribeError(w, err)
		return
	}
	api.WriteAssistError(w, err)
}

// readShotVideoUpload reads the multipart body into dir: the file part `video` is written there (never to memory) and the other parts are text fields. It answers
// the 400 or 413 itself.
func readShotVideoUpload(w http.ResponseWriter, r *http.Request, dir string) (fields map[string]string, video string, ok bool) {
	api.RaiseBodyLimit(w, r, describe.MaxVideoBytes+(1<<20))
	mr, err := r.MultipartReader()
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the body must be multipart/form-data with the video in the part `video`")
		return nil, "", false
	}
	fields = map[string]string{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			shotVideoReadError(w, r, err)
			return nil, "", false
		}
		if part.FormName() == "video" && part.FileName() != "" {
			if video != "" {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "send one video")
				return nil, "", false
			}
			if kind, err := describe.KindOf(part.FileName()); err != nil || kind != describe.KindVideo {
				api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the video must be an mp4, mov, webm, mkv or avi file")
				return nil, "", false
			}
			if video, err = saveShotVideoPart(part, dir); err != nil {
				shotVideoReadError(w, r, err)
				return nil, "", false
			}
			continue
		}
		b, err := io.ReadAll(io.LimitReader(part, shotVideoFieldMax+1))
		if err != nil {
			shotVideoReadError(w, r, err)
			return nil, "", false
		}
		if len(b) > shotVideoFieldMax {
			api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("the field %q is too long", part.FormName()))
			return nil, "", false
		}
		fields[part.FormName()] = string(b)
	}
	if video == "" {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, "the video is missing: send it in the multipart part `video`")
		return nil, "", false
	}
	return fields, video, true
}

// saveShotVideoPart writes the file part to dir under a name of its own (the name the client gave is only used for its extension).
func saveShotVideoPart(part *multipart.Part, dir string) (string, error) {
	path := filepath.Join(dir, "upload"+strings.ToLower(filepath.Ext(part.FileName())))
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, part)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return path, err
}

func shotVideoReadError(w http.ResponseWriter, r *http.Request, err error) {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		api.WriteError(w, http.StatusRequestEntityTooLarge, api.CodeInvalid, fmt.Sprintf("the video is larger than %d MB", describe.MaxVideoBytes>>20))
	case r.Context().Err() == nil:
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("cannot read the upload: %v", err))
	}
}
