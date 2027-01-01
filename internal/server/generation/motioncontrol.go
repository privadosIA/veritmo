package generation

// motioncontrol.go: what a request of motion control is planned with before anything is made: where the movement comes from and how long it is, the
// card that makes it, whether its memory is free, and how long it should take.

import (
	"context"
	"errors"
	"net/http"

	"veritmo/internal/music/musicmotion/gestures"
	"veritmo/internal/video/motionlib"
	"veritmo/internal/video/videoedit"
)

// movementName is the file of the sources a kept movement is copied to: the project keeps its own.
const movementName = "movement.json"

// motionPlan is what was decided for a request.
type motionPlan struct {
	gpu               string
	seconds, expected int
	movement          []byte
}

// keptMovement is the movement of that id as the file the program exports.
func (h *Handler) keptMovement(id string) ([]byte, bool, error) {
	m, ok := gestures.NewStore(h.ws.Store()).Get(id)
	if !ok {
		return nil, false, nil
	}
	raw, err := gestures.Export(m)
	return raw, true, err
}

// planMotion plans a request; videoSeconds is the length of the video when there is one. The status of an error is the one to answer with.
func (h *Handler) planMotion(ctx context.Context, req videoEditRequest, settings map[string]any, videoSeconds float64, image *upload) (motionPlan, int, error) {
	var plan motionPlan
	cat := h.host.VideoEdit()
	start := videoedit.Float(settings, "start")
	first := int(start*videoedit.MotionFPS + .5)
	var filled int
	switch {
	case req.Gesture != "":
		raw, found, err := h.keptMovement(req.Gesture)
		if err != nil {
			return plan, http.StatusInternalServerError, err
		}
		if !found {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonMovementUnknown, nil, "the movement %q is not one of the kept ones", req.Gesture)
		}
		poses, err := videoedit.KeptPoses(raw)
		if err != nil {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonMotionUnusable, nil, "%w", err)
		}
		plan.movement, filled = raw, videoedit.SecondsFilled(len(poses)-first)
		if filled == 0 {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonMovementShort, videoedit.Values{"fills_seconds": 0, "start_seconds": start, "min_seconds": videoedit.MinMotionSeconds},
				"the movement lasts %.1f s from %g s on: motion control needs %d", float64(max(len(poses)-first, 0))/videoedit.MotionFPS, start, videoedit.MinMotionSeconds)
		}
	case req.Motion != "":
		m, err := h.libraryStore().Ready(req.Motion)
		if errors.Is(err, motionlib.ErrNotFound) {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonMovementUnknown, nil, "motion %q does not exist", req.Motion)
		}
		if err != nil {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonMotionUnusable, nil, "motion %s cannot be used: %w", req.Motion, err)
		}
		filled = videoedit.SecondsOfFrames(m.Frames - first)
		if filled == 0 {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonMovementShort, videoedit.Values{"fills_seconds": 0, "start_seconds": start, "min_seconds": videoedit.MinMotionSeconds},
				"motion %s cannot be used: it lasts %.1f s: a window of %.1f s from %g s on does not fit", req.Motion, m.Duration, videoedit.MotionSeconds, start)
		}
	default:
		filled = videoedit.MaxMotionSeconds
		if videoSeconds > 0 {
			filled = videoedit.SecondsOfFrames(int((videoSeconds-start)*videoedit.MotionFPS + .5))
		}
		if filled == 0 {
			return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonVideoShort, videoedit.Values{"fills_seconds": 0, "start_seconds": start, "min_seconds": videoedit.MinMotionSeconds},
				"the video lasts %.1f s: motion control needs %.1f s from %g s on", videoSeconds, videoedit.MotionSeconds, start)
		}
	}

	cards, err := cat.Cards()
	if err != nil {
		return plan, http.StatusServiceUnavailable, videoedit.Refusef(videoedit.ReasonNoCard, nil, "%w", err)
	}
	asked := videoedit.Int(settings, "seconds")
	biggest := videoedit.BiggestCard(cards).TotalMB
	most := videoedit.MotionLimit(biggest)
	switch {
	case asked > most:
		return plan, http.StatusUnprocessableEntity, noCardMakes(asked, most)
	case asked > filled:
		code := videoedit.ReasonMovementShort
		if req.Gesture == "" && req.Motion == "" {
			code = videoedit.ReasonVideoShort
		}
		return plan, http.StatusUnprocessableEntity, videoedit.Refusef(code, videoedit.Values{"fills_seconds": filled, "start_seconds": start, "asked_seconds": asked},
			"the movement fills %d s from %g s on, not %d", filled, start, asked)
	}
	plan.seconds = asked
	if plan.seconds == 0 {
		_, window := videoedit.MotionModelFor(biggest)
		plan.seconds = min(filled, window) // a joined clip takes several runs: it is asked for
	}

	card, err := motionChoice(cards, h.ws.BusyCards(), plan.seconds)
	if err != nil {
		return plan, http.StatusUnprocessableEntity, err
	}
	engine, _ := videoedit.MotionModelFor(card.TotalMB)
	if len(cards) > 1 {
		plan.gpu = card.Index
	}
	w, height, err := cat.PictureShape(ctx, image.path)
	if err != nil {
		return plan, http.StatusUnprocessableEntity, videoedit.Refusef(videoedit.ReasonPictureUnreadable, nil, "%w", err)
	}
	plan.expected, _ = h.ws.MotionForecast(card, engine, plan.seconds, w, height)
	return plan, 0, nil
}

