package workspace

// libraryparts.go: which songs of the library are a separated part of another (drums, bass, vocals…). It is read from the definitions of the projects
// when the library is asked, and not kept with the songs: a song indexed long ago says it too, and there is one place that knows it.

import "veritmo/internal/project/config"

// songPart is what a track is when it is a part of the song of another track of its project. separated: cut out of the song by demucs, so what made
// its sound is what made the song.
type songPart struct {
	of, stem  string
	separated bool
}

// songParts are the tracks that are parts of a song, keyed by {project, track}. Only the definitions that name a part are read.
type songParts map[[2]string]songPart

func (h *Handler) songParts() (songParts, error) {
	var rows []ProjectRow
	if err := h.projects.db.DB.Select("id, definition").Where("definition LIKE ?", "%part_of%").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := songParts{}
	for _, r := range rows {
		cfg, err := config.LoadBytes([]byte(r.Definition))
		if err != nil {
			continue // a definition that does not load has no songs in the library
		}
		for _, t := range cfg.Tracks {
			if t.IsPart() {
				out[[2]string{r.ID, t.ID}] = songPart{of: t.PartOf, stem: t.PartName(), separated: t.Task == config.TaskSeparate}
			}
		}
	}
	return out, nil
}

// FixPartGenerators gives the separated parts kept in the library the generator of their song: those indexed before said ace-step whatever had made
// it. Only those rows are written: no file is read and nothing is removed.
func (h *Handler) FixPartGenerators() error {
	parts, err := h.songParts()
	if err != nil {
		return err
	}
	db := h.songs.db.DB
	for key, part := range parts {
		if !part.separated {
			continue
		}
		var song, rows []SongRow
		if err := db.Where("project_id = ? AND track_id = ?", key[0], part.of).Order("variant").Limit(1).Find(&song).Error; err != nil {
			return err
		}
		if len(song) == 0 {
			continue // the song is not in the library: nothing says what made it
		}
		if err := db.Where("project_id = ? AND track_id = ? AND model <> ?", key[0], key[1], song[0].Model).Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			row.Model, row.Doc.V.Generator = song[0].Model, song[0].Model
			if err := db.Model(&SongRow{}).Where("song_key = ?", row.Key).Select("model", "doc").Updates(&row).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// mark says on a song what it is a part of, when it is one.
func (p songParts) mark(s *librarySong) {
	if part, ok := p[[2]string{s.Project, s.TrackID}]; ok {
		s.PartOf, s.Stem = part.of, part.stem
	}
}

// view is viewOfSong saying what the song is a part of.
func (p songParts) view(row SongRow) songView {
	v := viewOfSong(row)
	p.mark(&v.librarySong)
	return v
}

// pairs are the {project, track} of the parts, for a condition of the database.
func (p songParts) pairs() [][]any {
	out := make([][]any, 0, len(p))
	for k := range p {
		out = append(out, []any{k[0], k[1]})
	}
	return out
}
