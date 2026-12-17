package validation

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/artificial-polyglot/arti/db"
)

// A run that used an existing model on a new database never trained, so it has neither
// pruned_data nor pruned_silence: validation then treats every verse or phrase as not pruned.
func TestPrunedTablesAbsent(t *testing.T) {
	conn := db.NewDBAdapter(context.Background(), filepath.Join(t.TempDir(), "TEST.db"))
	defer conn.Close()
	for _, table := range []string{"pruned_data", "pruned_silence"} {
		if _, err := conn.DB.Exec(`DROP TABLE IF EXISTS ` + table); err != nil {
			t.Fatal(err)
		}
	}
	pruned, status := selectPrunedData(conn)
	if status != nil || len(pruned) != 0 {
		t.Fatal("SelectPrunedData with no pruning tables:", status, len(pruned))
	}
	phraseMode, status := usesPhrasePruning(conn)
	if status != nil || phraseMode {
		t.Fatal("UsesPhrasePruning with no pruning tables:", status, phraseMode)
	}

	// pruned_data alone, by phrase.  selectPhraseData runs only then, so phrases exists too.
	for _, ddl := range []string{
		`CREATE TABLE pruned_data (script_id INTEGER, phrase_id INTEGER, min_fa_score REAL)`,
		`CREATE TABLE phrases (phrase_id INTEGER, script_id INTEGER, first_word_seq INTEGER, last_word_seq INTEGER)`,
	} {
		if _, err := conn.DB.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	_, err := conn.DB.Exec(`INSERT INTO scripts (script_id, dataset_id, book_id, chapter_num, chapter_end, verse_str, verse_end,
		verse_num, audio_file, script_num, script_text) VALUES (7, 1, 'MAT', 1, 1, '1', '1', 1, 'MAT_1.mp3', '1', 'text')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.DB.Exec(`INSERT INTO pruned_data VALUES (7, 3, 0.2)`); err != nil {
		t.Fatal(err)
	}
	pruned, status = selectPrunedData(conn)
	if status != nil || len(pruned) != 1 || pruned[7].reason != faScore {
		t.Fatal("SelectPrunedData with pruned_data only:", status, pruned)
	}
	phrases, status := selectPhraseData(conn)
	if status != nil || len(phrases.pruned) != 1 || phrases.pruned[3] != faScore {
		t.Fatal("SelectPhraseData with pruned_data only:", status, phrases.pruned)
	}
}
