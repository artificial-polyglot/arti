package controller

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/artificial-polyglot/arti/cmd/delineation/chapter_align"
	"github.com/artificial-polyglot/arti/cmd/delineation/mms_align"
	"github.com/artificial-polyglot/arti/cmd/output/compare_rpt"
	"github.com/artificial-polyglot/arti/cmd/output/proofing_rpt"
	"github.com/artificial-polyglot/arti/cmd/output/timestamp_rpt"
	"github.com/artificial-polyglot/arti/cmd/speech_to_text/qa_align"
	"github.com/artificial-polyglot/arti/cmd/training/validation"
	"github.com/artificial-polyglot/arti/cmd/training/wav2vec2"
	"github.com/artificial-polyglot/arti/courier"
	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/fetch"
	"github.com/artificial-polyglot/arti/generic"
	"github.com/artificial-polyglot/arti/input"
	"github.com/artificial-polyglot/arti/input/precheck"
	"github.com/artificial-polyglot/arti/legacy/match/diff"
	"github.com/artificial-polyglot/arti/legacy/mms"
	"github.com/artificial-polyglot/arti/legacy/mms/adapter"
	"github.com/artificial-polyglot/arti/legacy/mms/asr_align"
	"github.com/artificial-polyglot/arti/legacy/mms/mms_asr"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/output"
	"github.com/artificial-polyglot/arti/read"
	"github.com/artificial-polyglot/arti/read/script_reader"
	"github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/request/decode"
	"github.com/artificial-polyglot/arti/request/validate"
	"github.com/artificial-polyglot/arti/timestamp"
	"github.com/artificial-polyglot/arti/utility/model_store"
)

// OutputFiles is where a job's output files are, and their paths.
type OutputFiles struct {
	Directory string
	FilePaths []string
}

// Controller runs one job. See the package comment.
type Controller struct {
	ctx         context.Context
	yamlRequest []byte
	req         request.Request
	bucket      courier.Courier
	ident       db.Ident
	database    db.DBAdapter
	postFiles   *input.PostFiles
}

// NewController returns a Controller for the request in yamlContent. Nothing runs until ProcessV2.
func NewController(ctx context.Context, yamlContent []byte) Controller {
	var c Controller
	c.ctx = ctx
	log.Info(ctx, "Request: ", string(yamlContent))
	c.yamlRequest = yamlContent
	c.bucket = courier.NewCourier(ctx, yamlContent)
	return c
}

// SetPostFiles gives the job the files posted with its request to the API server. Their folder is
// removed when the job ends.
func (c *Controller) SetPostFiles(postFiles *input.PostFiles) {
	c.postFiles = postFiles
}

// Process runs the job like ProcessV2, and returns only the first output file. It is a
// convenience for tests, not for production.
func (c *Controller) Process() (string, *log.Status) {
	output, status := c.ProcessV2()
	if status != nil {
		return "", status
	}
	if len(output.FilePaths) > 0 {
		return output.FilePaths[0], status
	} else {
		return "NO OUTPUT", status
	}
}

// ProcessV2 runs the job: every step of the request in order, then the saving of the results and
// the notifications, whether the job succeeded or failed. It returns the output files.
func (c *Controller) ProcessV2() (OutputFiles, *log.Status) {
	var start = time.Now()
	if c.postFiles != nil {
		defer c.postFiles.RemoveDir()
	}
	log.Debug(c.ctx)
	var status = c.processSteps()
	if status != nil {
		filename := c.outputStatus(*status)
		c.bucket.AddOutput(filename)
	}
	var output OutputFiles
	output.Directory = os.Getenv("FCBH_DATASET_TMP")
	output.FilePaths = c.bucket.GetOutputPaths()
	log.Info(c.ctx, "Duration", time.Since(start))
	log.Debug(c.ctx)
	_ = c.bucket.PersistToBucket(status)                        // do not propagate error
	_ = c.bucket.Notification(c.req, status, time.Since(start)) // do not propagate error
	return output, status
}

