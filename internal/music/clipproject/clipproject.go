// Package clipproject makes the video project of a chopped song: each piece of the chop is the unit of work, a scene (or a few, when the engine's clip is shorter
// than the piece) of exactly the piece's length, made from what the director wrote for it, from a clip of the user's or as a page of typography; the song is
// the soundtrack and the lyrics are an ASS file drawn over the joined video, each piece in its own mode. It is the same for every animation engine: the
// frames each clip is asked for come from the engine's own grid and frame rate (config.Animate.FitClip), so a clip is only ever trimmed, never looped.
// See spec music-videoclip, "Every shot is animated to its exact length" and "Each piece is the unit of work".
package clipproject

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"veritmo/internal/video/lipsync"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/director"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/config"
)

// What a piece shows (Piece.Kind).
const (
	// KindGenerated is a picture drawn from the piece's image prompt and animated from its video prompt (the default).
	KindGenerated = "generated"
	// KindPicture is the picture alone, with a slow camera move. Never longer than MaxStillSeconds in one take: a longer piece is animated when the
	// project has an animation engine and cut into shots of at most that length when it has not.
	KindPicture = "picture"
	// KindBlack is a black picture: the default of the silent end of a song kept as an outro (chop's tail "outro").
	KindBlack = "black"
	// KindClip is a clip of the user's, trimmed to the piece.
	KindClip = "clip"
	// KindMotion is a page of typography and motion graphics for the piece.
	KindMotion = "motion"
)

// ValidKind reports whether k is a kind ("" is generated).
func ValidKind(k string) bool {
	return k == "" || k == KindGenerated || k == KindPicture || k == KindClip || k == KindMotion || k == KindBlack
}

// Piece is what the user chose for one piece of the chop.
type Piece struct {
	Kind string `json:"kind,omitempty"`
	// Lyrics is none, subtitle or karaoke; empty takes the video's.
	Lyrics string `json:"lyrics,omitempty"`
	// Clip is the file of the user's clip (in the new project's sources) for KindClip, and ClipStart the second of it the piece starts from.
	Clip      string  `json:"clip,omitempty"`
	ClipStart float64 `json:"clip_start,omitempty"`
	// ClipAudio keeps the sound of the clip, under the song: by default the sound of a clip is dropped and the song is the only sound.
	ClipAudio bool `json:"clip_audio,omitempty"`
}

// Input is everything the project is made from.
type Input struct {
	// Base is the video project the new one is made like: its output, its defaults (models, resolution, the animation engine) and its look. Its scenes,
	// soundtrack and subtitles are replaced.
	Base config.Config
	// OwnSong is the title of the song when it is one the person brought (a track own_song): the project says so (`own_song`) and the recipe of its video
	// names the song as a source to bring. Empty for a generated song.
	OwnSong string
	// Song is the file name of the song in the project's sources, its soundtrack.
	Song     string
	Manifest chop.Manifest
	// Direction is what the director wrote for the pieces; a piece without prompts is drawn from the fallback.
	Direction director.Direction
	Pieces    map[int]Piece
	// Lyrics is the mode of the lyrics of the pieces that choose none of their own (none when empty); Style says how they look.
	Lyrics string
	Style  videoclip.LyricsStyle
	// Crossfade is the length in seconds of the dissolve between pieces: none by default, so the video is cut exactly at the pieces' boundaries.
	Crossfade float64
	// MaxClipSeconds is the longest clip of the engine when it is not what the project's animation settings give.
	MaxClipSeconds float64
	// ClipSeconds is how long each clip the pieces use lasts, by name, as it was measured.
	ClipSeconds map[string]float64
	// CastFiles are the reference pictures of the cast, by the name of the member, as files of the project's sources, and Retouch the editing model that
	// redraws them (continuity cast; both empty for continuity look). A shot that shows a member starts from that member's picture.
	CastFiles map[string]string
	Retouch   *config.Retouch
	// Continuous chains the pieces (continuity continuous): inside a section, the first clip of a generated piece goes on from the last clip of the piece
	// before (depends_on), so its first picture is that clip's last frame and the two are made one after the other. Once the chain has MaxChainClips clips
	// the next piece starts again from its own picture (the cast's, when it shows a member), so the drift of the colour and of the face does not pile up.
	// Every clip that goes on from another has its first frame refreshed with the cast's reference before it is animated (`refresh` in the scene format: the
	// editing model redraws it lightly, with the reference as the identity) and its colours brought back to the chain's first picture. Measured against the plain
	// chain: the same cuts and the same skin colour, a face 2.3 times closer to the reference, 12 % more time.
	Continuous bool
	// Keyframes is the other way to keep a character across a section (continuity keyframes, D3b option 0 of the design): every clip has its OWN first
	// picture, redrawn from the cast's reference (never a frame of another clip), and ends on the picture the next clip starts from (`end_from`), so each cut
	// of the section has one picture that both clips share and nothing drifts. Chained clips and keyframes exclude each other.
	Keyframes bool
	// MaxChainClips is how many clips a chain may have before the next piece starts again (DefaultMaxChainClips when 0). A piece is never cut in the
	// middle: the chain is checked at the start of each piece, so it can go over the limit by the clips of its last piece.
	MaxChainClips int
	// Lipsync asks for the experimental lip sync of the shots where the singer is on camera while a line is sung: their scenes say `lipsync: true` and the
	// warnings carry lipsync.Warning once. Off (the default) changes nothing.
	Lipsync bool
	// ColourGrade asks for the colour grade of the clips (output.colour_grade): each clip whose skin is more colourful than the reference of the cast's
	// (the first picture of the run when the cast has none) has its saturation brought down when the clips are joined. Off changes nothing.
	ColourGrade bool
	// Title is the title of the song. It is the only text a piece without lines may show, on the first or the last piece: a piece with no lines never
	// writes words of its own or the name of its section.
	Title string
}

