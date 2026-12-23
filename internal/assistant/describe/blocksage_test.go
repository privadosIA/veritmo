package describe

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const (
	adult    = `{"people":1,"minor":false,"unclear":false}`
	minor    = `{"people":1,"minor":true,"unclear":false}`
	unjudged = `{"people":1,"minor":false,"unclear":true}`
	nobody   = `{"people":0,"minor":false,"unclear":false}`
)

// agePlan is a plan of two blocks whose frames are one letter each (a to c, d to f); the second look at a block gives its digit and x.
func agePlan() VideoPlan {
	return VideoPlan{Duration: 14, Blocks: []BlockView{
		{ShotRange: ShotRange{Start: 0, End: 7}, Frames: [][]byte{[]byte("a"), []byte("b"), []byte("c")}},
		{ShotRange: ShotRange{Start: 7, End: 14}, Frames: [][]byte{[]byte("d"), []byte("e"), []byte("f")}},
	}, More: func(_ context.Context, i int) ([][]byte, error) {
		return [][]byte{[]byte{byte('0' + i)}, []byte("x")}, nil
	}}
}

// ages answers the age check by the first picture shown.
func ages(by map[byte]string) func([]byte) string {
	return func(p []byte) string {
		if a, ok := by[p[0]]; ok {
			return a
		}
		return adult
	}
}

func systems(f *fakeOllama) (all string) {
	for _, c := range f.chats {
		all += c["messages"].([]any)[0].(map[string]any)["content"].(string) + "\n"
	}
	return all
}

func see(t *testing.T, by map[byte]string, set func(*fakeOllama)) (Seen, *fakeOllama, error) {
	t.Helper()
	f := newFake()
	d := seeDescriber(t, f)
	f.ageFn, f.nudityReply, f.peopleReply = ages(by), `{"nudity":false}`, `{"different_people":1}`
	if set != nil {
		set(f)
	}
	seen, err := d.SeeVideo(context.Background(), agePlan(), Options{})
	return seen, f, err
}

func assertNothingDescribed(t *testing.T, f *fakeOllama) {
	t.Helper()
	if strings.Contains(systems(f), "You are shown three frames") {
		t.Fatal("nothing may be described when the video is refused")
	}
}

func TestSeeVideoUnder18InOneFrameOfAnyBlockRefuses(t *testing.T) {
	for name, by := range map[string]map[byte]string{
		"first look":                {'d': minor},
		"a frame of the second one": {'a': unjudged, '0': minor},
	} {
		_, f, err := see(t, by, nil)
		var mb *MinorBlocksError
		if !errors.As(err, &mb) || errors.Is(err, ErrAgeUnclear) {
			t.Fatalf("%s: want a MinorBlocksError, got %v", name, err)
		}
		assertNothingDescribed(t, f)
	}
}

func TestSeeVideoUnjudgedThenConfirmedDescribesInFull(t *testing.T) {
	seen, f, err := see(t, map[byte]string{'a': unjudged, '0': nobody, 'x': adult}, nil)
	if err != nil || seen.SubjectUnknown || seen.Look.Subject == "" {
		t.Fatalf("%v %+v", err, seen)
	}
	if strings.Contains(systems(f), "Call any person only") || seen.Frames != 8 {
		t.Errorf("described in full from 8 frames: %d", seen.Frames)
	}
}

func TestSeeVideoNeverJudgedDescribesWithoutThePerson(t *testing.T) {
	// An empty frame confirms nobody.
	seen, f, err := see(t, map[byte]string{'a': unjudged, 'd': unjudged, '0': nobody, '1': nobody, 'x': nobody}, nil)
	if err != nil || !seen.SubjectUnknown || seen.Look.Subject != "" || len(seen.Unjudged) != 2 {
		t.Fatalf("%v %+v", err, seen)
	}
	all := systems(f)
	if !strings.Contains(all, "Call any person only") || !strings.Contains(all, `"framing" and "lighting". "framing"`) {
		t.Errorf("the neutral instructions were not used: %s", all)
	}
	for _, literal := range []string{"Describe literally"} {
		if strings.Contains(all, literal) {
			t.Errorf("a literal description was asked of a person whose age is unknown")
		}
	}
}

func TestSeeVideoOnePersonJudgedInOneBlockIsFullOnlyWhenThereIsOne(t *testing.T) {
	by := map[byte]string{'d': unjudged, '1': unjudged, 'x': unjudged}
	seen, _, err := see(t, by, nil)
	if err != nil || seen.SubjectUnknown {
		t.Fatalf("one person confirmed in the first block: %v %+v", err, seen)
	}
	for _, reply := range []string{`{"different_people":2}`, "perhaps"} {
		seen, _, err = see(t, by, func(f *fakeOllama) { f.peopleReply = reply })
		if err != nil || !seen.SubjectUnknown {
			t.Fatalf("%s: with more than one person the subject is unknown: %v %+v", reply, err, seen)
		}
	}
	two := `{"people":2,"minor":false,"unclear":true}`
	seen, _, err = see(t, map[byte]string{'a': two, '0': adult, 'x': adult}, nil)
	if err != nil || !seen.SubjectUnknown {
		t.Fatalf("one of two people confirmed does not settle the block: %v %+v", err, seen)
	}
}

