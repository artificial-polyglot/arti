package qa_align

import (
	"github.com/artificial-polyglot/arti/db"
	log "github.com/artificial-polyglot/arti/logger"
	"github.com/artificial-polyglot/arti/request"
)

func Process(database db.DBAdapter, req request.Request) ([]db.Output, *log.Status) {
	var output []db.Output
	modelBase := req.Training2.ModelBase
	if modelBase == "" {
		modelBase = "mms_adapters"
	}
	asr := NewQAAlign(database.Ctx, database, req.ModelDataset(), req.LanguageISO, req.AltLanguage, modelBase, req.Testament,
		req.SpeechToText.QAAlignPhrases)
	status := asr.ProcessFiles()
	if status != nil {
		return output, status
	}
	return output, nil
}
