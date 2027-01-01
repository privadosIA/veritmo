package setup

import (
	"sort"
	"strings"
	"testing"
)

// textKeys reads the keys of the object literal that starts at the "{" after marker (top level only), in order. It knows strings, template strings, comments
// and nested braces, which is all the dictionaries of the page use.
func textKeys(src, marker string) []string {
	i := strings.Index(src, marker)
	if i < 0 {
		return nil
	}
	i += len(marker) - 1 // on the "{"
	depth, keys := 0, []string{}
	for ; i < len(src); i++ {
		c := src[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			for i++; i < len(src) && src[i] != c; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '{' || c == '[' || c == '(':
			depth++
		case c == '}' || c == ']' || c == ')':
			depth--
			if depth == 0 {
				return keys
			}
		case depth == 1 && (c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'):
			j := i
			for j < len(src) && (src[j] == '_' || src[j] == '$' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9') {
				j++
			}
			k := j
			for k < len(src) && src[k] == ' ' {
				k++
			}
			if k < len(src) && src[k] == ':' && (i == 0 || strings.ContainsRune(" \n\t,{", rune(src[i-1]))) {
				keys = append(keys, src[i:j])
			}
			i = j - 1
		}
	}
	return keys
}

// a key of the texts that is written twice in one language: the second silently replaces the first (09fa924b did it with whereTitle, and the page after the
// install came out with the title of another panel). Both languages must have the same keys too.
func TestThePageTexts_NoKeyIsRepeatedAndBothLanguagesHaveTheSameKeys(t *testing.T) {
	src := embedded(t, "GET", "/setup/setup.js").Body.String()
	dicts := map[string][]string{}
	for _, d := range []struct{ name, marker string }{{"es", "const T = {\n  es: {"}, {"en", ""}} {
		if d.marker == "" {
			continue
		}
		dicts[d.name] = textKeys(src, "const T = {\n  es: {")
	}
	// the English dictionary starts at the first "  en: {" after the Spanish one
	enAt := strings.Index(src, "\n  en: {")
	dicts["en"] = textKeys(src[enAt:], "\n  en: {")
	for name, keys := range dicts {
		if len(keys) < 100 {
			t.Fatalf("the %s dictionary was not read (%d keys)", name, len(keys))
		}
		seen := map[string]bool{}
		for _, k := range keys {
			if seen[k] {
				t.Errorf("%s: the key %q is written twice: the second one replaces the first", name, k)
			}
			seen[k] = true
		}
	}
	diff := func(a, b []string) []string {
		in := map[string]bool{}
		for _, k := range b {
			in[k] = true
		}
		var out []string
		for _, k := range a {
			if !in[k] {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out
	}
	if d := diff(dicts["es"], dicts["en"]); len(d) > 0 {
		t.Errorf("keys only in Spanish: %v", d)
	}
	if d := diff(dicts["en"], dicts["es"]); len(d) > 0 {
		t.Errorf("keys only in English: %v", d)
	}
}
