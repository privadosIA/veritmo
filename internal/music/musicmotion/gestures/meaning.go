package gestures

import (
	"context"

	"veritmo/internal/music/musicmotion/looks"
)

// Meaning is what a request for a movement becomes before the engine starts.
type Meaning struct {
	// EN is what the motion model is asked and You the same for the person to read and correct.
	EN  string `json:"en"`
	You string `json:"you"`
	// AsWritten says that the sentence goes to the model as the person wrote it, with nobody to translate it; Why says what happened when there was
	// somebody to ask.
	AsWritten bool   `json:"as_written,omitempty"`
	Why       string `json:"why,omitempty"`
	// There are movements of the house that do what is said, or use what is named: they are offered before the new ones.
	There []looks.Movement `json:"there,omitempty"`
	// Without are the things the sentence names that the new movement is made without.
	Without []string `json:"without,omitempty"`
}

// Mean works out a request: say is the person's sentence and corrected, when it is not empty, the text they changed what was understood to, in their
// own language: the model is asked the same in English, translated as it stands. ask is nil when there is no assistant.
func Mean(ctx context.Context, ask looks.Asker, say, corrected string) (Meaning, error) {
	say, corrected = oneLine(say), oneLine(corrected)
	var out Meaning
	out.There, out.Without = looks.Movements(say)
	switch {
	case corrected != "":
		out.You = corrected
		if ask == nil {
			break
		}
		en, err := inEnglish(ctx, ask, corrected)
		if err == nil {
			out.EN = en
			return out, nil
		}
		if ctx.Err() != nil {
			return Meaning{}, ctx.Err()
		}
		out.Why = err.Error()
	case ask != nil:
		u, err := Understand(ctx, ask, say)
		if err == nil {
			out.EN, out.You = u.EN, u.You
			if out.You == "" {
				out.You = u.EN
			}
			// the assistant knows things the look has not; the table is what is left when it names none
			if things := looks.ThingsOf(say, u.Things); len(things) > 0 {
				out.Without = things
			}
			return out, nil
		}
		if ctx.Err() != nil {
			return Meaning{}, ctx.Err()
		}
		out.Why = err.Error()
		out.You = say
	default:
		out.You = say
	}
	out.EN, out.AsWritten = out.You, true
	return out, nil
}
