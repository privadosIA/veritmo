package clipproject

// lyrics.go: the lyrics drawn over the video of a song. Build writes them when it makes the project; Lyrics writes them again for a project that
// exists, with the same rules, without touching its scenes (so the clips already made stay as they are).

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"veritmo/internal/music/chop"
	"veritmo/internal/music/videoclip"
	"veritmo/internal/project/config"
)

// pieceLyricsMode is how a piece shows its words, and what to tell about it. choice is what the person chose for the piece (empty: not chosen), motion
// says the piece is a page of typography, and fallback is the mode of the video for the pieces that choose none.
func pieceLyricsMode(p chop.Piece, choice string, motion bool, fallback string) (mode string, warnings []string) {
	mode = choice
	if mode == "" && motion && len(p.Lines) > 0 {
		mode = videoclip.LyricsNone // the page already shows the lines: drawing them again would show them twice
	}
	if mode == "" && p.Outro {
		mode = videoclip.LyricsNone
	}
	if mode == "" {
		mode = fallback
		// the words of a line the model did not sing as written are guesses: their karaoke would light the wrong word
		if mode == videoclip.LyricsKaraoke && p.Doubtful {
			mode = videoclip.LyricsSubtitle
			warnings = append(warnings, fmt.Sprintf("piece %d has lines the model did not sing as written: its words are a subtitle, not a karaoke (set its lyrics to choose)", p.N))
		}
	}
	if mode == "" {
		mode = videoclip.LyricsNone
	}
	if mode == videoclip.LyricsKaraoke && hasEditedLine(p) {
		warnings = append(warnings, fmt.Sprintf("piece %d has lines corrected by hand: the words of those lines are lit at an even pace inside the line, not at the time they are sung", p.N))
	}
	return mode, warnings
}

// lyricsASS is the lyrics file of the pieces, "" when none shows text. A style with no size takes the one of the video's resolution.
func lyricsASS(pieces []videoclip.LyricsPiece, st videoclip.LyricsStyle, resolution string) string {
	if st.Width == 0 || st.Height == 0 {
		st.Width, st.Height = sizeOf(resolution)
	}
	if ass := videoclip.ASS(pieces, st); strings.Contains(ass, "Dialogue:") {
		return ass
	}
	return ""
}

// ErrChopChanged is what Lyrics refuses with when the pieces of the chop are not the ones of the project (the song was chopped again since the project was
// made): FromProject takes the pieces of the project itself.
var ErrChopChanged = errors.New("the song was chopped again since the project was made")

// LyricsInput is a project that exists and the lyrics it is to have.
type LyricsInput struct {
	// Config is the project's definition: its scenes say which pieces are pages of typography and its resolution sizes the text.
	Config config.Config
	// Manifest is the chop the project was made from. It is not used with FromProject.
	Manifest chop.Manifest
	// FromProject takes the pieces from the project's own scenes (each piece is where its scenes fall, one after another from the start of the song)
	// and spreads Words over them by their time, instead of asking the chop for its pieces: the chop may have been made again, or heard the words
	// after the project was made, and the project's pieces are the ones that have clips. Checked says Words were compared with what was heard.
	FromProject bool
	Words       []videoclip.Word
	Checked     bool
	// Lyrics is the mode of the pieces that choose none of their own (none when empty), and Pieces what each named piece shows.
	Lyrics string
	Pieces map[int]string
	Style  videoclip.LyricsStyle
}

// PieceLyrics is how a piece shows its words.
type PieceLyrics struct {
	N      int    `json:"n"`
	Lyrics string `json:"lyrics"`
}

// LyricsOutput is the lyrics file the project is to have.
type LyricsOutput struct {
	// ASS is the content of sources/LyricsFile; empty when no piece shows text (the project then has no subtitles block).
	ASS      string
	Pieces   []PieceLyrics
	Warnings []string
}

