package folders

// mark.go: the mark .veritmo-folder says which installs use the folder. A models folder on a NAS can be used by several installs, and a folder
// that another install uses is not deleted without saying so (spec folder-choice, "A folder says who uses it").

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"veritmo/internal/platform/media"
)

const markNote = "Veritmo keeps files in this folder. If it is missing, Veritmo takes the folder for not being mounted. `installs` are the Veritmo installs that use it."

// Install is one install that uses a folder.
type Install struct {
	ID         string    `json:"id"`
	Host       string    `json:"host"`
	InstallDir string    `json:"install_dir"`
	Role       Role      `json:"role"`
	Since      time.Time `json:"since"`
	LastSeen   time.Time `json:"last_seen"`
}

// Mark is the content of .veritmo-folder. The first versions wrote a sentence and nothing else: that is read as a mark with no installs.
type Mark struct {
	Version  int       `json:"version"`
	Note     string    `json:"note"`
	Installs []Install `json:"installs"`
}

// InstallID is what names this install in a mark: the machine and the folder it is installed in.
func InstallID(host, installDir string) string {
	sum := sha256.Sum256([]byte(host + "\x00" + filepath.Clean(installDir)))
	return hex.EncodeToString(sum[:6])
}

// ReadMark reads the mark of dir. exists is false when there is none; err says it could not be read (a network folder that answers badly), so that who
// uses it cannot be known.
func ReadMark(dir string) (m Mark, exists bool, err error) {
	b, err := os.ReadFile(filepath.Join(dir, media.Marker))
	if errors.Is(err, os.ErrNotExist) {
		return Mark{}, false, nil
	}
	if err != nil {
		return Mark{}, false, err
	}
	if json.Unmarshal(b, &m) != nil {
		return Mark{Version: 0, Note: markNote}, true, nil // the older sentence
	}
	return m, true, nil
}

// RegisterUse adds the install to the mark of dir, or refreshes its last time, writing the file whole in one rename.
func RegisterUse(dir string, in Install, now time.Time) error {
	m, _, err := ReadMark(dir)
	if err != nil {
		return err
	}
	m.Version, m.Note = 1, markNote
	found := false
	for i := range m.Installs {
		if m.Installs[i].ID == in.ID && m.Installs[i].Role == in.Role {
			m.Installs[i].LastSeen, found = now, true
		}
	}
	if !found {
		in.Since, in.LastSeen = now, now
		m.Installs = append(m.Installs, in)
	}
	return writeMark(dir, m)
}

// ReleaseUse takes the install out of the mark of dir: the folder is no longer used by it.
func ReleaseUse(dir string, id string, role Role) error {
	m, exists, err := ReadMark(dir)
	if err != nil || !exists {
		return err
	}
	var kept []Install
	for _, i := range m.Installs {
		if !(i.ID == id && i.Role == role) {
			kept = append(kept, i)
		}
	}
	m.Installs = kept
	return writeMark(dir, m)
}

func writeMark(dir string, m Mark) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".veritmo-folder-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(append(b, '\n'))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(tmp)
		return werr
	}
	if err := os.Rename(tmp, filepath.Join(dir, media.Marker)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// OthersUsing lists the installs of the mark that are not id, for the role. known is false when the mark could not be read: who else uses the folder
// is then not known.
func OthersUsing(dir, id string, role Role) (others []Install, known bool) {
	m, _, err := ReadMark(dir)
	if err != nil {
		return nil, false
	}
	for _, i := range m.Installs {
		if i.ID != id && i.Role == role {
			others = append(others, i)
		}
	}
	return others, true
}
