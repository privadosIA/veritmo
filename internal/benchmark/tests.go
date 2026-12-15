package benchmark

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// the tests, in the order they run
var registry = []test{pictureTest, pictureLowVRAMTest, motionTest, musicTest}

const sd15 = "v1-5-pruned-emaonly.safetensors"

// the picture models the test can measure: the file, the size it draws at (what the model was made for) and about how long it takes
var pictureModels = []struct {
	id, file, name string
	size, estimate int
}{
	{"sd15", sd15, "Stable Diffusion 1.5", 512, 60},
	{"sdxl", "sd_xl_base_1.0.safetensors", "Stable Diffusion XL", 1024, 240},
}

// pictureEngines are the picture models that are installed; Stable Diffusion 1.5, the one the numbers of other machines are in, is the default.
func pictureEngines(env Env) []Engine {
	var out []Engine
	for _, m := range pictureModels {
		if exists(filepath.Join(env.Dir, "models", m.file)) {
			out = append(out, Engine{ID: m.id, Name: m.name, Estimate: m.estimate, Default: m.id == "sd15"})
		}
	}
	return out
}

// backendOf reads which backend a program says it used, from what it wrote.
func backendOf(output string) string {
	low := strings.ToLower(output)
	switch {
	case strings.Contains(low, "ggml_metal"):
		return "metal"
	case strings.Contains(low, "cuda"):
		return "cuda"
	case strings.Contains(low, "vulkan"):
		return "vulkan"
	}
	return "cpu"
}

// phaseLine is a line of the progress of the pipeline: "[time] compose done   scene=bench (62474ms) artifact=...".
var phaseLine = regexp.MustCompile(`\]\s+(\w+)\s+done\s+scene=\S+\s+\((\d+)ms\)`)

// phasesOf reads how long each phase took from what a pipeline wrote, adding up the scenes, in the order the phases first appeared.
func phasesOf(output string) []PhaseTime {
	var out []PhaseTime
	idx := map[string]int{}
	for _, m := range phaseLine.FindAllStringSubmatch(output, -1) {
		ms, _ := strconv.Atoi(m[2])
		if i, ok := idx[m[1]]; ok {
			out[i].Seconds += float64(ms) / 1000
			continue
		}
		idx[m[1]] = len(out)
		out = append(out, PhaseTime{Name: m[1], Seconds: float64(ms) / 1000})
	}
	return out
}

func result(id string, title Text, ex Execution) Result {
	r := Result{ID: id, Title: title, Status: StatusOK, Seconds: ex.Seconds, PeakRSSMB: ex.PeakRSSMB, PeakVRAMMB: ex.PeakVRAMMB, Backend: backendOf(ex.Output)}
	if ex.ExitErr != nil {
		r.Status, r.Reason = StatusFailed, ex.ExitErr.Error()
	}
	return r
}

var pictureTitle = Text{ES: "Una imagen de 512×512 con Stable Diffusion 1.5", EN: "A 512×512 picture with Stable Diffusion 1.5"}

// pictureTest makes one picture with `sd` and the SD 1.5 model of the install: fixed prompt, seed and steps, so that two machines do the same work.
var pictureTest = test{
	info: func(env Env) Info {
		in := Info{ID: "picture", Title: pictureTitle, Estimate: 60,
			What: Text{ES: "Genera una imagen con 10 pasos y la semilla fija. Usa la tarjeta gráfica.", EN: "Makes one picture with 10 steps and a fixed seed. It uses the graphics card."}}
		in.Engines = pictureEngines(env)
		eng, _ := pick(in.Engines, env.Engines["picture"])
		in.Engine = eng.ID
		if eng.Estimate > 0 {
			in.Estimate = eng.Estimate
		}
		switch {
		case !exists(env.bin(binName("sd"))):
			in.Skip = &Text{ES: "El motor de imágenes (sd) no está instalado.", EN: "The picture engine (sd) is not installed."}
		case len(in.Engines) == 0:
			in.Skip = &Text{ES: "Stable Diffusion 1.5 no está instalado.", EN: "Stable Diffusion 1.5 is not installed."}
		}
		return in
	},
	run: func(ctx context.Context, env Env, tmp string) Result {
		return runPicture(ctx, env, tmp, "picture", pictureTitle, nil)
	},
}

