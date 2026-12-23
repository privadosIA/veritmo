package config

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// SceneReferences are the files that guide an animated scene made with MiniMax H3's references bundle (Ref2VA), all
// of them in the project's sources folder and in the order the engine takes them. The scene's own picture (`image`) is
// reference picture 1, and Images are the others.
type SceneReferences struct {
	Images []string `yaml:"images,omitempty" json:"images,omitempty"`
	Videos []string `yaml:"videos,omitempty" json:"videos,omitempty"`
	Audios []string `yaml:"audios,omitempty" json:"audios,omitempty"`
}

// Empty reports whether there is no reference at all.
func (r *SceneReferences) Empty() bool {
	return r == nil || len(r.Images)+len(r.Videos)+len(r.Audios) == 0
}

// referenceAudioExts are the audio formats a reference audio can come in (ffmpeg brings it to what the engine reads).
var referenceAudioExts = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".aac": true, ".ogg": true, ".flac": true}

// ValidReferenceAudioName reports whether name can be a reference audio: a plain audio file name.
func ValidReferenceAudioName(name string) bool {
	return sourceNamePattern.MatchString(name) && referenceAudioExts[strings.ToLower(filepath.Ext(name))]
}

// UsesFirstAndLastFrame says whether the engine reads the scene's picture as the first frame and takes a last one
// (MiniMax H3 with its first-frame bundle, and LTX 2.3).
func (a Animate) UsesFirstAndLastFrame() bool {
	return (a.IsMiniMaxH3() && a.FirstFrame) || a.IsLTX()
}

// UsesReferences says whether the engine takes references (MiniMax H3 with its references bundle).
func (a Animate) UsesReferences() bool { return a.IsMiniMaxH3() && !a.FirstFrame }

// validateSceneInputs checks the last picture and the references of an animated scene: the engine that takes them,
// the scene picture they hang from, the mixes that cannot be, and that every file exists with the right type.
func (c *Config) validateSceneInputs(s Scene, statPath func(string) string) []error {
	refs := s.References
	if s.EndImage == "" && refs.Empty() {
		return nil
	}
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, args...)...))
	}
	exists := func(field, name string, ok func(string) bool, kind string) {
		switch {
		case !ok(name):
			bad("%s %q must be the name of %s, not a path", field, name, kind)
		default:
			if _, err := os.Stat(statPath(filepath.Join(SourcesSubdir, name))); err != nil {
				bad("%s %q not found in %s", field, name, SourcesSubdir)
			}
		}
	}
	if !s.Animate {
		bad("end_image and references only work in an animated scene (animate: true)")
	}
	if s.Image == "" {
		bad("end_image and references need the scene's own picture (image): it is the first frame, or reference picture 1")
	}
	if s.EndImage != "" && !refs.Empty() {
		bad("end_image and references cannot be combined: they are different bundles of the engine")
	}
	if a := c.Defaults.Animate; a != nil && s.Animate {
		if s.EndImage != "" && !a.UsesFirstAndLastFrame() {
			bad("end_image needs minimax-h3 with first_frame or ltx-2.3 (engine is %q)", a.Engine)
		}
		if !refs.Empty() && !a.UsesReferences() {
			bad("references need minimax-h3 without first_frame (engine is %q)", a.Engine)
		}
	}
	if s.EndImage != "" {
		exists("end_image", s.EndImage, ValidImageName, "a .png, .jpg, .jpeg or .webp file")
	}
	if refs != nil {
		for _, n := range refs.Images {
			exists("references.images", n, ValidImageName, "a .png, .jpg, .jpeg or .webp file")
		}
		for _, n := range refs.Videos {
			exists("references.videos", n, ValidClipName, "an .mp4, .mov, .webm or .mkv file")
		}
		for _, n := range refs.Audios {
			exists("references.audios", n, ValidReferenceAudioName, "an .mp3, .wav, .m4a, .aac, .ogg or .flac file")
		}
	}
	return errs
}

// SceneByID is the scene with that id and its position, or false.
func (c *Config) SceneByID(id string) (Scene, int, bool) {
	for i, s := range c.Scenes {
		if s.ID == id {
			return s, i, true
		}
	}
	return Scene{}, -1, false
}

