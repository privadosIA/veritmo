package music

// The scenarios of the written movements (specs/written-gestures), with an engine of shell scripts and a writer that understands by heart.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/music/musicmotion/looks"
	"veritmo/internal/video/motion"
)

type gestureWriter string

// The writer understands a sentence with what it is made of, and translates a corrected one.
func (w gestureWriter) Write(_ context.Context, system, _ string, _ int) (string, error) {
	if strings.Contains(system, "corrected") {
		return `{"language": "Spanish", "en": "a person hops on one leg"}`, nil
	}
	return string(w), nil
}

// gestureRig is a server whose engine is a script and whose pictures are not drawn.
type gestureRig struct {
	*testServer
	dir string // where the engine reads what it gives and writes how it was run
}

// gestureServer is a server with a fake engine. The attempts whose number is in wrong come out with the body falling to the floor, the first time.
func gestureServer(t *testing.T) gestureRig {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake engine is a shell script")
	}
	wave := houseMotion(t, "wave")
	s := mmServer(t)
	t.Setenv("OLLAMA_HOST", "http://127.0.0.1:1") // the models of the person are not let go of by a test
	dir := t.TempDir()
	write := func(name string, values []float32) {
		b := make([]byte, 0, 4*len(values))
		for _, v := range values {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("root", wave.Root)
	write("turns", wave.Turns)
	fallen := append([]float32{}, wave.Root...) // the hips on the floor from the middle on
	for f := len(fallen) / 6; f < len(fallen)/3; f++ {
		fallen[3*f+1] = 0.1
	}
	write("fallen", fallen)
	script := filepath.Join(dir, "generate")
	body := `#!/bin/sh
d=` + dir + `
tab=$(printf '\t')
if [ -e $d/oom ]; then echo 'vk::Device::allocateMemory: ErrorOutOfDeviceMemory out of memory' >&2; exit 1; fi
while IFS=$tab read -r tr st seed out fr prompt; do
  echo "$seed $(cat $prompt)" >> $d/calls
  cp $d/root $out/root_positions.f32; cp $d/turns $out/local_rotations_xyzw.f32
  if [ -e $d/fall-$seed ]; then cp $d/fallen $out/root_positions.f32; fi
  printf 'OK\t%s\t30\n' $fr
  if [ -e $d/slow ]; then exec sleep 30; fi
done
`
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	s.gestureEngine = func() (gestures.Engine, []string) {
		return gestures.Engine{Generate: script, Encode: script, Embedded: script, MotionModel: "m", TextModel: "t",
			Card: func(context.Context) gestures.Card { return gestures.Card{Use: true} }}, nil
	}
	s.gesturePicture = func(_ context.Context, _ motion.Page, out string) error {
		return os.WriteFile(out, []byte("a video"), 0o600)
	}
	s.motionWriter = func(context.Context) (motion.Writer, motion.ModelInfo, error) {
		return gestureWriter(`{"en":"a person walks with a limp","you":"una persona anda cojeando","things":[]}`), motion.ModelInfo{}, nil
	}
	t.Cleanup(s.stopGestures)
	return gestureRig{s, dir}
}

func (g gestureRig) calls(t *testing.T) []string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(g.dir, "calls"))
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func (g gestureRig) ask(t *testing.T, body map[string]any) GestureJob {
	t.Helper()
	rec := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures", body)
	if rec.Code != http.StatusAccepted {
		t.Fatal(rec.Code, rec.Body)
	}
	return jobOf(t, rec)
}

func jobOf(t *testing.T, rec *httptest.ResponseRecorder) GestureJob {
	t.Helper()
	var job GestureJob
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatal(err, rec.Body)
	}
	return job
}

// until reads the job until what is asked of it holds.
func (g gestureRig) until(t *testing.T, id string, holds func(GestureJob) bool) GestureJob {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		rec := doJSON(t, g.Handler(), http.MethodGet, "/api/music-motion/gestures/jobs/"+id, nil)
		job := jobOf(t, rec)
		if holds(job) {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("still %+v", job)
		}
	}
}

func ended(j GestureJob) bool { return !j.working() }

