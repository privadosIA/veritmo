package setup

// localmodels.go: a folder of models the person already has on this machine, offered to the install. The setup looks in it, by the file names of the
// catalog, to say what it would not have to download; the install links or copies those files into its own folder (run.go, fromStore). The folder is the
// person's: it is only read, unless they ask to keep what is downloaded in it, and a file of theirs is never replaced.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// The ways the install uses the folder (Options.ModelsDirUse): "" is the older behaviour of --models-dir (a store: it also keeps what is downloaded and
// replaces a file that does not match), Read only reads it, Keep also adds what is downloaded and never replaces a file that is there.
const (
	ModelsDirRead = "read"
	ModelsDirKeep = "keep"
)

// Status of a file of the folder against the catalog.
const (
	LocalOK        = "ok"           // the name and the size are the catalog's
	LocalUnchecked = "unchecked"    // the name is the catalog's; the catalog has no size for this file to check it against (it is checked when installing)
	LocalDiffers   = "size-differs" // the name is the catalog's but not the size: it is not used, the file is downloaded
)

// Problems of the folder itself.
const (
	LocalNotFound      = "not-found"
	LocalNotAFolder    = "not-a-folder"
	LocalUnreadable    = "unreadable"
	LocalInsideInstall = "inside-install" // it is, or is inside, the install folder: linking from there would remove its own files
	LocalRelative      = "relative"
)

// LocalFile is a file of the folder that is a file of a model of the catalog.
type LocalFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Status string `json:"status"`
}

// LocalModel is a model of the catalog of which the folder has some file.
type LocalModel struct {
	ID    string      `json:"id"`
	Name  string      `json:"name"`
	Files []LocalFile `json:"files"`
	// Complete: every file of the model is there and none has a size that differs; the install would not download it.
	Complete bool `json:"complete"`
	// Missing are the files of the model that the folder does not have (when it has some).
	Missing []string `json:"missing,omitempty"`
}

// LocalFolder is what the folder holds.
type LocalFolder struct {
	Dir   string `json:"dir"`
	Error string `json:"error,omitempty"`
	// Keep says the person asked to keep in the folder what the install downloads (it is read only otherwise).
	Keep bool `json:"keep,omitempty"`
	// Models are the models of the catalog it has files of.
	Models []LocalModel `json:"models"`
	// Unrecognised are files that look like models (by extension) whose name is not a file of the catalog: they are not used. Capped; UnrecognisedMore
	// counts the rest.
	Unrecognised     []string `json:"unrecognised,omitempty"`
	UnrecognisedMore int      `json:"unrecognised_more,omitempty"`
}

var modelExtensions = map[string]bool{".safetensors": true, ".gguf": true, ".ckpt": true, ".pt": true, ".pth": true, ".bin": true, ".onnx": true}

const maxUnrecognised = 40

func insideDir(dir, parent string) bool {
	rel, err := filepath.Rel(parent, dir)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// ScanModelsFolder reads dir against the catalog. installDir is the install folder: a folder that is it, or inside it, is refused. A "~" is the home folder.
func ScanModelsFolder(dir, installDir string, catalog []Model) LocalFolder {
	out := LocalFolder{Dir: strings.TrimSpace(dir), Models: []LocalModel{}}
	if strings.HasPrefix(out.Dir, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			out.Dir = filepath.Join(home, strings.TrimLeft(strings.TrimPrefix(out.Dir, "~"), `/\`))
		}
	}
	if out.Dir == "" {
		return out
	}
	if !filepath.IsAbs(out.Dir) {
		out.Error = LocalRelative
		return out
	}
	out.Dir = filepath.Clean(out.Dir)
	if installDir != "" {
		inst := cleanDir(installDir)
		if out.Dir == inst || insideDir(out.Dir, inst) {
			out.Error = LocalInsideInstall
			return out
		}
	}
	st, err := os.Stat(out.Dir)
	switch {
	case os.IsNotExist(err):
		out.Error = LocalNotFound
		return out
	case err != nil:
		out.Error = LocalUnreadable
		return out
	case !st.IsDir():
		out.Error = LocalNotAFolder
		return out
	}
	entries, err := os.ReadDir(out.Dir)
	if err != nil {
		out.Error = LocalUnreadable
		return out
	}
	have := map[string]int64{} // regular files (a link to one counts) by name
	for _, e := range entries {
		if fi, err := os.Stat(filepath.Join(out.Dir, e.Name())); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
			have[e.Name()] = fi.Size()
		}
	}
	known := map[string]bool{}
	for _, m := range catalog {
		for _, f := range m.Files {
			known[f.Name] = true
		}
		var lm LocalModel
		for _, f := range m.Files {
			size := int64(0)
			if path := findInModelsFolder(out.Dir, modelDest(m), f.Name); path != "" {
				if fi, err := os.Stat(path); err == nil {
					size = fi.Size()
				}
			}
			if size == 0 {
				lm.Missing = append(lm.Missing, f.Name)
				continue
			}
			lf := LocalFile{Name: f.Name, Size: size, Status: LocalUnchecked}
			// the catalog knows the size of a model of one file (its total); of a file of several it knows none
			switch want := fileSize(m, f); {
			case want > 0 && size == want:
				lf.Status = LocalOK
			case want > 0:
				lf.Status = LocalDiffers
			}
			lm.Files = append(lm.Files, lf)
		}
		if len(lm.Files) == 0 {
			continue
		}
		lm.ID, lm.Name, lm.Complete = m.ID, m.Name, len(lm.Missing) == 0
		for _, f := range lm.Files {
			if f.Status == LocalDiffers {
				lm.Complete = false
			}
		}
		out.Models = append(out.Models, lm)
	}
	sort.Slice(out.Models, func(i, j int) bool { return out.Models[i].ID < out.Models[j].ID })
	var names []string
	for name := range have {
		if modelExtensions[strings.ToLower(filepath.Ext(name))] && !known[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) > maxUnrecognised {
		out.UnrecognisedMore = len(names) - maxUnrecognised
		names = names[:maxUnrecognised]
	}
	out.Unrecognised = names
	return out
}

// findInModelsFolder is where the folder of models has the file of a model whose kind goes in dest ("models", "models/video"…): in the folder of its kind,
// as a folder of models that is shared keeps them (presenceIn looks there), or loose in the root, as this folder was first read. "" when it is in neither
// (or is empty). Both the scan of the page and the install use it, so that what the page says it would not download is what the install does not download.
func findInModelsFolder(dir, dest, name string) string {
	if name != filepath.Base(name) {
		return ""
	}
	var places []string
	if rel, ok := modelsRel(dest); ok && rel != "" {
		places = append(places, filepath.Join(dir, filepath.FromSlash(rel), name))
	}
	places = append(places, filepath.Join(dir, name))
	for _, p := range places {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
			return p
		}
	}
	return ""
}

// fileSize is the size the catalog gives a file: its own, or the total of the model when the model is that one file.
func fileSize(m Model, f ModelFile) int64 {
	if f.Size > 0 {
		return f.Size
	}
	if len(m.Files) == 1 {
		return m.SizeBytes
	}
	return 0
}

// Local is the model of id in the scan, if the folder has files of it.
func (l LocalFolder) Local(id string) (LocalModel, bool) {
	for _, m := range l.Models {
		if m.ID == id {
			return m, true
		}
	}
	return LocalModel{}, false
}

// bytes is what the files of the model that the folder has weigh (the ones that would be used).
func (m LocalModel) bytes() int64 {
	var n int64
	for _, f := range m.Files {
		if f.Status != LocalDiffers {
			n += f.Size
		}
	}
	return n
}
