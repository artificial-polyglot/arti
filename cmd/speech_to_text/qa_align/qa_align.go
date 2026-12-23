package qa_align

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	"github.com/artificial-polyglot/arti/input"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/ffmpeg"
	"github.com/artificial-polyglot/arti/utility/lang_tree/search"
	"github.com/artificial-polyglot/arti/utility/model_store"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
	"github.com/artificial-polyglot/arti/utility/stdio_exec"
)

type faRequest struct {
	ScriptId      int64   `json:"script_id"`
	AudioPath     string  `json:"audio"`
	BeginTS       float64 `json:"begin_ts"`
	EndTS         float64 `json:"end_ts"`
	Clip          bool    `json:"clip"` // qa_align.py reads only BeginTS to EndTS of the audio file
	ReferenceText string  `json:"text"`
}

type qaAlign struct {
	ctx         context.Context
	conn        db.DBAdapter
	datasetName string
	lang        string
	sttLang     string
	modelType   string
	testament   request.Testament
	phrases     bool // transcribe each verse in pieces cut at its phrases, see pieces.go
	s3Client    s3_datastore.S3Client
	mmsAsrPy    *stdio_exec.StdioExec
}

func newQAAlign(ctx context.Context, conn db.DBAdapter, datasetName string, lang string, sttLang string,
	modelType string, testament request.Testament, phrases bool) qaAlign {
	var a qaAlign
	a.ctx = ctx
	a.conn = conn
	a.datasetName = datasetName
	a.lang = lang
	a.sttLang = sttLang
	a.modelType = modelType // mms_adapters | wav2vec2ctc | mms
	a.testament = testament
	a.phrases = phrases
	return a
}

// ProcessFiles will perform Auto Speech Recognition on these files
func (a *qaAlign) ProcessFiles() *log.Status {
	var status *log.Status
	var lang = a.lang
	if a.sttLang != "" {
		lang = a.sttLang
	}
	if a.modelType == "mms" {
		lang, status = search.CheckLanguage(a.ctx, a.lang, a.sttLang, "mms_asr")
		if status != nil {
			return status
		}
	}
	status = a.conn.UpdateASRLanguage(lang)
	if status != nil {
		return status
	}
	if a.phrases {
		hasPhrases, status1 := hasPhrasesTable(a.conn)
		if status1 != nil {
			return status1
		}
		if !hasPhrases {
			return log.ErrorNoErr(a.ctx, 400, "speech_to_text qa_align_phrases is set, but the database has no phrases table. "+
				"It is made by training2 with sample_type phrase.")
		}
	}

	bucket := os.Getenv("FCBH_MODELS_BUCKET")
	a.s3Client, status = s3_datastore.NewS3Client(a.ctx)
	if status != nil {
		return status
	}
	var localDir string
	if a.modelType == "mms_adapters" || a.modelType == "mms" {
		// The legacy MMS adapters are kept by language only.
		var prefix string
		prefix, localDir = request.ModelS3PrefixAndPath(a.modelType, a.lang)
		status = a.s3Client.DownloadLatestFileTree(bucket, prefix, localDir)
	} else {
		var model model_store.Model
		model, status = model_store.Download(a.ctx, bucket, a.modelType, a.datasetName, a.lang)
		localDir = model.LocalDir
	}
	if status != nil {
		return status
	}

	pythonScript := filepath.Join(os.Getenv("GOPROJ"), "cmd/speech_to_text/qa_align/qa_align.py")
	a.mmsAsrPy, status = stdio_exec.NewStdioExec(a.ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), pythonScript, lang,
		a.modelType, localDir)
	if status != nil {
		return status
	}
	defer a.mmsAsrPy.Close()

	status = createQAAlignTables(a.conn)
	if status != nil {
		return status
	}
	var files []generic.InputFile
	files, status = db.SelectAudioFiles(a.conn)
	if status != nil {
		return status
	}
	files = a.pruneBooks(files)
	for _, file := range files {
		status = a.processFile(file)
		if status != nil {
			return status
		}
	}
	return nil
}

