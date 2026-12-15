package setup

// tone_test.go: the guard of the voice of the installation (openspec add-installation-humor, docs/TONE.md). The texts that carry a joke are in docs/tone-catalogue.json; here
// they are checked: both languages exist, the English is not a copy of the Spanish, the phrase is really in the file, and no serious text (an error, a removal, a licence)
// holds one. The dictionaries of the setup page must have the same keys in both languages.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type toneEntry struct {
	ID   string `json:"id"`
	File string `json:"file"`
	Kind string `json:"kind"`
	ES   string `json:"es"`
	EN   string `json:"en"`
}

type toneCatalogue struct {
	Entries []toneEntry `json:"entries"`
	Serious struct {
		SetupKeys        []string `json:"setup_keys"`
		ScriptErrorFiles []string `json:"script_error_files"`
		GoErrorFiles     []string `json:"go_error_files"`
	} `json:"serious"`
}

func repoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return string(b)
}

func loadTone(t *testing.T) toneCatalogue {
	t.Helper()
	var c toneCatalogue
	if err := json.Unmarshal([]byte(repoFile(t, "docs/tone-catalogue.json")), &c); err != nil {
		t.Fatalf("docs/tone-catalogue.json: %v", err)
	}
	if len(c.Entries) == 0 {
		t.Fatal("the catalogue of jokes is empty")
	}
	return c
}

// parseDict reads the T = { es: {...}, en: {...} } dictionary of setup.js into lang → key → the text of its value. It follows quotes, comments and brackets, nothing more.
func parseDict(t *testing.T, src string) map[string]map[string]string {
	t.Helper()
	start := strings.Index(src, "const T = {")
	if start < 0 {
		t.Fatal("setup.js has no `const T = {`")
	}
	out := map[string]map[string]string{}
	var lang, key string
	valStart, depth := 0, 0
	isIdent := func(c byte) bool {
		return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
	}
	i := start + len("const T = ")
	for ; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '\'' || c == '"' || c == '`':
			j := i + 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			i = j
		case isIdent(c) && (depth == 1 || depth == 2) && (i == 0 || !isIdent(src[i-1])):
			j := i
			for j < len(src) && isIdent(src[j]) {
				j++
			}
			k := j
			for k < len(src) && (src[k] == ' ' || src[k] == '\t') {
				k++
			}
			if k < len(src) && src[k] == ':' {
				if depth == 1 {
					lang = src[i:j]
					out[lang] = map[string]string{}
				} else {
					key, valStart = src[i:j], k+1
				}
			}
			i = j - 1
		case c == '{' || c == '[':
			depth++
		case c == ',' && depth == 2 && key != "":
			out[lang][key] = strings.TrimSpace(src[valStart:i])
			key = ""
		case c == '}' || c == ']':
			if depth == 2 && key != "" {
				out[lang][key] = strings.TrimSpace(src[valStart:i])
				key = ""
			}
			depth--
			if depth == 0 {
				return out
			}
		}
	}
	return out
}

func TestTone_EveryJokeExistsInBothLanguagesAndInItsFile(t *testing.T) {
	cat := loadTone(t)
	files := map[string]string{}
	seen := map[string]bool{}
	for _, e := range cat.Entries {
		if e.ID == "" || seen[e.ID] {
			t.Errorf("the id %q is empty or repeated", e.ID)
		}
		seen[e.ID] = true
		if strings.TrimSpace(e.ES) == "" || strings.TrimSpace(e.EN) == "" {
			t.Errorf("%s: it needs a Spanish and an English text", e.ID)
			continue
		}
		if e.ES == e.EN {
			t.Errorf("%s: the English is a copy of the Spanish: a joke is written for each language", e.ID)
		}
		src, ok := files[e.File]
		if !ok {
			src = repoFile(t, e.File)
			files[e.File] = src
		}
		if !strings.Contains(src, e.ES) {
			t.Errorf("%s: the Spanish phrase %q is not in %s (the catalogue went stale, or the text changed)", e.ID, e.ES, e.File)
		}
		if !strings.Contains(src, e.EN) {
			t.Errorf("%s: the English phrase %q is not in %s", e.ID, e.EN, e.File)
		}
	}
}

func TestTone_TheDictionariesOfTheSetupPageHaveTheSameKeys(t *testing.T) {
	d := parseDict(t, repoFile(t, "internal/setup/web/setup.js"))
	var es, en []string
	for k := range d["es"] {
		es = append(es, k)
	}
	for k := range d["en"] {
		en = append(en, k)
	}
	if len(es) < 50 || len(en) < 50 {
		t.Fatalf("the parser read %d Spanish and %d English keys: it is lost", len(es), len(en))
	}
	sort.Strings(es)
	sort.Strings(en)
	inEN := map[string]bool{}
	for _, k := range en {
		inEN[k] = true
	}
	inES := map[string]bool{}
	for _, k := range es {
		inES[k] = true
	}
	for _, k := range es {
		if !inEN[k] {
			t.Errorf("the key %q is in Spanish and not in English", k)
		}
	}
	for _, k := range en {
		if !inES[k] {
			t.Errorf("the key %q is in English and not in Spanish", k)
		}
	}
}

func TestTone_NoSeriousTextOfTheSetupPageHoldsAJoke(t *testing.T) {
	cat := loadTone(t)
	d := parseDict(t, repoFile(t, "internal/setup/web/setup.js"))
	for _, key := range cat.Serious.SetupKeys {
		for lang, jokes := range map[string]func(toneEntry) string{"es": func(e toneEntry) string { return e.ES }, "en": func(e toneEntry) string { return e.EN }} {
			text, ok := d[lang][key]
			if !ok {
				t.Errorf("the serious key %q is not in the %s dictionary (a typo in the catalogue, or the key was renamed)", key, lang)
				continue
			}
			for _, e := range cat.Entries {
				if strings.Contains(text, jokes(e)) {
					t.Errorf("%s/%s is a serious text and holds the joke %s", lang, key, e.ID)
				}
			}
		}
	}
}

var errorLine = regexp.MustCompile(`\b(die|usage_error)\b\s+["']|>&2`)

func TestTone_NoErrorOfTheScriptsHoldsAJoke(t *testing.T) {
	cat := loadTone(t)
	for _, f := range cat.Serious.ScriptErrorFiles {
		for n, line := range strings.Split(repoFile(t, f), "\n") {
			if !errorLine.MatchString(line) {
				continue
			}
			for _, e := range cat.Entries {
				if strings.Contains(line, e.ES) || strings.Contains(line, e.EN) {
					t.Errorf("%s:%d is an error and holds the joke %s", f, n+1, e.ID)
				}
			}
		}
	}
}

var goErrorLine = regexp.MustCompile(`fatal:|✗|ExitError|\(stderr|errors\.New|fmt\.Errorf`)

func TestTone_NoErrorOfTheCommandsHoldsAJoke(t *testing.T) {
	cat := loadTone(t)
	for _, f := range cat.Serious.GoErrorFiles {
		for n, line := range strings.Split(repoFile(t, f), "\n") {
			if !goErrorLine.MatchString(line) {
				continue
			}
			for _, e := range cat.Entries {
				if strings.Contains(line, e.ES) || strings.Contains(line, e.EN) {
					t.Errorf("%s:%d is an error and holds the joke %s", f, n+1, e.ID)
				}
			}
		}
	}
}
