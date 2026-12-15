package setup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"veritmo/internal/capability"
)

// Tool is something the person needs on the machine to build the programs themselves (the option "Build them myself"): what it is, where its
// official download is, and whether it is already there. The page shows them as a checklist with a button to check again while they install.
type Tool struct {
	ID   string          `json:"id"`
	Name capability.Text `json:"name"`
	// Note says what it is for, and how to get it when the system has a command for it.
	Note capability.Text `json:"note,omitempty"`
	// URL is the official download page of the program's own project.
	URL string `json:"url"`
	// Optional is a tool that only some engines need (demucs on macOS): its absence does not block the rest.
	Optional bool `json:"optional,omitempty"`
	// Found is whether it was found on this machine; Where, where.
	Found bool   `json:"found"`
	Where string `json:"where,omitempty"`
}

// The probes of the machine; a test replaces them.
var (
	lookPath = exec.LookPath
	getenv   = os.Getenv
	fileOK   = func(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
	dirOK    = func(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }
	// runOut runs a program for a second or two and gives what it printed.
	runOut = func(name string, args ...string) (string, bool) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, name, args...).Output()
		return strings.TrimSpace(string(out)), err == nil
	}
)

// RequiredTools is the list of what building needs on this system and with this backend (docs/COMPONENTS.md, "Build it yourself"), not yet checked.
// The links are the official pages of each project, nothing else.
func RequiredTools(system, backend string) []Tool {
	git := Tool{ID: "git", URL: "https://git-scm.com/downloads", Name: capability.Text{ES: "Git", EN: "Git"},
		Note: capability.Text{ES: "Descarga el código de cada motor, en la versión exacta que fija Veritmo.", EN: "Downloads the source of each engine, at the exact version Veritmo pins."}}
	cmake := Tool{ID: "cmake", URL: "https://cmake.org/download/", Name: capability.Text{ES: "CMake 3.18 o más nuevo", EN: "CMake 3.18 or newer"},
		Note: capability.Text{ES: "Prepara la compilación de los motores.", EN: "Sets up the build of the engines."}}
	var out []Tool
	switch system {
	case "windows":
		git.URL = "https://git-scm.com/download/win"
		git.Name = capability.Text{ES: "Git para Windows (con Git Bash)", EN: "Git for Windows (with Git Bash)"}
		git.Note = capability.Text{ES: "Git Bash es donde se ejecutan los scripts de compilación.", EN: "Git Bash is where the build scripts run."}
		out = append(out, git, cmake, Tool{ID: "msvc", URL: "https://visualstudio.microsoft.com/downloads/", Name: capability.Text{ES: "Visual Studio Build Tools con «Desarrollo para el escritorio con C++»", EN: "Visual Studio Build Tools with \"Desktop development with C++\""},
			Note: capability.Text{ES: "El compilador (MSVC). En la página, sección «Herramientas para Visual Studio».", EN: "The compiler (MSVC). On the page, the section \"Tools for Visual Studio\"."}})
	case "macos":
		out = append(out, Tool{ID: "xcode", URL: "https://developer.apple.com/xcode/resources/", Name: capability.Text{ES: "Herramientas de línea de comandos de Xcode", EN: "Xcode command-line tools"},
			Note: capability.Text{ES: "El compilador y Git. Se instalan con «xcode-select --install» en la Terminal.", EN: "The compiler and Git. Installed with \"xcode-select --install\" in Terminal."}}, git, cmake,
			Tool{ID: "libomp", URL: "https://brew.sh", Optional: true, Name: capability.Text{ES: "OpenMP (libomp, con Homebrew)", EN: "OpenMP (libomp, with Homebrew)"},
				Note: capability.Text{ES: "Solo para separar la voz de una canción (demucs): «brew install libomp».", EN: "Only to separate the voice of a song (demucs): \"brew install libomp\"."}})
	default:
		out = append(out, git, cmake, Tool{ID: "cxx", URL: "https://gcc.gnu.org/install/", Name: capability.Text{ES: "Un compilador de C++17 (g++ o clang++)", EN: "A C++17 compiler (g++ or clang++)"},
			Note: capability.Text{ES: "Con el gestor de tu distribución: «sudo apt install build-essential» (Debian, Ubuntu) o «sudo dnf install gcc-c++ make» (Fedora).", EN: "With your distribution's package manager: \"sudo apt install build-essential\" (Debian, Ubuntu) or \"sudo dnf install gcc-c++ make\" (Fedora)."}})
	}
	switch backend {
	case capability.CUDA:
		out = append(out, Tool{ID: "cuda", URL: "https://developer.nvidia.com/cuda-downloads", Name: capability.Text{ES: "CUDA Toolkit 12.8 o más nuevo", EN: "CUDA Toolkit 12.8 or newer"},
			Note: capability.Text{ES: "Para compilar con tu tarjeta NVIDIA. En Windows, con su integración con Visual Studio.", EN: "To build for your NVIDIA card. On Windows, with its Visual Studio integration."}})
	case capability.Vulkan:
		out = append(out, Tool{ID: "vulkan", URL: "https://vulkan.lunarg.com/sdk/home", Name: capability.Text{ES: "Vulkan SDK", EN: "Vulkan SDK"},
			Note: capability.Text{ES: "Para compilar con Vulkan (AMD, Intel o NVIDIA).", EN: "To build with Vulkan (AMD, Intel or NVIDIA)."}})
	}
	return out
}

