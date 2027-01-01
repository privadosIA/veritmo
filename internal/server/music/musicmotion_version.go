package music

// musicmotion_version.go: a film made again from its plan in the other format, whole or an excerpt of it (add-vertical-films D4 and D5):
// POST /api/music-motion/pieces/{id}/version and GET .../excerpts. No model is asked and nothing is listened to again.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/music/musicmotion"
	"veritmo/internal/music/songmap"
	"veritmo/internal/server/api"
)

// The formats of a film.
const (
	FormatHorizontal = "horizontal"
	FormatVertical   = "vertical"
)

// Why a version of a film is refused, besides what says why an excerpt cannot be cut (musicmotion.CutError).
const (
	ReasonVersionFormat     = "version_format"
	ReasonVersionBounds     = "version_bounds"
	ReasonVersionSameFormat = "version_same_format"
	ReasonFilmNotPlanned    = "film_not_planned"
	ReasonFilmPlanning      = "film_planning"
)

// excerptSeconds is how long the excerpts proposed are when no length is asked.
const excerptSeconds = 30

// VersionRequest is the body of POST .../version.
type VersionRequest struct {
	Format string `json:"format"`
	// From and To, both or neither, make an excerpt: that part of the song, in seconds.
	From *float64 `json:"from,omitempty"`
	To   *float64 `json:"to,omitempty"`
}

// VersionOf is `version_of` in a piece: the film it was made from and, for an excerpt, the part of its song it is.
type VersionOf struct {
	ID   string   `json:"id"`
	From *float64 `json:"from,omitempty"`
	To   *float64 `json:"to,omitempty"`
}

// SongPart is `excerpt` in a piece: the part of a whole song its own song is, in the seconds of that song. A version of an excerpt, and a
// version of that one, keep it.
type SongPart struct {
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

// songPart is the excerpt a piece is, nil when it has the whole song. A piece cut before this was kept has it in its version_of.
func (info *pieceInfo) songPart() *SongPart {
	switch {
	case info.Excerpt != nil:
		part := *info.Excerpt
		return &part
	case info.VersionOf != nil && info.VersionOf.From != nil && info.VersionOf.To != nil:
		return &SongPart{From: *info.VersionOf.From, To: *info.VersionOf.To}
	}
	return nil
}

// within is the part from a second to another of the song of a piece, in the seconds of the whole song.
func (info *pieceInfo) within(from, to float64) *SongPart {
	base := 0.0
	if part := info.songPart(); part != nil {
		base = part.From
	}
	milli := func(t float64) float64 { return math.Round(t*1000) / 1000 }
	return &SongPart{From: milli(base + from), To: milli(base + to)}
}

// ExcerptsAnswer is what GET .../excerpts answers.
type ExcerptsAnswer struct {
	Excerpts []musicmotion.Proposed `json:"excerpts"`
	// WordsEstimated says the times of the words were not heard, so a cut may fall inside one.
	WordsEstimated bool `json:"words_estimated"`
}

func refuseVersion(w http.ResponseWriter, status int, code, reason string, values map[string]any, message string) {
	api.WriteJSON(w, status, api.APIError{Error: api.APIErrorBody{Code: code, Reason: reason, Values: values, Message: message}})
}

// estimatedWords says whether the words of a map were placed by the length of the text and not heard.
func estimatedWords(m songmap.Map) bool {
	return len(m.Words) > 0 && !slices.ContainsFunc(m.Words, func(w songmap.Word) bool { return w.Heard })
}

// GET /api/music-motion/pieces/{id}/excerpts
func (h *Handler) handleFilmExcerpts(w http.ResponseWriter, r *http.Request) {
	info, plan, ok := h.filmFromPath(w, r)
	if !ok {
		return
	}
	seconds := float64(excerptSeconds)
	if s := r.URL.Query().Get("seconds"); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || !(v >= musicmotion.ExcerptShortest && v <= musicmotion.ExcerptLongest) {
			refuseVersion(w, http.StatusUnprocessableEntity, api.CodeValidation, musicmotion.ReasonExcerptLength,
				map[string]any{"min": musicmotion.ExcerptShortest, "max": musicmotion.ExcerptLongest},
				fmt.Sprintf("an excerpt lasts from %g to %g seconds, not %q", musicmotion.ExcerptShortest, musicmotion.ExcerptLongest, s))
			return
		}
		seconds = v
	}
	m, ok := h.pieceMap(info.ID)
	if !ok {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its song map")
		return
	}
	api.WriteJSON(w, http.StatusOK, ExcerptsAnswer{Excerpts: musicmotion.Excerpts(plan, m, seconds), WordsEstimated: estimatedWords(m)})
}

