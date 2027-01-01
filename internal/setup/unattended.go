package setup

// unattended.go: `veritmo setup --unattended`, the install without the page (spec headless-install). It makes the same plan the page makes (Server.plan) and runs
// it with the same Run, so the two cannot drift apart; what it adds is the choice of features from flags, the refusals before anything is downloaded, and a text
// progress in place of the page.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"veritmo/internal/capability"
)

// The exit statuses of an unattended install: 0 done, ExitFailed when it stopped (a re-run resumes it) and ExitUsage when what was asked cannot be done.
const (
	ExitFailed = 1
	ExitUsage  = 2
)

// ExitError is why an unattended install did not end well, with the status the command exits with.
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

func usageError(format string, a ...any) error {
	return &ExitError{Code: ExitUsage, Err: fmt.Errorf(format, a...)}
}

// UnattendedOptions are what the command line said.
type UnattendedOptions struct {
	// Dir is the install folder.
	Dir string
	// Features is "essential" (the default, and what an empty value means), "all" (everything the machine supports, as the page's button does) or the ids of the
	// rows of the capability table separated by commas.
	Features string
	// Backend is auto (or empty), cuda, vulkan, metal or cpu. cuda and metal are the card's own backend: they are checked, not chosen.
	Backend string
	// Build installs nothing of the engines: the plan lists the commands to build them (docs/COMPONENTS.md).
	Build bool
	// Accepted are the licences accepted explicitly (--accept-licence).
	Accepted []string
	// ShareModels is a folder of this machine, outside the install folder, where the models live: models/ of the install becomes a link to it before anything
	// is downloaded, so that a container with a small disk installs models of any size, and several installs share them.
	ShareModels string
	// MediaDir is a folder outside the install folder where what Veritmo makes is kept (--media-dir). It and ShareModels are written as the choice of the
	// install at the end.
	MediaDir string
	// ServerOnly installs the server and its engines and leaves the dashboard out (--server-only).
	ServerOnly bool
	// FoldersAccept are the warnings about the folders that are accepted (--accept-folder-warning).
	FoldersAccept []string
	// Lang is the language of what is printed: "es" or "en" (the default).
	Lang string
}

