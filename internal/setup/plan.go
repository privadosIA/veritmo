// Package setup plans and carries out the first install of Veritmo: what the machine can do, what to download for the features the person
// chooses, how much disk it takes, what licences apply, and then the verified download, the unpacking and the configuration (see
// openspec/specs/setup-wizard). Plan is pure: the same inputs give the same plan, and nothing is read or written.
package setup

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"veritmo/internal/capability"
	"veritmo/internal/components"
	"veritmo/internal/music/hyperframes"
	"veritmo/internal/platform/licence"
	"veritmo/internal/platform/machine"
)

// The two ways to install.
const (
	ModeNative = "native"
	ModeDocker = "docker"
)

// Disk thresholds of the plan: a warning above WarnShare of the free space and a refusal above all of it.
const warnShare = 0.9

// Choices are what the person decided.
type Choices struct {
	Mode string // ModeNative or ModeDocker
	// Build says the engines are built by the person (docs/COMPONENTS.md, "Build it yourself"): nothing of them is downloaded and the plan
	// lists the commands.
	Build bool
	// Dir is the install folder.
	Dir string
	// Features are the ids of the rows of the capability table to install.
	Features []string
	// Accepted are the licences the person accepted explicitly (licence.StabilityCommunity).
	Accepted []string
	// Device is where the engines will run: "auto" (empty: the first card with its own backend, or the CPU when there is none), "cpu" or "gpu:<n>", the
	// strings capability.Resolve knows. Backend is the backend preferred on a card when it is not the card's own (Vulkan on an NVIDIA card); empty for the
	// card's own. An engine that cannot serve it falls back, and the plan says so (openspec/specs/setup-backend-choice).
	Device  string
	Backend string
	// ModelsDir is a folder of models the person already has (the files by the names of the catalog): what is in it is not downloaded, it is linked or copied
	// into the install. ModelsDirKeep also keeps in it what is downloaded; without it the folder is only read.
	// ServerOnly installs the server and its engines and leaves the dashboard out: the server of the install does not serve it and the install ends on
	// the management page. An install already made so stays so whatever the request says (the record decides); only adding the dashboard clears it.
	// Seed asks the server to choose what fits of the essential package and answer with that plan (Plan.Seeded says what it chose): the first plan of the page.
	Seed          bool   `json:"seed,omitempty"`
	ServerOnly    bool   `json:"server_only"`
	ModelsDir     string `json:"models_dir"`
	ModelsDirKeep bool   `json:"models_dir_keep"`
	// ModelsDirUse says how ModelsDir is used: "home" (the models of the install live there), "read" (what is there is not downloaded) or "keep" (and what is
	// downloaded stays there). Empty is the older pair: keep when ModelsDirKeep, read otherwise. MediaDir is where what the install makes is kept ("" is
	// inside the install); FoldersAccept are the codes of the warnings about those folders that the person accepted.
	ModelsDirUse  string   `json:"models_dir_use"`
	MediaDir      string   `json:"media_dir"`
	FoldersAccept []string `json:"folders_accept,omitempty"`
	// SharedModels is a folder of this machine, outside the install folder, where the models of the install live (models/ is a link to it: `veritmo setup
	// --unattended --share-models`). It is what makes a light install possible (a container with a small disk): the room for the models is looked for there,
	// and what the install of the programs needs is looked for in the install folder. Only the command line sets it, never a request of the page.
	SharedModels string `json:"-"`
}

// ModelFile is one file of a model of the catalog.
type ModelFile struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// Convert, when set, says the downloaded file is not the one installed (it has to be converted after the download).
	Convert string `json:"convert,omitempty"`
	// Size and SHA256 say what the file must be, when the catalog knows (Size for a model of one file; SHA256 once the catalog carries it). A copy that comes
	// from the local store or from the mirror is accepted only if it matches; otherwise the file is downloaded from its own address.
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// Model is the part of an entry of the model catalog the setup reads: what it is called, how big it is, its licence and where its files come from.
// The program (cmd/) fills it from the catalog: this package does not import the server.
type Model struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	NameEN string `json:"name_en,omitempty"`
	// Kind, VRAMMB and MinRAMGB are what the catalog says the model is and needs: the status of the model on this machine reads them.
	Kind string `json:"kind,omitempty"`
	// Commercial is what the model's licence says about commercial use: yes, conditions, no or unknown (the catalog's `commercial`).
	Commercial    string         `json:"commercial,omitempty"`
	VRAMMB        int            `json:"vram_mb,omitempty"`
	MinRAMGB      int            `json:"min_ram_gb,omitempty"`
	MinRAMAdvised bool           `json:"min_ram_advised,omitempty"`
	SizeBytes     int64          `json:"size_bytes"`
	Licence       *licence.Terms `json:"licence,omitempty"`
	RequiresToken string         `json:"requires_token,omitempty"`
	Files         []ModelFile    `json:"files"`
	// Dest is the folder of the install the files go in, relative to it (models/music, models/video…): the one the server looks in for the kind of the
	// model. Empty is models/, where the image models go.
	Dest string `json:"dest,omitempty"`
}

// modelDest is the folder a model is installed in: its own, or models/.
func modelDest(m Model) string {
	if m.Dest == "" {
		return "models"
	}
	return m.Dest
}

// Inputs are what the plan reads.
type Inputs struct {
	Machine  machine.Machine
	Table    capability.Table
	Manifest components.Manifest
	Catalog  []Model
	// FreeBytes is the free space at Dir (machine.FreeDisk); ModelsFreeBytes the free space of the shared folder of the models, when there is one.
	FreeBytes       uint64
	ModelsFreeBytes uint64
	// DockerFound says Docker was found (and, on Linux with a card, its NVIDIA runtime); only Docker mode reads it.
	DockerFound bool
	// ComponentsDir is the folder of a release archive that carries its programs (Options.ComponentsDir): an archive it has, by the name its address gives it
	// and the size the manifest says, is marked as coming with it and is no download.
	ComponentsDir string
}

// EssentialFeatures are the features of the essential package: a small picture model (SD 1.5), the people detector of the age check (without it every
// uploaded picture or video needs an age model), the smallest video (AnimateDiff v3, which uses the same
// picture model), music (ACE-Step) and the lyrics (Whisper). Downloading everything takes hours; with these Veritmo works and the rest is added later.
var EssentialFeatures = []string{"pictures.sd15", "pictures.age-check", "video.animatediff-v3", "music.acestep", "lyrics.whisper"}

