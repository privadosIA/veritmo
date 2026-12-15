package clipproject

import (
	"fmt"
	"strings"
	"testing"

	"veritmo/internal/music/chop"
	"veritmo/internal/project/config"
)

func inSection(m chop.Manifest, sections ...string) chop.Manifest {
	for i := range m.Pieces {
		m.Pieces[i].Section = sections[i]
	}
	return m
}

func continuous(in *Input) {
	in.Continuous = true
	in.CastFiles = map[string]string{"Evan": "cast-evan.png", "Mara": "cast-mara.png"}
	in.Retouch = castRetouch
}

// With continuity continuous, inside a section a piece goes on from the last clip of the one before: its first scene depends on it and draws nothing, and
// only the first piece of the section starts from the cast's picture.
func TestContinuousPiecesOfASectionGoOnFromTheLastClipOfTheOneBefore(t *testing.T) {
	m := inSection(manifest(150, 50, 50, 50), "Verse 1", "Verse 1", "Verse 1", "Chorus")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in); in.MaxChainClips = 100 })
	if first := scene(o, "p001a"); first.DependsOn != "" || first.Retouch != "cast-evan.png" {
		t.Errorf("the first piece of the section starts from the cast's picture: %+v", first)
	}
	if two := scene(o, "p002"); two.Retouch != "" {
		t.Errorf("piece 2 goes on from the last clip of piece 1 and draws nothing: %+v", two)
	}
	last1 := o.Pieces[0].Scenes[len(o.Pieces[0].Scenes)-1]
	if scene(o, "p002").DependsOn != last1 || scene(o, "p003").DependsOn != "p002" {
		t.Errorf("the chain must follow the pieces: %q, %q", scene(o, "p002").DependsOn, scene(o, "p003").DependsOn)
	}
	if o.Pieces[1].Continues != last1 || o.Pieces[0].Continues != "" {
		t.Errorf("the pieces say what they go on from: %+v", o.Pieces)
	}
	if four := scene(o, "p004"); four.DependsOn != "" {
		t.Errorf("a new section starts again from its own picture: %+v", four)
	}
	if err := o.Config.Validate(); err != nil && strings.Contains(err.Error(), "depends_on") {
		t.Errorf("the chain is not valid: %v", err)
	}
}

// A piece that is not an animated picture of the pipeline (a clip of the user's, a page of motion) cuts the chain: the piece after it starts again.
func TestContinuousChainIsCutByAPieceThatIsNotGenerated(t *testing.T) {
	m := manifest(50, 50, 50)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.Direction = castDirection(m)
		continuous(in)
		in.Pieces = map[int]Piece{2: {Kind: KindMotion}}
	})
	if scene(o, "p003").DependsOn != "" {
		t.Errorf("after a page of motion the chain starts again: %+v", scene(o, "p003"))
	}
	if scene(o, "p002").DependsOn != "" {
		t.Errorf("a page of motion goes on from nothing: %+v", scene(o, "p002"))
	}
}

// A chain is counted in clips, not in pieces (each clip starts from one decoded frame, so the drift piles up clip after clip): once it has MaxChainClips
// clips the next piece starts again from its own picture, which is the cast's when it shows a member.
func TestContinuousChainRestartsWhenItHasEnoughClips(t *testing.T) {
	frames := make([]int, 10)
	for i := range frames {
		frames[i] = 50 // one LTX clip each
	}
	m := manifest(frames...)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in) })
	for n := 1; n <= 10; n++ {
		id := fmt.Sprintf("p%03d", n)
		want := fmt.Sprintf("p%03d", n-1)
		if (n-1)%DefaultMaxChainClips == 0 { // a chain of DefaultMaxChainClips pieces (one clip each), then it starts again
			want = ""
		}
		if got := scene(o, id).DependsOn; got != want {
			t.Errorf("%s depends on %q, want %q", id, got, want)
		}
	}
	n := DefaultMaxChainClips + 1 // the piece that starts again
	if id := fmt.Sprintf("p%03d", n); scene(o, id).Retouch != "cast-evan.png" || o.Pieces[n-1].Cast != "Evan" {
		t.Errorf("the piece that restarts the chain draws its picture from the cast again: %+v", scene(o, id))
	}
	if o.Pieces[n-2].ChainClips != DefaultMaxChainClips || o.Pieces[n-1].ChainClips != 1 {
		t.Errorf("the pieces say how long their chain is: %d, %d", o.Pieces[n-2].ChainClips, o.Pieces[n-1].ChainClips)
	}
	restarts := 0
	for _, w := range o.Warnings {
		if strings.Contains(w, fmt.Sprintf("piece %d starts again from its own picture", n)) && strings.Contains(w, fmt.Sprintf("%d clips", DefaultMaxChainClips)) {
			restarts++
		}
	}
	if restarts != 1 {
		t.Errorf("a restart because of the length is told in the warnings: %v", o.Warnings)
	}
}