// DefaultNegativePrompt is the negative prompt of a project whose base has none: the two faults measured in the faro videoclip (red skin, colours pushed too
// far). Models that run without guidance (cfg 1: Krea 2 turbo, LTX distilled) do not read a negative prompt, so the colour grade is what corrects them.
const DefaultNegativePrompt = "oversaturated, red skin"

// DefaultMaxChainClips is how many clips follow one another from the last frame of the one before (continuity continuous) before the next piece starts again
// from its own picture. Each clip starts from ONE decoded frame, so the colour of the clothes and the face drift clip after clip: measured with LTX-2.3 the
// jacket of the reference lost its pink and silver in 4-5 clips (2026-12-10), so the chain is cut at 4.
const DefaultMaxChainClips = 4

// RetouchLongSide is the long side the editing model draws the redrawn first pictures at (see config.Retouch.Resolution).
const RetouchLongSide = 1024

// gradeReference is the picture the colour grade takes the skin colour from: the reference of the singer, else of the first member of the cast that has one
// (by name when the treatment says none), "" when the cast has no picture (the first picture of the run is then the reference).
func gradeReference(in Input) string {
	if t := in.Direction.Treatment; t != nil {
		for _, singer := range []bool{true, false} {
			for _, m := range t.Cast {
				if f := in.CastFiles[m.Name]; f != "" && m.Singer == singer {
					return f
				}
			}
		}
	}
	names := make([]string, 0, len(in.CastFiles))
	for n := range in.CastFiles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if f := in.CastFiles[n]; f != "" {
			return f
		}
	}
	return ""
}

// RetouchResolution is the size the editing model draws at for a video of the given size: the same shape with the long side at RetouchLongSide, the sides
// rounded to a multiple of 16. A video that is that large already, or a size that cannot be read, gives "": the editing model draws at the video's size.
func RetouchResolution(video string) string {
	w, h := sizeOf(video)
	if w <= 0 || h <= 0 || max(w, h) >= RetouchLongSide {
		return ""
	}
	k := float64(RetouchLongSide) / float64(max(w, h))
	round := func(v float64) int { return int(math.Round(v/16)) * 16 }
	return fmt.Sprintf("%dx%d", round(float64(w)*k), round(float64(h)*k))
}

// MaxStillSeconds is the longest a still picture is held: a piece of the kind picture that lasts more is animated or cut into shots.
const MaxStillSeconds = 4.0

// BlackFile is the name in the project's sources of the black picture of a black piece (see BlackPNG); Output.Black says it is needed.
const BlackFile = "black.png"

// PieceOut says what became of a piece.
type PieceOut struct {
	N      int      `json:"n"`
	Kind   string   `json:"kind"`
	Lyrics string   `json:"lyrics"`
	Scenes []string `json:"scenes"`
	// Frames and Parts: the frames each clip of a generated piece is asked for and how many clips make it.
	Frames  int     `json:"frames,omitempty"`
	Parts   int     `json:"parts,omitempty"`
	Seconds float64 `json:"seconds"`
	// Singer is true when a shot of the piece has the singer on camera while a line is sung (see Shot.Singer).
	Singer bool `json:"singer,omitempty"`
	// Cast is the member whose reference picture the first picture of the piece is the redrawing of (continuity cast), empty when it shows nobody of the cast; with
	// an Ideogram editing model, every member the piece shows (up to four), comma separated.
	Cast string `json:"cast,omitempty"`
	// Continues is the scene whose last frame the first picture of the piece is (continuity continuous), empty when the piece starts from its own picture.
	Continues string `json:"continues,omitempty"`
	// EndsOn is the scene whose picture the last clip of the piece ends on (continuity keyframes): the first clip of the next piece of the section. With
	// keyframes Continues is the scene that ends on this piece's first picture.
	EndsOn string `json:"ends_on,omitempty"`
	// ChainClips is how many clips the chain the piece is in has after the piece (continuity continuous).
	ChainClips int `json:"chain_clips,omitempty"`
	// Outro is true for the silent end of the song kept as a piece (chop's tail "outro").
	Outro bool `json:"outro,omitempty"`
}