func TestSeeVideoUnjudgedWithNudityRefuses(t *testing.T) {
	by := map[byte]string{'a': unjudged, '0': unjudged, 'x': unjudged, 'd': nobody}
	for _, reply := range []string{`{"nudity":true}`, `{}`, "not json"} {
		_, f, err := see(t, by, func(f *fakeOllama) { f.nudityReply = reply })
		var n *UnjudgedNudityError
		if !errors.As(err, &n) || !errors.Is(err, ErrMinor) {
			t.Fatalf("%s: want an UnjudgedNudityError, got %v", reply, err)
		}
		assertNothingDescribed(t, f)
	}
}

func TestSeeVideoAnUnreadableAgeCheckIsUnjudged(t *testing.T) {
	seen, _, err := see(t, map[byte]string{'a': "hmm", '0': "hmm", 'x': "hmm", 'd': nobody}, nil)
	if err != nil || !seen.SubjectUnknown {
		t.Fatalf("%v %+v", err, seen)
	}
}

func TestSeeVideoTheAgeChecksDoNotCountAgainstTheCap(t *testing.T) {
	seen, _, err := see(t, map[byte]string{'a': unjudged, '0': unjudged, 'x': unjudged}, nil)
	if err != nil || seen.Calls <= 3 {
		t.Fatalf("%v %d", err, seen.Calls)
	}
	f := newFake()
	d := seeDescriber(t, f)
	f.ageFn, f.nudityReply, f.peopleReply, d.MaxCalls = ages(map[byte]string{'a': unjudged, '0': unjudged, 'x': unjudged}), `{"nudity":false}`, `{"different_people":1}`, 3
	if _, err := d.SeeVideo(context.Background(), agePlan(), Options{}); err != nil {
		t.Fatalf("the cap is for the describing model: %v", err)
	}
}

// prompts are the system prompts that described, without the checks.
func describers(f *fakeOllama) (out []string) {
	for _, c := range f.chats {
		sys := c["messages"].([]any)[0].(map[string]any)["content"].(string)
		if !strings.HasPrefix(sys, "You check") {
			out = append(out, sys)
		}
	}
	return out
}

func TestPictureAndClipWithAnUnjudgedAgeAreDescribedWithoutThePerson(t *testing.T) {
	for _, c := range []struct {
		file  string
		split bool
	}{{"a.png", false}, {"c.mp4", false}, {"c.mp4", true}} {
		f := newFake()
		f.mergeReply = `{"prompt":"` + goodText + `","motion":"slow push in"}`
		d := f.server(t)
		d.Shots = func(context.Context, string) ([]ShotRange, [][]byte, error) {
			return []ShotRange{{0, 2}, {2, 4}}, [][]byte{{1}, {2}}, nil
		}
		f.age = unjudged
		res, err := d.Describe(context.Background(), file(t, c.file), Options{Split: c.split})
		if err != nil || !res.SubjectUnknown {
			t.Fatalf("%+v: %v %+v", c, err, res)
		}
		got := describers(f)
		if len(got) == 0 {
			t.Fatalf("%+v: nothing was described", c)
		}
		for _, sys := range got {
			if !strings.Contains(sys, `only "the subject"`) || strings.Contains(sys, "Describe literally") || strings.Contains(sys, "adult age") {
				t.Errorf("%+v: not a neutral instruction: %s", c, sys)
			}
		}
	}
}

func TestPictureUnder18AndUnjudgedNudityRefuseAndAnAdultIsNotAskedAboutNudity(t *testing.T) {
	f := newFake()
	d := f.server(t)
	f.age = minor
	if _, err := d.Describe(context.Background(), file(t, "a.png"), Options{}); !errors.Is(err, ErrMinor) || !strings.Contains(err.Error(), "under 18") {
		t.Fatalf("minor: %v", err)
	}
	f.age, f.nudityReply = unjudged, `{"nudity":true}`
	var nude *UnjudgedNudityError
	if res, err := d.Describe(context.Background(), file(t, "a.png"), Options{}); !errors.As(err, &nude) || !errors.Is(err, ErrMinor) || res.Prompt != "" {
		t.Fatalf("unjudged with nudity: %v", err)
	}
	f.chats, f.age = nil, adult
	res, err := d.Describe(context.Background(), file(t, "a.png"), Options{})
	if err != nil || res.SubjectUnknown || strings.Contains(systems(f), "You check pictures of a video") {
		t.Fatalf("a confirmed adult changes nothing: %v", err)
	}
}

func TestLookWithoutThePerson(t *testing.T) {
	f := newFake()
	d := f.server(t)
	f.age = unjudged
	look, err := d.DescribePicture(context.Background(), []byte("p"), Options{})
	if err != nil || !look.SubjectUnknown || !strings.Contains(systems(f), `only "the subject"`) {
		t.Fatalf("%v %+v", err, look)
	}
}
