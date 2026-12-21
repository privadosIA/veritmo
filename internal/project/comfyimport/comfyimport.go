// Package comfyimport translates a ComfyUI workflow into a Veritmo scene.
//
// The input is the API-format graph (what the PNG text key "prompt" holds): an object of nodes keyed by id, each with a class_type and its inputs, where
// a link is ["<node id>", <output index>] and anything else is a literal. Nothing is executed and no ComfyUI code is used: the graph is walked back
// from its output node and every node type that matters is read by pattern from a table (see tables.go). What the table does not cover (custom
// nodes, ControlNet, IP-Adapter, regional prompts, hires passes ...) is listed in Result.Report by class and title, and Result.Differs says that the
// scene will not give the same picture.
//
// The graph is untrusted: its size, the nodes, the text, the numbers and the file names are all bounded, cycles are cut by a visited set, and nothing
// panics (a graph that breaks a bound or is not an API graph is an error).
package comfyimport

import (
	"errors"
	"fmt"
	"strconv"
	"unicode/utf8"

	"veritmo/internal/project/config"
)

// Bounds of a translation.
const (
	// MaxNodes is the most nodes of a graph.
	MaxNodes = 2000
	// MaxJSONBytes is the longest graph text read.
	MaxJSONBytes = 4 << 20
	// MaxTextBytes clips a prompt.
	MaxTextBytes = 20000
	// MaxNameBytes clips a file name.
	MaxNameBytes = 255
	// MaxReport is the most lines of the report; the rest is counted in its last line.
	MaxReport = 100
	// maxLoRAs is the most LoRAs read from a chain.
	maxLoRAs = 32
)

// Errors of Translate. They can be told apart with errors.Is.
var (
	// ErrTooLarge is a graph text longer than MaxJSONBytes.
	ErrTooLarge = errors.New("comfyimport: the workflow is larger than 4 MiB")
	// ErrTooManyNodes is a graph of more than MaxNodes nodes.
	ErrTooManyNodes = errors.New("comfyimport: the workflow has more than 2000 nodes")
	// ErrNotComfy is a text that is not a ComfyUI API graph.
	ErrNotComfy = errors.New("comfyimport: not a ComfyUI API graph")
)

// The two kinds of result.
const (
	KindPicture = "picture"
	KindClip    = "clip"
)

// The roles of a ModelRef.
const (
	RoleCheckpoint     = "checkpoint"
	RoleDiffusionModel = "diffusion_model"
	RoleTextEncoder    = "text_encoder"
	RoleVAE            = "vae"
	RoleLoRA           = "lora"
	RoleUpscale        = "upscale"
	RoleClipVision     = "clip_vision"
)

// The roles of an InputRef.
const (
	RoleInitImage  = "init_image"
	RoleFirstFrame = "first_frame"
	RoleLastFrame  = "last_frame"
	// RoleInputVideo is a video the workflow loads (Video Helper Suite) and RoleInputPictures a folder of frames; RoleReference is a picture an IP-Adapter
	// takes as the reference.
	RoleInputVideo    = "input_video"
	RoleInputPictures = "input_pictures"
	RoleReference     = "reference"
)

// Result is what a graph says, in Veritmo's terms.
//
// The picture settings are written twice on purpose: in Defaults (the project's resolution, steps and sampler, the model or model set) and in the
// scene's own Render (the numbers of this one picture, with the cfg scale, which Defaults has no field for outside a model set). A clip's settings
// are in Defaults.Animate. Files the graph loads (the input pictures) are never put in the scene: the caller asks the user for them (Inputs) and
// sets Scene.InitImage or Scene.Image itself.
type Result struct {
	Scene    config.Scene    `json:"scene"`
	Defaults config.Defaults `json:"defaults"`
	// Kind is KindPicture or KindClip.
	Kind string `json:"kind"`
	// Models is every model file the graph names (base names only), in node order.
	Models []ModelRef `json:"models"`
	// Inputs is the pictures the graph loads: their files are not in the workflow.
	Inputs []InputRef `json:"inputs"`
	// Report is what was not translated, by node class and title, and the notes about what was read in a different way.
	Report []string `json:"report"`
	// Entries is the report read as data: each part, what it was and what the result lacks (see Classify).
	Entries []ReportEntry `json:"entries,omitempty"`
	// Unknown counts the node classes, settings and extensions that were not translated; it is what the person can save and send (see recipeimport.Untranslated).
	Unknown []Unknown `json:"unknown,omitempty"`
	// Differs is true when something was left out: the scene will not give the same result.
	Differs bool `json:"differs"`
}

