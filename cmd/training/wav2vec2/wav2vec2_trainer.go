package wav2vec2

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/artificial-polyglot/arti/db"
	"github.com/artificial-polyglot/arti/generic"
	log "github.com/artificial-polyglot/arti/logger"
	req "github.com/artificial-polyglot/arti/request"
	"github.com/artificial-polyglot/arti/utility/ffmpeg"
	"github.com/artificial-polyglot/arti/utility/model_store"
	"github.com/artificial-polyglot/arti/utility/s3_datastore"
	"github.com/artificial-polyglot/arti/utility/stdio_exec"
)

const stdDevOverMeanPruneSilence = 1.5
const numVerses2SilencePrune = 400

// Wav2Vec2Trainer prunes a dataset's samples and trains its model. See the package comment.
type Wav2Vec2Trainer struct {
	ctx         context.Context
	conn        db.DBAdapter
	datasetName string
	langISO     string
	modelBase   string
	args        req.Training2
}

// NewWav2Vec2Trainer trains a model for langISO, kept in the models bucket under datasetName.
func NewWav2Vec2Trainer(ctx context.Context, conn db.DBAdapter, datasetName string, langISO string,
	train req.Training2) Wav2Vec2Trainer {
	var t Wav2Vec2Trainer
	t.ctx = ctx
	t.conn = conn
	t.datasetName = datasetName
	t.langISO = langISO
	t.modelBase = train.ModelBase
	t.args = train
	return t
}

// HasModel reports whether this dataset already has a trained model: one in its own folder, or
// one in its language folder that was trained on this dataset (see model_store.Find).
func (t *Wav2Vec2Trainer) HasModel() bool {
	client, status := s3_datastore.NewS3Client(t.ctx)
	if status != nil {
		log.Warn(t.ctx, status, "Failed to create S3 client checking for existing model")
		return false
	}
	bucket := os.Getenv("FCBH_MODELS_BUCKET")
	model, found, status := model_store.Find(t.ctx, client, bucket, t.modelBase, t.datasetName, t.langISO)
	if status != nil {
		log.Warn(t.ctx, status, "Failed to check R2 for existing model", t.datasetName)
		return false
	}
	if found {
		log.Info(t.ctx, "Existing model", model.Prefix+"/"+model.Version, "is used; training is skipped")
	}
	return found
}

// VerifyTrained checks that Train really produced an adapter: the adapter file must exist, be
// larger than 1 MB, and have been written at or after since (the time Train was started).
// Train returns nil without training when there are no audio files, and a stale adapter
// left in the local directory must never be published as a newly trained model.
func (t *Wav2Vec2Trainer) VerifyTrained(since time.Time) *log.Status {
	path := t.GetLocalTensorPath()
	info, err := os.Stat(path)
	if err != nil {
		return log.Error(t.ctx, 500, err, t.modelBase+" training did not produce a safetensor file", path)
	}
	if info.Size() <= 1000000 { // must be GT 1Meg, like search.HasLocalAdapter
		return log.ErrorNoErr(t.ctx, 500, path+" file is too small to be a model", path, info.Size())
	}
	if info.ModTime().Before(since) {
		return log.ErrorNoErr(t.ctx, 500, path+" training did not write a new safetensor; file is older than this run",
			path, info.ModTime())
	}
	return nil
}

// Train converts the audio files to WAV, prunes the samples that sample_type chooses, and runs
// trainer.py, which writes the model to GetLocalDir. It does nothing when there are no files.
func (t *Wav2Vec2Trainer) Train(files []generic.InputFile) *log.Status {
	if len(files) == 0 {
		return nil
	}
	tempDir := files[0].Directory
	for _, file := range files {
		_, status := ffmpeg.ConvertMp3ToWav(t.ctx, tempDir, file.FilePath())
		if status != nil {
			return status
		}
	}
	if t.args.SampleType == "word" {
		status := wordSilencePruner(t.ctx, t.conn, stdDevOverMeanPruneSilence)
		if status != nil {
			return status
		}
		status = wordDataPruner(t.conn, t.args.FAPrunePct)
		if status != nil {
			return status
		}
	} else if t.args.SampleType == "verse" {
		status := verseSilencePruner(t.ctx, numVerses2SilencePrune, t.conn)
		if status != nil {
			return status
		}
		status = verseDataPruner(t.conn, t.args.FAPrunePct)
		if status != nil {
			return status
		}
	} else if t.args.SampleType == "phrase" {
		status := preparePhrases(t.conn)
		if status != nil {
			return status
		}
		status = phraseSilencePruner(t.conn, numPhrases2SilencePrune)
		if status != nil {
			return status
		}
		status = phraseDataPruner(t.conn, t.args.FAPrunePct)
		if status != nil {
			return status
		}
	} else {
		return log.ErrorNoErr(t.ctx, 500, "Sample Type must be verse|word|phrase.  It was: "+t.args.SampleType)
	}
	pythonPath := os.Getenv(`FCBH_MMS_ADAPTER_PYTHON`)
	pythonScript := filepath.Join(os.Getenv("GOPROJ"), "cmd/training/wav2vec2/trainer.py")
	status := stdio_exec.RunScriptWithLogging(t.ctx, pythonPath, pythonScript,
		t.langISO,                      // 1
		t.conn.DatabasePath,            // 2
		`'`+tempDir+`'`,                // 3
		t.modelBase,                    // 4
		t.args.SampleType,              // 5
		strconv.Itoa(t.args.BatchMB),   // 6
		strconv.Itoa(t.args.NumEpochs), // 7
		strconv.FormatFloat(t.args.LearningRate, 'e', -1, 64), // 8
		strconv.FormatFloat(t.args.WarmupPct, 'f', -1, 64),    // 9
		strconv.FormatFloat(t.args.GradNormMax, 'f', -1, 64),  // 10
		strconv.FormatFloat(t.args.MinAudioSec, 'f', -1, 64),  // 11
		strconv.FormatBool(t.args.UseBF16),                    // 12
		strconv.Itoa(t.args.LoggingSteps),                     // 13
		strconv.Itoa(max(1, t.args.GradAccum)),                // 14
		t.GetLocalDir())                                       // 15
	return status
}

// GetLocalDir is the directory training writes the model to: the dataset's model folder.
func (t *Wav2Vec2Trainer) GetLocalDir() string {
	_, dir := model_store.DatasetModel(t.modelBase, t.datasetName)
	return dir
}

// GetLocalTensorPath is the model's weights file in GetLocalDir: the adapter file for
// facebook/mms-1b-all, and model.safetensors for every other model base.
func (t *Wav2Vec2Trainer) GetLocalTensorPath() string {
	dir := t.GetLocalDir()
	if t.modelBase == "facebook/mms-1b-all" {
		return filepath.Join(dir, "adapter."+t.langISO+".safetensors")
	}
	return filepath.Join(dir, "model.safetensors")
}