// versionSize is the frame of a version of a piece: its own when the format is the same, else the large one of the other.
func versionSize(info *pieceInfo, format string) (width, height int) {
	switch vertical := info.Height > info.Width; {
	case vertical == (format == FormatVertical):
		return info.Width, info.Height
	case format == FormatVertical:
		return 1080, 1920
	case info.Height >= 1920:
		return 1920, 1080
	default:
		return 1280, 720
	}
}

// POST /api/music-motion/pieces/{id}/version
func (h *Handler) handleFilmVersion(w http.ResponseWriter, r *http.Request) {
	from, plan, ok := h.filmFromPath(w, r)
	if !ok {
		return
	}
	var req VersionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		api.WriteError(w, http.StatusBadRequest, api.CodeInvalid, fmt.Sprintf("invalid JSON body: %v", err))
		return
	}
	refuse := func(status int, code, reason string, values map[string]any, message string) {
		refuseVersion(w, status, code, reason, values, message)
	}
	excerpt := req.From != nil || req.To != nil
	switch {
	case req.Format != FormatVertical && req.Format != FormatHorizontal:
		refuse(http.StatusUnprocessableEntity, api.CodeValidation, ReasonVersionFormat, nil,
			fmt.Sprintf("format must be %q or %q, not %q", FormatVertical, FormatHorizontal, req.Format))
		return
	case excerpt && (req.From == nil || req.To == nil):
		refuse(http.StatusUnprocessableEntity, api.CodeValidation, ReasonVersionBounds, nil, "from and to go together: both for an excerpt, neither for the whole film")
		return
	case !excerpt && (from.Height > from.Width) == (req.Format == FormatVertical):
		refuse(http.StatusUnprocessableEntity, api.CodeValidation, ReasonVersionSameFormat, nil,
			fmt.Sprintf("the film is %s already: ask for the other format, or for an excerpt with from and to", req.Format))
		return
	}
	// a plan being written is not one to copy; a film being drawn is
	state, asked := h.filmStateOf(from.ID)
	drawing := asked && state.Step == musicmotion.FilmDraw
	if h.proposals.running(from.ID) && !drawing {
		refuse(http.StatusConflict, api.CodeConflict, ReasonFilmPlanning, nil, "the plan of the film is being written: wait for it")
		return
	}
	if byRuleOnly(plan) && !h.hasVideo(from) && !drawing {
		refuse(http.StatusConflict, api.CodeConflict, ReasonFilmNotPlanned, nil, "the film is not planned yet: ask for the film first (POST .../film)")
		return
	}
	if _, err := h.ws.MotionBrowserFor(); err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, api.CodeUnavailable, "there is no Chrome or Chromium to draw the film: "+err.Error())
		return
	}
	m, okMap := h.pieceMap(from.ID)
	design, okDesign := musicmotion.LoadDesignAt(h.place(from.ID))
	if !okMap || !okDesign {
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, "the piece has lost its song map or its design")
		return
	}
	song, ok := h.pieceSong(w, from)
	if !ok {
		return
	}

	info := *from
	info.ID, info.CreatedAt, info.FromFilm, info.VersionOf = newPieceID(), time.Now().UTC(), "", &VersionOf{ID: from.ID}
	info.Width, info.Height = versionSize(from, req.Format)
	info.State, info.RunID, info.Renders, info.Recorded, info.DrawnFrom = pieceDraft, "", 0, false, ""
	info.SizeBytes, info.SizeRunID = nil, ""
	info.Excerpt = from.songPart()
	var notes filmNotes
	start, end, out := 0.0, 0.0, 0.0
	if excerpt {
		var err error
		if start, end, err = musicmotion.ExcerptPlace(plan, m, *req.From, *req.To); err != nil {
			var cut *musicmotion.CutError
			if errors.As(err, &cut) {
				refuse(http.StatusUnprocessableEntity, api.CodeValidation, cut.Reason, cut.Values, cut.Message)
				return
			}
			api.Refuse(w, "%v", err)
			return
		}
		out = musicmotion.ExcerptOut(plan, m, end)
		if estimatedWords(m) {
			notes = append(notes, oneNote(FilmNoteExcerptEstimated, "the times of the words are estimated, not heard: listen to where the excerpt begins and ends", nil)...)
		}
		if math.Abs(start-*req.From) > 0.05 || math.Abs(end-*req.To) > 0.05 {
			notes = append(notes, oneNote(FilmNoteExcerptMoved, fmt.Sprintf("the excerpt is cut from %s to %s, where the song allows", clock(start), clock(end)),
				map[string]any{"from": start, "to": end, "asked_from": *req.From, "asked_to": *req.To})...)
		}
		plan, m = musicmotion.Excerpt(plan, m, start, end)
		info.VersionOf.From, info.VersionOf.To = &start, &end
		info.Excerpt = from.within(start, end)
		info.SongFile, info.CutSong, info.Lyrics = "song.wav", true, musicmotion.ExcerptLyrics(m)
	}

	dir := h.pieceDir(info.ID)
	fail := func(err error) {
		_ = os.RemoveAll(dir)
		api.WriteError(w, http.StatusInternalServerError, api.CodeInternal, err.Error())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
		return
	}
	target := filepath.Join(dir, info.SongFile)
	var err error
	if excerpt {
		err = h.cutSong(r.Context(), song, target, start, end, out)
	} else {
		err = copyFile(song, target)
	}
	if err != nil {
		fail(err)
		return
	}
	if excerpt {
		data, err := os.ReadFile(target)
		if err != nil {
			fail(err)
			return
		}
		sum := sha256.Sum256(data)
		m.AudioKey = hex.EncodeToString(sum[:])
	}
	script := musicmotion.LookScript(info.Look, plan, m)
	if err := script.Validate(h.mmCatalog(), m, design.Design); err != nil {
		fail(fmt.Errorf("the film cannot be made again: %w", err))
		return
	}
	docs := musicmotion.NewMemPlace()
	raw, err := songmap.Encode(m)
	if err == nil {
		err = docs.WriteDoc(musicmotion.DocSongMap, raw)
	}
	if err == nil {
		_, err = musicmotion.SetDesignAt(docs, design.Design)
	}
	if err == nil {
		err = musicmotion.SaveFilmPlan(docs, plan)
	}
	if err == nil {
		err = musicmotion.SaveScriptAt(docs, script)
	}
	if err == nil {
		err = h.pieces().create(&info, docs.Docs)
	}
	if err != nil {
		fail(err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), draftTimeout*time.Duration(len(plan.Scenes)+4))
	h.proposals.start(info.ID, cancel)
	now := time.Now().UTC()
	work := &filmWork{info: &info, plan: plan, song: m.Duration, share: 1}
	work.state = filmState{FilmStatus: FilmStatus{Step: musicmotion.FilmDraw, Notes: []string{}, StartedAt: now, StepStartedAt: &now}}
	for _, one := range notes { // each of these is a note of its own
		work.state.add(filmNotes{one})
	}
	work.state.Ahead = h.forecast(work, musicmotion.FilmDraw)
	api.WriteJSON(w, http.StatusAccepted, h.launchFilm(ctx, cancel, work))
}

