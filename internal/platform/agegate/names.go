package agegate

// names.go: what a person called the file they uploaded. The server stores an upload under a name of its own (inicio.jpg, origen.mp4); a refusal has to
// say which photograph it is in the person's words. Only the name is kept, never a path, in a hidden file of the folder the upload is in.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// namesFile holds stored name -> original name. It has no extension a project lists as a source.
const namesFile = ".original-names"

const maxName = 200

var namesMu sync.Mutex

// CleanName is the file name alone of what a client sent: whatever path comes with it, of any system, is dropped. "" when nothing usable is left.
func CleanName(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) { // no line breaks, and no marks that turn the text around
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "")))
	if r := []rune(s); len(r) > maxName {
		ext := []rune(filepath.Ext(s))
		if len(ext) > 16 {
			ext = nil
		}
		s = string(r[:maxName-len(ext)]) + string(ext)
	}
	if s == "." || s == ".." {
		return ""
	}
	return s
}

func readNames(dir string) map[string]string {
	names := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(dir, namesFile)); err == nil {
		_ = json.Unmarshal(data, &names)
	}
	return names
}

// Called keeps what the person called the file stored at path; "" (or the stored name itself) forgets what was kept of it.
func Called(path, original string) error {
	namesMu.Lock()
	defer namesMu.Unlock()
	dir, stored := filepath.Dir(path), filepath.Base(path)
	names := readNames(dir)
	original = CleanName(original)
	if original == "" || original == stored {
		if _, had := names[stored]; !had {
			return nil
		}
		delete(names, stored)
	} else {
		names[stored] = original
	}
	data, err := json.Marshal(names)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, namesFile), data, 0o600)
}

// NameOf is the name a person knows the file at path by: the one they uploaded it with, or else the one it has.
func NameOf(path string) string {
	stored := filepath.Base(path)
	if n := CleanName(readNames(filepath.Dir(path))[stored]); n != "" {
		return n
	}
	return stored
}
