// Package capability holds the table of what each feature of Veritmo needs (engine, backends, video memory, RAM, how
// usable it is on the CPU) and, from it, what a machine can do. The table is data, embedded in the binary, and is the
// single source of truth: the CLI, the API, the installer report and the memory table of docs/INSTALL.md read it.
package capability

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed table.json
var tableJSON []byte

// The backends an engine can be built or run with, and the CPU classes and kinds of evidence a row may carry.
const (
	CUDA   = "cuda"
	Vulkan = "vulkan"
	Metal  = "metal"
	CPU    = "cpu"

	CPUUsable        = "usable"       // a normal job ends in minutes
	CPUSlow          = "slow"         // it ends, in tens of minutes or more
	CPUImpractical   = "impractical"  // hours per result: diffusion video
	CPUNotMeasured   = "not-measured" // nobody has tried it
	EvidenceMeasured = "measured"     // a run on a real machine
	EvidenceEstimate = "estimated"    // worked out from other figures
	EvidenceNone     = "not-measured" // no figure
	SourceCatalog    = "catalog"      // vram_mb is the catalog's for the row's model
	SourceOwn        = "own"          // the row carries its own figure, or none
)

// Text is a string in the two languages of the program.
type Text struct {
	ES string `json:"es"`
	EN string `json:"en"`
}

// Row is one feature: what it runs on and what it needs.
type Row struct {
	ID   string `json:"id"`
	Area string `json:"area"` // pictures, retouch, video, music, 3d, motion, lyrics
	// Tier marks an anchor row: the tier (2 to 4) a machine reaches only when this row fits, as do those of the lower tiers. Zero: not an anchor.
	Tier  int  `json:"tier,omitempty"`
	Title Text `json:"title"`
	// Engine is the program that does the work; Backends are the ones the code can build or run it with (not what
	// was tested: Evidence says that). A backend the code does not show is not listed.
	Engine   string   `json:"engine"`
	Backends []string `json:"backends"`
	// Model is the catalog entry of the row, when it has one; its vram_mb is then VRAMMB (VRAMSource "catalog").
	Model string `json:"model,omitempty"`
	// Also are the other catalog entries the row needs, downloaded with Model: a feature whose models are under different licences has one each.
	Also []string `json:"also,omitempty"`
	// VRAMMB is the peak video memory in MB: 0 when the row needs none, nil when nobody measured it.
	VRAMMB *int `json:"vram_mb"`
	// VRAMLowMB is the peak at a smaller resolution (the catalog's low_vram), 0 when the row has none.
	VRAMLowMB int `json:"vram_low_mb,omitempty"`
	// VRAMLowModeMB and RAMLowModeMB are the peaks of the row in the low-VRAM mode (the weights offloaded to the RAM, the text encoder on the CPU, the VAE in tiles),
	// measured: video memory and RAM. Nil and 0 when nobody measured the mode; the verdict is then never a slow yes. (Not the same as VRAMLowMB, which is a smaller picture.)
	VRAMLowModeMB *int   `json:"vram_mb_low,omitempty"`
	RAMLowModeMB  int    `json:"ram_mb_low,omitempty"`
	VRAMSource    string `json:"vram_source"`
	// VRAMLabel is how the documentation writes the figure when it is not VRAMMB over 1024 ("11.5 GB" for 11500 MB).
	VRAMLabel string `json:"vram_label,omitempty"`
	// VRAMNote is what the memory column adds to the figure in the documentation ("11.1 GB measured").
	VRAMNote *Text  `json:"vram_note,omitempty"`
	RAMMB    int    `json:"ram_mb"`
	CPU      string `json:"cpu"`
	Licence  string `json:"licence"`
	// Evidence says, per figure or backend ("vram", "cpu", "vulkan", "metal"), whether it is measured or estimated.
	Evidence map[string]string `json:"evidence"`
}

// HasBackend reports whether the engine of the row can run with the backend.
func (r Row) HasBackend(b string) bool { return slices.Contains(r.Backends, b) }

// Table is the list of rows.
type Table []Row

// Load reads the embedded table and checks it is well formed.
func Load() (Table, error) {
	var t Table
	if err := json.Unmarshal(tableJSON, &t); err != nil {
		return nil, fmt.Errorf("capability: table.json: %w", err)
	}
	if err := t.validate(); err != nil {
		return nil, err
	}
	return t, nil
}

var (
	validBackends = []string{CUDA, Vulkan, Metal, CPU}
	validCPU      = []string{CPUUsable, CPUSlow, CPUImpractical, CPUNotMeasured}
	validEvidence = []string{EvidenceMeasured, EvidenceEstimate, EvidenceNone}
	validAreas    = []string{"pictures", "retouch", "video", "music", "3d", "motion", "lyrics", "sources"}
	validSources  = []string{SourceCatalog, SourceOwn}
)

func (t Table) validate() error {
	seen := map[string]bool{}
	for _, r := range t {
		if r.ID == "" || seen[r.ID] {
			return fmt.Errorf("capability: row id %q is empty or repeated", r.ID)
		}
		seen[r.ID] = true
		switch {
		case !slices.Contains(validAreas, r.Area):
			return fmt.Errorf("capability: row %s: unknown area %q", r.ID, r.Area)
		case r.Title.ES == "" || r.Title.EN == "":
			return fmt.Errorf("capability: row %s: the title needs both languages", r.ID)
		case r.Engine == "" || len(r.Backends) == 0:
			return fmt.Errorf("capability: row %s: needs an engine and at least one backend", r.ID)
		case !slices.Contains(validCPU, r.CPU):
			return fmt.Errorf("capability: row %s: unknown cpu class %q", r.ID, r.CPU)
		case !slices.Contains(validSources, r.VRAMSource):
			return fmt.Errorf("capability: row %s: unknown vram_source %q", r.ID, r.VRAMSource)
		case r.VRAMSource == SourceCatalog && (r.Model == "" || r.VRAMMB == nil):
			return fmt.Errorf("capability: row %s: vram_source catalog needs a model and a figure", r.ID)
		case r.Tier != 0 && (r.Tier < 2 || r.Tier > 4):
			return fmt.Errorf("capability: row %s: tier %d is not 2, 3 or 4", r.ID, r.Tier)
		case r.VRAMLowModeMB != nil && (*r.VRAMLowModeMB < 0 || r.VRAMMB == nil || *r.VRAMLowModeMB >= *r.VRAMMB):
			return fmt.Errorf("capability: row %s: vram_mb_low needs vram_mb and must be lower than it", r.ID)
		case r.RAMLowModeMB < 0 || r.RAMLowModeMB > 0 && r.VRAMLowModeMB == nil:
			return fmt.Errorf("capability: row %s: ram_mb_low needs vram_mb_low", r.ID)
		case r.VRAMMB != nil && *r.VRAMMB < 0, r.RAMMB < 0:
			return fmt.Errorf("capability: row %s: a negative memory figure", r.ID)
		}
		for _, b := range r.Backends {
			if !slices.Contains(validBackends, b) {
				return fmt.Errorf("capability: row %s: unknown backend %q", r.ID, b)
			}
		}
		for k, v := range r.Evidence {
			if !slices.Contains(validEvidence, v) {
				return fmt.Errorf("capability: row %s: evidence %q is %q", r.ID, k, v)
			}
		}
	}
	return nil
}
