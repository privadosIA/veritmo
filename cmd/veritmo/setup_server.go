package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"veritmo/internal/benchmark"
	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/launcher"
	"veritmo/internal/platform/edition"
	"veritmo/internal/platform/machine"
	"veritmo/internal/setup"
)

// setupServerOptions are what the server of the setup page needs: `veritmo setup` and `veritmo serve` (which carries the page at /setup/) build it the same way.
type setupServerOptions struct {
	// Binary is the veritmo program that runs; Lock the components.lock to read (empty: the one next to it); ManifestPath a components.json to install from
	// instead of the release the lock names.
	Binary, Lock, ManifestPath string
	// ModelsDir, ModelsMirror and MirrorToken are the options of the downloads of models.
	ModelsDir, ModelsMirror, MirrorToken string
	// ResultsFolder and ModelsFolder are the media and models directories of the server that serves the page.
	ResultsFolder, ModelsFolder string
	// Dir is the install folder the page starts with; Lang the language it starts in ("es", "en" or "": the browser's).
	Dir, Lang string
	// Served says the page is the one of a server that is already running (`veritmo serve`): there is nothing to start, and the address of Veritmo is the one
	// the page was opened on.
	Served bool
	// ForApp and OnEvent: the setup runs inside the desktop app (see setup.Deps.ForApp): no server of its own, no icons, and the app is told with events.
	ForApp  bool
	OnEvent func(map[string]any)
	// HandOff removes the install of the server that serves the page (see setup.Deps.HandOff); only `veritmo serve` has one.
	HandOff func(setup.UninstallJob) (string, error)
}

func newSetupServer(o setupServerOptions) (*setup.Server, error) {
	table, err := capability.Load()
	if err != nil {
		return nil, err
	}
	binary := o.Binary
	lock := o.Lock
	if lock == "" {
		lock = filepath.Join(filepath.Dir(binary), "components.lock")
	}
	sys, _ := setup.SystemArch(machine.Machine{OS: runtime.GOOS, Arch: runtime.GOARCH})
	var manifest func(context.Context) (components.Manifest, string, error)
	// a release archive carries its programs in components/ next to the program: they are installed from there, with no download
	bundled := filepath.Join(filepath.Dir(binary), "components")
	bundledManifest := filepath.Join(bundled, "components.json")
	if _, err := os.Stat(bundledManifest); err != nil || o.ManifestPath != "" {
		bundled = ""
	}
	// The Environment report answers from the manifest the page installs from, never from the one the program was built with (a release older than the program
	// would make it promise what the page does not install): a file next to the program is read by both, a downloaded one is handed over once it is there.
	var local func() (components.Manifest, string, error)
	switch {
	case bundled != "":
		local = func() (components.Manifest, string, error) { return setup.LoadBundledManifest(lock, bundledManifest) }
	case o.ManifestPath != "":
		local = func() (components.Manifest, string, error) { return setup.LoadManifestFile(o.ManifestPath) }
	}
	if local != nil {
		manifest = func(context.Context) (components.Manifest, string, error) { return local() }
		setup.UseLocalManifest(func() (components.Manifest, error) { m, _, err := local(); return m, err })
	} else {
		setup.UseLocalManifest(nil)
		manifest = func(ctx context.Context) (components.Manifest, string, error) {
			m, src, err := setup.LoadRelease(ctx, nil, lock, "", "")
			if err == nil {
				setup.RememberManifest(m)
			}
			return m, src, err
		}
	}
	finish := func(ctx context.Context, p setup.Plan) (string, error) {
		if p.Mode == setup.ModeDocker {
			if err := setup.CopyDockerFiles(filepath.Dir(binary), p.Dir); err != nil {
				return "", err
			}
			return setup.StartDocker(ctx, p.Dir, "", nil)
		}
		return setup.StartNative(ctx, p.Dir, sys, binary)
	}
	open := func(ctx context.Context, dir string) (string, error) {
		return setup.StartNative(ctx, dir, sys, binary)
	}
	if o.Served {
		// the server is already running and is the one that serves the page: Veritmo is at the root of the address the page came from
		here := func(_ context.Context, dir string) (string, error) {
			if rec, ok := setup.LoadRecord(dir); ok && rec.ServerOnly {
				return "/setup/", nil // a server without a dashboard shows a plain note at its root: its management page is what there is to open
			}
			return "/", nil
		}
		finish = func(ctx context.Context, p setup.Plan) (string, error) { return here(ctx, p.Dir) }
		open = here
	}
	deps := setup.Deps{
		ResultsFolder: o.ResultsFolder, ModelsFolder: o.ModelsFolder,
		Detect:   machine.Detect,
		FreeDisk: machine.FreeDisk,
		Table:    table, Catalog: setupCatalog(),
		Manifest: manifest, ComponentsDir: bundled, RunOptions: setup.Options{ModelsDir: o.ModelsDir, ModelsMirror: o.ModelsMirror, ModelsMirrorToken: o.MirrorToken, ComponentsDir: bundled},
		DockerFound: func(ctx context.Context) bool {
			m := machine.Detect(ctx)
			return setup.DetectDocker(ctx, runtime.GOOS == "linux" && len(m.GPUs) > 0)
		},
		Run:    setup.Run,
		Finish: finish,
		Open:   open,
		Browse: func(ctx context.Context, start string) (string, error) {
			if !setup.CanBrowse() {
				return "", setup.ErrNoDialog
			}
			return setup.BrowseFolder(ctx, start)
		},
		Launcher: func(dir string) launcher.Result {
			home, _ := os.UserHomeDir()
			var size int64
			if rec, ok := setup.LoadRecord(dir); ok {
				for _, it := range rec.Items {
					size += it.Size()
				}
			}
			return launcher.Install(launcher.Options{System: sys, Dir: dir, Binary: binary, Home: home, Version: edition.Version, SizeBytes: size})
		},
		HasDashboard: bundledWebDir(binary) != "",
		AddDashboard: func(dir string) error { return setup.AddDashboard(dir, sys, binary) },
		HandOff:      o.HandOff,
		ForApp:       o.ForApp,
		OnEvent:      o.OnEvent,
		Bench: func(dir string) benchmark.Env {
			return benchmark.Env{Dir: dir, Veritmo: binary, Version: edition.Version, Run: benchmark.RealRun}
		},
		DefaultDir: o.Dir,
		Lang:       o.Lang,
	}
	if o.ForApp {
		deps.Launcher = nil // the app has its own icon and entry: the setup makes none
	}
	return setup.New(deps)
}
