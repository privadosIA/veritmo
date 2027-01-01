package setup

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"veritmo/internal/components"
)

func TestItemsAreCalledByWhatTheyAreNotByTheirKey(t *testing.T) {
	cat := []Model{{ID: "sd-1-5", Name: "Stable Diffusion 1.5"}}
	for key, want := range map[string]string{
		"model/sd-1-5/":    "Stable Diffusion 1.5",
		"archive/sd/cuda":  "Image program · cuda",
		"nuget/libtorch/x": "libtorch library · x",
		"file/compose/":    "Helper program “compose”",
	} {
		got := ItemTitleOfKey(key, cat)
		if !strings.HasPrefix(got.EN, want) || strings.Contains(got.EN, "/") || got.ES == "" {
			t.Errorf("%s: %+v, want %q", key, got, want)
		}
	}
}

func TestADesktopIsAssumedOnWindowsAndMacAndLookedForOnLinux(t *testing.T) {
	none := func(string) string { return "" }
	if !HasDesktop("darwin", none) || !HasDesktop("windows", none) {
		t.Error("a Mac and a Windows have a desktop")
	}
	if HasDesktop("linux", none) {
		t.Error("a Linux with no display has none")
	}
	if !HasDesktop("linux", func(k string) string {
		if k == "WAYLAND_DISPLAY" {
			return "wayland-0"
		}
		return ""
	}) {
		t.Error("a Linux session with Wayland has one")
	}
}

// Every program the install can offer has a name the person knows: nothing reaches the screen as «Programa auxiliar «videovision»». The manifest embedded in the
// program lists what the install downloads, and scripts/get-services.sh the services it builds: a new one without a title in titles.go fails here.
func TestEveryProgramOfTheManifestAndTheServicesHasATitle(t *testing.T) {
	m, err := components.LoadSource()
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, e := range m.Components {
		ids[e.ID] = true
	}
	script, err := os.ReadFile("../../scripts/get-services.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range regexp.MustCompile(`(?m)^\s+"([a-z0-9-]+)\|[a-z0-9-]+\|src/`).FindAllStringSubmatch(string(script), -1) {
		ids[line[1]] = true
	}
	if len(ids) < 20 {
		t.Fatalf("only %d programs found: the manifest or get-services.sh was not read", len(ids))
	}
	for id := range ids {
		got := ItemTitle(Item{Kind: "archive", ID: id}, nil)
		if _, ok := engineTitles[id]; !ok || strings.Contains(got.ES, "auxiliar") || strings.Contains(got.EN, "Helper") || strings.Contains(got.ES, id+"»") {
			t.Errorf("%q has no title in titles.go: it would show as %q", id, got.ES)
		}
	}
}
