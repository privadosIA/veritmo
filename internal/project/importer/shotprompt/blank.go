package shotprompt

// blank.go: a shot prompt whose subject is left for the person to fill in (openspec change shot-prompt-from-video: the video was described without the person).

// The text of a blank subject, per language.
const (
	BlankSubjectES = "[rellénalo tú]"
	BlankSubjectEN = "[fill this in]"
)

// isBlankSubject says the subject is the blank left to fill in, as written or with the brackets taken off.
func isBlankSubject(s string) bool {
	f := fold(s)
	return f != "" && (f == fold(BlankSubjectES) || f == fold(BlankSubjectEN))
}
