package models

// assets.go implements the inventory half of the model-management
// capability: the asset kinds and their directories, name validation, the
// recommended catalog as installed on disk and safe deletion (see
// specs/model-management). Downloads live in downloads.go.

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"veritmo/internal/capability"
	"veritmo/internal/platform/settings"

	"veritmo/internal/music/diffrhythm2"
	"veritmo/internal/server/api"
	"veritmo/internal/server/modelcat"
	"veritmo/internal/server/workspace"
)

// AssetKind describes one managed asset kind: where it lives and which
// file extensions may be installed.
type AssetKind struct {
	Kind       string   `json:"kind"`
	Dir        string   `json:"dir"`
	Extensions []string `json:"extensions"`
	Note       string   `json:"note,omitempty"`
	// NoteText is the note in both languages (EN is Note): a client shows the one of its language.
	NoteText *NoteText `json:"note_text,omitempty"`
	// Units marks a kind whose assets are a file or a folder, listed and
	// deleted as one (a music adapter). Its files may be named
	// "<folder>/<file>": one folder level, each part a bare name.
	Units bool `json:"-"`
	// Package marks a kind whose whole folder is one package of one entry of the catalog (the weights of HeartMuLa or DiffRhythm 2, and the README and the
	// configuration files that come with them): its status is given once, not for each file.
	Package bool `json:"-"`
}

// NoteText is a text in Spanish and English.
type NoteText struct {
	ES string `json:"es"`
	EN string `json:"en"`
}

// noteES is the Spanish of the note of each kind.
var noteES = map[string]string{
	"lora":          "Un proyecto aplica estas LoRA a sus imágenes con `loras` (defaults.loras o el de una escena): cada una es una etiqueta en el prompt, que se busca en esta carpeta. Las LoRA de la animación son las de models/video.",
	"video":         "Modelos de animación: Wan o el módulo de movimiento de AnimateDiff. Un proyecto los usa desde su bloque de animación (defaults.animate).",
	"heartmula":     "Los usa el motor de música HeartMuLa, que se ejecuta como un servicio .NET.",
	"transcription": "Sirve para leer la letra de una canción con whisper-cli.",
	"separation":    "Sirve para separar la voz de una canción con demucs.cpp, de modo que las palabras se midan solo con la voz.",
	"vision":        "Los usa el servicio de visión de las herramientas de edición de vídeo (máscara de personas y profundidad), que va en el procesador.",
	"lipsync":       "Los usa el servicio EXPERIMENTAL de sincronización de labios (calidad pobre, apagado salvo que lo pidas). Se hacen con scripts/export-lipsync-models.sh, no se descargan.",
	"diffrhythm2":   "Los usa el motor de música DiffRhythm2, que se ejecuta como un servicio .NET.",
	"ace-music":     "Los usa el motor de música ACE Music V1 Flash (audio.cpp).",
	"yue2":          "Los usa el motor de música YuE2 (audio.cpp). Sus pesos son solo para uso no comercial.",
	"stable-audio":  "Los usa el motor Stable Audio 3 (audio.cpp): música, bucles y efectos de sonido.",
	"gesture":       "Sirven para hacer los movimientos escritos para la figura (kimodo.cpp). Hecho con Meta Llama 3.",
}

func init() {
	for i := range assetKinds {
		if k := &assetKinds[i]; k.Note != "" {
			k.NoteText = &NoteText{ES: noteES[k.Kind], EN: k.Note}
		}
	}
}