// Feature is one row of the table as the page shows it.
type Feature struct {
	ID      string          `json:"id"`
	Area    string          `json:"area"`
	Title   capability.Text `json:"title"`
	Verdict string          `json:"verdict"`
	Reason  capability.Text `json:"reason"`
	// Preselected: the verdict is a way it runs (yes, tight, experimental), so the page starts with it chosen. Not when it is tight only because of the RAM that
	// the model advises (not a measured minimum): "Everything" and `--features all` leave it out, and the person marks it.
	Preselected bool `json:"preselected"`
	// Essential: one of the few features with which Veritmo works (a small picture model, the smallest video, music and the lyrics), which the page
	// chooses at first and shows apart; the rest is optional and can be added later from the management screen.
	Essential bool `json:"essential"`
	Selected  bool `json:"selected"`
	// Installed marks a feature the install in the folder already has, and New one that fits the machine now and did not at that install (see NewForMachine):
	// the screen to add features shows both, so that the person sees what is there and what the machine can do now. Both are empty for a folder with no install.
	Installed bool `json:"installed,omitempty"`
	New       bool `json:"new,omitempty"`
	// LocalComplete: the folder of models of the person has all of its model: it would not be downloaded.
	LocalComplete bool `json:"local_complete,omitempty"`
	// ModelsPresent: every model of the feature is already in the folder of models in use (whoever put it there), complete by the sizes of the catalog. ModelsBytes is
	// what they weigh. ProgramMissing: the programs it needs are not in this install's record. Together: «models already downloaded, the program is missing», and
	// RemainingBytes is what is really left to download (the programs, and the models that are not there). Only set with ModelsPresent.
	// Commercial is the commercial use of the feature's models, the most restrictive of them (no, then conditions, then unknown, then yes); empty when the
	// catalog says nothing.
	Commercial     string `json:"commercial,omitempty"`
	ModelsPresent  bool   `json:"models_present,omitempty"`
	ModelsBytes    int64  `json:"models_bytes,omitempty"`
	ProgramMissing bool   `json:"program_missing,omitempty"`
	RemainingBytes int64  `json:"remaining_bytes,omitempty"`
	// SizeBytes is what the feature alone takes (its components and its model), 0 when nothing is known.
	SizeBytes int64 `json:"size_bytes"`
	// Backend is the one its engine runs with on the chosen device (empty when the verdict does not depend on one) and Fallback says why it is not the
	// one that was chosen, when that is so.
	Backend  string          `json:"backend,omitempty"`
	Fallback capability.Text `json:"fallback,omitempty"`
	// Licence is the licence of its model when it has conditions; NeedsAcceptance when the person must accept it before the install.
	Licence         *licence.Terms `json:"licence,omitempty"`
	NeedsAcceptance bool           `json:"needs_acceptance,omitempty"`
	// MoreLicences are those of the other models of a feature whose models are not under one licence.
	MoreLicences []licence.Terms `json:"more_licences,omitempty"`
}

// licences are all those of the feature's models, the one of its model first.
func (f Feature) licences() []licence.Terms {
	if f.Licence == nil {
		return f.MoreLicences
	}
	return append([]licence.Terms{*f.Licence}, f.MoreLicences...)
}

// Item is one thing to install.
type Item struct {
	// Kind: archive (a .tar.gz, .zip or .tar.xz to unpack), file (one program), files (a few scripts of other projects, each with its own address and
	// SHA-256, put under Dest: GSAP and the libraries of the HyperFrames blocks), nuget (the packages of libtorch) or model.
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Variant string `json:"variant,omitempty"`
	// Features are the rows that need it.
	Features []string             `json:"features"`
	URL      string               `json:"url,omitempty"`
	SHA256   string               `json:"sha256,omitempty"`
	Packages []components.Package `json:"packages,omitempty"`
	Size     int64                `json:"size"`
	// Dest is the folder, under the install folder, the item goes into (a file: the path of the program).
	Dest string `json:"dest"`
	// Bundled says the file comes with the release archive that carries its programs (by name and size): it takes room on disk and is not downloaded.
	Bundled bool `json:"bundled,omitempty"`
	// Present, for a model: the shared folder of the models has its files, it is not downloaded.
	Present bool `json:"present,omitempty"`
	// Installed says the install in the folder already has it, the same version (the record and the state of the install say so): the run skips it, so it is neither
	// downloaded nor counted in what the plan still needs.
	Installed bool `json:"installed,omitempty"`
	// Origin is the manifest origin: built (the project's), upstream (another project's) or nuget.
	Origin  string `json:"origin,omitempty"`
	Licence string `json:"licence,omitempty"`
	// Files, for a model or a set of files: its files and where each comes from (Name is the path under Dest).
	Files []ModelFile `json:"files,omitempty"`
	// Entry is the catalog entry of a model.
	NeedsToken string `json:"needs_token,omitempty"`
	// Title is what the person reads for the item instead of its id (the server fills it in for the page).
	Title *capability.Text `json:"title,omitempty"`
}

// LocalBuild is something that is built on the machine instead of downloaded.
type LocalBuild struct {
	Feature      string `json:"feature"`
	Command      string `json:"command"`
	NeedsLicence string `json:"needs_licence,omitempty"`
}

// LicenceNote is a licence with conditions the person sees before confirming.
type LicenceNote struct {
	Subject string `json:"subject"`
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	Summary string `json:"summary,omitempty"`
	// ID is set where an explicit acceptance is required.
	ID       string   `json:"id,omitempty"`
	Accepted bool     `json:"accepted,omitempty"`
	Features []string `json:"features,omitempty"`
	// Version, Territory, Policy, PolicyURL and Request are the rest of what a licence that limits where it applies is accepted with (licence.Terms): the person
	// sees them with it, because whoever passes the model on has to tell them.
	Version   string `json:"version,omitempty"`
	Territory string `json:"territory,omitempty"`
	Policy    string `json:"policy,omitempty"`
	PolicyURL string `json:"policy_url,omitempty"`
	Request   string `json:"request,omitempty"`
	// SummaryES, TerritoryES, PolicyES and RequestES are the same four in Spanish, for the licences that have them (licence/es.go): the page reads these when it is in
	// Spanish and falls back to the English ones above for what is empty.
	SummaryES   string `json:"summary_es,omitempty"`
	TerritoryES string `json:"territory_es,omitempty"`
	PolicyES    string `json:"policy_es,omitempty"`
	RequestES   string `json:"request_es,omitempty"`
}

// Problem is something the plan found: a Blocker stops the install, a Warning does not.
type Problem struct {
	Code string          `json:"code"`
	Text capability.Text `json:"text"`
	// Missing is, for no-disk, how many bytes are short.
	Missing uint64 `json:"missing,omitempty"`
}

