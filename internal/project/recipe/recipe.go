// Package recipe is the recipe a file made by Veritmo carries (spec generation-metadata, change embed-generation-recipe): what is needed to make the
// same item again, written inside the PNG or MP4 itself in three layers, like ComfyUI does with its workflow:
//
//   - "parameters": the A1111 / stable-diffusion.cpp text, so other tools read the prompt, the seed and the model too;
//   - "veritmo.dataset": the item's own dataset entry (what `veritmo export` writes for it);
//   - "veritmo.recipe": the full recipe in JSON.
//
// The package writes them (PNG iTXt chunks, MP4 tags through ffmpeg) and reads them back with the bounds of an untrusted file. It never writes a path, a
// user name, a host name or a token: see Redact.
package recipe

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// Version is the version of the recipe format this program writes.
const Version = 1

// The keys the three layers are stored under, in a PNG text chunk and, lower-cased with underscores, in a video tag.
const (
	KeyRecipe     = "veritmo.recipe"
	KeyDataset    = "veritmo.dataset"
	KeyParameters = "parameters"
)

// Bounds of a read (design D3): a key is at most 1 MiB written and 4 MiB once inflated; a recipe lists at most 2000 parts.
const (
	MaxEncoded  = 1 << 20
	MaxInflated = 4 << 20
	MaxParts    = 2000
)

// Metadata levels (design D4), from the most to the least written.
const (
	LevelFull    = "full"    // parameters, dataset and recipe
	LevelDataset = "dataset" // parameters and dataset
	LevelBasic   = "basic"   // parameters only
	LevelNone    = "none"    // nothing
)

// ValidLevel reports whether s is one of the metadata levels.
func ValidLevel(s string) bool {
	switch s {
	case LevelFull, LevelDataset, LevelBasic, LevelNone:
		return true
	}
	return false
}

// Recipe is `veritmo.recipe`, version 1.
type Recipe struct {
	V          int               `json:"v"`
	Veritmo    string            `json:"veritmo,omitempty"` // the version of the program that made it
	Mode       string            `json:"mode,omitempty"`    // video | images | ...
	Kind       string            `json:"kind"`              // picture | clip | video
	Project    *Project          `json:"project,omitempty"`
	Engine     string            `json:"engine,omitempty"`
	Model      *File             `json:"model,omitempty"`
	Settings   map[string]any    `json:"settings,omitempty"` // the item's resolved settings, after the defaults: making it again does not depend on the other installation's
	LoRAs      []LoRA            `json:"loras,omitempty"`
	References []Reference       `json:"references,omitempty"` // by content hash, never by path
	Files      []File            `json:"files,omitempty"`      // every model and support file it used (base names)
	Parts      []json.RawMessage `json:"parts,omitempty"`      // a join lists the recipes (or the hashes) of its inputs
	Licences   []string          `json:"licences,omitempty"`   // the ids of the licences of the models used
	OwnSong    *OwnSong          `json:"own_song,omitempty"`   // the song the person brought, which the video is made on: named, never embedded
	OwnVideo   *OwnVideo         `json:"own_video,omitempty"`  // the video the person brought, which the lyrics are drawn over (a lyric video): named, never embedded
	Adult      bool              `json:"adult,omitempty"`
	Note       string            `json:"note,omitempty"`
	Made       string            `json:"made,omitempty"` // UTC, RFC 3339
}

// OwnSong names a song the person brought (a track `own_song`): its title, the SHA-256 of its audio and its length. The audio itself is never in a recipe,
// and nothing can download it: whoever opens the file has to bring it.
type OwnSong struct {
	Title   string  `json:"title,omitempty"`
	SHA256  string  `json:"sha256"`
	Seconds float64 `json:"seconds,omitempty"`
}

// OwnVideo names a video the person brought (the picture of a lyric video, `own_video` of its project): its title, the SHA-256 of the file and its length. The
// video itself is never in a recipe, and nothing can download it: whoever opens the file has to bring it.
type OwnVideo struct {
	Title   string  `json:"title,omitempty"`
	SHA256  string  `json:"sha256"`
	Seconds float64 `json:"seconds,omitempty"`
}

