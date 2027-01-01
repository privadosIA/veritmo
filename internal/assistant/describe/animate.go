package describe

// animate.go: what a tool that makes the person of a picture move needs from the judge of the age. It is stricter than the check of a description, which
// may describe a picture without its person when an age cannot be judged: here the person is what is made, so only a confirmed adult goes on.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"veritmo/internal/assistant/assist"
)

// ErrNobody marks a picture or a video in which the judge sees no person: there is no age to confirm. It is also an ErrAgeUnclear and an ErrMinor.
var ErrNobody error = nobodyError{}

type nobodyError struct{}

func (nobodyError) Error() string {
	return "no person is seen whose age can be confirmed"
}

func (nobodyError) Is(target error) bool { return target == ErrAgeUnclear || target == ErrMinor }

// What of the person of a picture is in it: the whole body, from the knees up, or half of it.
const (
	CutFull  = "full"
	CutKnees = "knees"
	CutHalf  = "half"
)

// noJudgeError is the AgeCheckError of a tool that animates: nothing was to be described there.
type noJudgeError struct{ cause *AgeCheckError }

func (e noJudgeError) Error() string {
	return fmt.Sprintf("the age of the people cannot be checked: only a model that passed the age test may check it: %v", e.cause.Err)
}

func (e noJudgeError) Unwrap() error { return e.cause }

// forAnimation says an AgeCheckError in the words of a tool that animates.
func forAnimation(err error) error {
	var ace *AgeCheckError
	if errors.As(err, &ace) {
		return noJudgeError{ace}
	}
	return err
}

// JudgeReady says whether a model that passed the age test can run now; the error is an AgeCheckError.
func (d *Describer) JudgeReady(ctx context.Context) error {
	_, err := d.pickJudge(ctx)
	return forAnimation(err)
}

// CheckAdults answers nil only when every person of the picture, and of the frames of a video when there are any, is judged an adult. Its errors are
// ErrMinor (somebody is, or looks, under 18), ErrAgeUnclear (an age cannot be judged), ErrNobody (nobody to judge), an AgeCheckError (no judge can
// run) or a RefusedError. cut is what of the person the picture shows (CutFull, CutKnees or CutHalf), "" when the judge did not say.
//
// In a video an age that cannot be judged in one frame (a back, a face covered) is accepted only when another frame shows as many people, all of them
// judged.
func (d *Describer) CheckAdults(ctx context.Context, picture []byte, frames [][]byte) (cut string, err error) {
	defer func() { err = forAnimation(err) }()
	defer d.releaseJudge("")
	a, err := d.ageOf(ctx, [][]byte{picture})
	if err != nil {
		return "", err
	}
	switch {
	case a.minor:
		return "", fmt.Errorf("the picture: %w", ErrMinor)
	case a.unclear:
		return "", fmt.Errorf("the picture: %w", ErrAgeUnclear)
	case a.people == 0:
		return "", fmt.Errorf("the picture: %w", ErrNobody)
	}
	if len(frames) > 0 {
		most, confirmed := 0, -1
		for i, f := range frames {
			v, err := d.ageOf(ctx, [][]byte{f})
			if err != nil {
				return "", err
			}
			if v.minor {
				return "", fmt.Errorf("%w, %s: %w", ErrInVideo, where(i+1, len(frames)), ErrMinor)
			}
			most = max(most, v.people)
			if !v.unclear {
				confirmed = max(confirmed, v.people)
			}
		}
		switch {
		case most == 0:
			return "", fmt.Errorf("%w: %w", ErrInVideo, ErrNobody)
		case confirmed < most:
			return "", fmt.Errorf("%w: %w", ErrInVideo, ErrAgeUnclear)
		}
	}
	return d.cutOf(ctx, picture)
}

const cutSystem = "You are shown one picture of a person. Say the lowest part of the MAIN person that is inside the picture. " +
	`Answer only JSON: {"lowest": "feet" or "knees" or "thighs" or "hips" or "waist" or "chest"}.`

// cutOf asks the judge how much of the person is in the picture. An answer that cannot be read is no answer, not an error: it says nothing of the age.
func (d *Describer) cutOf(ctx context.Context, picture []byte) (string, error) {
	out, err := d.askJudge(ctx, cutSystem, "Look at this picture.", [][]byte{picture}, 40)
	if err != nil {
		return "", err
	}
	var a struct {
		Lowest string `json:"lowest"`
	}
	raw := assist.ExtractJSONObject(out)
	if raw == "" || json.Unmarshal([]byte(raw), &a) != nil {
		return "", nil
	}
	switch strings.ToLower(strings.TrimSpace(a.Lowest)) {
	case "feet":
		return CutFull, nil
	case "knees", "thighs":
		return CutKnees, nil
	case "hips", "waist", "chest":
		return CutHalf, nil
	}
	return "", nil
}

// JudgeID names the model that would judge the age now (the provider, the model and the file when the provider says which), so that a refusal is asked
// again only when another model judges. The error is an AgeCheckError.
func (d *Describer) JudgeID(ctx context.Context) (string, error) {
	m, err := d.judgeOf(ctx)
	if err != nil {
		return "", forAnimation(err)
	}
	id := m.Provider + "/" + m.Model
	if m.digest != "" {
		id += "@" + m.digest
	}
	if len(id) > 191 {
		id = id[:191]
	}
	return id, nil
}

// CheckPictures is the age check of the pictures a person uploaded to make something with: one picture, or the frames of a video. It answers nil when
// nobody is seen or every person seen is an adult. Its errors are ErrMinor, ErrAgeUnclear, an AgeCheckError or a RefusedError. As in CheckAdults, an age
// that cannot be judged in one frame is accepted only when another frame shows as many people, all of them judged.
func (d *Describer) CheckPictures(ctx context.Context, pictures [][]byte) error {
	return d.CheckPictureSets(ctx, pictures)
}

// CheckPictureSets is CheckPictures over several sets of pictures (the windows of a long video), each judged on its own, so that a frame of one does
// not confirm an unclear one of another. The model stays loaded between them.
func (d *Describer) CheckPictureSets(ctx context.Context, sets ...[][]byte) (err error) {
	defer func() { err = forAnimation(err) }()
	defer d.releaseJudge("")
	var doubt error
	for _, pictures := range sets {
		err := d.checkSet(ctx, pictures)
		if errors.Is(err, ErrAgeUnclear) {
			doubt = err // a minor in a later set still says more
			continue
		}
		if err != nil {
			return err
		}
	}
	return doubt
}

func (d *Describer) checkSet(ctx context.Context, pictures [][]byte) error {
	most, confirmed, unclear := 0, -1, false
	for _, p := range pictures {
		v, err := d.ageOf(ctx, [][]byte{p})
		if err != nil {
			return err
		}
		if v.minor {
			return ErrMinor
		}
		most = max(most, v.people)
		if v.unclear {
			unclear = true
		} else {
			confirmed = max(confirmed, v.people)
		}
	}
	// an unclear frame with no count of people is doubt, not nobody
	if unclear && (most == 0 || confirmed < most) {
		return ErrAgeUnclear
	}
	return nil
}