var assetKinds = []AssetKind{
	{Kind: "model", Dir: "models", Extensions: []string{".safetensors", ".ckpt", ".gguf"}},
	{Kind: "voice", Dir: "voices", Extensions: []string{".onnx", ".onnx.json"}},
	{Kind: "lora", Dir: filepath.Join("models", "loras"), Extensions: []string{".safetensors", ".ckpt", ".gguf"},
		Note: "A project applies these LoRAs to its pictures with `loras` (defaults.loras or a scene's): each is a tag in the prompt, found in this folder. The LoRAs of the animation are those of models/video."},
	// Video-generation models are bundles of files (diffusion model, text
	// encoder, VAE) kept flat in one directory; subdirectories of models/
	// are not listed as models, so the editor never offers them.
	{Kind: "video", Dir: filepath.Join("models", "video"), Extensions: []string{".safetensors", ".gguf"},
		Note: "Animation models: Wan or the AnimateDiff motion module. A project uses them from its animation block (defaults.animate)."},
	// Music models (acestep.cpp) are bundles of GGUF files kept flat in one
	// directory, which the engine scans by file name: language model, text
	// encoder, synthesis model and VAE.
	{Kind: "music", Dir: filepath.Join("models", "music"), Extensions: []string{".gguf"}},
	// Music adapters (LoRAs) are either one .safetensors file or a folder with
	// adapter_model.safetensors and adapter_config.json; the engine merges them
	// into the synthesis model.
	{Kind: "adapter", Dir: filepath.Join("models", "music", "adapters"), Extensions: []string{".safetensors", ".json"}, Units: true},
	// The weights of the optional HeartMuLa music engine (its service reads them from here): three small files and
	// two folders, one per model, with their shards.
	{Kind: "heartmula", Dir: filepath.Join("models", "music", "heartmula"), Extensions: []string{".safetensors", ".json"}, Units: true, Package: true,
		Note: "Used by the HeartMuLa music engine, which runs as a .NET service."},
	// The weights of the optional DiffRhythm2 music engine: its own files and the hub folders of the three models it
	// reads offline. The engine's build downloads them (see music_diffrhythm2.go).
	// The Whisper model that reads the lyrics of a song (whisper-cli, on the CPU).
	{Kind: "transcription", Dir: filepath.Join("models", "whisper"), Extensions: []string{".bin"},
		Note: "Used to read the lyrics of a song with whisper-cli."},
	// The weights of the voice separator (demucs.cpp, on the CPU) that gives the words of a song their times.
	{Kind: "separation", Dir: filepath.Join("models", "demucs"), Extensions: []string{".bin"},
		Note: "Used to separate the voice of a song with demucs.cpp, so its words are timed from the voice alone."},
	// The two ONNX models of the vision service of the video-edit tools (dotnet/video-vision). They sit in the same
	// folder as the video models; the extension tells them apart, as the video kind lists none of them.
	{Kind: "vision", Dir: filepath.Join("models", "video"), Extensions: []string{".onnx"},
		Note: "Used by the vision service of the video-edit tools (person mask and depth), which runs on the CPU."},
	// The ONNX models of the EXPERIMENTAL lip-sync service (dotnet/musetalk). They are made with scripts/export-lipsync-models.sh, not downloaded, so there is
	// no catalog entry for them: this only lists what is in the folder.
	{Kind: "lipsync", Dir: filepath.Join("models", "musetalk"), Extensions: []string{".onnx", ".data", ".json"},
		Note: "Used by the experimental lip-sync service (poor quality, off unless asked for). Made with scripts/export-lipsync-models.sh, not downloaded."},
	{Kind: "diffrhythm2", Dir: filepath.Join("models", "music", "diffrhythm2"), Extensions: []string{".safetensors", ".json", ".bin"}, Units: true, Package: true,
		Note: "Used by the DiffRhythm2 music engine, which runs as a .NET service."},
	// The three music engines of audio.cpp (audiocpp_cli, audiocpp_server): each in a folder of its own under models/music, so acestep.cpp, which scans
	// models/music/*.gguf by name, never sees them. ACE Music and Stable Audio 3 are one GGUF file per model; YuE2 is its two GGUF files and the four
	// sidecar files the runtime reads from <folder>/sidecars/.
	{Kind: "ace-music", Dir: filepath.Join("models", "music", "ace-music"), Extensions: []string{".gguf"},
		Note: "Used by the ACE Music V1 Flash music engine (audio.cpp)."},
	{Kind: "yue2", Dir: filepath.Join("models", "music", "yue2"), Extensions: []string{".gguf", ".json", ".tiktoken"}, Units: true,
		Note: "Used by the YuE2 music engine (audio.cpp). Its weights are for non-commercial use only."},
	{Kind: "stable-audio", Dir: filepath.Join("models", "music", "stable-audio"), Extensions: []string{".gguf"},
		Note: "Used by the Stable Audio 3 engine (audio.cpp): music, loops and sound effects."},
	// The motion model and the text encoder (with its tokenizer, which kimodo.cpp looks for beside it) of the written movements of the figure.
	{Kind: "gesture", Dir: filepath.Join("models", "gestures"), Extensions: []string{".gguf"},
		Note: "Used to make the movements written for the figure (kimodo.cpp). Built with Meta Llama 3."},
}