// ContinuationFrame is the index, in the clip of scene prev, of the frame a scene that depends on it starts from: the one that comes right after the
// last frame prev shows, so that the two are one shot (the difference between the last frame shown and the first of the next scene is that of two
// consecutive frames of a clip). A scene of a known length (silence_seconds) shows round(length * clip speed * fps) frames of its clip; the frame after
// them is used when the clip has it, the last one otherwise. A narrated scene's length is not known before it runs: it gives the last frame.
func (c *Config) ContinuationFrame(prev Scene) int {
	if c.Defaults.Animate == nil {
		return 0
	}
	a := c.Defaults.Animate.ForScene(prev)
	last := a.Frames - 1
	if last < 0 {
		return 0
	}
	if !prev.IsSilent() {
		return last
	}
	speed := 1.0
	if prev.ClipSpeed != nil && *prev.ClipSpeed > 0 {
		speed = *prev.ClipSpeed
	}
	shown := int(math.Round(prev.SilenceDuration() * speed * float64(a.FPS)))
	if shown > last {
		return last
	}
	if shown < 0 {
		return 0
	}
	return shown
}

// validateDependsOn checks the scene a scene goes on from: it exists before this one, is an animated scene of the pipeline's own pictures (not a clip,
// a motion graphic or a Blender scene), and this scene has no picture of its own.
func (c *Config) validateDependsOn(s Scene) []error {
	if s.DependsOn == "" {
		return nil
	}
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, args...)...))
	}
	prev, pi, ok := c.SceneByID(s.DependsOn)
	_, si, _ := c.SceneByID(s.ID)
	switch {
	case !ok:
		bad("depends_on %q is not a scene of the project", s.DependsOn)
	case pi >= si:
		bad("depends_on %q must be a scene before this one", s.DependsOn)
	case !prev.Animate || prev.Clip != "" || prev.IsMotionGraphic() || prev.IsBlender():
		bad("depends_on %q must be an animated scene (animate: true) made from a picture, not a clip, a motion graphic or a Blender scene", s.DependsOn)
	}
	if !s.Animate {
		bad("depends_on only works in an animated scene (animate: true)")
	}
	if s.Image != "" || s.Clip != "" || s.InitImage != "" || s.IsMotionGraphic() || s.IsBlender() {
		bad("depends_on takes the first picture from the scene it goes on from: it cannot have image, clip, init_image, a motion graphic or a Blender scene")
	}
	if s.EndImage != "" || !s.References.Empty() {
		bad("depends_on cannot be combined with end_image or references")
	}
	return errs
}

// EndsOnPicture says whether the animated clip of the scene ends on a given picture (a file of the sources, or the picture of a later scene): it is then
// played once, forward, and the last frame is held when the scene lasts longer.
func (s Scene) EndsOnPicture() bool { return s.EndImage != "" || s.EndFrom != "" }

// The ways an animated clip is stored.
const (
	PlaybackForward = "forward"
	PlaybackLoop    = "loop"
)

// PlaysForward says whether the animation of the scene, made with the settings a, is played once, forward, with its last frame held: because it was
// asked for, or because it ends on a picture.
func (s Scene) PlaysForward(a Animate) bool {
	return s.EndsOnPicture() || a.Playback == PlaybackForward
}

// validateEndFrom checks a scene whose clip ends on the picture of a later scene: that scene exists and comes after, it draws its own picture, and this
// one is animated with an engine that takes a last frame and has no other last picture or chain.
func (c *Config) validateEndFrom(s Scene) []error {
	if s.EndFrom == "" {
		return nil
	}
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, args...)...))
	}
	next, ni, ok := c.SceneByID(s.EndFrom)
	_, si, _ := c.SceneByID(s.ID)
	switch {
	case !ok:
		bad("end_from %q is not a scene of the project", s.EndFrom)
	case ni <= si:
		bad("end_from %q must be a scene after this one", s.EndFrom)
	case next.Image != "" || next.Clip != "" || next.DependsOn != "" || next.IsMotionGraphic() || next.IsBlender():
		bad("end_from %q must be a scene that draws its own picture (no image, clip, depends_on, motion graphic or Blender scene)", s.EndFrom)
	}
	if !s.Animate {
		bad("end_from only works in an animated scene (animate: true)")
	}
	if a := c.Defaults.Animate; a != nil && s.Animate && !a.UsesFirstAndLastFrame() {
		bad("end_from needs minimax-h3 with first_frame or ltx-2.3 (engine is %q)", a.Engine)
	}
	if s.EndImage != "" || !s.References.Empty() || s.DependsOn != "" {
		bad("end_from cannot be combined with end_image, references or depends_on")
	}
	return errs
}

// DefaultRetouchSteps are the steps of the editing model of defaults.retouch when it sets none.
const DefaultRetouchSteps = 20