func TestGestures_ASentence(t *testing.T) {
	g := gestureServer(t)
	job := g.ask(t, map[string]any{"say": "anda cojeando", "look": "miniature", "seconds": 5})
	if len(job.Attempts) != 3 || job.Attempts[0].State != attemptMaking || job.Seconds != 5 {
		t.Fatalf("%+v", job)
	}
	job = g.until(t, job.ID, ended)
	if job.State != gestureDone || job.Understood == nil || job.Understood.You != "una persona anda cojeando" || len(job.Attempts) != 3 || job.AsWritten {
		t.Fatalf("%+v", job)
	}
	for i, a := range job.Attempts {
		if a.State != attemptReady || a.Seed != gestureSeeds[i] || a.Preview == "" || a.Wrong != "" {
			t.Errorf("%+v", a)
		}
		rec := doJSON(t, g.Handler(), http.MethodGet, a.Preview, nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "video/mp4" {
			t.Error(rec.Code, rec.Body)
		}
	}
	if calls := g.calls(t); len(calls) != 3 || calls[0] != "11 a person walks with a limp" {
		t.Errorf("the engine was run with %q", calls)
	}
	// nothing is kept until the person keeps it
	rec := doJSON(t, g.Handler(), http.MethodGet, "/api/music-motion/gestures", nil)
	if !strings.Contains(rec.Body.String(), `"gestures":[]`) {
		t.Error(rec.Body)
	}
	base := "/api/music-motion/gestures/jobs/" + job.ID + "/attempts/2/keep"
	if rec := doJSON(t, g.Handler(), http.MethodPost, base, map[string]any{"title": " "}); rec.Code != http.StatusUnprocessableEntity {
		t.Error("no title:", rec.Code, rec.Body)
	}
	rec = doJSON(t, g.Handler(), http.MethodPost, base, map[string]any{"title": "cojo"})
	var kept GestureView
	if err := json.Unmarshal(rec.Body.Bytes(), &kept); err != nil || rec.Code != http.StatusCreated || kept.Seed != 4242 || kept.Does != "mine:"+kept.ID ||
		kept.Say != "anda cojeando" || kept.EN != "a person walks with a limp" {
		t.Fatal(rec.Code, rec.Body, err)
	}

	// what is kept: read, renamed, exported, imported and deleted
	one := "/api/music-motion/gestures/kept/" + kept.ID
	if rec := doJSON(t, g.Handler(), http.MethodPatch, one, map[string]any{"title": "cojo lento"}); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "cojo lento") {
		t.Error(rec.Code, rec.Body)
	}
	file := doJSON(t, g.Handler(), http.MethodGet, one+"/export", nil)
	if file.Code != http.StatusOK || !strings.Contains(file.Header().Get("Content-Disposition"), ".json") {
		t.Fatal(file.Code, file.Body)
	}
	var fields map[string]any
	_ = json.Unmarshal(file.Body.Bytes(), &fields)
	imported := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures/import", fields)
	if imported.Code != http.StatusCreated || strings.Contains(imported.Body.String(), kept.ID) {
		t.Error(imported.Code, imported.Body)
	}
	for what, change := range map[string]func(f map[string]any){
		"another number of joints": func(f map[string]any) { f["joints"] = 24 },
		"values that are no numbers": func(f map[string]any) {
			raw := []byte{}
			for range 60 * (3 + 4*30) {
				raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(float32(math.NaN())))
			}
			f["motion"] = raw // json writes bytes as base64
		},
		"a field it has not": func(f map[string]any) { f["code"] = "x" },
	} {
		bad := map[string]any{}
		for k, v := range fields {
			bad[k] = v
		}
		change(bad)
		if rec := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures/import", bad); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	if rec := doJSON(t, g.Handler(), http.MethodDelete, one, nil); rec.Code != http.StatusNoContent {
		t.Error(rec.Code, rec.Body)
	}
	if rec := doJSON(t, g.Handler(), http.MethodGet, one, nil); rec.Code != http.StatusNotFound {
		t.Error(rec.Code, rec.Body)
	}
	var list GestureList
	_ = json.Unmarshal(doJSON(t, g.Handler(), http.MethodGet, "/api/music-motion/gestures", nil).Body.Bytes(), &list)
	if len(list.Gestures) != 1 || list.Gestures[0].Title != "cojo lento" {
		t.Errorf("%+v", list)
	}

	// a job that ended is forgotten on asking
	at := "/api/music-motion/gestures/jobs/" + job.ID
	if rec := doJSON(t, g.Handler(), http.MethodDelete, at, nil); rec.Code != http.StatusNoContent {
		t.Error(rec.Code, rec.Body)
	}
	if rec := doJSON(t, g.Handler(), http.MethodGet, at, nil); rec.Code != http.StatusNotFound {
		t.Error(rec.Code, rec.Body)
	}
}

