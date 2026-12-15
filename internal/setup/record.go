package setup

// record.go: what an install put in the install folder, file by file, so that it can be taken out again. setup-state.json says what is finished (a
// fingerprint per item, to skip it next time); this says where it went. An uninstall reads only this and touches nothing it does not list.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"veritmo/internal/launcher"
)

// RecordFile is where Run writes the record, inside the install folder.
const RecordFile = "install-record.json"

// RecordedFile is a file an item put in place: its path relative to the install folder (slash-separated) and its size then. A file whose size is
// not the one recorded was changed afterwards, and an uninstall leaves it alone.
type RecordedFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// RecordedItem is what one item installed.
type RecordedItem struct {
	Files    []RecordedFile `json:"files"`
	Features []string       `json:"features,omitempty"`
	At       string         `json:"at"`
}

// Size is the bytes the item holds.
func (r RecordedItem) Size() int64 {
	var n int64
	for _, f := range r.Files {
		n += f.Size
	}
	return n
}

// RecordedServer is the server `veritmo setup` started for the install: what an uninstall needs to stop it first. Started is the start time of the
// process as the system reports it, so that a pid the system gave to another program later is not taken for it.
type RecordedServer struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port,omitempty"`
	Started string `json:"started,omitempty"`
}

// Record is the content of install-record.json.
type Record struct {
	Version int `json:"version"`
	// Device and Backend are the device the install was made for (see Choices): empty when it was automatic, which is also how a record from before the
	// choice existed reads.
	Device  string                  `json:"device,omitempty"`
	Backend string                  `json:"backend,omitempty"`
	Items   map[string]RecordedItem `json:"items"`
	// Verdicts is the verdict of every feature of the capability table for this machine as it was at the last install (feature id: yes, tight, no...). The management
	// screen evaluates the machine again and points out what fits now and did not then. A record from before they were kept has none, and nothing is pointed out.
	Verdicts map[string]string `json:"verdicts,omitempty"`
	Server   *RecordedServer   `json:"server,omitempty"`
	// Launchers are the icons the setup left outside the install folder (and the folder of icons inside it): the uninstall takes them away.
	Launchers []launcher.Entry `json:"launchers,omitempty"`
	// Registry is the entry of Windows' list of installed apps that the setup wrote (launcher.UninstallKey): its Uninstall button starts the uninstall. An
	// uninstall of everything takes it away; "" when there is none (any other system, or one made before it existed).
	Registry string `json:"registry,omitempty"`
	// SharedModels is the folder outside the install where its models live (models/ is a link to it: `veritmo setup --unattended --share-models`). Other installs
	// may use the same folder, so an uninstall leaves what is in it where it is.
	SharedModels string `json:"shared_models,omitempty"`
	// ServerOnly says the install was made as the server only (change add-server-only-install): its start script leaves the dashboard of the release out, and
	// what opens it is the management page. A record from before reads as a full install.
	ServerOnly bool `json:"server_only,omitempty"`
	// Preexisting are the top-level names that were in the folder before the first install (a folder that was not empty: ~/proyectos, a disk with things on
	// it). They are the person's and not Veritmo's data: an uninstall never lists them, so "with my data" cannot delete them. A later run keeps the list.
	Preexisting []string `json:"preexisting,omitempty"`
}

// preexistingIn lists the top-level names in dir that are not the setup's own (its files and its working folders): what the person had there.
func preexistingIn(dir string) []string {
	skip := map[string]bool{".partial": true, launcher.Folder: true}
	for _, f := range setupFiles {
		skip[f] = true
		skip[f+".tmp"] = true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !skip[e.Name()] {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// LoadRecord reads the record of an install folder; ok is false when there is none (an install of a version that did not write it).
func LoadRecord(dir string) (Record, bool) {
	rec := Record{Version: 1, Items: map[string]RecordedItem{}}
	b, err := os.ReadFile(filepath.Join(dir, RecordFile))
	if err != nil {
		return rec, false
	}
	var read Record
	if json.Unmarshal(b, &read) != nil || read.Items == nil {
		return rec, false
	}
	return read, true
}

// EnginesInstalled says whether the record holds an engine that comes in one variant for each device (sd and the music engine): their archives unpack to
// the same files, so the device of an install that has them cannot change without removing them.
func (r Record) EnginesInstalled() bool {
	for key := range r.Items {
		if strings.HasPrefix(key, "archive/sd/") || strings.HasPrefix(key, "archive/acestep/") {
			return true
		}
	}
	return false
}

// RecordedDeviceOf reads the device of the install in dir, and whether it is locked; nil when the folder holds no record.
func RecordedDeviceOf(dir string) *RecordedDevice {
	rec, ok := LoadRecord(dir)
	if !ok {
		return nil
	}
	return &RecordedDevice{Device: rec.Device, Backend: rec.Backend, Locked: rec.EnginesInstalled()}
}

func (r Record) save(dir string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, RecordFile+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, RecordFile)); err != nil {
		return err
	}
	registerInstall(dir)
	return nil
}

// placed collects the files an item puts in the install folder while it is installed. A nil *placed collects nothing.
type placed struct {
	base  string
	files []string
}

func (p *placed) add(abs string) {
	if p == nil {
		return
	}
	rel, err := filepath.Rel(p.base, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return // outside the install folder: not ours to record
	}
	p.files = append(p.files, filepath.ToSlash(rel))
}

// item turns what was collected into the record of the item, with the sizes the files have now.
func (p *placed) item(features []string) RecordedItem {
	it := RecordedItem{Features: features, At: time.Now().UTC().Format(time.RFC3339)}
	seen := map[string]bool{}
	for _, rel := range p.files {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		if fi, err := os.Lstat(filepath.Join(p.base, filepath.FromSlash(rel))); err == nil && !fi.IsDir() {
			it.Files = append(it.Files, RecordedFile{Path: rel, Size: fi.Size()})
		}
	}
	return it
}
