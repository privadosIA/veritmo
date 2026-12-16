// Package bridge is what the page inside the desktop window may ask of the app (openspec add-desktop-app, D4): to pick a folder with the system's dialog, to
// open a link in the system browser and to save a file with the system's save dialog. The page posts one JSON message; the app answers by running
// `window.veritmoDesktopReply(id, result)` in it. It has no window and no CGO: the app gives it a Host that does the native things.
//
// Only the page of the program the app started may ask (its own loopback origin), and only for these three things: a page that came from anywhere else, or a
// message that is not one of them, gets no answer and nothing is done.
package bridge

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
)

// Host does the native side.
type Host interface {
	// PickFolder shows the folder dialog starting at start ("" when it has none) and returns the folder, or "" if the person cancelled.
	PickFolder(start string) (string, error)
	// OpenExternal opens an address in the system browser.
	OpenExternal(address string) error
	// SaveFile shows the save dialog with the suggested name and writes data where the person says; it returns the path, or "" if they cancelled.
	SaveFile(name string, data []byte) (string, error)
}

// MaxFile is the biggest file the page may ask to save: a report is a few hundred KB.
const MaxFile = 20 << 20

type request struct {
	V     int    `json:"v"`
	ID    int    `json:"id"`
	Cmd   string `json:"cmd"`
	Start string `json:"start"`
	URL   string `json:"url"`
	Name  string `json:"name"`
	Data  string `json:"data"` // base64
}

// Handle answers one message from the page. origin is where it came from and allowed the only origin that may ask (scheme://host:port of the program the app
// started). It returns the JavaScript to run in the page with the answer, and false when there is nothing to answer (a foreign origin, a message that is not
// ours): those are ignored without a word.
func Handle(h Host, allowed, origin, message string) (js string, ok bool) {
	if allowed == "" || origin != allowed {
		return "", false
	}
	var r request
	if err := json.Unmarshal([]byte(message), &r); err != nil || r.V != 1 || r.ID <= 0 {
		return "", false
	}
	var result map[string]any
	switch r.Cmd {
	case "pickFolder":
		p, err := h.PickFolder(r.Start)
		result = answer(map[string]any{"path": p, "cancelled": err == nil && p == ""}, err)
	case "openExternal":
		if err := checkExternal(r.URL); err != nil {
			result = map[string]any{"error": err.Error()}
		} else {
			result = answer(map[string]any{"opened": true}, h.OpenExternal(r.URL))
		}
	case "saveFile":
		name, data, err := checkFile(r.Name, r.Data)
		if err != nil {
			result = map[string]any{"error": err.Error()}
		} else {
			p, err := h.SaveFile(name, data)
			result = answer(map[string]any{"path": p, "cancelled": err == nil && p == ""}, err)
		}
	default:
		return "", false
	}
	b, _ := json.Marshal(result)
	return "window.veritmoDesktopReply && window.veritmoDesktopReply(" + itoa(r.ID) + "," + string(b) + ")", true
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func answer(ok map[string]any, err error) map[string]any {
	if err != nil {
		return map[string]any{"error": err.Error()}
	}
	return ok
}

// checkExternal lets through only web addresses: never a file, a script or an app's own scheme.
func checkExternal(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("only http and https addresses are opened")
	}
	return nil
}

// checkFile makes the name a plain file name (the dialog chooses the folder) and decodes the content.
func checkFile(name, b64 string) (string, []byte, error) {
	name = filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	if name == "" || name == "." || name == ".." || name == "/" {
		name = "veritmo-report.json"
	}
	if len(name) > 120 {
		name = name[len(name)-120:]
	}
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return "", nil, errors.New("the content is not base64")
	}
	if len(data) > MaxFile {
		return "", nil, errors.New("the file is too big")
	}
	return name, data, nil
}
