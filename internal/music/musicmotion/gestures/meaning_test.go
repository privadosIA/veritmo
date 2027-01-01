package gestures

import (
	"context"
	"errors"
	"strings"
	"testing"

	"veritmo/internal/music/musicmotion/looks"
)

type broken struct{}

func (broken) Ask(context.Context, string, string, int) (string, error) {
	return "", errors.New("nobody there")
}

func TestMean(t *testing.T) {
	ask := func() *replies {
		return &replies{`{"en":"a person plays an imaginary guitar","you":"una persona toca una guitarra imaginaria","things":["guitarra imaginaria"]}`}
	}
	got, err := Mean(t.Context(), ask(), "toca una guitarra imaginaria", "")
	if err != nil || got.EN != "a person plays an imaginary guitar" || got.AsWritten || strings.Join(got.Without, ",") != "guitarra imaginaria" ||
		len(got.There) != 1 || got.There[0].Name != "guitar-standing" {
		t.Errorf("%+v %v", got, err)
	}
	// a correction in the person's language is translated as it stands, and both are given back
	asked := &replies{`{"language": "Spanish", "en": "a person waves with both arms, very slowly"}`}
	got, err = Mean(t.Context(), asked, "toca una guitarra", "una persona saluda con los dos brazos,\nmuy despacio")
	if err != nil || got.EN != "a person waves with both arms, very slowly" || got.You != "una persona saluda con los dos brazos, muy despacio" || got.AsWritten {
		t.Errorf("corrected: %+v %v", got, err)
	}
	// one in English is not touched, whatever the assistant sends back with it
	got, err = Mean(t.Context(), &replies{`{"language": "English", "en": "A person waves both of their arms."}`}, "toca una guitarra", "a person waves\nboth arms")
	if err != nil || got.EN != "a person waves both arms" || got.You != got.EN || got.AsWritten {
		t.Errorf("corrected in English: %+v %v", got, err)
	}
	// a small model that gives the text back is asked for the translation alone
	got, err = Mean(t.Context(), &replies{`{"language": "Spanish", "en": "salta con un pie"}`, "<think>mm</think>\"a person hops on one foot\""}, "toca una guitarra", "salta con un pie")
	if err != nil || got.EN != "a person hops on one foot" || got.You != "salta con un pie" || got.AsWritten {
		t.Errorf("given back: %+v %v", got, err)
	}
	for name, nobody := range map[string]looks.Asker{"with no assistant": nil, "with one that does not answer": broken{}, "with one that answers no JSON": &replies{"sure!", "of course"}} {
		got, err = Mean(t.Context(), nobody, "toca una guitarra", "salta con un pie")
		if err != nil || got.EN != "salta con un pie" || got.You != got.EN || !got.AsWritten || (got.Why == "") != (nobody == nil) {
			t.Errorf("corrected, %s: %+v %v", name, got, err)
		}
	}
	got, err = Mean(t.Context(), nil, "que salude", "")
	if err != nil || got.EN != "que salude" || !got.AsWritten || got.Why != "" || len(got.There) != 1 {
		t.Errorf("with no assistant: %+v %v", got, err)
	}
	got, err = Mean(t.Context(), broken{}, "se sienta en la silla", "")
	if err != nil || !got.AsWritten || got.Why == "" || strings.Join(got.Without, ",") != "silla" {
		t.Errorf("with one that does not answer: %+v %v", got, err)
	}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	if _, err := Mean(stopped, broken{}, "que salude", ""); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
}
