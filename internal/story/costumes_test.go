package story

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"veritmo/internal/music/director"
)

type fakeRedraw struct {
	calls []struct {
		ref         string
		instruction string
		seed        int64
	}
	err error
}

func (f *fakeRedraw) Redraw(_ context.Context, ref []byte, instruction string, seed int64) ([]byte, error) {
	f.calls = append(f.calls, struct {
		ref         string
		instruction string
		seed        int64
	}{string(ref), instruction, seed})
	if f.err != nil {
		return nil, f.err
	}
	return []byte("PNG " + instruction), nil
}

func costumeStory(t *testing.T) (string, Treatment) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, director.CastDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, director.CastDir, "luna.png"), []byte("luna-face"), 0o644); err != nil {
		t.Fatal(err)
	}
	tr := Treatment{Treatment: director.Treatment{
		Sets: []string{"the hallway", "the pier in the rain"},
		Cast: []director.CastMember{{Name: "Luna", Reference: "luna.png"}, {Name: "Teo"}}, CastApproved: true,
	}, Costumes: []Costume{{Member: "Luna", Place: "the pier in the rain", Look: "a yellow raincoat"}, {Member: "Teo", FromBeat: 2, ToBeat: 3, Look: "a grey suit"}}}
	return dir, tr
}

func TestMakeCostumesRedrawsTheMembersReferenceWithTheirOwnSeed(t *testing.T) {
	dir, tr := costumeStory(t)
	f := &fakeRedraw{}
	rep, err := MakeCostumes(context.Background(), dir, &tr, f.Redraw)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Made != 1 || len(rep.Skipped) != 1 || !strings.Contains(rep.Skipped[0], "Teo has no reference") {
		t.Errorf("%+v: Luna's is made and Teo's waits for the reference", rep)
	}
	if len(f.calls) != 1 || f.calls[0].ref != "luna-face" || f.calls[0].seed != MemberSeed("Luna") || f.calls[0].seed != MemberSeed(" luna ") {
		t.Errorf("calls %+v: the member's picture and the member's seed", f.calls)
	}
	if !strings.Contains(f.calls[0].instruction, "a yellow raincoat") || !strings.Contains(f.calls[0].instruction, "same face") {
		t.Errorf("instruction %q", f.calls[0].instruction)
	}
	c := tr.Costumes[0]
	if c.Reference == "" || c.ReferenceSource != "redrawn" || !strings.HasPrefix(c.Reference, "luna-the-pier-in-the-rain-") {
		t.Errorf("costume %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, CostumeDir, c.Reference)); err != nil {
		t.Error(err)
	}
	if tr.CastApproved {
		t.Error("a new costume takes the approval of the cast back")
	}
	if err := tr.CostumesReady(); err == nil || !strings.Contains(err.Error(), "Teo") {
		t.Errorf("the costume of Teo has no picture: %v", err)
	}
}

func TestMakeCostumesCachesAndFollowsTheMembersPicture(t *testing.T) {
	dir, tr := costumeStory(t)
	tr.Costumes = tr.Costumes[:1]
	f := &fakeRedraw{}
	if _, err := MakeCostumes(context.Background(), dir, &tr, f.Redraw); err != nil {
		t.Fatal(err)
	}
	first := tr.Costumes[0].Reference
	tr.CastApproved = true
	rep, err := MakeCostumes(context.Background(), dir, &tr, f.Redraw)
	if err != nil || rep.Cached != 1 || rep.Made != 0 || len(f.calls) != 1 || !tr.CastApproved || tr.Costumes[0].Reference != first {
		t.Fatalf("the same costume is not drawn again: %+v %v calls %d approved %v", rep, err, len(f.calls), tr.CastApproved)
	}
	// another reference of the member (a new face) is another costume picture, and the old file goes
	if err := os.WriteFile(filepath.Join(dir, director.CastDir, "luna.png"), []byte("luna-new-face"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = MakeCostumes(context.Background(), dir, &tr, f.Redraw)
	if err != nil || rep.Made != 1 || tr.Costumes[0].Reference == first || tr.CastApproved {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := os.Stat(filepath.Join(dir, CostumeDir, first)); !os.IsNotExist(err) {
		t.Error("the picture of the old face is removed")
	}
	// changing the clothes is another picture too
	tr.Costumes[0].Look = "a red coat"
	before := tr.Costumes[0].Reference
	if _, err := MakeCostumes(context.Background(), dir, &tr, f.Redraw); err != nil || tr.Costumes[0].Reference == before {
		t.Errorf("other clothes, other picture: %v", err)
	}
	if err := tr.CostumesReady(); err == nil || !strings.Contains(err.Error(), "Teo") {
		t.Errorf("Teo has no reference: %v", err)
	}
	tr.Cast[1].Reference = "teo.png"
	if err := tr.CostumesReady(); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Errorf("the costumes are looked at with the cast and approved: %v", err)
	}
	tr.CastApproved = true
	if err := tr.CostumesReady(); err != nil {
		t.Errorf("cast and costumes are ready: %v", err)
	}
}

func TestMakeCostumesStopsOnAnEngineError(t *testing.T) {
	dir, tr := costumeStory(t)
	f := &fakeRedraw{err: errors.New("the editing model is not installed")}
	_, err := MakeCostumes(context.Background(), dir, &tr, f.Redraw)
	if err == nil || !strings.Contains(err.Error(), "not installed") || !strings.Contains(err.Error(), "Luna") {
		t.Errorf("%v", err)
	}
	if tr.Costumes[0].Reference != "" {
		t.Error("nothing is kept of a costume that was not made")
	}
}

func TestReferenceForPicksTheCostumeThenTheMember(t *testing.T) {
	dir, tr := costumeStory(t)
	if got := tr.ReferenceFor("Luna", "the pier in the rain", 2); got != "cast/luna.png" {
		t.Errorf("a costume with no picture yet: the member's own: %q", got)
	}
	if _, err := MakeCostumes(context.Background(), dir, &tr, (&fakeRedraw{}).Redraw); err != nil {
		t.Fatal(err)
	}
	if got := tr.ReferenceFor("luna", "The pier in the rain", 2); !strings.HasPrefix(got, "costumes/luna-the-pier-in-the-rain-") {
		t.Errorf("on the pier: %q", got)
	}
	if got := tr.ReferenceFor("Luna", "the hallway", 1); got != "cast/luna.png" {
		t.Errorf("in the hallway she wears what the cast says: %q", got)
	}
	if got := tr.ReferenceFor("Teo", "the hallway", 1); got != "" {
		t.Errorf("a member with no picture: %q", got)
	}
}
