package music

import (
	"testing"

	"veritmo/internal/platform/store"
)

func TestPiecesStateMigration_FillsTheColumnsOfThePiecesThereAreAndRunsTwice(t *testing.T) {
	reg := store.NewRegistry()
	RegisterStore(reg, t.TempDir())
	st, err := store.OpenMemory(reg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(); err != nil {
		t.Fatal(err)
	}
	if missing, err := st.CheckSchema(); err != nil || len(missing) > 0 {
		t.Fatalf("the models have what the migrations do not create: %v %v", missing, err)
	}
	// the database of before: the migration is undone, and two pieces are there, one with a run and one without
	if err := st.Rollback("202612131000_mm_pieces_state"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"api-mm-a", "api-mm-b"} {
		run := ""
		if id == "api-mm-b" {
			run = "run-1"
		}
		if err := st.DB.Exec("INSERT INTO mm_pieces (id, title, run_id, doc) VALUES (?, ?, ?, '{}')", id, "Night Drive "+id, run).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ { // twice: the second changes nothing
		if err := st.Migrate(); err != nil {
			t.Fatal(err)
		}
		var rows []pieceRow
		if err := st.DB.Order("id").Find(&rows).Error; err != nil || len(rows) != 2 {
			t.Fatalf("%v %d", err, len(rows))
		}
		if rows[0].SongTitle != "Night Drive api-mm-a" || rows[0].State != pieceDraft || rows[1].SongTitle != "Night Drive api-mm-b" || rows[1].State != "" {
			t.Fatalf("pass %d: %+v %+v", i, rows[0], rows[1])
		}
	}
	// (the undo of a column on SQLite makes the table again, which loses its other indexes: only what this migration adds is looked at)
	if !st.DB.Migrator().HasIndex(&pieceRow{}, "idx_mm_pieces_state") || !st.DB.Migrator().HasColumn(&pieceRow{}, "song_title") {
		t.Fatal("the migration did not leave the state indexed and the song's title as a column")
	}
}
