package folders

// refs.go: absolute paths that name the old folder (spec folder-choice, "Paths that name the old folder are looked for and reported"). A path kept in a
// manifest, a scenes.yaml, a setting or a row of the database keeps working while the old folder is there and breaks when it is deleted.

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var textExt = map[string]bool{".yaml": true, ".yml": true, ".json": true, ".txt": true, ".md": true, ".srt": true, ".ass": true, ".vtt": true, ".html": true, ".htm": true, ".xml": true, ".csv": true, ".toml": true, ".ini": true, ".cfg": true, ".env": true, ".lrc": true, ".jsonl": true, ".log": true, ".js": true, ".css": true, ".svg": true}

const maxScanFile = 16 << 20

// Needles are the ways the old folder can be written in a text: as it is, with forward slashes, escaped for JSON and in the case-blind form.
func Needles(goos, old string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(old)
	add(strings.ReplaceAll(old, `\`, "/"))
	add(strings.ReplaceAll(old, `\`, `\\`))
	if goos == windows || goos == darwin {
		for _, n := range append([]string(nil), out...) {
			add(strings.ToLower(n))
		}
	}
	return out
}

// ScanReferences looks in the text files under roots (and, through db, in the database) for the old folder. A path that is the old folder followed by a
// separator, or by nothing, counts: /srv/a does not find /srv/ab. It stops after a while: it is a warning, not a proof.
func ScanReferences(goos, old string, roots []string, db func(needles []string) []Reference, within time.Duration) []Reference {
	needles := Needles(goos, old)
	deadline := time.Now().Add(within)
	byWhere := map[string]*Reference{}
	var order []string
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if time.Now().After(deadline) {
				return filepath.SkipAll
			}
			if d.IsDir() || !textExt[strings.ToLower(filepath.Ext(p))] {
				return nil
			}
			fi, e := d.Info()
			if e != nil || !fi.Mode().IsRegular() || fi.Size() > maxScanFile {
				return nil
			}
			b, e := os.ReadFile(p)
			if e != nil {
				return nil
			}
			n, ex := CountRefs(goos, string(b), needles)
			if n == 0 {
				return nil
			}
			key := p
			byWhere[key] = &Reference{Where: p, Count: n, Example: ex}
			order = append(order, key)
			return nil
		})
	}
	out := make([]Reference, 0, len(order))
	sort.Strings(order)
	for _, k := range order {
		out = append(out, *byWhere[k])
	}
	if db != nil {
		out = append(out, db(needles)...)
	}
	return out
}

// CountRefs counts the places of text that name one of the needles as a folder, and gives a piece of the first as the example.
func CountRefs(goos, text string, needles []string) (int, string) {
	count, example := 0, ""
	hay := text
	low := ""
	if goos == windows || goos == darwin {
		low = strings.ToLower(text)
	}
	for _, n := range needles {
		h := hay
		if low != "" && n == strings.ToLower(n) {
			h = low
		}
		from := 0
		for {
			i := strings.Index(h[from:], n)
			if i < 0 {
				break
			}
			at := from + i
			end := at + len(n)
			if end == len(h) || isBoundary(h[end]) {
				count++
				if example == "" {
					lo, hi := max(at-20, 0), min(end+40, len(text))
					example = strings.TrimSpace(strings.ReplaceAll(text[lo:hi], "\n", " "))
				}
			}
			from = end
		}
		if count > 0 {
			break // one form is enough: the others are the same place written another way
		}
	}
	return count, example
}

func isBoundary(c byte) bool {
	switch c {
	case '/', '\\', '"', '\'', ' ', '\n', '\r', '\t', ',', ';', ')', ']', '}', ':':
		return true
	}
	return false
}
