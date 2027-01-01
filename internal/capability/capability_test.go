package capability_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"veritmo/internal/capability"
	"veritmo/internal/server"
)

func TestLoadIsWellFormed(t *testing.T) {
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(table) == 0 {
		t.Fatal("the table is empty")
	}
}

// A row that names a catalog model takes its video memory from the catalog: a figure edited on one side only fails here.
func TestRowsMatchTheCatalog(t *testing.T) {
	table, err := capability.Load()
	if err != nil {
		t.Fatal(err)
	}
	catalog := map[string]int{}
	low := map[string]int{}
	for _, e := range server.Catalog() {
		catalog[e.ID] = e.VRAMMB
		if e.LowVRAM != nil {
			low[e.ID] = e.LowVRAM.VRAMMB
		}
	}
	for _, r := range table {
		for _, id := range r.Also {
			if _, ok := catalog[id]; !ok || r.Model == "" {
				t.Errorf("row %s: %q, beside its model %q, is not in the catalog", r.ID, id, r.Model)
			}
		}
		if r.Model == "" {
			continue
		}
		want, ok := catalog[r.Model]
		if !ok {
			t.Errorf("row %s: model %q is not in the catalog", r.ID, r.Model)
			continue
		}
		if r.VRAMSource == capability.SourceCatalog && (r.VRAMMB == nil || *r.VRAMMB != want) {
			t.Errorf("row %s: vram_mb differs from the catalog's %d for %s", r.ID, want, r.Model)
		}
		if r.VRAMLowMB != low[r.Model] {
			t.Errorf("row %s: vram_low_mb %d differs from the catalog's %d for %s", r.ID, r.VRAMLowMB, low[r.Model], r.Model)
		}
	}
}

func TestIDsAreUnique(t *testing.T) {
	table, _ := capability.Load()
	var ids []string
	for _, r := range table {
		ids = append(ids, r.ID)
	}
	slices.Sort(ids)
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		t.Fatalf("repeated ids in %v", ids)
	}
}

// What the code does not show is not guessed: an engine lists a backend only when a script of this repository builds or runs it
// with it. Vulkan: the build scripts of sd, acestep.cpp and audio.cpp (BACKEND=vulkan) and the ncnn programs (scripts/get-upscalers.sh). Blender's
// Cycles code only asks for OptiX or CUDA.
func TestBackendsAreOnlyWhatTheCodeShows(t *testing.T) {
	table, _ := capability.Load()
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	flags := map[string]map[string]string{ // engine -> backend -> what its script must hold
		"sd":      {"vulkan": "-DSD_VULKAN=ON", "metal": "-DSD_METAL=ON", "cuda": "-DSD_CUDA=ON"},
		"acestep": {"vulkan": "-DGGML_VULKAN=ON", "metal": "-DGGML_METAL=ON", "cuda": "-DGGML_CUDA=ON"},
		// audio.cpp has its own switches for the ggml backends
		"audiocpp": {"vulkan": "-DENGINE_ENABLE_VULKAN=ON", "metal": "-DENGINE_ENABLE_METAL=ON", "cuda": "-DENGINE_ENABLE_CUDA=ON"},
		// kimodo.cpp has Vulkan and the processor only
		"kimodo": {"vulkan": "-DKIMODO_ENABLE_VULKAN=ON"},
	}
	scripts := map[string]string{"sd": read("../../scripts/build-sd.sh"), "acestep": read("../../scripts/build-acestep.sh"), "audiocpp": read("../../scripts/build-audiocpp.sh"),
		"kimodo": read("../../scripts/build-kimodo.sh")}
	for _, r := range table {
		for _, b := range r.Backends {
			if want, ok := flags[r.Engine][b]; ok && !strings.Contains(scripts[r.Engine], want) {
				t.Errorf("row %s: %s lists %s, but its build script has no %s", r.ID, r.Engine, b, want)
			}
		}
		if r.HasBackend(capability.Vulkan) && r.Engine != "ncnn" && flags[r.Engine] == nil {
			t.Errorf("row %s: %s lists vulkan, but no build flag or script of this repository builds it", r.ID, r.Engine)
		}
		if r.Engine == "blender" && (r.HasBackend(capability.Metal) || r.HasBackend(capability.Vulkan)) {
			t.Errorf("row %s: internal/video/blender/render.go only asks Cycles for OPTIX or CUDA", r.ID)
		}
	}
}