// FindKind is the asset kind with that name.
func FindKind(name string) (AssetKind, bool) {
	for _, k := range assetKinds {
		if k.Kind == name {
			return k, true
		}
	}
	return AssetKind{}, false
}

// ValidateAssetName accepts only a bare file name with an extension from
// the kind's allow-list. For a kind of units it also accepts
// "<folder>/<file>", each part a bare name.
func ValidateAssetName(k AssetKind, name string) error {
	if k.Units && strings.Count(name, "/") == 1 {
		folder, file, _ := strings.Cut(name, "/")
		if err := validateBareName(folder); err != nil {
			return err
		}
		if err := validateBareName(file); err != nil {
			return err
		}
		return validateExtension(k, file)
	}
	if err := validateBareName(name); err != nil {
		return err
	}
	return validateExtension(k, name)
}

// validateBareName rejects anything that is not a plain file or folder name.
func validateBareName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("asset name is empty")
	case name == "." || name == "..":
		return fmt.Errorf("invalid asset name %q", name)
	case strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0):
		return fmt.Errorf("asset name %q must be a bare file name, not a path", name)
	case strings.HasPrefix(name, "."):
		return fmt.Errorf("asset name %q must not start with a dot", name)
	}
	return nil
}

// validateExtension checks the extension against the kind's allow-list.
func validateExtension(k AssetKind, name string) error {
	lower := strings.ToLower(name)
	for _, ext := range k.Extensions {
		if strings.HasSuffix(lower, ext) {
			return nil
		}
	}
	return fmt.Errorf("extension of %q is not allowed for kind %s (allowed: %s)", name, k.Kind, strings.Join(k.Extensions, ", "))
}

// KindDir resolves a kind's directory under the server's assets root.
func (h *Handler) KindDir(k AssetKind) string { return filepath.Join(h.host.AssetsRoot(), k.Dir) }

// assetPath is the validated location of a named asset inside its kind
// directory.
func (h *Handler) assetPath(k AssetKind, name string) (string, error) {
	if err := ValidateAssetName(k, name); err != nil {
		return "", err
	}
	dir := h.KindDir(k)
	p := filepath.Join(dir, name)
	parent := filepath.Dir(p)
	if parent != filepath.Clean(dir) && (!k.Units || filepath.Dir(parent) != filepath.Clean(dir)) {
		return "", fmt.Errorf("asset name %q escapes %s", name, k.Dir)
	}
	return p, nil
}

type assetKindListing struct {
	AssetKind
	Assets []workspace.AssetEntry `json:"assets"`
}