func (c *Controller) processSteps() *log.Status {
	var filename string
	var status *log.Status
	// Decode YAML Request File
	log.Info(c.ctx, "Parse .yaml file.")
	c.req, status = decode.Decode(c.ctx, c.yamlRequest)
	if status != nil {
		return status
	}
	errors := validate.ValidateRequest(c.ctx, &c.req)
	if len(errors) > 0 {
		return log.ErrorNoErr(c.ctx, 400, strings.Join(errors, "\n"))
	}
	log.Info(c.ctx, request.DescribeRun(c.req.Run))
	notify := courier.NewLongRunNotify(c.ctx, c.req)
	done := make(chan struct{})
	go func() {
		select {
		case <-time.After(notify.Threshold):
			notify.SendEmail() // Sends email if job exceeds threshold
		case <-done:
			// Job completed before threshold - monitoring done
		}
	}()
	defer close(done)
	c.ctx = context.WithValue(c.ctx, `request`, string(c.yamlRequest))
	// Open Database
	if c.req.Database.AWSS3 != "" {
		// Create an empty database in order to get the correct path.
		c.database, status = db.NewerDBAdapter(c.ctx, true, c.req.Username, c.req.DatasetName)
		if status != nil {
			return status
		}
		c.database.Close()
		// Import an existing database from S3.
		status = input.DownloadDatabaseFile(c.ctx, c.req.Database.AWSS3, c.database.DatabasePath)
		if status != nil {
			return status
		}
	}
	c.database, status = db.NewerDBAdapter(c.ctx, c.req.IsNew, c.req.Username, c.req.DatasetName)
	if status != nil {
		return status
	}
	defer c.database.Close()
	c.bucket.AddDatabase(c.database)
	status = c.database.InsertRequest(c.req)
	if status != nil {
		return status
	}
	// Fetch Ident Data from Ident
	c.ident, status = c.database.SelectIdent()
	if status != nil {
		return status
	}
	// Update Ident Data from DBP
	c.ident, status = c.fetchData()
	if status != nil {
		if c.req.TextData.AnyBibleBrain() || c.req.AudioData.AnyBibleBrain() {
			return status
		}
	}
	// Collect Text Input
	var textFiles []generic.InputFile
	if !c.req.TextData.NoText {
		log.Info(c.ctx, "Load text files.")
		textFiles, status = c.collectTextInput()
		if status != nil {
			return status
		}
	}
	// Read Text Data
	if !c.req.TextData.NoText {
		log.Info(c.ctx, "Read and parse text files.")
		status = c.readText(textFiles)
		if status != nil {
			return status
		}
	}
	// Collect Audio Input
	var audioFiles []generic.InputFile
	if !c.req.AudioData.NoAudio {
		log.Info(c.ctx, "Load audio files.")
		audioFiles, status = c.collectAudioInput()
		if status != nil {
			return status
		}
		status = db.InsertAudioFiles(c.database, audioFiles)
		if status != nil {
			return status
		}
	}
	// Update Ident Table
	status = db.UpdateIdent(c.database, &c.ident, textFiles, audioFiles)
	if status != nil {
		return status
	}
	// Timestamps
	if len(audioFiles) > 0 {
		log.Info(c.ctx, "Read or create audio timestamp data.")
		status = c.timestamps(audioFiles)
		if status != nil {
			return status
		}
	}
	// Train MMS Adapter
	if !c.req.Training.NoTraining {
		log.Info(c.ctx, "Train", c.ident.LanguageISO)
		if c.req.Training.MMSAdapter.NumEpochs != 0 {
			trainer := adapter.NewTrainAdapter(c.ctx, c.database, c.ident.LanguageISO, c.req.Training.MMSAdapter)
			if c.req.Training.RedoTraining || !trainer.HasModel() {
				trainStart := time.Now()
				status = trainer.Train(audioFiles)
				if status != nil {
					return status
				}
				status = trainer.VerifyTrained(trainStart)
				if status != nil {
					return status
				}
				prefix, localPath := request.ModelS3PrefixAndPath("mms_adapter", c.req.LanguageISO)
				status = c.bucket.PersistModel(prefix, localPath)
				if status != nil {
					return status
				}
			}
		}
	}
	if !c.req.Training2.NoTraining {
		log.Info(c.ctx, "Train", c.ident.LanguageISO)
		if c.req.Training2.NumEpochs != 0 {
			trainer := wav2vec2.NewWav2Vec2Trainer(c.ctx, c.database, c.req.DatasetName, c.ident.LanguageISO, c.req.Training2)
			if c.req.Training2.RedoTraining || !trainer.HasModel() {
				trainStart := time.Now()
				status = trainer.Train(audioFiles)
				if status != nil {
					return status
				}
				status1 := trainer.VerifyTrained(trainStart)
				if status1 != nil {
					return status1
				}
				prefix, path := model_store.DatasetModel(c.req.Training2.ModelBase, c.req.DatasetName)
				yamlRequest, status2 := decode.Encode(c.ctx, "yaml", c.req)
				if status2 != nil {
					return status2
				}
				err := os.WriteFile(filepath.Join(path, "arti_request.yaml"), []byte(yamlRequest), 0o644)
				if err != nil {
					return log.Error(c.ctx, 500, err, "Could not write arti_request.yaml")
				}
				status = c.bucket.PersistModel(prefix, path)
				if status != nil {
					return status
				}
			}
		}
	}
	// Audio Proofing
	//	if c.req.AudioProof.HTMLReport {
	//		log.Info(c.ctx, "Perform audio proof Report.")
	//		status = c.audioProofing()
	//		if status != nil {
	//			return status
	//		}
	//	}
	// Copy for STT
	//if !c.req.TextData.NoText &&
	if !c.req.SpeechToText.NoSpeechToText && !c.req.SpeechToText.QAAlign {
		c.req.Compare.BaseDataset = c.database.Project
		// This makes a copy of database, and closes it.  Names the new database *_audio, and returns new
		c.database, status = c.database.CopyDatabase(`_audio`)
		if status != nil {
			return status
		}
		c.bucket.AddDatabase(c.database)
		status = c.database.UpdateEraseScriptText()
		if status != nil {
			return status
		}
	}
	// Speech to Text
	if !c.req.SpeechToText.NoSpeechToText {
		log.Info(c.ctx, "Perform speech to text.")
		status = c.speechToText(audioFiles)
		if status != nil {
			return status
		}
		// Validation reads the qa_align tables, so it only runs after qa_align
		if c.req.SpeechToText.QAAlign {
			outputs, status1 := validation.Process(c.database, c.req)
			if status1 != nil {
				return status1
			}
			c.bucket.AddOutputList(outputs)
		}
	}
	// Original Compare Report
	if c.req.Compare.HTMLReport {
		log.Info(c.ctx, "Perform text comparison.")
		filename, status = c.matchText()
		if status != nil {
			return status
		}
		c.bucket.AddOutput(filename)
	}
	// Prepare output
	log.Info(c.ctx, "Generate output.")
	if c.req.Output.Sqlite {
		c.bucket.AddOutput(c.database.DatabasePath)
	}
	if c.req.Output.CSV || c.req.Output.JSON {
		status = c.output()
		// added to bucket in c.output()
	}
	if c.req.Output.CompareReport {
		reports, status1 := compare_rpt.Process(c.database, c.req)
		if status1 != nil {
			return status1
		}
		c.bucket.AddOutputList(reports)
	}
	if c.req.Output.ProofingReport {
		reports, status1 := proofing_rpt.Process(c.database, c.req)
		if status1 != nil {
			return status1
		}
		c.bucket.AddOutputList(reports)
	}
	if c.req.Output.TimestampData {
		reports, status1 := timestamp_rpt.Process(c.database, c.req)
		if status1 != nil {
			return status1
		}
		c.bucket.AddOutputList(reports)
	}
	return status
}

