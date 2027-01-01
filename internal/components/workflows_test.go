package components_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"veritmo/internal/components"

	"gopkg.in/yaml.v3"
)

// The Gitea workflows are trials on self-hosted runners. A tree may not carry them, so what
// only they promise is checked where they are and skipped where they are not; the GitHub workflows are checked everywhere.
func haveGitea() bool {
	_, err := os.Stat("../../.gitea/workflows")
	return err == nil
}

func needGitea(t *testing.T) {
	t.Helper()
	if !haveGitea() {
		t.Skip("this tree does not carry the Gitea trial workflows")
	}
}

// The workflows are YAML nobody can run here: these tests read them and check what the change promises about them (openspec
// build-platform-components, groups 5 and 5b).

func loadYAML(t *testing.T, path string) map[string]any {
	t.Helper()
	b, err := os.ReadFile("../../" + path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatalf("%s does not parse: %v", path, err)
	}
	return m
}

func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asList(v any) []any         { l, _ := v.([]any); return l }
func str(v any) string           { s, _ := v.(string); return s }

const (
	compositePath = ".github/actions/build-component/action.yml"
	githubPath    = ".github/workflows/components.yml"
	giteaWindows  = ".gitea/workflows/components-windows.yml"
	giteaLinux    = ".gitea/workflows/components-linux.yml"
)

func step(t *testing.T, m map[string]any, name string) map[string]any {
	t.Helper()
	for _, s := range asList(asMap(m["runs"])["steps"]) {
		if str(asMap(s)["name"]) == name {
			return asMap(s)
		}
	}
	t.Fatalf("no step %q", name)
	return nil
}

