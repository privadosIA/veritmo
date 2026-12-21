package shotprompt

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Writer puts the free text of a shot prompt in the JSON form: the assistant (assist.Assistant.ShotPrompt). It returns the text of the JSON object.
type Writer func(ctx context.Context, text string) (string, error)

// ErrUnreadable is the failure of free text: the assistant wrote something the reader does not accept, or was not able to write it. The server answers it
// with a 422 and the reason; nothing is created.
var ErrUnreadable = errors.New("shot prompt: the text could not be put in the form")

// ParseFree reads a shot prompt that may be free text. Text with the headings and timed lines the reader knows, and the JSON form, are read without a model
// (usedModel is false); a text with no sequence at all goes to write, and what it writes goes through Parse, the same validation. A text that has a sequence
// but a wrong one (a block that ends before it starts) is an error as it is: the model is not asked to rewrite what the person got wrong. The result of a
// model carries a warning, so the preview says that it is the assistant's reading and has to be checked.
func ParseFree(ctx context.Context, text string, write Writer) (p *Prompt, usedModel bool, err error) {
	p, err = Parse(text)
	if err == nil {
		return p, false, nil
	}
	if !errors.Is(err, ErrNoSequence) || strings.HasPrefix(strings.TrimSpace(text), "{") {
		return nil, false, err
	}
	if write == nil {
		return nil, false, fmt.Errorf("%w: %v, and no assistant is available to read it", ErrUnreadable, err)
	}
	reply, werr := write(ctx, text)
	if werr != nil {
		return nil, true, fmt.Errorf("%w: the assistant failed: %v", ErrUnreadable, werr)
	}
	p, err = Parse(reply)
	if err != nil {
		return nil, true, fmt.Errorf("%w: what the assistant wrote is not valid: %v", ErrUnreadable, err)
	}
	p.Warnings = append(p.Warnings, "the text had no sequence in the form the reader knows: the assistant read it, check the times and the lines before confirming")
	return p, true, nil
}
