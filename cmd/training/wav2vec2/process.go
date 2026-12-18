package wav2vec2

import (
	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

// Process trains a model for the request's dataset with the audio files listed in database. Unlike
// the controller, it does not download the audio, check for an existing model, or save the model
// to the Models bucket.
func Process(database db.DBAdapter, req request.Request) ([]db.Output, *log.Status) {
	ctx := database.Ctx
	var output []db.Output
	files, status := db.SelectAudioFiles(database)
	if status != nil {
		return output, status
	}
	trainer := NewWav2Vec2Trainer(ctx, database, req.DatasetName, req.LanguageISO, req.Training2)
	err := trainer.Train(files)
	if err != nil {
		return output, log.Error(ctx, 500, err, "Error in Trainer2")
	}
	return output, nil
}
