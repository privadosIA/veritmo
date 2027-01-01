package videoedit

// reasons.go: why motion control cannot be used, or refuses a request, as a code a screen says in its own language. The sentence stays in English.

import (
	"fmt"

	"veritmo/internal/platform/agegate"
	"veritmo/internal/platform/reason"
)

// The codes of those reasons.
const (
	ReasonMemory            = "memory"
	ReasonMaxLength         = "max_length"
	ReasonMovementShort     = "movement_short"
	ReasonMovementUnknown   = "movement_unknown"
	ReasonMotionUnusable    = "motion_unusable"
	ReasonVideoShort        = "video_short"
	ReasonVideoUnreadable   = "video_unreadable"
	ReasonPictureUnreadable = "picture_unreadable"
	ReasonNoPeople          = "no_people"
	ReasonVision            = "vision_unavailable"
	ReasonNotInstalled      = "not_installed"
	ReasonNoCard            = "no_card"
	ReasonAgeModel          = "age_model"
	ReasonAgeUnconfirmed    = agegate.CodeUnconfirmed
	ReasonFileUnreadable    = agegate.CodeUnreadable
)

// ReasonCodes are all of them: the contract lists the same.
var ReasonCodes = []string{ReasonMemory, ReasonMaxLength, ReasonMovementShort, ReasonMovementUnknown, ReasonMotionUnusable, ReasonVideoShort,
	ReasonVideoUnreadable, ReasonPictureUnreadable, ReasonNoPeople, ReasonVision, ReasonNotInstalled, ReasonNoCard, ReasonAgeModel, ReasonAgeUnconfirmed, ReasonFileUnreadable}

// Values are the figures the sentence of a reason carries (needed_mb, max_seconds...).
type Values map[string]any

// Refusal is a reason with its code.
type Refusal struct {
	Code   string
	Values Values
	Err    error
}

func (r *Refusal) Error() string { return r.Err.Error() }

// Unwrap gives the sentence's own error.
func (r *Refusal) Unwrap() error { return r.Err }

// Refusef is a reason with its code and its sentence.
func Refusef(code string, values Values, format string, args ...any) error {
	return &Refusal{Code: code, Values: values, Err: fmt.Errorf(format, args...)}
}

// Reason is the code and the figures of the refusal.
func (r *Refusal) Reason() (string, map[string]any) { return r.Code, r.Values }

// ReasonOf is the code and the figures of a reason; empty when it has none. The outermost code of the error is the one.
func ReasonOf(err error) (string, Values) {
	code, values := reason.Of(err)
	return code, values
}
