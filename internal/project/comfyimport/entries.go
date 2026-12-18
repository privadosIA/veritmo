package comfyimport

// entries.go: the report of an opened file as entries (the part, what it was, what the result lacks) and the counts of what was not translated that the
// person can save and send (change import-every-generator, design D5). The plain lines of Result.Report stay as they were; the entries are the same
// report read by a program, and Unknown holds only names the program defines (node classes, settings, extensions), never a prompt, a file or a path.

import (
	"sort"
	"strings"
)

// The kinds of a report entry.
const (
	// KindUntranslated is a part with no equivalent: the result will lack its effect.
	KindUntranslated = "untranslated"
	// KindApproximated is a part read in a way that is close to its meaning but not the same.
	KindApproximated = "approximated"
	// KindAsked is a part the file did not carry and the person has to give (a picture it started from).
	KindAsked = "asked"
)

// ReportEntry is one line of the report read as data.
type ReportEntry struct {
	// Part is the node, setting or extension it is about ("ADetailer face_yolov8n.pt", "KSamplerAdvanced").
	Part string `json:"part"`
	// What it was ("custom node", "node", "setting", "extension" ...); empty when the line does not say.
	What string `json:"what,omitempty"`
	// Effect is what the result will lack or how it will differ.
	Effect string `json:"effect"`
	Kind   string `json:"kind"`
}

// notAppliedPhrases mark a line written as a note that still says something has no effect on the result.
var notAppliedPhrases = []string{"not applied", "not read", "no Veritmo equivalent", "will not", "not translated", "is not used", "was not used"}

var askedPhrases = []string{"give it", "give them", "give the"}

var whatPrefixes = []string{"custom node ", "node ", "GGUF loader (custom node) "}

// Classify reads a report line as an entry. left says the line was written as one that makes the scene differ. ok is false for a line that only informs
// (how a clip is saved, a loader that was read): it is part of the report text and not an entry.
func Classify(msg string, left bool) (ReportEntry, bool) {
	part, rest := msg, ""
	if i := strings.Index(msg, ": "); i > 0 {
		part, rest = msg[:i], msg[i+2:]
	}
	e := ReportEntry{Part: part}
	for _, p := range whatPrefixes {
		if strings.HasPrefix(e.Part, p) {
			e.What, e.Part = strings.TrimSpace(p), strings.TrimPrefix(e.Part, p)
			break
		}
	}
	text := rest
	if text == "" {
		text = msg
	}
	switch {
	case containsAny(text, askedPhrases):
		e.Kind, e.Effect = KindAsked, text
	case strings.Contains(text, "approximated"):
		e.Kind = KindApproximated
		e.Effect = text
		if i := strings.Index(text, "approximated, "); i >= 0 {
			e.Effect = text[i+len("approximated, "):]
		}
	case strings.HasPrefix(text, "not translated, "):
		e.Kind, e.Effect = KindUntranslated, strings.TrimPrefix(text, "not translated, ")
	case left || containsAny(msg, notAppliedPhrases):
		e.Kind, e.Effect = KindUntranslated, text
	default:
		return ReportEntry{}, false
	}
	return e, true
}

func containsAny(s string, list []string) bool {
	for _, p := range list {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

// The kinds of thing that was not translated.
const (
	UnknownNode      = "node"
	UnknownSetting   = "setting"
	UnknownExtension = "extension"
	UnknownSampler   = "sampler"
)

// Unknown is a node class, setting, extension or sampler the file used that Veritmo has no equivalent for, with how many times it appeared.
type Unknown struct {
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// maxUnknownName is the longest name kept: a longer one is not a name the program defines.
const maxUnknownName = 80

// CountUnknown adds one to the count of a name that was not translated. A name that could hold something of the person's (a path, a line of text, a
// very long text) is not kept; the prompt, the file names and the values never get here, only names the programs define.
func (r *Result) CountUnknown(kind, name string) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxUnknownName || strings.ContainsAny(name, "/\\\n\t") {
		return
	}
	for i := range r.Unknown {
		if r.Unknown[i].Kind == kind && r.Unknown[i].Name == name {
			r.Unknown[i].Count++
			return
		}
	}
	r.Unknown = append(r.Unknown, Unknown{Kind: kind, Name: name, Count: 1})
	sort.SliceStable(r.Unknown, func(i, j int) bool {
		a, b := r.Unknown[i], r.Unknown[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Name < b.Name
	})
}

// AddEntry records the entry of a report line, if it has one.
func (r *Result) AddEntry(msg string, left bool) {
	if e, ok := Classify(msg, left); ok && len(r.Entries) < MaxReport {
		r.Entries = append(r.Entries, e)
	}
}