// --- which card, or why none -------------------------------------------------------------------------

// neededFreeMB is the free video memory a clip of that length needs on a card now; 0 with the small model, whose need is not measured.
func neededFreeMB(c videoedit.Card, seconds int) int {
	if engine, _ := videoedit.MotionModelFor(c.TotalMB); engine != videoedit.EngineVace14B {
		return 0
	}
	return videoedit.NeededFreeMB(videoedit.PieceSeconds(videoedit.MotionPieces(c.TotalMB, seconds)))
}

// cardRefusal is why a card that makes clips of that length cannot make one now: its free memory; nil when it can.
func cardRefusal(c videoedit.Card, seconds int) error {
	if c.FreeMB >= neededFreeMB(c, seconds) {
		return nil
	}
	piece := videoedit.PieceSeconds(videoedit.MotionPieces(c.TotalMB, seconds))
	err := videoedit.NoRoom(c, piece)
	if _, short := videoedit.MemoryBudget(c.FreeMB, videoedit.MinMotionSeconds); short && piece > videoedit.MinMotionSeconds {
		code, values := videoedit.ReasonOf(err)
		values["fits_seconds"] = videoedit.MinMotionSeconds
		err = videoedit.Refusef(code, values, "%w (a clip of %d s does: send `seconds`)", err, videoedit.MinMotionSeconds)
	}
	return err
}

// motionChoice is the card a run of that length would take now, or why it cannot be made. Of the cards that make that length, the free one with most
// memory free; when none of the free ones has room and one is held by a run, the biggest of those, and the run waits its turn. The request and the
// options both ask here, so they never say different things.
func motionChoice(cards []videoedit.Card, busy map[string]bool, seconds int) (videoedit.Card, error) {
	taken := func(c videoedit.Card) bool { return busy[c.Index] || busy[""] }
	var ready, queued, full *videoedit.Card
	for i := range cards {
		c := &cards[i]
		switch {
		case videoedit.MotionLimit(c.TotalMB) < seconds:
		case taken(*c):
			if queued == nil || c.TotalMB > queued.TotalMB {
				queued = c
			}
		case cardRefusal(*c, seconds) == nil:
			if ready == nil || c.FreeMB > ready.FreeMB {
				ready = c
			}
		case full == nil || c.FreeMB > full.FreeMB:
			full = c
		}
	}
	switch {
	case ready != nil:
		return *ready, nil
	case queued != nil:
		return *queued, nil
	case full != nil:
		return videoedit.Card{}, cardRefusal(*full, seconds)
	}
	return videoedit.Card{}, noCardMakes(seconds, videoedit.MotionLimit(videoedit.BiggestCard(cards).TotalMB))
}