// ModelRef is one model file a graph names.
type ModelRef struct {
	// Role is one of the Role constants above.
	Role string `json:"role"`
	// File is the file name alone: a directory part is never kept.
	File string `json:"file"`
	// Folder is the ComfyUI models folder the loader implies ("checkpoints", "loras", ...).
	Folder string `json:"folder,omitempty"`
	// SHA256, AutoV2 (the first 10 hex characters of the SHA-256, as A1111 shows it) and ShortHash (another prefix of 8 to 63 characters) are the hashes the
	// file gave for the model, and CivitaiVersionID the Civitai version it names: they find the model when its name differs from the installed file's.
	SHA256           string `json:"sha256,omitempty"`
	AutoV2           string `json:"autov2,omitempty"`
	ShortHash        string `json:"short_hash,omitempty"`
	CivitaiVersionID int64  `json:"civitai_version_id,omitempty"`
	// Matched says how the model was found among the installed files when its name was not theirs ("sha256", "autov2" or "short_hash"); File is then the
	// installed file's name.
	Matched string `json:"matched,omitempty"`
}

// InputRef is a picture the graph loads (LoadImage). The file is not in the workflow: the caller asks for it.
type InputRef struct {
	// Role is RoleInitImage, RoleFirstFrame or RoleLastFrame.
	Role string `json:"role"`
	// Name is the file name alone, as the graph wrote it.
	Name string `json:"name"`
}

// Translate reads a ComfyUI API graph and turns it into a Veritmo scene. It returns an error when the text is over the bounds or is not an API graph;
// a graph with nothing translatable is a Result with an empty scene and a report.
func Translate(graph []byte) (res *Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, fmt.Errorf("comfyimport: internal error: %v", r)
		}
	}()
	var notes []string
	if IsEditorFormat(graph) {
		// The editor format is converted to the API graph first, so that a workflow opens exactly as its API export would.
		if graph, notes, err = ConvertEditor(graph); err != nil {
			return nil, err
		}
		if string(graph) == "{}" {
			// Nodes that are only plumbing, or none at all: there is nothing to read, and that is said, not refused.
			return &Result{Kind: KindPicture, Models: []ModelRef{}, Inputs: []InputRef{}, Report: append(notes, "the workflow has no node that makes anything Veritmo can read"), Differs: true}, nil
		}
	}
	g, err := parseGraph(graph)
	if err != nil {
		return nil, err
	}
	t := &translator{
		g:    g,
		seen: map[string]bool{},
		res:  &Result{Kind: KindPicture, Models: []ModelRef{}, Inputs: []InputRef{}, Report: []string{}},
	}
	for _, n := range notes {
		t.left("%s", n)
	}
	t.run()
	t.finish()
	return t.res, nil
}

// clipText cuts s to max bytes at a rune boundary and drops the control characters other than newline and tab.
func clipText(s string, max int) string {
	if !utf8.ValidString(s) {
		s = string([]rune(s))
	}
	out := make([]rune, 0, len(s))
	size := 0
	for _, r := range s {
		if r < 0x20 && r != '\n' && r != '\t' || r == 0x7f {
			continue
		}
		n := utf8.RuneLen(r)
		if size+n > max {
			break
		}
		size += n
		out = append(out, r)
	}
	return string(out)
}

// fmtNum is a number in a report line.
func fmtNum(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }
