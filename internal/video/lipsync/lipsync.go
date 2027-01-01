// Package lipsync describes the lip-sync service (dotnet/musetalk, the C# port of MuseTalk 1.5) and the client that talks to it. The service re-syncs the
// mouth of a clip to a voice. It is EXPERIMENTAL and its result is poor: every place that offers it says so with Warning. It is started and stopped by the
// user from the Environment screen like the vision service, and the program never starts it by itself.
package lipsync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
)

// Warning is the one text that says what lip sync is. Whatever offers it (the answer of chop/project, the log of a run, the contract, the features, the
// Environment card, the documentation) uses these words, and a test fails when one of them does not.
const Warning = "Lip sync is experimental and the result is poor (the mouth is redrawn at low resolution and can look soft or pasted on). Leave it off unless you want to try it."

// Version is the version of the service this program is made for.
const Version = "1"

// What the engine is made of.
const (
	// Container is the name the program keeps the service's state under (there is no container: it is a process).
	Container = "vt-musetalk"
	// WeightsDir is where the model files live, relative to the project root.
	WeightsDir = "models/musetalk"
	// MinFreeMB is the free memory a card must have: the peak measured on an RTX 4070 was 10 110 MiB (the ONNX Runtime arena), the 8 GB cards were not measured.
	MinFreeMB = 11000
	// Precision is the one the service is started with: fp16 loads the UNet in 1.6 GB instead of 3.3 and was faster (5.6 s against 7.0 s for a 2 s clip).
	Precision = "fp16"
)

// ExportCommand is what makes the model files: they are not downloaded (the UNet's training data carries a licence risk the person who makes them takes).
const ExportCommand = "bash scripts/export-lipsync-models.sh"

// Files returns the model files the service reads for a precision (fp32 or fp16), in the order of the pipeline.
func Files(precision string) []string {
	if precision == "" {
		precision = Precision
	}
	return []string{
		"face_detector_full_range.onnx", "face_landmarker.onnx",
		"whisper_tiny_encoder." + precision + ".onnx",
		"vae_encoder." + precision + ".onnx", "vae_decoder." + precision + ".onnx",
		"unet." + precision + ".onnx", "unet." + precision + ".onnx.data",
	}
}

// Missing returns the model files, among the ones of the precision, that are not in dir (or are empty).
func Missing(dir string) []string {
	var out []string
	for _, f := range Files(Precision) {
		if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
			out = append(out, f)
		}
	}
	return out
}

var spec = musicsvc.Spec{
	Name: "Lip sync (MuseTalk, experimental)", Version: Version, Container: Container, WeightsDir: WeightsDir,
	MinFreeMB: MinFreeMB, Sends: "video clips and voice",
	Missing: Missing,
	// they cannot be downloaded: the person makes them
	WeightsHint: "they are not downloaded, make them with `" + ExportCommand + "`",
	Service:     musicsvc.ServiceSpec{Dir: "musetalk", DLL: "musetalk-service.dll", Prefix: "MUSETALK", Env: []string{"MUSETALK_PRECISION=" + Precision}},
}

// Spec is the description of the service, for the code that is the same for every service.
func Spec() musicsvc.Spec { return spec }

// Engine is the service on this machine; it never uses another machine's.
type Engine struct {
	Runner runner.CommandRunner
	// Models is the absolute path of the model folder (models/musetalk).
	Models string
	// Services runs the .NET service (bin/services/musetalk).
	Services *musicsvc.ServiceHost
}

// Core is the shared engine, for the server to start and stop the service. It never starts it by itself.
func (e Engine) Core() *musicsvc.Engine {
	return &musicsvc.Engine{
		Spec:    spec,
		Local:   musicsvc.Local{Spec: spec, Runner: e.Runner, Models: e.Models, Services: e.Services},
		NoStart: true,
	}
}

// --- the client ---------------------------------------------------------------------------------

// ErrBusy is what a second job gets while the service has one running (the service does one at a time).
var ErrBusy = errors.New("the lip-sync service is busy with another clip")

// ErrUntouched is what a job is answered with when the service left the clip as it is: the face is under about 100 px tall in most frames, or it goes away for
// longer than the hold. The step keeps the scene's clip and says the reason.
var ErrUntouched = errors.New("the service left the clip as it is")

// ErrNoFace is what a clip gets when the service cannot process it (no face it accepts, a size it cannot take): the message says what.
var ErrNoFace = errors.New("the clip cannot be lip-synced")

// Request is one job. Paths are absolute and on the machine the service runs on; Out must not be Video.
type Request struct {
	Video string `json:"video"`
	Audio string `json:"audio"`
	Out   string `json:"out"`
	// BboxShift, Batch, ColorMatch and FaceHold are MuseTalk's options; zero leaves the service's default (ColorMatch zero means "off": use a pointer value of 1 for the default).
	BboxShift  int      `json:"bbox_shift,omitempty"`
	Batch      int      `json:"batch,omitempty"`
	ColorMatch *float64 `json:"color_match,omitempty"`
	FaceHold   *int     `json:"face_hold,omitempty"`
}

// Result is what a job says: the output has the input's frames, size and rate and no audio.
type Result struct {
	Out               string  `json:"out"`
	Frames            int     `json:"frames"`
	FPS               float64 `json:"fps"`
	Width             int     `json:"width"`
	Height            int     `json:"height"`
	VideoSeconds      float64 `json:"video_seconds"`
	AudioSeconds      float64 `json:"audio_seconds"`
	FramesWithoutFace int     `json:"frames_without_face"`
	FramesFollowed    int     `json:"frames_followed"`
	Device            string  `json:"device"`
	// Untouched is true when the service left the clip as it is (its face is too small to redraw, or goes away for longer than the hold): Out is then a copy of the
	// input and Reason says why. A clip is never half redrawn.
	Untouched bool   `json:"untouched"`
	Reason    string `json:"reason"`
}

// jobTimeout bounds one job: a 5 s clip takes 12 s on a card and 3.5 minutes on the CPU.
const jobTimeout = 30 * time.Minute

// Lipsync asks the service to re-sync the mouth of Video to Audio and write Out (POST /lipsync). A busy service answers ErrBusy and a clip it cannot
// process ErrNoFace (both wrapped with the service's own words).
func Lipsync(ctx context.Context, c *musicsvc.Client, req Request, cleared agegate.Cleared) (Result, error) {
	// No mouth is redrawn in a clip that did not go through the age check.
	if err := cleared.Covers(req.Video); err != nil {
		return Result{}, err
	}
	var out Result
	status, err := c.Call(ctx, http.MethodPost, "/lipsync", req, &out, jobTimeout)
	switch {
	case err == nil:
		return out, nil
	case status == http.StatusConflict:
		return Result{}, fmt.Errorf("%w: %v", ErrBusy, err)
	case status == http.StatusUnprocessableEntity:
		return Result{}, fmt.Errorf("%w: %v", ErrNoFace, err)
	}
	return Result{}, err
}
