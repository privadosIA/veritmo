package videovision

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"veritmo/internal/platform/musicsvc"
	"veritmo/internal/platform/runner"
)

// An install with the age check and no video tools has one of the three model files: the detector starts and is used all the same, with no card to
// read, although the service answers that it is not ready (it lacks the files of the video tools).
func TestTheDetectorNeedsOnlyItsOwnModel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("this test writes a POSIX shell script as a fake program, which Windows cannot run")
	}
	root := t.TempDir()
	services, models := filepath.Join(root, "services"), filepath.Join(root, "models")
	for path, content := range map[string]string{
		filepath.Join(services, "videovision", "videovision-service.dll"): "x",
		filepath.Join(models, PeopleFile):                                 "x",
		filepath.Join(root, "dotnet"):                                     "#!/bin/sh\nexec sleep 60\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// the service of the fake: it answers what the real one answers with the other two files missing
	health := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"missing_models","ready":false}`))
	}))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	health.Listener = listener
	health.Start()
	defer health.Close()

	none := runner.NewFakeRunner()
	none.Script(runner.ScriptedResult{Err: errors.New("no nvidia-smi here")})
	host := &musicsvc.ServiceHost{Dir: services, StateDir: filepath.Join(root, "state"), BinDir: root, Dotnet: filepath.Join(root, "dotnet")}
	engine := Engine{Runner: none, Models: models, Services: host}

	ctx := context.Background()
	detector := engine.Detector()
	if err := detector.Local.Start(ctx, musicsvc.CPUCard, listener.Addr().(*net.TCPAddr).Port); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = detector.Local.Stop(ctx) }()
	if _, err := detector.Open(ctx); err != nil {
		t.Fatalf("the detector: %v", err)
	}
	// the video tools do need their two files
	if _, err := engine.Core().Open(ctx); err == nil {
		t.Error("the video tools are not ready without their models")
	}
}