// RunUnattended installs what o says, printing what it does to out, and returns nil when it is done. A failure is an *ExitError: ExitUsage when what was asked
// cannot be done (an unknown feature, a licence not accepted, a backend the card cannot serve), checked before anything is downloaded, and ExitFailed otherwise.
func (s *Server) RunUnattended(ctx context.Context, o UnattendedOptions, out io.Writer) error {
	lang := "en"
	if o.Lang == "es" {
		lang = "es"
	}
	pick := func(t capability.Text) string {
		if lang == "es" && t.ES != "" {
			return t.ES
		}
		return t.EN
	}
	say := func(es, en string) string {
		if lang == "es" {
			return es
		}
		return en
	}
	if strings.TrimSpace(o.Dir) == "" {
		return usageError("the install folder is empty")
	}

	choices := Choices{Mode: ModeNative, Build: o.Build, Dir: o.Dir, Accepted: o.Accepted, ServerOnly: o.ServerOnly, MediaDir: o.MediaDir, FoldersAccept: o.FoldersAccept}
	if o.ShareModels != "" {
		choices.ModelsDir, choices.ModelsDirUse = o.ShareModels, ModelsDirHome
		abs, err := filepath.Abs(o.ShareModels)
		if err != nil {
			return usageError("--share-models: %v", err)
		}
		if err := CheckSharedFolder(abs); err != nil { // one that is not there is a disk that is not mounted, not an empty folder
			return usageError("--share-models: %v", err)
		}
		choices.SharedModels = abs
	} else {
		choices.SharedModels = LinkedModels(choices.Dir)
	}
	want := strings.ToLower(strings.TrimSpace(o.Backend))
	switch want {
	case "", "auto", "cuda", "metal":
	case "cpu":
		choices.Device = "cpu"
	case "vulkan":
		choices.Backend = "vulkan"
	default:
		return usageError("--backend is auto, cuda, vulkan, metal or cpu, not %q", o.Backend)
	}
	m := s.d.Detect(ctx)
	if err := ValidateChoice(m, choices.Device, choices.Backend); err != nil {
		return usageError("%v", err)
	}

	// the plan with nothing chosen lists every feature with its verdict: what "essential" and "all" mean is read from there
	base := s.plan(ctx, choices)
	if (want == "cuda" || want == "metal") && base.Backend != want {
		return usageError("this machine runs its engines on %s, not %s: use --backend auto, or the one it has", base.Backend, want)
	}
	ids, left, err := chooseFeatures(base.Features, o.Features, o.Accepted)
	if err != nil {
		return err
	}
	choices.Features = ids
	p := s.plan(ctx, choices)

	rep, repErr := capability.BuildReport(s.d.Table, m, deviceOf(choices))
	fmt.Fprintln(out, say("Veritmo: instalación desatendida (sin pantallas ni preguntas: tú tranquilo)", "Veritmo: unattended install (no screens, no questions: you relax)"))
	if repErr == nil {
		fmt.Fprintf(out, "%s\n", pick(rep.Tier.Headline))
	}
	fmt.Fprintf(out, say("Carpeta: %s\nMotores en: %s\n", "Folder: %s\nEngines on: %s\n"), p.Dir, p.Backend)
	fmt.Fprintf(out, say("Se instala: %s\n", "Installing: %s\n"), strings.Join(ids, ", "))
	if p.ServerOnly {
		fmt.Fprintln(out, say("Solo el servidor: sin panel de control.", "Server only: no dashboard."))
	}
	for _, f := range left {
		fmt.Fprintf(out, say("No se incluye %s: su licencia pide aceptación explícita (--accept-licence %s)\n", "Not included: %s: its licence asks for an explicit acceptance (--accept-licence %s)\n"), f.ID, strings.Join(licenceIDsOf(f), ","))
	}
	if p.SharedModels != "" {
		models := p.NeededBytes - p.ProgramBytes
		fmt.Fprintf(out, say("Programas: unos %s en la carpeta de instalación (libres: %s)\nModelos: unos %s en %s (libres: %s)\n", "Programs: about %s in the install folder (free: %s)\nModels: about %s in %s (free: %s)\n"),
			humanBytes(p.ProgramBytes), humanBytes(int64(p.FreeBytes)), humanBytes(models), p.SharedModels, humanBytes(int64(p.ModelsFreeBytes)))
	} else {
		fmt.Fprintf(out, say("Ocupa unos %s (libres: %s)\n", "It takes about %s (free: %s)\n"), humanBytes(p.NeededBytes), humanBytes(int64(p.FreeBytes)))
	}

	// refusals, before anything is downloaded: a licence that is not accepted is a usage error, the rest (disk, no release, a card the engines do not cover) a failure
	for _, l := range p.Licences {
		if l.ID != "" && !l.Accepted && !slices.Contains(o.Accepted, l.ID) {
			sayLicence(out, l)
			return usageError(say("%s necesita que aceptes su licencia (%s): añade --accept-licence %s", "%s needs you to accept its licence (%s): add --accept-licence %s"), l.Subject, l.Name, l.ID)
		}
	}
	for _, b := range p.Blockers {
		fmt.Fprintf(out, "  ✗ %s\n", pick(b.Text))
	}
	// "there is no release" says little to someone reading a log over SSH: the reason the manifest could not be read is what they need
	for _, b := range p.Blockers {
		if b.Code == "no-release" {
			if _, _, merr := s.d.Manifest(ctx); merr != nil {
				fmt.Fprintf(out, say("    (el manifiesto de componentes: %v)\n", "    (the components manifest: %v)\n"), merr)
			}
			break
		}
	}
	if !p.Confirmable() {
		code := ExitFailed
		for _, b := range p.Blockers {
			if b.Code == "licence-not-accepted" || b.Code == "bad-device" || b.Code == "bad-backend" {
				code = ExitUsage
			}
		}
		return &ExitError{Code: code, Err: errors.New(say("la instalación no cabe o no está permitida (arriba, por qué): no se ha descargado nada", "the install does not fit or is not allowed (why, above): nothing was downloaded"))}
	}
	for _, w := range p.Warnings {
		fmt.Fprintf(out, "  ! %s\n", pick(w.Text))
	}
	if o.Build {
		fmt.Fprintln(out, say("Programas: se compilan tú; estos son los comandos:", "Programs: you build them; the commands are:"))
		for _, c := range p.Commands {
			fmt.Fprintln(out, "  "+c)
		}
	}

	release, err := claimActive(p.Dir, "", "")
	var other ErrActive
	if errors.As(err, &other) {
		return &ExitError{Code: ExitFailed, Err: other}
	}
	defer release()

	if err := prepareFolders(p); err != nil {
		return usageError("--share-models / --media-dir: %v", err)
	}
	opts := s.d.RunOptions
	if p.LocalModels != nil && p.LocalModels.Error == "" && p.LocalModels.Dir != "" {
		opts.ModelsDir, opts.ModelsDirUse = p.LocalModels.Dir, ModelsDirRead
		if p.LocalModels.Keep {
			opts.ModelsDirUse = ModelsDirKeep
		}
	}
	opts.Progress = newTextProgress(out)
	started := time.Now()
	if err := s.d.Run(ctx, p, opts); err != nil {
		if ctx.Err() != nil {
			return &ExitError{Code: ExitFailed, Err: errors.New(say("interrumpida: lo descargado se queda y volver a ejecutar sigue desde ahí", "interrupted: what was downloaded stays and running it again goes on from there"))}
		}
		return &ExitError{Code: ExitFailed, Err: fmt.Errorf(say("la instalación se detuvo (volver a ejecutarla sigue desde ahí): %w", "the install stopped (running it again goes on from there): %w"), err)}
	}

	if err := recordSharedModels(p); err != nil {
		return &ExitError{Code: ExitFailed, Err: err}
	}
	if err := recordFolderChoice(p); err != nil {
		return &ExitError{Code: ExitFailed, Err: err}
	}
	fmt.Fprintf(out, say("Hecho en %s. Sin un solo clic.\n", "Done in %s. Not a single click.\n"), time.Since(started).Round(time.Second))
	if repErr == nil {
		fmt.Fprintf(out, "%s\n", pick(rep.Tier.Headline))
	}
	fmt.Fprintln(out, say("Instalado:", "Installed:"))
	for _, it := range p.Items {
		fmt.Fprintf(out, "  %s\n", itemKey(it))
	}
	if p.ServerOnly {
		fmt.Fprintf(out, say("API: http://%s (su descripción: /api/openapi.json; página de gestión: /setup/)\n", "API: http://%s (its description: /api/openapi.json; management page: /setup/)\n"), NativeAddress)
	}
	return nil
}

