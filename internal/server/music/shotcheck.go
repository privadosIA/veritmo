package music

// shotcheck.go: POST /api/projects/{id}/shot-check (openspec change import-timed-shot-prompt, 2.3). The length of a line of a shot prompt is an estimate, so once the
// clips are made Whisper reads what each one says and the answer lists the lines that a join cut or that were not said. It changes nothing.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"veritmo/internal/music/transcribe"
	"veritmo/internal/project/pipeline"
	"veritmo/internal/server/api"
	"veritmo/internal/story"
)

type shotCheckClip struct {
	Scene    string   `json:"scene"`
	Expected []string `json:"expected"`
	Heard    string   `json:"heard"`
	Problems []string `json:"problems"`
}

// POST /api/projects/{id}/shot-check
//
//	-> 200 {"checked": 3, "clips": [{scene, expected, heard, problems}], "problems": ["scene s03: the line «…» was cut at its end …"], "no_clip": ["s05"]}
//
// A scene that has lines the video model says is read from its kept clip (out/clips/<scene>.mp4, the scene's clip with its audio); one with no clip yet is in `no_clip`. Whisper needs memory,
// so it waits for the runs: 409 while one is queued or active, and 503 without whisper-cli.
func (h *Handler) handleShotCheck(w http.ResponseWriter, r *http.Request) {
	id, ok := h.ws.RequireProject(w, r)
	if !ok {
		return
	}
	cfg, err := h.ws.ProjectConfig(id)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	bin, model, size, problem := h.whisperReady()
	if problem != nil {
		problem.write(w)
		return
	}
	if problem := h.whisperRoom(size); problem != nil {
		problem.write(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), transcribeTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "shotcheck-*")
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	defer os.RemoveAll(dir)
	tool := transcribe.Tool{Runner: h.host.Runner(), Binary: bin, Model: model, KeepRepeats: true}

	out := struct {
		Checked  int             `json:"checked"`
		Clips    []shotCheckClip `json:"clips"`
		Problems []string        `json:"problems"`
		NoClip   []string        `json:"no_clip"`
	}{Clips: []shotCheckClip{}, Problems: []string{}, NoClip: []string{}}
	for _, sc := range cfg.Scenes {
		expected := story.ExpectedLines(sc)
		if len(expected) == 0 {
			continue
		}
		clip := filepath.Join(h.ws.ProjectDir(id), filepath.FromSlash(pipeline.KeptClipsDir), sc.ID+".mp4")
		if _, err := os.Stat(clip); err != nil {
			out.NoClip = append(out.NoClip, sc.ID)
			continue
		}
		wav := filepath.Join(dir, sc.ID+".wav")
		args := []string{"-y", "-v", "error", "-i", clip, "-vn", "-ac", "1", "-ar", "16000"}
		if s := sc.SilenceSeconds; s != nil && *s > 0 {
			args = append(args, "-t", fmt.Sprintf("%.3f", *s)) // the kept animation may be longer than the scene (it plays back and forth)
		}
		if _, err := h.host.Runner().Run(ctx, "ffmpeg", append(args, wav)); err != nil {
			api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, fmt.Sprintf("scene %s: cannot read the audio of its clip: %s", sc.ID, api.LastLines(err.Error(), 3)))
			return
		}
		res, err := tool.Run(ctx, wav, "")
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("scene %s: whisper failed: %v", sc.ID, err))
			return
		}
		problems := story.CheckSpeech(sc.ID, expected, res.Text)
		out.Checked++
		out.Clips = append(out.Clips, shotCheckClip{Scene: sc.ID, Expected: expected, Heard: strings.TrimSpace(res.Text), Problems: append([]string{}, problems...)})
		out.Problems = append(out.Problems, problems...)
	}
	api.WriteJSON(w, http.StatusOK, out)
}