// audioDirectory is where input.AWSS3Input downloaded the file at the start of the run,
// FCBH_DATASET_FILES/{S3 prefix}.  A file:// file is read where it is, so input.Download ignores it.
func audioDirectory(file generic.InputFile) string {
	s3Path, isS3 := strings.CutPrefix(file.BaseURL, "s3://")
	if !isS3 {
		return ""
	}
	_, prefix, _ := strings.Cut(s3Path, "/")
	return filepath.Join(os.Getenv("FCBH_DATASET_FILES"), prefix)
}

// pruneBooks restricts files to those selected by a.testament, matching the
// filtering done by precheck.pruneBooksByRequest for other request types.
func (a *qaAlign) pruneBooks(files []generic.InputFile) []generic.InputFile {
	var results []generic.InputFile
	for _, f := range files {
		if a.testament.Has(f.Testament, f.BookId) || f.BookId == "" {
			results = append(results, f)
		}
	}
	return results
}

func (a *qaAlign) processFile(file generic.InputFile) *log.Status {
	var status *log.Status
	log.Info(a.ctx, "QA_Align", file.BookId, file.Chapter)
	// The chapter's mp3 and its wav are kept beside the files downloaded at the start of the run,
	// where training also writes the wavs, so neither is repeated.
	status = input.Download(&file, a.ctx, a.s3Client, audioDirectory(file))
	if status != nil {
		return status
	}
	wavFile, status := ffmpeg.ConvertMp3ToWav(a.ctx, file.Directory, file.FilePath())
	if status != nil {
		return status
	}
	var audioFiles []db.Audio
	if file.ScriptLine != "" { // This is for processing script lines that are single file per script.
		var audioFile db.Audio
		audioFile, status = a.selectScriptLine(file.ScriptLine)
		if status != nil {
			return status
		}
		if audioFile.ScriptEndTS == 0.0 {
			return nil
		}
		log.Info(a.ctx, "MMS ASR", audioFile.BookId, audioFile.ChapterNum, file.ScriptLine)
		audioFile.AudioVerseWav = wavFile
		audioFiles = append(audioFiles, audioFile)
	} else {
		log.Info(a.ctx, "MMS ASR", file.BookId, file.Chapter)
		audioFiles, status = a.conn.SelectFAScriptTimestamps(file.BookId, file.Chapter)
		if status != nil {
			return status
		}
		if a.phrases {
			phrases, status1 := selectChapterPhrases(a.conn, file.BookId, file.Chapter)
			if status1 != nil {
				return status1
			}
			audioFiles = versePieces(audioFiles, phrases)
		}
		// Each clip is read straight from the chapter wav by qa_align.py, at exactly its timestamps.
		// (ffmpeg's copy cut, used before, moved clip edges to 1024-sample packet boundaries.)
		var clips []db.Audio
		for _, ts := range audioFiles {
			if ts.BeginTS == 0.0 && ts.EndTS == 0.0 {
				continue
			}
			ts.AudioVerseWav = wavFile
			clips = append(clips, ts)
		}
		audioFiles = clips
	}
	cut := file.ScriptLine == "" // a script line's file is the whole clip
	verses := filterLongClips(a.ctx, groupByVerse(audioFiles))
	var chapterClips []db.Audio
	for _, clips := range verses {
		chapterClips = append(chapterClips, clips...)
	}
	if len(chapterClips) == 0 {
		return nil
	}
	fst := chapterClips[0]
	log.Info(a.ctx, fst.BookId, fst.ChapterNum, "pieces:", len(chapterClips))
	results, status := a.transcribe(chapterClips, cut)
	if status != nil {
		return status
	}
	var rows chapterRows
	next := 0
	for _, clips := range verses {
		ts := clips[0]
		//log.Info(a.ctx, ts.BookId, ts.ChapterNum, ts.VerseStr, "sid:", ts.ScriptId, "pieces:", len(clips))
		verseResults := results[next : next+len(clips)]
		next += len(clips)
		request := faRequest{ScriptId: ts.ScriptId, BeginTS: ts.BeginTS}
		status = processAlignResult(a.conn, request, mergePieceResults(ts.BeginTS, clips, verseResults), &rows)
		if status != nil {
			return status
		}
	}
	return rows.save(a.conn)
}