// lowVRAMFlags are what `sd` is given to keep part of the model in the RAM of the machine and out of the card: the same ones the pipeline adds when a
// card is short of memory (render.Model.LowVRAM), so what this measures is what a run of Veritmo does there.
var lowVRAMFlags = []string{"--offload-to-cpu", "--clip-on-cpu", "--vae-tiling"}

var pictureLowVRAMTitle = Text{ES: "La misma imagen con poca memoria de vídeo", EN: "The same picture with little video memory"}

// pictureLowVRAMTest is the picture test with the low-VRAM mode: part of the model stays in the RAM. It is slower and it is what a card of 8 GB or less
// needs; it is optional so that the machines that do not need it are not made to wait for it.
var pictureLowVRAMTest = test{
	info: func(env Env) Info {
		in := pictureTest.info(env)
		in.ID, in.Title, in.Optional = "picture-lowvram", pictureLowVRAMTitle, true
		in.What = Text{ES: "La misma imagen de la prueba anterior con el modo de poca memoria de vídeo: parte del modelo se queda en la RAM. Es más lenta; sirve para saber si una tarjeta de 8 GB o menos puede con ello.",
			EN: "The same picture as the test before, with the low video memory mode: part of the model stays in the RAM. It is slower; it tells whether a card of 8 GB or less can do it."}
		eng, _ := pick(in.Engines, env.Engines["picture-lowvram"])
		in.Engine = eng.ID
		if eng.Estimate > 0 {
			in.Estimate = eng.Estimate * 2
		}
		return in
	},
	run: func(ctx context.Context, env Env, tmp string) Result {
		return runPicture(ctx, env, tmp, "picture-lowvram", pictureLowVRAMTitle, lowVRAMFlags)
	},
}

// runPicture makes the picture of the test `id` with `sd`, the model chosen for that test and the extra flags.
func runPicture(ctx context.Context, env Env, tmp, id string, title Text, extra []string) Result {
	out := filepath.Join(tmp, id+".png")
	eng, _ := pick(pictureEngines(env), env.Engines[id])
	model := pictureModels[0]
	for _, m := range pictureModels {
		if m.id == eng.ID {
			model = m
		}
	}
	size := strconv.Itoa(model.size)
	args := []string{"-m", filepath.Join(env.Dir, "models", model.file), "-p", "a photo of an orange cat sitting on a windowsill, soft morning light",
		"--steps", "10", "-W", size, "-H", size, "--seed", "1", "-o", out}
	args = append(args, extra...)
	ex := env.Run(ctx, env.bin(binName("sd")), args, tmp, nil)
	r := result(id, title, ex)
	if r.Status == StatusOK && !exists(out) {
		r.Status, r.Reason = StatusFailed, "sd ended without a picture"
	} else if r.Status == StatusOK {
		r.File = env.keep(id, out)
	}
	return r
}

var motionTitle = Text{ES: "Un clip de gráficos animados de 4 segundos", EN: "A 4-second motion-graphics clip"}