// Output is the project and what it needs.
type Output struct {
	Config config.Config
	// ASS is the lyrics file for sources/LyricsFile; empty when no piece shows text.
	ASS    string
	Pieces []PieceOut
	// LipsyncScenes is how many scenes were marked for lip sync (Input.Lipsync): the ones of the shots with the singer on camera.
	LipsyncScenes int
	// Shots are the clips of the generated pieces, each at its place in the song and with its singer mark; ShotsFile keeps them in the project.
	Shots    []Shot
	Warnings []string
	// Black says a piece is black: BlackFile (BlackPNG) goes in the project's sources.
	Black bool
}

// LyricsFile is the name of the lyrics file in the project's sources.
const LyricsFile = "lyrics.ass"

// Build makes the project. It checks what it can without running anything: that the pieces exist, that the engine can make the clips, that a clip of the
// user's is long enough.
func Build(in Input) (Output, error) {
	if len(in.Manifest.Pieces) == 0 {
		return Output{}, fmt.Errorf("the song has no pieces: chop it first")
	}
	if in.Song == "" {
		return Output{}, fmt.Errorf("the song file is not known")
	}
	if !videoclip.ValidLyricsMode(in.Lyrics) {
		return Output{}, fmt.Errorf("lyrics %q is not none, subtitle or karaoke", in.Lyrics)
	}
	if in.Crossfade < 0 || in.Crossfade > config.MaxTransitionSeconds {
		return Output{}, fmt.Errorf("the crossfade must be between 0 and %v seconds", config.MaxTransitionSeconds)
	}
	if in.Keyframes && in.Continuous {
		return Output{}, fmt.Errorf("continuity keyframes and continuous are two ways to keep the character: choose one")
	}
	if in.MaxChainClips < 0 {
		return Output{}, fmt.Errorf("chain_clips must not be negative (0 is the default, %d)", DefaultMaxChainClips)
	}
	for n := range in.Pieces {
		if n < 1 || n > len(in.Manifest.Pieces) {
			return Output{}, fmt.Errorf("the chop has no piece %d", n)
		}
	}
	fps := in.Manifest.FPS
	if fps <= 0 {
		return Output{}, fmt.Errorf("the chop has no frame rate")
	}
	cfg := in.Base
	cfg.Scenes, cfg.VideoTrack, cfg.Subtitles = nil, nil, nil
	cfg.Output.Mode = config.ModeVideo
	cfg.Defaults.FPS = fps
	if cfg.Defaults.Resolution == "" {
		cfg.Defaults.Resolution = in.Manifest.Size
	}
	cfg.Defaults.TransitionSeconds = in.Crossfade
	// the project of a song sets no sampler or steps (it has no pictures of its own): without them sd gets "--sampling-method --steps 0" and fails
	if strings.TrimSpace(cfg.Defaults.Sampler) == "" {
		cfg.Defaults.Sampler = config.DefaultSampler
	}
	if cfg.Defaults.Steps <= 0 {
		cfg.Defaults.Steps = config.DefaultSteps
	}
	if strings.TrimSpace(cfg.Defaults.NegativePrompt) == "" {
		cfg.Defaults.NegativePrompt = DefaultNegativePrompt
	}
	cfg.Output.ColourGrade = nil
	if in.ColourGrade {
		cfg.Output.ColourGrade = &config.ColourGrade{Reference: gradeReference(in)}
	}
	if len(in.CastFiles) > 0 {
		if in.Retouch == nil {
			return Output{}, fmt.Errorf("continuity cast needs an editing model (defaults.retouch) to redraw the references")
		}
		r := *in.Retouch
		if r.Resolution == "" {
			r.Resolution = RetouchResolution(cfg.Defaults.Resolution)
		}
		cfg.Defaults.Retouch = &r
	}
	one, off := 1.0, false
	// the song is the master of the video's sound: it goes in untouched (no fade, no loudness normalisation, no ducking, no mixing with the clips' sound)
	cfg.BGM = &config.BGM{File: in.Song, Volume: &one, Ducking: &off, SongMaster: true}
	cfg.OwnSong = in.OwnSong

	var out Output
	if in.Crossfade > 0 {
		out.Warnings = append(out.Warnings, "with a crossfade the pieces overlap: the video is no longer cut exactly at the boundaries of the pieces")
	}
	var lyrics []videoclip.LyricsPiece
	onCamera := map[int]bool{}   // the pieces whose prompts put the singer on camera
	shotSize := map[int]string{} // the shot size the director wrote for each piece (wide, medium, close or detail; empty when it wrote none)
	var keys keyState
	chain := chainState{max: in.MaxChainClips}
	if chain.max <= 0 {
		chain.max = DefaultMaxChainClips
	}
	for _, p := range in.Manifest.Pieces {
		choice := in.Pieces[p.N]
		if !ValidKind(choice.Kind) {
			return Output{}, fmt.Errorf("piece %d: kind %q is not generated, picture, clip or motion", p.N, choice.Kind)
		}
		if !videoclip.ValidLyricsMode(choice.Lyrics) {
			return Output{}, fmt.Errorf("piece %d: lyrics %q is not none, subtitle or karaoke", p.N, choice.Lyrics)
		}
		if choice.ClipAudio && choice.Kind != KindClip {
			return Output{}, fmt.Errorf("piece %d: clip_audio only works in a piece that shows a clip of yours", p.N)
		}
		kind := choice.Kind
		if kind == "" {
			kind = KindGenerated
			if p.Outro {
				kind = KindBlack // a silent end has nothing to show: black unless the piece asks for more
			}
		}
		po := PieceOut{N: p.N, Kind: kind, Seconds: p.Seconds, Outro: p.Outro}
		prompts, ok := in.Direction.For(p.FromSample, p.ToSample)
		if !ok && (kind == KindGenerated || kind == KindPicture || kind == KindMotion) {
			var lines []string
			for _, l := range p.Lines {
				lines = append(lines, l.Text)
			}
			var tr director.Treatment
			if in.Direction.Treatment != nil {
				tr = *in.Direction.Treatment
			}
			prompts = director.FallbackPrompts(tr, director.Song{}, director.Brief{N: p.N, Section: p.Section, Lines: lines})
			out.Warnings = append(out.Warnings, fmt.Sprintf("piece %d has no prompts from the director: it is made from its lines", p.N))
		}
		scenes, err := scenesOf(in, cfg, p, kind, choice, prompts, &po)
		if err != nil {
			return Output{}, fmt.Errorf("piece %d: %w", p.N, err)
		}
		if kind == KindBlack {
			out.Black = true
		}
		if in.Keyframes {
			if prev := keys.link(p, scenes, cfg.Scenes); prev != "" {
				po.Continues = prev
				out.Pieces[len(out.Pieces)-1].EndsOn = scenes[0].ID
			}
		}
		if in.Continuous {
			var restarted bool
			po.Continues, restarted = chain.next(p, scenes)
			po.ChainClips = chain.clips
			if restarted {
				out.Warnings = append(out.Warnings, fmt.Sprintf("piece %d starts again from its own picture: the chain before it had %d clips (the limit is %d), and the refresh of each frame slows the drift from the reference but does not stop it", p.N, chain.before, chain.max))
			}
		}
		if len(in.CastFiles) > 0 && in.Direction.Treatment != nil {
			var castWarnings []string
			po.Cast, castWarnings = redrawCast(in, prompts, scenes, p.N)
			out.Warnings = append(out.Warnings, castWarnings...)
		}
		if kind == KindPicture && len(scenes) > 0 && (scenes[0].Animate || len(scenes) > 1) {
			if scenes[0].Animate {
				out.Warnings = append(out.Warnings, fmt.Sprintf("piece %d is a still of %.1f s, more than %.0f s: it is animated", p.N, p.Seconds, MaxStillSeconds))
			} else {
				out.Warnings = append(out.Warnings, fmt.Sprintf("piece %d is a still of %.1f s, more than %.0f s: it is cut into %d shots", p.N, p.Seconds, MaxStillSeconds, len(scenes)))
			}
		}
		cfg.Scenes = append(cfg.Scenes, scenes...)
		onCamera[p.N] = kind == KindGenerated && prompts.SingerOnCamera
		shotSize[p.N] = strings.ToLower(strings.TrimSpace(prompts.ShotSize))
		for _, s := range scenes {
			po.Scenes = append(po.Scenes, s.ID)
		}

		mode, modeWarnings := pieceLyricsMode(p, choice.Lyrics, kind == KindMotion, in.Lyrics)
		out.Warnings = append(out.Warnings, modeWarnings...)
		po.Lyrics = mode
		lyrics = append(lyrics, videoclip.LyricsPiece{Mode: mode, Start: p.Start, End: p.End, Words: p.Words})
		out.Pieces = append(out.Pieces, po)
	}
	if ass := lyricsASS(lyrics, in.Style, cfg.Defaults.Resolution); ass != "" {
		out.ASS = ass
		cfg.Subtitles = &config.Subtitles{File: LyricsFile}
	}
	out.Config = cfg
	shots, err := Shots(cfg, in.Manifest)
	if err != nil {
		return Output{}, err
	}
	byN := map[int]chop.Piece{}
	for _, p := range in.Manifest.Pieces {
		byN[p.N] = p
	}
	for i, sh := range shots {
		shots[i].Singer = onCamera[sh.Piece] && sungIn(byN[sh.Piece], sh.Start, sh.End)
		if shots[i].Singer {
			for k := range out.Pieces {
				if out.Pieces[k].N == sh.Piece {
					out.Pieces[k].Singer = true
				}
			}
		}
	}
	out.Shots = shots
	if in.Lipsync {
		// only the shots where the face is big enough to be redrawn: close and medium. A wide shot or a detail has the singer too small or cut, and a
		// piece whose size the director did not write is marked all the same, with a warning, because its scale is not known.
		var tooFar, unknown []int
		seenFar, seenUnknown := map[int]bool{}, map[int]bool{}
		for _, sh := range shots {
			if !sh.Singer {
				continue
			}
			switch shotSize[sh.Piece] {
			case "close", "medium":
			case "":
				if !seenUnknown[sh.Piece] {
					seenUnknown[sh.Piece] = true
					unknown = append(unknown, sh.Piece)
				}
			default:
				if !seenFar[sh.Piece] {
					seenFar[sh.Piece] = true
					tooFar = append(tooFar, sh.Piece)
				}
				continue
			}
			for i := range out.Config.Scenes {
				if out.Config.Scenes[i].ID == sh.Scene {
					out.Config.Scenes[i].Lipsync = true
					out.LipsyncScenes++
				}
			}
		}
		out.Warnings = append(out.Warnings, lipsync.Warning)
		if len(tooFar) > 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("lipsync: the singer is on camera in a wide or detail shot in %s, where the face is too small or cut to be redrawn: not marked (a scene can still ask for it with lipsync: true)", piecesText(tooFar)))
		}
		if len(unknown) > 0 {
			out.Warnings = append(out.Warnings, fmt.Sprintf("lipsync: the director wrote no shot size for %s, so its scale is not known: its shots are marked, and the service leaves a clip whose face is too small as it is", piecesText(unknown)))
		}
		if out.LipsyncScenes == 0 {
			out.Warnings = append(out.Warnings, "lipsync: no close or medium shot has the singer on camera while a line is sung, so no scene was marked for it")
		}
	}
	if in.Continuous {
		if r := cfg.Defaults.Retouch; r != nil && r.ModelSet.Ideogram {
			out.Warnings = append(out.Warnings, "the chained clips are not refreshed with the reference: the refresh is worse with the Ideogram editing model (measured: it redraws the picture more than it retouches it), so the face may drift along a chain (use FLUX.1 Kontext or Qwen-Image-Edit as the editing model to refresh)")
		} else {
			refreshChain(cfg.Scenes)
		}
	}
	return out, nil
}