func TestGestures_CorrectedThereAndThing(t *testing.T) {
	g := gestureServer(t)
	job := g.ask(t, map[string]any{"say": "baila tocando la guitarra", "understood": "una persona salta a la pata coja", "look": "diagram", "takes": 1, "seconds": 30})
	job = g.until(t, job.ID, ended)
	if job.Understood == nil || job.Understood.EN != "a person hops on one leg" || job.Understood.You != "una persona salta a la pata coja" || job.AsWritten ||
		job.Seconds != 10 || len(job.Attempts) != 1 {
		t.Fatalf("%+v", job)
	}
	if calls := g.calls(t); calls[0] != "11 a person hops on one leg" {
		t.Errorf("the model is asked the corrected text in English: %q", calls)
	}
	var names []string
	for _, m := range job.There {
		names = append(names, m.Name)
	}
	if len(job.There) == 0 || !strings.Contains(strings.Join(names, " "), "dance") {
		t.Errorf("the movements there are: %v", names)
	}
	if len(job.Without) == 0 || !strings.Contains(job.Without[0], "guitarra") {
		t.Errorf("without %q", job.Without)
	}
}

func TestGestures_AWrongAttemptIsMadeOnceMore(t *testing.T) {
	g := gestureServer(t)
	for _, seed := range []string{"4242", "90210", strconv.Itoa(90210 + otherSeed)} {
		if err := os.WriteFile(filepath.Join(g.dir, "fall-"+seed), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	job := g.until(t, g.ask(t, map[string]any{"say": "anda", "look": "miniature"}).ID, ended)
	if job.State != gestureDone || len(job.Attempts) != 3 {
		t.Fatalf("%+v", job)
	}
	if a := job.Attempts[1]; a.Seed != 4242+otherSeed || a.Wrong != "" {
		t.Errorf("the second came out right with another seed: %+v", a)
	}
	if a := job.Attempts[2]; a.Seed != 90210+otherSeed || a.Wrong == "" {
		t.Errorf("the third came out wrong again and says it: %+v", a)
	}
	if calls := g.calls(t); len(calls) != 5 {
		t.Errorf("%q", calls)
	}
}

func TestGestures_Stopped(t *testing.T) {
	g := gestureServer(t)
	if err := os.WriteFile(filepath.Join(g.dir, "slow"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	job := g.ask(t, map[string]any{"say": "anda", "look": "miniature"})
	g.until(t, job.ID, func(j GestureJob) bool { return j.Attempts[0].Preview != "" })
	if rec := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures", map[string]any{"say": "salta", "look": "miniature"}); rec.Code != http.StatusConflict {
		t.Error("one at a time:", rec.Code, rec.Body)
	}
	started := time.Now()
	rec := doJSON(t, g.Handler(), http.MethodDelete, "/api/music-motion/gestures/jobs/"+job.ID, nil)
	stopped := jobOf(t, rec)
	if rec.Code != http.StatusOK || stopped.State != gestureCancelled || len(stopped.Attempts) != 1 || time.Since(started) > 10*time.Second {
		t.Fatalf("%d %+v", rec.Code, stopped)
	}
	rec = doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures/jobs/"+job.ID+"/attempts/1/keep", map[string]any{"title": "el que hubo"})
	if rec.Code != http.StatusCreated {
		t.Error("what was made can be kept:", rec.Code, rec.Body)
	}
	// and the card is free for the next
	if err := os.Remove(filepath.Join(g.dir, "slow")); err != nil {
		t.Fatal(err)
	}
	g.until(t, g.ask(t, map[string]any{"say": "salta", "look": "miniature", "takes": 1}).ID, ended)
}

func TestGestures_WhatIsMissingAndNoMemory(t *testing.T) {
	g := gestureServer(t)
	for what, body := range map[string]map[string]any{
		"no sentence": {"look": "miniature"}, "no look": {"say": "anda", "look": "watercolour"}, "four takes": {"say": "anda", "look": "miniature", "takes": 4},
	} {
		if rec := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	if err := os.WriteFile(filepath.Join(g.dir, "oom"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	job := g.until(t, g.ask(t, map[string]any{"say": "anda", "look": "miniature"}).ID, ended)
	if job.State != gestureFailed || !strings.Contains(job.Error, "not enough memory") || len(job.Attempts) != 0 || !job.Slower {
		t.Errorf("%+v", job)
	}

	// the engine of this machine, which has neither the programs nor the models of a test
	g.gestureEngine = nil
	rec := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures", map[string]any{"say": "anda", "look": "miniature"})
	for _, what := range []string{"kimodo-soma-rp-v1.1-f32.gguf", "Llama-3-Kimodo-Q8_0.gguf", "tokenizer.gguf"} {
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), what) {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	}
}

// The picture of an attempt as the look draws it: small, short and silent.
func TestGestures_ThePictureOfAnAttempt(t *testing.T) {
	b, err := motion.Find("")
	if err != nil {
		t.Skip(err)
	}
	take, _, err := gestures.Fit(houseMotion(t, "wave"))
	if err != nil {
		t.Fatal(err)
	}
	for _, look := range []string{looks.Miniature, looks.Diagram, looks.Comic} {
		out := filepath.Join(t.TempDir(), look+".mp4")
		page, err := looks.MovePage(look, gestures.Movement{Take: take}.Move(), 2)
		if err == nil {
			err = drawMovement(t.Context(), b.Path, page, out)
		}
		if err != nil {
			t.Fatal(look, err)
		}
		if fi, err := os.Stat(out); err != nil || fi.Size() < 2000 || fi.Size() > 200<<10 {
			t.Errorf("%s: %v %v", look, fi, err)
		}
	}
}

// The picture of any movement, kept or of the house, is drawn the first time it is asked for and kept until what it shows changes.
func TestGestures_ThePictureOfAnyMovement(t *testing.T) {
	g := gestureServer(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var drawn []float64
	g.gesturePicture = func(_ context.Context, p motion.Page, out string) error {
		drawn = append(drawn, p.Duration)
		return os.WriteFile(out, []byte("a video"), 0o600)
	}
	get := func(path string) (int, string) {
		rec := doJSON(t, g.Handler(), http.MethodGet, "/api/music-motion/"+path, nil)
		if rec.Code == http.StatusOK && rec.Header().Get("Content-Type") != "video/mp4" {
			t.Errorf("%s: %s", path, rec.Header().Get("Content-Type"))
		}
		return rec.Code, rec.Body.String()
	}
	for range 2 {
		for _, path := range []string{"looks/miniature/gestures/wave/preview", "looks/diagram/gestures/wave/preview", "looks/miniature/gestures/window/preview"} {
			if code, body := get(path); code != http.StatusOK || body != "a video" {
				t.Fatal(path, code, body)
			}
		}
	}
	if len(drawn) != 3 {
		t.Errorf("drawn %d times, each picture once", len(drawn))
	}
	for _, path := range []string{"looks/miniature/gestures/fly/preview", "looks/watercolour/gestures/wave/preview", "gestures/kept/000000000000/preview"} {
		if code, body := get(path); code != http.StatusNotFound {
			t.Error(path, code, body)
		}
	}

	job := g.ask(t, map[string]any{"say": "que salude", "look": "diagram", "takes": 1})
	job = g.until(t, job.ID, ended)
	if len(job.There) != 1 || job.There[0].Preview != "/api/music-motion/looks/diagram/gestures/wave/preview" {
		t.Errorf("there: %+v", job.There)
	}
	rec := doJSON(t, g.Handler(), http.MethodPost, "/api/music-motion/gestures/jobs/"+job.ID+"/attempts/1/keep", map[string]any{"title": "Saludo"})
	var kept GestureView
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &kept) != nil {
		t.Fatal(rec.Code, rec.Body)
	}
	drawn = nil
	at := "gestures/kept/" + kept.ID + "/preview"
	for _, path := range []string{at, at + "?look=miniature", at + "?look=diagram", at + "?look=diagram"} {
		if code, body := get(path); code != http.StatusOK {
			t.Fatal(path, code, body)
		}
	}
	if code, _ := get(at + "?look=watercolour"); code != http.StatusBadRequest && code != http.StatusUnprocessableEntity {
		t.Error("a look there is not:", code)
	}
	files := func() []string {
		f, _ := filepath.Glob(filepath.Join(previewsDir(), "kept-"+kept.ID+"-*"))
		return f
	}
	if len(drawn) != 2 || drawn[0] != 5 || len(files()) != 2 { // the wave the engine of the test gives lasts 5 s
		t.Errorf("drawn %v, kept %v", drawn, files())
	}
	if rec := doJSON(t, g.Handler(), http.MethodDelete, "/api/music-motion/gestures/kept/"+kept.ID, nil); rec.Code != http.StatusNoContent {
		t.Fatal(rec.Code, rec.Body)
	}
	if len(files()) != 0 {
		t.Errorf("the pictures of a deleted movement stay: %v", files())
	}
}
