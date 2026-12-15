package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"veritmo/internal/platform/proc"
)

// An install that is running leaves a note, outside the install folder (in the user's configuration folder), so that another `veritmo setup`, another
// tab or the terminal can tell it is there, where its page is and stop it. The note is by install folder: one install at a time in each folder.
// A note whose process is gone (or whose pid now belongs to another program: the start time is checked) is not an install and is ignored.

// Active is one install that is running.
type Active struct {
	Dir     string `json:"dir"`
	PID     int    `json:"pid"`
	Started string `json:"started,omitempty"` // the start time of the process, to tell it from another program that got the pid later
	URL     string `json:"url,omitempty"`     // the page of the setup that runs it, without the token ("" when it has no address)
	Token   string `json:"token,omitempty"`   // what that page asks for; the note is readable only by the user
	At      string `json:"at"`
}

// ErrActive is the error of starting an install in a folder where another setup is already installing.
type ErrActive struct{ Active Active }

func (e ErrActive) Error() string {
	return fmt.Sprintf("another veritmo setup (pid %d) is already installing in %s", e.Active.PID, e.Active.Dir)
}

// activeRoot is the folder of the notes (a variable so that the tests use their own).
var activeRoot = func() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "veritmo", "setup-active")
}

func cleanDir(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return filepath.Clean(dir)
}

func activePath(dir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(cleanDir(dir))))
	return filepath.Join(activeRoot(), hex.EncodeToString(sum[:8])+".json")
}

// alive says whether the process of the note is still the one that wrote it.
func (a Active) alive() bool {
	return ownServerAlive(&RecordedServer{PID: a.PID, Started: a.Started})
}

func readActive(path string) (Active, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Active{}, false
	}
	var a Active
	if json.Unmarshal(b, &a) != nil || a.PID <= 0 {
		return Active{}, false
	}
	return a, true
}

// ActiveIn is the install that runs in dir, if there is one.
func ActiveIn(dir string) (Active, bool) {
	a, ok := readActive(activePath(dir))
	if !ok || !a.alive() {
		return Active{}, false
	}
	return a, true
}

// Actives are the installs that run now, anywhere, ordered by folder. The notes of processes that are gone are removed.
func Actives() []Active {
	entries, _ := os.ReadDir(activeRoot())
	var out []Active
	for _, e := range entries {
		path := filepath.Join(activeRoot(), e.Name())
		a, ok := readActive(path)
		if !ok || !a.alive() {
			_ = os.Remove(path)
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

// claimActive writes the note of this process for dir. When another process that is alive has one there it writes nothing and returns ErrActive.
// The returned function takes the note away (only if it is still this process's).
func claimActive(dir, url, token string) (func(), error) {
	path := activePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return func() {}, nil // without a place for the note the install goes on: the note is a help, not a condition
	}
	self := os.Getpid()
	a := Active{Dir: cleanDir(dir), PID: self, URL: url, Token: token, At: time.Now().UTC().Format(time.RFC3339)}
	if t, err := proc.StartTime(self); err == nil {
		a.Started = t.UTC().Format(time.RFC3339Nano)
	}
	b, _ := json.Marshal(a)
	for try := 0; try < 2; try++ {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, werr := f.Write(b)
			f.Close()
			if werr != nil {
				_ = os.Remove(path)
				return func() {}, nil
			}
			return func() {
				if cur, ok := readActive(path); ok && cur.PID == self {
					_ = os.Remove(path)
				}
			}, nil
		}
		cur, ok := readActive(path)
		if ok && cur.PID == self { // this process's own note (a retry after a cancel that did not finish releasing): it is replaced
			_ = os.Remove(path)
			continue
		}
		if ok && cur.alive() {
			return nil, ErrActive{Active: cur}
		}
		_ = os.Remove(path) // stale: its process is gone
	}
	return func() {}, nil
}

// CancelActive asks the setup that runs the install a to stop it (what it downloaded stays). It talks to that setup's own page, with its token.
func CancelActive(ctx context.Context, a Active) error {
	if a.URL == "" {
		return errors.New("that setup left no address to reach it")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.URL, "/")+"/setup/api/cancel", bytes.NewReader([]byte("{}")))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Setup-Token", a.Token)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the setup answered %d", resp.StatusCode)
	}
	return nil
}