// RetouchView is the project and the scene as the first picture of a scene with `retouch` is drawn: the editing model of defaults.retouch instead of the
// drawing one, and the reference picture as the picture to edit (init_image) with the scene's prompt as the instruction. A scene without retouch, or a
// project without defaults.retouch, comes back as it is. The config is a copy: the project's own is not touched.
func (c *Config) RetouchView(s Scene) (*Config, Scene) {
	if s.Retouch == "" || c.Defaults.Retouch == nil {
		return c, s
	}
	view := *c
	ms := c.Defaults.Retouch.ModelSet
	ms.Edit = true
	view.Defaults.Model, view.Defaults.ModelSet = "", &ms
	view.Defaults.Steps = DefaultRetouchSteps
	if c.Defaults.Retouch.Steps > 0 {
		view.Defaults.Steps = c.Defaults.Retouch.Steps
	}
	if c.Defaults.Retouch.Resolution != "" {
		view.Defaults.Resolution = c.Defaults.Retouch.Resolution
	}
	s.InitImage, s.Strength, s.Retouch = s.Retouch, nil, ""
	return &view, s
}

// RefreshStrength is the strength the editing model refreshes a chained clip's frame with.
func (c *Config) RefreshStrength() float64 {
	if r := c.Defaults.Retouch; r != nil && r.RefreshStrength != nil {
		return *r.RefreshStrength
	}
	return DefaultRefreshStrength
}

// RefreshView is the project and the scene as the editing model sees a refresh of the frame of a chained clip: the model, steps and size of defaults.retouch,
// the scene's reference as the reference picture, the frame as the picture it starts from, and the strength of the refresh.
func (c *Config) RefreshView(s Scene, frame string) (*Config, Scene) {
	if s.Refresh == "" || c.Defaults.Retouch == nil {
		return c, s
	}
	r := s
	r.Retouch, r.DependsOn, r.RetouchRefs = s.Refresh, "", nil
	view, drawn := c.RetouchView(r)
	v := c.RefreshStrength()
	drawn.Strength, drawn.Refresh, drawn.Frame = &v, "", frame
	return view, drawn
}

// validateSceneRefresh checks a chained scene whose first frame is refreshed with a reference.
func (c *Config) validateSceneRefresh(s Scene, statPath func(string) string) []error {
	if s.Refresh == "" {
		return nil
	}
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, args...)...))
	}
	if s.DependsOn == "" {
		bad("refresh refreshes the frame a clip goes on from: it needs depends_on")
	}
	if c.Defaults.Retouch == nil {
		bad("refresh needs defaults.retouch, the editing model that redraws the frame")
	} else if c.Defaults.Retouch.ModelSet.Ideogram {
		bad("refresh is worse with the Ideogram editing model (measured 2026-12-11: the face matches less and the chain breaks more than with Kontext): use FLUX.1 Kontext or Qwen-Image-Edit as defaults.retouch (an Ideogram one only redraws the first picture of a scene)")
	}
	if !ValidImageName(s.Refresh) {
		bad("refresh %q must be the name of a .png, .jpg, .jpeg or .webp file, not a path", s.Refresh)
	} else if _, err := os.Stat(statPath(filepath.Join(SourcesSubdir, s.Refresh))); err != nil {
		bad("refresh %q not found in %s", s.Refresh, SourcesSubdir)
	}
	return errs
}

// validateSceneRetouch checks a scene that redraws a reference picture: the project has an editing model for it, the picture is in the sources
// folder, and the scene has no picture of its own to use instead.
func (c *Config) validateSceneRetouch(s Scene, statPath func(string) string) []error {
	if s.Retouch == "" {
		if len(s.RetouchRefs) > 0 {
			return []error{fmt.Errorf("config: scene %q: retouch_refs are the pictures that go with `retouch`: it has none", s.ID)}
		}
		return nil
	}
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, args...)...))
	}
	if len(s.RetouchRefs) > 0 {
		errs = append(errs, c.validateRetouchRefs(s, statPath)...)
	}
	if c.Defaults.Retouch == nil {
		bad("retouch needs defaults.retouch, the editing model that redraws the picture")
	}
	if s.Image != "" || s.Clip != "" || s.InitImage != "" || s.DependsOn != "" || s.IsMotionGraphic() || s.IsBlender() {
		bad("retouch draws the first picture of the scene: it cannot have image, clip, init_image, depends_on, a motion graphic or a Blender scene")
	}
	if !ValidImageName(s.Retouch) {
		bad("retouch %q must be the name of a .png, .jpg, .jpeg or .webp file, not a path", s.Retouch)
	} else if _, err := os.Stat(statPath(filepath.Join(SourcesSubdir, s.Retouch))); err != nil {
		bad("retouch %q not found in %s", s.Retouch, SourcesSubdir)
	}
	return errs
}