// refreshChain gives every scene that goes on from another the reference its chain started from, as `refresh`: the face of the first clip, the one the cast's
// reference was redrawn into, is what every later frame is brought back to. A chain whose first scene shows nobody of the cast has no reference and is not
// refreshed.
func refreshChain(scenes []config.Scene) {
	reference := map[string]string{}
	for i := range scenes {
		sc := &scenes[i]
		if sc.DependsOn == "" {
			if sc.Retouch != "" {
				reference[sc.ID] = sc.Retouch
			}
			continue
		}
		if file := reference[sc.DependsOn]; file != "" {
			sc.Refresh = file
			reference[sc.ID] = file
		}
	}
}

func seedPtr(v int) *int { return &v }

// keyState follows the last clip of the piece before, to make it end on the first picture of the next piece (continuity keyframes).
type keyState struct {
	last    int // index in the project's scenes of the last clip of the piece before, when set
	set     bool
	section string
}

// link makes the last clip of the piece before end on the first picture of this one when both are generated pieces of the same section, and says the id of
// that clip ("" when the piece starts a section or follows a piece that is not generated). scenes are the scenes of the piece, not yet in project.
func (k *keyState) link(p chop.Piece, scenes, project []config.Scene) string {
	eligible := len(scenes) > 0 && chainable(scenes[0]) && scenes[0].Image == "" && scenes[0].InitImage == "" && scenes[0].Prompt != ""
	prev := ""
	if eligible && k.set && p.Section == k.section && k.last < len(project) {
		project[k.last].EndFrom = scenes[0].ID
		prev = project[k.last].ID
	}
	k.set = false
	if eligible && chainable(scenes[len(scenes)-1]) {
		k.last, k.set, k.section = len(project)+len(scenes)-1, true, p.Section
	}
	return prev
}

