package describe

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const adultAnswer = `{"people":1,"minor":false,"unclear":false,"medium":"photo"}`

func TestCheckAdults_OnlyAConfirmedAdultGoesOn(t *testing.T) {
	for name, tc := range map[string]struct {
		age  string
		want error
	}{
		"a child":             {`{"people":1,"minor":true,"unclear":false,"medium":"photo"}`, ErrMinor},
		"cannot be judged":    {`{"people":1,"minor":false,"unclear":true}`, ErrAgeUnclear},
		"an answer of no use": {`not json at all`, ErrAgeUnclear},
		"nobody":              {`{"people":0,"minor":false,"unclear":false}`, ErrNobody},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			f.age = tc.age
			_, err := f.server(t).CheckAdults(context.Background(), []byte{1}, nil)
			// every one of them also is an ErrMinor: what cannot be confirmed is treated as a minor would be
			if !errors.Is(err, tc.want) || !errors.Is(err, ErrMinor) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if len(f.unloaded) == 0 {
				t.Error("the judge was left loaded")
			}
		})
	}
}

func TestCheckAdults_AnAdultGoesOnAndTheCutOfThePictureIsSaid(t *testing.T) {
	for answer, want := range map[string]string{`{"lowest":"feet"}`: CutFull, `{"lowest":"thighs"}`: CutKnees, `{"lowest":"hips"}`: CutHalf, `nonsense`: ""} {
		f := newFake()
		f.age, f.describeReply = adultAnswer, answer
		cut, err := f.server(t).CheckAdults(context.Background(), []byte{1}, nil)
		if err != nil || cut != want {
			t.Errorf("%s: cut %q, %v", answer, cut, err)
		}
	}
}

func TestCheckAdults_EveryFrameOfAVideoIsJudged(t *testing.T) {
	const (
		child  = `{"people":1,"minor":true,"unclear":false,"medium":"photo"}`
		unsure = `{"people":1,"minor":false,"unclear":true}`
		two    = `{"people":2,"minor":false,"unclear":true}`
		none   = `{"people":0,"minor":false,"unclear":false}`
	)
	for name, tc := range map[string]struct {
		frames []string
		want   error
	}{
		"all adults":                      {[]string{adultAnswer, adultAnswer}, nil},
		"a child in the last frame":       {[]string{adultAnswer, adultAnswer, child}, ErrMinor},
		"never judged":                    {[]string{unsure, unsure}, ErrAgeUnclear},
		"a back, judged in another frame": {[]string{adultAnswer, unsure}, nil},
		"a second person never judged":    {[]string{adultAnswer, two}, ErrAgeUnclear},
		"nobody":                          {[]string{none, none}, ErrNobody},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			var frames [][]byte
			for i := range tc.frames {
				frames = append(frames, []byte{byte(10 + i)})
			}
			f.ageFn = func(p []byte) string {
				if len(p) > 0 && p[0] >= 10 {
					return tc.frames[p[0]-10]
				}
				return adultAnswer // the picture
			}
			f.describeReply = `{"lowest":"knees"}`
			_, err := f.server(t).CheckAdults(context.Background(), []byte{1}, frames)
			if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCheckAdults_WithoutAJudgeNobodyIsConfirmed(t *testing.T) {
	f := newFake()
	delete(f.installed, "gemma4:26b")
	d := f.server(t)
	var ace *AgeCheckError
	if err := d.JudgeReady(context.Background()); !errors.As(err, &ace) || !strings.Contains(err.Error(), "gemma4:26b") {
		t.Errorf("ready: %v", err)
	}
	if _, err := f.server(t).CheckAdults(context.Background(), []byte{1}, nil); !errors.As(err, &ace) {
		t.Errorf("check: %v", err)
	}
	if len(f.chats) != 0 {
		t.Errorf("another model was asked: %d calls", len(f.chats))
	}
}