// Plan is what the install would do.
type Plan struct {
	// Seeded is what the server chose for a request with Seed.
	Seeded  []string `json:"seeded,omitempty"`
	Mode    string   `json:"mode"`
	Build   bool     `json:"build"`
	Dir     string   `json:"dir"`
	System  string   `json:"system"`
	Arch    string   `json:"arch"`
	Backend string   `json:"backend"`
	// Device is the device the plan is for ("auto", "cpu" or "gpu:<n>"); Prefer is the backend that was preferred on its card when it is not the card's
	// own (Vulkan on an NVIDIA card), empty otherwise.
	Device string `json:"device"`
	Prefer string `json:"prefer,omitempty"`
	// ServerOnly is the choice of the same name (see Choices).
	ServerOnly bool `json:"server_only,omitempty"`
	// DeviceLocked says the device is the one the folder was made for and cannot be changed (engines are installed): the page shows it, not a choice.
	DeviceLocked bool `json:"device_locked,omitempty"`
	// LocalModels is what the folder of models the person chose holds (nil when none was chosen); LocalBytes is what the install would not download
	// because of it (the models of the plan that the folder has whole).
	LocalModels *LocalFolder `json:"local_models,omitempty"`
	LocalBytes  int64        `json:"local_bytes,omitempty"`
	// Features is every row of the table, with its verdict and whether it is chosen.
	Features    []Feature    `json:"features"`
	Items       []Item       `json:"items"`
	LocalBuilds []LocalBuild `json:"local_builds,omitempty"`
	// Commands are what the person runs by hand (Build yourself): the build commands of the engines.
	Commands []string `json:"commands,omitempty"`
	// CommandsNote says where to run them (the terminal of this system) and what to know about them.
	CommandsNote capability.Text `json:"commands_note,omitempty"`
	Licences     []LicenceNote   `json:"licences,omitempty"`
	// ProgramBytes is the size of the programs and libraries of the plan (the items that are not models), the sum of what the list shows; ProgramDownloadBytes
	// leaves out what comes with the release archive; ProgramUnknown names the ones whose size is not known, which the sums do not hold.
	ProgramBytes         int64    `json:"program_bytes"`
	ProgramDownloadBytes int64    `json:"program_download_bytes"`
	ProgramUnknown       []string `json:"program_unknown,omitempty"`
	// DeviceWeights is what each option of the choice of device would weigh in programs for these features (the server fills it).
	DeviceWeights []DeviceWeight `json:"device_weights,omitempty"`
	programsNew   int64          // ProgramBytes less what is installed already
	// DownloadBytes is what the run downloads: the items that are not installed, not already in the shared folder and not inside the archive of the release, less
	// what the folder of models the person chose already has. The time of the install is measured with it, not with what the items take on disk (NeededBytes).
	DownloadBytes int64 `json:"download_bytes"`
	// NeededBytes is the disk the items still need (what is installed already takes its room and is not counted); UnknownSizes names the ones whose size is not known, counted as zero.
	NeededBytes int64 `json:"needed_bytes"`
	// InstallBytes is what goes in the install folder: all of NeededBytes, or only the programs when the models go to a shared folder (a container with a
	// small disk and the models on a NAS). It is what the page measures against the free space of the install folder.
	InstallBytes int64  `json:"install_bytes"`
	FreeBytes    uint64 `json:"free_bytes"`
	// SharedModels is the folder the models go to when it is not the install folder, and ModelsFreeBytes what is free there.
	SharedModels    string `json:"shared_models,omitempty"`
	ModelsFreeBytes uint64 `json:"models_free_bytes,omitempty"`
	// MediaDir is where what the install makes goes when it is not the install folder, MediaFreeBytes what is free there, SameDisk says the two folders
	// chosen are on one disk (the room is then the sum of what both need), and FolderChecks the verdict of the checks on each.
	MediaDir       string        `json:"media_dir,omitempty"`
	MediaFreeBytes uint64        `json:"media_free_bytes,omitempty"`
	SameDisk       bool          `json:"same_disk,omitempty"`
	FolderChecks   *FolderChecks `json:"folder_checks,omitempty"`
	UnknownSizes   []string      `json:"unknown_sizes,omitempty"`
	Warnings       []Problem     `json:"warnings,omitempty"`
	Blockers       []Problem     `json:"blockers,omitempty"`
}

// Confirmable says nothing stops the install.
func (p Plan) Confirmable() bool { return len(p.Blockers) == 0 }

// SystemArch names the system and architecture of a machine as the manifest does.
func SystemArch(m machine.Machine) (system, arch string) {
	system = m.OS
	if system == "darwin" {
		system = "macos"
	}
	arch = "x64"
	if m.Arch == "arm64" {
		arch = "arm64"
	}
	return
}

// VerdictsFor is the verdict of every row of the table for a machine and a choice of device, as the install says it: the same for the plan (what is offered
// and what is installed) and for the management screen (what is new for the machine). A row that is a no only for the RAM of a model whose RAM is advised, not
// measured (catalog `min_ram_advised`), is a tight, as the status of the model says (SoftenAdvisedRAM). The install has no other way to evaluate the table.
func VerdictsFor(table capability.Table, m machine.Machine, c capability.Choice, catalog []Model) []capability.Verdict {
	adviseRAM := map[string]bool{}
	for _, e := range catalog {
		adviseRAM[e.ID] = e.MinRAMAdvised
	}
	out := capability.EvaluateFor(table, m, c)
	for i, v := range out {
		if r := capability.RowByID(table, v.ID); r != nil && adviseRAM[r.Model] {
			out[i] = capability.SoftenAdvisedRAM(table, m, c, v)
		}
	}
	return out
}