// GET /api/assets
func (h *Handler) handleAssetsList(w http.ResponseWriter, r *http.Request) {
	out := make([]assetKindListing, 0, len(assetKinds))
	m := h.host.Machine()
	// the entry each file of the folders belongs to, and the status of that entry here. The owners are by folder, not by kind: the files of two kinds that share a
	// folder (the vision models are in models/video) are listed under both, and each is known by the entry that names it. A file that several entries share (a VAE
	// of a family) takes the best status of the ones that use it: it is not "will not work" because the first model that names it does not fit, when another does.
	owners, fits := map[string]map[string]modelcat.Entry{}, map[string]capability.Fit{}
	onlyEntry := map[string]*modelcat.Entry{} // the entry of a kind that is one package
	installed := h.InstalledCatalog()
	for i, e := range installed {
		fits[e.ID] = h.FitOf(e, m)
		k, ok := FindKind(e.Kind)
		if !ok {
			continue
		}
		if k.Package {
			if _, taken := onlyEntry[e.Kind]; !taken {
				onlyEntry[e.Kind] = &installed[i]
			}
		}
		if owners[k.Dir] == nil {
			owners[k.Dir] = map[string]modelcat.Entry{}
		}
		for _, f := range e.Files {
			name, _, _ := strings.Cut(f.Name, "/")
			if cur, taken := owners[k.Dir][name]; !taken || fitRank(fits[e.ID]) < fitRank(fits[cur.ID]) {
				owners[k.Dir][name] = e
			}
		}
	}
	for _, k := range assetKinds {
		assets := workspace.ListAssets(h.KindDir(k))
		switch {
		case k.Kind == "adapter":
			assets = workspace.ListAdapters(h.KindDir(k))
		case k.Units: // the weights of a service: a few files and folders that are no adapter, each listed whole
			assets = workspace.ListUnits(h.KindDir(k))
		}
		kept := assets[:0]
		for _, a := range assets {
			if !strings.HasSuffix(a.Name, ".partial") {
				kept = append(kept, a)
			}
		}
		pkg := onlyEntry[k.Kind]
		for i := range kept { // what each one does on this machine; a file of no entry of the catalog is unknown
			if k.Package && pkg != nil {
				// one package: every file in its folder is part of it, the README and the configuration too; the first says what it does here, once
				kept[i].CatalogID = pkg.ID
				if i == 0 {
					f := fits[pkg.ID]
					kept[i].Fit = &f
				} else {
					kept[i].PartOf = pkg.ID
				}
				continue
			}
			if e, ok := owners[k.Dir][kept[i].Name]; ok {
				f := fits[e.ID]
				kept[i].CatalogID, kept[i].Fit = e.ID, &f
			} else {
				f := unknownFit(m)
				kept[i].Fit = &f
			}
		}
		out = append(out, assetKindListing{AssetKind: k, Assets: kept})
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"kinds": out})
}

// ---------------------------------------------------------------------------
// catalog
// ---------------------------------------------------------------------------

// InstalledCatalog is the built-in catalog with `installed` set from the files on disk.
func (h *Handler) InstalledCatalog() []modelcat.Entry {
	catalog := h.host.Catalog()
	out := make([]modelcat.Entry, 0, len(catalog))
	usedBy := map[string]int{} // the entries of a family share files (a VAE, a text encoder): having only those is not a model cut half-way
	for _, e := range catalog {
		for _, f := range e.Files {
			usedBy[e.Kind+"\x00"+f.Name]++
		}
	}
	for _, e := range catalog {
		k, ok := FindKind(e.Kind)
		e.Installed = ok && len(e.Files) > 0
		if ok && e.Kind == "diffrhythm2" {
			// The catalog lists only the downloaded files; the service reads the converted ones that `diffrhythm2 install`
			// makes after the download, so it is installed when the engine's own check passes.
			e.Installed = len(diffrhythm2.MissingForService(h.KindDir(k))) == 0
			out = append(out, e)
			continue
		}
		present := 0 // files that are there and belong to this entry alone
		for _, f := range e.Files {
			if !ok {
				break
			}
			fi, err := os.Stat(filepath.Join(h.KindDir(k), f.Name))
			if err != nil || !fi.Mode().IsRegular() {
				e.Installed = false
				e.MissingFiles = append(e.MissingFiles, f.Name)
				continue
			}
			if usedBy[e.Kind+"\x00"+f.Name] == 1 {
				present++
			}
			// the name is not enough: an empty file, or one of another size than the catalog gives, is a copy cut half-way or another file
			if want := e.WantedSize(f); fi.Size() == 0 || (want > 0 && fi.Size() != want) {
				e.Installed = false
				e.MissingFiles = append(e.MissingFiles, f.Name)
			}
		}
		if e.Installed || present == 0 {
			e.MissingFiles = nil
		} else {
			e.Incomplete = true
		}
		out = append(out, e)
	}
	return out
}

