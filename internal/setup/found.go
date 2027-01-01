package setup

// found.go: the models that are in the folder of models and that Veritmo did not put there (spec "models already there"): a folder chosen with the models of
// another install, or copied by hand to a NAS. The install record only knows what this program installed, so the page of what is installed lists these
// apart, with the name of the catalog and the size, and says that uninstalling never deletes them. Nothing here reads a file's content: a size is compared when
// the catalog knows it, and a digest only when somebody has one already.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"veritmo/internal/capability"
	"veritmo/internal/platform/media"
)

// The three things a model can be in a folder of models.
const (
	PresenceAbsent     = "absent"
	PresenceIncomplete = "incomplete" // some of its files are there, or one has another size than the catalog says
	PresencePresent    = "present"
)

// modelsRel is where the files of a model of dest ("models" or "models/music") are inside the folder of models.
func modelsRel(dest string) (string, bool) {
	if dest == "models" {
		return "", true
	}
	return strings.CutPrefix(dest, "models/")
}

// presenceIn says what the folder of models has of a model: every file with the size the catalog gives (when it gives one: a file that is converted after
// the download has no size to compare), some of them, or none. It only looks at the directory entries.
func presenceIn(modelsDir, dest string, files []ModelFile) string {
	rel, ok := modelsRel(dest)
	if !ok || len(files) == 0 {
		return PresenceAbsent
	}
	found, whole := 0, true
	for _, f := range files {
		p, err := safeJoin(filepath.Join(modelsDir, filepath.FromSlash(rel)), f.Name)
		if err != nil {
			return PresenceAbsent
		}
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			whole = false
			continue
		}
		found++
		if st.Size() == 0 || (f.Size > 0 && f.Convert == "" && st.Size() != f.Size) {
			whole = false
		}
	}
	switch {
	case found == 0:
		return PresenceAbsent
	case whole:
		return PresencePresent
	}
	return PresenceIncomplete
}

// FoundModel is a model of the catalog that is in the folder of models.
type FoundModel struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	NameEN    string `json:"name_en,omitempty"`
	SizeBytes int64  `json:"size_bytes"`
	// Missing are the files of an incomplete model that are not there or have another size than the catalog's.
	Missing []string `json:"missing,omitempty"`
}

// FoundModels is what the folder of models has that this install did not put there.
type FoundModels struct {
	Dir   string       `json:"dir"`
	Items []FoundModel `json:"items"`
	// Incomplete are catalog models with a file missing or of another size: not counted as installed.
	Incomplete []FoundModel `json:"incomplete,omitempty"`
	// OthersCount and OthersBytes are the files that are no model of the catalog (the person's own models, LoRAs, anything).
	OthersCount int   `json:"others_count"`
	OthersBytes int64 `json:"others_bytes"`
	// Partial says the folder was not read to the end: it did not answer in time (Error no_answer) or it is too big to list here.
	Partial bool            `json:"partial,omitempty"`
	Error   string          `json:"error,omitempty"`
	Note    capability.Text `json:"note"`
}

var foundNote = capability.Text{
	ES: "Estos modelos ya estaban en tu carpeta de modelos: Veritmo no los instaló, así que desinstalar nunca los borra, ni con «todo» ni con «solo los modelos». Para borrar uno, hazlo desde Modelos.",
	EN: "These models were already in your folder of models: Veritmo did not install them, so uninstalling never deletes them, neither with “everything” nor with “only the models”. To delete one, do it from Models.",
}

const foundMaxEntries = 100000

// InspectFound lists what the folder of models has that the install record does not own. owned says whether the record has the model of a catalog id. It gives up
// after budget (a network folder that does not answer must not hang the page) and says so.
func InspectFound(modelsDir string, catalog []Model, owned func(id string) bool, budget time.Duration) *FoundModels {
	return inspectFound(modelsDir, catalog, owned, budget, nil)
}

func inspectFound(modelsDir string, catalog []Model, owned func(id string) bool, budget time.Duration, hook func(string)) *FoundModels {
	if modelsDir == "" {
		return nil
	}
	done := make(chan *FoundModels, 1)
	go func() {
		if hook != nil {
			hook(modelsDir)
		}
		done <- scanFound(modelsDir, catalog, owned)
	}()
	select {
	case f := <-done:
		return f
	case <-time.After(budget):
		return &FoundModels{Dir: modelsDir, Items: []FoundModel{}, Partial: true, Error: "no_answer", Note: foundNote}
	}
}

