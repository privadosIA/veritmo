package workspace

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"veritmo/internal/platform/runner"
	"veritmo/internal/server/modelcat"
)

func getEnvironment(t *testing.T, s *testServer, query string) EnvironmentReport {
	t.Helper()
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/environment"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("environment: status %d: %s", rec.Code, rec.Body.String())
	}
	var rep EnvironmentReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func binByName(t *testing.T, rep EnvironmentReport, name string) BinaryStatus {
	t.Helper()
	for _, b := range rep.Binaries {
		if b.Name == name {
			return b
		}
	}
	t.Fatalf("binary %s missing from report", name)
	return BinaryStatus{}
}

func TestEnvironment_BinariesPresentMissingAndOptional(t *testing.T) {
	s, _ := newProjectsServer(t)
	// Fake PATH: everything except sd and nvidia-smi exists.
	s.look = func(name string) (string, error) {
		switch name {
		case "sd", "nvidia-smi":
			return "", fmt.Errorf("not found")
		default:
			return "/fake/bin/" + name, nil
		}
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "ffmpeg" || inv.Name == "ffprobe" {
			return runner.ScriptedResult{Stdout: []byte("ffmpeg version 7.1 Copyright\nbuilt with gcc")}
		}
		if inv.Name == "piper" {
			return runner.ScriptedResult{Stdout: []byte("1.2.0\n")}
		}
		return runner.ScriptedResult{Err: fmt.Errorf("unexpected call %s", inv.Name)}
	})
	s.envRunner = fr

	rep := getEnvironment(t, s, "")

	sd := binByName(t, rep, "sd")
	if sd.Present || !sd.Required {
		t.Errorf("sd should be missing+required: %+v", sd)
	}
	if !strings.Contains(sd.Fix, "scripts/build-sd.sh") {
		t.Errorf("sd fix should name build-sd.sh: %q", sd.Fix)
	}
	piper := binByName(t, rep, "piper")
	if !piper.Present || piper.Version != "1.2.0" {
		t.Errorf("piper: %+v", piper)
	}
	ffmpeg := binByName(t, rep, "ffmpeg")
	if !strings.HasPrefix(ffmpeg.Version, "ffmpeg version 7.1") {
		t.Errorf("ffmpeg version = %q", ffmpeg.Version)
	}
	smi := binByName(t, rep, "nvidia-smi")
	if smi.Present || smi.Required {
		t.Errorf("nvidia-smi should be missing+optional: %+v", smi)
	}
	if rep.GPUError == "" || len(rep.GPUs) != 0 {
		t.Errorf("GPU info should be reported unavailable: %+v", rep.GPUs)
	}
}

func TestEnvironment_InventoryAndEmptyDirs(t *testing.T) {
	s, _ := newProjectsServer(t) // creates models/m.safetensors, voices/v.onnx(.json)
	s.look = func(name string) (string, error) { return "", fmt.Errorf("nope") }
	s.envRunner = runner.NewFakeRunner()

	// A LoRA dir with one file.
	if err := os.MkdirAll(filepath.Join("models", "loras"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("models", "loras", "style.safetensors"), []byte("1234"), 0o644); err != nil {
		t.Fatal(err)
	}

	rep := getEnvironment(t, s, "")
	if len(rep.Models) != 1 || rep.Models[0].Name != "m.safetensors" || rep.Models[0].Size != 1 {
		t.Errorf("models inventory: %+v", rep.Models)
	}
	if len(rep.Voices) != 2 || rep.Voices[0].Name != "v.onnx" || rep.Voices[1].Name != "v.onnx.json" {
		t.Errorf("voices inventory: %+v", rep.Voices)
	}
	if len(rep.Loras) != 1 || rep.Loras[0].Name != "style.safetensors" || rep.Loras[0].Size != 4 {
		t.Errorf("loras inventory: %+v", rep.Loras)
	}

	// Explicit lora_dir, empty dir => empty list, not an error.
	if err := os.MkdirAll("empty-loras", 0o755); err != nil {
		t.Fatal(err)
	}
	rep = getEnvironment(t, s, "?lora_dir=empty-loras")
	if len(rep.Loras) != 0 {
		t.Errorf("empty lora dir should list nothing: %+v", rep.Loras)
	}

	// Escaping lora_dir rejected.
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/environment?lora_dir=../outside", nil)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("escaping lora_dir: status %d, want 400", rec.Code)
	}
}