// Project is the item's place in its project.
type Project struct {
	Name  string  `json:"name,omitempty"`
	Scene string  `json:"scene,omitempty"`
	Track string  `json:"track,omitempty"` // a song of a music project
	Piece string  `json:"piece,omitempty"` // a piece of the music-motion mode or a piece of a videoclip
	Model string  `json:"model,omitempty"` // a model of a 3D project
	Start float64 `json:"start,omitempty"`
	End   float64 `json:"end,omitempty"`
}

// File is a file by base name, with its SHA-256 when it is known.
type File struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256,omitempty"`
	Role   string `json:"role,omitempty"`
}

// LoRA is a LoRA used, with its weight and trigger word.
type LoRA struct {
	File    string  `json:"file"`
	SHA256  string  `json:"sha256,omitempty"`
	Weight  float64 `json:"weight,omitempty"`
	Trigger string  `json:"trigger,omitempty"`
	// Turbo says the LoRA is the one that makes the model run in few steps (MiniMax H3's).
	Turbo bool `json:"turbo,omitempty"`
}

// Reference is a picture or clip the item was made from, by the SHA-256 of its content.
type Reference struct {
	Role   string `json:"role"`
	SHA256 string `json:"sha256"`
	Kind   string `json:"kind,omitempty"`
}

// Blob is what a file carries: the raw text of each layer, found or not.
type Blob struct {
	Parameters string
	Dataset    string // JSON: the item's dataset tuples
	Recipe     string // JSON
	// Comfy is the API graph of a file made by ComfyUI (its "prompt" text), which Veritmo translates but never runs.
	Comfy string
	// Workflow is the editor graph ComfyUI keeps next to its API graph ("workflow"): it can list the addresses its models can be had at.
	Workflow string
	// Invoke and InvokeGraph are what InvokeAI writes in its pictures (`invokeai_metadata` and `invokeai_graph`, both JSON).
	Invoke, InvokeGraph string
}

// Empty reports whether the file carried none of the layers.
func (b Blob) Empty() bool {
	return b.Parameters == "" && b.Dataset == "" && b.Recipe == "" && b.Comfy == "" && b.Invoke == ""
}

// Texts is the blob as the keys it is written under; empty layers are left out.
func (b Blob) Texts() map[string]string {
	m := map[string]string{}
	if b.Parameters != "" {
		m[KeyParameters] = b.Parameters
	}
	if b.Dataset != "" {
		m[KeyDataset] = b.Dataset
	}
	if b.Recipe != "" {
		m[KeyRecipe] = b.Recipe
	}
	return m
}

// Build makes the blob a level of privacy allows: the recipe and the dataset are marshalled, the layers that level leaves out are not written. params is the
// A1111 text ("" for none) and dataset the item's dataset tuples as JSON ("" or nil for none). A recipe is redacted whatever the level.
func Build(level string, rec *Recipe, params string, dataset json.RawMessage) (Blob, error) {
	var b Blob
	switch level {
	case "", LevelFull, LevelDataset, LevelBasic:
	case LevelNone:
		return b, nil
	default:
		return b, fmt.Errorf("recipe: %q is not a metadata level (full, dataset, basic, none)", level)
	}
	b.Parameters = Redact(params)
	if level == "" || level == LevelFull || level == LevelDataset {
		if len(dataset) > 0 {
			b.Dataset = string(dataset)
		}
	}
	if level == "" || level == LevelFull {
		if rec != nil {
			r := *rec
			r.V = Version
			if r.Made == "" {
				r.Made = time.Now().UTC().Format(time.RFC3339)
			}
			Redact1(&r)
			raw, err := json.Marshal(r)
			if err != nil {
				return b, err
			}
			b.Recipe = string(raw)
		}
	}
	return b, nil
}