// NewPlan works out what installing the chosen features takes.
func NewPlan(in Inputs, c Choices) Plan {
	sys, arch := SystemArch(in.Machine)
	device := c.Device
	if device == "" {
		device = "auto"
	}
	var problems []Problem
	gpu, err := capability.Resolve(in.Machine, device)
	if err != nil {
		problems = append(problems, Problem{Code: "bad-device", Text: capability.Text{
			ES: fmt.Sprintf("Ese dispositivo no existe en esta máquina: tiene %s.", cardCount(in.Machine, "es")),
			EN: fmt.Sprintf("That device does not exist on this machine: it has %s.", cardCount(in.Machine, "en"))}})
		device, gpu = "auto", nil
		if len(in.Machine.GPUs) > 0 {
			gpu = &in.Machine.GPUs[0]
		}
	}
	prefer := c.Backend
	if prefer != "" && !canServe(in.Machine, gpu, prefer) {
		problems = append(problems, Problem{Code: "bad-backend", Text: capability.Text{
			ES: "Esa tarjeta no puede usar ese backend.", EN: "That card cannot use that backend."}})
		prefer = ""
	}
	if gpu != nil && prefer == gpu.Backend {
		prefer = "" // the card's own backend is not a preference: it is automatic
	}
	backend := capability.CPU
	switch {
	case prefer != "":
		backend = prefer
	case gpu != nil && gpu.Backend != "":
		backend = gpu.Backend
	}
	p := Plan{Mode: c.Mode, Build: c.Build, Dir: c.Dir, System: sys, Arch: arch, Backend: backend, Device: device, Prefer: prefer, ServerOnly: c.ServerOnly, FreeBytes: in.FreeBytes, SharedModels: c.SharedModels, ModelsFreeBytes: in.ModelsFreeBytes, Blockers: problems}
	if p.Mode == "" {
		p.Mode = ModeNative
	}

	verdicts := map[string]capability.Verdict{}
	for _, v := range VerdictsFor(in.Table, in.Machine, capability.Choice{GPU: gpu, Prefer: prefer}, in.Catalog) {
		verdicts[v.ID] = v
	}
	rows := map[string]capability.Row{}
	for _, r := range in.Table {
		rows[r.ID] = r
	}
	smallerModel := smallMusicPackage(verdicts, gpu, backend)
	catalog := map[string]Model{}
	for _, e := range in.Catalog {
		catalog[e.ID] = e
	}
	chosen := map[string]bool{}
	for _, id := range c.Features {
		chosen[id] = true
		if _, ok := rows[id]; !ok {
			p.Blockers = append(p.Blockers, Problem{Code: "unknown-feature", Text: capability.Text{
				ES: "No conozco la función «" + id + "».", EN: "Unknown feature \"" + id + "\"."}})
		}
	}
	accepted := func(id string) bool { return slices.Contains(c.Accepted, id) }
	blockedLicence := map[string]bool{} // the licences of models already named as a blocker

	items := map[string]*Item{}
	var order []string
	add := func(key string, it Item, feature string) *Item {
		if have, ok := items[key]; ok {
			if !slices.Contains(have.Features, feature) {
				have.Features = append(have.Features, feature)
			}
			return have
		}
		it.Features = []string{feature}
		items[key] = &it
		order = append(order, key)
		return items[key]
	}
	// The programs come as archives only in a native install of ready-made programs: building them makes them in place, and in Docker mode they are
	// inside the images, so neither asks for an archive (that a release may not have for this system).
	fromArchives := p.Mode != ModeDocker && !c.Build
	missingArchive := map[string]bool{}
	archChecked := false // the card is checked against the CUDA archives once, whichever engine is the first
	pick := func(id, feature string) {
		want := variantOf(id, featureBackend(verdicts[feature], backend))
		e, ok := pickEntry(in.Manifest, id, sys, arch, want)
		if !ok && addOns[id] {
			// a release older than this program does not have it: the feature installs without it (Environment says what is missing), and the person is told
			if !missingArchive[id] {
				missingArchive[id] = true
				p.Warnings = append(p.Warnings, Problem{Code: "no-add-on", Text: capability.Text{
					ES: fmt.Sprintf("La versión de los componentes que usa esta instalación no trae «%s»: se instala el resto de la función sin él.", id),
					EN: fmt.Sprintf("The components release this install uses has no \"%s\": the rest of the feature is installed without it.", id)}})
			}
			return
		}
		if !ok {
			if !missingArchive[id] {
				missingArchive[id] = true
				p.Blockers = append(p.Blockers, Problem{Code: "no-archive", Text: capability.Text{
					ES: fmt.Sprintf("No hay archivo de «%s» para %s %s (%s).", id, sys, arch, want),
					EN: fmt.Sprintf("There is no archive of \"%s\" for %s %s (%s).", id, sys, arch, want)}})
			}
			return
		}
		if fromArchives && e.Origin == components.OriginBuilt && e.Variant == "cuda" && !archChecked {
			archChecked = true
			p.checkCardArchitectures(in.Machine, gpu, device, e)
		}
		it := itemOf(e)
		add(e.Key(), it, feature)
	}

	var totalUnknown []string
	for _, r := range in.Table {
		v := verdicts[r.ID]
		f := Feature{ID: r.ID, Area: r.Area, Title: r.Title, Verdict: v.Verdict, Reason: v.Reason, Backend: v.Backend, Fallback: v.Fallback,
			Preselected: !v.AdvisedRAM && (v.Verdict == capability.Yes || v.Verdict == capability.Tight || v.Verdict == capability.Experimental || v.Verdict == capability.YesSlow || v.Verdict == capability.TightSlow), Essential: slices.Contains(EssentialFeatures, r.ID), Selected: chosen[r.ID]}
		modelID := r.Model
		if alt, ok := smallerModel[r.ID]; ok {
			modelID = alt
		}
		var models []Model // the model of the row and the ones that go with it
		for _, id := range append([]string{modelID}, r.Also...) {
			if m, ok := catalog[id]; ok && id != "" {
				models = append(models, m)
			}
		}
		f.markWhatIsThere(c, in, r.ID, models, verdicts[r.ID], backend, sys, arch)
		for _, m := range models {
			f.SizeBytes += m.SizeBytes
			f.Commercial = moreRestrictive(f.Commercial, m.Commercial)
			if m.Licence == nil {
				continue
			}
			l := *m.Licence
			if f.Licence == nil {
				f.Licence = &l
			} else {
				f.MoreLicences = append(f.MoreLicences, l)
			}
			f.NeedsAcceptance = f.NeedsAcceptance || l.ID != ""
		}
		if lb, ok := localBuilds[r.ID]; ok && lb.NeedsLicence != "" {
			f.NeedsAcceptance = true
		}
		if chosen[r.ID] {
			if fromArchives {
				for _, comp := range featureComponents[r.ID] {
					pick(comp, r.ID)
				}
			}
			for _, m := range models {
				it := Item{Kind: "model", ID: m.ID, Size: m.SizeBytes, Dest: modelDest(m), Files: m.Files, NeedsToken: m.RequiresToken}
				if m.Licence != nil {
					it.Licence = m.Licence.Name
				}
				add("model/"+m.ID, it, r.ID)
				if m.Licence != nil && m.Licence.ID != "" && !accepted(m.Licence.ID) && !blockedLicence[m.Licence.ID] {
					blockedLicence[m.Licence.ID] = true
					p.Blockers = append(p.Blockers, Problem{Code: "licence-not-accepted", Text: capability.Text{
						ES: m.Licence.Name + " solo se instala si la aceptas (" + m.Licence.ID + ").",
						EN: m.Licence.Name + " is installed only if you accept it (" + m.Licence.ID + ")."}})
				}
				if m.SizeBytes <= 0 {
					totalUnknown = append(totalUnknown, m.ID)
				}
			}
			if lb, ok := localBuilds[r.ID]; ok {
				if !slices.ContainsFunc(p.LocalBuilds, func(b LocalBuild) bool { return b.Command == lb.Command }) {
					p.LocalBuilds = append(p.LocalBuilds, lb)
				}
				if lb.NeedsLicence != "" && !accepted(lb.NeedsLicence) {
					p.Blockers = append(p.Blockers, Problem{Code: "licence-not-accepted", Text: capability.Text{
						ES: "Stable Fast 3D solo se instala si aceptas su licencia (" + lb.NeedsLicence + ").",
						EN: "Stable Fast 3D is installed only if you accept its licence (" + lb.NeedsLicence + ")."}})
				}
			}
		}
		p.Features = append(p.Features, f)
	}
	if fromArchives {
		for _, comp := range baseComponents {
			if e, ok := pickEntry(in.Manifest, comp, sys, arch, "cpu"); ok {
				add(e.Key(), itemOf(e), "base")
			}
		}
	}

	var recorded Record
	var hasRecord bool
	var installState state
	if strings.TrimSpace(c.Dir) != "" {
		recorded, hasRecord = LoadRecord(c.Dir)
		installState = loadState(c.Dir)
	}
	var programsNew int64 // the programs that are not installed yet: what goes in the install folder when the models go elsewhere
	for _, k := range order {
		it := *items[k]
		it.Bundled = it.Kind != "model" && bundledIn(in.ComponentsDir, it)
		it.Present = it.Kind == "model" && c.SharedModels != "" && presentIn(c.SharedModels, it.Dest, it.Files)
		if have, ok := installState.Items[itemKey(it)]; ok && hasRecord && have.Fingerprint == fingerprint(it) {
			_, it.Installed = recorded.Items[itemKey(it)]
		}
		p.Items = append(p.Items, it)
		if it.Present || it.Installed { // already in the shared folder, or already installed: it takes no more room and is not downloaded
		} else if it.Size > 0 {
			p.NeededBytes += it.Size
			if !it.Bundled {
				p.DownloadBytes += it.Size
			}
		} else if it.Kind != "model" {
			totalUnknown = append(totalUnknown, it.ID)
		}
		if it.Kind != "model" {
			switch {
			case it.Size <= 0:
				p.ProgramUnknown = append(p.ProgramUnknown, it.ID)
			default:
				p.ProgramBytes += it.Size
				if !it.Installed {
					programsNew += it.Size
					if !it.Bundled {
						p.ProgramDownloadBytes += it.Size
					}
				}
			}
		}
	}
	p.programsNew = programsNew
	sort.Strings(p.ProgramUnknown)
	p.ProgramUnknown = slices.Compact(p.ProgramUnknown)
	sort.Strings(totalUnknown)
	p.UnknownSizes = slices.Compact(totalUnknown)

	// the folder of models of the person: what it has, what the install would not download because of it
	if strings.TrimSpace(c.ModelsDir) != "" {
		scan := ScanModelsFolder(c.ModelsDir, c.Dir, in.Catalog)
		scan.Keep = c.ModelsDirKeep
		p.LocalModels = &scan
		if scan.Error == "" {
			for i := range p.Features {
				if lm, ok := scan.Local(rows[p.Features[i].ID].Model); ok && lm.Complete {
					p.Features[i].LocalComplete = true
				}
			}
			for _, it := range p.Items {
				if it.Kind != "model" {
					continue
				}
				if lm, ok := scan.Local(it.ID); ok && lm.Complete {
					p.LocalBytes += lm.bytes()
				}
			}
		}
	}

	if c.Build {
		p.Commands = buildCommands(c.Features, rows, verdicts, sys, backend)
		p.CommandsNote = commandsNote(sys, backend)
	}
	p.Licences = licenceNotes(p, rows, catalog, c.Accepted)
	p.DownloadBytes = max(0, p.DownloadBytes-p.LocalBytes)
	disk(&p)
	if p.Mode == ModeDocker && !in.DockerFound {
		p.Blockers = append(p.Blockers, Problem{Code: "no-docker", Text: capability.Text{
			ES: "Docker no responde: si ya lo tienes, arranca su motor (OrbStack, Docker Desktop) y recarga la página. En Linux con tarjeta NVIDIA hace falta también su runtime.",
			EN: "Docker does not answer: if you have it, start its engine (OrbStack, Docker Desktop) and reload the page. On Linux with an NVIDIA card its runtime is needed too."}})
	}
	if p.Mode == ModeDocker && sys == "macos" {
		p.Blockers = append(p.Blockers, Problem{Code: "docker-mac", Text: capability.Text{
			ES: "En Mac, Docker no puede usar la GPU de Apple: todo iría solo con CPU y los servicios de música y 3D no arrancarían. Usa la instalación nativa, que sí usa Metal.",
			EN: "On a Mac, Docker cannot use the Apple GPU: everything would run on the CPU only and the music and 3D services would not start. Use the native install, which does use Metal."}})
	}
	return p
}

