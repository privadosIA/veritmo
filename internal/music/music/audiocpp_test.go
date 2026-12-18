package music

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/runner"
	"veritmo/internal/project/config"
)

// argOf is the value that follows a flag in the arguments, "" when it is not there; optionOf the value of a --request-option key.
func argOf(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func optionOf(args []string, key string) string {
	for i, a := range args {
		if a == "--request-option" && i+1 < len(args) && strings.HasPrefix(args[i+1], key+"=") {
			return strings.TrimPrefix(args[i+1], key+"=")
		}
	}
	return ""
}

func aceRequest() Request {
	seed := int64(42)
	return Request{Caption: "warm indie pop", Lyrics: "[Verse]\nhello there", Duration: 90, VocalLanguage: "en", Seed: &seed, SynthModel: "ace-music/ace-music-v1-flash-q8_0.gguf"}
}

func TestBuildAudioCppCall_ACEMusicSendsTheCaptionLyricsLengthAndLanguage(t *testing.T) {
	call, err := BuildAudioCppCall(aceRequest(), "/m/music", "/o/song.wav", "", 0, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	a := call.Args
	if argOf(a, "--family") != "ace_music" || argOf(a, "--task") != "gen" || argOf(a, "--model") != "/m/music/ace-music/ace-music-v1-flash-q8_0.gguf" || argOf(a, "--backend") != "best" {
		t.Errorf("program arguments: %v", a)
	}
	if argOf(a, "--text") != "warm indie pop" || optionOf(a, "lyrics") != "[Verse]\nhello there" || optionOf(a, "duration_sec") != "90" || optionOf(a, "language") != "en" {
		t.Errorf("the song: %v", a)
	}
	if argOf(a, "--seed") != "42" || argOf(a, "--out") != "/o/song.wav" || call.OutDir != "" {
		t.Errorf("seed and output: %v", a)
	}
}

func TestBuildAudioCppCall_AnInstrumentalSendsNoLyrics(t *testing.T) {
	req := aceRequest()
	req.Lyrics, req.VocalLanguage = instrumentalTx, ""
	call, err := BuildAudioCppCall(req, "/m", "/o.wav", "", 0, "", "vulkan", 6)
	if err != nil {
		t.Fatal(err)
	}
	if optionOf(call.Args, "lyrics") != "" || optionOf(call.Args, "language") != "" || argOf(call.Args, "--backend") != "vulkan" || argOf(call.Args, "--threads") != "6" {
		t.Errorf("an instrumental: %v", call.Args)
	}
}

func TestBuildAudioCppCall_YuE2ReadsLyricsAndStyleAndAsksForTheScore(t *testing.T) {
	seed := int64(7)
	req := Request{Lyrics: "[Verse]\nhi\n[Chorus]\nsing", YuE2Style: "English, indie pop", Cot: "full", Seed: &seed, SynthModel: "yue2/yue2-3b-q8_0.gguf"}
	call, err := BuildAudioCppCall(req, "/m", "/o.wav", "", 0, "/w/out", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	a := call.Args
	if argOf(a, "--family") != "yue2" || argOf(a, "--model") != "/m/yue2" {
		t.Errorf("yue2 is given its folder: %v", a)
	}
	if argOf(a, "--lyrics") != req.Lyrics || optionOf(a, "style") != "English, indie pop" || optionOf(a, "cot") != "full" || argOf(a, "--out-dir") != "/w/out" || call.OutDir != "/w/out" {
		t.Errorf("the song and its score: %v", a)
	}
	req.Cot = "off"
	call, _ = BuildAudioCppCall(req, "/m", "/o.wav", "", 0, "/w/out", "", 0)
	if optionOf(call.Args, "cot") != "off" || call.OutDir != "" || argOf(call.Args, "--out-dir") != "" {
		t.Errorf("with cot off there is no score to keep: %v", call.Args)
	}
}

func TestBuildAudioCppCall_StableAudioPicksTheLengthAndRepaintsARange(t *testing.T) {
	seed := int64(3)
	music := Request{Caption: "uplifting house", Duration: 30, Seed: &seed, SynthModel: "stable-audio/stable-audio-3-small-music-q8_0.gguf"}
	call, err := BuildAudioCppCall(music, "/m", "/o.wav", "", 0, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if argOf(call.Args, "--family") != "stable_audio" || argOf(call.Args, "--model") != "/m/stable-audio/stable-audio-3-small-music-q8_0.gguf" || argOf(call.Args, "--duration-seconds") != "30" {
		t.Errorf("music: %v", call.Args)
	}
	music.Duration = 0
	call, _ = BuildAudioCppCall(music, "/m", "/o.wav", "", 0, "", "", 0)
	if argOf(call.Args, "--duration-seconds") != "30" {
		t.Errorf("a track with no length is 30 s: %v", call.Args)
	}

	repaint := music
	repaint.TaskType, repaint.RepaintStart, repaint.RepaintEnd = config.TaskRepaint, f64(2.5), f64(3.5)
	call, err = BuildAudioCppCall(repaint, "/m", "/o.wav", "/w/source.wav", 10, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	a := call.Args
	if argOf(a, "--audio") != "/w/source.wav" || optionOf(a, "audio_input_kind") != "inpaint_audio" || optionOf(a, "inpaint_mask_start_sec") != "2.5" || optionOf(a, "inpaint_mask_end_sec") != "3.5" || argOf(a, "--duration-seconds") != "10" {
		t.Errorf("a repaint is as long as its source: %v", a)
	}
}

func TestBuildAudioCppCall_WhatTheGeneratorCannotDoIsRefusedWithTheField(t *testing.T) {
	long := aceRequest()
	long.Duration = 700
	cover := aceRequest()
	cover.TaskType = config.TaskCover
	noLyrics := Request{YuE2Style: "pop", SynthModel: "yue2/yue2-3b-q8_0.gguf"}
	noStyle := Request{Lyrics: "[Verse]\nhi", SynthModel: "yue2/yue2-3b-q8_0.gguf"}
	tooLong := Request{Caption: "x", Duration: 200, SynthModel: "stable-audio/stable-audio-3-small-music-q8_0.gguf"}
	sfxRepaint := Request{Caption: "x", TaskType: config.TaskRepaint, RepaintStart: f64(1), RepaintEnd: f64(2), SynthModel: "stable-audio/stable-audio-3-small-sfx-q8_0.gguf"}
	backwards := Request{Caption: "x", TaskType: config.TaskRepaint, RepaintStart: f64(3), RepaintEnd: f64(2), SynthModel: "stable-audio/stable-audio-3-small-music-q8_0.gguf"}
	stranger := Request{Caption: "x", SynthModel: "acestep-v15-turbo-Q8_0.gguf"}
	for name, tc := range map[string]struct {
		req  Request
		want string
	}{
		"ace too long":    {long, "duration_seconds:"},
		"ace cover":       {cover, "task:"},
		"yue2 no lyrics":  {noLyrics, "lyrics:"},
		"yue2 no style":   {noStyle, "tags:"},
		"sa3 too long":    {tooLong, "duration_seconds:"},
		"sa3 sfx repaint": {sfxRepaint, "task:"},
		"sa3 backwards":   {backwards, "repaint_end:"},
		"not a model":     {stranger, "synth_model"},
	} {
		_, err := BuildAudioCppCall(tc.req, "/m", "/o.wav", "/w/s.wav", 10, "", "", 0)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want an error with %q, got %v", name, tc.want, err)
		}
	}
	// the medium model reaches 380 s
	medium := Request{Caption: "x", Duration: 300, SynthModel: "stable-audio/stable-audio-3-medium-q8_0.gguf"}
	if _, err := BuildAudioCppCall(medium, "/m", "/o.wav", "", 0, "", "", 0); err != nil {
		t.Errorf("300 s with the medium model: %v", err)
	}
}

func TestAudioCppFamily(t *testing.T) {
	for in, want := range map[string]string{
		"ace-music/x.gguf": "ace-music", "yue2/x.gguf": "yue2", "stable-audio/x.gguf": "stable-audio",
		"acestep-v15-turbo-Q8_0.gguf": "", "heartmula": "", "diffrhythm2": "", "other/x.gguf": "",
	} {
		if got := AudioCppFamily(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestScorePathOfNamesTheScoreOfTheSongWhateverItsFormat(t *testing.T) {
	for in, want := range map[string]string{
		"cache/music/a.mp3": "cache/music/a.abc", "cache/music/a.mp3.wav": "cache/music/a.abc", "cache/music/a.wav": "cache/music/a.abc", "out/x/song.mp3": "out/x/song.abc",
	} {
		if got := ScorePathOf(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// fakeAudioCpp imitates audiocpp_cli: it writes a song to --out and, when it is given --out-dir, a score there.
func fakeAudioCpp(t *testing.T, score string) *runner.FakeRunner {
	t.Helper()
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		switch inv.Name {
		case BinaryAudioCpp:
			if err := os.WriteFile(argOf(inv.Args, "--out"), make([]byte, 4096), 0o644); err != nil {
				t.Error(err)
			}
			if dir := argOf(inv.Args, "--out-dir"); dir != "" && score != "" {
				os.MkdirAll(dir, 0o755)
				os.WriteFile(filepath.Join(dir, "score.abc"), []byte(score), 0o644)
			}
		case "ffmpeg":
			os.WriteFile(inv.Args[len(inv.Args)-1], make([]byte, 44+48000*4*2), 0o644) // 2 s of 48 kHz stereo
		}
		return runner.ScriptedResult{}
	})
	return fr
}

func TestAudioCppEngine_MakesTheSongAsAWavAndKeepsTheScoreBesideIt(t *testing.T) {
	ws := Workspace{Base: t.TempDir()}
	fr := fakeAudioCpp(t, "X:1\nK:C\nCDEF|")
	req := Request{Lyrics: "[Verse]\nhi", YuE2Style: "pop", Cot: "full", SynthModel: "yue2/yue2-3b-q8_0.gguf"}
	body, _ := json.Marshal(req)
	e := AudioCppEngine{Runner: fr}
	if err := e.Synth(context.Background(), ws, "models/music", "", "cache/a.work", body, "wav", "cache/a.mp3.wav", []string{"CUDA_VISIBLE_DEVICES=1"}, nil); err != nil {
		t.Fatal(err)
	}
	call := fr.Calls()[0]
	if call.Name != "audiocpp_cli" || len(call.Env) != 1 || call.Env[0] != "CUDA_VISIBLE_DEVICES=1" || argOf(call.Args, "--out") != ws.abs("cache/a.mp3.wav") {
		t.Errorf("call = %s %v env %v", call.Name, call.Args, call.Env)
	}
	if fi, err := os.Stat(ws.abs("cache/a.mp3.wav")); err != nil || fi.Size() != 4096 {
		t.Errorf("the song is at its destination: %v", err)
	}
	if b, err := os.ReadFile(ws.abs("cache/a.abc")); err != nil || !strings.Contains(string(b), "K:C") {
		t.Errorf("the score is beside the song: %v", err)
	}
	if _, err := os.Stat(ws.abs("cache/a.work")); !os.IsNotExist(err) {
		t.Error("the scratch directory is removed")
	}
}

func TestAudioCppEngine_ASongWithoutAScoreLeavesNoOldOne(t *testing.T) {
	ws := Workspace{Base: t.TempDir()}
	os.MkdirAll(ws.abs("cache"), 0o755)
	os.WriteFile(ws.abs("cache/a.abc"), []byte("old"), 0o644)
	body, _ := json.Marshal(Request{Caption: "x", SynthModel: "stable-audio/stable-audio-3-small-music-q8_0.gguf"})
	if err := (AudioCppEngine{Runner: fakeAudioCpp(t, "")}).Synth(context.Background(), ws, "m", "", "cache/a.work", body, "wav", "cache/a.mp3.wav", nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ws.abs("cache/a.abc")); !os.IsNotExist(err) {
		t.Error("the score of an earlier song is not this song's")
	}
}

func TestAudioCppEngine_ARepaintConvertsItsSourceToWavAndMeasuresIt(t *testing.T) {
	ws := Workspace{Base: t.TempDir()}
	os.MkdirAll(ws.abs("sources"), 0o755)
	os.WriteFile(ws.abs("sources/base.mp3"), []byte("mp3"), 0o644)
	fr := fakeAudioCpp(t, "")
	body, _ := json.Marshal(Request{Caption: "fill", TaskType: config.TaskRepaint, RepaintStart: f64(0.5), RepaintEnd: f64(1), SynthModel: "stable-audio/stable-audio-3-small-music-q8_0.gguf"})
	e := AudioCppEngine{Runner: fr}
	if err := e.Synth(context.Background(), ws, "m", "", "cache/a.work", body, "wav", "cache/a.mp3.wav", nil, &SourceAudio{Path: "sources/base.mp3"}); err != nil {
		t.Fatal(err)
	}
	calls := fr.Calls()
	if len(calls) != 2 || calls[0].Name != "ffmpeg" || calls[1].Name != "audiocpp_cli" {
		t.Fatalf("calls: %+v", calls)
	}
	if argOf(calls[1].Args, "--audio") != ws.abs("cache/a.work/source.wav") || argOf(calls[1].Args, "--duration-seconds") != "2" {
		t.Errorf("the repaint is as long as its source (2 s): %v", calls[1].Args)
	}
}

func TestAudioCppEngine_Refusals(t *testing.T) {
	ws := Workspace{Base: t.TempDir()}
	e := AudioCppEngine{Runner: fakeAudioCpp(t, "")}
	ok, _ := json.Marshal(Request{Caption: "x", SynthModel: "ace-music/ace-music-v1-flash-q8_0.gguf"})
	if err := e.Synth(context.Background(), ws, "m", "", "w", ok, "mp3", "a.mp3", nil, nil); err == nil || !strings.Contains(err.Error(), "WAV") {
		t.Errorf("mp3 is made by the pipeline: %v", err)
	}
	if err := e.Synth(context.Background(), ws, "m", "", "w", ok, "wav", "a.wav", nil, &SourceAudio{Ref: "sources/r.mp3"}); err == nil || !strings.Contains(err.Error(), "reference") {
		t.Errorf("a reference: %v", err)
	}
	if _, err := e.Compose(context.Background(), ws, "m", "w", Request{}, nil); err == nil {
		t.Error("there is no compose phase")
	}
	silent := runner.NewFakeRunner() // the program exits well and writes nothing
	if err := (AudioCppEngine{Runner: silent}).Synth(context.Background(), ws, "m", "", "w", ok, "wav", "a.wav", nil, nil); err == nil || !strings.Contains(err.Error(), "did not write a song") {
		t.Errorf("no song: %v", err)
	}
}

func TestBuildRequest_TheAudioCppGeneratorsTakeNoACEStepModelAndTheYuE2StyleComesFromTheTags(t *testing.T) {
	m := &config.Music{Generator: config.GeneratorYuE2, StylePrefix: "English", Cot: "melody", Adapter: "lora"}
	req := BuildRequest(cfgWith(m), config.Track{ID: "a", Prompt: "indie pop", Tags: "pop,piano", Lyrics: "[Verse]\nhi"}, 5)
	if req.SynthModel != "yue2" || req.LMModel != "" || req.Adapter != "" {
		t.Errorf("model fields: %+v", req)
	}
	if req.YuE2Style != "English, pop, piano" || req.Cot != "melody" {
		t.Errorf("style %q cot %q", req.YuE2Style, req.Cot)
	}
	raw, _ := json.Marshal(BuildRequest(cfgWith(&config.Music{Generator: config.GeneratorACEMusic}), config.Track{ID: "a", Prompt: "p"}, 5))
	if strings.Contains(string(raw), "yue2_") || strings.Contains(string(raw), "lm_model") || !strings.Contains(string(raw), `"synth_model":"ace-music"`) {
		t.Errorf("an ace-music request: %s", raw)
	}
}