// Redact1 removes from a recipe what must never be written, whatever the level: every file name is reduced to its base name (no directory, no user name in
// a home folder), and a project name that looks like a path is dropped.
func Redact1(r *Recipe) {
	if r.Model != nil {
		r.Model.File = base(r.Model.File)
	}
	for i := range r.LoRAs {
		r.LoRAs[i].File = base(r.LoRAs[i].File)
	}
	for i := range r.Files {
		r.Files[i].File = base(r.Files[i].File)
	}
	if r.Project != nil && strings.ContainsAny(r.Project.Name, `/\`) {
		r.Project.Name = base(r.Project.Name)
	}
	for k, v := range r.Settings {
		r.Settings[k] = redactValue(v)
	}
}

// redactValue reduces any string that looks like a path inside settings to its base name.
func redactValue(v any) any {
	switch x := v.(type) {
	case string:
		return Redact(x)
	case map[string]any:
		for k, e := range x {
			x[k] = redactValue(e)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = redactValue(e)
		}
		return x
	}
	return v
}

// Redact reduces to their base name the words of a text that are an absolute path ("/home/me/models/x.gguf", "C:\Users\me\x.png", "~/x"): a prompt that
// says "/" in prose is left alone, only a token that starts like a path and has a separator after it.
func Redact(s string) string {
	if !strings.ContainsAny(s, `/\`) {
		return s
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return s
	}
	changed := false
	for i, w := range words {
		core := strings.Trim(w, `"'(),;`)
		if isPathWord(core) {
			words[i] = strings.Replace(w, core, base(core), 1)
			changed = true
		}
	}
	if !changed {
		return s
	}
	// the words were split on any space: keep the line breaks of the original when there were none lost
	if strings.ContainsAny(s, "\n") {
		return redactLines(s)
	}
	return strings.Join(words, " ")
}

func redactLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = Redact(l)
	}
	return strings.Join(lines, "\n")
}

func isPathWord(w string) bool {
	switch {
	case strings.HasPrefix(w, "/") && strings.Count(w, "/") >= 2 && !strings.HasPrefix(w, "//"):
		return true
	case strings.HasPrefix(w, "~/"):
		return true
	case len(w) > 3 && w[1] == ':' && (w[2] == '\\' || w[2] == '/'):
		return true
	case strings.HasPrefix(w, `\\`):
		return true
	}
	return false
}

func base(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	return path.Base(p)
}

// ---------------------------------------------------------------------------
// The value of a key in a tag: raw JSON when small, "deflate:<base64>" when not (a PNG iTXt chunk compresses by itself).
// ---------------------------------------------------------------------------

const deflatePrefix = "deflate:"

// EncodeValue is the text a layer is stored as in a tag: itself when under 2 KiB, otherwise its deflated base64 with a "deflate:" prefix.
func EncodeValue(s string) (string, error) {
	if len(s) < 2048 {
		return s, nil
	}
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(w, s); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	out := deflatePrefix + base64.StdEncoding.EncodeToString(buf.Bytes())
	if len(out) > MaxEncoded {
		return "", fmt.Errorf("recipe: the layer is %d bytes compressed, over the %d allowed", len(out), MaxEncoded)
	}
	return out, nil
}

// DecodeValue undoes EncodeValue, with the bounds of an untrusted file.
func DecodeValue(s string) (string, error) {
	if !strings.HasPrefix(s, deflatePrefix) {
		if len(s) > MaxInflated {
			return "", errors.New("recipe: the value is too large")
		}
		return s, nil
	}
	enc := s[len(deflatePrefix):]
	if len(enc) > MaxEncoded {
		return "", errors.New("recipe: the compressed value is too large")
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", fmt.Errorf("recipe: the compressed value is not base64: %w", err)
	}
	out, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(raw)), MaxInflated+1))
	if err != nil {
		return "", fmt.Errorf("recipe: the compressed value is damaged: %w", err)
	}
	if len(out) > MaxInflated {
		return "", errors.New("recipe: the value inflates to more than the bound")
	}
	return string(out), nil
}

// Parse reads the recipe layer of a blob with the checks of an untrusted input: a known or newer version is read for what is known (newer: Note says so),
// every string is bounded and the list of parts is capped.
func Parse(raw string) (*Recipe, error) {
	if raw == "" {
		return nil, errors.New("recipe: there is none")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	var r Recipe
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("recipe: not a recipe: %w", err)
	}
	if r.V < 1 {
		return nil, errors.New("recipe: it has no version")
	}
	if r.V > Version {
		r.Note = strings.TrimSpace(r.Note + fmt.Sprintf(" (made by a newer Veritmo: recipe v%d is read for what this version knows)", r.V))
	}
	if len(r.Parts) > MaxParts {
		return nil, fmt.Errorf("recipe: it lists %d parts, over the %d allowed", len(r.Parts), MaxParts)
	}
	Redact1(&r) // whatever it carries, no directory is followed or shown
	return &r, nil
}
