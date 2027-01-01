package music

// kitsgenerate.go: the sounds of a kit made by a model and the kit cut from a song (openspec change add-song-patterns, tasks 2.2). A sound by prompt is one or
// more short Stable Audio 3 clips cut to their hit; a whole kit asks the assistant for one prompt per kind of drum and keeps one clean hit of each; the kit of a
// song is the cleanest kick, snare and hat of its drums part.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"veritmo/internal/assistant/assist"
	"veritmo/internal/music/kit"
	"veritmo/internal/music/music"
	"veritmo/internal/platform/settings"
	"veritmo/internal/project/config"
	"veritmo/internal/server/api"
)

// The size of a generation: a sound is a hit of two seconds, a request makes at most this many clips, and the whole of it is bounded in time.
const (
	kitClipSeconds     = 2.0
	kitDefaultVariants = 4
	kitMaxVariants     = 8
	kitMaxPrompt       = 300
	kitGenerateTimeout = 10 * time.Minute
)

// kitKitKinds are the kinds a whole kit is made of.
var kitKitKinds = []kit.Kind{kit.Kick, kit.Snare, kit.Hat}

// soundMaker makes the audio of one prompt: mono samples at kit.Rate and the model that made them.
type soundMaker func(ctx context.Context, prompt string, seed int64) ([]float32, string, error)

// stableAudioModel is the Stable Audio 3 music model that is installed, as the path the engine reads (relative to the music models folder), or "" when
// there is none.
func (h *Handler) stableAudioModel() (rel, dir string) {
	dir = filepath.Join(h.host.AssetsRoot(), filepath.FromSlash(config.DefaultMusicModelsDir))
	matches, _ := filepath.Glob(filepath.Join(dir, "stable-audio", "*small-music*.gguf"))
	if len(matches) == 0 {
		return "", dir
	}
	return "stable-audio/" + filepath.Base(matches[0]), dir
}

// defaultSoundMaker runs audiocpp_cli with Stable Audio 3 for two seconds.
func (h *Handler) defaultSoundMaker(ctx context.Context, prompt string, seed int64) ([]float32, string, error) {
	rel, dir := h.stableAudioModel()
	tmp, err := os.MkdirTemp("", "kitsound-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "sound.wav")
	call, err := music.BuildAudioCppCall(music.Request{Caption: prompt, Duration: kitClipSeconds, Seed: &seed, SynthModel: rel}, dir, out, "", 0, "", "best", 0)
	if err != nil {
		return nil, "", err
	}
	if _, err := h.host.Runner().Run(ctx, music.BinaryAudioCpp, call.Args); err != nil {
		return nil, "", fmt.Errorf("the sound generator failed: %w", err)
	}
	x, err := kit.Decode(ctx, h.host.Runner(), out, 0)
	return x, rel, err
}

// soundsReady checks what a generation needs (no run in progress, the program and the model) and answers the maker to use, or writes the problem.
func (h *Handler) soundsReady(w http.ResponseWriter) (soundMaker, bool) {
	if h.soundSeam != nil {
		return h.soundSeam, true
	}
	if id, busy := h.ws.AnyBusy(); busy {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("run %s is queued or active: the sound generator needs the GPU, so it waits until no run is in progress", id))
		return nil, false
	}
	if _, err := h.host.LookPath(music.BinaryAudioCpp); err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "the sound generator is not installed: run `bash scripts/build-audiocpp.sh` (audiocpp_cli)")
		return nil, false
	}
	if rel, _ := h.stableAudioModel(); rel == "" {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "Stable Audio 3 (music) is not installed: its weights go in models/music/stable-audio/ (see the Models screen)")
		return nil, false
	}
	return h.defaultSoundMaker, true
}

// KitGenerateSound is the body of POST /api/music/kits/{kit}/sounds/generate.
type KitGenerateSound struct {
	Prompt string `json:"prompt"`
	Kind   string `json:"kind,omitempty"`
	// Name is the start of the names of the sounds (`<name>-1`, `<name>-2`...); the kind when empty.
	Name     string `json:"name,omitempty"`
	Variants int    `json:"variants,omitempty"`
	Seed     *int64 `json:"seed,omitempty"`
}

// KitGenerated is the answer of the generation of sounds: the clean hits that were added, how many clips were made and the prompt the model read.
type KitGenerated struct {
	Sounds []kit.Sound `json:"sounds"`
	Tried  int         `json:"tried"`
	Prompt string      `json:"prompt"`
}

