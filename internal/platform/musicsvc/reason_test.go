package musicsvc

import (
	"context"
	"errors"
	"testing"

	"veritmo/internal/platform/reason"
)

// An engine that cannot be used says which it is and why, keeping its sentence.
func TestUnavailable_SaysTheEngineAndWhy(t *testing.T) {
	e := &Engine{Spec: Spec{Name: "heartmula", Sends: "the lyrics"}, External: External{Host: "http://example.invalid"}}
	_, err := e.Open(context.Background())
	code, values := reason.Of(err)
	var ue *UnavailableError
	if code != reason.EngineUnavailable || values["engine"] != "heartmula" || values["reason"] != ReasonNoConsent || !errors.As(err, &ue) || err.Error() != ue.Detail {
		t.Fatalf("%q %v: %v", code, values, err)
	}
}
