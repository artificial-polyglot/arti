package chapter_align

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	"github.com/artificial-polyglot/arti/input"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
)

func span(start, end float64) []alignChar {
	return []alignChar{{Char: "a", Start: start, End: start + 0.1, Score: math.Log(0.9)},
		{Char: "b", Start: end - 0.1, End: end, Score: math.Log(0.9)}}
}

func TestVerseTimes(t *testing.T) {
	verses := []verse{{scriptId: 1}, {scriptId: 2}, {scriptId: 3}}
	// verse 2 has no aligned char
	got, aligned := verseTimes(verses, [][]alignChar{span(1.0, 3.0), nil, span(4.0, 6.0)}, "f.mp3", 7.0)
	if !aligned {
		t.Fatal("expected aligned")
	}
	// Padding stops halfway to a neighbour, as in mms_align, so verse 1 gets none after it: verse 2
	// is a zero-length time at its end.
	pad := generic.AudioPadSec
	want := [][2]float64{{1.0 - pad, 3.0}, {3.0, 3.0 + pad}, {4.0 - pad, 6.0 + pad}}
	for i, w := range want {
		if math.Abs(got[i].BeginTS-w[0]) > 1e-9 || math.Abs(got[i].EndTS-w[1]) > 1e-9 {
			t.Errorf("verse %d: got %.2f-%.2f, want %.2f-%.2f", i+1, got[i].BeginTS, got[i].EndTS, w[0], w[1])
		}
	}
	if math.Abs(got[0].FAScore-0.9) > 1e-9 || got[2].PlayEndTS != 7.0 || got[0].AudioFile != "f.mp3" {
		t.Errorf("score %f, play end %f, file %q", got[0].FAScore, got[2].PlayEndTS, got[0].AudioFile)
	}
}

func TestVerseTimesNoAlignment(t *testing.T) {
	_, aligned := verseTimes([]verse{{scriptId: 1}}, [][]alignChar{nil}, "f.mp3", 7.0)
	if aligned {
		t.Error("expected not aligned")
	}
}

// TestChapterAlign aligns the audio files of CHAPTER_ALIGN_DB, a database copy, after downloading
// its audio files from R2, with the trained model of its dataset or CHAPTER_ALIGN_LANG (training2 model_base
// facebook/mms-1b), and writes the verse timestamps into it.  It needs R2 access for the model.
func TestChapterAlign(t *testing.T) {
	path := os.Getenv("CHAPTER_ALIGN_DB")
	lang := os.Getenv("CHAPTER_ALIGN_LANG")
	if path == "" || lang == "" {
		t.Skip("CHAPTER_ALIGN_DB and CHAPTER_ALIGN_LANG are not set")
	}
	ctx := context.Background()
	log.SetOutput("stderr")
	conn := db.NewDBAdapter(ctx, path)
	files, status := db.SelectAudioFiles(conn)
	if status != nil {
		t.Fatal(status)
	}
	if book := os.Getenv("CHAPTER_ALIGN_BOOK"); book != "" {
		var some []generic.InputFile
		for _, f := range files {
			if f.BookId == book {
				some = append(some, f)
			}
		}
		files = some
	}
	client, status := s3_datastore.NewS3Client(ctx)
	if status != nil {
		t.Fatal(status)
	}
	dir := t.TempDir()
	for i := range files {
		status = input.Download(&files[i], ctx, client, dir)
		if status != nil {
			t.Fatal(status)
		}
	}
	c := NewChapterAlign(ctx, conn, conn.Project, lang, "facebook/mms-1b")
	status = c.ProcessFiles(files)
	if status != nil {
		t.Fatal(status)
	}
}
