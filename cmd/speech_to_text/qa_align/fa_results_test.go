package qa_align

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/artificial-polyglot/arti/db"
)

func countRows(t *testing.T, conn db.DBAdapter, table string) int {
	t.Helper()
	var count int
	err := conn.DB.QueryRow("SELECT count(*) FROM " + table).Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// TestChapterRowsSave checks that a chapter's rows reach all four tables, and that a table's rows
// are stored all together or not at all.
func TestChapterRowsSave(t *testing.T) {
	conn := db.NewDBAdapter(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	defer conn.Close()
	status := createQAAlignTables(conn)
	if status != nil {
		t.Fatal(status)
	}
	rows := chapterRows{
		chars:           [][]any{{1, 0, "a", 1.0, 1.1, 0.9}, {1, 1, "b", 1.1, 1.2, 0.8}},
		words:           [][]any{{1, "ab", 1.0, 1.2, 0.85}},
		scripts:         [][]any{{7, "ab", 1.0, 1.2, 0.85}},
		transcriptChars: [][]any{{7, 0, "a", 1.0, 1.1, 0.9}, {7, 1, "b", 1.1, 1.2, 0.8}},
	}
	status = rows.save(conn)
	if status != nil {
		t.Fatal(status)
	}
	want := map[string]int{"chars_qa_align": 2, "words_qa_align": 1, "scripts_qa_align": 1, "transcript_chars_qa_align": 2}
	for table, count := range want {
		if got := countRows(t, conn, table); got != count {
			t.Errorf("%s has %d rows, want %d", table, got, count)
		}
	}
	// The second row repeats a key, so the first must not be stored either.
	bad := chapterRows{chars: [][]any{{2, 0, "c", 2.0, 2.1, 0.9}, {1, 0, "a", 1.0, 1.1, 0.9}}}
	status = bad.save(conn)
	if status == nil {
		t.Fatal("a repeated key was stored without an error")
	}
	if got := countRows(t, conn, "chars_qa_align"); got != 2 {
		t.Errorf("chars_qa_align has %d rows after a failed save, want 2", got)
	}
}