// chainState follows the last animated scene of the pieces made so far, to chain the next piece to it (continuity continuous).
type chainState struct {
	last    string // the last scene of the piece before, when a piece can go on from it
	section string
	clips   int // how many clips are in the chain now
	before  int // how many the chain had when the last restart because of its length
	max     int
}

// chainable says whether a scene is made from the pipeline's own picture and animated: the others (a clip of the user's, a motion graphic, a Blender scene,
// a still) have no last frame to go on from or no first picture to take one.
func chainable(sc config.Scene) bool {
	return sc.Animate && sc.Clip == "" && !sc.IsMotionGraphic() && !sc.IsBlender()
}

// next chains the first scene of the piece to the last of the piece before when both are in the same section and the chain has fewer clips than the limit,
// and says which scene it goes on from (empty when it starts from its own picture) and whether it starts again only because the chain was long. A song
// whose pieces have no section tag is one section. It also keeps what the next piece needs.
func (c *chainState) next(p chop.Piece, scenes []config.Scene) (from string, restarted bool) {
	if len(scenes) == 0 || !chainable(scenes[0]) || scenes[0].Image != "" || scenes[0].InitImage != "" || scenes[0].Prompt == "" {
		*c = chainState{max: c.max} // a piece that is not generated cuts the chain
		return "", false
	}
	if c.last != "" && p.Section == c.section {
		if c.clips < c.max {
			from = c.last
			scenes[0].DependsOn = from
			c.clips += len(scenes)
		} else {
			restarted, c.before = true, c.clips
			c.clips = len(scenes)
		}
	} else {
		c.clips = len(scenes)
	}
	c.section = p.Section
	c.last = ""
	if last := scenes[len(scenes)-1]; chainable(last) {
		c.last = last.ID
	}
	return from, restarted
}