// pickEntry finds the entry of a component for the system: the variant asked for, else one that serves that backend, else the CPU one.
func pickEntry(m components.Manifest, id, sys, arch, variant string) (components.Entry, bool) {
	var fallback *components.Entry
	for i, e := range m.Components {
		if e.ID != id || e.System != sys || e.Arch != arch {
			continue
		}
		if e.Variant == variant || slices.Contains(e.ServedBackends(), variant) {
			return e, true
		}
		if e.Variant == "cpu" || e.Variant == components.VariantManaged {
			fallback = &m.Components[i]
		}
	}
	if fallback != nil && variant != "vulkan" { // a card's Vulkan tools do not fall back to the CPU: there is no CPU version of them
		return *fallback, true
	}
	return components.Entry{}, false
}

// itemOf turns an entry of the manifest into what the install does with it.
func itemOf(e components.Entry) Item {
	it := Item{ID: e.ID, Variant: e.Variant, URL: e.URL, SHA256: e.SHA256, Size: e.Size, Origin: e.Origin, Licence: e.Licence.SPDX, Dest: destOf(e)}
	switch {
	case e.Origin == components.OriginNuGet:
		it.Kind, it.Packages = "nuget", e.Packages
		for _, pk := range e.Packages {
			it.Size += pk.Size
		}
	case len(e.Files) > 0 || e.List != "":
		it.Kind, it.Files = "files", pinnedFilesOf(e)
		if it.Size <= 0 {
			for _, f := range it.Files {
				it.Size += f.Size
			}
		}
	case path.Ext(e.URL) == "" || e.ID == "yt-dlp":
		it.Kind = "file"
	default:
		it.Kind = "archive"
	}
	return it
}

// pinnedFilesOf are the files of an entry that is a set of them: its own, or the ones of the list the program carries. Each is where the owner publishes it, with
// the SHA-256 it is pinned to; Name is where it goes under the folder of the item.
func pinnedFilesOf(e components.Entry) []ModelFile {
	var out []ModelFile
	for _, f := range e.Files {
		out = append(out, ModelFile{Name: f.Path, URL: f.URL, SHA256: f.SHA256, Size: f.Size})
	}
	if e.List == components.ListHyperframesLibs {
		for _, l := range hyperframes.Manifest() {
			if rel, ok := hyperframes.File("", l.URL); ok {
				out = append(out, ModelFile{Name: filepath.ToSlash(rel), URL: l.Source, SHA256: l.SHA256})
			}
		}
	}
	return out
}