// piecesOfScenes are the pieces of a project made by Build, read from its scenes: the scenes p001, p001a, p001b... of a piece follow one another and
// the pieces follow one another from the start of the song, so each piece is where the lengths of the scenes put it. A scene that is not a piece's
// (one the person added) takes its time too. motion says which pieces are pages of typography.
func piecesOfScenes(cfg config.Config) (pieces []chop.Piece, motion map[int]bool, err error) {
	motion = map[int]bool{}
	index := map[int]int{}
	at := 0.0
	for _, sc := range cfg.Scenes {
		if sc.SilenceSeconds == nil || *sc.SilenceSeconds <= 0 {
			return nil, nil, fmt.Errorf("scene %s has no length, so the time of the pieces cannot be known", sc.ID)
		}
		end := at + *sc.SilenceSeconds
		if m := sceneIDPattern.FindStringSubmatch(sc.ID); m != nil {
			n, _ := strconv.Atoi(m[1])
			i, seen := index[n]
			if !seen {
				i = len(pieces)
				index[n] = i
				pieces = append(pieces, chop.Piece{N: n, Start: at})
			}
			pieces[i].End = end
			if sc.IsMotionGraphic() {
				motion[n] = true
			}
		}
		at = end
	}
	if len(pieces) == 0 {
		return nil, nil, fmt.Errorf("the project has no scenes of the pieces of a song")
	}
	for i := range pieces {
		pieces[i].Seconds = pieces[i].End - pieces[i].Start
	}
	return pieces, motion, nil
}

// Lyrics makes the lyrics of a project made by Build, by the rules Build uses: the same choice per piece, the same file. It reads the scenes to know
// which pieces are pages of typography and, with FromProject, where each piece is. Without it, it refuses a project whose scenes are not the pieces of
// the chop (the song was chopped again since).
func Lyrics(in LyricsInput) (LyricsOutput, error) {
	if !videoclip.ValidLyricsMode(in.Lyrics) {
		return LyricsOutput{}, fmt.Errorf("lyrics %q is not none, subtitle or karaoke", in.Lyrics)
	}
	var chopPieces []chop.Piece
	motion := map[int]bool{}
	if in.FromProject {
		var err error
		if chopPieces, motion, err = piecesOfScenes(in.Config); err != nil {
			return LyricsOutput{}, err
		}
		for i := range chopPieces {
			p := chopPieces[i]
			chopPieces[i] = chop.PieceOfWords(p.N, p.Start, p.End, in.Words, in.Checked, i == len(chopPieces)-1)
		}
	} else {
		if len(in.Manifest.Pieces) == 0 {
			return LyricsOutput{}, fmt.Errorf("the song has no pieces: chop it first")
		}
		chopPieces = in.Manifest.Pieces
	}
	byN := map[int]bool{}
	for _, p := range chopPieces {
		byN[p.N] = true
	}
	for n, mode := range in.Pieces {
		if !byN[n] {
			if in.FromProject {
				return LyricsOutput{}, fmt.Errorf("the project has no piece %d", n)
			}
			return LyricsOutput{}, fmt.Errorf("the chop has no piece %d", n)
		}
		if !videoclip.ValidLyricsMode(mode) {
			return LyricsOutput{}, fmt.Errorf("piece %d: lyrics %q is not none, subtitle or karaoke", n, mode)
		}
	}
	if !in.FromProject {
		// the project's pieces are the ones of the chop: every scene of a piece belongs to one that exists, and every piece has a scene
		has := map[int]bool{}
		for _, sc := range in.Config.Scenes {
			m := sceneIDPattern.FindStringSubmatch(sc.ID)
			if m == nil {
				continue // a scene the person added: not a piece
			}
			n, _ := strconv.Atoi(m[1])
			if !byN[n] {
				return LyricsOutput{}, fmt.Errorf("scene %s is of piece %d and the chop has no such piece: %w", sc.ID, n, ErrChopChanged)
			}
			has[n] = true
			if sc.IsMotionGraphic() {
				motion[n] = true
			}
		}
		for _, p := range chopPieces {
			if !has[p.N] {
				return LyricsOutput{}, fmt.Errorf("piece %d of the chop has no scene in the project: %w", p.N, ErrChopChanged)
			}
		}
	}
	var out LyricsOutput
	var pieces []videoclip.LyricsPiece
	for _, p := range chopPieces {
		mode, warnings := pieceLyricsMode(p, in.Pieces[p.N], motion[p.N], in.Lyrics)
		out.Warnings = append(out.Warnings, warnings...)
		out.Pieces = append(out.Pieces, PieceLyrics{N: p.N, Lyrics: mode})
		pieces = append(pieces, videoclip.LyricsPiece{Mode: mode, Start: p.Start, End: p.End, Words: p.Words})
	}
	out.ASS = lyricsASS(pieces, in.Style, in.Config.Defaults.Resolution)
	return out, nil
}
