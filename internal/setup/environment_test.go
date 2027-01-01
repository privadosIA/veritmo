package setup

import (
	"slices"
	"testing"

	"veritmo/internal/components"
	"veritmo/internal/platform/machine"
)

// What the Environment report says brings a program is true: the plan of the first feature it names (or any plan, for what comes with every install) holds
// the component, on each system the page installs for. A program the report names that the plan does not hold sends the person to a page that does nothing.
func TestWhatTheEnvironmentSaysTheFeatureBringsIsWhatThePlanInstalls(t *testing.T) {
	mac := machine.Machine{OS: "darwin", Arch: "arm64", RAMMB: 16384, Cores: 8,
		GPUs: []machine.GPU{{Vendor: machine.VendorApple, Name: "Apple M4", VRAMMB: ip(12288), Backend: machine.BackendMetal, Unified: true}}}
	for _, m := range []machine.Machine{noGPU, amdWindows, mac} {
		for name, id := range environmentComponents {
			ref, ok := InstalledFrom(name, m.OS, m.Arch)
			if !ok {
				continue
			}
			feature := "pictures.sd15"
			if len(ref.Features) > 0 {
				feature = ref.Features[0].ID
			}
			p := NewPlan(inputs(t, m, 500*gb), Choices{Mode: ModeNative, Dir: "/opt/veritmo", Features: []string{feature}})
			want := id
			if it := item(p, want); it == nil {
				// ffprobe on Windows is in the zip of ffmpeg
				if it2 := item(p, sameArchive[id]); id != "ffprobe" || it2 == nil {
					t.Errorf("%s on %s: the report says %s brings it (base: %v) and the plan of it holds no %s", name, m.OS, feature, ref.Base, id)
				}
			}
		}
	}
}

// Every program the page installs through a feature is in the list the report knows, and no name of the list is a stale one.
func TestEveryComponentOfAFeatureThatTheReportListsIsKnownToIt(t *testing.T) {
	manifest, table := manifest(t, 1<<20), table(t)
	ids := map[string]bool{}
	for _, e := range manifest.Components {
		ids[e.ID] = true
	}
	for name, id := range environmentComponents {
		if !ids[id] {
			t.Errorf("%s: the component %s is not in the manifest", name, id)
		}
		used := slices.Contains(baseComponents, id)
		for _, r := range table {
			used = used || slices.Contains(featureComponents[r.ID], id)
		}
		if !used {
			t.Errorf("%s: the component %s is in the manifest and no feature or base brings it: the page never installs it", name, id)
		}
	}
}

// withoutAddOns is the source manifest as a components release made before GSAP and the libraries of the blocks were in it would be.
func withoutAddOns(t *testing.T) components.Manifest {
	t.Helper()
	m := manifest(t, 100<<20)
	var kept []components.Entry
	for _, e := range m.Components {
		if e.ID != "gsap" && e.ID != "hyperframes-libs" {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(m.Components) {
		t.Fatal("the source manifest has no gsap or hyperframes-libs to take out")
	}
	m.Components = kept
	return m
}

// Environment answers from the manifest the page installs from. With a release older than the program (a components.json from before GSAP was in it), it does not
// say that "Motion graphics (Chrome)" brings GSAP: the page would install the browser and not it.
func TestEnvironmentAnswersFromTheManifestThePageInstallsFrom(t *testing.T) {
	old := withoutAddOns(t)
	t.Cleanup(func() { UseLocalManifest(nil) })

	// no manifest of the page at hand: the program's own, and it says so
	UseLocalManifest(nil)
	ref, ok := InstalledFrom("gsap", "linux", "amd64")
	if !ok || ref.Manifest != ManifestProgram {
		t.Fatalf("with no manifest of the page: %+v, %v (want the program's, with gsap)", ref, ok)
	}

	// the page installs from an old components.json that sits next to the program
	UseLocalManifest(func() (components.Manifest, error) { return old, nil })
	for _, name := range []string{"gsap", "hyperframes-libs"} {
		if ref, ok := InstalledFrom(name, "linux", "amd64"); ok {
			t.Errorf("%s: the old manifest has no such component and the report says %+v brings it", name, ref)
		}
	}
	ref, ok = InstalledFrom("chrome", "linux", "amd64")
	if !ok || ref.Manifest != ManifestRelease || len(ref.Features) == 0 {
		t.Errorf("chrome: %+v, %v (want it from the release manifest, brought by a feature)", ref, ok)
	}

	// a page that downloads its manifest hands it over, and it is the one that counts from then on
	UseLocalManifest(nil)
	RememberManifest(old)
	if _, ok := InstalledFrom("gsap", "linux", "amd64"); ok {
		t.Error("gsap: the manifest the page downloaded has none and the report says the page installs it")
	}
	RememberManifest(manifest(t, 100<<20))
	if _, ok := InstalledFrom("gsap", "linux", "amd64"); !ok {
		t.Error("gsap: the manifest the page downloaded has it and the report does not say so")
	}
}

// A release without GSAP does not stop the install of the browser: the feature goes in without the add-on, and the person is told.
func TestAReleaseWithoutTheAddOnsStillInstallsTheFeature(t *testing.T) {
	in := inputs(t, noGPU, 500*gb)
	in.Manifest = withoutAddOns(t)
	p := NewPlan(in, Choices{Mode: ModeNative, Dir: "/opt/veritmo", Features: []string{"motion.chrome"}})
	if len(p.Blockers) != 0 {
		t.Fatalf("blockers: %+v", p.Blockers)
	}
	if item(p, "chrome") == nil {
		t.Error("the browser is not in the plan")
	}
	if item(p, "gsap") != nil || item(p, "hyperframes-libs") != nil {
		t.Error("the plan holds an add-on its manifest does not have")
	}
	if problem(p.Warnings, "no-add-on") == nil {
		t.Errorf("no warning that the add-ons are left out: %+v", p.Warnings)
	}
}
