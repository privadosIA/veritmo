package music

import (
	"testing"

	"veritmo/internal/music/songmap"
)

// The words a videoclip is cut at are the ones a piece of the song heard: a piece whose words were only spread over the lyrics gives none,
// the newest piece with heard words gives its map, and another song's pieces are not looked at.
func TestSongTiming_OnlyHeardWordsOfAPieceOfTheSongCount(t *testing.T) {
	s := mmServer(t)
	old := newPiece(t, s, nil)
	if _, ok := s.mHandler.SongTiming("songs", "night_drive", 0); ok {
		t.Fatal("the words of a new piece are estimated: nobody heard them")
	}

	heard := func(id string, source string) {
		t.Helper()
		m, ok := s.mHandler.pieceMap(id)
		if !ok {
			t.Fatal("no map")
		}
		m.WordsEstimated, m.WordsSource = false, source
		if err := s.mHandler.savePieceMap(id, m); err != nil {
			t.Fatal(err)
		}
	}
	heard(old.ID, songmap.SourceHeard)
	got, ok := s.mHandler.SongTiming("songs", "night_drive", 0)
	if !ok || got.Piece != old.ID || got.Source != songmap.SourceHeard || len(got.Timing.Words) != 4 || len(got.Timing.Sections) != 2 {
		t.Fatalf("%+v %v", got, ok)
	}

	// a newer piece whose words are heard in the separated voice wins; an even newer one with estimated words does not
	newer := newPiece(t, s, nil)
	heard(newer.ID, songmap.SourceHeardVoice)
	newest := newPiece(t, s, nil)
	got, ok = s.mHandler.SongTiming("songs", "night_drive", 0)
	if !ok || got.Piece != newer.ID || got.Source != songmap.SourceHeardVoice {
		t.Fatalf("want the newest piece with heard words (%s, not %s): %+v", newer.ID, newest.ID, got)
	}

	// another version or another song has no such piece
	if _, ok := s.mHandler.SongTiming("songs", "night_drive", 1); ok {
		t.Error("version 2 has no piece")
	}
	if _, ok := s.mHandler.SongTiming("songs", "other", 0); ok {
		t.Error("another track has no piece")
	}
}
