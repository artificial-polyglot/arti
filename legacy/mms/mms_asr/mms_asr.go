package mms_asr

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/ffmpeg"
	"github.com/artificial-polyglot/arti/utility/lang_tree/search"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
	"github.com/artificial-polyglot/arti/utility/stdio_exec"
	"github.com/artificial-polyglot/arti/utility/uroman"
)

type MMSASR struct {
	ctx         context.Context
	conn        db.DBAdapter
	lang        string
	sttLang     string
	adapter     bool
	decoderType request.STTDecoder
	dbPath      string
	mmsAsrPy    *stdio_exec.StdioExec
	uroman      *stdio_exec.StdioExec
}

func NewMMSASR(ctx context.Context, conn db.DBAdapter, lang string, sttLang string, adapter bool,
	decoderType request.STTDecoder, dbPath string) MMSASR {
	var a MMSASR
	a.ctx = ctx
	a.conn = conn
	a.lang = lang
	a.sttLang = sttLang
	a.adapter = adapter
	a.decoderType = decoderType
	a.dbPath = dbPath
	return a
}

// ProcessFiles will perform Auto Speech Recognition on these files
func (a *MMSASR) ProcessFiles(files []generic.InputFile) *log.Status {
	var status *log.Status
	tempDir, err := os.MkdirTemp(os.Getenv(`FCBH_DATASET_TMP`), "mms_asr_")
	if err != nil {
		return log.Error(a.ctx, 500, err, `Error creating temp dir`)
	}
	//defer os.RemoveAll(tempDir)
	var lang = a.lang
	if a.sttLang != "" {
		lang = a.sttLang
	}
	if !a.adapter {
		lang, status = search.CheckLanguage(a.ctx, a.lang, a.sttLang, "mms_asr")
		if status != nil {
			return status
		}
	}
	status = a.conn.UpdateASRLanguage(lang)
	if status != nil {
		return status
	}
	var useAdapter string
	if a.adapter {
		useAdapter = "adapter"
		bucket := os.Getenv("FCBH_MODELS_BUCKET")
		prefix, localDir := request.ModelS3PrefixAndPath("mms_adapter", lang)
		if !search.HasLocalAdapter(localDir, lang) {
			var s3Client s3_datastore.S3Client
			s3Client, status = s3_datastore.NewS3Client(a.ctx)
			if status != nil {
				return status
			}
			var has bool
			has, status = s3Client.HasModel(bucket, prefix)
			if status != nil {
				return status
			}
			if !has {
				return log.Error(a.ctx, 500, fmt.Errorf("no trained adapter"), "No trained MMS adapter found in R2 for language", lang)
			}
			status = s3Client.DownloadLatestFileTree(bucket, prefix, localDir)
			if status != nil {
				return status
			}
		}
	}
	pythonScript := filepath.Join(os.Getenv("GOPROJ"), "legacy/mms/mms_asr/mms_asr.py")
	a.mmsAsrPy, status = stdio_exec.NewStdioExec(a.ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), pythonScript, lang,
		a.dbPath, a.decoderType.String(), useAdapter)
	if status != nil {
		return status
	}
	defer a.mmsAsrPy.Close()
	a.uroman, status = stdio_exec.NewStdioExec(a.ctx, os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`), uroman.ScriptPath(), "-l", a.lang)
	if status != nil {
		return status
	}
	defer a.uroman.Close()
	for _, file := range files {
		status = a.processFile(file, tempDir)
		if status != nil {
			return status
		}
	}
	return status
}

// processFile
func (a *MMSASR) processFile(file generic.InputFile, tempDir string) *log.Status {
	var status *log.Status
	wavFile, status := ffmpeg.ConvertMp3ToWav(a.ctx, tempDir, file.FilePath())
	if status != nil {
		return status
	}
	var audioFiles []db.Audio
	if file.ScriptLine != "" { // This is dangerously dependant upon code elsewhere to set this under right conditions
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
		audioFiles, status = a.SelectFAScriptTimestamps(file.BookId, file.Chapter)
		if status != nil {
			return status
		}
		audioFiles, status = ffmpeg.ChopByTimestamp(a.ctx, tempDir, wavFile, audioFiles)
		if status != nil {
			return status
		}
	}
	for i, ts := range audioFiles {
		audioFiles[i].AudioFile = file.Filename
		audioFiles[i].AudioChapterWav = wavFile
		fmt.Println(ts.BookId, ts.ChapterNum, ts.VerseStr, "sid:", ts.ScriptId)
		response, status1 := a.mmsAsrPy.Process(ts.AudioVerseWav)
		if status1 != nil {
			return status1
		}
		fmt.Println("response:", response)
		audioFiles[i].Text = response
		uRoman, status2 := a.uroman.Process(response)
		if status2 != nil {
			return status2
		}
		audioFiles[i].Uroman = uRoman
	}
	//log.Debug(a.ctx, "Finished ASR", file.BookId, file.Chapter)
	var recCount int
	recCount, status = a.conn.UpdateScriptText(audioFiles)
	if recCount != len(audioFiles) {
		log.Warn(a.ctx, "Timestamp update counts needs investigation", recCount, len(audioFiles))
	}
	return status
}

func (a *MMSASR) selectScriptLine(scriptLine string) (db.Audio, *log.Status) {
	var rec db.Audio
	var query = `SELECT script_id, book_id, chapter_num, audio_file, script_begin_ts, script_end_ts FROM scripts WHERE script_num = ?`
	row := a.conn.DB.QueryRow(query, scriptLine)
	err := row.Scan(&rec.ScriptId, &rec.BookId, &rec.ChapterNum, &rec.AudioFile, &rec.ScriptBeginTS, &rec.ScriptEndTS)
	if err != nil {
		return rec, log.Error(a.ctx, 500, err, "Error during SelectScriptLine.")
	}
	return rec, nil
}

func (d *MMSASR) SelectFAScriptTimestamps(bookId string, chapter int) ([]db.Audio, *log.Status) {
	var results []db.Audio
	var query = `SELECT script_id, audio_file, verse_str, verse_end, verse_num,
			script_begin_ts, script_end_ts, fa_score
			FROM scripts WHERE book_id = ? AND chapter_num = ?
			ORDER BY script_id`
	rows, err := d.conn.DB.Query(query, bookId, chapter)
	if err != nil {
		return results, log.Error(d.ctx, 500, err, "Error during SelectFAScriptTimestamps By Book Chapter.")
	}
	defer rows.Close()
	for rows.Next() {
		var rec db.Audio
		rec.BookId = bookId
		rec.ChapterNum = chapter
		err = rows.Scan(&rec.ScriptId, &rec.AudioFile, &rec.VerseStr, &rec.VerseEnd, &rec.VerseSeq,
			&rec.BeginTS, &rec.EndTS, &rec.FAScore)
		if err != nil {
			return results, log.Error(d.ctx, 500, err, "Error during SelectFAScriptTimestamps By Book Chapter.")
		}
		results = append(results, rec)
	}
	err = rows.Err()
	if err != nil {
		log.Warn(d.ctx, err, query)
	}
	return results, nil
}
