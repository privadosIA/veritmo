package clipproject

import (
	"gopkg.in/yaml.v3"
	"math"
	"strings"
	"testing"

	"veritmo/internal/music/chop"
	"veritmo/internal/project/config"
	"veritmo/internal/video/lipsync"
)

func secs(v float64) *float64 { return &v }

func TestTheShotsAreTheClipsOfTheGeneratedPiecesAtTheirPlaceInTheSong(t *testing.T) {
	m := chop.Manifest{FPS: 25, Pieces: []chop.Piece{
		{N: 1, Start: 0, End: 6}, {N: 2, Start: 6, End: 10}, {N: 3, Start: 10, End: 20.04},
	}}
	cfg := config.Config{Scenes: []config.Scene{
		{ID: "p001a", Animate: true, SilenceSeconds: secs(3)},
		{ID: "p001b", Animate: true, SilenceSeconds: secs(3)},
		{ID: "p002", SilenceSeconds: secs(4)}, // a picture: not a shot
		{ID: "p003a", Animate: true, SilenceSeconds: secs(5)},
		{ID: "p003b", Animate: true, SilenceSeconds: secs(5.04)},
	}}
	shots, err := Shots(cfg, m)
	if err != nil {
		t.Fatal(err)
	}
	want := []Shot{{Scene: "p001a", Piece: 1, Start: 0, End: 3}, {Scene: "p001b", Piece: 1, Start: 3, End: 6}, {Scene: "p003a", Piece: 3, Start: 10, End: 15}, {Scene: "p003b", Piece: 3, Start: 15, End: 20.04}}
	if len(shots) != len(want) {
		t.Fatalf("%+v", shots)
	}
	for i, w := range want {
		g := shots[i]
		if g.Scene != w.Scene || g.Piece != w.Piece || math.Abs(g.Start-w.Start) > 1e-9 || math.Abs(g.End-w.End) > 1e-9 {
			t.Errorf("shot %d: %+v, want %+v", i, g, w)
		}
	}
	items := TrackItems(shots, func(s string) string { return "veo-" + s + ".mp4" })
	if len(items) != 4 || items[2].ID != "p003a" || items[2].Clip != "veo-p003a.mp4" || items[2].Start != 10 || items[2].End != 15 {
		t.Errorf("%+v", items)
	}
	for i := 1; i < len(items); i++ {
		if items[i].Start < items[i-1].End {
			t.Errorf("items %d and %d overlap: %+v %+v", i-1, i, items[i-1], items[i])
		}
	}
}

func TestAClipThatFallsShortOrLongEndsAtTheBoundaryOfItsPiece(t *testing.T) {
	m := chop.Manifest{FPS: 25, Pieces: []chop.Piece{{N: 1, Start: 0, End: 6.0}, {N: 2, Start: 6.0, End: 12}}}
	cfg := config.Config{Scenes: []config.Scene{
		{ID: "p001a", Animate: true, SilenceSeconds: secs(3.05)},
		{ID: "p001b", Animate: true, SilenceSeconds: secs(3.05)}, // 6.1 s of clips in a 6 s piece
		{ID: "p002", Animate: true, SilenceSeconds: secs(5.98)},  // 20 ms short
	}}
	shots, err := Shots(cfg, m)
	if err != nil || shots[1].End != 6 || shots[2].Start != 6 || shots[2].End != 12 {
		t.Errorf("%v %+v", err, shots)
	}
}

func TestAShotNeedsItsPieceAndItsLength(t *testing.T) {
	m := chop.Manifest{Pieces: []chop.Piece{{N: 1, Start: 0, End: 6}}}
	if _, err := Shots(config.Config{Scenes: []config.Scene{{ID: "p009", Animate: true, SilenceSeconds: secs(3)}}}, m); err == nil || !strings.Contains(err.Error(), "no such piece") {
		t.Errorf("%v", err)
	}
	if _, err := Shots(config.Config{Scenes: []config.Scene{{ID: "p001", Animate: true}}}, m); err == nil || !strings.Contains(err.Error(), "no length") {
		t.Errorf("%v", err)
	}
}

func TestAProjectMadeFromAnotherCutOfTheSongIsRefused(t *testing.T) {
	m := chop.Manifest{Pieces: []chop.Piece{{N: 1, Start: 0, End: 6}}}
	cfg := config.Config{Scenes: []config.Scene{{ID: "p001a", Animate: true, SilenceSeconds: secs(3)}, {ID: "p001b", Animate: true, SilenceSeconds: secs(4)}}}
	if _, err := Shots(cfg, m); err == nil || !strings.Contains(err.Error(), "not made from this cut") {
		t.Errorf("%v", err)
	}
}