// validateRetouchRefs checks the pictures a retouch looks at besides its own: only an Ideogram editing model takes several, at most MaxRetouchRefs, each a
// different picture of the sources folder.
func (c *Config) validateRetouchRefs(s Scene, statPath func(string) string) []error {
	var errs []error
	bad := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("config: scene %q: "+format, append([]any{s.ID}, args...)...))
	}
	if r := c.Defaults.Retouch; r != nil && !r.ModelSet.Ideogram {
		bad("retouch_refs need the Ideogram editing model (defaults.retouch.model_set.ideogram): the others edit one picture")
	}
	if len(s.RetouchRefs) > MaxRetouchRefs {
		bad("retouch_refs has %d pictures; at most %d go with the retouch picture", len(s.RetouchRefs), MaxRetouchRefs)
	}
	seen := map[string]bool{s.Retouch: true}
	for _, name := range s.RetouchRefs {
		switch {
		case !ValidImageName(name):
			bad("retouch_refs %q must be the name of a .png, .jpg, .jpeg or .webp file, not a path", name)
		case seen[name]:
			bad("retouch_refs %q is already one of the pictures of the retouch", name)
		default:
			if _, err := os.Stat(statPath(filepath.Join(SourcesSubdir, name))); err != nil {
				bad("retouch_refs %q not found in %s", name, SourcesSubdir)
			}
		}
		seen[name] = true
	}
	return errs
}

// validateRetouchDefaults checks the editing model of defaults.retouch: an editing set (FLUX family with clip_l and t5xxl, or Qwen with llm and
// llm_vision) whose files exist.
func (c *Config) validateRetouchDefaults(statPath func(string) string) []error {
	r := c.Defaults.Retouch
	if r == nil {
		return nil
	}
	var errs []error
	ms := r.ModelSet
	ms.Edit = true
	files := []struct{ name, path string }{{"diffusion_model", ms.DiffusionModel}, {"vae", ms.VAE}}
	if ms.Ideogram {
		files = append(files, struct{ name, path string }{"llm", ms.LLM})
		if ms.ClipL != "" || ms.T5XXL != "" || ms.LLMVision != "" {
			errs = append(errs, fmt.Errorf("config: defaults.retouch.model_set: clip_l, t5xxl and llm_vision do not belong to the Ideogram family: it takes llm (Qwen3-VL) and vae alone"))
		}
	} else if ms.QwenEdit() {
		files = append(files, struct{ name, path string }{"llm", ms.LLM}, struct{ name, path string }{"llm_vision", ms.LLMVision})
		if ms.ClipL != "" || ms.T5XXL != "" {
			errs = append(errs, fmt.Errorf("config: defaults.retouch.model_set: clip_l and t5xxl belong to the FLUX editing family, not to one with llm and llm_vision"))
		}
	} else {
		files = append(files, struct{ name, path string }{"clip_l", ms.ClipL}, struct{ name, path string }{"t5xxl", ms.T5XXL})
	}
	if c.SkipModelFiles {
		files = nil
	}
	for _, f := range files {
		if f.path == "" {
			errs = append(errs, fmt.Errorf("config: defaults.retouch.model_set.%s is required", f.name))
		} else if _, err := os.Stat(statPath(f.path)); err != nil {
			errs = append(errs, fmt.Errorf("config: defaults.retouch.model_set.%s %q does not exist: %w", f.name, f.path, err))
		}
	}
	if r.Resolution != "" {
		if w, h, err := parseWxH(r.Resolution); err != nil || w <= 0 || h <= 0 || w%16 != 0 || h%16 != 0 {
			errs = append(errs, fmt.Errorf("config: defaults.retouch.resolution %q must be WIDTHxHEIGHT with both sides positive multiples of 16", r.Resolution))
		}
	}
	if r.RefreshStrength != nil && (*r.RefreshStrength <= 0 || *r.RefreshStrength >= 1) {
		errs = append(errs, fmt.Errorf("config: defaults.retouch.refresh_strength must be above 0 and below 1, got %v", *r.RefreshStrength))
	}
	if r.Steps < 0 {
		errs = append(errs, fmt.Errorf("config: defaults.retouch.steps must not be negative"))
	}
	return errs
}