func (c *Controller) fetchData() (db.Ident, *log.Status) {
	if c.req.BibleId == "" {
		c.ident.LanguageISO = c.req.LanguageISO
		return c.ident, nil
	}
	var status *log.Status
	var info fetch.BibleInfoType
	client := fetch.NewAPIDBPClient(c.ctx, c.req.BibleId)
	info, status = client.BibleInfo()
	if status != nil {
		return c.ident, status
	}
	client.FindFilesets(&info, c.req.AudioData.BibleBrain, c.req.TextData.BibleBrain, c.req.Testament)
	download := fetch.NewAPIDownloadClient(c.ctx, c.req.BibleId, c.req.Testament)
	status = download.Download(info)
	if status != nil {
		return c.ident, status
	}
	c.ident, status = client.UpdateIdent(c.ident, info, c.req)
	return c.ident, status
}

func (c *Controller) collectTextInput() ([]generic.InputFile, *log.Status) {
	var files []generic.InputFile
	var status *log.Status
	var expectFiles = true
	bb := c.req.TextData.BibleBrain
	if bb.TextPlain || bb.TextPlainEdit || bb.TextUSXEdit {
		files, status = input.DBPDirectory(c.ctx, c.req.BibleId, c.ident.TextSource, c.ident.TextOTId,
			c.ident.TextNTId)
	} else if c.req.TextData.File != `` {
		files, status = input.FileInput(c.ctx, c.req.TextData.File)
	} else if c.req.TextData.AWSS3 != `` {
		files, status = input.AWSS3Input(c.ctx, c.req.TextData.AWSS3)
	} else if c.req.TextData.POST != `` && c.postFiles != nil {
		files, status = c.postFiles.PostInput("text")
	} else {
		expectFiles = false
	}
	if status != nil {
		return files, status
	}
	files, status = precheck.ValidateFiles(c.ctx, c.req.Testament, files)
	if status != nil {
		return files, status
	}
	if expectFiles && len(files) == 0 {
		return files, log.ErrorNoErr(c.ctx, 400, "No text files found; source type:", c.ident.TextSource,
			"OT fileset:", c.ident.TextOTId, "NT fileset:", c.ident.TextNTId)
	}
	return files, nil
}