func TestAShotIsMarkedSingerOnlyWhenTheSingerIsOnCameraAndALineIsSungInIt(t *testing.T) {
	// MiniMax-H3 makes a piece of 108 frames (4.32 s) of two clips of 54 frames (2.16 s)
	m := manifest(108, 108, 108, 108)
	m.Pieces[0].Lines = []chop.Line{{Text: "the one", Start: 2.5, End: 4.0, Heard: "yes"}}  // sung only in the second clip
	m.Pieces[1].Lines = []chop.Line{{Text: "lost", Start: 4.4, End: 8.0, Heard: "missing"}} // not sung: its times are a guess
	d := directed(m)
	for i, p := range m.Pieces {
		pr, _ := d.For(p.FromSample, p.ToSample)
		pr.SingerOnCamera = i != 2 // the singer is not on camera in the third piece, where a line is sung
		d.Set(p.FromSample, p.ToSample, pr)
	}
	o := build(t, config.Animate{Engine: config.EngineMiniMaxH3}, m, func(in *Input) { in.Direction = d })
	got := map[string]bool{}
	for _, sh := range o.Shots {
		got[sh.Scene] = sh.Singer
	}
	want := map[string]bool{"p001a": false, "p001b": true, "p002a": false, "p002b": false, "p003a": false, "p003b": false, "p004a": true, "p004b": true}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for scene, w := range want {
		if got[scene] != w {
			t.Errorf("%s: singer %v, want %v (%+v)", scene, got[scene], w, o.Shots)
		}
	}
	if !o.Pieces[0].Singer || o.Pieces[1].Singer || o.Pieces[2].Singer || !o.Pieces[3].Singer {
		t.Errorf("%+v", o.Pieces)
	}
	// the mark changes nothing in how a shot is made
	plain := build(t, config.Animate{Engine: config.EngineMiniMaxH3}, m, nil)
	a, _ := yaml.Marshal(o.Config)
	b, _ := yaml.Marshal(plain.Config)
	if string(a) != string(b) {
		t.Errorf("the mark changed the project:\n%s\n%s", a, b)
	}
}

func TestLipsyncMarksOnlyTheScenesOfTheShotsWithTheSingerAndWarnsOnce(t *testing.T) {
	m := manifest(108, 108, 108, 108)
	m.Pieces[0].Lines = []chop.Line{{Text: "the one", Start: 2.5, End: 4.0, Heard: "yes"}}
	m.Pieces[1].Lines = []chop.Line{{Text: "lost", Start: 4.4, End: 8.0, Heard: "missing"}}
	d := directed(m)
	for i, p := range m.Pieces {
		pr, _ := d.For(p.FromSample, p.ToSample)
		pr.SingerOnCamera = i != 2
		d.Set(p.FromSample, p.ToSample, pr)
	}
	motors := config.Animate{Engine: config.EngineMiniMaxH3}
	off := build(t, motors, m, func(in *Input) { in.Direction = d })
	for _, sc := range off.Config.Scenes {
		if sc.Lipsync {
			t.Errorf("lip sync is off unless asked for: %s", sc.ID)
		}
	}
	for _, w := range off.Warnings {
		if strings.Contains(w, "Lip sync") || strings.Contains(w, "lipsync") {
			t.Errorf("no lip-sync warning when it was not asked for: %s", w)
		}
	}
	if off.LipsyncScenes != 0 {
		t.Errorf("marked %d", off.LipsyncScenes)
	}

	on := build(t, motors, m, func(in *Input) { in.Direction = d; in.Lipsync = true })
	got := map[string]bool{}
	for _, sc := range on.Config.Scenes {
		got[sc.ID] = sc.Lipsync
	}
	for _, sh := range on.Shots {
		if got[sh.Scene] != sh.Singer {
			t.Errorf("%s: lipsync %v but singer %v", sh.Scene, got[sh.Scene], sh.Singer)
		}
	}
	if on.LipsyncScenes != 3 || !got["p001b"] || !got["p004a"] || !got["p004b"] || got["p001a"] || got["p003a"] {
		t.Errorf("marked %d: %v", on.LipsyncScenes, got)
	}
	warned := 0
	for _, w := range on.Warnings {
		if w == lipsync.Warning {
			warned++
		}
	}
	if warned != 1 {
		t.Errorf("the warning goes once, not once per shot: %d in %v", warned, on.Warnings)
	}
	// nothing else about how a shot is made changed
	for i := range on.Config.Scenes {
		on.Config.Scenes[i].Lipsync = false
	}
	a, _ := yaml.Marshal(on.Config)
	b, _ := yaml.Marshal(off.Config)
	if string(a) != string(b) {
		t.Errorf("the flag changed more than the marks:\n%s\n%s", a, b)
	}
}