func sizeOf(res string) (w, h int) {
	fmt.Sscanf(res, "%dx%d", &w, &h)
	return w, h
}

// sceneID is the id of a scene: p001, and p001a, p001b... for a piece made of several clips.
func sceneID(n, part, parts int) string {
	id := fmt.Sprintf("p%03d", n)
	if parts > 1 {
		id += string(rune('a' + part))
	}
	return id
}

// scenesOf makes the scenes of a piece.
func scenesOf(in Input, cfg config.Config, p chop.Piece, kind string, choice Piece, prompts director.Prompts, po *PieceOut) ([]config.Scene, error) {
	fps := in.Manifest.FPS
	seed := 1000 + p.N
	one := 1.0
	switch kind {
	case KindBlack:
		secs := exactSeconds(p.Frames, fps)
		return []config.Scene{{ID: sceneID(p.N, 0, 1), Image: BlackFile, Speed: 1, SilenceSeconds: &secs}}, nil
	case KindPicture:
		secs := exactSeconds(p.Frames, fps)
		if secs > MaxStillSeconds+1e-6 && !p.Outro {
			if cfg.Defaults.Animate != nil {
				kind = KindGenerated // the picture is animated: the same scenes as a generated piece
				break
			}
			return stillShots(p, prompts, seed, fps), nil
		}
		return []config.Scene{stillScene(p, sceneID(p.N, 0, 1), prompts, seed, secs, p.N)}, nil
	case KindMotion:
		secs := exactSeconds(p.Frames, fps)
		return []config.Scene{{ID: sceneID(p.N, 0, 1), Speed: 1, SilenceSeconds: &secs, MotionGraphic: motionText(p, prompts, in.Title, p.N == 1 || p.N == len(in.Manifest.Pieces))}}, nil
	case KindClip:
		if choice.Clip == "" {
			return nil, fmt.Errorf("a piece that shows a clip of yours needs its file")
		}
		have, ok := in.ClipSeconds[choice.Clip]
		if !ok {
			return nil, fmt.Errorf("the clip %q was not found", choice.Clip)
		}
		if choice.ClipStart < 0 {
			return nil, fmt.Errorf("the clip starts before its beginning")
		}
		secs := exactSeconds(p.Frames, fps)
		end := choice.ClipStart + secs
		if end > have+1e-6 {
			return nil, fmt.Errorf("the clip %q lasts %.2f s and the piece needs %.2f s from %.2f s", choice.Clip, have, secs, choice.ClipStart)
		}
		start := choice.ClipStart
		return []config.Scene{{ID: sceneID(p.N, 0, 1), Speed: 1, SilenceSeconds: &secs, Clip: choice.Clip, ClipStart: &start, ClipEnd: &end, ClipSpeed: &one, ClipAudio: choice.ClipAudio}}, nil
	}
	// generated: the engine's own grid and frame rate decide how many clips make the piece and how many frames each is asked for
	if cfg.Defaults.Animate == nil {
		return nil, fmt.Errorf("the base project has no animation engine (defaults.animate): choose one to animate the pieces")
	}
	anim := *cfg.Defaults.Animate
	fit, err := anim.FitClip(exactSeconds(p.Frames, fps), in.MaxClipSeconds)
	if err != nil {
		return nil, err
	}
	po.Frames, po.Parts = fit.Frames, fit.Parts
	// the frames of the piece, shared among its clips: each lasts a whole number of frames of the video and together they are the piece's
	scenes := make([]config.Scene, fit.Parts)
	left := p.Frames
	for i := range scenes {
		frames := left / (fit.Parts - i)
		left -= frames
		secs := exactSeconds(frames, fps)
		partFit, err := anim.FitClip(secs, in.MaxClipSeconds)
		if err != nil {
			return nil, err
		}
		if partFit.Parts != 1 {
			return nil, fmt.Errorf("the engine cannot make %.2f s in one clip", secs)
		}
		if partFit.Frames > po.Frames {
			po.Frames = partFit.Frames
		}
		scenes[i] = config.Scene{ID: sceneID(p.N, i, fit.Parts), Prompt: prompts.ImagePrompt, MotionPrompt: prompts.VideoPrompt, Seed: &seed, Speed: 1, SilenceSeconds: &secs,
			Animate: true, Animation: &config.SceneAnimation{Frames: partFit.Frames}, ClipSpeed: &one}
		if i > 0 {
			// a piece cut in clips only because the model's clip is short is ONE shot: the clip goes on from the previous one, and only the first
			// starts from the piece's picture
			if in.Keyframes {
				// every clip is its own shot from its own picture and ends on the next one's: another seed each, so the pictures are not copies
				scenes[i].Seed = seedPtr(seed + 100*i)
				scenes[i-1].EndFrom = scenes[i].ID
			} else {
				scenes[i].DependsOn = scenes[i-1].ID
			}
		}
	}
	return scenes, nil
}