// destOf is where the files of a component go, under the install folder (the layout the server looks in: bin/, bin/services/<id>).
func destOf(e components.Entry) string {
	switch {
	case services[e.ID]:
		return "bin/services/" + e.ID
	case e.ID == "libtorch":
		return "bin/services" // each service it serves gets a copy: see Run
	case e.ID == "piper", e.ID == "yt-dlp", e.ID == "ffmpeg", e.ID == "ffprobe", e.ID == "sd", e.ID == "acestep", e.ID == "audiocpp", e.ID == "whisper-cli", e.ID == "demucs", e.ID == "kimodo":
		return "bin"
	case e.ID == "chrome":
		return "bin/chrome-for-testing"
	case e.ID == "realesrgan", e.ID == "rife", e.ID == "blender":
		return "bin/" + e.ID
	case e.ID == "gsap", e.ID == "hyperframes-libs":
		return "third_party/" + e.ID // where the server reads them (musicmotion.GSAPFile, hyperframes.LibsDir), from the install folder
	}
	return "bin/" + e.ID
}

// disk fills the disk checks of the plan. With the models in a shared folder, the programs are measured against the install folder and the models against that
// folder: a light install (a container with a small disk) fits whatever the size of the models, if the shared folder has room for them.
func disk(p *Plan) {
	p.InstallBytes = p.NeededBytes
	if p.NeededBytes <= 0 {
		return
	}
	if p.SharedModels == "" {
		fits(p, uint64(p.NeededBytes), p.FreeBytes, capability.Text{})
		return
	}
	programs := min(max(p.programsNew, 0), p.NeededBytes)
	p.InstallBytes = programs
	fits(p, uint64(programs), p.FreeBytes, capability.Text{ES: " (en la carpeta de instalación)", EN: " (in the install folder)"})
	fits(p, uint64(p.NeededBytes-programs), p.ModelsFreeBytes, capability.Text{ES: " (en la carpeta compartida de los modelos)", EN: " (in the shared folder of the models)"})
}

// fits says whether need bytes go in free, as a blocker (they do not) or a warning (they take nearly all of it); where says which disk, when there are two.
func fits(p *Plan, need, free uint64, where capability.Text) {
	if need == 0 {
		return
	}
	switch {
	case need > free:
		p.Blockers = append(p.Blockers, Problem{Code: "no-disk", Missing: need - free, Text: capability.Text{
			ES: fmt.Sprintf("No cabe: faltan %s de disco%s.", human(need-free), where.ES),
			EN: fmt.Sprintf("It does not fit: %s of disk are missing%s.", human(need-free), where.EN)}})
	case float64(need) > warnShare*float64(free):
		p.Warnings = append(p.Warnings, Problem{Code: "disk-nearly-full", Text: capability.Text{
			ES: fmt.Sprintf("Ocupará %s de los %s libres%s: casi todo el disco.", human(need), human(free), where.ES),
			EN: fmt.Sprintf("It takes %s of the %s free%s: nearly all the disk.", human(need), human(free), where.EN)}})
	}
}

func human(b uint64) string {
	const gb = 1 << 30
	if b >= gb {
		return fmt.Sprintf("%.1f GB", float64(b)/gb)
	}
	return fmt.Sprintf("%d MB", b>>20)
}

// buildCommands are the commands of docs/COMPONENTS.md, "Build it yourself", for the engines of the features chosen, adapted to this system and its
// backend: the scripts build for CUDA when BACKEND is not set, so it is always written; on Windows the Vulkan builds go through scripts/with-msvc.sh, which
// loads the environment of the Visual Studio C++ tools (Git Bash alone cannot configure them).
func buildCommands(features []string, rows map[string]capability.Row, verdicts map[string]capability.Verdict, system, backend string) []string {
	engines := map[string]string{} // the engine, and the backend it runs with: the one of the first chosen feature that uses it
	for _, f := range features {
		if r, ok := rows[f]; ok {
			if _, seen := engines[r.Engine]; !seen {
				engines[r.Engine] = featureBackend(verdicts[f], backend)
			}
		}
	}
	// the ggml engines take their backend from the variable; Whisper, demucs and the services do not
	ggml := func(engine, script string) string {
		b := engines[engine]
		cmd := "BACKEND=" + b + " bash "
		if system == "windows" && b == capability.Vulkan {
			cmd += "scripts/with-msvc.sh bash "
		}
		return cmd + script
	}
	var out []string
	for _, c := range []struct{ engine, cmd string }{
		{"sd", ggml("sd", "scripts/build-sd.sh")},
		{"acestep", ggml("acestep", "scripts/build-acestep.sh")},
		{"audiocpp", ggml("audiocpp", "scripts/build-audiocpp.sh")},
		{"whisper", "bash scripts/get-whisper.sh --build"},
		{"demucs", "bash scripts/get-demucs.sh --build"},
		{"kimodo", ggml("kimodo", "scripts/build-kimodo.sh")},
		{"dotnet-torch", "bash scripts/get-services.sh"},
		{"dotnet-onnx", "bash scripts/get-services.sh --only videovision"},
	} {
		if _, ok := engines[c.engine]; ok {
			out = append(out, c.cmd)
		}
	}
	return out
}

// featureBackend is the backend a feature runs with: the one its verdict found, or the plan's when the verdict does not depend on one.
func featureBackend(v capability.Verdict, planBackend string) string {
	if v.Backend != "" {
		return v.Backend
	}
	return planBackend
}

// canServe says whether a backend can be chosen on a card: its own, or Vulkan on a card that is not Apple's when the machine has a Vulkan loader.
// With no card (the CPU) there is nothing to choose.
func canServe(m machine.Machine, gpu *machine.GPU, backend string) bool {
	if gpu == nil {
		return false
	}
	return backend == gpu.Backend || (backend == capability.Vulkan && gpu.Vendor != machine.VendorApple && m.Vulkan)
}

// cardCount says how many graphic cards a machine has, for the message of a device that is not there.
func cardCount(m machine.Machine, lang string) string {
	n := len(m.GPUs)
	if lang == "es" {
		switch n {
		case 0:
			return "ninguna tarjeta gráfica"
		case 1:
			return "una tarjeta gráfica"
		}
		return fmt.Sprintf("%d tarjetas gráficas", n)
	}
	switch n {
	case 0:
		return "no graphic card"
	case 1:
		return "one graphic card"
	}
	return fmt.Sprintf("%d graphic cards", n)
}