// A piece is never cut in the middle: a piece of several clips that starts a chain under the limit goes on to its end, and the chain is checked at the next piece.
func TestContinuousChainIsCheckedAtTheStartOfAPiece(t *testing.T) {
	m := manifest(150, 150, 150) // 6 s: with LTX 49 frames, 4 clips each
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in); in.MaxChainClips = 5 })
	if o.Pieces[0].ChainClips != len(o.Pieces[0].Scenes) {
		t.Fatalf("chain of piece 1: %+v", o.Pieces[0])
	}
	if scene(o, o.Pieces[1].Scenes[0]).DependsOn != o.Pieces[0].Scenes[len(o.Pieces[0].Scenes)-1] {
		t.Errorf("piece 2 goes on from piece 1 (its chain is under the limit): %+v", o.Pieces[1])
	}
	if n := o.Pieces[1].ChainClips; n != len(o.Pieces[0].Scenes)+len(o.Pieces[1].Scenes) {
		t.Errorf("piece 2 was not cut in the middle: its chain has %d clips", n)
	}
	if scene(o, o.Pieces[2].Scenes[0]).DependsOn != "" {
		t.Errorf("piece 3 starts again: the chain went over the limit: %+v", scene(o, o.Pieces[2].Scenes[0]))
	}
}

func TestNegativeChainClipsIsRefused(t *testing.T) {
	m := manifest(50)
	in := Input{Base: base(config.Animate{Engine: config.EngineLTX, Frames: 49}), Song: "song.mp3", Manifest: m, Direction: directed(m), MaxChainClips: -1}
	if _, err := Build(in); err == nil || !strings.Contains(err.Error(), "chain_clips") {
		t.Fatalf("err = %v", err)
	}
}

func TestContinuityCastDoesNotChain(t *testing.T) {
	m := manifest(50, 50)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in); in.Continuous = false })
	if scene(o, "p002").DependsOn != "" || o.Pieces[1].Continues != "" {
		t.Errorf("without continuous every piece starts from its own picture: %+v", scene(o, "p002"))
	}
}

func keyframes(in *Input) {
	in.Keyframes = true
	in.CastFiles = map[string]string{"Evan": "cast-evan.png", "Mara": "cast-mara.png"}
	in.Retouch = castRetouch
}

// With continuity keyframes every clip has its own first picture (redrawn from the cast's reference, with its own seed) and ends on the picture the next
// clip starts from: inside a piece and across the pieces of a section; nothing is made from a frame of another clip.
func TestKeyframesEveryClipEndsOnThePictureTheNextOneStartsFrom(t *testing.T) {
	m := inSection(manifest(150, 50, 50, 50), "Verse 1", "Verse 1", "Verse 1", "Chorus")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); keyframes(in) })
	var all []string
	for _, p := range o.Pieces {
		all = append(all, p.Scenes...)
	}
	for i, id := range all {
		sc := scene(o, id)
		if sc.DependsOn != "" {
			t.Errorf("%s: no frame of another clip is used, but it depends on %s", id, sc.DependsOn)
		}
		if sc.Prompt == "" || !strings.HasPrefix(sc.Prompt, "Redraw this person") && sc.Retouch != "" {
			t.Errorf("%s: %+v", id, sc)
		}
		want := ""
		if i+1 < len(all) && id != o.Pieces[2].Scenes[len(o.Pieces[2].Scenes)-1] { // the last clip of the section ends on nothing
			want = all[i+1]
		}
		if sc.EndFrom != want {
			t.Errorf("%s ends on %q, want %q", id, sc.EndFrom, want)
		}
	}
	// the pieces say how they are linked
	if o.Pieces[0].EndsOn != "p002" || o.Pieces[1].Continues != scene(o, o.Pieces[0].Scenes[len(o.Pieces[0].Scenes)-1]).ID || o.Pieces[3].Continues != "" {
		t.Errorf("pieces: %+v", o.Pieces)
	}
	// clips of one piece draw different pictures (another seed each) so that the cut between them is not a copy
	a, b := scene(o, "p001a"), scene(o, "p001b")
	if *a.Seed == *b.Seed {
		t.Errorf("the keyframes of one piece must not be the same picture: seeds %d and %d", *a.Seed, *b.Seed)
	}
	// (piece 2 shows nobody of the cast, so its picture is drawn from its prompt as in every continuity; piece 3 shows Mara)
	if a.Retouch != "cast-evan.png" || b.Retouch != "cast-evan.png" || scene(o, "p002").Retouch != "" || scene(o, "p003").Retouch != "cast-mara.png" {
		t.Errorf("every keyframe that shows a member is redrawn from the reference: %q %q %q %q", a.Retouch, b.Retouch, scene(o, "p002").Retouch, scene(o, "p003").Retouch)
	}
	if err := o.Config.Validate(); err != nil && (strings.Contains(err.Error(), "end_from") || strings.Contains(err.Error(), "depends_on")) {
		t.Errorf("the project is not valid: %v", err)
	}
	// without a limit of chain: keyframes do not drift
	if o.Pieces[1].ChainClips != 0 {
		t.Errorf("keyframes have no chain: %+v", o.Pieces[1])
	}
}