func TestEnvironment_GPUsAndOllamaCaveat(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(name string) (string, error) { return "/fake/" + name, nil }

	canned := map[string]string{
		"--query-gpu=index,name,memory.free,memory.total":        "0, NVIDIA GeForce RTX 4070, 3123, 12282\n1, NVIDIA GeForce RTX 5060 Ti, 14900, 16311\n",
		"--query-gpu=index,uuid":                                 "0, GPU-aaa\n1, GPU-bbb\n",
		"--query-compute-apps=gpu_uuid,process_name,used_memory": "GPU-bbb, /usr/bin/ollama, 4096\n",
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name != "nvidia-smi" {
			return runner.ScriptedResult{Stdout: []byte("v1\n")}
		}
		return runner.ScriptedResult{Stdout: []byte(canned[inv.Args[0]])}
	})
	s.envRunner = fr

	rep := getEnvironment(t, s, "")
	if len(rep.GPUs) != 2 {
		t.Fatalf("GPUs = %+v", rep.GPUs)
	}
	if rep.GPUs[0].Index != 0 || rep.GPUs[0].Name != "NVIDIA GeForce RTX 4070" || rep.GPUs[0].FreeVRAMMB != 3123 {
		t.Errorf("gpu0: %+v", rep.GPUs[0])
	}
	if rep.GPUs[1].FreeVRAMMB != 14900 || rep.GPUs[1].TotalVRAMMB != 16311 || rep.GPUs[0].TotalVRAMMB != 12282 {
		t.Errorf("gpu1: %+v (the total memory is reported next to the free one)", rep.GPUs[1])
	}
	if !rep.GPUs[0].LowVRAM || len(rep.GPUs[0].Warnings) != 1 || rep.GPUs[0].OllamaMB != 0 {
		t.Errorf("gpu0 has 3 GB free: only the low-VRAM warning: %+v", rep.GPUs[0])
	}
	if rep.GPUs[1].LowVRAM || rep.GPUs[1].OllamaMB != 4096 {
		t.Errorf("gpu1: %+v", rep.GPUs[1])
	}
	if len(rep.GPUs[1].Warnings) != 1 || !strings.Contains(rep.GPUs[1].Warnings[0], "OLLAMA_KEEP_ALIVE") {
		t.Errorf("gpu1 should carry the Ollama caveat: %+v", rep.GPUs[1].Warnings)
	}

	// Without an Ollama process, no warning appears.
	canned["--query-compute-apps=gpu_uuid,process_name,used_memory"] = ""
	rep = getEnvironment(t, s, "")
	if len(rep.GPUs[1].Warnings) != 0 {
		t.Errorf("no ollama process but warning present: %+v", rep.GPUs[1].Warnings)
	}
}

func TestEnvironment_ReportsTheMusicServerProgramAsOptional(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(name string) (string, error) {
		if name == "ace-server" {
			return "", fmt.Errorf("not found")
		}
		return "/fake/bin/" + name, nil
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult { return runner.ScriptedResult{Stdout: []byte("ok")} })
	s.envRunner = fr
	b := binByName(t, getEnvironment(t, s, ""), "ace-server")
	if b.Present || b.Required || !strings.Contains(b.Fix, "build-acestep.sh") {
		t.Fatalf("%+v", b)
	}
}

func TestEnvironment_ReportsYtDlpAsOptionalWithItsInstaller(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(name string) (string, error) {
		if name == "yt-dlp" {
			return "", fmt.Errorf("not found")
		}
		return "/fake/bin/" + name, nil
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: []byte("2026.08.19")}
	})
	s.envRunner = fr
	rep := getEnvironment(t, s, "")
	b := binByName(t, rep, "yt-dlp")
	if b.Present || b.Required || !strings.Contains(b.Fix, "get-ytdlp.sh") {
		t.Fatalf("absent: %+v", b)
	}
	s.look = func(name string) (string, error) { return "/fake/bin/" + name, nil }
	b = binByName(t, getEnvironment(t, s, ""), "yt-dlp")
	if !b.Present || b.Version != "2026.08.19" || b.Path != "/fake/bin/yt-dlp" {
		t.Fatalf("present: %+v", b)
	}
}

