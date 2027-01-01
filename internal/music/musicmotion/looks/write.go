package looks

// The code of a scene, written from its plan by a fixed rule. A model plans the film and never writes code.

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func quote(s string) string {
	b, _ := json.Marshal(s) // json writes < and > as escapes, so a word cannot leave the page's script
	return string(b)
}

// wordFor is the word of a text that an object is the thing of.
func wordFor(look, text, object string) string {
	for _, w := range plainWords(text) {
		if drawingOf(look, w) == object {
			return w
		}
	}
	return ""
}

// appears is when a piece comes in: at the word that names it, among what is read and else among what is sung. Empty when no word does.
func appears(look string, s PlanScene, object string) string {
	if w := wordFor(look, s.ReadText(), object); w != "" {
		return "scene.when(" + quote(w) + ")"
	}
	if s.Says == nil {
		return ""
	}
	if w := wordFor(look, s.Text(), object); w != "" {
		for _, sung := range s.sung() {
			if slices.Equal(plainWords(sung.Text), []string{w}) {
				return fmt.Sprintf("%.2f", sung.Start-s.Start)
			}
		}
	}
	return ""
}

// RuleCode is the scene of a plan written by the fixed rule: its pieces, each doing its gesture at its word, the shot, the join and the words
// with the large one.
func RuleCode(look string, s PlanScene) string {
	var b strings.Builder
	fmt.Fprintf(&b, "look.shot({name: %s, main: 'm'%s});\n", quote(s.Shot), map[bool]string{true: ", word: " + quote(s.Word), false: ""}[s.Word != ""])
	for i, o := range s.Objects {
		var extra []string
		id := fmt.Sprintf("o%d", i)
		if i == 0 {
			id = "m"
			extra = append(extra, "role: 'main'")
		} else {
			extra = append(extra, map[bool]string{true: "role: 'side'", false: "role: 'small'"}[i < 3])
		}
		if at := appears(look, s, o); at != "" {
			extra = append(extra, "in: "+at)
		}
		if a := s.Acts[o]; a != "" {
			extra = append(extra, "act: "+quote(a))
		}
		if o == Figure {
			extra = append(extra, "does: "+quote(s.Does))
		}
		if o == "house" {
			extra = append(extra, "lit: 0")
		}
		fmt.Fprintf(&b, "look.shape({id: '%s', name: %s, %s});\n", id, quote(o), strings.Join(extra, ", "))
		if i == 0 && o == Figure && s.Pair {
			fmt.Fprintf(&b, "look.shape({id: 'p', name: %s, does: %s, role: 'side'});\n", quote(o), quote(s.Does))
		}
	}
	if len(s.Read()) > 0 {
		options := "{}"
		if s.Word != "" {
			options = "{accent: " + quote(s.Word) + ", big: {}}"
		}
		fmt.Fprintf(&b, "var keyed = false;\nscene.lines.forEach(function (line) {\n  var has = !keyed && line.words.some(function (w) { return w.text.toLowerCase().indexOf(%s) === 0; });\n  if (has) keyed = true;\n  look.words(line, has ? %s : {});\n});\n",
			quote(map[bool]string{true: s.Word, false: "\x00"}[s.Word != ""]), options)
	}
	return b.String()
}
