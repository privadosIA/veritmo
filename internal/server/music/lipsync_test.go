package music

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/agegate/gatetest"
	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/proc"
	"veritmo/internal/platform/runner"
	"veritmo/internal/video/lipsync"
)

// lipsyncSetup is a server whose lip-sync service is installed (or not), has its model files (or not) and runs (or not), like visionSetup.
type lipsyncSetup struct {
	installed, models, running bool
	// smi is what nvidia-smi says (index, name, free MB, total MB per line); empty is a 12 GB card with 11.5 GB free.
	smi string
}

func lipsyncServer(t *testing.T, v lipsyncSetup) (*testServer, *[]map[string]any) {
	t.Helper()
	s, _ := newProjectsServer(t)
	t.Cleanup(s.Workspace.Shutdown)
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "nvidia-smi" {
			out := "0, NVIDIA GeForce RTX 4070, 11500, 12282\n"
			if v.smi != "" {
				out = v.smi
			}
			return runner.ScriptedResult{Stdout: []byte(out)}
		}
		return runner.ScriptedResult{}
	})
	s.heartMulaRunner = fr
	services, state := t.TempDir(), t.TempDir()
	if v.installed {
		if err := os.MkdirAll(filepath.Join(services, "musetalk"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(services, "musetalk", "musetalk-service.dll"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.Services = &musicsvc.ServiceHost{Dir: services, StateDir: state, Dotnet: "true"}
	s.lipsyncWeights = t.TempDir()
	if v.models {
		for _, f := range lipsync.Files(lipsync.Precision) {
			if err := os.WriteFile(filepath.Join(s.lipsyncWeights, f), []byte("onnx"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	var jobs []map[string]any
	if v.running {
		svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health":
				_, _ = w.Write([]byte(`{"ready":true,"version":"0.1.0","busy":false,"missing":[]}`))
			case "/lipsync":
				var body map[string]any
				_ = json.NewDecoder(r.Body).Decode(&body)
				jobs = append(jobs, body)
				_, _ = w.Write([]byte(`{"out":"/o.mp4","frames":25,"fps":25,"width":768,"height":416,"video_seconds":1,"audio_seconds":1,"frames_without_face":0,"frames_followed":0,"device":"cuda"}`))
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		t.Cleanup(svc.Close)
		u, _ := url.Parse(svc.URL)
		port, _ := strconv.Atoi(u.Port())
		started, _ := proc.StartTime(os.Getpid())
		st, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "port": port, "gpu": 0, "since": time.Now().UTC().Format(time.RFC3339),
			"start_time": started.UTC().Format(time.RFC3339Nano)})
		if err := os.WriteFile(filepath.Join(state, lipsync.Container+".json"), st, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.engines.ttl = 1
	return s, &jobs
}

func lipsyncReady(s *testServer) (bool, string) {
	return s.Models.Lipsync().Ready(context.Background())
}

func TestLipsync_NotInstalledSaysSo(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{models: true})
	ok, why := lipsyncReady(s)
	if ok || !strings.Contains(why, "not installed") {
		t.Errorf("ready = %v %q", ok, why)
	}
}

func TestLipsync_AMissingModelFileIsNamedWithTheCommandThatMakesIt(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true})
	ok, why := lipsyncReady(s)
	if ok || !strings.Contains(why, "unet."+lipsync.Precision+".onnx") || !strings.Contains(why, lipsync.ExportCommand) || !strings.Contains(why, lipsync.WeightsDir) {
		t.Errorf("ready = %v %q", ok, why)
	}
}

func TestLipsync_StoppedIsNotAvailableUntilTheUserStartsIt(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true, models: true})
	ok, why := lipsyncReady(s)
	if ok || !strings.Contains(why, "not running") || !strings.Contains(why, "Environment") {
		t.Errorf("ready = %v %q", ok, why)
	}
}

func TestLipsync_RunningIsAvailableAndTheJobGoesToIt(t *testing.T) {
	s, jobs := lipsyncServer(t, lipsyncSetup{installed: true, models: true, running: true})
	if ok, why := lipsyncReady(s); !ok {
		t.Fatalf("not ready: %s", why)
	}
	res, err := s.Models.Lipsync().Lipsync(context.Background(), "/tmp/v.mp4", "/tmp/a.wav", "/tmp/o.mp4", gatetest.Everything())
	if err != nil || res.Frames != 25 || res.Device != "cuda" {
		t.Fatalf("lipsync = %+v, %v", res, err)
	}
	if len(*jobs) != 1 || (*jobs)[0]["video"] != "/tmp/v.mp4" || (*jobs)[0]["audio"] != "/tmp/a.wav" || (*jobs)[0]["out"] != "/tmp/o.mp4" {
		t.Errorf("jobs = %v", *jobs)
	}
}

func TestLipsync_TheEnvironmentListsItWithoutStartingIt(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true, models: true})
	a := s.mHandler.LipsyncEngine().Availability(context.Background())
	if a.Available || a.Reason != musicsvc.ReasonNotRunning {
		t.Errorf("availability = %+v", a)
	}
	if got := s.mHandler.LipsyncEngine().Spec.Name; !strings.Contains(got, "experimental") {
		t.Errorf("the card must say it is experimental: %q", got)
	}
}

