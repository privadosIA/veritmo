package videoedit

// notes.go: what a result says about how it was made, as a sentence in English and as a code with its figures for a screen to say in its language.

import "fmt"

// The codes of the notes of a result.
const (
	NoteExtendShortClip     = "extend_short_clip"
	NoteExtendedTimes       = "extended_times"
	NoteQualityFallback     = "quality_fallback"
	NoteInterpolationFilter = "interpolation_filter"
	NoteInterpolationFailed = "interpolation_failed"
	NoteCentredNoVision     = "centred_no_vision"
	NoteCentredNoPerson     = "centred_no_person"
	NoteNoPersonInVideo     = "no_person_in_video"
	NoteNoPersonInFrames    = "no_person_in_frames"
	NoteFramingUnread       = "framing_unread"
	NoteJoinShortened       = "join_shortened"
	NoteTurnsBack           = "turns_back"
	NoteBodyUnmeasured      = "body_unmeasured"
	NoteBodyFromPicture     = "body_from_picture"
	NoteTravel              = "movement_travels"
	NoteFarShortened        = "far_shortened"
	NoteLeavesPicture       = "leaves_picture"
	NoteFigureSmaller       = "figure_smaller"
	NoteFigureMoved         = "figure_moved"
	NoteMovementSlowed      = "movement_slowed"
	NoteKeptMovementUsed    = "kept_movement_used"
	NoteMotionUsed          = "motion_used"
	NoteVideoMotionUsed     = "video_motion_used"
	NoteSourcePeopleShorter = "source_people_shortened"
	NoteSourcePeopleInClip  = "source_people_in_clip"
	NoteSmallModel          = "small_model"
	NoteJoinedPieces        = "joined_pieces"
)

// NoteCodes are all of them: the contract lists the same.
var NoteCodes = []string{NoteExtendShortClip, NoteExtendedTimes, NoteQualityFallback, NoteInterpolationFilter, NoteInterpolationFailed,
	NoteCentredNoVision, NoteCentredNoPerson, NoteNoPersonInVideo, NoteNoPersonInFrames, NoteFramingUnread, NoteJoinShortened, NoteTurnsBack,
	NoteBodyUnmeasured, NoteBodyFromPicture, NoteTravel, NoteFarShortened, NoteLeavesPicture, NoteFigureSmaller, NoteFigureMoved,
	NoteMovementSlowed, NoteKeptMovementUsed, NoteMotionUsed, NoteVideoMotionUsed, NoteSourcePeopleShorter, NoteSourcePeopleInClip, NoteSmallModel,
	NoteJoinedPieces}

// NoteCode is a note for a screen to say.
type NoteCode struct {
	Code   string `json:"code"`
	Values Values `json:"values,omitempty"`
}

// addNote keeps a note with its code, and gives its sentence. Notes and NoteCodes have the same order and length.
func (r *Result) addNote(code string, values Values, format string, args ...any) string {
	text := fmt.Sprintf(format, args...)
	r.Notes = append(r.Notes, text)
	r.NoteCodes = append(r.NoteCodes, NoteCode{Code: code, Values: values})
	return text
}