// commandsNote tells where the commands are run on each system.
func commandsNote(system, backend string) capability.Text {
	var t capability.Text
	switch system {
	case "windows":
		t = capability.Text{
			ES: "En Windows se ejecutan en Git Bash (viene con Git para Windows), no en PowerShell ni en cmd: ábrelo en la carpeta donde descomprimiste Veritmo.",
			EN: "On Windows they are run in Git Bash (it comes with Git for Windows), not in PowerShell or cmd: open it in the folder where you unpacked Veritmo."}
		if backend == capability.Vulkan {
			t.ES += " Con Vulkan el comando pasa por scripts/with-msvc.sh, que carga el entorno de las herramientas de C++ de Visual Studio."
			t.EN += " With Vulkan the command goes through scripts/with-msvc.sh, which loads the environment of the Visual Studio C++ tools."
		}
	default:
		t = capability.Text{
			ES: "Se ejecutan en una terminal, en la carpeta donde descomprimiste Veritmo.",
			EN: "They are run in a terminal, in the folder where you unpacked Veritmo."}
	}
	if backend == capability.CUDA {
		t.ES += " Se compila para la tarjeta de este equipo; para otras, pon CUDA_ARCHS delante (por ejemplo CUDA_ARCHS='86;89')."
		t.EN += " It is built for the card of this machine; for others, put CUDA_ARCHS in front (for example CUDA_ARCHS='86;89')."
	}
	return t
}

// licenceNotes are the licences with conditions of what is chosen: the models whose licence is not plainly permissive and the components whose
// licence is a terms-of-service rather than an open one.
func licenceNotes(p Plan, rows map[string]capability.Row, catalog map[string]Model, accepted []string) []LicenceNote {
	var out []LicenceNote
	seen := map[string]int{}
	for _, f := range p.Features {
		if !f.Selected {
			continue
		}
		for _, l := range f.licences() {
			key := l.Name
			if i, ok := seen[key]; ok {
				out[i].Features = append(out[i].Features, f.ID)
				continue
			}
			seen[key] = len(out)
			n := NoteOfLicence(l)
			n.Subject, n.Accepted, n.Features = modelName(rows[f.ID], catalog), l.ID != "" && slices.Contains(accepted, l.ID), []string{f.ID}
			out = append(out, n)
		}
		if lb, ok := localBuilds[f.ID]; ok && lb.NeedsLicence != "" {
			key := "local/" + lb.NeedsLicence
			if _, ok := seen[key]; !ok {
				seen[key] = len(out)
				out = append(out, LicenceNote{Subject: "Stable Fast 3D", Name: "Stability AI Community License", ID: lb.NeedsLicence,
					URL: "https://stability.ai/community-license-agreement", Accepted: slices.Contains(accepted, lb.NeedsLicence), Features: []string{f.ID}})
			}
		}
	}
	for _, it := range p.Items {
		if it.Origin == components.OriginUpstream && it.ID == "chrome" {
			out = append(out, LicenceNote{Subject: "Chrome for Testing", Name: "Chrome for Testing Terms", URL: "https://www.google.com/chrome/terms/", Features: it.Features})
		}
		if it.Origin == components.OriginUpstream && it.ID == "gsap" {
			out = append(out, LicenceNote{Subject: "GSAP", Name: "GSAP Standard \"No Charge\" License", URL: "https://gsap.com/standard-license", Features: it.Features})
		}
	}
	return out
}

// smallMusicPackages are the packages of ACE-Step for cards that do not have the memory of the full one (the table's row), from the biggest to the
// smallest, with the video memory the card must offer for each: the 8 GB package peaks at 5488 MB (catalog, measured on a 10-second song) and
// is offered from 7168 MB, with room for a longer song; the figure of the 6 GB one is not measured.
var smallMusicPackages = []struct {
	model  string
	needMB int
	gb     string
}{{"music-acestep-8gb", 7168, "8"}, {"music-acestep-6gb", 5120, "6"}}

// smallMusicPackage gives, for a card the full ACE-Step does not fit, the smaller package that does: the verdict of the row becomes a "tight" that says so
// (it is changed in verdicts) and the model to install is the package's. The map is feature -> model of the catalog; empty when the card has the memory for
// the full one (or the verdict is not a no for memory), so nothing else changes. The server picks the same package at run time (config.AdoptMusicSetForCard).
func smallMusicPackage(verdicts map[string]capability.Verdict, gpu *machine.GPU, backend string) map[string]string {
	out := map[string]string{}
	v, ok := verdicts["music.acestep"]
	if !ok || v.Verdict != capability.No || gpu == nil || gpu.VRAMMB == nil || gpu.Unified {
		return out
	}
	usable := *gpu.VRAMMB - 400 // what the verdicts leave for the desktop
	for _, pkg := range smallMusicPackages {
		if pkg.needMB > usable {
			continue
		}
		v.Verdict, v.Backend = capability.Tight, backend
		v.Reason = capability.Text{
			ES: fmt.Sprintf("el paquete completo no cabe, pero el de %s GB sí (necesita %d MB de memoria de vídeo y la tarjeta ofrece %d MB); no se ha medido", pkg.gb, pkg.needMB, usable),
			EN: fmt.Sprintf("the full package does not fit, but the %s GB one does (it needs %d MB of video memory and the card offers %d MB); it has not been measured", pkg.gb, pkg.needMB, usable)}
		verdicts["music.acestep"] = v
		out["music.acestep"] = pkg.model
		break
	}
	return out
}

func modelName(r capability.Row, catalog map[string]Model) string {
	if m, ok := catalog[r.Model]; ok {
		return m.Name
	}
	return r.Title.EN
}

// bundledIn says whether the folder of a release archive that carries its programs has the file of an item, under the name its address gives it and with
// the size the manifest says (the test the install itself starts with: it still checks the SHA-256 before using it).
func bundledIn(dir string, it Item) bool {
	if dir == "" || it.URL == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, path.Base(it.URL)))
	return err == nil && st.Mode().IsRegular() && (it.Size <= 0 || st.Size() == it.Size)
}

// DeviceWeight is what one option of the choice of device would weigh in programs and libraries for the features chosen.
type DeviceWeight struct {
	ID string `json:"id"`
	// ProgramBytes is the size of its programs; DownloadBytes leaves out what comes with the release archive; Unknown names the ones with no size.
	ProgramBytes  int64    `json:"program_bytes"`
	DownloadBytes int64    `json:"download_bytes"`
	Unknown       []string `json:"unknown,omitempty"`
}

// DeviceWeights makes the plan of each option of the choice of device for the same features and keeps what its programs weigh, so that the page can
// show the difference between the CUDA archives and the CPU ones before the person chooses. A plan is pure and small: no second table of sizes.
func DeviceWeights(in Inputs, c Choices) []DeviceWeight {
	var out []DeviceWeight
	for _, o := range DeviceOptions(in.Machine) {
		q := NewPlan(in, Choices{Mode: c.Mode, Features: c.Features, Device: o.Device, Backend: o.Backend})
		out = append(out, DeviceWeight{ID: o.ID, ProgramBytes: q.ProgramBytes, DownloadBytes: q.ProgramDownloadBytes, Unknown: q.ProgramUnknown})
	}
	return out
}