// clock is a time of a song as a person reads it.
func clock(t float64) string {
	tenths := int(math.Round(t * 10))
	return fmt.Sprintf("%d:%04.1f", tenths/600, float64(tenths%600)/10)
}

// cutSong writes the part of a song from a second to another to a WAV, cut to the sample and with no lossy format on the way: it comes in
// over 10 ms and goes out over out seconds.
func (h *Handler) cutSong(ctx context.Context, src, dst string, from, to, out float64) error {
	if _, err := h.host.LookPath("ffmpeg"); err != nil {
		return errors.New("ffmpeg is needed to cut the song")
	}
	probe, err := h.host.Runner().Run(ctx, "ffprobe", []string{"-v", "error", "-select_streams", "a:0", "-show_entries", "stream=codec_name,sample_rate", "-of", "default=noprint_wrappers=1", src})
	if err != nil {
		return fmt.Errorf("cannot read the song: %s", api.LastLines(err.Error(), 3))
	}
	rate, codec := 0, "pcm_f32le" // what a lossy song decodes to
	for _, line := range strings.Fields(string(probe)) {
		switch key, value, _ := strings.Cut(line, "="); {
		case key == "sample_rate":
			rate, _ = strconv.Atoi(value)
		case key == "codec_name" && strings.HasPrefix(value, "pcm_"):
			codec = value
		}
	}
	if rate <= 0 {
		return errors.New("the song has no audio")
	}
	first, last := int(math.Round(from*float64(rate))), int(math.Round(to*float64(rate)))
	filter := fmt.Sprintf("atrim=start_sample=%d:end_sample=%d,asetpts=N/SR/TB,afade=t=in:st=0:d=%g,afade=t=out:st=%.6f:d=%g",
		first, last, musicmotion.ExcerptFadeIn, float64(last-first)/float64(rate)-out, out)
	if _, err := h.host.Runner().Run(ctx, "ffmpeg", []string{"-v", "error", "-y", "-i", src, "-vn", "-af", filter, "-c:a", codec, dst}); err != nil {
		return fmt.Errorf("the song could not be cut: %s", api.LastLines(err.Error(), 3))
	}
	return nil
}