// deviceOf is the device string of the choices, "auto" when none was chosen.
func deviceOf(c Choices) string {
	if c.Device == "" {
		return "auto"
	}
	return c.Device
}

// chooseFeatures turns the --features value into the ids to install. "essential" and "all" are the page's own two buttons, over the verdicts of this machine,
// and leave out what asks for an explicit acceptance of a licence that was not given (they are returned apart, so that it can be said); ids are checked
// against the table, so a typo is a usage error and not an install of nothing, and one that needs a licence that was not accepted is refused later, by name.
func chooseFeatures(features []Feature, spec string, accepted []string) (ids []string, left []Feature, err error) {
	spec = strings.TrimSpace(spec)
	needs := func(f Feature) bool {
		missing := func(id string) bool { return !slices.Contains(accepted, id) }
		return f.NeedsAcceptance && slices.ContainsFunc(licenceIDsOf(f), missing)
	}
	switch strings.ToLower(spec) {
	case "", "essential", "all":
		all := strings.ToLower(spec) == "all"
		for _, f := range features {
			if !f.Preselected || (!all && !f.Essential) {
				continue
			}
			if needs(f) {
				left = append(left, f)
				continue
			}
			ids = append(ids, f.ID)
		}
	default:
		known := map[string]bool{}
		for _, f := range features {
			known[f.ID] = true
		}
		for _, id := range strings.Split(spec, ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			if !known[id] {
				return nil, nil, usageError("--features: %q is not a feature of this version (essential, all, or ids such as pictures.sd15)", id)
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil, usageError("--features: nothing to install: no feature of %q fits this machine", spec)
	}
	return ids, left, nil
}

// licenceIDsOf are the licences a feature asks to be accepted explicitly: those of its models, or the one of the program that is built on the machine
// for it.
func licenceIDsOf(f Feature) []string {
	var ids []string
	for _, l := range f.licences() {
		if l.ID != "" {
			ids = append(ids, l.ID)
		}
	}
	if id := localBuilds[f.ID].NeedsLicence; len(ids) == 0 && id != "" {
		ids = []string{id}
	}
	return ids
}

// newTextProgress prints one line when an item changes phase or step, and one at every tenth of a download: a log that can be read over SSH or in a file.
func newTextProgress(out io.Writer) func(Progress) {
	last := map[string]string{}
	tenth := map[string]int64{}
	return func(pr Progress) {
		key := pr.Phase + "/" + pr.Step + "/" + pr.File
		if pr.Step == StepDownload && pr.Total > 0 {
			t := pr.Done * 10 / pr.Total
			if last[pr.Item] == key && tenth[pr.Item] == t {
				return
			}
			tenth[pr.Item] = t
			fmt.Fprintf(out, "  %s: %s%s %d%% (%s of %s)\n", pr.Item, label(pr), fileSuffix(pr), pr.Done*100/pr.Total, humanBytes(pr.Done), humanBytes(pr.Total))
			last[pr.Item] = key
			return
		}
		if last[pr.Item] == key {
			return
		}
		last[pr.Item] = key
		note := ""
		if pr.Note != "" {
			note = " (" + pr.Note + ")"
		}
		fmt.Fprintf(out, "  %s: %s%s%s\n", pr.Item, label(pr), fileSuffix(pr), note)
	}
}

func label(pr Progress) string {
	if pr.Step != "" {
		return pr.Step
	}
	return pr.Phase
}

func fileSuffix(pr Progress) string {
	if pr.File == "" {
		return ""
	}
	return " " + pr.File
}

// humanBytes writes a size the way a person reads it.
func humanBytes(n int64) string {
	const unit = 1000
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "kMGTPE"[exp])
}

// sayLicence prints what a licence that limits where it applies is accepted with, before saying how to accept it: the licence and its version, where it
// applies, its acceptable-use policy and how to ask the licensor for a licence elsewhere. Whoever passes a model on has to tell the person all of it.
func sayLicence(out io.Writer, l LicenceNote) {
	if l.Territory == "" && l.Policy == "" && l.Request == "" {
		return
	}
	name := l.Name
	if l.Version != "" {
		name += " (" + l.Version + ")"
	}
	fmt.Fprintf(out, "%s: %s\n", name, l.URL)
	for _, s := range []string{l.Summary, l.Territory, l.Policy, l.Request} {
		if s != "" {
			fmt.Fprintf(out, "  %s\n", s)
		}
	}
}