// motionTest renders a scene made from a part of the catalog, which needs no language model: Chrome draws the page and ffmpeg encodes it.
var motionTest = test{
	info: func(env Env) Info {
		in := Info{ID: "motion", Title: motionTitle, Estimate: 30,
			What: Text{ES: "Dibuja con Chrome un contador animado de 4 segundos a 1280×720 y lo codifica con ffmpeg.", EN: "Draws a 4-second animated counter at 1280×720 with Chrome and encodes it with ffmpeg."}}
		switch {
		case env.Veritmo == "":
			in.Skip = &Text{ES: "No sé dónde está el programa veritmo.", EN: "The veritmo program is not known here."}
		case !hasProgram(env, "ffmpeg") || !hasProgram(env, "ffprobe"):
			in.Skip = &Text{ES: "ffmpeg no está instalado.", EN: "ffmpeg is not installed."}
		case !hasChrome(env.Dir):
			in.Skip = &Text{ES: "Chrome no está instalado.", EN: "Chrome is not installed."}
		}
		return in
	},
	run: func(ctx context.Context, env Env, tmp string) Result {
		dir := filepath.Join(tmp, "motion")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return Result{ID: "motion", Title: motionTitle, Status: StatusFailed, Reason: err.Error()}
		}
		scenes := "project: benchmark\noutput:\n  file: out/benchmark.mp4\ndefaults:\n  resolution: 1280x720\n  fps: 24\n  motion:\n    bpm: 100\nscenes:\n" +
			"  - id: s01\n    motion_part: roll-counter\n    motion_params: {from: 10, to: 0, beats: 4, label: years}\n    silence_seconds: 4\n"
		if err := os.WriteFile(filepath.Join(dir, "scenes.yaml"), []byte(scenes), 0o644); err != nil {
			return Result{ID: "motion", Title: motionTitle, Status: StatusFailed, Reason: err.Error()}
		}
		path := "PATH=" + filepath.Join(env.Dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
		ex := env.Run(ctx, env.Veritmo, []string{"--mode", "video", "scenes.yaml"}, dir, []string{path})
		r := result("motion", motionTitle, ex)
		r.Phases = phasesOf(ex.Output)
		r.Backend = ""                   // Chrome and ffmpeg on the processor: there is no backend to say
		r.PeakRSSMB, r.PeakVRAMMB = 0, 0 // what is measured is veritmo, which only waits: Chrome and ffmpeg do the work in their own processes, so its memory says nothing
		if r.Status == StatusOK && !exists(filepath.Join(dir, "out", "benchmark.mp4")) {
			r.Status, r.Reason = StatusFailed, "the render ended without a video"
		} else if r.Status == StatusOK {
			r.File = env.keep("motion", filepath.Join(dir, "out", "benchmark.mp4"))
		}
		return r
	},
}

// hasProgram says whether the install has the program in its bin/ or the machine has it on its PATH (ffmpeg is the one a system brings: the run puts bin/ first on
// the PATH and then the machine's own).
func hasProgram(env Env, name string) bool {
	if exists(env.bin(binName(name))) {
		return true
	}
	_, err := exec.LookPath(name)
	return err == nil
}

func binName(n string) string {
	if filepath.Separator == '\\' {
		return n + ".exe"
	}
	return n
}