// freeName is the first `<base>-<n>` the kit has not taken.
func freeName(k kit.Kit, base string) string {
	if len(base) > 36 {
		base = base[:36]
	}
	for n := 1; ; n++ {
		name := fmt.Sprintf("%s-%d", base, n)
		if _, taken := k.Sound(name); !taken {
			return name
		}
	}
}

// makeSounds generates variants clips of a prompt and keeps (adds to the kit) the ones that are one clean hit, at most keep of them (0: all). It returns what was
// added and how many clips were made.
func (h *Handler) makeSounds(ctx context.Context, mk soundMaker, kitName, base string, kind kit.Kind, prompt string, variants int, seed int64, keep int) ([]kit.Sound, error) {
	var added []kit.Sound
	for i := 0; i < variants && (keep == 0 || len(added) < keep); i++ {
		if err := ctx.Err(); err != nil {
			return added, err
		}
		x, model, err := mk(ctx, kit.Prompt(prompt), seed+int64(i))
		if err != nil {
			return added, err
		}
		k, err := h.kitStore().Get(kitName)
		if err != nil {
			return added, err
		}
		name := base
		if keep != 1 {
			name = freeName(k, base)
		}
		p, ok := kit.Generated(x, name, kind, model, prompt)
		if !ok {
			continue
		}
		s, err := h.kitStore().AddSound(kitName, p, keep == 1)
		if err != nil {
			return added, err
		}
		added = append(added, s)
	}
	return added, nil
}

// POST /api/music/kits/{kit}/sounds/generate  {"prompt", "kind"?, "name"?, "variants"?, "seed"?} -> KitGenerated
//
// Stable Audio 3 makes `variants` clips (4 by default, at most 8) of the prompt with "one shot, single hit, tight, studio" added; each is cut to its hit as its
// kind asks and only the ones that are a single clean hit are added to the kit, as `<name>-<n>`, so the person listens and deletes the ones that do not please.
// 422 when none is clean (another wording is suggested); 409 with a run in progress; 503 without the generator or its weights.
func (h *Handler) handleKitSoundGenerate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("kit")
	var in KitGenerateSound
	if !api.DecodeJSONLimited(w, r, &in, 16<<10) {
		return
	}
	invalid := func(msg string) { api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, msg) }
	prompt := strings.TrimSpace(in.Prompt)
	kind, err := kit.ParseKind(in.Kind)
	base := strings.TrimSpace(in.Name)
	if base == "" {
		base = string(kind)
	}
	switch {
	case err != nil:
		invalid(err.Error())
		return
	case prompt == "" || len([]rune(prompt)) > kitMaxPrompt:
		invalid(fmt.Sprintf("prompt: describe the sound in up to %d characters", kitMaxPrompt))
		return
	case in.Variants < 0 || in.Variants > kitMaxVariants:
		invalid(fmt.Sprintf("variants: from 1 to %d", kitMaxVariants))
		return
	case kit.CheckName(base+"-1") != nil:
		invalid("name: " + kit.ErrName.Error())
		return
	}
	if _, err := h.kitStore().Get(name); err != nil {
		kitError(w, err)
		return
	}
	mk, ok := h.soundsReady(w)
	if !ok {
		return
	}
	if in.Variants == 0 {
		in.Variants = kitDefaultVariants
	}
	seed := time.Now().UnixNano() % 1_000_000
	if in.Seed != nil {
		seed = *in.Seed
	}
	ctx, cancel := context.WithTimeout(r.Context(), kitGenerateTimeout)
	defer cancel()
	added, err := h.makeSounds(ctx, mk, name, base, kind, prompt, in.Variants, seed, 0)
	if err != nil {
		if r.Context().Err() == nil {
			kitGenError(w, err)
		}
		return
	}
	if len(added) == 0 {
		invalid(fmt.Sprintf("none of the %d clips was a single clean hit: try another wording (\"tight\", \"dry\", \"closed\"; avoid \"808\", \"sub\" and \"open\", which make the model write a note or a pattern)", in.Variants))
		return
	}
	api.WriteJSON(w, http.StatusCreated, KitGenerated{Sounds: licensedSounds(added), Tried: in.Variants, Prompt: kit.Prompt(prompt)})
}

func kitGenError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, kit.ErrNotFound), errors.Is(err, kit.ErrExists), errors.Is(err, kit.ErrName), errors.Is(err, kit.ErrFull):
		kitError(w, err)
	case errors.Is(err, context.DeadlineExceeded):
		api.WriteError(w, http.StatusGatewayTimeout, api.CodeInternal, "the sound generator took too long")
	default:
		api.WriteError(w, http.StatusBadGateway, api.CodeInternal, err.Error())
	}
}