// WithoutHiddenAdult leaves out the models made for adults when the server hides adult content (they do not exist
// for the API then: not in the catalog, not among the models of a generation or an edit).
func (h *Handler) WithoutHiddenAdult(entries []modelcat.Entry) []modelcat.Entry {
	if h.host.ShowsAdult() {
		return entries
	}
	shown := make([]modelcat.Entry, 0, len(entries))
	for _, e := range entries {
		if !e.Adult {
			shown = append(shown, e)
		}
	}
	return shown
}

// GET /api/assets/catalog
func (h *Handler) handleAssetsCatalog(w http.ResponseWriter, r *http.Request) {
	entries := h.WithoutHiddenAdult(h.InstalledCatalog())
	m := h.host.Machine()
	for i := range entries {
		fit := h.FitOf(entries[i], m)
		if t := entries[i].Licence; t != nil && t.ID != "" {
			accepted := settings.LicenceAccepted(t.ID)
			terms := *t
			terms.Accepted = &accepted
			entries[i].Licence = &terms
			if !accepted && entries[i].Installed { // a model that was already in the folder never went through the screen of its licence
				fit = capability.Merge(fit, capability.FitReason{Code: capability.ReasonLicence, Severity: capability.SevWarn, Text: capability.Text{
					ES: "licencia sin aceptar: " + t.Name + " (léela y acéptala antes de usarlo)",
					EN: "licence not accepted: " + t.Name + " (read and accept it before using it)"},
					Detail: map[string]any{"licence_id": t.ID, "commercial": t.Commercial}})
			}
		}
		entries[i].Fit = &fit
	}
	api.WriteJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

// ---------------------------------------------------------------------------
// delete
// ---------------------------------------------------------------------------

// DELETE /api/assets/{kind}/{name}
func (h *Handler) handleAssetDelete(w http.ResponseWriter, r *http.Request) {
	k, ok := FindKind(r.PathValue("kind"))
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("unknown asset kind %q", r.PathValue("kind")))
		return
	}
	name := r.PathValue("name")
	if k.Units {
		h.deleteUnit(w, k, name)
		return
	}
	p, err := h.assetPath(k, name)
	if err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	if fi, err := os.Stat(p); err != nil || !fi.Mode().IsRegular() {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("%s %q is not installed", k.Kind, name))
		return
	}
	if id, busy := h.host.AnyBusy(); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("run %s is queued or active: assets cannot be deleted while a run may be using them", id))
		return
	}
	if err := os.Remove(p); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot delete %s: %v", name, err))
		return
	}
	workspace.RemoveFileOrigin(p) // the record of where it came from goes with it
	if k.Kind == "voice" && strings.HasSuffix(name, ".onnx") {
		_ = os.Remove(p + ".json")
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteUnit removes an asset of a kind of units: a file, or a folder with
// everything in it. The name is a bare name, so it cannot leave the kind's
// directory.
func (h *Handler) deleteUnit(w http.ResponseWriter, k AssetKind, name string) {
	if err := validateBareName(name); err != nil {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, err.Error())
		return
	}
	p := filepath.Join(h.KindDir(k), name)
	if _, err := os.Stat(p); err != nil {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, fmt.Sprintf("%s %q is not installed", k.Kind, name))
		return
	}
	if id, busy := h.host.AnyBusy(); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("run %s is queued or active: assets cannot be deleted while a run may be using them", id))
		return
	}
	if err := os.RemoveAll(p); err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, fmt.Sprintf("cannot delete %s: %v", name, err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// findCatalog is the entry of the catalog with that id.
func (h *Handler) findCatalog(id string) (modelcat.Entry, bool) {
	for _, e := range h.host.Catalog() {
		if e.ID == id {
			return e, true
		}
	}
	return modelcat.Entry{}, false
}

// fitRank orders the statuses from the best to the worst for choosing among the entries that share a file: ready, tight, unknown, does not fit.
func fitRank(f capability.Fit) int {
	switch f.Status {
	case capability.FitReady:
		return 0
	case capability.FitTight:
		return 1
	case capability.FitUnknown:
		return 2
	}
	return 3
}
