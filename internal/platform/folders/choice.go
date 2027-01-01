package folders

// choice.go: what the person chose, kept next to the database (spec folder-choice). It is read before the database is opened, so it cannot live in it.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ChoiceFile is the name of the file, next to the database.
const ChoiceFile = "folders-choice.json"

// ChoicePath is where the choice is kept for a database at dbPath.
func ChoicePath(dbPath string) string { return filepath.Join(filepath.Dir(dbPath), ChoiceFile) }

// Pick is the folder chosen for one role.
type Pick struct {
	Dir string `json:"dir"`
	// Layout is how the projects are kept (Media only): links into a media folder, or the projects folder moved whole where links cannot be made.
	Layout Layout    `json:"layout,omitempty"`
	Since  time.Time `json:"since"`
}

// Choice is the file.
type Choice struct {
	Version int   `json:"version"`
	Models  *Pick `json:"models,omitempty"`
	Media   *Pick `json:"media,omitempty"`
	// Previous are the folders before the last change of each role: going back is a change to them.
	Previous map[Role]string `json:"previous,omitempty"`
}

// ReadChoice reads the file; a file that is not there is an empty choice. A file that cannot be understood is an error and an empty choice: the
// server starts with what the flags and variables say rather than not starting.
func ReadChoice(dbPath string) (Choice, error) {
	b, err := os.ReadFile(ChoicePath(dbPath))
	if errors.Is(err, os.ErrNotExist) {
		return Choice{Version: 1}, nil
	}
	if err != nil {
		return Choice{Version: 1}, err
	}
	var c Choice
	if err := json.Unmarshal(b, &c); err != nil {
		return Choice{Version: 1}, fmt.Errorf("%s cannot be read, its choice is ignored: %w", ChoicePath(dbPath), err)
	}
	c.Version = 1
	return c, nil
}

// Write keeps the choice: a temporary file in the same folder, then a rename, so a cut leaves the old file or the new one and never half of one.
func (c Choice) Write(dbPath string) error {
	c.Version = 1
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	path := ChoicePath(dbPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".folders-choice-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.Write(append(b, '\n'))
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(tmp)
		return werr
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Set puts dir as the choice for the role and keeps the one it replaces as the previous.
func (c *Choice) Set(role Role, dir string, layout Layout, now time.Time) {
	pk := &Pick{Dir: dir, Layout: layout, Since: now}
	var old string
	switch role {
	case Models:
		if c.Models != nil {
			old = c.Models.Dir
		}
		c.Models = pk
	case Media:
		if c.Media != nil {
			old = c.Media.Dir
		}
		c.Media = pk
	}
	if old != "" && old != dir {
		if c.Previous == nil {
			c.Previous = map[Role]string{}
		}
		c.Previous[role] = old
	}
}