// CheckTools is RequiredTools with each one looked for on this machine now. Programs installed after this process started may not be on its PATH yet,
// so the usual install folders of the system are looked in too.
func CheckTools(system, backend string) []Tool {
	tools := RequiredTools(system, backend)
	for i := range tools {
		tools[i].Where, tools[i].Found = probe(tools[i].ID, system)
	}
	return tools
}

func which(names ...string) (string, bool) {
	for _, n := range names {
		if p, err := lookPath(n); err == nil {
			return p, true
		}
	}
	return "", false
}

func firstFile(paths ...string) (string, bool) {
	for _, p := range paths {
		if p != "" && fileOK(p) {
			return p, true
		}
	}
	return "", false
}

func programFiles() []string {
	var out []string
	for _, k := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
		if v := getenv(k); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		out = []string{`C:\Program Files`}
	}
	return out
}

func probe(id, system string) (string, bool) {
	switch id {
	case "git":
		if p, ok := which("git"); ok {
			return p, true
		}
		if system == "windows" {
			for _, pf := range programFiles() {
				if p, ok := firstFile(filepath.Join(pf, "Git", "cmd", "git.exe"), filepath.Join(pf, "Git", "bin", "git.exe")); ok {
					return p, true
				}
			}
		}
	case "cmake":
		if p, ok := which("cmake"); ok {
			return p, true
		}
		switch system {
		case "windows":
			for _, pf := range programFiles() {
				if p, ok := firstFile(filepath.Join(pf, "CMake", "bin", "cmake.exe")); ok {
					return p, true
				}
			}
		case "macos":
			return firstFile("/Applications/CMake.app/Contents/bin/cmake", "/opt/homebrew/bin/cmake", "/usr/local/bin/cmake")
		}
	case "cxx":
		return which("g++", "c++", "clang++")
	case "xcode":
		if out, ok := runOut("xcode-select", "-p"); ok && out != "" {
			return out, true
		}
	case "libomp":
		if brew, ok := which("brew"); ok {
			if out, ok := runOut(brew, "--prefix", "libomp"); ok && dirOK(out) {
				return out, true
			}
		}
		return firstFile("/opt/homebrew/opt/libomp/lib/libomp.dylib", "/usr/local/opt/libomp/lib/libomp.dylib")
	case "msvc":
		for _, pf := range []string{getenv("ProgramFiles(x86)"), `C:\Program Files (x86)`} {
			if pf == "" {
				continue
			}
			vswhere := filepath.Join(pf, "Microsoft Visual Studio", "Installer", "vswhere.exe")
			if !fileOK(vswhere) {
				continue
			}
			if out, ok := runOut(vswhere, "-products", "*", "-requires", "Microsoft.VisualStudio.Component.VC.Tools.x86.x64", "-property", "installationPath"); ok && out != "" {
				return strings.SplitN(out, "\n", 2)[0], true
			}
		}
	case "cuda":
		if p, ok := which("nvcc"); ok {
			return p, true
		}
		exe := "nvcc"
		if runtime.GOOS == "windows" || system == "windows" {
			exe = "nvcc.exe"
		}
		if root := getenv("CUDA_PATH"); root != "" {
			if p, ok := firstFile(filepath.Join(root, "bin", exe)); ok {
				return p, true
			}
		}
		return firstFile(filepath.Join("/usr/local/cuda", "bin", exe))
	case "vulkan":
		if p, ok := which("glslc"); ok {
			return p, true
		}
		if root := getenv("VULKAN_SDK"); root != "" && dirOK(root) {
			return root, true
		}
	}
	return "", false
}