// KitGenerate is the body of POST /api/music/kits/{kit}/generate.
type KitGenerate struct {
	// Prompt describes the kit ("a lo-fi drum kit with dusty tape").
	Prompt string `json:"prompt"`
	// Kinds are the drums to make (kick, snare and hat by default).
	Kinds []string `json:"kinds,omitempty"`
	// Variants is how many clips are tried for each kind before giving up (4 by default, at most 8).
	Variants int    `json:"variants,omitempty"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
	Seed     *int64 `json:"seed,omitempty"`
}

// KitGeneratedKind is what happened to one kind of a whole kit.
type KitGeneratedKind struct {
	Kind   string `json:"kind"`
	Prompt string `json:"prompt"`
	// Sound is the one that was kept; absent when none of the clips was a clean hit.
	Sound *kit.Sound `json:"sound,omitempty"`
}

// KitGeneratedKit is the answer of POST /api/music/kits/{kit}/generate.
type KitGeneratedKit struct {
	Kinds    []KitGeneratedKind `json:"kinds"`
	Warnings []string           `json:"warnings"`
}

// DefaultKitPrompts asks the assistant (the task `assistant`) for one prompt per kind. A test seam on Handler.kitPrompts.
func DefaultKitPrompts(ctx context.Context, style string, kinds []string, model string) (assist.KitPrompts, error) {
	a, err := assist.ForTask(ctx, settings.TaskAssistant, model)
	if err != nil {
		return nil, err
	}
	return a.WriteKitPrompts(ctx, style, kinds)
}

// POST /api/music/kits/{kit}/generate  {"prompt", "kinds"?, "variants"?, "model"?, "provider"?, "seed"?} -> KitGeneratedKit
//
// The assistant writes one prompt for each kind of drum from the description of the kit; for each, Stable Audio 3 makes up to `variants` clips and the first that
// is a single clean hit is kept, named after its kind (a sound of that name is replaced). A kind for which the assistant wrote nothing is made from "<description>
// <kind>"; a kind with no clean clip is returned without a sound and with a warning.
func (h *Handler) handleKitGenerate(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("kit")
	var in KitGenerate
	if !api.DecodeJSONLimited(w, r, &in, 16<<10) {
		return
	}
	invalid := func(msg string) { api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, msg) }
	style := strings.TrimSpace(in.Prompt)
	if style == "" || len([]rune(style)) > assist.MaxKitStyleLen {
		invalid(fmt.Sprintf("prompt: describe the kit in up to %d characters", assist.MaxKitStyleLen))
		return
	}
	if in.Variants < 0 || in.Variants > kitMaxVariants {
		invalid(fmt.Sprintf("variants: from 1 to %d", kitMaxVariants))
		return
	}
	kinds := kitKitKinds
	if len(in.Kinds) > 0 {
		kinds = nil
		for _, s := range in.Kinds {
			k, err := kit.ParseKind(strings.TrimSpace(s))
			if err != nil || s == "" {
				invalid("kinds: " + fmt.Sprint(err))
				return
			}
			kinds = append(kinds, k)
		}
	}
	if _, err := h.kitStore().Get(name); err != nil {
		kitError(w, err)
		return
	}
	provider := strings.TrimSpace(in.Provider)
	ctx, ok := h.assistant.GateTask(w, r, provider, settings.TaskAssistant)
	if !ok {
		return
	}
	mk, ok := h.soundsReady(w)
	if !ok {
		return
	}
	if in.Variants == 0 {
		in.Variants = kitDefaultVariants
	}
	seed := time.Now().UnixNano() % 1_000_000
	if in.Seed != nil {
		seed = *in.Seed
	}
	ctx, cancel := context.WithTimeout(ctx, kitGenerateTimeout)
	defer cancel()
	askFor := make([]string, len(kinds))
	for i, k := range kinds {
		askFor[i] = string(k)
	}
	prompts := h.kitPrompts
	if prompts == nil {
		prompts = DefaultKitPrompts
	}
	written, err := prompts(ctx, style, askFor, strings.TrimSpace(in.Model))
	if err != nil {
		api.WriteAssistError(w, err)
		return
	}
	ans := KitGeneratedKit{Kinds: []KitGeneratedKind{}, Warnings: []string{}}
	for i, k := range kinds {
		p := written[string(k)]
		if p == "" {
			p = style + " " + string(k)
			ans.Warnings = append(ans.Warnings, fmt.Sprintf("the assistant wrote no prompt for the %s: it was made from the description of the kit", k))
		}
		got, err := h.makeSounds(ctx, mk, name, string(k), k, p, in.Variants, seed+int64(i*100), 1)
		if err != nil {
			if r.Context().Err() == nil {
				kitGenError(w, err)
			}
			return
		}
		one := KitGeneratedKind{Kind: string(k), Prompt: kit.Prompt(p)}
		if len(got) > 0 {
			kept := licensedSound(got[0])
			one.Sound = &kept
		} else {
			ans.Warnings = append(ans.Warnings, fmt.Sprintf("none of the %d clips of the %s was a single clean hit: ask for it alone with another wording", in.Variants, k))
		}
		ans.Kinds = append(ans.Kinds, one)
	}
	api.WriteJSON(w, http.StatusOK, ans)
}

// KitFromSong is the body of POST /api/projects/{id}/songs/{track}/kit.
type KitFromSong struct {
	// Name of the kit; the song's (`<project>-<track>`) when empty.
	Name string `json:"name,omitempty"`
	// Replace makes a kit that already has the name again.
	Replace bool `json:"replace,omitempty"`
}

// kitNameOf is a name a kit can have from any text: lower case, anything else a hyphen, at most 40 characters.
func kitNameOf(s string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(s) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 40 {
		out = strings.Trim(out[:40], "-")
	}
	return out
}

// POST /api/projects/{id}/songs/{track}/kit  {"name"?, "replace"?} -> Kit
//
// The drums part of the song (its current take) is cut at its onsets, every hit is classed as a kick, a snare or a hat by its spectrum and the cleanest of each kind is
// kept, as the sounds `kick`, `snare` and `hat` of a kit named after the song. A hat is kept only when the part has one. 409 when the song has no drums part yet (split
// it first: POST .../parts) or the kit exists and `replace` is not true; 422 when no hit was found in the drums.
func (h *Handler) handleSongKit(w http.ResponseWriter, r *http.Request) {
	id, _, song, ok := h.partsProject(w, r, false)
	if !ok {
		return
	}
	var in KitFromSong
	if r.ContentLength != 0 && !api.DecodeJSONLimited(w, r, &in, 4096) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = kitNameOf(id + "-" + song.ID)
	}
	if err := kit.CheckName(name); err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "name: "+err.Error())
		return
	}
	view, err := h.partsView(id, song.ID)
	if err != nil {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
		return
	}
	rel := ""
	for _, p := range view.Parts {
		if p.Part == "drums" && p.Audio != "" {
			rel = strings.TrimPrefix(p.Audio, artifactURL(id, ""))
		}
	}
	if rel == "" {
		api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("the song %q has no drums part yet: split it into parts first (POST /api/projects/%s/songs/%s/parts with drums)", song.ID, id, song.ID))
		return
	}
	full, ok := h.ws.ConfinedArtifactPath(id, rel)
	if !ok {
		api.WriteError(w, http.StatusNotFound, api.CodeNotFound, "the audio of the drums part is not there")
		return
	}
	if _, err := h.kitStore().Get(name); err == nil {
		if !in.Replace {
			api.WriteError(w, http.StatusConflict, api.CodeConflict, fmt.Sprintf("kit %q already exists: send replace to make it again, or another name", name))
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	x, err := kit.Decode(ctx, h.host.Runner(), full, 0)
	if err != nil {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "the drums part cannot be read: "+err.Error())
		return
	}
	found := kit.SongKit(x, id+"/"+song.ID)
	if len(found) == 0 {
		api.WriteError(w, http.StatusUnprocessableEntity, api.CodeValidation, "no hit was found in the drums part of the song")
		return
	}
	if in.Replace {
		if err := h.kitStore().Delete(name); err != nil && !errors.Is(err, kit.ErrNotFound) {
			kitError(w, err)
			return
		}
	}
	if _, err := h.kitStore().Create(name); err != nil {
		kitError(w, err)
		return
	}
	for _, p := range found {
		if _, err := h.kitStore().AddSound(name, p, false); err != nil {
			kitError(w, err)
			return
		}
	}
	k, _ := h.kitStore().Get(name)
	k.Sounds = licensedSounds(k.Sorted())
	api.WriteJSON(w, http.StatusCreated, k)
}