// A piece that is not an animated picture (a page of motion) or a new section cuts the links: the last clip before it ends on nothing.
func TestKeyframesAreCutByASectionOrAPieceThatIsNotGenerated(t *testing.T) {
	m := inSection(manifest(50, 50, 50, 50), "Verse 1", "Verse 1", "Verse 1", "Verse 1")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) {
		in.Direction = castDirection(m)
		keyframes(in)
		in.Pieces = map[int]Piece{3: {Kind: KindMotion}}
	})
	if scene(o, "p001").EndFrom != "p002" {
		t.Errorf("p001 ends on the next piece: %q", scene(o, "p001").EndFrom)
	}
	if scene(o, "p002").EndFrom != "" || scene(o, "p003").EndFrom != "" || o.Pieces[3].Continues != "" {
		t.Errorf("a page of motion cuts the links: p002 %q, p003 %q, piece 4 %q", scene(o, "p002").EndFrom, scene(o, "p003").EndFrom, o.Pieces[3].Continues)
	}
}

func TestKeyframesAndContinuousExcludeEachOther(t *testing.T) {
	m := manifest(50)
	in := Input{Base: base(config.Animate{Engine: config.EngineLTX, Frames: 49}), Song: "song.mp3", Manifest: m, Direction: directed(m), Keyframes: true, Continuous: true}
	if _, err := Build(in); err == nil || !strings.Contains(err.Error(), "choose one") {
		t.Fatalf("err = %v", err)
	}
}

// Continuity continuous refreshes: every clip that goes on from another carries the reference its chain started from as `refresh` (the editing model redraws
// its first frame lightly before it is animated); the clip that starts the chain is redrawn from the reference (retouch), not refreshed.
func TestContinuousRefreshesEveryChainedClipWithTheReferenceOfItsChain(t *testing.T) {
	m := inSection(manifest(150, 50, 50, 50), "Verse 1", "Verse 1", "Verse 1", "Chorus")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in); in.MaxChainClips = 100 })
	chained := 0
	for _, sc := range o.Config.Scenes {
		switch {
		case sc.DependsOn == "" && sc.Refresh != "":
			t.Errorf("%s starts a chain: it is redrawn, not refreshed: %+v", sc.ID, sc)
		case sc.DependsOn != "":
			chained++
			if sc.Refresh != "cast-evan.png" && sc.Refresh != "cast-mara.png" {
				t.Errorf("%s goes on from %s and has no reference to refresh with: %q", sc.ID, sc.DependsOn, sc.Refresh)
			}
		}
	}
	if chained < 4 {
		t.Errorf("a section of several clips must be one chain, only %d links", chained)
	}
	if got := scene(o, "p001b").Refresh; got != scene(o, "p001a").Retouch {
		t.Errorf("p001b is refreshed with %q, its chain started from %q", got, scene(o, "p001a").Retouch)
	}
	if err := o.Config.Validate(); err != nil && (strings.Contains(err.Error(), "refresh refreshes") || strings.Contains(err.Error(), "refresh needs") || strings.Contains(err.Error(), "must be the name")) {
		t.Errorf("the project is not valid: %v", err)
	}
}

// A chain that has no reference (its first scene shows nobody of the cast) is not refreshed; keyframes and the plain cast do not refresh.
func TestOnlyAChainWithAReferenceIsRefreshed(t *testing.T) {
	m := manifest(150, 50)
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in); in.CastFiles = nil; in.Retouch = nil })
	for _, sc := range o.Config.Scenes {
		if sc.Refresh != "" {
			t.Errorf("%s has nobody to refresh with: %+v", sc.ID, sc)
		}
	}
	m = manifest(150, 50)
	for name, mod := range map[string]func(*Input){"cast": func(in *Input) { in.Direction = castDirection(m); continuous(in); in.Continuous = false }, "keyframes": func(in *Input) { in.Direction = castDirection(m); keyframes(in) }} {
		o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, mod)
		for _, sc := range o.Config.Scenes {
			if sc.Refresh != "" {
				t.Errorf("continuity %s must not refresh: %+v", name, sc)
			}
		}
	}
}

// The chain restarts at the limit, and the warning does not claim that every clip drifts: the refresh slows it down.
func TestARefreshedChainRestartsAtTheLimitAndSaysWhy(t *testing.T) {
	m := inSection(manifest(150, 50, 50), "Verse 1", "Verse 1", "Verse 1")
	o := build(t, config.Animate{Engine: config.EngineLTX, Frames: 49}, m, func(in *Input) { in.Direction = castDirection(m); continuous(in); in.MaxChainClips = 3 })
	found := false
	for _, w := range o.Warnings {
		if strings.Contains(w, "starts again from its own picture") {
			found = true
			if !strings.Contains(w, "slows the drift") || strings.Contains(w, "drifts a little more") {
				t.Errorf("the warning of a refreshed chain: %s", w)
			}
		}
	}
	if !found {
		t.Errorf("a limit of 3 clips must restart the chain: %v", o.Warnings)
	}
}