func TestLipsyncWithNobodySingingMarksNothingAndSaysSo(t *testing.T) {
	m := manifest(108, 108)
	o := build(t, config.Animate{Engine: config.EngineMiniMaxH3}, m, func(in *Input) { in.Lipsync = true })
	if o.LipsyncScenes != 0 {
		t.Fatalf("marked %d", o.LipsyncScenes)
	}
	joined := strings.Join(o.Warnings, "\n")
	if !strings.Contains(joined, lipsync.Warning) || !strings.Contains(joined, "no scene was marked") {
		t.Errorf("warnings: %v", o.Warnings)
	}
}

func TestLipsyncIsMarkedOnlyInCloseAndMediumShotsAndAPieceWithoutSizeIsMarkedWithAWarning(t *testing.T) {
	m := manifest(108, 108, 108, 108)
	for i := range m.Pieces {
		m.Pieces[i].Lines = []chop.Line{{Text: "line", Start: m.Pieces[i].Start + 0.2, End: m.Pieces[i].End - 0.2, Heard: "yes"}}
	}
	d := directed(m)
	sizes := []string{"close", "wide", "Medium", ""}
	for i, p := range m.Pieces {
		pr, _ := d.For(p.FromSample, p.ToSample)
		pr.SingerOnCamera = true
		pr.ShotSize = sizes[i]
		d.Set(p.FromSample, p.ToSample, pr)
	}
	o := build(t, config.Animate{Engine: config.EngineMiniMaxH3}, m, func(in *Input) { in.Direction = d; in.Lipsync = true })
	marked := map[int]bool{}
	for _, sh := range o.Shots {
		if !sh.Singer {
			t.Fatalf("every piece has the singer on camera and a line sung: %+v", o.Shots)
		}
		for _, sc := range o.Config.Scenes {
			if sc.ID == sh.Scene && sc.Lipsync {
				marked[sh.Piece] = true
			}
		}
	}
	if !marked[1] || marked[2] || !marked[3] || !marked[4] {
		t.Errorf("close, medium and the one without size are marked, wide is not: %v", marked)
	}
	joined := strings.Join(o.Warnings, "\n")
	if !strings.Contains(joined, "in a wide or detail shot in piece 2,") || !strings.Contains(joined, "no shot size for piece 4") || strings.Contains(joined, "shot in piece 1") || strings.Contains(joined, "for piece 1") {
		t.Errorf("warnings:\n%s", joined)
	}
	// the mark of the shot (the singer is there) does not depend on the size: it is what it was before
	for _, sh := range o.Shots {
		if !sh.Singer {
			t.Errorf("%+v", sh)
		}
	}
}

func TestLipsyncWithOnlyWideAndDetailShotsMarksNothingAndSaysSo(t *testing.T) {
	m := manifest(108, 108)
	for i := range m.Pieces {
		m.Pieces[i].Lines = []chop.Line{{Text: "line", Start: m.Pieces[i].Start + 0.2, End: m.Pieces[i].End - 0.2, Heard: "yes"}}
	}
	d := directed(m)
	for i, p := range m.Pieces {
		pr, _ := d.For(p.FromSample, p.ToSample)
		pr.SingerOnCamera, pr.ShotSize = true, []string{"wide", "detail"}[i]
		d.Set(p.FromSample, p.ToSample, pr)
	}
	o := build(t, config.Animate{Engine: config.EngineMiniMaxH3}, m, func(in *Input) { in.Direction = d; in.Lipsync = true })
	joined := strings.Join(o.Warnings, "\n")
	if o.LipsyncScenes != 0 || !strings.Contains(joined, "in a wide or detail shot in pieces 1 and 2") || !strings.Contains(joined, "no close or medium shot") {
		t.Errorf("marked %d:\n%s", o.LipsyncScenes, joined)
	}
}