// stillScene is a picture held for secs seconds with a slow camera move that alternates with the number n.
func stillScene(p chop.Piece, id string, prompts director.Prompts, seed int, secs float64, n int) config.Scene {
	motion := config.MotionZoomIn
	if n%2 == 0 {
		motion = config.MotionZoomOut
	}
	intensity := 0.3
	return config.Scene{ID: id, Prompt: prompts.ImagePrompt, Seed: &seed, Speed: 1, SilenceSeconds: &secs, Motion: &config.Motion{Type: motion, Intensity: &intensity}}
}

// stillShots cuts a picture piece longer than MaxStillSeconds into shots of at most that length, each its own picture (another seed) with the camera
// moving the other way, so that no still is held longer.
func stillShots(p chop.Piece, prompts director.Prompts, seed, fps int) []config.Scene {
	n := int(math.Ceil(exactSeconds(p.Frames, fps)/MaxStillSeconds - 1e-9))
	scenes := make([]config.Scene, n)
	left := p.Frames
	for i := range scenes {
		frames := left / (n - i)
		left -= frames
		scenes[i] = stillScene(p, sceneID(p.N, i, n), prompts, seed+100*i, exactSeconds(frames, fps), p.N+i)
	}
	return scenes
}

// exactSeconds is the length of a whole number of frames, rounded to the microsecond so it is the same figure however it is written.
func exactSeconds(frames, fps int) float64 {
	return math.Round(float64(frames)/float64(fps)*1e6) / 1e6
}

// motionText is what the page of a motion piece is asked to show: the lines as typography, in the mood of the piece. A piece with no lines shows no
// words at all (not the name of its section, not words of the model's own): at most the song's title, on the first or the last piece.
func motionText(p chop.Piece, prompts director.Prompts, title string, endPiece bool) string {
	var lines []string
	for _, l := range p.Lines {
		lines = append(lines, l.Text)
	}
	var text string
	switch {
	case len(lines) > 0:
		text = "Kinetic typography for " + strings.ToLower(orSection(p.Section)) + " of a music video, showing the lines: " + strings.Join(lines, " / ") +
			". Write only these lines: no title, no section name and no other words"
	case strings.TrimSpace(title) != "" && endPiece:
		text = "Motion graphics for " + strings.ToLower(orSection(p.Section)) + " of a music video that show only the title of the song, \"" + strings.TrimSpace(title) +
			"\": no other words and no section name"
	default:
		text = "Abstract motion graphics (light, shapes and colour) for " + strings.ToLower(orSection(p.Section)) + " of a music video, with no text of any kind: " +
			"no letters, no words and no section name"
	}
	if mood := strings.TrimSpace(prompts.VideoPrompt); mood != "" {
		text += ". Mood and motion: " + mood
	}
	return text + "."
}

func orSection(s string) string {
	if strings.TrimSpace(s) == "" {
		return "a part"
	}
	return "the " + s
}

// RetouchInstruction is what the editing model is told to do with a member's reference in a shot: the shot's own prompt, said as an edit that keeps the person.
// It names the person with what they look like when the cast says it, as the several-people instruction does: the picture alone says little of a face that is
// small in it, and the words keep the model from drifting to another one.
func RetouchInstruction(member director.CastMember, imagePrompt string) string {
	who := strings.TrimRight(strings.TrimSpace(member.Name), ".,")
	if d := strings.TrimRight(strings.TrimSpace(member.Description), ".,"); d != "" {
		who += " (" + d + ")"
	}
	return fmt.Sprintf("Redraw this person, %s, in this scene, keeping exactly the same face, hair, build and clothes: %s", who, strings.TrimSpace(imagePrompt))
}

// memberSeed is the seed of every redrawn picture of a cast member: the same in all the pieces, so what the editing model makes of the same reference varies
// with the scene and not with the number of the piece (the face of one person drifted from piece to piece with a seed per piece).
func memberSeed(name string) int {
	h := 0
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		h = (h*31 + int(r)) % 1000003
	}
	return 2000 + h%7000
}