// hasChrome is whether the install has the Chrome for Testing that `veritmo setup` puts in bin/chrome-for-testing.
func hasChrome(dir string) bool {
	found := false
	_ = filepath.WalkDir(filepath.Join(dir, "bin", "chrome-for-testing"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(strings.ToLower(d.Name()), "chrome") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

var musicTitle = Text{ES: "Una canción instrumental de 10 segundos", EN: "A 10-second instrumental song"}

// musicEngines are the synthesis models of the music engine that are installed: they are what makes a song slow or fast, so they are what is chosen. The
// XL turbo is the default of the program, so it is the one here.
func musicEngines(dir string) []Engine {
	entries, _ := os.ReadDir(filepath.Join(dir, "models", "music"))
	var out []Engine
	for _, e := range entries {
		n := e.Name()
		if !strings.HasPrefix(n, "acestep-v15-") || !strings.HasSuffix(n, ".gguf") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(n, "acestep-v15-"), ".gguf")
		out = append(out, Engine{ID: n, Name: "ACE-Step " + name, Estimate: 90, Default: strings.HasPrefix(n, "acestep-v15-xl-turbo-")})
	}
	return out
}

// musicModels finds the language model and the synthesis model of the music engine in models/music: the ones an install brings are not always the
// default (the 1.7B package has the turbo DiT, which has to be asked for by name).
func musicModels(dir string) (lm, synth string, ok bool) {
	entries, err := os.ReadDir(filepath.Join(dir, "models", "music"))
	if err != nil {
		return "", "", false
	}
	var xl, turbo string
	for _, e := range entries {
		n := e.Name()
		switch {
		case strings.HasPrefix(n, "acestep-5Hz-lm-") && strings.HasSuffix(n, ".gguf") && lm == "":
			lm = n
		case strings.HasPrefix(n, "acestep-v15-xl-turbo-") && strings.HasSuffix(n, ".gguf"):
			xl = n
		case strings.HasPrefix(n, "acestep-v15-turbo-") && strings.HasSuffix(n, ".gguf"):
			turbo = n
		}
	}
	if synth = xl; synth == "" {
		synth = turbo
	}
	return lm, synth, lm != "" && synth != ""
}

// musicTest makes a song with the music engine through the real pipeline: ace-lm composes (the language model) and ace-synth synthesises, each phase in
// its own process. Instrumental, ten seconds, fixed seed: the same work on every machine.
var musicTest = test{
	info: func(env Env) Info {
		in := Info{ID: "music", Title: musicTitle, Estimate: 90,
			What: Text{ES: "Compone y sintetiza con ACE-Step una canción instrumental de 10 segundos con la semilla fija. Es la más pesada: usa la tarjeta gráfica y mucha memoria.", EN: "Composes and synthesises with ACE-Step a 10-second instrumental song with a fixed seed. It is the heaviest: it uses the graphics card and a lot of memory."}}
		_, _, models := musicModels(env.Dir)
		in.Engines = musicEngines(env.Dir)
		if eng, _ := pick(in.Engines, env.Engines["music"]); eng.ID != "" {
			in.Engine = eng.ID
		}
		switch {
		case env.Veritmo == "":
			in.Skip = &Text{ES: "No sé dónde está el programa veritmo.", EN: "The veritmo program is not known here."}
		case !exists(env.bin(binName("ace-lm"))) || !exists(env.bin(binName("ace-synth"))):
			in.Skip = &Text{ES: "El motor de música (ACE-Step) no está instalado.", EN: "The music engine (ACE-Step) is not installed."}
		case !models:
			in.Skip = &Text{ES: "Los modelos de música no están en models/music.", EN: "The music models are not in models/music."}
		}
		return in
	},
	run: func(ctx context.Context, env Env, tmp string) Result {
		fail := func(why string) Result {
			return Result{ID: "music", Title: musicTitle, Status: StatusFailed, Reason: why}
		}
		lm, synth, _ := musicModels(env.Dir)
		if eng, _ := pick(musicEngines(env.Dir), env.Engines["music"]); eng.ID != "" {
			synth = eng.ID // the one the person chose, else the default
		}
		dir := filepath.Join(tmp, "music")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail(err.Error())
		}
		// the project looks for its models in its own models/: the one of the install
		if err := os.Symlink(filepath.Join(env.Dir, "models"), filepath.Join(dir, "models")); err != nil {
			return fail("the models of the install cannot be reached from the test: " + err.Error())
		}
		scenes := "project: benchmark\noutput:\n  mode: music\ndefaults:\n  music:\n    lm_model: " + lm + "\n    synth_model: " + synth + "\n" +
			"tracks:\n  - id: bench\n    prompt: warm acoustic pop with guitar\n    instrumental: true\n    duration_seconds: 10\n    seed: 1\n"
		if err := os.WriteFile(filepath.Join(dir, "scenes.yaml"), []byte(scenes), 0o644); err != nil {
			return fail(err.Error())
		}
		path := "PATH=" + filepath.Join(env.Dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
		ex := env.Run(ctx, env.Veritmo, []string{"--mode", "music", "scenes.yaml"}, dir, []string{path})
		r := result("music", musicTitle, ex)
		r.Phases = phasesOf(ex.Output)
		r.Backend, r.PeakRSSMB = "", 0 // the pipeline starts the engine in its own processes: what this one measures (veritmo) says nothing
		if r.Status == StatusOK && !exists(filepath.Join(dir, "out", "benchmark", "bench.mp3")) {
			r.Status, r.Reason = StatusFailed, "the pipeline ended without a song"
		} else if r.Status == StatusOK {
			r.File = env.keep("music", filepath.Join(dir, "out", "benchmark", "bench.mp3"))
		}
		return r
	},
}