func (c *Controller) collectAudioInput() ([]generic.InputFile, *log.Status) {
	var files []generic.InputFile
	var status *log.Status
	var expectFiles = true
	bb := c.req.AudioData.BibleBrain
	if bb.MP3_64 || bb.MP3_16 || bb.OPUS {
		bibleId := c.req.BibleId
		files, status = input.DBPDirectory(c.ctx, bibleId, request.Audio, c.ident.AudioOTId,
			c.ident.AudioNTId)
	} else if c.req.AudioData.File != `` {
		files, status = input.FileInput(c.ctx, c.req.AudioData.File)
	} else if c.req.AudioData.AWSS3 != `` {
		files, status = input.AWSS3Input(c.ctx, c.req.AudioData.AWSS3)
	} else if c.req.AudioData.POST != `` && c.postFiles != nil {
		files, status = c.postFiles.PostInput("audio")
	} else {
		expectFiles = false
	}
	files, status = precheck.ValidateFiles(c.ctx, c.req.Testament, files)
	if status != nil {
		return files, status
	}
	if expectFiles && len(files) == 0 {
		status = log.ErrorNoErr(c.ctx, 400, "No audio files found; OT fileset:", c.ident.AudioOTId,
			"NT fileset:", c.ident.AudioNTId)
	}
	return files, status
}