func scanFound(modelsDir string, catalog []Model, owned func(id string) bool) *FoundModels {
	out := &FoundModels{Dir: modelsDir, Items: []FoundModel{}, Note: foundNote}
	if err := media.Available(modelsDir); err != nil {
		out.Partial, out.Error = true, "not_available"
		return out
	}
	if real, err := filepath.EvalSymlinks(modelsDir); err == nil {
		modelsDir = real // models/ is often a link to the NAS: the walk does not follow a link at its root
	}
	known := map[string]bool{} // the files that belong to a model of the catalog, wherever it is complete or not
	usedBy := map[string]int{} // how many models of the catalog have each file: a bundle shares its VAE, its text encoder, its turbo LoRA with the others of its family
	for _, m := range catalog {
		if rel, ok := modelsRel(modelDest(m)); ok {
			for _, f := range m.Files {
				if p, err := safeJoin(filepath.Join(modelsDir, filepath.FromSlash(rel)), f.Name); err == nil {
					usedBy[filepath.Clean(p)]++
				}
			}
		}
	}
	for _, m := range catalog {
		rel, ok := modelsRel(modelDest(m))
		if !ok {
			continue
		}
		for _, f := range m.Files {
			if p, err := safeJoin(filepath.Join(modelsDir, filepath.FromSlash(rel)), f.Name); err == nil {
				known[filepath.Clean(p)] = true
			}
		}
		if owned != nil && owned(m.ID) {
			continue
		}
		switch presenceIn(modelsDir, modelDest(m), m.Files) {
		case PresencePresent:
			out.Items = append(out.Items, FoundModel{ID: m.ID, Name: m.Name, NameEN: m.NameEN, SizeBytes: filesSize(modelsDir, modelDest(m), m.Files)})
		case PresenceIncomplete:
			fm := FoundModel{ID: m.ID, Name: m.Name, NameEN: m.NameEN, SizeBytes: filesSize(modelsDir, modelDest(m), m.Files)}
			rel, _ := modelsRel(modelDest(m))
			own := 0 // files that are there and belong to this model alone: without one, what is there is only what another model of the family shares
			for _, f := range m.Files {
				p, err := safeJoin(filepath.Join(modelsDir, filepath.FromSlash(rel)), f.Name)
				st, serr := os.Stat(p)
				if err != nil || serr != nil || st.Size() == 0 || (f.Size > 0 && f.Convert == "" && st.Size() != f.Size) {
					fm.Missing = append(fm.Missing, f.Name)
				}
				if err == nil && serr == nil && usedBy[filepath.Clean(p)] == 1 {
					own++
				}
			}
			if own > 0 {
				out.Incomplete = append(out.Incomplete, fm)
			}
		}
	}
	seen := 0
	_ = filepath.WalkDir(modelsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if seen++; seen > foundMaxEntries {
			out.Partial = true
			return filepath.SkipAll
		}
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") && p != modelsDir {
				return filepath.SkipDir
			}
			return nil
		}
		if known[filepath.Clean(p)] || strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".partial") || strings.HasSuffix(name, ".veritmo-part") || strings.Contains(name, ".replaced-by-veritmo") {
			return nil
		}
		if st, e := d.Info(); e == nil && st.Mode().IsRegular() {
			out.OthersCount++
			out.OthersBytes += st.Size()
		}
		return nil
	})
	return out
}

// filesSize is the size of the files of a model that are in the folder.
func filesSize(modelsDir, dest string, files []ModelFile) int64 {
	rel, ok := modelsRel(dest)
	if !ok {
		return 0
	}
	var n int64
	for _, f := range files {
		if p, err := safeJoin(filepath.Join(modelsDir, filepath.FromSlash(rel)), f.Name); err == nil {
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				n += st.Size()
			}
		}
	}
	return n
}

// OwnedModels says whether the install record of dir holds the model of a catalog id: those are Veritmo's (the uninstall removes them); any other model in
// the folder of models was there before.
func OwnedModels(dir string) func(id string) bool {
	rec, ok := LoadRecord(dir)
	return func(id string) bool {
		if !ok {
			return false
		}
		_, has := rec.Items["model/"+id+"/"]
		return has
	}
}

// ModelsFolderOf is the folder of models an install in dir reads: the one models/ leads to, or models/ itself.
func ModelsFolderOf(dir string) string {
	if to := LinkedModels(dir); to != "" {
		return to
	}
	return filepath.Join(dir, "models")
}
