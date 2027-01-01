package setup

// featureComponents says which components of the manifest each feature of the capability table needs. The table names an engine (sd, acestep,
// dotnet-torch...) and the manifest names files (heartmula, libtorch, chrome...); the step between them is this list. A test keeps it whole:
// every row of the table is here, and every component named exists in the manifest.
var featureComponents = map[string][]string{
	"pictures.sd15": {"sd"},
	// the first look of the age check at what is uploaded: a small .NET service on the processor, with no libtorch, and its one model
	"pictures.age-check":         {"videovision"},
	"pictures.sd-turbo":          {"sd"},
	"pictures.sdxl":              {"sd"},
	"pictures.krea2-turbo-q4":    {"sd"},
	"retouch.flux-kontext-q4":    {"sd"},
	"retouch.qwen-image-edit-q4": {"sd"},
	// Ideogram 4.6 runs on its own build of sd (bin/sd-ideogram), which the manifest does not carry yet: it is built on the machine
	// (SD_VARIANT=ideogram bash scripts/build-sd.sh, see localBuilds; scripts/install.sh does it too) and the Environment report says when it is missing.
	"retouch.ideogram-4-6-q4": {},
	"retouch.ideogram-4-6-q8": {},
	"video.wan22-5b-q4":       {"sd"},
	"video.wan22-5b-q8":       {"sd"},
	"video.wan22-a14b-q4":     {"sd"},
	"video.minimax-h3-q4":     {"sd"},
	"video.ltx23-q4":          {"sd"},
	"video.animatediff-v3":    {"sd"},
	// the 14B of motion control runs on sd-ideogram, built on the machine like Ideogram's (see localBuilds)
	"video.wan-vace-fun-14b-motion-control": {},
	"video.wan-vace-motion-control":         {"sd"},
	"video.realesrgan-rife":                 {"realesrgan", "rife"},
	"video.narration-piper":                 {"piper"},
	"music.acestep":                         {"acestep"},
	// the three engines of audio.cpp (add-cpp-music-engines): one program serves them, their models are catalog entries
	"music.ace-music":    {"audiocpp"},
	"music.yue2":         {"audiocpp"},
	"music.stable-audio": {"audiocpp"},
	"music.heartmula-3b": {"heartmula", "libtorch"},
	"music.diffrhythm2":  {"diffrhythm2", "libtorch"},
	"3d.triposr":         {"triposr", "libtorch"},
	// Stable Fast 3D is never in the manifest: its licence forbids publishing it, so it is built on the machine after the person accepts it
	// (scripts/get-services.sh), see localBuilds.
	"3d.stable-fast-3d": {},
	"3d.blender":        {"blender"},
	// the browser, GSAP (the timelines of the parts and scenes) and the libraries the HyperFrames blocks load: all three are what "motion graphics" draws with
	"motion.chrome":   {"chrome", "gsap", "hyperframes-libs"},
	"motion.gestures": {"kimodo"},
	"lyrics.whisper":  {"whisper-cli"},
	"lyrics.demucs":   {"demucs"},
	// optional and unticked: only a source or a reference given as a web address (YouTube...) calls it
	"sources.yt-dlp": {"yt-dlp"},
}

// addOns are the components that go with a feature without being what it runs on: a manifest that does not have them (a components release made before this
// program) installs the feature without them, with a warning, where a missing program would stop the install.
var addOns = map[string]bool{"gsap": true, "hyperframes-libs": true}

// baseComponents come with every install: the programs that nearly every feature calls (ffmpeg on the systems whose package manager does not
// bring it; on Linux the manifest has none and the page says to install it).
var baseComponents = []string{"ffmpeg", "ffprobe"}

// services are the .NET services: their files go in bin/services/<id> and the libtorch of the chosen backend goes beside them.
// serviceModels are the models of the features that run as a service and whose table row names none: the weights are downloaded apart from the program, and
// they may be in the folder of models already.
var serviceModels = map[string][]string{
	"music.heartmula-3b": {"music-heartmula-3b"},
	"music.diffrhythm2":  {"music-diffrhythm2"},
}

var services = map[string]bool{"heartmula": true, "diffrhythm2": true, "lionclap": true, "videovision": true, "triposr": true}

// servicesWithoutTorch are the services that do not use libtorch: nothing of it is put beside them.
var servicesWithoutTorch = map[string]bool{"videovision": true}

// backendComponents are the components built once per backend: the variant is the backend of the machine (cuda, vulkan, metal), or the CPU.
var backendComponents = map[string]bool{"sd": true, "acestep": true, "audiocpp": true}

// vulkanOrCPU are the components built for Vulkan and for the processor only: a card of any backend takes the Vulkan one.
var vulkanOrCPU = map[string]bool{"kimodo": true}

// variantOf is the variant a component of the manifest is chosen by, for the backend of the machine.
func variantOf(id, backend string) string {
	switch {
	case backendComponents[id]:
		return backend
	case vulkanOrCPU[id]:
		if backend == "cpu" {
			return "cpu"
		}
		return "vulkan"
	case id == "libtorch":
		if backend == "cuda" {
			return "cuda"
		}
		return "cpu"
	case id == "realesrgan" || id == "rife":
		return "vulkan"
	case services[id]:
		return "managed"
	}
	return "cpu"
}

// ideogramBuild builds the second sd (bin/sd-ideogram), which draws with Ideogram 4.6 (both quantisations) and runs the 14B of motion control.
const ideogramBuild = "SD_VARIANT=ideogram bash scripts/build-sd.sh"

// localBuilds are the features that are built on the machine rather than downloaded, with the command that does it.
var localBuilds = map[string]LocalBuild{
	"retouch.ideogram-4-6-q4":               {Feature: "retouch.ideogram-4-6-q4", Command: ideogramBuild},
	"retouch.ideogram-4-6-q8":               {Feature: "retouch.ideogram-4-6-q8", Command: ideogramBuild},
	"video.wan-vace-fun-14b-motion-control": {Feature: "video.wan-vace-fun-14b-motion-control", Command: ideogramBuild},
	"3d.stable-fast-3d": {
		Feature:      "3d.stable-fast-3d",
		Command:      "bash scripts/get-services.sh --only stable-fast-3d",
		NeedsLicence: "stability-community",
	},
}