func TestLipsync_TheCardOfMissingModelsSaysHowToMakeThemAndNotToDownloadThem(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true})
	a := s.mHandler.LipsyncEngine().Availability(context.Background())
	if a.Reason != musicsvc.ReasonNoWeights || !strings.Contains(a.Detail, lipsync.ExportCommand) || len(a.Missing) == 0 {
		t.Fatalf("availability = %+v", a)
	}
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/musetalk/start", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), lipsync.ExportCommand) || strings.Contains(rec.Body.String(), "Add it from Models") {
		t.Errorf("start = %d %s", rec.Code, rec.Body.String())
	}
}

func TestLipsync_TheCatalogListsItAsExperimentalWithItsWarningAndWhyItCannotBeUsed(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true})
	var c PieceCatalog
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/catalog", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
	has := false
	for _, f := range c.Features {
		has = has || f == "lipsync"
	}
	if !has || len(c.Experimental) != 1 {
		t.Fatalf("features %v experimental %v", c.Features, c.Experimental)
	}
	e := c.Experimental[0]
	if e.Feature != "lipsync" || e.Warning != lipsync.Warning || e.Available || !strings.Contains(e.Reason, lipsync.ExportCommand) {
		t.Errorf("experimental = %+v", e)
	}
}

func TestLipsync_TheCatalogSaysItIsAvailableWhenTheServiceRuns(t *testing.T) {
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true, models: true, running: true})
	var c PieceCatalog
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/music-motion/catalog", nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &c)
	if len(c.Experimental) != 1 || !c.Experimental[0].Available || c.Experimental[0].Reason != "" {
		t.Errorf("experimental = %+v", c.Experimental)
	}
}

func TestLipsync_ACardWithTooLittleMemoryMakesItUnavailableAndNothingElse(t *testing.T) {
	// an 8 GB card: the service is not offered (the peak measured was 10.1 GB) and the reason says how much it needs
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true, models: true, smi: "0, NVIDIA GeForce RTX 5060, 7900, 8151\n"})
	ok, why := lipsyncReady(s)
	if ok || !strings.Contains(why, "no GPU has") || !strings.Contains(why, "10.7 GB") {
		t.Errorf("ready = %v %q", ok, why)
	}
	if v, vwhy := ready(s); v || strings.Contains(vwhy, "no GPU") {
		t.Errorf("the vision service must not be affected: %v %q", v, vwhy)
	}
}

func TestLipsync_StartingItOnACardWithoutRoomIsRefusedWithTheMemoryItNeeds(t *testing.T) {
	// the card is big enough but busy: 3 GB free
	s, _ := lipsyncServer(t, lipsyncSetup{installed: true, models: true, smi: "0, NVIDIA GeForce RTX 4070, 3000, 12282\n"})
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/music/engines/musetalk/start", nil)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "10.7 GB") || !strings.Contains(rec.Body.String(), "2.9 GB free") {
		t.Errorf("start = %d %s", rec.Code, rec.Body.String())
	}
}

func TestLipsync_ChopProjectOffByDefaultAndWarnedWhenAskedFor(t *testing.T) {
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe is not installed")
	}
	s := mmServer(t)
	castSong(t, s)
	root := t.TempDir()
	t.Chdir(root)
	yaml := songProjectBase
	os.MkdirAll(filepath.Join(root, "models", "video"), 0o755)
	for _, f := range []string{"diffusion_model", "llm", "vae", "audio_vae", "connectors"} {
		rel := filepath.Join("models", "video", f+".bin")
		os.WriteFile(filepath.Join(root, rel), []byte("stub"), 0o644)
		yaml = strings.Replace(yaml, "    frames: 121\n", "    frames: 121\n    "+f+": "+rel+"\n", 1)
	}
	ask := func(body map[string]any) (int, songProjectOut, string) {
		body["yaml"], body["dry_run"] = yaml, true
		rec := doJSON(t, s.Handler(), http.MethodPost, chopPath+"/project", body)
		var out songProjectOut
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out, rec.Body.String()
	}
	code, off, body := ask(map[string]any{})
	if code != http.StatusOK || strings.Contains(body, "lipsync") || strings.Contains(body, "Lip sync") {
		t.Fatalf("by default nothing says lip sync: %d %s", code, body)
	}
	code, on, body := ask(map[string]any{"lipsync": true})
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if n := strings.Count(body, lipsync.Warning); n != 1 {
		t.Errorf("the warning is in the answer once, not %d times: %s", n, body)
	}
	if !strings.Contains(body, "the service cannot be used now") {
		t.Errorf("a service that cannot be used is said in the warnings: %s", body)
	}
	if off.YAML != on.YAML && strings.Contains(off.YAML, "lipsync") {
		t.Errorf("the plain project has no lipsync:\n%s", off.YAML)
	}
}