// MemberSeed is the seed of every redrawn picture of a cast member (see memberSeed): the story flow uses it for the costumes and the shots, so a member keeps
// one face in all of them.
func MemberSeed(name string) int { return memberSeed(name) }

// MultiRetouchInstruction is what the Ideogram editing model is told to do with the references of several members in one shot: the shot's own prompt, said as an
// edit that keeps every person, and naming each one by the position of their picture and by what they look like, because the model merges two people it is
// not told apart (measured: with a plain "image 1 / image 2" the two came out as one woman; named by position and clothes, both kept their faces).
func MultiRetouchInstruction(members []director.CastMember, imagePrompt string) string {
	ordinals := []string{"first", "second", "third", "fourth"}
	var who []string
	for i, m := range members {
		name := strings.TrimRight(strings.TrimSpace(m.Name), ".,")
		if d := strings.TrimRight(strings.TrimSpace(m.Description), ".,"); d != "" {
			name += " (" + d + ")"
		}
		who = append(who, fmt.Sprintf("the %s image is %s", ordinals[i], name))
	}
	return fmt.Sprintf("Redraw these people together in this scene, keeping exactly the same face, hair, build and clothes of each one: %s. %s",
		strings.Join(who, "; "), strings.TrimSpace(imagePrompt))
}

// redrawCast makes the scenes that draw a picture (the first of a piece, the ones that do not go on from another) start from the references of the cast
// members the piece shows, and says who they were ("" when the piece shows nobody with a reference). With an Ideogram editing model every member the piece shows
// (up to config.MaxReferences) is a reference of the scene, the first as `retouch` and the rest as `retouch_refs`; with any other (one picture per edit) the first
// member of the cast is redrawn and a warning says who was left out, so the piece is not silently drawn with fewer people than it shows. A scene without a prompt
// of its own (a clip, a motion page) is left alone.
func redrawCast(in Input, prompts director.Prompts, scenes []config.Scene, piece int) (string, []string) {
	var shown []director.CastMember
	var files []string
	seen := map[string]bool{}
	for _, m := range in.Direction.Treatment.Shows(prompts) {
		if f := in.CastFiles[m.Name]; f != "" && !seen[f] {
			seen[f] = true
			shown, files = append(shown, m), append(files, f)
		}
	}
	if len(shown) == 0 {
		return "", nil
	}
	var warnings []string
	limit := 1
	if in.Retouch != nil && in.Retouch.ModelSet.Ideogram {
		limit = config.MaxReferences
	}
	if len(shown) > limit {
		var left []string
		for _, m := range shown[limit:] {
			left = append(left, m.Name)
		}
		if limit == 1 {
			warnings = append(warnings, fmt.Sprintf("piece %d shows %s, but the editing model takes one reference: only %s is redrawn and %s is left out (the Ideogram engine takes up to %d)",
				piece, joinNames(shown), shown[0].Name, strings.Join(left, ", "), config.MaxReferences))
		} else {
			warnings = append(warnings, fmt.Sprintf("piece %d shows %s, more than the %d references the editing model takes: %s is left out", piece, joinNames(shown), limit, strings.Join(left, ", ")))
		}
		shown, files = shown[:limit], files[:limit]
	}
	done, redrawn := false, 0
	for i := range scenes {
		sc := &scenes[i]
		if sc.Prompt == "" || sc.DependsOn != "" || sc.Image != "" || sc.Clip != "" || sc.IsMotionGraphic() {
			continue
		}
		sc.Retouch = files[0]
		seed := memberSeed(shown[0].Name) + 100*redrawn // the first picture of every piece has the member's seed; another one of the same piece (keyframes) another
		sc.Seed = &seed
		redrawn++
		if len(shown) == 1 {
			sc.Prompt = RetouchInstruction(shown[0], sc.Prompt)
		} else {
			sc.RetouchRefs = append([]string(nil), files[1:]...)
			sc.Prompt = MultiRetouchInstruction(shown, sc.Prompt)
		}
		done = true
	}
	if !done {
		return "", nil // a piece that goes on from the one before shows the members without redrawing the picture
	}
	return joinNames(shown), warnings
}

// joinNames is the names of the members, comma separated.
func joinNames(ms []director.CastMember) string {
	names := make([]string, len(ms))
	for i, m := range ms {
		names[i] = m.Name
	}
	return strings.Join(names, ", ")
}

// piecesText is "piece 3" or "pieces 3, 5 and 7".
func piecesText(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	if len(parts) == 1 {
		return "piece " + parts[0]
	}
	return "pieces " + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// hasEditedLine says a line of the piece was corrected or added by hand, so the times of its words are shared out evenly.
func hasEditedLine(p chop.Piece) bool {
	for _, l := range p.Lines {
		if l.Edited {
			return true
		}
	}
	return false
}
