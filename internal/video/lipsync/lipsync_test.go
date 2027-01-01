package lipsync

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/platform/agegate/gatetest"
	"veritmo/internal/platform/musicsvc"
)

func TestMissing_NamesEveryFileOfThePrecisionThatIsNotThere(t *testing.T) {
	dir := t.TempDir()
	if got := Missing(dir); len(got) != len(Files(Precision)) {
		t.Fatalf("empty folder: %v", got)
	}
	for _, f := range Files(Precision) {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := Missing(dir); len(got) != 0 {
		t.Errorf("complete folder: %v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "unet."+Precision+".onnx.data"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Missing(dir); len(got) != 1 || !strings.HasSuffix(got[0], ".onnx.data") {
		t.Errorf("an empty weights file is not a model: %v", got)
	}
	if fp32 := Files("fp32"); !strings.Contains(strings.Join(fp32, " "), "unet.fp32.onnx.data") || strings.Contains(strings.Join(fp32, " "), "fp16") {
		t.Errorf("fp32 files: %v", fp32)
	}
}

func TestSpec_RunsAsAServiceTheProgramNeverStartsByItself(t *testing.T) {
	sp := Spec()
	if sp.Service.DLL != "musetalk-service.dll" || sp.Service.Dir != "musetalk" || sp.Service.Prefix != "MUSETALK" || sp.MinFreeMB != MinFreeMB {
		t.Errorf("service = %+v", sp.Service)
	}
	if got := strings.Join(sp.Service.Env, " "); got != "MUSETALK_PRECISION="+Precision {
		t.Errorf("env = %q", got)
	}
	if !strings.Contains(sp.Name, "experimental") {
		t.Errorf("the name of the service must say it is experimental: %q", sp.Name)
	}
	if !(Engine{}).Core().NoStart {
		t.Error("the program never starts it by itself")
	}
}

func TestWarning_SaysExperimentalAndPoor(t *testing.T) {
	for _, w := range []string{"experimental", "poor"} {
		if !strings.Contains(Warning, w) {
			t.Errorf("the warning does not say %q: %s", w, Warning)
		}
	}
}

func serve(t *testing.T, h http.HandlerFunc) *musicsvc.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return musicsvc.NewClient("Lip sync", srv.URL, "")
}

func TestLipsync_SendsTheJobAndReadsTheResult(t *testing.T) {
	var body map[string]any
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/lipsync" || r.Method != http.MethodPost {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, _ = w.Write([]byte(`{"out":"/o.mp4","frames":125,"fps":25,"width":768,"height":416,"video_seconds":5,"audio_seconds":5,"frames_without_face":3,"frames_followed":3,"device":"cuda"}`))
	})
	cm := 0.5
	got, err := Lipsync(context.Background(), c, Request{Video: "/v.mp4", Audio: "/a.wav", Out: "/o.mp4", ColorMatch: &cm}, gatetest.Everything())
	if err != nil {
		t.Fatal(err)
	}
	if got.Frames != 125 || got.FPS != 25 || got.FramesWithoutFace != 3 || got.Device != "cuda" {
		t.Errorf("result = %+v", got)
	}
	if body["video"] != "/v.mp4" || body["audio"] != "/a.wav" || body["out"] != "/o.mp4" || body["color_match"] != 0.5 {
		t.Errorf("body = %v", body)
	}
	if _, ok := body["bbox_shift"]; ok {
		t.Errorf("an option left alone must not be sent: %v", body)
	}
}

func TestLipsync_NamesWhatWentWrong(t *testing.T) {
	for _, tc := range []struct {
		status int
		msg    string
		want   error
	}{
		{http.StatusConflict, "a job is running (a.mp4 -> b.mp4, 4 s so far)", ErrBusy},
		{http.StatusUnprocessableEntity, "no face found in the clip", ErrNoFace},
		{http.StatusServiceUnavailable, "models missing in /m: unet.fp16.onnx", nil},
	} {
		c := serve(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"error":"` + tc.msg + `"}`))
		})
		_, err := Lipsync(context.Background(), c, Request{Video: "/v.mp4", Audio: "/a.wav", Out: "/o.mp4"}, gatetest.Everything())
		if err == nil || !strings.Contains(err.Error(), tc.msg) {
			t.Errorf("%d: %v", tc.status, err)
			continue
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%d: %v is not %v", tc.status, err, tc.want)
		}
		if tc.want == nil && (errors.Is(err, ErrBusy) || errors.Is(err, ErrNoFace)) {
			t.Errorf("%d: an unavailable service is neither busy nor a clip with no face: %v", tc.status, err)
		}
	}
}

func TestLipsync_ReadsThatTheServiceLeftTheClipAsItIs(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"out":"/o.mp4","frames":125,"fps":25,"width":768,"height":416,"untouched":true,"reason":"the face is under 100 px tall in most of the frames (0 of 125 are taller; the usual one is 62 px): too small to redraw"}`))
	})
	got, err := Lipsync(context.Background(), c, Request{Video: "/v.mp4", Audio: "/a.wav", Out: "/o.mp4"}, gatetest.Everything())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Untouched || !strings.Contains(got.Reason, "too small to redraw") {
		t.Errorf("result = %+v", got)
	}
	// a job that was done says it was not left as it is
	c = serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"out":"/o.mp4","frames":125,"untouched":false,"reason":null}`))
	})
	if got, err = Lipsync(context.Background(), c, Request{Video: "/v.mp4", Audio: "/a.wav", Out: "/o.mp4"}, gatetest.Everything()); err != nil || got.Untouched || got.Reason != "" {
		t.Errorf("result = %+v, %v", got, err)
	}
}
