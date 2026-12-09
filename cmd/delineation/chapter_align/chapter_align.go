// Package chapter_align finds verse timestamps by forced alignment of a whole chapter's text to its
// audio with a trained model (training2's model_base), not the base MMS model and uroman that
// mms_align uses.  It is the timestamps option chapter_align, and it writes the verses' times to
// the scripts table as mms_align does, so qa_align and the reports use them unchanged.  It does no
// speech to text.
//
// The intended use is a language whose audio cannot be force-aligned with its own text, such as
// OBT audio, using the model of a related language.  See cmd/speech_to_text/obt_align/SPEC.md.
//
// Only verse times are written, not word or char times, so it does not prepare a dataset for
// training; the model it uses must already exist.
package chapter_align

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"

	"github.com/artificial-polyglot/arti/cmd/delineation/mms_align"
	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/fa"
	"github.com/artificial-polyglot/arti/utility/ffmpeg"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
	"github.com/artificial-polyglot/arti/utility/stdio_exec"
)

// The window the chapter's audio is cut into, and how much of each side of it overlaps its
// neighbour.  20 s also keeps each window inside what the Mac's MPS can run.
const (
	WindowSec = 20.0
	StrideSec = 2.0
)

// alignRequest is a line to chapter_align.py, and alignResult its answer.  Times are chapter times.
type alignRequest struct {
	Audio  string   `json:"audio"`
	Verses []string `json:"verses"`
	Window float64  `json:"window"`
	Stride float64  `json:"stride"`
}
type alignResult struct {
	Verses [][]alignChar `json:"verses"` // the aligned text chars of each verse
}
type alignChar struct {
	Char  string  `json:"char"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Score float64 `json:"score"` // mean log probability
}

// verse is a verse of the chapter, with its text as qa_align reads it.
type verse struct {
	scriptId int64
	text     string
	uroman   string
}

type ChapterAlign struct {
	ctx       context.Context
	conn      db.DBAdapter
	lang      string
	modelBase string
	tempDir   string
	py        *stdio_exec.StdioExec
}

func NewChapterAlign(ctx context.Context, conn db.DBAdapter, lang string, modelBase string) ChapterAlign {
	return ChapterAlign{ctx: ctx, conn: conn, lang: lang, modelBase: modelBase}
}

// ProcessFiles downloads the latest trained model, then aligns each chapter's audio file.
func (c *ChapterAlign) ProcessFiles(files []generic.InputFile) *log.Status {
	bucket := os.Getenv("FCBH_MODELS_BUCKET")
	prefix, localDir := request.ModelS3PrefixAndPath(c.modelBase, c.lang)
	client, status := s3_datastore.NewS3Client(c.ctx)
	if status != nil {
		return status
	}
	status = client.DownloadLatestFileTree(bucket, prefix, localDir)
	if status != nil {
		return status
	}
	if _, err := os.Stat(filepath.Join(localDir, "config.json")); err != nil {
		if matches, _ := filepath.Glob(filepath.Join(localDir, "adapter.*.safetensors")); len(matches) == 0 {
			return log.ErrorNoErr(c.ctx, 400, "timestamps chapter_align needs a trained", c.modelBase,
				"model for", c.lang, "and there is none in", prefix)
		}
	}
	var err error
	c.tempDir, err = os.MkdirTemp(os.Getenv(`FCBH_DATASET_TMP`), "chapter_align_")
	if err != nil {
		return log.Error(c.ctx, 500, err, `Error creating temp dir`)
	}
	defer os.RemoveAll(c.tempDir)
	pythonScript := filepath.Join(os.Getenv("GOPROJ"), "cmd/delineation/chapter_align/chapter_align.py")
	c.py, status = stdio_exec.NewStdioExec(c.ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), pythonScript, localDir)
	if status != nil {
		return status
	}
	defer c.py.Close()
	for _, file := range files {
		log.Info(c.ctx, "Chapter Align", file.BookId, file.Chapter)
		status = c.processFile(file)
		if status != nil {
			return status
		}
	}
	return nil
}

func (c *ChapterAlign) processFile(file generic.InputFile) *log.Status {
	if file.ScriptLine != "" {
		return log.ErrorNoErr(c.ctx, 400, "timestamps chapter_align needs chapter audio files; "+
			"this dataset has a file per script line")
	}
	verses, status := c.selectVerses(file.BookId, file.Chapter)
	if status != nil || len(verses) == 0 {
		return status
	}
	wavFile, status := ffmpeg.ConvertMp3ToWav(c.ctx, c.tempDir, file.FilePath())
	if status != nil {
		return status
	}
	req := alignRequest{Audio: wavFile, Window: WindowSec, Stride: StrideSec}
	for _, v := range verses {
		req.Verses = append(req.Verses, v.text)
	}
	content, err := json.Marshal(req)
	if err != nil {
		return log.Error(c.ctx, 500, err, "Could not marshal chapter_align request")
	}
	response, status := c.py.Process(string(content))
	if status != nil {
		return status
	}
	var result alignResult
	err = json.Unmarshal([]byte(response), &result)
	if err != nil {
		return log.Error(c.ctx, 500, err, "Could not unmarshal chapter_align.py result")
	}
	if len(result.Verses) != len(verses) {
		return log.ErrorNoErr(c.ctx, 500, "chapter_align.py returned", len(result.Verses), "verses for", len(verses))
	}
	duration, status := ffmpeg.GetAudioDuration(c.ctx, file.Directory, file.Filename)
	if status != nil {
		return status
	}
	audio, aligned := verseTimes(verses, result.Verses, file.Filename, duration)
	if !aligned {
		log.Warn(c.ctx, file.BookId, file.Chapter, "has no forced alignment; its verse timestamps are not changed")
		return nil
	}
	return c.conn.UpdateScriptFATimestamps(audio)
}

// verseTimes gives each verse the time of its speech, from its first aligned char to its last,
// padded as mms_align pads verses.  A verse with no aligned char (no text in the model's
// vocabulary) gets a zero-length time at the end of the verse before, as mms_align gives a word
// with no chars.  Its score is the geometric mean of its chars' probabilities.  aligned is false
// when no verse has an alignment.
func verseTimes(verses []verse, chars [][]alignChar, audioFile string, duration float64) ([]db.Audio, bool) {
	result := make([]db.Audio, len(verses))
	first := -1
	for i, vc := range chars {
		if len(vc) > 0 {
			first = i
			break
		}
	}
	if first < 0 {
		return result, false
	}
	prevEnd := chars[first][0].Start // before the first aligned verse: zero length at its start
	for i, v := range verses {
		a := db.Audio{ScriptId: v.scriptId, AudioFile: audioFile, Text: v.text, Uroman: v.uroman}
		if vc := chars[i]; len(vc) > 0 {
			a.BeginTS = vc[0].Start
			a.EndTS = vc[len(vc)-1].End
			scores := make([]float64, len(vc))
			for j, ch := range vc {
				scores[j] = math.Exp(ch.Score)
			}
			a.FAScore = fa.GeometricMean(scores)
		} else {
			a.BeginTS = prevEnd
			a.EndTS = prevEnd
		}
		prevEnd = a.EndTS
		result[i] = a
	}
	result = mms_align.PadVerses(result)
	last := len(result) - 1
	result[last].EndTS = min(result[last].EndTS, duration)
	result[last].PlayEndTS = duration
	return result, true
}

// selectVerses reads the chapter's verses and their text, made of their words as qa_align makes
// it.  A script with no words, such as a blank line, is left out, as in qa_align.
func (c *ChapterAlign) selectVerses(bookId string, chapter int) ([]verse, *log.Status) {
	var results []verse
	query := `SELECT s.script_id, GROUP_CONCAT(w.word, ' ' ORDER BY w.word_id), COALESCE(s.uroman, '')
		FROM scripts s JOIN words w ON w.script_id = s.script_id
		WHERE s.book_id = ? AND s.chapter_num = ? AND w.ttype = 'W'
		GROUP BY s.script_id
		ORDER BY s.script_id`
	rows, err := c.conn.DB.Query(query, bookId, chapter)
	if err != nil {
		return results, log.Error(c.ctx, 500, err, "Error selecting chapter_align verses")
	}
	defer rows.Close()
	for rows.Next() {
		var v verse
		err = rows.Scan(&v.scriptId, &v.text, &v.uroman)
		if err != nil {
			return results, log.Error(c.ctx, 500, err, "Error reading chapter_align verses")
		}
		results = append(results, v)
	}
	err = rows.Err()
	if err != nil {
		return results, log.Error(c.ctx, 500, err, "Error reading chapter_align verses")
	}
	return results, nil
}