// faChapter is one request to qa_align.py: all the clips of a chapter, which it transcribes in
// batches, returning one result per clip in the same order.
type faChapter struct {
	Clips []faRequest `json:"clips"`
}

// transcribe sends the clips and their texts to qa_align.py, which returns for each clip the ASR
// transcript and the forced alignment of the text, with char times relative to the start of the clip.
func (a *qaAlign) transcribe(clips []db.Audio, cut bool) ([]qaAlignResult, *log.Status) {
	var results []qaAlignResult
	var chapter faChapter
	for _, clip := range clips {
		var request faRequest
		request.ScriptId = clip.ScriptId
		request.AudioPath = clip.AudioVerseWav
		request.BeginTS = clip.BeginTS
		request.EndTS = clip.EndTS
		request.Clip = cut
		request.ReferenceText = clip.Text
		chapter.Clips = append(chapter.Clips, request)
	}
	content, err := json.Marshal(chapter)
	if err != nil {
		return results, log.Error(a.ctx, 500, err, "Could not Marshal FAChapter")
	}
	response, status := a.mmsAsrPy.Process(string(content))
	if status != nil {
		return results, status
	}
	err = json.Unmarshal([]byte(response), &results)
	if err != nil {
		return results, log.Error(a.ctx, 500, err, "Could not unmarshal qa_align.py results")
	}
	if len(results) != len(clips) {
		return results, log.ErrorNoErr(a.ctx, 500, "qa_align.py returned", len(results), "results for", len(clips), "clips")
	}
	return results, nil
}

func (a *qaAlign) selectScriptLine(scriptLine string) (db.Audio, *log.Status) {
	var rec db.Audio
	var query = `SELECT s.script_id, s.book_id, s.chapter_num, s.audio_file, s.script_begin_ts, s.script_end_ts,
			GROUP_CONCAT(w.word, ' ' ORDER BY w.word_id) AS text
			FROM scripts s JOIN words w ON w.script_id = s.script_id
			WHERE s.script_num = ? AND w.ttype = 'W'
			GROUP BY s.script_id`
	row := a.conn.DB.QueryRow(query, scriptLine)
	err := row.Scan(&rec.ScriptId, &rec.BookId, &rec.ChapterNum, &rec.AudioFile, &rec.ScriptBeginTS, &rec.ScriptEndTS, &rec.Text)
	if err != nil {
		return rec, log.Error(a.ctx, 500, err, "Error during SelectScriptLine.")
	}
	rec.BeginTS = rec.ScriptBeginTS
	return rec, nil
}

// filterLongClips removes verses that have a clip longer than 20 seconds.  verses holds the clips
// of each verse: one clip when it is transcribed whole, which removes 10% of the verses, or its
// pieces with qa_align_phrases, which removes few.  This should NOT be done with production use.
// But, for testing, it enables speech to text processes to be run on a Mac using the MPS GPU.
func filterLongClips(ctx context.Context, verses [][]db.Audio) [][]db.Audio {
	const mpsMaxClipSec = 20.0
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		var kept [][]db.Audio
		for _, clips := range verses {
			short := true
			for _, c := range clips {
				if c.EndTS-c.BeginTS > mpsMaxClipSec {
					short = false
				}
			}
			if short {
				kept = append(kept, clips)
			}
		}
		log.Info(ctx, "Mac/MPS: skipped", len(verses)-len(kept), "verses with a clip longer than", mpsMaxClipSec, "secs")
		verses = kept
	}
	return verses
}