func noCardMakes(seconds, most int) error {
	return videoedit.Refusef(videoedit.ReasonMaxLength, videoedit.Values{"max_seconds": most}, "no card of this machine makes clips of %d s: up to %d s", seconds, most)
}

// --- what the options say of it ----------------------------------------------------------------------

type motionLengthView struct {
	Seconds int `json:"seconds"`
	// ExpectedSeconds is how long a clip of a landscape or portrait picture should take.
	ExpectedSeconds int `json:"expected_seconds"`
	// NeededMB is the free video memory the length needs on this card (absent with the small model, not measured).
	NeededMB int `json:"needed_mb,omitempty"`
	// Reason is why this card cannot make the length now, the sentence of the 422; absent when it can, or when it is held by a run and another waits.
	Reason string `json:"reason,omitempty"`
	// ReasonCode is the code of Reason, for a screen to say it in its language.
	ReasonCode string `json:"reason_code,omitempty"`
	// Chosen says that a run of this length would take this card now, when there are several.
	Chosen bool `json:"chosen,omitempty"`
}

type motionCardView struct {
	GPU    string `json:"gpu"`
	Card   string `json:"card"`
	Engine string `json:"engine"`
	// FreeMB is the video memory the card has free now.
	FreeMB int `json:"free_mb"`
	// Worse says that the card only takes the small model, which comes out worse.
	Worse   bool               `json:"worse,omitempty"`
	Lengths []motionLengthView `json:"lengths"`
	// MeasuredRuns is how many runs of the tool on this card the forecast comes from (0: from the reference card).
	MeasuredRuns int `json:"measured_runs"`
}

type motionSourceView struct {
	Available  bool   `json:"available"`
	Reason     string `json:"reason,omitempty"`
	ReasonCode string `json:"reason_code,omitempty"`
}

// motionCards is what each card makes with motion control and how long it should take.
func (h *Handler) motionCards() []motionCardView {
	cards, err := h.host.VideoEdit().Cards()
	if err != nil {
		return nil
	}
	out := []motionCardView{}
	busy := h.ws.BusyCards()
	for _, c := range cards {
		engine, _ := videoedit.MotionModelFor(c.TotalMB)
		most := videoedit.MotionLimit(c.TotalMB)
		if engine == "" {
			continue
		}
		v := motionCardView{GPU: c.Index, Card: c.Name, Engine: engine, FreeMB: c.FreeMB, Worse: engine == videoedit.EngineVace13, Lengths: []motionLengthView{}}
		for s := videoedit.MinMotionSeconds; s <= most; s++ {
			expected, runs := h.ws.MotionForecast(c, engine, s, 832, 480)
			l := motionLengthView{Seconds: s, ExpectedSeconds: expected, NeededMB: neededFreeMB(c, s)}
			if !busy[c.Index] && !busy[""] {
				if err := cardRefusal(c, s); err != nil {
					l.Reason = err.Error()
					l.ReasonCode, _ = videoedit.ReasonOf(err)
				}
			}
			if chosen, err := motionChoice(cards, busy, s); err == nil && len(cards) > 1 {
				l.Chosen = chosen.Index == c.Index
			}
			v.Lengths, v.MeasuredRuns = append(v.Lengths, l), runs
		}
		out = append(out, v)
	}
	return out
}

// motionSources says which of the three sources of a movement can be used now: only a video needs the vision service.
func (h *Handler) motionSources() map[string]motionSourceView {
	ok, why := h.host.VideoEdit().NeedsVision()
	video := motionSourceView{Available: ok}
	if !ok {
		video.Reason, video.ReasonCode = why, videoedit.ReasonVision
	}
	return map[string]motionSourceView{"video": video, "motion": {Available: true}, "gesture": {Available: true}}
}