func TestOllamaUnload_UnloadsWhatIsLoaded(t *testing.T) {
	var unloaded []string
	ol := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			w.Write([]byte(`{"models":[{"name":"qwen3.8:27b"}]}`))
		case "/api/generate":
			var b struct {
				Model     string `json:"model"`
				KeepAlive int    `json:"keep_alive"`
			}
			json.NewDecoder(r.Body).Decode(&b)
			if b.KeepAlive == 0 {
				unloaded = append(unloaded, b.Model)
			}
			w.Write([]byte(`{}`))
		}
	}))
	defer ol.Close()
	t.Setenv("OLLAMA_HOST", ol.URL)
	s, _ := newProjectsServer(t)
	rec := doJSON(t, s.Handler(), http.MethodPost, "/api/environment/ollama/unload", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "qwen3.8:27b") || len(unloaded) != 1 {
		t.Fatalf("%d %s %v", rec.Code, rec.Body.String(), unloaded)
	}
}

func TestEnvironment_ReportsTheMachineMemory(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(name string) (string, error) { return "/fake/" + name, nil }
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/environment", nil)
	var rep struct {
		RAM *struct {
			Total int64 `json:"total_bytes"`
			Avail int64 `json:"available_bytes"`
		} `json:"ram"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("/proc/meminfo"); err != nil {
		t.Skip("no /proc/meminfo")
	}
	if rep.RAM == nil || rep.RAM.Total <= 0 || rep.RAM.Avail <= 0 || rep.RAM.Avail > rep.RAM.Total {
		t.Fatalf("%+v", rep.RAM)
	}
}

func TestEnvironment_ReportsWhisperAsOptionalWithItsModel(t *testing.T) {
	s, _ := newProjectsServer(t)
	dir := t.TempDir()
	s.whisperDir = dir
	s.look = func(name string) (string, error) {
		if name == "whisper-cli" {
			return "", fmt.Errorf("not found")
		}
		return "/fake/bin/" + name, nil
	}
	s.envRunner = runner.NewFakeRunner()
	rep := getEnvironment(t, s, "")
	b := binByName(t, rep, "whisper-cli")
	if b.Present || b.Required || !strings.Contains(b.Fix, "get-whisper.sh") || len(rep.Transcription) != 0 {
		t.Fatalf("absent: %+v %v", b, rep.Transcription)
	}
	if err := os.WriteFile(filepath.Join(dir, "ggml-large-v3-turbo-q5_0.bin"), []byte("model"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.look = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	rep = getEnvironment(t, s, "")
	if b = binByName(t, rep, "whisper-cli"); !b.Present || b.Path != "/usr/bin/whisper-cli" {
		t.Fatalf("present: %+v", b)
	}
	if len(rep.Transcription) != 1 || rep.Transcription[0].Name != "ggml-large-v3-turbo-q5_0.bin" {
		t.Fatalf("model: %+v", rep.Transcription)
	}
}

func TestEnvironment_ReportsDemucsAsOptionalWithItsWeights(t *testing.T) {
	s, _ := newProjectsServer(t)
	t.Chdir(t.TempDir())
	s.look = func(name string) (string, error) {
		if name == "demucs" {
			return "", fmt.Errorf("not found")
		}
		return "/fake/bin/" + name, nil
	}
	s.envRunner = runner.NewFakeRunner()
	rep := getEnvironment(t, s, "")
	b := binByName(t, rep, "demucs")
	if b.Present || b.Required || !strings.Contains(b.Fix, "get-demucs.sh") || len(rep.Separation) != 0 {
		t.Fatalf("absent: %+v %v", b, rep.Separation)
	}
	if err := os.MkdirAll(filepath.Join("models", "demucs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("models", "demucs", "ggml-model-htdemucs-4s-f16.bin"), []byte("weights"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.look = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	rep = getEnvironment(t, s, "")
	if b = binByName(t, rep, "demucs"); !b.Present || b.Path != "/usr/bin/demucs" || b.Version != "" {
		t.Fatalf("present: %+v (a program that prints a usage and fails has an unknown version)", b)
	}
	if len(rep.Separation) != 1 || rep.Separation[0].Name != "ggml-model-htdemucs-4s-f16.bin" {
		t.Fatalf("weights: %+v", rep.Separation)
	}
}

func TestEnvironment_ReportsGSAPAsOptionalWithItsFixingCommand(t *testing.T) {
	s, _ := newProjectsServer(t)
	t.Chdir(t.TempDir())
	s.look = func(name string) (string, error) { return "/fake/bin/" + name, nil }
	s.envRunner = runner.NewFakeRunner()
	rep := getEnvironment(t, s, "")
	b := binByName(t, rep, "gsap")
	if b.Present || b.Required || b.Fix != "bash scripts/get-gsap.sh" {
		t.Fatalf("absent: %+v", b)
	}
	if err := os.MkdirAll(filepath.Join("third_party", "gsap"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("third_party", "gsap", "gsap.min.js"), []byte("/*gsap*/"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep = getEnvironment(t, s, "")
	if b = binByName(t, rep, "gsap"); !b.Present || b.Required || b.Fix != "" {
		t.Fatalf("present: %+v", b)
	}
}

// ACE Music V1 Flash's licence needs a written licence to offer it to others as a music generation service: a server that has it installed and answers to
// other hosts says so in the environment report, and a server with no external host (or without ACE Music) says nothing.
func TestEnvironment_NoticeWhenACEMusicIsInstalledAndTheServerAnswersToOtherHosts(t *testing.T) {
	s, _ := newProjectsServer(t) // models/ is in the working folder
	s.look = func(name string) (string, error) { return "", fmt.Errorf("nope") }
	s.envRunner = runner.NewFakeRunner()
	s.catalog = []modelcat.Entry{{ID: "music-ace-music-flash-q8", Kind: "ace-music", Family: "ace-music", Files: []modelcat.File{{Name: "ace-music-v1-flash-q8_0.gguf", Role: "model"}}}}
	s.External = []string{"veritmo.example.com"}

	if rep := getEnvironment(t, s, ""); len(rep.Notices) != 0 {
		t.Errorf("ACE Music is not installed: %v", rep.Notices)
	}
	dir := filepath.Join("models", "music", "ace-music")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ace-music-v1-flash-q8_0.gguf"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := getEnvironment(t, s, "")
	if len(rep.Notices) != 1 || !strings.Contains(rep.Notices[0], "music generation service") || !strings.Contains(rep.Notices[0], "--allowed-host") {
		t.Errorf("installed and open to other hosts: %v", rep.Notices)
	}
	s.External = nil
	if rep := getEnvironment(t, s, ""); len(rep.Notices) != 0 {
		t.Errorf("no external host: %v", rep.Notices)
	}
}

// Ideogram 4.6's licence does not allow programmatic access for other people: a server that has it installed and answers to other hosts says so in the
// environment report, and a server with no external host (or without Ideogram) says nothing.
func TestEnvironment_NoticeWhenIdeogramIsInstalledAndTheServerAnswersToOtherHosts(t *testing.T) {
	s, _ := newProjectsServer(t) // models/ is in the working folder
	s.look = func(name string) (string, error) { return "", fmt.Errorf("nope") }
	s.envRunner = runner.NewFakeRunner()
	s.catalog = []modelcat.Entry{{ID: "ideogram", Kind: "model", Family: "ideogram4", Files: []modelcat.File{{Name: "i.gguf", Role: "model"}, {Name: "q.gguf", Role: "llm"}}}}
	s.External = []string{"veritmo.example.com"}

	if rep := getEnvironment(t, s, ""); len(rep.Notices) != 0 {
		t.Errorf("Ideogram is not installed: %v", rep.Notices)
	}
	for _, f := range []string{"i.gguf", "q.gguf"} {
		if err := os.WriteFile(filepath.Join("models", f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep := getEnvironment(t, s, "")
	if len(rep.Notices) != 1 || !strings.Contains(rep.Notices[0], "programmatic access") || !strings.Contains(rep.Notices[0], "--allowed-host") {
		t.Errorf("installed and open to other hosts: %v", rep.Notices)
	}
	s.External = nil
	if rep := getEnvironment(t, s, ""); len(rep.Notices) != 0 {
		t.Errorf("no external host: %v", rep.Notices)
	}
}

// A program that is there and cannot run (a library it needs is gone) is not taken for installed, and the report says why.
func TestEnvironment_AProgramThatDoesNotStartIsNotPresent(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(name string) (string, error) { return "/fake/bin/" + name, nil }
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "whisper-cli" {
			return runner.ScriptedResult{Err: fmt.Errorf("runner: whisper-cli --help: exit status 127 (stderr: /usr/bin/whisper-cli: error while loading shared libraries: libopenvino.so.2631: cannot open shared object file)")}
		}
		if inv.Name == "demucs" {
			return runner.ScriptedResult{Err: fmt.Errorf("runner: demucs: exit status 1 (stderr: Usage: demucs <model>)")}
		}
		return runner.ScriptedResult{Stdout: []byte("1.0\n")}
	})
	s.envRunner = fr

	rep := getEnvironment(t, s, "")

	w := binByName(t, rep, "whisper-cli")
	if w.Present || w.Path == "" || !strings.Contains(w.Fix, "does not start") || !strings.Contains(w.Fix, "libopenvino.so.2631") || !strings.Contains(w.Fix, "get-whisper.sh") {
		t.Errorf("a broken whisper-cli: %+v", w)
	}
	// a program that only refuses what it was asked is there
	if d := binByName(t, rep, "demucs"); !d.Present || d.Fix != "" {
		t.Errorf("demucs: %+v", d)
	}
}

// The report asked the version of every program one after another, and again at every reading (about nine seconds in a container where each start
// is slow). Now they are asked together, a program that is the same file is not asked again, and the answer says how long each part took.
func TestEnvironment_VersionsAreAskedTogetherAndOnlyOnceForTheSameFile(t *testing.T) {
	s, _ := newProjectsServer(t)
	bin := t.TempDir()
	for _, n := range []string{"ffmpeg", "ffprobe", "piper"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s.look = func(name string) (string, error) {
		if name == "ffmpeg" || name == "ffprobe" || name == "piper" {
			return filepath.Join(bin, name), nil
		}
		return "", fmt.Errorf("not found")
	}
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		return runner.ScriptedResult{Stdout: []byte(inv.Name + " version 1\n")}
	})
	s.envRunner = fr
	asked := func() int {
		n := 0
		for _, c := range fr.Calls() {
			if c.Name == "ffmpeg" || c.Name == "ffprobe" || c.Name == "piper" {
				n++
			}
		}
		return n
	}
	rec := doJSON(t, s.Handler(), http.MethodGet, "/api/environment", nil)
	if asked() != 3 {
		t.Fatalf("the first reading asked %d versions, not 3", asked())
	}
	timing := rec.Header().Get("Server-Timing")
	for _, part := range []string{"programs;dur=", "cards;dur=", "nvidia-smi;dur=", "total;dur="} {
		if !strings.Contains(timing, part) {
			t.Errorf("the timing has no %q: %s", part, timing)
		}
	}
	rep := getEnvironment(t, s, "")
	if asked() != 3 {
		t.Errorf("the second reading asked again: %d versions", asked())
	}
	if v := binByName(t, rep, "piper").Version; v != "piper version 1" {
		t.Errorf("the version came out as %q", v)
	}
	// another file under the same name is another program: it is asked
	time.Sleep(2 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(bin, "piper"), []byte("a new one"), 0o755); err != nil {
		t.Fatal(err)
	}
	getEnvironment(t, s, "")
	if asked() != 4 {
		t.Errorf("a program that changed was not asked: %d versions", asked())
	}
}

// A program that is on the disk and does not start is "broken", not "missing": the report says which library it lacks and which package brings it, and it does not
// send the person to install the program again.
func TestEnvironment_ABrokenProgramNamesTheLibraryAndThePackage(t *testing.T) {
	s, _ := newProjectsServer(t)
	s.look = func(name string) (string, error) { return "/fake/bin/" + name, nil }
	fr := runner.NewFakeRunner()
	fr.SetHandler(func(inv runner.Invocation) runner.ScriptedResult {
		if inv.Name == "whisper-cli" {
			return runner.ScriptedResult{Err: fmt.Errorf("runner: whisper-cli --help: exit status 127 (stderr: /fake/bin/whisper-cli: error while loading shared libraries: libSM.so.6: cannot open shared object file)")}
		}
		return runner.ScriptedResult{Stdout: []byte("1.0\n")}
	})
	s.envRunner = fr
	rep := getEnvironment(t, s, "")
	w := binByName(t, rep, "whisper-cli")
	if !w.Broken || w.Present || w.Path == "" || !slices.Contains(w.Libs, "libSM.so.6") || !slices.Contains(w.Packages, "libsm6") {
		t.Fatalf("it is broken, with its library and package: %+v", w)
	}
	if w.Setup != nil {
		t.Errorf("installing it again does not fix it: %+v", w.Setup)
	}
	if d := binByName(t, rep, "ffmpeg"); d.Broken || !d.Present {
		t.Errorf("a program that starts is not broken: %+v", d)
	}
}