// checkCardArchitectures puts in the plan what the CUDA archive e, built for some architectures, means for the cards that would use it: the one chosen, or with
// "auto" every NVIDIA card (the server picks the one with the most free memory). A card older than all the architectures is a blocker when it is the one chosen
// or when no card of the machine can run the archive, and a warning when another card can (the server may still pick this one, so it is said); a card newer
// than all of them is a warning (it should work, it is not tested).
func (p *Plan) checkCardArchitectures(m machine.Machine, chosen *machine.GPU, device string, e components.Entry) {
	cards := []*machine.GPU{chosen}
	if device == "auto" {
		cards = cards[:0]
		for i := range m.GPUs {
			if m.GPUs[i].Vendor == machine.VendorNVIDIA {
				cards = append(cards, &m.GPUs[i])
			}
		}
	}
	served := false
	for _, g := range cards {
		if g != nil && components.CUDACover(e.CudaArchs, g.ComputeCap) != components.CoverNone {
			served = true
		}
	}
	for _, g := range cards {
		if g == nil || g.Vendor != machine.VendorNVIDIA {
			continue
		}
		switch components.CUDACover(e.CudaArchs, g.ComputeCap) {
		case components.CoverNone:
			pr := Problem{Code: "cuda-arch-not-covered", Text: capability.Text{
				ES: fmt.Sprintf("Los programas ya hechos con CUDA no llevan código para tu %s (capacidad %s): están compilados para las RTX 20, 30, 40 y 50, y las tarjetas más antiguas, como las GTX 10 o las Titan V, no entran. Tienes dos salidas: elegir Vulkan en «Dónde se ejecutarán los motores», que la usa sin compilar nada, o compilar los programas tú con «Compilar yo mismo».", g.Name, g.ComputeCap),
				EN: fmt.Sprintf("The ready-made CUDA programs have no code for your %s (capability %s): they are built for the RTX 20, 30, 40 and 50 series, and older cards, such as the GTX 10 series or the Titan V, are not in the build. You have two ways out: choose Vulkan in \"Where the engines will run\", which uses the card with nothing to build, or build the programs yourself with \"Build it myself\".", g.Name, g.ComputeCap)}}
			if served && device == "auto" {
				pr.Code = "cuda-arch-one-card"
				pr.Text = capability.Text{
					ES: fmt.Sprintf("Tu %s (capacidad %s) no entra en la compilación de los programas CUDA ya hechos: con ella no funcionarían. Tienes otra tarjeta que sí, pero aquí no se puede mandar el trabajo a esa: si un programa coge la antigua, fallará. Para evitarlo, no le des la antigua a Veritmo.", g.Name, g.ComputeCap),
					EN: fmt.Sprintf("Your %s (capability %s) is not in the build of the ready-made CUDA programs: they would not run on it. You have another card that is, but nothing here can send the work to it: a program that takes the old one will fail. To avoid that, do not give the old one to Veritmo.", g.Name, g.ComputeCap)}
				p.Warnings = append(p.Warnings, pr)
			} else {
				p.Blockers = append(p.Blockers, pr)
			}
		case components.CoverNewer:
			p.Warnings = append(p.Warnings, Problem{Code: "cuda-arch-newer", Text: capability.Text{
				ES: fmt.Sprintf("Tu %s (capacidad %s) es más nueva que las tarjetas para las que están compilados los programas ya hechos. Debería funcionar (la primera vez el controlador adapta el código, y tarda más en arrancar), pero no lo hemos probado. Si falla, elige Vulkan o compila los programas tú.", g.Name, g.ComputeCap),
				EN: fmt.Sprintf("Your %s (capability %s) is newer than the cards the ready-made programs are built for. It should work (the first time the driver adapts the code, so it starts slower), but it is not tested. If it fails, choose Vulkan or build the programs yourself.", g.Name, g.ComputeCap)}})
		}
	}
}

// modelsFolderOfPlan is the folder of models the plan looks in for what is already there: the shared one, the one models/ leads to, or models/ of the install.
func modelsFolderOfPlan(c Choices) string {
	switch {
	case c.SharedModels != "":
		return c.SharedModels
	case c.Dir != "":
		return ModelsFolderOf(c.Dir)
	}
	return ""
}

// markWhatIsThere says whether the models of the feature are already in the folder of models and whether its programs are still to install. It only looks at
// the directory entries and the record: nothing is read.
func (f *Feature) markWhatIsThere(c Choices, in Inputs, id string, models []Model, v capability.Verdict, backend, sys, arch string) {
	dir := modelsFolderOfPlan(c)
	if len(models) == 0 { // the models of a service are not the row's: the weights of HeartMuLa and DiffRhythm 2 are looked for by their catalog entry
		for _, mid := range serviceModels[id] {
			for _, m := range in.Catalog {
				if m.ID == mid {
					models = append(models, m)
				}
			}
		}
	}
	if dir == "" || len(models) == 0 {
		return
	}
	var have int64
	for _, m := range models {
		if presenceIn(dir, modelDest(m), m.Files) != PresencePresent {
			return
		}
		have += m.SizeBytes
	}
	f.ModelsPresent, f.ModelsBytes = true, have
	rec, hasRec := LoadRecord(c.Dir)
	installed := func(comp string) bool {
		if !hasRec {
			return false
		}
		for k := range rec.Items {
			if parts := strings.Split(k, "/"); len(parts) >= 2 && parts[1] == comp && !IsModelKey(k) {
				return true
			}
		}
		return false
	}
	for _, comp := range featureComponents[id] {
		if installed(comp) {
			continue
		}
		f.ProgramMissing = true
		if c.Mode != ModeDocker && !c.Build {
			if e, ok := pickEntry(in.Manifest, comp, sys, arch, variantOf(comp, featureBackend(v, backend))); ok && !bundledIn(in.ComponentsDir, itemOf(e)) {
				f.RemainingBytes += e.Size
			}
		}
	}
}

// moreRestrictive is the commercial use that says less: no, then conditions, then unknown, then yes.
func moreRestrictive(a, b string) string {
	rank := map[string]int{"": 0, "yes": 1, "unknown": 2, "conditions": 3, "no": 4}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// NoteOfLicence is what the page shows of a licence, apart from what it is about (its subject, whether it was accepted, the features): the terms, and their
// Spanish where there is one: the same the API sends, because it is in the Terms themselves (licence/es.go, the only place it is written).
func NoteOfLicence(l licence.Terms) LicenceNote {
	return LicenceNote{Name: l.Name, URL: l.URL, Summary: l.Summary, ID: l.ID, Version: l.Version, Territory: l.Territory, Policy: l.Policy, PolicyURL: l.PolicyURL,
		Request: l.Request, SummaryES: l.SummaryES, TerritoryES: l.TerritoryES, PolicyES: l.PolicyES, RequestES: l.RequestES}
}