func (c *Controller) readText(textFiles []generic.InputFile) *log.Status {
	var status *log.Status
	if len(textFiles) == 0 {
		return status
	}
	if textFiles[0].MediaType == request.TextUSXEdit {
		reader := read.NewUSXParser(c.database)
		status = reader.ProcessFiles(textFiles)
		if status != nil {
			return status
		}
	} else if textFiles[0].MediaType == request.TextUSFMEdit {
		reader := read.NewUSFMParser(c.database)
		status = reader.ProcessFiles(textFiles)
		if status != nil {
			return status
		}
	} else if textFiles[0].MediaType == request.TextPlainEdit {
		reader := read.NewDBPTextEditReader(c.database, c.req)
		status = reader.Process()
		if status != nil {
			return status
		}
	} else if textFiles[0].MediaType == request.TextPlain {
		reader := read.NewDBPTextReader(c.database, c.req.Testament)
		status = reader.ProcessFiles(textFiles)
		if status != nil {
			return status
		}
	} else if textFiles[0].MediaType == request.TextScript {
		reader := script_reader.NewScriptReader(c.database, c.req.Testament, c.req.SheetColumns)
		status = reader.ProcessFiles(textFiles)
		if status != nil {
			return status
		}
		if c.req.Detail.Verses {
			versifier := read.NewScriptVersifier(c.database)
			c.database, status = versifier.Process()
			if status != nil {
				return status
			}
		}
	} else if textFiles[0].MediaType == request.TextCSV {
		reader := read.NewCSVReader(c.database)
		status = reader.ProcessFiles(textFiles)
		if status != nil {
			return status
		}
	} else {
		return status // This is not an error, it is nothing to do
	}
	if c.req.Detail.Words {
		words := read.NewWordParser(c.database)
		status = words.Parse()
	}
	return status
}

func (c *Controller) timestamps(audioFiles []generic.InputFile) *log.Status {
	var status *log.Status
	if c.req.Timestamps.BibleBrain {
		//
		// Why isn't Bible Brain just processing input??
		//
		var filesetIds = []string{c.ident.AudioOTId, c.ident.AudioNTId}
		for _, filesetId := range filesetIds {
			if filesetId != `` {
				api := fetch.NewAPIDBPTimestamps(c.database, filesetId)
				// Load returns bool, which could be used to invoke aeneas
				_, status = api.LoadTimestamps(c.req.Testament)
				if status != nil {
					return status
				}
			}
		}
	} else if c.req.Timestamps.MMSFAVerse {
		var ts mms.ForcedAlign
		ts = mms.NewForcedAlign(c.ctx, c.database, c.ident.LanguageISO, c.req.AltLanguage)
		status = ts.ProcessFiles(audioFiles)
	} else if c.req.Timestamps.MMSAlign {
		var ts mms_align.MMSAlign
		ts = mms_align.NewMMSAlign(c.ctx, c.database, c.ident.LanguageISO, c.req.AltLanguage)
		status = ts.ProcessFiles(audioFiles)
		if status != nil {
			return status
		}
	} else if c.req.Timestamps.ChapterAlign {
		ts := chapter_align.NewChapterAlign(c.ctx, c.database, c.req.ModelDataset(), c.ident.LanguageISO, c.req.Training2.ModelBase)
		status = ts.ProcessFiles(audioFiles)
		if status != nil {
			return status
		}
	} else { // No timestamps, but has audio files
		status = timestamp.UpdateFilenames(c.ctx, c.database, audioFiles)
		if status != nil {
			return status
		}
	}
	return status
}

func (c *Controller) speechToText(audioFiles []generic.InputFile) *log.Status {
	var status *log.Status
	if c.req.SpeechToText.MMS {
		var asr mms_asr.MMSASR
		asr = mms_asr.NewMMSASR(c.ctx, c.database, c.ident.LanguageISO, c.req.AltLanguage, false,
			c.req.STTDecoder, c.database.DatabasePath)
		status = asr.ProcessFiles(audioFiles)
	} else if c.req.SpeechToText.MMSAdapter {
		var asr mms_asr.MMSASR
		asr = mms_asr.NewMMSASR(c.ctx, c.database, c.ident.LanguageISO, c.req.AltLanguage, true,
			c.req.STTDecoder, c.database.DatabasePath)
		status = asr.ProcessFiles(audioFiles)
	} else if c.req.SpeechToText.MMSASRAlign { // Experimental
		var asr asr_align.ASRAlign
		asr = asr_align.NewASRAlign(c.ctx, c.database, c.ident.LanguageISO, c.req.AltLanguage, false)
		status = asr.ProcessFiles(audioFiles)
	} else if c.req.SpeechToText.QAAlign {
		_, status = qa_align.Process(c.database, c.req)
	} else {
		log.Warn(c.ctx, "No Training Module Identified.")
	}
	return status
}