// Every action is pinned by the commit of a release, like the other workflows of the repository (local ./ actions excepted).
func TestEveryActionIsPinnedByCommit(t *testing.T) {
	pinned := regexp.MustCompile(`^[\w./-]+@[0-9a-f]{40}$`)
	for _, path := range []string{compositePath, githubPath, giteaWindows, giteaLinux} {
		if strings.HasPrefix(path, ".gitea/") && !haveGitea() {
			continue
		}
		b, _ := os.ReadFile("../../" + path)
		for _, m := range regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*(\S+)`).FindAllStringSubmatch(string(b), -1) {
			if strings.HasPrefix(m[1], "./") {
				continue
			}
			if !pinned.MatchString(m[1]) {
				t.Errorf("%s: %s is not pinned by commit", path, m[1])
			}
		}
	}
}

// 5b.2: on a host-mode machine the toolchain actions are skipped; on GitHub's runners they run.
func TestTheToolchainActionsAreSkippedOnAPreinstalledToolchain(t *testing.T) {
	a := loadYAML(t, compositePath)
	inputs := asMap(a["inputs"])
	if str(asMap(inputs["toolchain"])["default"]) != "actions" {
		t.Error("the toolchain input defaults to 'actions'")
	}
	for _, name := range []string{"CUDA toolkit", "Vulkan SDK"} {
		cond := str(step(t, a, name)["if"])
		if !strings.Contains(cond, "inputs.toolchain == 'actions'") {
			t.Errorf("%s: the condition %q does not cover the toolchain input", name, cond)
		}
	}
	if c := str(step(t, a, "CUDA toolkit")["if"]); !strings.Contains(c, "inputs.variant == 'cuda'") {
		t.Errorf("the CUDA toolkit is only for cuda builds: %q", c)
	}
	if c := str(step(t, a, "Vulkan SDK")["if"]); !strings.Contains(c, "inputs.variant == 'vulkan'") {
		t.Errorf("the Vulkan SDK is only for vulkan builds: %q", c)
	}
}

// 5b.3: a persistent folder replaces actions/cache; unset, the workspace build and actions/cache are as before.
func TestTheBuildCacheIsEitherTheActionOrAPersistentFolder(t *testing.T) {
	a := loadYAML(t, compositePath)
	if c := str(step(t, a, "Build cache")["if"]); !strings.Contains(c, "inputs.cache-dir == ''") {
		t.Errorf("actions/cache runs only without a cache-dir: %q", c)
	}
	if c := str(step(t, a, "Work folder")["if"]); c != "inputs.cache-dir != ''" {
		t.Errorf("the work folder step: %q", c)
	}
	run := str(step(t, a, "Package")["run"])
	for _, want := range []string{"rm -rf out", "COMPONENTS_BUILD_ROOT", "--bin", "--src"} {
		if !strings.Contains(run, want) {
			t.Errorf("the package step lacks %q", want)
		}
	}
	if w := str(step(t, a, "Work folder")["run"]); !strings.Contains(w, `echo "COMPONENTS_BUILD_ROOT=$work" >> "$GITHUB_ENV"`) || !strings.Contains(w, "$rev") {
		t.Errorf("the work folder is <cache-dir>/<id>-<variant>/<revision> in COMPONENTS_BUILD_ROOT: %s", w)
	}
}

// 5b.4: Gitea gets v3 of the upload action, GitHub its own. The upload lives in the workflows, not in the composite action: the Gitea runner
// reads the runtime declared by every action of a composite, even of a step that does not run, and the current upload action declares Node 24.
func TestUploadsUseTheVersionEachServerAccepts(t *testing.T) {
	comp, _ := os.ReadFile("../../" + compositePath)
	if strings.Contains(string(comp), "upload-artifact") {
		t.Error("the composite action must not use an upload action: the Gitea runner refuses the Node 24 one even in a step that is skipped")
	}
	const v3node20 = "actions/upload-artifact@c6a3b2bd78b3985e4b2f15397fec357f0fd808de # v3.2.2-node20"
	const github = "actions/upload-artifact@cf430e030ddbb5b0abf93d22962f4752f3646cd9 # v7.0.2"
	for _, p := range []string{giteaWindows, giteaLinux} {
		if !haveGitea() {
			break
		}
		b, _ := os.ReadFile("../../" + p)
		src := string(b)
		if !strings.Contains(src, v3node20) {
			t.Errorf("%s uploads with v3.2.2-node20, pinned by commit", p)
		}
		// the plain v3.2.2 tag was moved to a Node 24 build: that commit (c6a366c9) and GitHub's version are both refused here
		if strings.Contains(src, "c6a366c94c3e") || strings.Contains(src, "cf430e030ddb") {
			t.Errorf("%s uses an upload action built for Node 24", p)
		}
	}
	g, _ := os.ReadFile("../../" + githubPath)
	if !strings.Contains(string(g), github) || strings.Contains(string(g), "v3.2.2") {
		t.Error("the GitHub workflow keeps its own upload version")
	}
}

// 5b.1 and 5b.7: the Windows trial runs on the host-mode VM, in Git Bash by name, and never installs anything.
func TestTheWindowsTrial(t *testing.T) {
	needGitea(t)
	w := loadYAML(t, giteaWindows)
	jobs := asMap(w["jobs"])
	for _, name := range []string{"engines", "services"} {
		if str(asMap(jobs[name])["runs-on"]) != "windows-x64" {
			t.Errorf("%s runs on %q, not windows-x64", name, str(asMap(jobs[name])["runs-on"]))
		}
	}
	shell := str(asMap(asMap(w["defaults"])["run"])["shell"])
	if !strings.Contains(shell, `bash.exe`) || !strings.Contains(shell, "{0}") || strings.Contains(shell, " Files") {
		t.Errorf("the shell is Git Bash by a path without spaces: %q", shell)
	}
	// act_runner eats backslashes: the first run turned C:\PROGRA~1\Git\bin\bash.exe into C:PROGRA~1Gitbinbash.exe
	if strings.Contains(shell, `\`) || !strings.HasPrefix(shell, "C:/PROGRA~1/Git/bin/bash.exe ") {
		t.Errorf("the path of the shell is written with forward slashes: %q", shell)
	}
	b, _ := os.ReadFile("../../" + giteaWindows)
	src := string(b)
	for _, want := range []string{"COMPONENTS_BUILD_ROOT", "scripts/package-component.sh", "check-toolchain.sh --cmake --msvc --cuda --vulkan --dotnet", "vars.COMPONENTS_CACHE_DIR",
		"vars.COMPONENTS_CUDA_ARCHS || '89;120'", "max-parallel: 1", "Git Bash first", "bash scripts/windows-path.sh"} {
		if !strings.Contains(src, want) {
			t.Errorf("the Windows trial lacks %q", want)
		}
	}
	if strings.Contains(src, "gh release") || strings.Contains(src, "cuda-toolkit") {
		t.Error("the trial publishes nothing and installs nothing")
	}
}

// the GitHub workflow keeps the five architectures and its own toolchain actions
func TestTheGitHubWorkflowKeepsItsOwnWay(t *testing.T) {
	a := loadYAML(t, compositePath)
	if str(asMap(asMap(a["inputs"])["cuda-archs"])["default"]) != "75;80;86;89;120" {
		t.Error("the published builds name the five architectures by default")
	}
	// the manifest says the same architectures as the build: what the plan tells a person about their card is what was built
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(str(asMap(asMap(a["inputs"])["cuda-archs"])["default"]), ";")
	n := 0
	for _, e := range m.Components {
		if e.Origin == components.OriginBuilt && e.Variant == "cuda" {
			n++
			if !slices.Equal(e.CudaArchs, want) {
				t.Errorf("%s lists cuda_archs %v and the build action builds %v", e.Key(), e.CudaArchs, want)
			}
		}
	}
	if n == 0 {
		t.Error("the manifest has no built CUDA archive")
	}
	b, _ := os.ReadFile("../../" + githubPath)
	if strings.Contains(string(b), "toolchain: preinstalled") || strings.Contains(string(b), "cache-dir") {
		t.Error("the GitHub workflow installs its toolchain with the actions and caches with actions/cache")
	}
}

// 5b.5: the Linux trial installs CUDA and Vulkan from the distribution and NVIDIA's apt repository, and publishes nothing.
func TestTheLinuxTrial(t *testing.T) {
	needGitea(t)
	w := loadYAML(t, giteaLinux)
	jobs := asMap(w["jobs"])
	if str(asMap(jobs["engines"])["runs-on"]) != "ubuntu-latest" {
		t.Error("the Linux trial runs on ubuntu-latest")
	}
	b, _ := os.ReadFile("../../" + giteaLinux)
	src := string(b)
	for _, want := range []string{"libvulkan-dev", "glslc", "glslang-tools", "gitea/runner-images:ubuntu-24.04", "cuda-keyring", "cuda-nvcc-${CUDA_APT}", "libcublas-dev-${CUDA_APT}", "g++-14", "NVCC_CCBIN=g++-14", "apt-cache show", "dotnet-sdk-10.0", "scripts/package-component.sh", "BACKEND: ${{ matrix.variant }}",
		"check-toolchain.sh", "CUDA_APT: '12-8'", "id: whisper-cli", "id: demucs", "variant: cuda", "variant: vulkan", "variant: cpu"} {
		if !strings.Contains(src, want) {
			t.Errorf("the Linux trial lacks %q", want)
		}
	}
	if strings.Contains(src, "gh release") {
		t.Error("the trial publishes nothing")
	}
	// the Docker runner runs `run:` with sh unless told otherwise: the steps use bash (arrays), so the workflow says so
	if sh := str(asMap(asMap(w["defaults"])["run"])["shell"]); sh != "bash" {
		t.Errorf("the Linux trial runs its steps with %q, not bash", sh)
	}
	// the label's own image is a newer Ubuntu (26.04): both jobs name the 24.04 one, like GitHub's runner of the published builds
	for _, job := range []string{"engines", "services"} {
		if img := str(asMap(asMap(jobs[job])["container"])["image"]); img != "gitea/runner-images:ubuntu-24.04" {
			t.Errorf("job %s runs in %q, not the ubuntu-24.04 image", job, img)
		}
	}
}

// 5b.6: the services of the trials come from dotnet/, video-vision (the people detector of the age check) among them, like the manifest.
func TestTheTrialsBuildEveryPublishedService(t *testing.T) {
	needGitea(t)
	lin, _ := os.ReadFile("../../" + giteaLinux)
	if !strings.Contains(string(lin), `apt-get install -y -qq "$pkg"`) || strings.Index(string(lin), "dotnet-sdk-10.0") > strings.Index(string(lin), "get-services.sh --publish-dir") {
		t.Error("the Linux trial installs a .NET SDK from apt, when it is missing, before it publishes the services (the container may bring none)")
	}
	if strings.Contains(string(lin), "check-toolchain.sh --go") || strings.Contains(string(lin), "check-toolchain.sh --dotnet --go") {
		t.Error("building the engines needs no Go")
	}
	for _, p := range []string{giteaWindows, giteaLinux} {
		b, _ := os.ReadFile("../../" + p)
		src := string(b)
		if !strings.Contains(src, "--only heartmula,diffrhythm2,lionclap,videovision,triposr") || !strings.Contains(src, "for id in heartmula diffrhythm2 lionclap videovision triposr") {
			t.Errorf("%s: the five published services", p)
		}
		if strings.Contains(src, "VERITMO_SERVICES_SRC") {
			t.Errorf("%s: the services come from dotnet/", p)
		}
	}
	g, _ := os.ReadFile("../../" + githubPath)
	if !strings.Contains(string(g), "--only heartmula,diffrhythm2,lionclap,videovision,triposr") || !strings.Contains(string(g), "video-vision    video-vision    ") {
		t.Error("the release on GitHub publishes video-vision from its own repository: without it an install cannot have the people detector")
	}
}

// Vulkan on Windows is built with Ninja in the MSVC environment: the Visual Studio generator cannot configure ggml's nested shader generator.
func TestWindowsVulkanBuildsGoThroughTheMSVCEnvironment(t *testing.T) {
	needGitea(t)
	w, _ := os.ReadFile("../../" + giteaWindows)
	for _, want := range []string{"variant: vulkan, build: 'bash scripts/with-msvc.sh bash scripts/build-sd.sh'", "variant: vulkan, build: 'bash scripts/with-msvc.sh bash scripts/build-acestep.sh'"} {
		if !regexp.MustCompile(strings.ReplaceAll(regexp.QuoteMeta(want), "variant", `variant`)).MatchString(string(w)) {
			t.Errorf("the Windows trial lacks %q", want)
		}
	}
	for _, other := range []string{"variant: cpu,    build: 'bash scripts/build-sd.sh'", "variant: cuda,   build: 'bash scripts/build-sd.sh'"} {
		if !strings.Contains(string(w), other) {
			t.Errorf("only the Vulkan builds go through with-msvc.sh: %q changed", other)
		}
	}
	g, _ := os.ReadFile("../../" + githubPath)
	if !strings.Contains(string(g), "matrix.system == 'windows' && matrix.variant == 'vulkan' && format('bash scripts/with-msvc.sh {0}'") {
		t.Error("the GitHub workflow builds Vulkan on Windows through with-msvc.sh too")
	}
}

// 5c.1: the three workflows build the published binaries without -march=native, and the Linux trial checks there is no AVX-512 in them.
func TestPublishedBuildsArePortable(t *testing.T) {
	for _, p := range []string{githubPath, giteaLinux, giteaWindows} {
		if strings.HasPrefix(p, ".gitea/") && !haveGitea() {
			continue
		}
		b, _ := os.ReadFile("../../" + p)
		if !strings.Contains(string(b), "PORTABLE: '1'") {
			t.Errorf("%s does not set PORTABLE=1", p)
		}
	}
	if haveGitea() {
		b, _ := os.ReadFile("../../" + giteaLinux)
		if !strings.Contains(string(b), "No AVX-512") || !strings.Contains(string(b), "zmm") {
			t.Error("the Linux trial checks that no archive uses AVX-512")
		}
	}
	for _, sc := range []string{"build-sd.sh", "build-acestep.sh", "get-whisper.sh", "get-demucs.sh"} {
		b, _ := os.ReadFile("../../scripts/" + sc)
		if !strings.Contains(string(b), "lib/portable-cpu.sh") {
			t.Errorf("scripts/%s does not use scripts/lib/portable-cpu.sh", sc)
		}
	}
}

// 6.2: the tests run on the three systems, on GitHub for the public repository and on the Windows VM at home.
func TestTheTestWorkflows(t *testing.T) {
	g := loadYAML(t, ".github/workflows/test.yml")
	gj := asMap(asMap(g["jobs"])["test"])
	if !strings.Contains(str(gj["if"]), "privadosIA/veritmo") {
		t.Error("the GitHub test workflow runs on the public repository only")
	}
	b, _ := os.ReadFile("../../.github/workflows/test.yml")
	for _, want := range []string{"ubuntu-24.04", "windows-2022", "macos-15", "go test ./...", "fail-fast: false", "go-version-file: go.mod"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the GitHub test workflow lacks %q", want)
		}
	}
	if !haveGitea() {
		return
	}
	w := loadYAML(t, ".gitea/workflows/test-windows.yml")
	wj := asMap(asMap(w["jobs"])["test"])
	if str(wj["runs-on"]) != "windows-x64" {
		t.Errorf("the Windows test trial runs on %q, not windows-x64", str(wj["runs-on"]))
	}
	shell := str(asMap(asMap(w["defaults"])["run"])["shell"])
	if !strings.HasPrefix(shell, "C:/PROGRA~1/Git/bin/bash.exe ") || strings.Contains(shell, `\`) {
		t.Errorf("the shell is Git Bash by a path of forward slashes and no spaces: %q", shell)
	}
	wb, _ := os.ReadFile("../../.gitea/workflows/test-windows.yml")
	for _, want := range []string{"workflow_dispatch", "bash scripts/windows-path.sh", "check-toolchain.sh --go", "go test ./..."} {
		if !strings.Contains(string(wb), want) {
			t.Errorf("the Windows test trial lacks %q", want)
		}
	}
	if strings.Contains(string(wb), "push:") {
		t.Error("the Windows test trial starts by hand")
	}
}

// The release carries dashboard-full only, built from the pinned commit of dashboards-labs (add-setup-wizard 1.1).
func TestTheDashboardBundleWorkflow(t *testing.T) {
	w := loadYAML(t, ".github/workflows/dashboard-bundle.yml")
	job := asMap(asMap(w["jobs"])["bundle"])
	if !strings.Contains(str(job["if"]), "privadosIA/veritmo") {
		t.Error("the bundle is built on the public repository only")
	}
	b, _ := os.ReadFile("../../.github/workflows/dashboard-bundle.yml")
	for _, want := range []string{"web/DASHBOARD_COMMIT", "repository: privadosIA/dashboards-labs", "ref: ${{ steps.pin.outputs.commit }}",
		"scripts/build-dashboard.sh --src dashboards-labs", "web-dashboard-full", "DASHBOARDS_READ_TOKEN"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the dashboard bundle workflow lacks %q", want)
		}
	}
	pin, err := os.ReadFile("../../web/DASHBOARD_COMMIT")
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{40}\n?$`).Match(pin) {
		t.Errorf("web/DASHBOARD_COMMIT holds one 40-character commit: %q (%v)", pin, err)
	}
	for _, sc := range []string{"build-dashboard.sh", "check-bundle.sh"} {
		if _, err := os.Stat("../../scripts/" + sc); err != nil {
			t.Errorf("scripts/%s is missing", sc)
		}
	}
}