//func (c *Controller) audioProofing() *log.Status {
//	_, status := qa_align.Process(c.database, c.req)
//	if status != nil {
//		return status
//	}
//	outputs, status1 := validation.Process(c.database, c.req)
//	if status1 != nil {
//		return status1
//	}
//	c.bucket.AddOutputList(outputs)
//	outputs, status = proofing_rpt.Process(c.database, c.req)
//	if status != nil {
//		return status
//	}
//	c.bucket.AddOutputList(outputs)
//	if len(outputs) == 0 {
//		return log.ErrorNoErr(c.ctx, 500, "Proofing Report returned no output.")
//	}
//	return nil
//}

func (c *Controller) matchText() (string, *log.Status) {
	var records []diff.Pair
	var fileMap map[string]generic.AudioFile
	var languageISO string
	var status *log.Status
	var baseDatasetName string
	baseDatasetName, status = input.DownloadToDBLocation(c.ctx, c.req.Compare.BaseDataset, c.req.Username)
	compare := diff.NewCompare(c.ctx, c.req.Username, baseDatasetName, c.database, c.ident.LanguageISO, c.req.Testament, c.req.Compare.CompareSettings)
	records, fileMap, languageISO, status = compare.Process()
	if status != nil {
		return "", status
	}
	fileMapFilename, status1 := generic.OutputAudioFiles(c.ctx, fileMap)
	if status1 != nil {
		return "", status1
	}
	c.bucket.AddOutput(fileMapFilename)
	if c.req.Compare.GordonFilter > 0 {
		records, status = diff.GordonFilter(c.ctx, records, c.req.Username, baseDatasetName, c.req.Compare.GordonFilter)
		if status != nil {
			return "", status
		}
	}
	tempFilePath := filepath.Join(os.TempDir(), c.database.Project+"_compare.json")
	outRec := db.Output{Component: "compare_rpt", Report: "proofing_data", FilePath: tempFilePath}
	c.bucket.AddJson(records, outRec)
	writer := diff.NewHTMLWriter(c.ctx, c.database.Project)
	filename, status := writer.WriteReport(baseDatasetName, records, languageISO, fileMap,
		c.req.SpeechToText)
	return filename, status
}

func (c *Controller) output() *log.Status {
	var filename string
	var status *log.Status
	var out = output.NewOutput(c.ctx, c.database, c.req.DatasetName, false, false)
	var records []any
	var meta []output.Meta
	if c.req.Detail.Lines {
		records, meta = out.PrepareScripts()
	} else {
		records, meta = out.PrepareWords()
	}
	if c.req.Output.CSV {
		filename, status = out.WriteCSV(records, meta)
		if status != nil {
			return status
		}
		c.bucket.AddOutput(filename)
	}
	if c.req.Output.JSON {
		filename, status = out.WriteJSON(records, meta)
		if status != nil {
			return status
		}
		c.bucket.AddOutput(filename)
	}
	records = nil
	return status
}

func (c *Controller) outputStatus(status log.Status) string {
	var filename string
	var status2 *log.Status
	var out = output.NewOutput(c.ctx, db.DBAdapter{}, c.req.DatasetName, false, false)
	if c.req.Output.CSV {
		filename, status2 = out.CSVStatus(status, true)
	} else if c.req.Output.JSON {
		filename, status2 = out.JSONStatus(status, true)
	} else {
		filename = status.String()
	}
	if status2 != nil {
		filename = status2.String()
	}
	return filename
}
